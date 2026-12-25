package local_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// newestPipeline is a merge by code of a table that keeps every version of a
// row, which loads the newest by the watermark column.
func newestPipeline(f *testdb.Fixture, watermark string) string {
	return mergePipeline(f, "src", "dst", "code") + "watermark: " + watermark + "\nduplicate_keys: newest\n"
}

// versions makes a source that keeps every version of a row: a code, which
// tells a1 and A1 apart where the target does not, a note and a time.
func versions(f *testdb.Fixture, rows string) {
	f.Exec("CREATE TABLE " + f.Table("src") + " (code nvarchar(10) COLLATE Latin1_General_BIN2 NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NULL)")
	addVersions(f, rows)
}

func addVersions(f *testdb.Fixture, rows string) {
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES " + rows)
}

// notes is every row a target holds, as its code and its note, in order.
func notes(f *testdb.Fixture) string {
	var out []string
	for _, r := range f.Query("SELECT CONCAT(code, N'=', note) AS r FROM " + f.Table("dst") + " ORDER BY code, note") {
		out = append(out, mssql.String(r[0]))
	}
	return strings.Join(out, " ")
}

// Of the versions of a row that one extract holds, the one with the greatest
// watermark is loaded, on a first run and on a later one. Which keys are one
// is the target's to say. The rows left out are extracted and not inserted
// (#286, section 3, rule 3).
func TestTheNewestRowOfEachKeyIsLoadedWhereThePipelineAsksForIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	versions(f, "(N'a1', N'v2', '2026-01-02'), (N'a1', N'v3', '2026-01-03'), (N'a1', N'v1', '2026-01-01'), (N'b1', N'v2', '2026-01-02T00:00:00.001'), (N'B1', N'v1', '2026-01-02'), (N'c1', N'v1', '2020-01-01')")
	dir := projectOf(t, f, map[string]string{"dst": newestPipeline(f, "CHANGED_AT")})
	first, sink, err := runIn(t, f, dir)
	if got := summary(succeeded(t, first, err)); got != "6 3 0 null" {
		t.Errorf("the first run's change summary = %s, want 6 3 0 null", got)
	}
	if got := notes(f); got != "a1=v3 b1=v2 c1=v1" {
		t.Errorf("the target holds %s, want a1=v3 b1=v2 c1=v1", got)
	}
	if got := totalShown(t, f, dir, first.RunID, "dst"); got != "3, not recorded []" {
		t.Errorf("total rows = %s, want 3", got)
	}
	says(t, closing(t, sink), "with 3 rows", "left out 3 rows of a key that has a newer one", "the watermark on changed_at is 2026-01-03 00:00")

	// The row at the watermark is read again, and is older than the two
	// after it.
	addVersions(f, "(N'a1', N'v5', '2026-01-05'), (N'a1', N'v4', '2026-01-04'), (N'd1', N'v1', '2026-01-04'), (N'd1', N'v2', '2026-01-05')")
	second, sink, err := runIn(t, f, dir)
	if got := summary(succeeded(t, second, err)); got != "5 2 1 null" {
		t.Errorf("the later run's change summary = %s, want 5 2 1 null", got)
	}
	if got, discarded, _ := changeRecord(t, f, second.RunID, "dst"); got != "5 2 1 null" || discarded {
		t.Errorf("recorded: summary %s, discarded %v", got, discarded)
	}
	if got := notes(f); got != "a1=v5 b1=v2 c1=v1 d1=v2" {
		t.Errorf("the target holds %s, want a1=v5 b1=v2 c1=v1 d1=v2", got)
	}
	if got := totalShown(t, f, dir, second.RunID, "dst"); got != "4, not recorded []" {
		t.Errorf("total rows = %s, want 4", got)
	}
	says(t, closing(t, sink), "replaced 1 row, added 1", "left out 3 rows of a key that has a newer one")

	// Nothing left out is not mentioned: only the two at the watermark.
	third, sink, err := runIn(t, f, dir)
	if got := summary(succeeded(t, third, err)); got != "2 2 2 null" {
		t.Errorf("with nothing new: change summary = %s, want 2 2 2 null", got)
	}
	if message := closing(t, sink); strings.Contains(message, "left out") {
		t.Errorf("no row was left out: %s", message)
	}
	if exists(t, f, "scoot_load_dst") {
		t.Error("the load table is still there")
	}
}

// Two rows of a key that are the newest together fail the pipeline run with
// the target as it was, and older versions beside them are no part of the
// tie. A tie below the newest does not matter.
func TestATieForTheNewestRowOfAKeyFails(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	const tied = "(N'a1', N'v1', '2026-01-01'), (N'a1', N'v2', '2026-01-02'), (N'A1', N'v3', '2026-01-02'), (N'b1', N'v1', '2026-01-01'), (N'b1', N'v2', '2026-01-02')"
	versions(f, tied)
	dir := projectOf(t, f, map[string]string{"dst": newestPipeline(f, "changed_at")})
	fails := func(when string) {
		t.Helper()
		result, _, err := runIn(t, f, dir)
		p := failedPipeline(t, result, err, engine.FailCheckFailed)
		says(t, p.Error.Message, "1 key with a tie for the newest row", "(2 rows)", "changed_at", "nothing was changed")
		if strings.Contains(p.Error.Message, "code 'b1'") {
			t.Errorf("%s: the message shows a key with one newest row: %s", when, p.Error.Message)
		}
		if p.CheckMS == nil || p.LoadMS != nil || p.ApplyMS != nil || p.RowsInserted != nil {
			t.Errorf("%s: the pipeline run got further, or less far, than it should: %+v", when, p)
		}
		if exists(t, f, "scoot_load_dst") {
			t.Errorf("%s: the load table is still there", when)
		}
	}
	fails("a first run")
	if exists(t, f, "dst") {
		t.Error("the failed first run made the target")
	}

	f.Exec("DELETE FROM " + f.Table("src"))
	addVersions(f, "(N'a1', N'v1', '2026-01-01'), (N'b1', N'v1', '2026-01-01'), (N'b1', N'v2', '2026-01-01T12:00:00'), (N'b1', N'v0', '2026-01-01')")
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	before := loadStateOf(f, "dst")
	f.Exec("DELETE FROM " + f.Table("src"))
	addVersions(f, tied)
	fails("a later run")
	if got := notes(f); got != "a1=v1 b1=v2" {
		t.Errorf("the target holds %s, want it as it was, a1=v1 b1=v2", got)
	}
	if got := loadStateOf(f, "dst"); strings.Join(got, "\n") != strings.Join(before, "\n") {
		t.Errorf("the load state is %q, want it as it was, %q", got, before)
	}
}

// A row with no value in the watermark column has no age, so it fails the
// pipeline run under newest before anything is sent, whether its key has other
// rows or not: read again alone, it would replace a newer one. Under fail it
// is loaded.
func TestANULLWatermarkFailsUnderNewestAndLoadsUnderFail(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	versions(f, "(N'a1', N'v1', '2026-01-01')")
	newest := projectOf(t, f, map[string]string{"dst": newestPipeline(f, "changed_at")})
	first, _, err := runIn(t, f, newest)
	succeeded(t, first, err)

	addVersions(f, "(N'b1', N'v1', NULL), (N'c1', N'v1', NULL), (N'c1', N'v2', '2026-01-02')")
	result, _, err := runIn(t, f, newest)
	p := failedPipeline(t, result, err, engine.FailCheckFailed)
	says(t, p.Error.Message, "changed_at", "2 rows hold NULL", "newest", "nothing was written")
	if p.CheckMS != nil || p.LoadMS != nil {
		t.Errorf("the pipeline run got further than its check: %+v", p)
	}
	if got := notes(f); got != "a1=v1" {
		t.Errorf("the target holds %s, want it as it was, a1=v1", got)
	}

	// Changing what repeated keys do needs no full refresh.
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE note = N'v2'")
	for _, written := range []string{"duplicate_keys: fail\n", ""} {
		dir := projectOf(t, f, map[string]string{"dst": strings.Replace(newestPipeline(f, "changed_at"), "duplicate_keys: newest\n", written, 1)})
		loaded, _, err := runIn(t, f, dir)
		p := succeeded(t, loaded, err)
		if got := notes(f); got != "a1=v1 b1=v1 c1=v1" || p.Watermark.Reason != engine.ReadFromRecord {
			t.Errorf("with %q the target holds %s, read for %s; want a1=v1 b1=v1 c1=v1, for %s", written, got, p.Watermark.Reason, engine.ReadFromRecord)
		}
	}
}

// A row dated more than a day ahead of scoot's clock would be the newest of its
// key on every run, so it fails the pipeline run under newest before anything
// is sent, on a first run, a later one and a full refresh, whether its key has
// other rows or not. A row less than a day ahead loads, and so does a far one
// under fail (#286, section 3, rule 3).
func TestADateFarAheadFailsUnderNewestAndLoadsUnderFail(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	const far = "(N'a1', N'v9', '2062-01-01'), (N'b1', N'v9', '2062-01-02'), (N'c1', N'v9', '2062-01-03'), (N'd1', N'v9', '2062-01-04'), (N'e1', N'v9', '2062-01-05'), (N'f1', N'v9', '2062-01-06'), (N'g1', N'v9', '2062-01-06')"
	versions(f, "(N'a1', N'v1', '2026-01-01'), "+far)
	dir := projectOf(t, f, map[string]string{"dst": newestPipeline(f, "changed_at")})
	fails := func(when string, result engine.RunResult, err error) {
		t.Helper()
		p := failedPipeline(t, result, err, engine.FailCheckFailed)
		says(t, p.Error.Message, "changed_at", "7 rows hold a date more than a day ahead of scoot's clock", "newest", "nothing was written",
			"2062-01-01 00:00:00, 2062-01-02 00:00:00, 2062-01-03 00:00:00, 2062-01-04 00:00:00, 2062-01-05 00:00:00, …")
		if strings.Contains(p.Error.Message, "2062-01-06") {
			t.Errorf("%s: the message shows more than five dates: %s", when, p.Error.Message)
		}
		if p.CheckMS != nil || p.LoadMS != nil || p.ApplyMS != nil || p.RowsInserted != nil {
			t.Errorf("%s: the pipeline run got further than its check: %+v", when, p)
		}
		if exists(t, f, "scoot_load_dst") {
			t.Errorf("%s: the load table is there", when)
		}
	}
	result, _, err := runIn(t, f, dir)
	fails("a first run", result, err)
	if exists(t, f, "dst") {
		t.Error("the failed first run made the target")
	}

	f.Exec("DELETE FROM " + f.Table("src") + " WHERE note = N'v9'")
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	before := loadStateOf(f, "dst")
	addVersions(f, far)
	unchanged := func(when string) {
		t.Helper()
		if got := notes(f); got != "a1=v1" {
			t.Errorf("%s: the target holds %s, want it as it was, a1=v1", when, got)
		}
		if got := loadStateOf(f, "dst"); strings.Join(got, "\n") != strings.Join(before, "\n") {
			t.Errorf("%s: the load state is %q, want it as it was, %q", when, got, before)
		}
	}
	result, _, err = runIn(t, f, dir)
	fails("a later run", result, err)
	unchanged("a later run")
	result, _, err = refresh(t, f, dir)
	fails("a full refresh", result, err)
	unchanged("a full refresh")

	// A row with no value and one dated far ahead are both said.
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE note = N'v9' AND code <> N'a1'")
	addVersions(f, "(N'h1', N'v1', NULL)")
	result, _, err = runIn(t, f, dir)
	p := failedPipeline(t, result, err, engine.FailCheckFailed)
	says(t, p.Error.Message, "1 row holds NULL", "1 row holds a date more than a day ahead", "2062-01-01 00:00:00")
	unchanged("with a NULL beside it")

	// Less than a day ahead is an ordinary date.
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE note = N'v9' OR changed_at IS NULL")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (N'a1', N'v2', DATEADD(hour, 23, SYSUTCDATETIME()))")
	near, _, err := runIn(t, f, dir)
	succeeded(t, near, err)
	if got := notes(f); got != "a1=v2" {
		t.Errorf("the target holds %s, want a1=v2", got)
	}

	// An hour past the limit is not, and without newest it loads as before.
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (N'i1', N'v1', DATEADD(hour, 25, SYSUTCDATETIME()))")
	result, _, err = runIn(t, f, dir)
	p = failedPipeline(t, result, err, engine.FailCheckFailed)
	says(t, p.Error.Message, "1 row holds a date more than a day ahead")
	plain := projectOf(t, f, map[string]string{"dst": strings.Replace(newestPipeline(f, "changed_at"), "duplicate_keys: newest\n", "", 1)})
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE note = N'v1' AND code = N'a1'")
	loaded, sink, err := runIn(t, f, plain)
	succeeded(t, loaded, err)
	if got := notes(f); got != "a1=v2 i1=v1" {
		t.Errorf("the target holds %s, want a1=v2 i1=v1", got)
	}
	says(t, closing(t, sink), "will be read again on every run: 1 dated more than a day ahead")
}

// A number has no limit: one far above the others is the newest of its key.
func TestANumberFarAboveTheOthersIsLoadedUnderNewest(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (code nvarchar(10) NOT NULL, note nvarchar(5) NOT NULL, mark bigint NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (N'a1', N'v1', 1), (N'a1', N'v2', 999999999999999999)")
	result, _, err := runIn(t, f, projectOf(t, f, map[string]string{"dst": newestPipeline(f, "mark")}))
	succeeded(t, result, err)
	if got := notes(f); got != "a1=v2" {
		t.Errorf("the target holds %s, want a1=v2", got)
	}
}

// The limit is of the source's value, before an override rounds it to a time
// under the limit or makes it text.
func TestADateFarAheadFailsUnderNewestWhateverAnOverrideMakesOfIt(t *testing.T) {
	t.Parallel()
	for _, override := range []string{"date", "varchar(30)"} {
		t.Run(override, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			// Just past the limit, which as a date is midnight and may be
			// under it.
			versions(f, "(N'a1', N'v1', '2026-01-01')")
			f.Exec("INSERT INTO " + f.Table("src") + " VALUES (N'b1', N'v1', DATEADD(minute, 24 * 60 + 30, SYSUTCDATETIME()))")
			dir := projectOf(t, f, map[string]string{"dst": newestPipeline(f, "changed_at") + "columns:\n  changed_at:\n    type: " + override + "\n"})
			result, _, err := runIn(t, f, dir)
			p := failedPipeline(t, result, err, engine.FailCheckFailed)
			says(t, p.Error.Message, "1 row holds a date more than a day ahead")
			if exists(t, f, "dst") {
				t.Error("the failed first run made the target")
			}
		})
	}
}

// The same from Oracle, by a date and a timestamp of nine digits, which is
// staged as the text Oracle prints, also under an override that rounds it.
func TestADateFarAheadFromOracleFailsUnderNewest(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	pipelines := map[string]string{}
	for name, c := range map[string]struct{ typ, columns string }{
		"by_date":    {"DATE", ""},
		"by_time":    {"TIMESTAMP(9)", ""},
		"by_rounded": {"TIMESTAMP(9)", "columns:\n  mark:\n    type: date\n"},
	} {
		table := o.CreateTable("SRC_"+strings.ToUpper(name), "CODE NUMBER(9) NOT NULL, NOTE VARCHAR2(5) NOT NULL, MARK "+c.typ)
		o.Exec("INSERT INTO " + table + " VALUES (1, 'v1', DATE '2026-01-01')")
		o.Exec("INSERT INTO " + table + " VALUES (2, 'v1', DATE '2062-01-01')")
		pipelines[name] = "source: ora\ntable: " + table + "\ntarget: " + f.Table(name) + "\nstrategy: merge\nkey: [code]\nwatermark: mark\nduplicate_keys: newest\n" + c.columns
	}
	dir, vars := oracleProject(t, f, o, pipelines)
	result, err := oracleRun(t, vars, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range result.Pipelines {
		if p.Error == nil || p.Error.Code != engine.FailCheckFailed {
			t.Errorf("%s: %+v, want a failed check", p.Pipeline, p.Error)
			continue
		}
		says(t, p.Error.Message, "1 row holds a date more than a day ahead", "2062-01-01")
		if exists(t, f, p.Pipeline) {
			t.Errorf("%s: the failed first run made the target", p.Pipeline)
		}
	}
}

// What is newest is decided by the source's value, as the watermark is: an
// override of the column can round two values to one, or to a type of another
// order. The target has the declared columns and no other, however the load
// table reaches it.
func TestTheNewestRowIsToldByTheSourcesValueUnderAnOverride(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		column, override string
		// Two values in order, and the greater as the target holds it.
		older, newer, held string
	}{
		"rounded":  {"datetime2(3)", "datetime2(0)", "'2026-01-02T10:00:00.100'", "'2026-01-02T10:00:00.200'", "2026-01-02 10:00:00"},
		"to text":  {"int", "varchar(10)", "9", "10", "10"},
		"as it is": {"int", "int", "9", "10", "10"},
	} {
		for _, index := range []string{"", "clustered_index: [code]\n"} {
			t.Run(strings.TrimSpace(name+" "+strings.TrimSuffix(index, "\n")), func(t *testing.T) {
				t.Parallel()
				f := testdb.New(t)
				f.Exec("CREATE TABLE " + f.Table("src") + " (code nvarchar(10) NOT NULL, mark " + c.column + " NULL, note nvarchar(5) NOT NULL)")
				fill := func() {
					f.Exec(fmt.Sprintf("DELETE FROM %s; INSERT INTO %[1]s (code, mark, note) VALUES (N'a1', %s, N'v2'), (N'a1', %s, N'v1'), (N'b1', %[3]s, N'v1')", f.Table("src"), c.newer, c.older))
				}
				fill()
				dir := projectOf(t, f, map[string]string{"dst": newestPipeline(f, "mark") + index + "columns:\n  mark:\n    type: " + c.override + "\n"})
				// An empty want is not checked.
				check := func(when string, result engine.RunResult, err error, want string, columns int) {
					t.Helper()
					if got := summary(succeeded(t, result, err)); want != "" && got != want {
						t.Errorf("%s: change summary = %s, want %s", when, got, want)
					}
					if got := notes(f); got != "a1=v2 b1=v1" {
						t.Errorf("%s: the target holds %s, want a1=v2 b1=v1", when, got)
					}
					if got := columnsOf(t, f, "dst"); len(got) != columns {
						t.Errorf("%s: the target's columns are %q, want %d of them", when, got, columns)
					}
					if got := mssql.String(one(t, f, "SELECT CONVERT(nvarchar(40), mark, 120) FROM "+f.Table("dst")+" WHERE code = N'a1'")); got != c.held {
						t.Errorf("%s: the target holds the mark %s, want %s", when, got, c.held)
					}
				}
				first, _, err := runIn(t, f, dir)
				check("a first run", first, err, "3 2 0 null", 3)
				later, _, err := runIn(t, f, dir)
				check("a later run", later, err, "1 1 1 null", 3)
				again, _, err := refresh(t, f, dir)
				check("a full refresh", again, err, "3 2 2 null", 3)
				// The table a switch goes into was changed in place.
				f.Exec("ALTER TABLE " + f.Table("src") + " ADD extra int NULL")
				added, _, err := runIn(t, f, dir)
				check("an added column", added, err, "", 4)
				before := objectID(t, f, "dst")
				last, _, err := refresh(t, f, dir)
				check("a full refresh after it", last, err, "3 2 2 null", 4)
				if objectID(t, f, "dst") != before {
					t.Error("the full refresh replaced the table, where nothing of its definition changed")
				}
			})
		}
	}
}

// A rowversion rises at every change of a row, so of the versions of a key the
// one written last is the newest.
func TestTheNewestRowByARowversionIsTheOneWrittenLast(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (code nvarchar(10) NOT NULL, note nvarchar(5) NOT NULL, ver rowversion)")
	insert := func(rows string) { f.Exec("INSERT INTO " + f.Table("src") + " (code, note) VALUES " + rows) }
	insert("(N'a1', N'v1')")
	insert("(N'b1', N'v1')")
	insert("(N'a1', N'v2')")
	dir := projectOf(t, f, map[string]string{"dst": newestPipeline(f, "ver")})
	first, _, err := runIn(t, f, dir)
	if got := summary(succeeded(t, first, err)); got != "3 2 0 null" || notes(f) != "a1=v2 b1=v1" {
		t.Errorf("a first run: change summary %s, and the target holds %s", got, notes(f))
	}
	f.Exec("UPDATE " + f.Table("src") + " SET note = N'v3' WHERE note = N'v1' AND code = N'a1'")
	later, _, err := runIn(t, f, dir)
	if got := summary(succeeded(t, later, err)); got != "2 1 1 null" || notes(f) != "a1=v3 b1=v1" {
		t.Errorf("a later run: change summary %s, and the target holds %s", got, notes(f))
	}
}

// The same from Oracle, by a number, a date and a timestamp of nine digits,
// which is staged as the text Oracle prints; the last also under an override
// that rounds it.
func TestTheNewestRowOfEachKeyIsLoadedFromOracle(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	at := func(text string) string { return "TO_TIMESTAMP('" + text + "', 'YYYY-MM-DD HH24:MI:SS.FF9')" }
	pipelines := map[string]string{}
	for name, c := range map[string]struct{ typ, older, newer, columns string }{
		"by_number":  {"NUMBER", "-2.5", "-2.25", ""},
		"by_date":    {"DATE", at("2026-12-20 09:59:59.0"), at("2026-12-20 10:00:00.0"), ""},
		"by_time":    {"TIMESTAMP(9)", at("2026-12-20 10:00:00.123455999"), at("2026-12-20 10:00:00.123456000"), ""},
		"by_rounded": {"TIMESTAMP(9)", at("2026-12-20 10:00:00.123455999"), at("2026-12-20 10:00:00.123456000"), "columns:\n  mark:\n    type: datetime2(0)\n"},
	} {
		table := o.CreateTable("SRC_"+strings.ToUpper(name), "CODE NUMBER(9) NOT NULL, NOTE VARCHAR2(5) NOT NULL, MARK "+c.typ)
		for _, row := range []string{"1, 'v2', " + c.newer, "1, 'v1', " + c.older, "2, 'v1', " + c.older} {
			o.Exec("INSERT INTO " + table + " VALUES (" + row + ")")
		}
		pipelines[name] = "source: ora\ntable: " + table + "\ntarget: " + f.Table(name) + "\nstrategy: merge\nkey: [code]\nwatermark: mark\nduplicate_keys: newest\n" + c.columns
	}
	dir, vars := oracleProject(t, f, o, pipelines)
	result, err := oracleRun(t, vars, dir)
	everySucceeded(t, result, err)
	for _, p := range result.Pipelines {
		var got []string
		for _, r := range f.Query("SELECT CONCAT(CODE, N'=', NOTE) AS r FROM " + f.Table(p.Pipeline) + " ORDER BY CODE") {
			got = append(got, mssql.String(r[0]))
		}
		if held := strings.Join(got, " "); summary(p) != "3 2 0 null" || held != "1=v2 2=v1" {
			t.Errorf("%s: change summary %s, and the target holds %s; want 3 2 0 null and 1=v2 2=v1", p.Pipeline, summary(p), held)
		}
	}
}
