package local_test

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// planThenRun plans a project of the one pipeline dst and runs it, and checks
// that the two say the same of where the read starts and warn of the same.
// It returns the pipeline run and the warnings.
func planThenRun(t *testing.T, f *testdb.Fixture, dir string) (engine.PipelineResult, []string) {
	t.Helper()
	plan, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	entry := planned(t, plan, "dst")
	result, sink, err := runIn(t, f, dir)
	p := succeeded(t, result, err)
	switch {
	case (entry.Watermark == nil) != (p.Watermark == nil):
		t.Errorf("the plan says %+v, and the run %+v", entry.Watermark, p.Watermark)
	case p.Watermark != nil && startOf(*entry.Watermark) != startOf(p.Watermark.PlanWatermark):
		t.Errorf("the plan says %s, and the run %s", startOf(*entry.Watermark), startOf(p.Watermark.PlanWatermark))
	}
	said, warned := []string{}, []string{}
	for _, w := range entry.Warnings {
		if w.Code == engine.WarnReadsEveryRow {
			said = append(said, w.Message)
		}
	}
	for _, ev := range sink.list {
		if ev.Level == engine.LevelWarn {
			warned = append(warned, ev.Message)
		}
	}
	if !slices.Equal(said, warned) {
		t.Errorf("the plan warns %q, and the run %q", said, warned)
	}
	return p, warned
}

// A watermark moved to another column of its family reads every row once, on a
// protected pipeline as on any other. One that is dropped reads every row on
// every run, leaves no record and warns of nothing; declared again it starts
// anew (#286, section 7).
func TestAWatermarkThatIsMovedOrDroppedStopsNothing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, note nvarchar(5) NOT NULL, change_no bigint NOT NULL, seq int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'a', 7, 1), (2, N'a', 5, 2)")
	for _, step := range []struct {
		column  string
		reason  engine.ReadReason
		summary string
		value   string
	}{
		{"change_no", engine.ReadFirstRun, "2 2 0 null", "7"},
		{"seq", engine.ReadWatermarkChanged, "2 2 2 null", "2"},
		{"seq", engine.ReadFromRecord, "1 1 1 null", "2"},
		{"", "", "2 2 2 null", "no record"},
		{"", "", "2 2 2 null", "no record"},
		{"change_no", engine.ReadWatermarkMissing, "2 2 2 null", "7"},
	} {
		text := mergePipeline(f, "src", "dst", "id") + "protected: true\n"
		if step.column != "" {
			text = watermarkPipeline(f, "src", "dst", step.column) + "protected: true\n"
		}
		p, warned := planThenRun(t, f, projectOf(t, f, map[string]string{"dst": text}))
		reason := engine.ReadReason("")
		if p.Watermark != nil {
			reason = p.Watermark.Reason
		}
		if summary(p) != step.summary || reason != step.reason || watermarkOf(t, f, "dst") != step.value {
			t.Errorf("a watermark on %q: change summary %s, read for %q, %s recorded; want %+v", step.column, summary(p), reason, watermarkOf(t, f, "dst"), step)
		}
		if want := step.reason == engine.ReadWatermarkChanged || step.reason == engine.ReadWatermarkMissing; (len(warned) == 1) != want || len(warned) > 1 {
			t.Errorf("a watermark on %q, read for %q: warned %q", step.column, step.reason, warned)
		}
	}
}

// A column the extract gained is filled for every row the source still has,
// also those below the watermark, and the next run reads from the watermark
// again. An extract with no row adds no column, so the run after it still
// reads everything.
func TestAnAddedColumnIsFilledForRowsBelowTheWatermark(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01'), (2, N'a', '2026-01-02'), (3, N'a', '2026-01-03')")
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	// The source has purged row 1: the target keeps it, and it gets no value.
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE id = 1")
	f.Exec("ALTER TABLE " + f.Table("src") + " ADD region nvarchar(8) NULL")
	f.Exec("UPDATE " + f.Table("src") + " SET region = CONCAT(N'r', id)")
	f.Exec("SELECT * INTO " + f.Table("kept") + " FROM " + f.Table("src") + "; DELETE FROM " + f.Table("src"))

	const recorded = "2026-01-03 00:00:00.000000"
	for _, step := range []string{"0 0 0 null", "2 2 2 null"} {
		p, warned := planThenRun(t, f, dir)
		if got, want := startOf(p.Watermark.PlanWatermark), "changed_at recorded "+recorded+" from null: column_added"; got != want || summary(p) != step {
			t.Errorf("%s, with the change summary %s; want %s and %s", got, summary(p), want, step)
		}
		if len(warned) != 1 {
			t.Fatalf("warned %q, want one warning", warned)
		}
		says(t, warned[0], "column region is new to", "reads every row of "+f.Table("src")+" once")
		if got := watermarkOf(t, f, "dst"); got != recorded {
			t.Errorf("the watermark recorded is %s, want %s", got, recorded)
		}
		f.Exec("INSERT INTO " + f.Table("src") + " SELECT * FROM " + f.Table("kept"))
	}
	if got := mssql.String(one(t, f, "SELECT STRING_AGG(CONCAT(id, ISNULL(region, N'-')), N' ') WITHIN GROUP (ORDER BY id) FROM "+f.Table("dst"))); got != "1- 2r2 3r3" {
		t.Errorf("the target holds %s, want 1- 2r2 3r3", got)
	}
	f.Exec("DELETE FROM " + f.Table("src") + "; INSERT INTO " + f.Table("src") + " SELECT * FROM " + f.Table("kept"))
	if p, warned := planThenRun(t, f, dir); summary(p) != "1 1 1 null" || p.Watermark.Reason != engine.ReadFromRecord || len(warned) != 0 {
		t.Errorf("the run after: change summary %s, read for %s, warned %q", summary(p), p.Watermark.Reason, warned)
	}
}

// Load state this engine cannot read stops every strategy that builds on the
// rows the target holds, in plan and in run, with the target and the record as
// they were. A reread repairs it, on a protected pipeline too, but for an
// append, which only a full refresh clears; a full refresh clears any. A full
// pipeline goes on and clears it.
func TestDamagedLoadStateStopsAllButAFullPipeline(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		pipeline func(f *testdb.Fixture) string
		// repair is the run that clears the damage, and wayOut what the error
		// says of it; empty where the run goes on.
		repair func(*testing.T, *testdb.Fixture, string) (engine.RunResult, *events, error)
		wayOut string
	}{
		"merge past a watermark": {func(f *testdb.Fixture) string { return watermarkPipeline(f, "src", "dst", "changed_at") }, reread, "--reread"},
		"merge past a watermark, protected": {func(f *testdb.Fixture) string {
			return watermarkPipeline(f, "src", "dst", "changed_at") + "protected: true\n"
		}, reread, "--reread"},
		"merge past a watermark, by a full refresh": {func(f *testdb.Fixture) string { return watermarkPipeline(f, "src", "dst", "changed_at") }, refresh, "--reread"},
		"merge": {func(f *testdb.Fixture) string { return mergePipeline(f, "src", "dst", "id") }, reread, "--reread"},
		"group replace, protected": {func(f *testdb.Fixture) string {
			return groupReplacePipeline(f, "src", "dst", "id") + "protected: true\n"
		}, reread, "--reread"},
		"append": {func(f *testdb.Fixture) string { return appendPipeline(f, "src", "dst") }, refresh, "--full-refresh"},
		"full":   {func(f *testdb.Fixture) string { return fullPipeline(f, "src", "dst") }, runIn, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			changedRows(f, "(1, N'a', '2026-01-01'), (2, N'a', '2026-01-02')")
			dir := projectOf(t, f, map[string]string{"dst": c.pipeline(f)})
			first, _, err := runIn(t, f, dir)
			succeeded(t, first, err)
			healthy := loadStateOf(f, "dst")
			const document = `{"column":"changed_at","family":"datetime","source_type":"datetime2(3)","value":"2026-01-02 00:00:00.000000","source":"src","reads":"dbo.orders"}`
			for _, damage := range []struct{ kind, format, document, says string }{
				{"fingerprints", "1", "{}", `a record of the kind "fingerprints"`},
				{"watermark", "2", document, "format 2"},
				{"watermark", "1", "changed_at 2026-01-02", "not the JSON of format 1"},
			} {
				where := " WHERE project = N'" + f.Project + "' AND target = LOWER(N'" + testdb.Database() + "." + f.Table("dst") + "')"
				f.Exec("DELETE FROM _scoot.load_state" + where)
				f.Exec(fmt.Sprintf(`INSERT INTO _scoot.load_state (project, target, kind, format, document, pipeline, run_id, written_at)
SELECT project, target, N'%s', %s, N'%s', N'dst', N'%s', SYSUTCDATETIME() FROM _scoot.targets`+where, damage.kind, damage.format, damage.document, first.RunID))
				before := loadStateOf(f, "dst")
				if len(before) != 1 {
					t.Fatalf("the damaged load state is %q", before)
				}
				f.Exec("UPDATE " + f.Table("src") + " SET note = N'b'")
				if c.wayOut != "" {
					plan, err := planIn(t, f, dir)
					if err != nil {
						t.Fatal(err)
					}
					block := blockedBy(t, plan, "dst", engine.BlockLoadStateDamaged).Block
					result, _, err := runIn(t, f, dir)
					p := failedPipeline(t, result, err, engine.BlockLoadStateDamaged)
					if block == nil || block.Message != p.Error.Message {
						t.Errorf("run and plan say different things:\n run: %s\nplan: %+v", p.Error.Message, block)
					}
					says(t, p.Error.Message, damage.says, "is damaged", c.wayOut)
					if got := idsIn(f, "dst"); got != "1a 2a" {
						t.Errorf("%s: the target holds %s, want it as it was", damage.says, got)
					}
					if got := loadStateOf(f, "dst"); !reflect.DeepEqual(got, before) {
						t.Errorf("%s: the load state is %q, want it as it was, %q", damage.says, got, before)
					}
				}
				result, _, err := c.repair(t, f, dir)
				succeeded(t, result, err)
				if got := idsIn(f, "dst"); got != "1b 2b" {
					t.Errorf("%s: the target holds %s, want 1b 2b", damage.says, got)
				}
				if got := loadStateOf(f, "dst"); len(got) != len(healthy) || len(got) == 1 && !strings.HasSuffix(got[0], " dst "+result.RunID) {
					t.Errorf("%s: the load state is %q, want the damage cleared", damage.says, got)
				}
				f.Exec("UPDATE " + f.Table("src") + " SET note = N'a'; UPDATE " + f.Table("dst") + " SET note = N'a'")
			}
		})
	}
}

// changedType is a source column whose type changes within its family, with
// two values in order. pin is what an override makes of it in the target
// before and after.
type changedType struct {
	was, now, below, greatest, pin string
}

// readsOnAfterATypeChange runs a merge for each case, changes the type, and
// checks that the next run reads on from the watermark with no warning: the
// row it came from, one with the same value that no run has seen, and a later
// one, and not the row below. insertTie adds row 3 with row 2's value, retype
// changes the type of the source's table of a case, and insertNext adds row 4,
// past the others.
func readsOnAfterATypeChange(t *testing.T, f *testdb.Fixture, cases []changedType, insertTie, retype, insertNext func(i int), run func() (engine.RunResult, []string)) {
	t.Helper()
	name := func(i int) string { return fmt.Sprintf("dst_%02d", i) }
	what := func(i int) string { return cases[i].was + " " + cases[i].greatest + " to " + cases[i].now }
	first, _ := run()
	for i, p := range first.Pipelines {
		if p.Error != nil {
			t.Fatalf("%s: the first run: %s: %s", what(i), p.Error.Code, p.Error.Message)
		}
		insertTie(i)
		retype(i)
		insertNext(i)
	}
	second, warned := run()
	for i, p := range second.Pipelines {
		if p.Error != nil {
			t.Errorf("%s: %s: %s", what(i), p.Error.Code, p.Error.Message)
			continue
		}
		if *p.RowsExtracted != 3 || p.Watermark.Reason != engine.ReadFromRecord {
			t.Errorf("%s: read %d rows, for %s; want 3, from the record", what(i), *p.RowsExtracted, p.Watermark.Reason)
		}
		if got := mssql.String(one(t, f, "SELECT STRING_AGG(id, N' ') WITHIN GROUP (ORDER BY id) FROM "+f.Table(name(i)))); got != "1 2 3 4" {
			t.Errorf("%s: the target holds %s, want 1 2 3 4", what(i), got)
		}
	}
	if len(warned) > 0 {
		t.Errorf("the run warns %q", warned)
	}
}

// pinned is a merge past the column mark, with the type of mark in the target
// declared.
func pinned(source, table, target, pin string) string {
	return "source: " + source + "\ntable: " + table + "\ntarget: " + target +
		"\nstrategy: merge\nkey: [id]\nwatermark: mark\ncolumns:\n  mark:\n    type: " + pin + "\n"
}

func warningsIn(sink *events) []string {
	var warned []string
	for _, ev := range sink.list {
		if ev.Level == engine.LevelWarn {
			warned = append(warned, ev.Message)
		}
	}
	return warned
}

// A SQL Server column that changes type within its family, under an override
// that pins the target, loses no row and stops nothing.
func TestAMergeReadsOnWhenASQLServerWatermarkChangesTypeWithinItsFamily(t *testing.T) {
	t.Parallel()
	const day, number, money = "datetime2(6)", "decimal(38,10)", "decimal(38,4)"
	cases := []changedType{
		{"datetime", "datetime2(7)", "'2026-12-01'", "'2026-12-20T10:00:00.003'", day},
		{"datetime", "datetime2(3)", "'2026-12-01'", "'2026-12-20T10:00:00.007'", day},
		{"datetime", "datetime2(0)", "'2026-12-01'", "'2026-12-20T10:00:00.997'", day},
		{"datetime", "smalldatetime", "'2026-12-01'", "'2026-12-20T10:00:29.997'", day},
		{"datetime2(7)", "datetime2(6)", "'2026-12-01'", "'2026-12-20T10:00:00.1234567'", day},
		{"datetime2(7)", "datetime", "'2026-12-01'", "'2026-12-20T10:00:00.0049999'", day},
		{"datetime2(3)", "datetime2(0)", "'2026-12-01'", "'2026-12-20T10:00:00.400'", day},
		{"datetime2(3)", "date", "'2026-12-01'", "'2026-12-20T10:00:00.600'", day},
		{"date", "datetime", "'2026-12-01'", "'2026-12-20'", day},
		{"smalldatetime", "datetime2(3)", "'2026-12-01'", "'2026-12-20T10:01:00'", day},
		{"int", "bigint", "5", "10", number},
		{"int", "decimal(9,2)", "5", "10", number},
		{"bigint", "tinyint", "5", "200", number},
		// The server cuts a decimal on its way to an int, and rounds a money.
		{"decimal(9,2)", "int", "-20", "-1.51", number},
		{"decimal(9,2)", "int", "1", "10.99", number},
		{"decimal(9,3)", "numeric(9,1)", "1", "10.149", number},
		{"money", "int", "1", "10.4999", money},
		{"smallmoney", "decimal(9,1)", "1", "10.2499", money},
	}
	readsOnAfterASQLServerTypeChange(t, cases, pinned)
}

// pipelineOf writes the pipeline that merges a table past its column mark,
// with mark's type in the target declared.
type pipelineOf func(source, table, target, pin string) string

// readsOnAfterASQLServerTypeChange makes a table of SQL Server for each case,
// merges it by the pipeline given, and changes mark's type.
func readsOnAfterASQLServerTypeChange(t *testing.T, cases []changedType, pipeline pipelineOf) {
	t.Helper()
	const day = "datetime2(6)"
	f := testdb.New(t)
	table := func(i int) string { return f.Table(fmt.Sprintf("src_%02d", i)) }
	pipelines := map[string]string{}
	for i, c := range cases {
		f.Exec("CREATE TABLE " + table(i) + " (id int NOT NULL, mark " + c.was + " NOT NULL)")
		f.Exec(fmt.Sprintf("INSERT INTO %s VALUES (1, %s), (2, %s)", table(i), c.below, c.greatest))
		name := fmt.Sprintf("dst_%02d", i)
		pipelines[name] = pipeline("src", table(i), f.Table(name), c.pin)
	}
	dir := projectOf(t, f, pipelines)
	readsOnAfterATypeChange(t, f, cases,
		func(i int) { f.Exec("INSERT INTO " + table(i) + " SELECT 3, mark FROM " + table(i) + " WHERE id = 2") },
		func(i int) { f.Exec("ALTER TABLE " + table(i) + " ALTER COLUMN mark " + cases[i].now + " NOT NULL") },
		func(i int) {
			next := "mark + 10"
			if cases[i].pin == day {
				next = "DATEADD(day, 1, mark)"
			}
			f.Exec("INSERT INTO " + table(i) + " SELECT 4, " + next + " FROM " + table(i) + " WHERE id = 2")
		},
		func() (engine.RunResult, []string) {
			result, sink, err := runIn(t, f, dir)
			if err != nil {
				t.Fatal(err)
			}
			return result, warningsIn(sink)
		})
}

// Below compatibility level 130 a datetime becomes a datetime2 by its three
// printed decimals, so .0033333 is .0030000, which is below the value recorded.
func TestAMergeReadsOnFromADatetimeUnderAnOldCompatibilityLevel(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	old := testdb.NewDatabase(t)
	exec := func(tsql string) {
		t.Helper()
		if _, err := old.Exec(context.Background(), tsql); err != nil {
			t.Fatal(err)
		}
	}
	exec("ALTER DATABASE CURRENT SET COMPATIBILITY_LEVEL = 120")
	exec("CREATE TABLE dbo.src (id int NOT NULL, mark datetime NOT NULL)")
	exec("INSERT INTO dbo.src VALUES (1, '2026-12-01'), (2, '2026-12-20T10:00:00.003')")
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":    f.ProjectFile(),
		"sources/old.yaml":      strings.Replace(f.SourceFile(), "database: "+testdb.Database()+"\n", "database: "+old.Database()+"\n", 1),
		"pipelines/dst_00.yaml": pinned("old", "dbo.src", f.Table("dst_00"), "datetime2(6)"),
	})
	readsOnAfterATypeChange(t, f, []changedType{{was: "datetime", now: "datetime2(7)", greatest: ".003"}},
		func(int) { exec("INSERT INTO dbo.src SELECT 3, mark FROM dbo.src WHERE id = 2") },
		func(int) { exec("ALTER TABLE dbo.src ALTER COLUMN mark datetime2(7) NOT NULL") },
		func(int) { exec("INSERT INTO dbo.src SELECT 4, DATEADD(day, 1, mark) FROM dbo.src WHERE id = 2") },
		func() (engine.RunResult, []string) {
			result, sink, err := runIn(t, f, dir)
			if err != nil {
				t.Fatal(err)
			}
			return result, warningsIn(sink)
		})
}

// The same on Oracle, which has no change of type for a column with values
// that would lose some: the column is made anew, as a table that is rebuilt
// has it.
func TestAMergeReadsOnWhenAnOracleWatermarkChangesTypeWithinItsFamily(t *testing.T) {
	t.Parallel()
	const day, number = "datetime2(6)", "decimal(38,10)"
	at := func(text string) string { return "TO_TIMESTAMP('" + text + "', 'YYYY-MM-DD HH24:MI:SS.FF9')" }
	early := at("2026-12-01 00:00:00.0")
	cases := []changedType{
		{"NUMBER(10,2)", "NUMBER(10)", "1", "10.49", number},
		{"NUMBER(10,2)", "NUMBER(10)", "-20", "-1.51", number},
		{"NUMBER(10)", "NUMBER(12,3)", "1", "10", number},
		{"NUMBER(10)", "NUMBER(10,-2)", "100", "1249", number},
		{"NUMBER(10,2)", "NUMBER", "1", "10.49", number},
		{"NUMBER(10,3)", "NUMBER(*,1)", "1", "10.449", number},
		// Rounded up as it is read, to 2.0005; three places make 2.000 of the
		// source's own value.
		{"NUMBER", "NUMBER(20,3)", "1", "2.00049999996", number},
		{"DATE", "TIMESTAMP(6)", early, at("2026-12-20 10:00:00.0"), day},
		{"TIMESTAMP(6)", "TIMESTAMP(3)", early, at("2026-12-20 10:00:00.123456"), day},
		{"TIMESTAMP(6)", "TIMESTAMP(0)", early, at("2026-12-20 10:00:00.4"), day},
		{"TIMESTAMP(6)", "DATE", early, at("2026-12-20 10:00:00.6"), day},
		{"TIMESTAMP(9)", "TIMESTAMP(6)", early, at("2026-12-20 10:00:00.123456789"), day},
	}
	readsOnAfterAnOracleTypeChange(t, cases, pinned)
}

// readsOnAfterAnOracleTypeChange is readsOnAfterASQLServerTypeChange for
// tables of Oracle.
func readsOnAfterAnOracleTypeChange(t *testing.T, cases []changedType, pipeline pipelineOf) {
	t.Helper()
	const day = "datetime2(6)"
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	pipelines := map[string]string{}
	var tables []string
	for i, c := range cases {
		table := o.CreateTable(fmt.Sprintf("SRC_%02d", i), "ID NUMBER(9) NOT NULL, MARK "+c.was)
		tables = append(tables, table)
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (1, %s)", table, c.below))
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (2, %s)", table, c.greatest))
		name := fmt.Sprintf("dst_%02d", i)
		pipelines[name] = pipeline("ora", table, f.Table(name), c.pin)
	}
	dir, vars := oracleProject(t, f, o, pipelines)
	readsOnAfterATypeChange(t, f, cases,
		func(i int) {
			o.Exec("INSERT INTO " + tables[i] + " SELECT 3, MARK FROM " + tables[i] + " WHERE ID = 2")
		},
		func(i int) {
			o.Exec("ALTER TABLE " + tables[i] + " ADD ANEW " + cases[i].now)
			o.Exec("UPDATE " + tables[i] + " SET ANEW = MARK")
			o.Exec("ALTER TABLE " + tables[i] + " DROP COLUMN MARK")
			o.Exec("ALTER TABLE " + tables[i] + " RENAME COLUMN ANEW TO MARK")
		},
		func(i int) {
			next := "MARK + 100"
			if cases[i].pin == day {
				next = "MARK + 1"
			}
			o.Exec("INSERT INTO " + tables[i] + " SELECT 4, " + next + " FROM " + tables[i] + " WHERE ID = 2")
		},
		func() (engine.RunResult, []string) {
			result, err := oracleRun(t, vars, dir)
			if err != nil {
				t.Fatal(err)
			}
			return result, nil
		})
}

// A value the column's narrower type cannot hold makes no filter: the run
// reads every row once, says why, and records a value of the new type.
func TestAWatermarkTheNarrowerTypeCannotHoldReadsEveryRowOnce(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, mark bigint NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, 5), (2, 7), (3, 3000000000)")
	dir := projectOf(t, f, map[string]string{"dst": pinned("src", f.Table("src"), f.Table("dst"), "bigint")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE id = 3")
	f.Exec("ALTER TABLE " + f.Table("src") + " ALTER COLUMN mark int NOT NULL")
	p, warned := planThenRun(t, f, dir)
	if summary(p) != "2 2 2 null" || p.Watermark.Reason != engine.ReadWatermarkChanged || watermarkOf(t, f, "dst") != "7" {
		t.Errorf("change summary %s, read for %s, %s recorded", summary(p), p.Watermark.Reason, watermarkOf(t, f, "dst"))
	}
	if len(warned) != 1 {
		t.Fatalf("warned %q, want one warning", warned)
	}
	says(t, warned[0], "3000000000", "mark is int now and cannot hold it", "reads every row")
	if p, warned := planThenRun(t, f, dir); summary(p) != "1 1 1 null" || len(warned) != 0 {
		t.Errorf("the run after: change summary %s, warned %q", summary(p), warned)
	}
}

// A pipeline pointed at another table, whose column has another type of the
// family, reads on at or below the recorded value and never above it: a
// decimal 10.50 as an int, and a datetime's .0033333 as a finer datetime2, of
// which .0033330 is a value of its own.
func TestAMergeReadsOnFromAnotherTableOfAnotherType(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	for name, c := range map[string]struct{ was, value, now, rows, pin string }{
		"number": {"decimal(9,2)", "10.50", "int", "(2, 9), (3, 11)", "decimal(38,10)"},
		"time":   {"datetime", "'2026-12-20T10:00:00.003'", "datetime2(7)", "(2, '2026-12-20T09:00:00'), (3, '2026-12-20T10:00:00.0033331')", "datetime2(6)"},
	} {
		before, after := f.Table(name+"_before"), f.Table(name+"_after")
		f.Exec("CREATE TABLE " + before + " (id int NOT NULL, mark " + c.was + " NOT NULL)")
		f.Exec("INSERT INTO " + before + " VALUES (1, " + c.value + ")")
		f.Exec("CREATE TABLE " + after + " (id int NOT NULL, mark " + c.now + " NOT NULL)")
		f.Exec("INSERT INTO " + after + " VALUES " + c.rows)
		for i, table := range []string{before, after} {
			result, _, err := runIn(t, f, projectOf(t, f, map[string]string{"dst": pinned("src", table, f.Table(name), c.pin)}))
			p := succeeded(t, result, err)
			if i == 1 && p.Watermark.Reason != engine.ReadFromRecord {
				t.Errorf("%s: read for %s, want from the record", name, p.Watermark.Reason)
			}
		}
		// Row 2 is below the watermark, and is not read.
		if got := mssql.String(one(t, f, "SELECT STRING_AGG(id, N' ') WITHIN GROUP (ORDER BY id) FROM "+f.Table(name))); got != "1 3" {
			t.Errorf("%s: the target holds %s, want 1 3", name, got)
		}
	}
}
