package local_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// watermarkPipeline is a merge by id of a table, past the watermark column.
func watermarkPipeline(f *testdb.Fixture, table, target, watermark string) string {
	return mergePipeline(f, table, target, "id") + "watermark: " + watermark + "\n"
}

// loadStateOf is the load state recorded for a target of the fixture, a line
// for each kind: the kind, the format, the document and the pipeline and run
// that wrote it.
func loadStateOf(f *testdb.Fixture, target string) []string {
	rows := f.Query("SELECT CONCAT(kind, N' ', format, N' ', document, N' ', pipeline, N' ', run_id) AS r FROM _scoot.load_state WHERE project = N'" + f.Project +
		"' AND target = LOWER(N'" + testdb.Database() + "." + f.Table(target) + "') ORDER BY kind")
	out := []string{}
	for _, r := range rows {
		out = append(out, mssql.String(r[0]))
	}
	return out
}

// watermarkOf is the value recorded as a target's watermark: none for a
// record with no value, and no record where there is none.
func watermarkOf(t *testing.T, f *testdb.Fixture, target string) string {
	t.Helper()
	rows := f.Query("SELECT ISNULL(JSON_VALUE(document, '$.value'), N'none') AS v FROM _scoot.load_state WHERE kind = N'watermark' AND project = N'" + f.Project +
		"' AND target = LOWER(N'" + testdb.Database() + "." + f.Table(target) + "')")
	switch len(rows) {
	case 0:
		return "no record"
	case 1:
		return mssql.String(rows[0][0])
	}
	t.Fatalf("%d watermarks are recorded for %s", len(rows), target)
	return ""
}

// idsIn is every id a target holds, with its note, in order.
func idsIn(f *testdb.Fixture, target string) string {
	var out []string
	for _, r := range f.Query("SELECT CONCAT(id, note) AS r FROM " + f.Table(target) + " ORDER BY id") {
		out = append(out, mssql.String(r[0]))
	}
	return strings.Join(out, " ")
}

// watermarkedType is one type a watermark can be of, with three values in
// order: next is the least the type can hold after greatest, or close to it.
type watermarkedType struct {
	typ, below, greatest, next string
	// recorded is the greatest as the record holds it.
	recorded string
	// again is how many of the four rows at the end a third run reads: the one
	// at the watermark, and any that the read cannot tell from it.
	again int64
}

// tiesOfEachType runs a pipeline for each type three times and checks that
// each run reads the rows at or past the watermark and no other, and that the
// target ends with every row. exec is given a statement about the source's
// table of a type, by number, and a run is made by the function given.
func tiesOfEachType(t *testing.T, f *testdb.Fixture, types []watermarkedType, insert func(i, id int, note, value string), note func(i, id int, note string), run func() engine.RunResult) {
	t.Helper()
	target := func(i int) string { return fmt.Sprintf("dst_%02d", i) }
	reads := func(when string, want func(watermarkedType) int64) {
		t.Helper()
		for i, p := range run().Pipelines {
			c := types[i]
			if p.Error != nil {
				t.Errorf("%s: %s: %s: %s", c.typ, when, p.Error.Code, p.Error.Message)
				continue
			}
			if got := *p.RowsExtracted; got != want(c) {
				t.Errorf("%s: %s: read %d rows, want %d", c.typ, when, got, want(c))
			}
		}
	}
	for i, c := range types {
		insert(i, 1, "a", c.below)
		insert(i, 2, "a", c.greatest)
	}
	reads("the first run", func(watermarkedType) int64 { return 2 })
	for i, c := range types {
		if got := watermarkOf(t, f, target(i)); got != c.recorded {
			t.Errorf("%s: the watermark recorded is %s, want %s", c.typ, got, c.recorded)
		}
		// Row 1 changes and its watermark does not: it is not read. A row
		// committed late with the watermark's own value is, and the next.
		note(i, 1, "b")
		insert(i, 3, "a", c.greatest)
		insert(i, 4, "a", c.next)
	}
	reads("the second run", func(watermarkedType) int64 { return 3 })
	for i, c := range types {
		if got := idsIn(f, target(i)); got != "1a 2a 3a 4a" {
			t.Errorf("%s: the target holds %s, want 1a 2a 3a 4a", c.typ, got)
		}
	}
	reads("the third run", func(c watermarkedType) int64 { return c.again })
}

func TestAMergeReadsOnFromItsWatermarkOnEverySQLServerType(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	types := []watermarkedType{
		{"tinyint", "1", "7", "8", "7", 1},
		{"smallint", "-9", "-7", "-6", "-7", 1},
		{"int", "5", "10", "11", "10", 1},
		{"bigint", "5", "9223372036854775806", "9223372036854775807", "9223372036854775806", 1},
		{"decimal(38,10)", "2", "1234567890123456789012345678.0000000001", "1234567890123456789012345678.0000000002", "1234567890123456789012345678.0000000001", 1},
		{"numeric(9,2)", "-20", "-1.51", "-1.50", "-1.51", 1},
		{"decimal(5,5)", "-0.5", "0.5", "0.50001", "0.50000", 1},
		{"money", "1", "922337203685477.5806", "922337203685477.5807", "922337203685477.5806", 1},
		{"smallmoney", "1", "1.2345", "1.2346", "1.2345", 1},
		{"date", "'2026-12-01'", "'2026-12-20'", "'2026-12-21'", "2026-12-20 00:00:00.000000", 1},
		{"smalldatetime", "'2026-12-01T00:00:00'", "'2026-12-20T10:00:00'", "'2026-12-20T10:01:00'", "2026-12-20 10:00:00.000000", 1},
		// A datetime counts in 300ths of a second: .003 is .0033333.
		{"datetime", "'2026-12-01'", "'2026-12-20T10:00:00.003'", "'2026-12-20T10:00:00.007'", "2026-12-20 10:00:00.003333", 1},
		{"datetime2(0)", "'2026-12-01'", "'2026-12-20T10:00:00'", "'2026-12-20T10:00:01'", "2026-12-20 10:00:00.000000", 1},
		{"datetime2(3)", "'2026-12-01'", "'2026-12-20T10:00:00.123'", "'2026-12-20T10:00:00.124'", "2026-12-20 10:00:00.123000", 1},
		{"datetime2(6)", "'2026-12-01'", "'2026-12-20T10:00:00.123456'", "'2026-12-20T10:00:00.123457'", "2026-12-20 10:00:00.123456", 1},
		// The read cuts the seventh digit, so both values are one to scoot.
		{"datetime2(7)", "'2026-12-01'", "'2026-12-20T10:00:00.1234567'", "'2026-12-20T10:00:00.1234568'", "2026-12-20 10:00:00.123456", 3},
	}
	pipelines := map[string]string{}
	table := func(i int) string { return fmt.Sprintf("src_%02d", i) }
	for i, c := range types {
		f.Exec("CREATE TABLE " + f.Table(table(i)) + " (id int NOT NULL, note nvarchar(5) NOT NULL, [Mark of] " + c.typ + " NOT NULL)")
		pipelines[fmt.Sprintf("dst_%02d", i)] = watermarkPipeline(f, table(i), fmt.Sprintf("dst_%02d", i), "mark of")
	}
	dir := projectOf(t, f, pipelines)
	tiesOfEachType(t, f, types,
		func(i, id int, note, value string) {
			f.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, N'%s', %s)", f.Table(table(i)), id, note, value))
		},
		func(i, id int, note string) {
			f.Exec(fmt.Sprintf("UPDATE %s SET note = N'%s' WHERE id = %d", f.Table(table(i)), note, id))
		},
		func() engine.RunResult {
			result, _, err := runIn(t, f, dir)
			if err != nil {
				t.Fatal(err)
			}
			return result
		})
}

func TestAMergeReadsOnFromItsWatermarkOnEveryOracleType(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	at := func(text string) string { return "TO_TIMESTAMP('" + text + "', 'YYYY-MM-DD HH24:MI:SS.FF9')" }
	early := at("2026-12-01 00:00:00.0")
	types := []watermarkedType{
		{"NUMBER(10)", "5", "10", "11", "10", 1},
		{"NUMBER(38)", "5", "99999999999999999999999999999999999998", "99999999999999999999999999999999999999", "99999999999999999999999999999999999998", 1},
		{"NUMBER(10,2)", "-20", "-1.51", "-1.5", "-1.51", 1},
		{"NUMBER(10,-2)", "100", "1200", "1300", "1200", 1},
		{"NUMBER(*,3)", "1", "2.125", "2.126", "2.125", 1},
		{"NUMBER(5,5)", "-0.75", "-0.5", "-0.49999", "-0.50000", 1},
		// Read to ten places, and rounded up to them: the next row is below
		// the value recorded, and is read all the same.
		{"NUMBER", "1", "2.00000000006", "2.00000000007", "2.0000000001", 3},
		{"DATE", early, at("2026-12-20 10:00:00.0"), at("2026-12-20 10:00:01.0"), "2026-12-20 10:00:00.000000", 1},
		{"TIMESTAMP(0)", early, at("2026-12-20 10:00:00.0"), at("2026-12-20 10:00:01.0"), "2026-12-20 10:00:00.000000", 1},
		{"TIMESTAMP(3)", early, at("2026-12-20 10:00:00.123"), at("2026-12-20 10:00:00.124"), "2026-12-20 10:00:00.123000", 1},
		{"TIMESTAMP(6)", early, at("2026-12-20 10:00:00.123456"), at("2026-12-20 10:00:00.123457"), "2026-12-20 10:00:00.123456", 1},
		{"TIMESTAMP(9)", early, at("2026-12-20 10:00:00.123456788"), at("2026-12-20 10:00:00.123456789"), "2026-12-20 10:00:00.123456", 3},
	}
	pipelines := map[string]string{}
	var tables []string
	for i, c := range types {
		table := o.CreateTable(fmt.Sprintf("SRC_%02d", i), "ID NUMBER(9) NOT NULL, NOTE VARCHAR2(5) NOT NULL, MARK "+c.typ+" NOT NULL")
		tables = append(tables, table)
		name := fmt.Sprintf("dst_%02d", i)
		pipelines[name] = "source: ora\ntable: " + table + "\ntarget: " + f.Table(name) + "\nstrategy: merge\nkey: [id]\nwatermark: mark\n"
	}
	dir, vars := oracleProject(t, f, o, pipelines)
	tiesOfEachType(t, f, types,
		func(i, id int, note, value string) {
			o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, '%s', %s)", tables[i], id, note, value))
		},
		func(i, id int, note string) {
			o.Exec(fmt.Sprintf("UPDATE %s SET NOTE = '%s' WHERE ID = %d", tables[i], note, id))
		},
		func() engine.RunResult {
			result, err := oracleRun(t, vars, dir)
			if err != nil {
				t.Fatal(err)
			}
			return result
		})
}

// SQL Server gives a rowversion itself, a greater one at every change of a
// row: so a changed row is read, wherever it was.
func TestAMergeReadsOnFromARowversion(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, note nvarchar(5) NOT NULL, ver rowversion)")
	insert := func(id int) { f.Exec(fmt.Sprintf("INSERT INTO %s (id, note) VALUES (%d, N'a')", f.Table("src"), id)) }
	greatest := func() string {
		return mssql.String(one(t, f, "SELECT CONVERT(nvarchar(20), MAX(CAST(ver AS binary(8))), 2) FROM "+f.Table("src")))
	}
	for id := 1; id <= 3; id++ {
		insert(id)
	}
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "ver")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	if got, want := watermarkOf(t, f, "dst"), greatest(); got != want {
		t.Errorf("the watermark recorded is %s, want %s", got, want)
	}
	f.Exec("UPDATE " + f.Table("src") + " SET note = N'b' WHERE id = 1")
	insert(4)
	second, _, err := runIn(t, f, dir)
	// Row 3, at the watermark, and the two that changed; not row 2.
	if got := summary(succeeded(t, second, err)); got != "3 3 2 null" {
		t.Errorf("change summary = %s, want 3 3 2 null", got)
	}
	if got := idsIn(f, "dst"); got != "1b 2a 3a 4a" {
		t.Errorf("the target holds %s, want 1b 2a 3a 4a", got)
	}
	if got, want := watermarkOf(t, f, "dst"), greatest(); got != want {
		t.Errorf("the watermark recorded is %s, want %s", got, want)
	}
	third, _, err := runIn(t, f, dir)
	if got := summary(succeeded(t, third, err)); got != "1 1 1 null" {
		t.Errorf("with nothing new: change summary = %s, want 1 1 1 null", got)
	}
}

// changed makes the source of the tests below: rows of an id, a note and the
// time they changed, which can be NULL.
func changedRows(f *testdb.Fixture, rows string) {
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES " + rows)
}

// startOf is where a plan or a run says a read started, and why.
func startOf(w engine.PlanWatermark) string {
	show := func(v *string) string {
		if v == nil {
			return "null"
		}
		return *v
	}
	return fmt.Sprintf("%s recorded %s from %s: %s", w.Column, show(w.Recorded), show(w.ReadsFrom), w.Reason)
}

// Rows with no value in the watermark column and rows dated further ahead
// than a day are never the watermark and are read on every run, which the run
// counts and says. Plan, the result and the closing line say where each read
// starts and what was recorded.
func TestRowsNoWatermarkIsEverPastAreReadOnEveryRun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01T09:00:00'), (2, N'a', '2026-01-02T10:00:00'), (3, N'a', NULL), (4, N'a', '2062-01-02T10:00:00')")
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "CHANGED_AT")})
	const recorded = "2026-01-02 10:00:00.000000"
	check := func(plannedStart string, wantSummary, wantHeld, value string, closes ...string) {
		t.Helper()
		plan, err := planIn(t, f, dir)
		if err != nil {
			t.Fatal(err)
		}
		if w := planned(t, plan, "dst").Watermark; w == nil || startOf(*w) != plannedStart {
			t.Errorf("the plan says %+v, want %s", w, plannedStart)
		}
		result, sink, err := runIn(t, f, dir)
		p := succeeded(t, result, err)
		if got := summary(p); got != wantSummary {
			t.Errorf("change summary = %s, want %s", got, wantSummary)
		}
		w := p.Watermark
		if w == nil || startOf(w.PlanWatermark) != plannedStart || w.Value == nil || *w.Value != value || number(w.RowsWithoutValue) != "1" || number(w.RowsAhead) != "1" {
			t.Errorf("the result says %+v, want %s, %s recorded, and one row of each sort read again", w, plannedStart, value)
		}
		if got := idsIn(f, "dst"); got != wantHeld {
			t.Errorf("the target holds %s, want %s", got, wantHeld)
		}
		if got := watermarkOf(t, f, "dst"); got != value {
			t.Errorf("the watermark recorded is %s, want %s", got, value)
		}
		says(t, closing(t, sink), append(closes, "2 rows will be read again on every run: 1 with no value there, 1 dated more than a day ahead")...)
		for _, ev := range sink.list {
			if ev.Level == engine.LevelWarn {
				t.Errorf("a warning: %s", ev.Message)
			}
		}
	}
	check("changed_at recorded null from null: first_run", "4 4 0 null", "1a 2a 3a 4a", recorded, "the watermark on changed_at is 2026-01-02 10:00;")
	f.Exec("UPDATE " + f.Table("src") + " SET note = N'b'")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (5, N'b', '2026-01-02T10:00:00.001')")
	// Row 1 is below the watermark, and its change is not seen.
	check("changed_at recorded "+recorded+" from "+recorded+": record", "4 4 3 null", "1a 2b 3b 4b 5b", "2026-01-02 10:00:00.001000", "the watermark on changed_at is 2026-01-02 10:00:00.001;")
}

// The newest row deleted at the source leaves the watermark where it was, an
// extract with no row at all included, and every later row is still read.
func TestTheNewestRowDeletedAtTheSourceLosesNothing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01T09:00:00'), (2, N'a', '2026-01-02T10:00:00')")
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE id = 2")
	empty, sink, err := runIn(t, f, dir)
	if got := summary(succeeded(t, empty, err)); got != "0 0 0 null" {
		t.Errorf("change summary = %s, want zeros", got)
	}
	says(t, closing(t, sink), "the extract is empty", "the watermark on changed_at is 2026-01-02 10:00")
	if got := loadStateOf(f, "dst"); len(got) != 1 || !strings.HasSuffix(got[0], " dst "+empty.RunID) || !strings.Contains(got[0], `"value":"2026-01-02 10:00:00.000000"`) {
		t.Errorf("the load state is %q, want the value there was, written by the run %s", got, empty.RunID)
	}
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (3, N'a', '2026-01-02T10:00:00'), (4, N'a', '2026-01-03T10:00:00')")
	later, _, err := runIn(t, f, dir)
	succeeded(t, later, err)
	if got := idsIn(f, "dst"); got != "1a 2a 3a 4a" {
		t.Errorf("the target holds %s, want 1a 2a 3a 4a", got)
	}
}

// A run that found no value that could be the watermark records that there is
// none, and the next reads every row, with no warning.
func TestAnExtractWithNoUsableValueRecordsAWatermarkWithNone(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', NULL), (2, N'a', '2062-01-01')")
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at")})
	first, sink, err := runIn(t, f, dir)
	if w := succeeded(t, first, err).Watermark; w == nil || w.Value != nil {
		t.Errorf("the result says %+v, want no value", w)
	}
	says(t, closing(t, sink), "no row has given a watermark on changed_at yet")
	if got := watermarkOf(t, f, "dst"); got != "none" {
		t.Errorf("the watermark recorded is %s, want one with no value", got)
	}
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (3, N'a', '2020-01-01')")
	second, sink, err := runIn(t, f, dir)
	p := succeeded(t, second, err)
	if got := summary(p); got != "3 3 2 null" || p.Watermark.Reason != engine.ReadNoValueRecorded {
		t.Errorf("change summary = %s, read for %s; want every row, for %s", got, p.Watermark.Reason, engine.ReadNoValueRecorded)
	}
	for _, ev := range sink.list {
		if ev.Level == engine.LevelWarn {
			t.Errorf("a warning: %s", ev.Message)
		}
	}
}

// The watermark is taken before a column override rounds the column: rounded
// up, it would hide the rows up to it.
func TestAnOverrideThatRoundsTheWatermarkColumnHidesNoRow(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-02T10:00:00.600')")
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at") + "columns:\n  changed_at:\n    type: datetime2(0)\n"})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	if got := watermarkOf(t, f, "dst"); got != "2026-01-02 10:00:00.600000" {
		t.Errorf("the watermark recorded is %s, want the source's value", got)
	}
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (2, N'a', '2026-01-02T10:00:00.700')")
	second, _, err := runIn(t, f, dir)
	succeeded(t, second, err)
	if got := idsIn(f, "dst"); got != "1a 2a" {
		t.Errorf("the target holds %s, want 1a 2a", got)
	}
}

// Only a pipeline run that succeeds moves the watermark. The record belongs
// to the target: a renamed pipeline goes on from it, and a new target starts
// from nothing.
func TestTheWatermarkIsTheTargetsAndOnlyASuccessMovesIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01'), (2, N'a', '2026-01-02')")
	text := watermarkPipeline(f, "src", "dst", "changed_at")
	dir := projectOf(t, f, map[string]string{"dst": text})
	const key = "scheduled__2026-01-02"
	first, _, err := keyed(t, f, dir, key)
	succeeded(t, first, err)
	before := loadStateOf(f, "dst")
	if want := fmt.Sprintf(`watermark 1 {"column":"changed_at","family":"datetime","source_type":"datetime2(3)","value":"2026-01-02 00:00:00.000000","source":"src","reads":"%s"} dst %s`,
		f.Table("src"), first.RunID); !reflect.DeepEqual(before, []string{want}) {
		t.Fatalf("the load state is\n%q, want\n%q", before, want)
	}
	asItWas := func(when string) {
		t.Helper()
		if got := loadStateOf(f, "dst"); !slices.Equal(got, before) {
			t.Errorf("%s: the load state is %q, want it as it was, %q", when, got, before)
		}
	}

	// A key on two rows fails after the extract and the load.
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (3, N'a', '2026-01-03'), (3, N'b', '2026-01-03')")
	failed, _, err := runIn(t, f, dir)
	if w := failedPipeline(t, failed, err, engine.FailCheckFailed).Watermark; w == nil || w.Value != nil || w.ReadsFrom == nil {
		t.Errorf("the failed run says %+v, want where it started and no value", w)
	}
	asItWas("after a failed run")
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE note = N'b'")

	run := runCancelling(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event, cancel func()) {
		if is(ev, engine.EventStageFinished, "dst") && *ev.Stage == engine.StageExtract {
			cancel()
		}
	})
	if run.result.Outcome != engine.OutcomeInterrupted {
		t.Errorf("the run was never cancelled: %s", reasons(run.result))
	}
	asItWas("after a cancelled run")

	skipped, _, err := keyed(t, f, dir, key)
	if err != nil || outcomes(skipped) != "dst:skipped" {
		t.Errorf("under the run key: %s, %v; want it skipped", reasons(skipped), err)
	}
	asItWas("after a skipped run")

	renamed, _, err := runIn(t, f, projectOf(t, f, map[string]string{"orders": text}))
	if p := succeeded(t, renamed, err); summary(p) != "2 2 1 null" || p.Watermark.Reason != engine.ReadFromRecord {
		t.Errorf("a renamed pipeline: change summary %s, read for %s; want the rows from the record on", summary(p), p.Watermark.Reason)
	}
	if got := loadStateOf(f, "dst"); len(got) != 1 || !strings.HasSuffix(got[0], " orders "+renamed.RunID) {
		t.Errorf("after the renamed pipeline the load state is %q", got)
	}

	moved, _, err := runIn(t, f, projectOf(t, f, map[string]string{"orders": strings.Replace(text, f.Table("dst"), f.Table("other"), 1)}))
	if p := succeeded(t, moved, err); summary(p) != "3 3 0 null" || p.Watermark.Reason != engine.ReadFirstRun {
		t.Errorf("a new target: change summary %s, read for %s; want every row", summary(p), p.Watermark.Reason)
	}
	// So does a target whose table is gone, whatever is recorded for it.
	f.Exec("DROP TABLE " + f.Table("other"))
	again, _, err := runIn(t, f, projectOf(t, f, map[string]string{"orders": strings.Replace(text, f.Table("dst"), f.Table("other"), 1)}))
	if p := succeeded(t, again, err); summary(p) != "3 3 0 null" || p.Watermark.Reason != engine.ReadFirstRun {
		t.Errorf("a dropped target: change summary %s, read for %s; want every row", summary(p), p.Watermark.Reason)
	}
}

// A full refresh reads every row and records what it read, a lower value than
// before included. After a success of any other strategy, and of a merge that
// declares no watermark, none is left.
func TestAFullRefreshWritesTheWatermarkAnewAndAnotherStrategyRemovesIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01'), (2, N'a', '2026-01-02')")
	merge := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at")})
	load := func(dir string, run func(*testing.T, *testdb.Fixture, string) (engine.RunResult, *events, error), want string) engine.PipelineResult {
		t.Helper()
		result, _, err := run(t, f, dir)
		p := succeeded(t, result, err)
		if got := watermarkOf(t, f, "dst"); got != want {
			t.Errorf("the watermark recorded is %s, want %s", got, want)
		}
		return p
	}
	load(merge, runIn, "2026-01-02 00:00:00.000000")
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE id = 2")
	if got := planned(t, planRefresh(t, f, merge), "dst").Watermark; got == nil || startOf(*got) != "changed_at recorded null from null: full_refresh" {
		t.Errorf("the plan of a full refresh says %+v", got)
	}
	if p := load(merge, refresh, "2026-01-01 00:00:00.000000"); summary(p) != "1 1 2 null" || p.Watermark.Reason != engine.ReadFullRefresh {
		t.Errorf("the full refresh: change summary %s, read for %s", summary(p), p.Watermark.Reason)
	}
	if p := load(projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "id")}), runIn, "no record"); p.Watermark != nil {
		t.Errorf("a merge with no watermark says %+v", p.Watermark)
	}
	for _, other := range []string{
		appendPipeline(f, "src", "dst"), groupReplacePipeline(f, "src", "dst", "id"), fullPipeline(f, "src", "dst"),
	} {
		load(merge, refresh, "2026-01-01 00:00:00.000000")
		load(projectOf(t, f, map[string]string{"dst": other}), refresh, "no record")
	}
}

// A merge whose watermark is not recorded, or is recorded for another column,
// reads every row once and says why, in plan and in the run's log.
func TestAMissingWatermarkOrOneOfAnotherColumnReadsEveryRowOnce(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NULL, change_no bigint NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'a', '2026-01-01', 7), (2, N'a', '2026-01-02', 5)")
	first, _, err := runIn(t, f, projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "id")}))
	succeeded(t, first, err)
	for _, c := range []struct {
		column string
		reason engine.ReadReason
		value  string
		says   []string
	}{
		{"changed_at", engine.ReadWatermarkMissing, "2026-01-02 00:00:00.000000", []string{"no watermark is recorded for", "reads every row of " + f.Table("src") + " once"}},
		{"change_no", engine.ReadWatermarkChanged, "7", []string{"is of changed_at (datetime)", "declares change_no (number)", "reads every row"}},
	} {
		dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", c.column)})
		plan, err := planIn(t, f, dir)
		if err != nil {
			t.Fatal(err)
		}
		entry := planned(t, plan, "dst")
		if entry.Watermark == nil || entry.Watermark.Reason != c.reason || len(entry.Warnings) != 1 || entry.Warnings[0].Code != engine.WarnReadsEveryRow {
			t.Fatalf("%s: the plan says %+v, with the warnings %+v", c.column, entry.Watermark, entry.Warnings)
		}
		says(t, entry.Warnings[0].Message, c.says...)
		result, sink, err := runIn(t, f, dir)
		p := succeeded(t, result, err)
		if summary(p) != "2 2 2 null" || p.Watermark.Reason != c.reason || watermarkOf(t, f, "dst") != c.value {
			t.Errorf("%s: change summary %s, read for %s, and %s recorded", c.column, summary(p), p.Watermark.Reason, watermarkOf(t, f, "dst"))
		}
		var warned []string
		for _, ev := range sink.list {
			if ev.Level == engine.LevelWarn {
				warned = append(warned, ev.Message)
			}
		}
		if !slices.Equal(warned, []string{entry.Warnings[0].Message}) {
			t.Errorf("%s: the run warns %q, want what the plan warns", c.column, warned)
		}
		next, _, err := runIn(t, f, dir)
		if p := succeeded(t, next, err); summary(p) != "1 1 1 null" || p.Watermark.Reason != engine.ReadFromRecord {
			t.Errorf("%s: the run after: change summary %s, read for %s", c.column, summary(p), p.Watermark.Reason)
		}
	}
}

// A watermark column that is not in the extract, or of a type that cannot
// carry one, blocks in plan and fails in run, before anything is made.
func TestAWatermarkColumnThatIsMissingOrOfAnotherTypeIsRefused(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(20) NULL, ratio float NULL, at time(3) NULL)")
	for name, reason := range map[string]string{
		"edited": "column edited is not in the extract", "name": "column name is nvarchar(20)", "ratio": "column ratio is float", "at": "column at is time(3)",
	} {
		dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", name)})
		plan, run := blockedAndFailed(t, f, dir, "dst", engine.BlockInvalidWatermark)
		if run != plan || !strings.Contains(run, reason) {
			t.Errorf("a watermark on %s: run says %q and plan %q, want both to say %q", name, run, plan, reason)
		}
	}
}
