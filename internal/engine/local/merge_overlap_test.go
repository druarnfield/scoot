package local_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// overlapPipeline is a merge by id past the watermark column, from an overlap
// below it; without one when the overlap is empty.
func overlapPipeline(f *testdb.Fixture, table, target, watermark, overlap string) string {
	text := watermarkPipeline(f, table, target, watermark)
	if overlap != "" {
		text += "overlap: " + overlap + "\n"
	}
	return text
}

// overlappedType is one type a watermark can be of, with an overlap and
// values around where it ends. first is the lowest value the overlap covers,
// and missed the greatest it does not.
type overlappedType struct {
	typ, overlap, greatest string
	first, missed          string
	// from is where the second read starts, as plan and run say it.
	from string
	// late is how late the rows of the second run are: how many, and how far
	// below the watermark the furthest is.
	late string
	// all is set for an overlap that reaches past the least value of the
	// type: nothing is missed, and missed is that least value.
	all bool
}

// overlapOfEachType runs a pipeline for each type twice. Between the runs two
// rows are committed late, one inside the overlap and one just below it: the
// second run loads the first and not the other.
func overlapOfEachType(t *testing.T, f *testdb.Fixture, types []overlappedType, insert func(i, id int, value string), run func() engine.RunResult) {
	t.Helper()
	succeed := func(when string) []engine.PipelineResult {
		t.Helper()
		pipelines := run().Pipelines
		for i, p := range pipelines {
			if p.Error != nil {
				t.Fatalf("%s: %s: %s: %s", types[i].typ, when, p.Error.Code, p.Error.Message)
			}
		}
		return pipelines
	}
	for i, c := range types {
		insert(i, 1, c.greatest)
	}
	succeed("the first run")
	for i, c := range types {
		insert(i, 2, c.first)
		insert(i, 3, c.missed)
	}
	for i, p := range succeed("the second run") {
		c := types[i]
		w := p.Watermark
		if w == nil || w.ReadsFrom == nil || w.Overlap == nil {
			t.Fatalf("%s less %s: the run says %+v, want a start and the overlap", c.typ, c.overlap, w)
		}
		if *w.ReadsFrom != c.from || w.Reason != engine.ReadFromRecord || *w.Overlap != c.overlap {
			t.Errorf("%s less %s: the run says %s, with the overlap %s; want it to read from %s", c.typ, c.overlap, startOf(w.PlanWatermark), *w.Overlap, c.from)
		}
		if got := late(w.LateRows, w.FurthestLate); got != c.late {
			t.Errorf("%s less %s: late rows %s, want %s", c.typ, c.overlap, got, c.late)
		}
		want := "1a 2a"
		if c.all {
			want = "1a 2a 3a"
		}
		if got := idsIn(f, fmt.Sprintf("dst_%02d", i)); got != want {
			t.Errorf("%s less %s: the target holds %s, want %s", c.typ, c.overlap, got, want)
		}
	}
}

func TestAnOverlapCatchesLateRowsOnEverySQLServerType(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	types := []overlappedType{
		{typ: "tinyint", overlap: "5", greatest: "17", late: "1 by 5", first: "12", missed: "11", from: "12"},
		{typ: "tinyint", overlap: "100", greatest: "7", late: "2 by 7", first: "1", missed: "0", from: "0", all: true},
		{typ: "smallint", overlap: "5", greatest: "-7", late: "1 by 5", first: "-12", missed: "-13", from: "-12"},
		{typ: "int", overlap: "100", greatest: "50", late: "1 by 100", first: "-50", missed: "-51", from: "-50"},
		{typ: "int", overlap: "100", greatest: "-2147483600", late: "2 by 48", first: "-2147483640", missed: "-2147483648", from: "-2147483648", all: true},
		{typ: "bigint", overlap: "999999", greatest: "9223372036854775807", late: "1 by 999999", first: "9223372036853775808", missed: "9223372036853775807", from: "9223372036853775808"},
		{typ: "decimal(38,10)", overlap: "8", greatest: "1234567890123456789012345678.0000000001", late: "1 by 8", first: "1234567890123456789012345670.0000000001",
			missed: "1234567890123456789012345670.0000000000", from: "1234567890123456789012345670.0000000001"},
		{typ: "numeric(5,2)", overlap: "2", greatest: "-1.51", late: "1 by 2", first: "-3.51", missed: "-3.52", from: "-3.51"},
		{typ: "numeric(5,2)", overlap: "999999", greatest: "1", late: "2 by 1000.99", first: "0", missed: "-999.99", from: "-999.99", all: true},
		{typ: "money", overlap: "1", greatest: "0.25", late: "1 by 1", first: "-0.75", missed: "-0.7501", from: "-0.7500"},
		{typ: "smallmoney", overlap: "1", greatest: "1.2345", late: "1 by 1", first: "0.2345", missed: "0.2344", from: "0.2345"},
		{typ: "date", overlap: "2 days", greatest: "'2026-12-20'", late: "1 by 172800", first: "'2026-12-18'", missed: "'2026-12-17'", from: "2026-12-18 00:00:00.000000"},
		// Part of a day takes in the whole of it.
		{typ: "date", overlap: "2 hours", greatest: "'2026-12-20'", late: "1 by 86400", first: "'2026-12-19'", missed: "'2026-12-18'", from: "2026-12-19 00:00:00.000000"},
		{typ: "date", overlap: "999999 days", greatest: "'2026-12-20'", late: "2 by 63933321600", first: "'0001-01-02'", missed: "'0001-01-01'", from: "0001-01-01 00:00:00.000000", all: true},
		{typ: "smalldatetime", overlap: "90 minutes", greatest: "'2026-12-20T10:00:00'", late: "1 by 5400", first: "'2026-12-20T08:30:00'", missed: "'2026-12-20T08:29:00'", from: "2026-12-20 08:30:00.000000"},
		{typ: "smalldatetime", overlap: "999999 days", greatest: "'2026-12-20T10:00:00'", late: "2 by 4006749600", first: "'1900-01-02'", missed: "'1900-01-01'", from: "1900-01-01 00:00:00.000000", all: true},
		{typ: "datetime", overlap: "2 hours", greatest: "'2026-12-20T10:00:00.007'", late: "1 by 7200", first: "'2026-12-20T08:00:00.007'", missed: "'2026-12-20T08:00:00.003'", from: "2026-12-20 08:00:00.006666"},
		{typ: "datetime", overlap: "999999 days", greatest: "'2026-12-20T10:00:00'", late: "2 by 8645565600", first: "'1753-01-02'", missed: "'1753-01-01'", from: "1753-01-01 00:00:00.000000", all: true},
		{typ: "datetime2(0)", overlap: "1 day", greatest: "'2026-03-01T10:00:00'", late: "1 by 86400", first: "'2026-02-28T10:00:00'", missed: "'2026-02-28T09:59:59'", from: "2026-02-28 10:00:00.000000"},
		{typ: "datetime2(6)", overlap: "2 hours", greatest: "'2026-12-20T10:00:00.123456'", late: "1 by 7200", first: "'2026-12-20T08:00:00.123456'", missed: "'2026-12-20T08:00:00.123455'", from: "2026-12-20 08:00:00.123456"},
		{typ: "datetime2(7)", overlap: "2 hours", greatest: "'2026-12-20T10:00:00.1234567'", late: "1 by 7200", first: "'2026-12-20T08:00:00.1234560'", missed: "'2026-12-20T08:00:00.1234559'", from: "2026-12-20 08:00:00.123456"},
	}
	pipelines := map[string]string{}
	table := func(i int) string { return fmt.Sprintf("src_%02d", i) }
	for i, c := range types {
		f.Exec("CREATE TABLE " + f.Table(table(i)) + " (id int NOT NULL, note nvarchar(5) NOT NULL, mark " + c.typ + " NULL)")
		pipelines[fmt.Sprintf("dst_%02d", i)] = overlapPipeline(f, table(i), fmt.Sprintf("dst_%02d", i), "mark", c.overlap)
	}
	dir := projectOf(t, f, pipelines)
	overlapOfEachType(t, f, types,
		func(i, id int, value string) {
			f.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, N'a', %s)", f.Table(table(i)), id, value))
		},
		func() engine.RunResult {
			result, _, err := runIn(t, f, dir)
			if err != nil {
				t.Fatal(err)
			}
			return result
		})
}

func TestAnOverlapCatchesLateRowsOnEveryOracleType(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	at := func(text string) string { return "TO_TIMESTAMP('" + text + "', 'YYYY-MM-DD HH24:MI:SS.FF9')" }
	types := []overlappedType{
		{typ: "NUMBER(10)", overlap: "100", greatest: "50", late: "1 by 100", first: "-50", missed: "-51", from: "-50"},
		{typ: "NUMBER(10,2)", overlap: "2", greatest: "-1.51", late: "1 by 2", first: "-3.51", missed: "-3.52", from: "-3.51"},
		{typ: "NUMBER(10,-2)", overlap: "100", greatest: "1200", late: "1 by 100", first: "1100", missed: "1000", from: "1100"},
		{typ: "NUMBER(38)", overlap: "5", greatest: "-99999999999999999999999999999999999997", late: "2 by 2", first: "-99999999999999999999999999999999999998",
			missed: "-99999999999999999999999999999999999999", from: "-99999999999999999999999999999999999999", all: true},
		// Rounded up as it is read: a row half of the last place below the
		// start is inside the overlap all the same.
		{typ: "NUMBER", overlap: "1", greatest: "2.00000000006", late: "1 by 1", first: "1.00000000006", missed: "1.00000000004", from: "1.0000000001"},
		{typ: "DATE", overlap: "2 hours", greatest: at("2026-12-20 01:00:00.0"), late: "1 by 7200", first: at("2026-12-19 23:00:00.0"), missed: at("2026-12-19 22:59:59.0"), from: "2026-12-19 23:00:00.000000"},
		{typ: "DATE", overlap: "999999 days", greatest: at("2026-12-20 01:00:00.0"), late: "2 by 63933325200", first: at("0001-01-02 00:00:00.0"), missed: at("0001-01-01 00:00:00.0"), from: "0001-01-01 00:00:00.000000", all: true},
		{typ: "TIMESTAMP(6)", overlap: "3 days", greatest: at("2026-12-20 10:00:00.123456"), late: "1 by 259200", first: at("2026-12-17 10:00:00.123456"), missed: at("2026-12-17 10:00:00.123455"), from: "2026-12-17 10:00:00.123456"},
		{typ: "TIMESTAMP(9)", overlap: "30 minutes", greatest: at("2026-12-20 10:00:00.123456789"), late: "1 by 1800", first: at("2026-12-20 09:30:00.123456000"), missed: at("2026-12-20 09:30:00.123455999"), from: "2026-12-20 09:30:00.123456"},
	}
	pipelines := map[string]string{}
	var tables []string
	for i, c := range types {
		table := o.CreateTable(fmt.Sprintf("SRC_%02d", i), "ID NUMBER(9) NOT NULL, NOTE VARCHAR2(5) NOT NULL, MARK "+c.typ)
		tables = append(tables, table)
		name := fmt.Sprintf("dst_%02d", i)
		pipelines[name] = "source: ora\ntable: " + table + "\ntarget: " + f.Table(name) + "\nstrategy: merge\nkey: [id]\nwatermark: mark\noverlap: " + c.overlap + "\n"
	}
	dir, vars := oracleProject(t, f, o, pipelines)
	overlapOfEachType(t, f, types,
		func(i, id int, value string) {
			o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, 'a', %s)", tables[i], id, value))
		},
		func() engine.RunResult {
			result, err := oracleRun(t, vars, dir)
			if err != nil {
				t.Fatal(err)
			}
			return result
		})
}

// An Oracle transaction that is open while a run extracts holds a row the run
// cannot see, and commits it below the watermark. Inside the overlap the next
// run loads it; without one, or later than it, the row is lost in silence.
func TestAnOracleRowCommittedAfterTheExtractIsLoadedInsideTheOverlap(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("SRC", "ID NUMBER(9) NOT NULL, NOTE VARCHAR2(5) NOT NULL, CHANGED_AT DATE NOT NULL")
	insert := func(id int, at string) string {
		return fmt.Sprintf("INSERT INTO %s VALUES (%d, 'a', TO_DATE('%s', 'YYYY-MM-DD HH24:MI'))", table, id, at)
	}
	pipelines := map[string]string{}
	for name, overlap := range map[string]string{"lapped": "overlap: 2 hours\n", "plain": ""} {
		pipelines[name] = "source: ora\ntable: " + table + "\ntarget: " + f.Table(name) + "\nstrategy: merge\nkey: [id]\nwatermark: changed_at\n" + overlap
	}
	dir, vars := oracleProject(t, f, o, pipelines)
	run := func(lapped, plain string) {
		t.Helper()
		result, err := oracleRun(t, vars, dir)
		if err != nil || outcomes(result) != "lapped:succeeded plain:succeeded" {
			t.Fatalf("%s, %v; want both to succeed", reasons(result), err)
		}
		if got := idsIn(f, "lapped"); got != lapped {
			t.Errorf("with an overlap the target holds %s, want %s", got, lapped)
		}
		if got := idsIn(f, "plain"); got != plain {
			t.Errorf("without an overlap the target holds %s, want %s", got, plain)
		}
	}
	o.Exec(insert(1, "2026-12-19 10:00"))
	inside := o.ExecOpen(insert(2, "2026-12-20 08:30"))
	later := o.ExecOpen(insert(3, "2026-12-20 07:30"))
	o.Exec(insert(4, "2026-12-20 10:00"))
	run("1a 4a", "1a 4a")
	inside()
	later()
	o.Exec(insert(5, "2026-12-20 11:00"))
	run("1a 2a 4a 5a", "1a 4a 5a")
}

// The overlap may be added, widened, narrowed and taken out between runs:
// nothing stops, nothing warns of the change, nothing of it is recorded, and widening it
// for one run loads the rows that were later than it.
func TestTheOverlapMayChangeBetweenRuns(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-10T10:00:00')")
	const recorded = "2026-01-10 10:00:00.000000"
	id := 1
	run := func(overlap, late, from, want string) {
		t.Helper()
		if late != "" {
			id++
			f.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, N'a', '%s')", f.Table("src"), id, late))
		}
		dir := projectOf(t, f, map[string]string{"dst": overlapPipeline(f, "src", "dst", "changed_at", overlap)})
		plan, err := planIn(t, f, dir)
		if err != nil {
			t.Fatal(err)
		}
		entry := planned(t, plan, "dst")
		if entry.Watermark == nil || startOf(*entry.Watermark) != from || len(entry.Warnings) != 0 {
			t.Errorf("overlap %q: the plan says %+v, with the warnings %+v; want %s", overlap, entry.Watermark, entry.Warnings, from)
		}
		result, sink, err := runIn(t, f, dir)
		if w := succeeded(t, result, err).Watermark; w == nil || startOf(w.PlanWatermark) != from {
			t.Errorf("overlap %q: the run says %+v, want %s", overlap, w, from)
		}
		for _, ev := range sink.list {
			if ev.Level == engine.LevelWarn && !strings.Contains(ev.Message, "below the watermark") {
				t.Errorf("overlap %q: a warning: %s", overlap, ev.Message)
			}
		}
		if got := idsIn(f, "dst"); got != want {
			t.Errorf("overlap %q: the target holds %s, want %s", overlap, got, want)
		}
		if got := loadStateOf(f, "dst"); len(got) != 1 || strings.Contains(got[0], "overlap") || watermarkOf(t, f, "dst") != recorded {
			t.Errorf("overlap %q: the load state is %q, want the value %s and nothing of the overlap", overlap, got, recorded)
		}
	}
	start := func(from string) string {
		return "changed_at recorded " + recorded + " from " + from + ": record"
	}
	run("", "", "changed_at recorded null from null: first_run", "1a")
	run("2 hours", "2026-01-10T08:00:00", start("2026-01-10 08:00:00.000000"), "1a 2a")
	run("1 hour", "2026-01-10T08:59:59", start("2026-01-10 09:00:00.000000"), "1a 2a")
	run("", "2026-01-10T09:59:59", start(recorded), "1a 2a")
	run("1 day", "2026-01-09T10:00:00", start("2026-01-09 10:00:00.000000"), "1a 2a 3a 4a 5a")
	run("30 minutes", "", start("2026-01-10 09:30:00.000000"), "1a 2a 3a 4a 5a")
}

// With the newest row deleted at the source, the greatest value of an extract
// that reads below the watermark is lower than the one recorded, and it is
// recorded. Rows committed at or past it are still read.
func TestTheWatermarkGoesDownWhenTheNewestRowIsDeletedInsideTheOverlap(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-02T09:00:00'), (2, N'a', '2026-01-02T10:00:00')")
	dir := projectOf(t, f, map[string]string{"dst": overlapPipeline(f, "src", "dst", "changed_at", "2 hours")})
	for _, step := range []struct{ change, watermark, held string }{
		{"", "2026-01-02 10:00:00.000000", "1a 2a"},
		{"DELETE FROM " + f.Table("src") + " WHERE id = 2", "2026-01-02 09:00:00.000000", "1a 2a"},
		{"INSERT INTO " + f.Table("src") + " VALUES (3, N'a', '2026-01-02T09:30:00')", "2026-01-02 09:30:00.000000", "1a 2a 3a"},
	} {
		if step.change != "" {
			f.Exec(step.change)
		}
		result, _, err := runIn(t, f, dir)
		succeeded(t, result, err)
		if got := watermarkOf(t, f, "dst"); got != step.watermark {
			t.Errorf("after %q the watermark is %s, want %s", step.change, got, step.watermark)
		}
		if got := idsIn(f, "dst"); got != step.held {
			t.Errorf("after %q the target holds %s, want %s", step.change, got, step.held)
		}
	}
}

// An overlap that does not fit the watermark's column blocks in plan and
// fails in run, before anything is made, and both say what fits.
func TestAnOverlapThatDoesNotFitTheWatermarkIsRefused(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, changed_at datetime2(3) NULL, ver rowversion)")
	for _, c := range []struct{ watermark, overlap, says string }{
		{"id", "2 hours", "give a whole number alone, such as 100"},
		{"changed_at", "100", "give a whole number of minutes, hours or days, such as 2 hours"},
		{"ver", "100", "a rowversion takes no overlap, so take overlap out"},
		{"ver", "2 hours", "a rowversion takes no overlap, so take overlap out"},
	} {
		dir := projectOf(t, f, map[string]string{"dst": overlapPipeline(f, "src", "dst", c.watermark, c.overlap)})
		plan, run := blockedAndFailed(t, f, dir, "dst", engine.BlockInvalidWatermark)
		if run != plan || !strings.Contains(run, c.says) {
			t.Errorf("an overlap of %s on %s: run says %q and plan %q, want both to say %q", c.overlap, c.watermark, run, plan, c.says)
		}
	}
}
