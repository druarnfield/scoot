package local_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// waysSource makes a source that keeps every version of a row, whose code the
// target gets with the collation given here.
func waysSource(f *testdb.Fixture, typ string) (insert func(code, note, at string)) {
	f.Exec("CREATE TABLE " + f.Table("src") + " (code " + typ + " NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NOT NULL)")
	return func(code, note, at string) {
		f.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%s, N'%s', '%s')", f.Table("src"), code, note, at))
	}
}

// Under newest, an extract that holds one key in two ways, which the target
// compares as equal, fails the pipeline run: on a first run, a later one, a
// full refresh and a reread, whichever of the two is newer and whichever the
// target holds. The target and the watermark stay as they were (#286, section
// 3, rule 3).
func TestAKeyInTwoWaysInOneExtractFailsUnderNewest(t *testing.T) {
	t.Parallel()
	const earlier, later = "2026-01-02T08:00:00", "2026-01-02T09:00:00"
	type ways struct {
		typ, one, other string
		// shown are the two, as the error shows them.
		shown []string
		// held and added say when the row the target holds and the row that
		// comes beside it were written.
		held, added string
		override    string
	}
	const ci = "varchar(10) COLLATE Latin1_General_CI_AS"
	a1 := []string{"code 'A1'", "code 'a1'"}
	for name, c := range map[string]ways{
		"the one added is newer":              {ci, "'a1'", "'A1'", a1, earlier, later, ""},
		"the one held is newer":               {ci, "'a1'", "'A1'", a1, later, earlier, ""},
		"the other is held, the added newer":  {ci, "'A1'", "'a1'", a1, earlier, later, ""},
		"the other is held, the held newer":   {ci, "'A1'", "'a1'", a1, later, earlier, ""},
		"both at one time":                    {ci, "'a1'", "'A1'", a1, later, later, ""},
		"under a rounded watermark":           {ci, "'a1'", "'A1'", a1, earlier, later, "date"},
		"under a rounded watermark, reversed": {ci, "'a1'", "'A1'", a1, later, earlier, "date"},
		"an accent":                           {"varchar(10) COLLATE Latin1_General_CI_AI", "'cafe'", "'caf' + CHAR(233)", []string{"code 'café'", "code 'cafe'"}, earlier, later, ""},
		"width":                               {"varchar(10) COLLATE Japanese_CI_AS", "N'ア'", "N'ｱ'", []string{"code 'ｱ'", "code 'ア'"}, earlier, later, ""},
		"a space at the end":                  {"varchar(10) COLLATE Latin1_General_BIN2", "'a1'", "'a1 '", []string{"code 'a1'", "code 'a1 '"}, earlier, later, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			insert := waysSource(f, c.typ)
			pipeline := newestPipeline(f, "changed_at")
			if c.override != "" {
				pipeline += "columns:\n  changed_at:\n    type: " + c.override + "\n"
			}
			dir := projectOf(t, f, map[string]string{"dst": pipeline})
			fails := func(when string, result engine.RunResult, err error) {
				t.Helper()
				p := failedPipeline(t, result, err, engine.FailCheckFailed)
				says(t, p.Error.Message, append([]string{"1 key written in more than one way", "nothing was changed", "write the key in one way in the query", "one more key column"}, c.shown...)...)
				if strings.Contains(p.Error.Message, "--reread") {
					t.Errorf("%s: the message names --reread, which is no way out: %s", when, p.Error.Message)
				}
				if p.LoadMS != nil || p.ApplyMS != nil || p.RowsInserted != nil {
					t.Errorf("%s: the pipeline run got further than it should: %+v", when, p)
				}
				if exists(t, f, "scoot_load_dst") {
					t.Errorf("%s: the load table is still there", when)
				}
			}
			insert(c.one, "v1", c.held)
			insert(c.other, "v2", c.added)
			result, _, err := runIn(t, f, dir)
			fails("a first run", result, err)
			if exists(t, f, "dst") {
				t.Error("the failed first run made the target")
			}

			f.Exec("DELETE FROM " + f.Table("src") + " WHERE note = N'v2'")
			first, _, err := runIn(t, f, dir)
			succeeded(t, first, err)
			rows, state := notes(f), loadStateOf(f, "dst")
			insert(c.other, "v2", c.added)
			unchanged := func(when string) {
				t.Helper()
				if got := notes(f); got != rows {
					t.Errorf("%s: the target holds %s, want it as it was, %s", when, got, rows)
				}
				if got := loadStateOf(f, "dst"); strings.Join(got, "\n") != strings.Join(state, "\n") {
					t.Errorf("%s: the load state is %q, want it as it was, %q", when, got, state)
				}
			}
			// A later run reads from the watermark, so it holds both only
			// where the added row is not below it.
			if c.added >= c.held {
				result, _, err = runIn(t, f, dir)
				fails("a later run", result, err)
				unchanged("a later run")
			}
			result, _, err = refresh(t, f, dir)
			fails("a full refresh", result, err)
			unchanged("a full refresh")
			result, _, err = reread(t, f, dir)
			fails("a reread", result, err)
			unchanged("a reread")
		})
	}
}

// Where the target tells the two apart they are two keys, each with a newest
// row of its own.
func TestUnderACaseSensitiveCollationTwoWaysAreTwoRows(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	insert := waysSource(f, "varchar(10) COLLATE Latin1_General_CS_AS")
	insert("'a1'", "v1", "2026-01-01")
	insert("'a1'", "v2", "2026-01-02")
	insert("'A1'", "v3", "2026-01-01")
	dir := projectOf(t, f, map[string]string{"dst": newestPipeline(f, "changed_at")})
	for _, run := range []func(*testing.T, *testdb.Fixture, string) (engine.RunResult, *events, error){runIn, reread} {
		result, _, err := run(t, f, dir)
		succeeded(t, result, err)
		if got := notes(f); got != "a1=v2 A1=v3" && got != "A1=v3 a1=v2" {
			t.Errorf("the target holds %s, want a1=v2 and A1=v3", got)
		}
	}
}

// One column of a key of several is enough, and the same code under another
// line is another key. The error shows five of the keys, both ways of each.
func TestTheErrorForKeysInTwoWaysShowsFiveOfThem(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (line int NOT NULL, code varchar(10) COLLATE Latin1_General_CI_AS NOT NULL, changed_at date NOT NULL)")
	row := func(line int, code, day string) {
		f.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, '%s', '%s')", f.Table("src"), line, code, day))
	}
	for line := 1; line <= 7; line++ {
		row(line, fmt.Sprintf("k%d", line), "2026-01-01")
		row(line, fmt.Sprintf("K%d", line), "2026-01-02")
		// A third way, and a version of the same way, add no key.
		row(line, fmt.Sprintf("k%d ", line), "2026-01-03")
		row(line, fmt.Sprintf("k%d", line), "2026-01-04")
	}
	row(8, "k1", "2026-01-01")
	row(9, "K1", "2026-01-01")
	pipeline := mergePipeline(f, "src", "dst", "line", "code") + "watermark: changed_at\nduplicate_keys: newest\n"
	result, _, err := runIn(t, f, projectOf(t, f, map[string]string{"dst": pipeline}))
	message := failedPipeline(t, result, err, engine.FailCheckFailed).Error.Message
	says(t, message, "7 keys written in more than one way", "…")
	for line := 1; line <= 7; line++ {
		upper := fmt.Sprintf("line %d, code 'K%d' and line %[1]d, code 'k%[2]d'", line, line)
		if got := strings.Contains(message, upper); got != (line <= 5) {
			t.Errorf("line %d is shown: %v, in %s", line, got, message)
		}
	}
}

// Text is not the only type with two values that are equal and unlike: a
// varbinary by a zero byte at its end. The other columns of the key are of
// types the server takes no least value of.
func TestAVarbinaryKeyInTwoWaysFailsUnderNewest(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id uniqueidentifier NOT NULL, live bit NOT NULL, code varbinary(8) NOT NULL, changed_at date NOT NULL)")
	const id = "'6F9619FF-8B86-D011-B42D-00C04FC964FF'"
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (" + id + ", 1, 0x61, '2026-01-01'), (" + id + ", 1, 0x6100, '2026-01-02')")
	pipeline := mergePipeline(f, "src", "dst", "id", "live", "code") + "watermark: changed_at\nduplicate_keys: newest\n"
	result, _, err := runIn(t, f, projectOf(t, f, map[string]string{"dst": pipeline}))
	says(t, failedPipeline(t, result, err, engine.FailCheckFailed).Error.Message, "1 key written in more than one way", "code 0x61 and ", "code 0x6100")
}
