package local_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// sweep runs the project in dir with a sweep asked for.
func sweep(t *testing.T, f *testdb.Fixture, dir string, more ...func(*engine.RunRequest)) (engine.RunResult, *events, error) {
	t.Helper()
	req := engine.RunRequest{ProjectDir: dir, Sweep: true}
	for _, change := range more {
		change(&req)
	}
	return runWith(t, env(f.Env()), req, nil)
}

// sweepWith is sweep with the variables given, for a project that reads
// another source.
func sweepWith(t *testing.T, vars map[string]string, dir string) (engine.RunResult, *events, error) {
	t.Helper()
	return runWith(t, env(vars), engine.RunRequest{ProjectDir: dir, Sweep: true}, nil)
}

// found is what a pipeline run's sweep compared and found, on one line: the
// rows compared, missing and different, and the ranges read again. It is
// "none" where no comparison was made.
func found(p engine.PipelineResult) string {
	if p.Sweep == nil {
		return "none"
	}
	return fmt.Sprintf("%d compared, %d missing, %d different, %d ranges", p.Sweep.Compared, p.Sweep.Missing, p.Sweep.Different, p.Sweep.Ranges)
}

// partOf is one pipeline's part of a run's result.
func partOf(t *testing.T, result engine.RunResult, pipeline string) engine.PipelineResult {
	t.Helper()
	for _, p := range result.Pipelines {
		if p.Pipeline == pipeline {
			return p
		}
	}
	t.Fatalf("the run has no pipeline %s", pipeline)
	return engine.PipelineResult{}
}

// saidOfSweep are the log lines of a pipeline that speak of the sweep, but
// for its closing line.
func saidOfSweep(sink *events, pipeline string) []string {
	var said []string
	for _, ev := range sink.list {
		if is(ev, engine.EventLog, pipeline) && strings.Contains(ev.Message, "sweep") {
			said = append(said, ev.Message)
		}
	}
	return said
}

// tenDays is a source of ten rows, one for each of the first ten days of
// January, and a merge of it by id that reads from one day below its
// watermark, after its first run.
func tenDays(t *testing.T, f *testdb.Fixture) string {
	t.Helper()
	var rows []string
	for day := 1; day <= 10; day++ {
		rows = append(rows, fmt.Sprintf("(%d, N'a', '2026-01-%02dT10:00:00')", day, day))
	}
	changedRows(f, strings.Join(rows, ", "))
	dir := projectOf(t, f, map[string]string{"dst": overlapPipeline(f, "src", "dst", "changed_at", "1 day")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	return dir
}

// A sweep finds the rows that arrived further below the watermark than the
// overlap reaches, a new one and a changed one, and loads them with the
// ordinary read, none twice. A second sweep finds nothing (#321, sections 3
// and 9).
func TestASweepLoadsARowAndAChangeThatArrivedDaysBelowTheOverlap(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := tenDays(t, f)
	src := f.Table("src")
	// Days below the overlap: a row that is new, and a change to row 3.
	f.Exec("INSERT INTO " + src + " VALUES (11, N'a', '2026-01-05T12:00:00'); UPDATE " + src + " SET note = N'b', changed_at = '2026-01-03T18:00:00' WHERE id = 3")
	ordinary, _, err := runIn(t, f, dir)
	succeeded(t, ordinary, err)
	if got := idsIn(f, "dst"); got != "1a 2a 3a 4a 5a 6a 7a 8a 9a 10a" {
		t.Fatalf("an ordinary run loaded what is below its overlap: the target holds %s", got)
	}

	result, sink, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if !result.Sweep {
		t.Error("the result does not say that a sweep was asked for")
	}
	if got := idsIn(f, "dst"); got != "1a 2a 3b 4a 5a 6a 7a 8a 9a 10a 11a" {
		t.Errorf("after the sweep the target holds %s", got)
	}
	if got := found(p); got != "11 compared, 1 missing, 1 different, 1 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	// The range from row 3 to row 11 holds rows 3, 4, 5 and 11, and the
	// ordinary read rows 9 and 10. Rows 4 and 5 are what the target holds.
	if got := summary(p); got != "6 4 3 null" {
		t.Errorf("the change summary is %s, want 6 4 3 null", got)
	}
	if got := watermarkOf(t, f, "dst"); got != "2026-01-10 10:00:00.000000" {
		t.Errorf("the watermark after the sweep is %s", got)
	}
	says(t, closing(t, sink), "the sweep compared 11 rows in ", ": 1 missing, 1 different, read again in 1 range")
	if exists(t, f, "scoot_load_dst") || exists(t, f, "scoot_load_dst$keys") {
		t.Error("a table is left beside the target")
	}

	again, sink, err := sweep(t, f, dir)
	p = succeeded(t, again, err)
	if got := found(p); got != "11 compared, 0 missing, 0 different, 0 ranges" {
		t.Errorf("a second sweep found: %s", got)
	}
	if got := summary(p); got != "2 2 2 null" {
		t.Errorf("the change summary of a second sweep is %s, want 2 2 2 null", got)
	}
	if got := rowsIn(t, f, "dst"); got != 11 {
		t.Errorf("the target holds %d rows, want 11", got)
	}
	says(t, closing(t, sink), "the sweep compared 11 rows in ", ": nothing is missing or different")
}

// sweptType is one type a watermark can be of, with two values in order.
type sweptType struct {
	typ, below, greatest string
}

// aRowTheTargetLacksOfEachType checks, for a pipeline of each type that has
// loaded a row below its watermark and one at it, that a sweep finds the lower
// row once the target has lost it, loads it, and finds nothing after that.
// Pipeline i loads dst_NN.
func aRowTheTargetLacksOfEachType(t *testing.T, f *testdb.Fixture, types []sweptType, run func(sweep bool) engine.RunResult) {
	t.Helper()
	target := func(i int) string { return fmt.Sprintf("dst_%02d", i) }
	each := func(when string, sweep bool, check func(c sweptType, p engine.PipelineResult)) {
		t.Helper()
		for i, p := range run(sweep).Pipelines {
			c := types[i]
			if p.Error != nil {
				t.Errorf("%s: %s: %s: %s", c.typ, when, p.Error.Code, p.Error.Message)
				continue
			}
			check(c, p)
		}
	}
	each("the first run", false, func(sweptType, engine.PipelineResult) {})
	for i := range types {
		f.Exec("DELETE FROM " + f.Table(target(i)) + " WHERE id = 1")
	}
	each("an ordinary run", false, func(c sweptType, p engine.PipelineResult) {
		if p.Sweep != nil {
			t.Errorf("%s: a run with no sweep compared: %s", c.typ, found(p))
		}
	})
	for i, c := range types {
		if got := idsIn(f, target(i)); got != "2a" {
			t.Errorf("%s: an ordinary run left the target with %s, want 2a", c.typ, got)
		}
	}
	each("the sweep", true, func(c sweptType, p engine.PipelineResult) {
		if got := found(p); got != "2 compared, 1 missing, 0 different, 1 ranges" {
			t.Errorf("%s: the sweep found: %s", c.typ, got)
		}
		// The row at the watermark, and the row of the range.
		if got := summary(p); got != "2 2 1 null" {
			t.Errorf("%s: the change summary of the sweep is %s, want 2 2 1 null", c.typ, got)
		}
	})
	for i, c := range types {
		if got := idsIn(f, target(i)); got != "1a 2a" {
			t.Errorf("%s: after the sweep the target holds %s, want 1a 2a", c.typ, got)
		}
	}
	each("a second sweep", true, func(c sweptType, p engine.PipelineResult) {
		if got := found(p); got != "2 compared, 0 missing, 0 different, 0 ranges" {
			t.Errorf("%s: a second sweep found: %s", c.typ, got)
		}
	})
}

// Every type a watermark can be of in SQL Server is swept: the comparison
// tells what is below the start of the read, and the range is written in the
// column's own type (#321, section 3; the types are those of #286, section 4).
func TestASweepFindsARowTheTargetLacksOnEverySQLServerType(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	types := []sweptType{
		{"tinyint", "1", "7"},
		{"smallint", "-9", "-7"},
		{"int", "5", "10"},
		{"bigint", "5", "9223372036854775806"},
		{"decimal(38,10)", "2", "1234567890123456789012345678.0000000001"},
		{"numeric(9,2)", "-20", "-1.51"},
		{"decimal(5,5)", "-0.5", "0.5"},
		{"money", "1.0001", "922337203685477.5806"},
		{"smallmoney", "1", "1.2345"},
		{"date", "'2026-12-01'", "'2026-12-20'"},
		{"smalldatetime", "'2026-12-01T00:01:00'", "'2026-12-20T10:00:00'"},
		// A datetime counts in 300ths of a second: .003 is .0033333.
		{"datetime", "'2026-12-01T10:00:00.003'", "'2026-12-20T10:00:00.007'"},
		{"datetime2(0)", "'2026-12-01'", "'2026-12-20T10:00:00'"},
		{"datetime2(3)", "'2026-12-01T10:00:00.123'", "'2026-12-20T10:00:00.123'"},
		{"datetime2(6)", "'2026-12-01T10:00:00.123456'", "'2026-12-20T10:00:00.123456'"},
		// The read cuts the seventh digit, and the range takes it in.
		{"datetime2(7)", "'2026-12-01T10:00:00.1234567'", "'2026-12-20T10:00:00.1234567'"},
	}
	pipelines := map[string]string{}
	for i, c := range types {
		table := fmt.Sprintf("src_%02d", i)
		f.Exec("CREATE TABLE " + f.Table(table) + " (id int NOT NULL, note nvarchar(5) NOT NULL, [Mark of] " + c.typ + " NOT NULL)")
		f.Exec(fmt.Sprintf("INSERT INTO %s VALUES (1, N'a', %s), (2, N'a', %s)", f.Table(table), c.below, c.greatest))
		pipelines[fmt.Sprintf("dst_%02d", i)] = watermarkPipeline(f, table, fmt.Sprintf("dst_%02d", i), "mark of")
	}
	dir := projectOf(t, f, pipelines)
	aRowTheTargetLacksOfEachType(t, f, types, func(sweep bool) engine.RunResult {
		result, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Sweep: sweep}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return result
	})
}

// And every type in Oracle, where a NUMBER with no precision is rounded as it
// is read and a timestamp of nine digits is cut.
func TestASweepFindsARowTheTargetLacksOnEveryOracleType(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	at := func(text string) string { return "TO_TIMESTAMP('" + text + "', 'YYYY-MM-DD HH24:MI:SS.FF9')" }
	types := []sweptType{
		{"NUMBER(10)", "5", "10"},
		{"NUMBER(38)", "5", "99999999999999999999999999999999999998"},
		{"NUMBER(10,2)", "-20", "-1.51"},
		{"NUMBER(10,-2)", "100", "1200"},
		{"NUMBER(*,3)", "1", "2.125"},
		{"NUMBER(5,5)", "-0.75", "-0.5"},
		// Read to ten places, rounded up or down to them.
		{"NUMBER", "1.00000000006", "2.00000000006"},
		{"NUMBER", "1.00000000004", "2.00000000004"},
		{"DATE", at("2026-12-01 00:00:07.0"), at("2026-12-20 10:00:00.0")},
		{"TIMESTAMP(0)", at("2026-12-01 00:00:07.0"), at("2026-12-20 10:00:00.0")},
		{"TIMESTAMP(3)", at("2026-12-01 00:00:00.123"), at("2026-12-20 10:00:00.123")},
		{"TIMESTAMP(6)", at("2026-12-01 00:00:00.123456"), at("2026-12-20 10:00:00.123456")},
		{"TIMESTAMP(9)", at("2026-12-01 00:00:00.123456789"), at("2026-12-20 10:00:00.123456789")},
	}
	pipelines := map[string]string{}
	for i, c := range types {
		table := o.CreateTable(fmt.Sprintf("SRC_%02d", i), "ID NUMBER(9) NOT NULL, NOTE VARCHAR2(5) NOT NULL, MARK "+c.typ+" NOT NULL")
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (1, 'a', %s)", table, c.below))
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (2, 'a', %s)", table, c.greatest))
		name := fmt.Sprintf("dst_%02d", i)
		pipelines[name] = "source: ora\ntable: " + table + "\ntarget: " + f.Table(name) + "\nstrategy: merge\nkey: [id]\nwatermark: mark\n"
	}
	dir, vars := oracleProject(t, f, o, pipelines)
	aRowTheTargetLacksOfEachType(t, f, types, func(sweep bool) engine.RunResult {
		result, _, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: dir, Sweep: sweep}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return result
	})
}

// A rowversion is swept too: SQL Server gives it, so the row the target lacks
// is one it has lost.
func TestASweepFindsARowTheTargetLacksByARowversion(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, note nvarchar(5) NOT NULL, ver rowversion)")
	for id := 1; id <= 3; id++ {
		f.Exec(fmt.Sprintf("INSERT INTO %s (id, note) VALUES (%d, N'a')", f.Table("src"), id))
	}
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "ver")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	recorded := watermarkOf(t, f, "dst")
	f.Exec("DELETE FROM " + f.Table("dst") + " WHERE id = 2")

	result, _, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "3 compared, 1 missing, 0 different, 1 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	if got := idsIn(f, "dst"); got != "1a 2a 3a" {
		t.Errorf("after the sweep the target holds %s, want 1a 2a 3a", got)
	}
	if got := summary(p); got != "2 2 1 null" {
		t.Errorf("the change summary is %s, want 2 2 1 null", got)
	}
	if got := watermarkOf(t, f, "dst"); got != recorded {
		t.Errorf("the watermark after the sweep is %s, and was %s", got, recorded)
	}
	if got := mssql.Int(one(t, f, "SELECT COUNT_BIG(*) FROM "+f.Table("dst")+" AS d JOIN "+f.Table("src")+" AS s ON s.id = d.id AND CAST(s.ver AS binary(8)) = d.ver")); got != 3 {
		t.Errorf("%d rows of the target hold their source row's version, want 3", got)
	}
}

// A watermark that moved back is a difference like any other. A change that
// did not move the watermark column is none, and is not loaded even when a
// range reads its row: a sweep compares the key and the watermark column, and
// nothing else (#321, section 6).
func TestASweepFindsAWatermarkThatMovedBackAndNotAChangeThatLeftItWhereItWas(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := tenDays(t, f)
	src := f.Table("src")
	f.Exec("UPDATE " + src + " SET note = N'b', changed_at = '2026-01-01T09:00:00' WHERE id = 4")
	f.Exec("UPDATE " + src + " SET note = N'b', changed_at = '2026-01-07T12:00:00' WHERE id = 7")
	// Between the two, and its watermark is where it was.
	f.Exec("UPDATE " + src + " SET note = N'c' WHERE id = 5")

	result, _, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "10 compared, 0 missing, 2 different, 1 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	// The loss: row 5 is c at the source, and the target keeps a.
	if got := idsIn(f, "dst"); got != "1a 2a 3a 4b 5a 6a 7b 8a 9a 10a" {
		t.Errorf("after the sweep the target holds %s, want row 5 as it was and rows 4 and 7 changed", got)
	}
	// The range holds rows 1 to 7, and the ordinary read rows 9 and 10.
	if got := summary(p); got != "9 4 4 null" {
		t.Errorf("the change summary is %s, want 9 4 4 null", got)
	}
}

// A row with no watermark value, or one dated far ahead, is not compared:
// the ordinary read brings it in on every run. A row of the target with no
// value there is different from a source row that has one.
func TestASweepComparesNoRowWithoutAWatermarkValueAndNoneDatedFarAhead(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := tenDays(t, f)
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (12, N'a', NULL), (13, N'a', '2062-01-01T00:00:00')")
	result, _, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "12 compared, 0 missing, 0 different, 0 ranges" {
		t.Errorf("with a row that has no value and one far ahead, both new, the sweep found: %s", got)
	}
	if got := idsIn(f, "dst"); got != "1a 2a 3a 4a 5a 6a 7a 8a 9a 10a 12a 13a" {
		t.Errorf("the target holds %s, want the two rows the ordinary read brought", got)
	}
	if got := watermarkOf(t, f, "dst"); got != "2026-01-10 10:00:00.000000" {
		t.Errorf("the watermark is %s, want it where it was", got)
	}

	f.Exec("UPDATE " + f.Table("dst") + " SET changed_at = NULL WHERE id = 2")
	result, _, err = sweep(t, f, dir)
	p = succeeded(t, result, err)
	if got := found(p); got != "12 compared, 0 missing, 1 different, 1 ranges" {
		t.Errorf("with a row of the target that lost its value, the sweep found: %s", got)
	}
	if got := mssql.Int(one(t, f, "SELECT COUNT_BIG(*) FROM "+f.Table("dst")+" WHERE changed_at IS NULL")); got != 1 {
		t.Errorf("%d rows of the target have no value, want the one the source has none for", got)
	}
}

// Values are compared in the target's types: under a column override that
// rounds the key or the watermark, both sides are rounded alike, and a sweep
// of an unchanged source finds nothing. What is below the start is still told
// by the source's own value.
func TestASweepOfAnUnchangedSourceFindsNothingUnderAnOverrideThatRounds(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id decimal(9,2) NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1.40, N'a', '2026-01-01T10:00:00.700'), (2.60, N'a', '2026-01-02T10:00:00.400'), (5.50, N'a', '2026-01-10T10:00:00.600')")
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at") +
		"columns:\n  id:\n    type: decimal(9,0)\n  changed_at:\n    type: datetime2(0)\n"})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	held := idsIn(f, "dst")

	result, _, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "3 compared, 0 missing, 0 different, 0 ranges" {
		t.Errorf("the sweep of an unchanged source found: %s", got)
	}
	// A row the target has lost is found all the same, and read by a range
	// that holds its own value, which is not the rounded one.
	f.Exec("DELETE FROM " + f.Table("dst") + " WHERE note = N'a' AND changed_at < '2026-01-02'")
	result, _, err = sweep(t, f, dir)
	p = succeeded(t, result, err)
	if got := found(p); got != "3 compared, 1 missing, 0 different, 1 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	if got := idsIn(f, "dst"); got != held {
		t.Errorf("after the sweep the target holds %s, want %s", got, held)
	}
}

// A key that holds the watermark column is swept: the key read is of the key
// alone.
func TestASweepOfAKeyThatHoldsTheWatermarkColumn(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	var rows []string
	for day := 1; day <= 10; day++ {
		rows = append(rows, fmt.Sprintf("(%d, N'a', '2026-01-%02dT10:00:00')", day, day))
	}
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES " + strings.Join(rows, ", "))
	dir := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "id", "changed_at") + "watermark: changed_at\noverlap: 1 day\n"})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (11, N'a', '2026-01-05T12:00:00')")

	result, _, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "11 compared, 1 missing, 0 different, 1 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	if got := idsIn(f, "dst"); got != "1a 2a 3a 4a 5a 6a 7a 8a 9a 10a 11a" {
		t.Errorf("after the sweep the target holds %s", got)
	}
}

// The key table is held to the rules a load table is held to, and a sweep
// reads rows an ordinary run never read: a NULL in the key of an old row, one
// key on two rows far apart, and two keys far apart that are one to the
// target's collation each fail the sweep with check_failed where the ordinary
// run before it succeeded. The target and the watermark stay as they were,
// and the error says the runs before may never have seen the rows (#321,
// section 4).
func TestASweepFailsOnAKeyThatDoesNotNameOneRowWhereOrdinaryRunsSucceed(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		old  string
		says []string
	}{
		"a NULL in the key of an old row": {"(NULL, N'x', '2026-01-03T10:00:00')",
			[]string{"column code is part of the key, and 1 row holds NULL", "nothing was written", "an ordinary run tests only the rows it reads", "may never have seen these rows"}},
		"one key on two rows far apart": {"(N'a1', N'x', '2026-01-03T10:00:00')",
			[]string{"1 key on more than one row", "code 'a1' (2 rows)", "nothing was changed", "an ordinary run fails only when one extract holds both rows", "may never have seen"}},
		"two keys that are one to the target's collation": {"(N'A1', N'x', '2026-01-03T10:00:00')",
			[]string{"1 key on more than one row", "(2 rows)", "as the target compares", "may never have seen"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			f.Exec("CREATE TABLE " + f.Table("src") + " (code nvarchar(10) COLLATE Latin1_General_BIN2 NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NOT NULL)")
			f.Exec("INSERT INTO " + f.Table("src") + " VALUES (N'a1', N'a', '2026-01-01T10:00:00'), (N'b1', N'a', '2026-01-10T10:00:00')")
			dir := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "code") + "watermark: changed_at\n"})
			held := func() string {
				var out []string
				for _, r := range f.Query("SELECT CONCAT(code, note) AS r FROM " + f.Table("dst") + " ORDER BY code") {
					out = append(out, mssql.String(r[0]))
				}
				return strings.Join(out, " ")
			}
			first, _, err := runIn(t, f, dir)
			succeeded(t, first, err)
			f.Exec("INSERT INTO " + f.Table("src") + " VALUES " + c.old)
			ordinary, _, err := runIn(t, f, dir)
			succeeded(t, ordinary, err)
			before := loadStateOf(f, "dst")

			result, _, err := sweep(t, f, dir)
			p := failedPipeline(t, result, err, engine.FailCheckFailed)
			says(t, p.Error.Message, c.says...)
			if p.Sweep != nil || p.LoadMS != nil || p.ApplyMS != nil || p.RowsInserted != nil {
				t.Errorf("the pipeline run got further than the key table's tests: %+v, sweep %s", p, found(p))
			}
			if got := held(); got != "a1a b1a" {
				t.Errorf("the target holds %s, want it as it was, a1a b1a", got)
			}
			// The record of the ordinary run before stays, its run included.
			if got := loadStateOf(f, "dst"); strings.Join(got, "\n") != strings.Join(before, "\n") {
				t.Errorf("the load state is %q, want it as it was, %q", got, before)
			}
			if exists(t, f, "scoot_load_dst") || exists(t, f, "scoot_load_dst$keys") {
				t.Error("a table is left beside the target")
			}
			// Nothing is in the way of the next run.
			next, _, err := runIn(t, f, dir)
			succeeded(t, next, err)
		})
	}
}

// What a sweep found is merged as any extract is: a row about to be merged
// whose key only compares as equal to the target's stops the run, changes
// nothing, and names --reread (#286, section 3, rule 4).
func TestARowASweepFoundWhoseKeyIsOnlyEqualToTheTargetsStopsTheMerge(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (code nvarchar(10) COLLATE Latin1_General_BIN2 NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (N'a1', N'a', '2026-01-01T10:00:00'), (N'b1', N'a', '2026-01-10T10:00:00')")
	dir := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "code") + "watermark: changed_at\n"})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	before := loadStateOf(f, "dst")
	// The key is written another way, days below the watermark.
	f.Exec("UPDATE " + f.Table("src") + " SET code = N'A1', note = N'b', changed_at = '2026-01-03T10:00:00' WHERE code = N'a1'")

	result, _, err := sweep(t, f, dir)
	p := failedPipeline(t, result, err, engine.FailCheckFailed)
	says(t, p.Error.Message, "code 'A1'", "code 'a1'", "1 key", "--reread", "nothing was changed")
	// The comparison was made, and found the row different.
	if got := found(p); got != "2 compared, 0 missing, 1 different, 1 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	if got := mssql.String(one(t, f, "SELECT STRING_AGG(CONCAT(code, note), N' ') WITHIN GROUP (ORDER BY code) FROM "+f.Table("dst"))); got != "a1a b1a" {
		t.Errorf("the target holds %s, want it as it was, a1a b1a", got)
	}
	if got := loadStateOf(f, "dst"); strings.Join(got, "\n") != strings.Join(before, "\n") {
		t.Errorf("the load state is %q, want it as it was, %q", got, before)
	}
	if exists(t, f, "scoot_load_dst") || exists(t, f, "scoot_load_dst$keys") {
		t.Error("a table is left beside the target")
	}
}

// The watermark a sweep records is the one an ordinary run of the same
// source would record: it is taken from the ordinary read, never from the key
// read or a range. Two targets of one source, one swept and one not.
func TestTheWatermarkAfterASweepIsAnOrdinaryRuns(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	var rows []string
	for day := 1; day <= 10; day++ {
		rows = append(rows, fmt.Sprintf("(%d, N'a', '2026-01-%02dT10:00:00')", day, day))
	}
	changedRows(f, strings.Join(rows, ", "))
	swept := projectOf(t, f, map[string]string{"dst": overlapPipeline(f, "src", "dst", "changed_at", "1 day")})
	plain := projectOf(t, f, map[string]string{"other": overlapPipeline(f, "src", "other", "changed_at", "1 day")})
	for _, dir := range []string{swept, plain} {
		first, _, err := runIn(t, f, dir)
		succeeded(t, first, err)
	}
	// The newest row goes, inside the overlap, and a row arrives far below.
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE id = 10; INSERT INTO " + f.Table("src") + " VALUES (11, N'a', '2026-01-02T12:00:00')")
	result, _, err := sweep(t, f, swept)
	p := succeeded(t, result, err)
	ordinary, _, err := runIn(t, f, plain)
	succeeded(t, ordinary, err)
	if got := found(p); got != "10 compared, 1 missing, 0 different, 1 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	if got, want := watermarkOf(t, f, "dst"), watermarkOf(t, f, "other"); got != want || got != "2026-01-09 10:00:00.000000" {
		t.Errorf("the watermark after the sweep is %s, and after the ordinary run %s; want both 2026-01-09 10:00:00.000000", got, want)
	}
	if kinds := loadStateOf(f, "dst"); len(kinds) != 1 {
		t.Errorf("the sweep left load state of %d kinds, want the watermark alone: %q", len(kinds), kinds)
	}
}
