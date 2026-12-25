package local_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// rereadFrom runs the project in dir as a reread from a value, and checks that
// plan said beforehand where it would start.
func rereadFrom(t *testing.T, f *testdb.Fixture, dir, value string) (engine.RunResult, *events, error) {
	t.Helper()
	req := engine.RunRequest{ProjectDir: dir, RereadFrom: value}
	plan, err := planOf(t, f, engine.PlanRequest(req))
	if err != nil {
		t.Fatal(err)
	}
	result, sink, err := runWith(t, env(f.Env()), req, nil)
	if err == nil && len(plan.Pipelines) == 1 && len(result.Pipelines) == 1 {
		planned, ran := plan.Pipelines[0], result.Pipelines[0]
		if (planned.Watermark == nil) != (ran.Watermark == nil) || ran.Watermark != nil && startOf(*planned.Watermark) != startOf(ran.Watermark.PlanWatermark) {
			t.Errorf("plan says the read is %+v, and the run %+v", planned.Watermark, ran.Watermark)
		}
		if planned.Block != nil && (ran.Error == nil || ran.Error.Code != planned.Block.Code || ran.Error.Message != planned.Block.Message) {
			t.Errorf("plan says %+v, and the run %+v", planned.Block, ran.Error)
		}
	}
	return result, sink, err
}

// A reread from a value reads and merges the rows from it on, itself included,
// with no overlap taken off, and leaves those below it as they are. It records
// the greatest value it read, which the next ordinary run goes on from. It
// counts no late row, and the record shows a reread and where it started
// (#286, section 8).
func TestARereadFromAValueReadsFromItOn(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		typ, overlap string
		// values are those of rows 1 to 6; row 4 comes late.
		values [6]string
		// from is the value of row 3, as it is given and as it is recorded, and
		// greatest that of row 6.
		from, start, greatest string
	}{
		"a date": {"datetime2(3)", "1 day", [6]string{"'2026-01-01'", "'2026-01-09T23:59:59.999'", "'2026-01-10'", "'2026-01-11'", "'2026-01-20'", "'2026-01-21'"},
			"2026-01-10", "2026-01-10 00:00:00.000000", "2026-01-21 00:00:00.000000"},
		"a number": {"decimal(9,2)", "5", [6]string{"1", "99.99", "100", "101", "200", "201"}, "100", "100.00", "201.00"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, note nvarchar(5) NOT NULL, mark " + c.typ + " NULL)")
			insert := func(id int) {
				f.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, N'a', %s)", f.Table("src"), id, c.values[id-1]))
			}
			for _, id := range []int{1, 2, 3, 5, 6} {
				insert(id)
			}
			dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "mark") + "overlap: " + c.overlap + "\nprotected: true\n"})
			first, _, err := runIn(t, f, dir)
			succeeded(t, first, err)
			// Every row changes without moving its mark, and row 5 is purged.
			f.Exec("UPDATE " + f.Table("src") + " SET note = N'b'; DELETE FROM " + f.Table("src") + " WHERE id = 5")
			insert(4)

			result, sink, err := rereadFrom(t, f, dir, c.from)
			p := succeeded(t, result, err)
			if got := idsIn(f, "dst"); got != "1a 2a 3b 4a 5a 6b" {
				t.Errorf("the target holds %s, want 1a 2a 3b 4a 5a 6b", got)
			}
			if got, want := startOf(p.Watermark.PlanWatermark), "mark recorded "+c.greatest+" from "+c.start+": reread"; got != want || summary(p) != "3 3 2 null" {
				t.Errorf("read %s, with the change summary %s; want %s and 3 3 2 null", got, summary(p), want)
			}
			if !result.Reread || result.RereadFrom == nil || *result.RereadFrom != c.from || result.FullRefresh || p.Watermark.LateRows != nil {
				t.Errorf("the result: %+v, late rows %v", result, p.Watermark.LateRows)
			}
			says(t, saidOfReread(t, sink, "dst"), "this run reads "+f.Table("src")+" again from ", "would have started at ")
			if warned := warningsIn(sink); len(warned) != 0 {
				t.Errorf("warned %q", warned)
			}
			if got, want := readShown(t, f, dir, result.RunID, "dst"), "from "+c.start+" to "+c.greatest+": reread"; got != want {
				t.Errorf("status shows %q, want %q", got, want)
			}
			if status, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: result.RunID}); err != nil || !status.Run.Reread {
				t.Errorf("status does not say that a reread was asked for: %v", err)
			}
			if got := watermarkOf(t, f, "dst"); got != c.greatest {
				t.Errorf("%s is recorded, want %s", got, c.greatest)
			}

			f.Exec("UPDATE " + f.Table("src") + " SET note = N'c' WHERE id = 6")
			next, _, err := runIn(t, f, dir)
			if p := succeeded(t, next, err); p.Watermark.Reason != engine.ReadFromRecord || summary(p) != "1 1 1 null" || idsIn(f, "dst") != "1a 2a 3b 4a 5a 6c" {
				t.Errorf("the next run: %s, change summary %s, the target holds %s", startOf(p.Watermark.PlanWatermark), summary(p), idsIn(f, "dst"))
			}
		})
	}
}

// A rowversion is given as status shows it. The rows from it on are read,
// though none has changed.
func TestARereadFromARowversion(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, note nvarchar(5) NOT NULL, ver rowversion)")
	for id := 1; id <= 4; id++ {
		f.Exec(fmt.Sprintf("INSERT INTO %s (id, note) VALUES (%d, N'a')", f.Table("src"), id))
	}
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "ver")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	recorded := watermarkOf(t, f, "dst")
	third := mssql.String(one(t, f, "SELECT CONVERT(nvarchar(20), CAST(ver AS binary(8)), 2) FROM "+f.Table("src")+" WHERE id = 3"))
	// The target loses what it held, so that what is read again shows.
	f.Exec("UPDATE " + f.Table("dst") + " SET note = N'lost'")

	result, _, err := rereadFrom(t, f, dir, third)
	p := succeeded(t, result, err)
	if summary(p) != "2 2 2 null" || idsIn(f, "dst") != "1lost 2lost 3a 4a" {
		t.Errorf("change summary %s, and the target holds %s; want 2 2 2 null and 1lost 2lost 3a 4a", summary(p), idsIn(f, "dst"))
	}
	if got := watermarkOf(t, f, "dst"); got != recorded {
		t.Errorf("%s is recorded, want %s", got, recorded)
	}
	next, _, err := runIn(t, f, dir)
	if got := summary(succeeded(t, next, err)); got != "1 1 1 null" {
		t.Errorf("the next run's change summary = %s, want 1 1 1 null", got)
	}
	past, _, err := rereadFrom(t, f, dir, "FFFFFFFFFFFFFFFF")
	says(t, failedPipeline(t, past, err, engine.BlockRereadRefused).Error.Message, "FFFFFFFFFFFFFFFF is past "+recorded)
}

// The same from a table and from a query of Oracle, whose columns are
// described by what they are read as.
func TestARereadFromAValueOnOracle(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("SRC", "ID NUMBER(9) NOT NULL, NOTE VARCHAR2(5) NOT NULL, D DATE NOT NULL, N NUMBER NOT NULL")
	for id := 1; id <= 4; id++ {
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, 'a', TO_DATE('2026-01-0%d 10:00:0%d', 'YYYY-MM-DD HH24:MI:SS'), %d.5)", table, id, id, id, id))
	}
	merge := func(name, reads, watermark string) string {
		return "source: ora\n" + reads + "\ntarget: " + f.Table(name) + "\nstrategy: merge\nkey: [id]\nwatermark: " + watermark + "\n"
	}
	query := "query: SELECT * FROM " + table
	froms := map[string][2]string{
		"a_date": {"2026-01-03 10:00:03", "2026-01-03 10:00:03.000000"}, "b_number": {"3.5", "3.5000000000"},
		"c_query_date": {"2026-01-03 10:00:03", "2026-01-03 10:00:03.000000"}, "d_query_number": {"3.5", "3.5000000000"},
	}
	dir, vars := oracleProject(t, f, o, map[string]string{
		"a_date": merge("a_date", "table: "+table, "D"), "b_number": merge("b_number", "table: "+table, "N"),
		"c_query_date": merge("c_query_date", query, "D"), "d_query_number": merge("d_query_number", query, "N"),
	})
	first, err := oracleRun(t, vars, dir)
	if err != nil || first.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("%v, %s", err, reasons(first))
	}
	o.Exec("UPDATE " + table + " SET note = 'b'")
	for name, from := range froms {
		result, _, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: dir, Select: []string{name}, RereadFrom: from[0]}, nil)
		p := succeeded(t, result, err)
		if got := idsIn(f, name); got != "1a 2a 3b 4b" || *p.Watermark.ReadsFrom != from[1] {
			t.Errorf("%s: read from %s and the target holds %s, want from %s and 1a 2a 3b 4b", name, *p.Watermark.ReadsFrom, got, from[1])
		}
	}
}

// With no row from the value on, nothing says what the greatest value of the
// rows below it is, so the record stays as it was.
func TestARereadFromAValueThatFindsNoRowKeepsTheWatermark(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01'), (2, N'a', '2026-01-05')")
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE id = 2")
	result, _, err := rereadFrom(t, f, dir, "2026-01-03")
	succeeded(t, result, err)
	if got := watermarkOf(t, f, "dst"); got != "2026-01-05 00:00:00.000000" || idsIn(f, "dst") != "1a 2a" {
		t.Errorf("%s is recorded and the target holds %s, want 2026-01-05 00:00:00.000000 and 1a 2a", got, idsIn(f, "dst"))
	}
}

// Where a read from a value would miss rows in silence, plan blocks the
// pipeline and run fails it, in the same words, with the target and the record
// as they were and nothing read.
func TestARereadFromAValueThatWouldMissRowsChangesNothing(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		value string
		// change makes the case out of a target that a run has loaded.
		change func(t *testing.T, f *testdb.Fixture, dir string)
		code   engine.PipelineErrorCode
		says   []string
	}{
		"later than the start": {"2026-01-04 00:00:00.001", func(*testing.T, *testdb.Fixture, string) {}, engine.BlockRereadRefused,
			[]string{"is past 2026-01-04 00:00", "the watermark 2026-01-05 00:00 less 1 day", "give 2026-01-04 00:00 or a value before it"}},
		"a value of another form": {"05/01/2026", func(*testing.T, *testdb.Fixture, string) {}, engine.BlockRereadRefused,
			[]string{"changed_at is datetime2(3)", "give a date and time with at most 3 decimals of a second", "such as 2026-01-04 00:00"}},
		"nothing recorded": {"2026-01-01", func(_ *testing.T, f *testdb.Fixture, _ string) {
			f.Exec("DELETE FROM _scoot.load_state WHERE project = N'" + f.Project + "'")
		}, engine.BlockRereadRefused, []string{"no watermark is recorded", "run without --reread-from"}},
		"another column": {"2026-01-01", func(t *testing.T, f *testdb.Fixture, dir string) {
			writePipeline(t, dir, "dst", watermarkPipeline(f, "src", "dst", "made_at"))
		}, engine.BlockRereadRefused, []string{"is of changed_at", "run without --reread-from"}},
		"another family": {"1", func(t *testing.T, f *testdb.Fixture, dir string) {
			writePipeline(t, dir, "dst", watermarkPipeline(f, "src", "dst", "changed_at"))
			f.Exec("ALTER TABLE " + f.Table("src") + " DROP COLUMN changed_at")
			f.Exec("ALTER TABLE " + f.Table("src") + " ADD changed_at int NULL")
		}, engine.BlockDefinitionChangeNeedsFullRefresh, []string{"--full-refresh"}},
		"an added column": {"2026-01-01", func(_ *testing.T, f *testdb.Fixture, _ string) {
			f.Exec("ALTER TABLE " + f.Table("src") + " ADD region nvarchar(8) NULL")
		}, engine.BlockRereadRefused, []string{"column region is new", "run without --reread-from"}},
		"a damaged record": {"2026-01-01", func(_ *testing.T, f *testdb.Fixture, _ string) {
			f.Exec("UPDATE _scoot.load_state SET format = 9 WHERE project = N'" + f.Project + "'")
		}, engine.BlockLoadStateDamaged, []string{"format 9", "run with --reread,"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NULL, made_at datetime2(3) NULL)")
			f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'a', '2026-01-01', '2026-01-01'), (2, N'a', '2026-01-05', '2026-01-05')")
			dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at") + "overlap: 1 day\n"})
			first, _, err := runIn(t, f, dir)
			succeeded(t, first, err)
			f.Exec("UPDATE " + f.Table("src") + " SET note = N'b'")
			c.change(t, f, dir)
			before := loadStateOf(f, "dst")

			result, _, err := rereadFrom(t, f, dir, c.value)
			p := failedPipeline(t, result, err, c.code)
			says(t, p.Error.Message, c.says...)
			if p.RowsExtracted != nil {
				t.Errorf("%d rows were read, want none", *p.RowsExtracted)
			}
			if got := loadStateOf(f, "dst"); !reflect.DeepEqual(got, before) || idsIn(f, "dst") != "1a 2a" {
				t.Errorf("the load state is %q and the target holds %s, want both as they were", got, idsIn(f, "dst"))
			}
		})
	}
}

// What the files alone rule out is refused as a whole by plan and by run, and
// no run is recorded.
func TestARereadFromAValueThatIsRefusedRecordsNothing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01')")
	dir := projectOf(t, f, map[string]string{
		"a_merge": watermarkPipeline(f, "src", "a_merge", "changed_at"), "b_merge": watermarkPipeline(f, "src", "b_merge", "changed_at"),
		"c_plain": mergePipeline(f, "src", "c_plain", "id"), "d_log": appendPipeline(f, "src", "d_log"), "e_full": fullPipeline(f, "src", "e_full"),
	})
	first, _, err := runIn(t, f, dir)
	if err != nil || first.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("%v, %s", err, reasons(first))
	}
	recorded := func() string {
		runs := mssql.Int(one(t, f, "SELECT COUNT(*) FROM _scoot.runs WHERE project = N'"+f.Project+"'"))
		return fmt.Sprint(runs, loadStateOf(f, "a_merge"), loadStateOf(f, "b_merge"))
	}
	before := recorded()
	for name, c := range map[string]struct {
		req  engine.RunRequest
		says []string
	}{
		"two pipelines":       {engine.RunRequest{Select: []string{"a_merge", "b_merge"}}, []string{"2 are selected (a_merge, b_merge)", "--select"}},
		"no watermark":        {engine.RunRequest{Select: []string{"c_plain"}}, []string{"c_plain declares no watermark"}},
		"an append pipeline":  {engine.RunRequest{Select: []string{"d_log"}}, []string{"d_log is an append pipeline"}},
		"a full pipeline":     {engine.RunRequest{Select: []string{"e_full"}}, []string{"e_full is a full pipeline"}},
		"with a full refresh": {engine.RunRequest{Select: []string{"a_merge"}, FullRefresh: true}, []string{"--reread-from and --full-refresh do not go together"}},
		"with a reread":       {engine.RunRequest{Select: []string{"a_merge"}, Reread: true}, []string{"--reread and --reread-from do not go together"}},
	} {
		c.req.ProjectDir, c.req.RereadFrom = dir, "2026-01-01"
		_, planErr := planOf(t, f, engine.PlanRequest(c.req))
		result, _, runErr := runWith(t, env(f.Env()), c.req, nil)
		for by, err := range map[string]error{"plan": planErr, "run": runErr} {
			if message := engineError(t, err, engine.CodeRereadRefused).Message; err.Error() != planErr.Error() {
				t.Errorf("%s: %s says %q, and plan %v", name, by, message, planErr)
			} else {
				says(t, message, c.says...)
			}
		}
		if result.RunID != "" || recorded() != before {
			t.Errorf("%s: %+v, and there is %s, want %s", name, result, recorded(), before)
		}
	}
}

// A reread from a value has not seen every key of the source, so it does not
// replace a row by a key that is equal only as the target compares, on a
// protected pipeline and where the newest row of a key is kept too.
func TestARereadFromAValueStillStopsOnAKeyWrittenAnotherWay(t *testing.T) {
	t.Parallel()
	for name, pipeline := range map[string]func(*testdb.Fixture) string{
		"a merge": func(f *testdb.Fixture) string {
			return mergePipeline(f, "src", "dst", "code") + "watermark: changed_at\nprotected: true\n"
		},
		"the newest kept": func(f *testdb.Fixture) string { return newestPipeline(f, "changed_at") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			dir := changesCase(t, f, pipeline(f))
			before := loadStateOf(f, "dst")
			result, _, err := rereadFrom(t, f, dir, "2026-01-01")
			says(t, failedPipeline(t, result, err, engine.FailCheckFailed).Error.Message, "code 'A1' would replace code 'a1'", "run with --reread,")
			if got := loadStateOf(f, "dst"); !reflect.DeepEqual(got, before) || notes(f) != "a1=v1 b1=v1" {
				t.Errorf("the load state is %q and the target holds %s, want both as they were", got, notes(f))
			}
		})
	}
}

// Under a used run key the pipeline is skipped, whatever value is given.
func TestARereadFromAValueUnderAUsedRunKeyIsSkipped(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01')")
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at")})
	for i, want := range []string{"dst:succeeded", "dst:skipped"} {
		result, _, err := keyed(t, f, dir, "monday", func(req *engine.RunRequest) { req.RereadFrom = strings.Repeat("2027-01-01", i) })
		if err != nil || outcomes(result) != want {
			t.Fatalf("run %d: %v, %s; want %s", i+1, err, reasons(result), want)
		}
	}
}
