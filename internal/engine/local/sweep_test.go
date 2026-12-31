package local_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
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
	if got := found(p); got != "11 compared, 1 missing, 1 different, 2 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	// A range for row 3 and one for row 11, and the ordinary read's rows 9
	// and 10. Rows 4 and 5, between the two, are not read.
	if got := summary(p); got != "4 4 3 null" {
		t.Errorf("the change summary is %s, want 4 4 3 null", got)
	}
	if got := watermarkOf(t, f, "dst"); got != "2026-01-10 10:00:00.000000" {
		t.Errorf("the watermark after the sweep is %s", got)
	}
	says(t, closing(t, sink), "the sweep compared 11 rows in ", ": 1 missing, 1 different, read again in 2 ranges")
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
// row once the target has lost it, loads it, and finds nothing after that. Then
// the target loses it again and loseGreatest has source i lose the row at the
// watermark: the sweep reads the range alone, and leaves the watermark where it
// was. Pipeline i loads dst_NN.
func aRowTheTargetLacksOfEachType(t *testing.T, f *testdb.Fixture, types []sweptType, loseGreatest func(i int), run func(sweep bool) engine.RunResult) {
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
	recorded := make([]string, len(types))
	for i := range types {
		recorded[i] = watermarkOf(t, f, target(i))
		f.Exec("DELETE FROM " + f.Table(target(i)) + " WHERE id = 1")
		loseGreatest(i)
	}
	each("a sweep that reads only a range", true, func(c sweptType, p engine.PipelineResult) {
		if got := found(p); got != "1 compared, 1 missing, 0 different, 1 ranges" {
			t.Errorf("%s: a sweep that reads only a range found: %s", c.typ, got)
		}
	})
	for i, c := range types {
		if got := idsIn(f, target(i)); got != "1a 2a" {
			t.Errorf("%s: after a sweep that read only a range the target holds %s, want 1a 2a", c.typ, got)
		}
		if got := watermarkOf(t, f, target(i)); got != recorded[i] {
			t.Errorf("%s: the watermark after a sweep that read only a range is %s, and was %s", c.typ, got, recorded[i])
		}
	}
}

// sqlServerSweptTypes are the types a watermark can be of in SQL Server.
var sqlServerSweptTypes = []sweptType{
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

// oracleSweptTypes are the types a watermark can be of in Oracle.
func oracleSweptTypes() []sweptType {
	at := func(text string) string { return "TO_TIMESTAMP('" + text + "', 'YYYY-MM-DD HH24:MI:SS.FF9')" }
	return []sweptType{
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
}

// Every type a watermark can be of in SQL Server is swept: the comparison
// tells what is below the start of the read, and the range is written in the
// column's own type (#321, section 3; the types are those of #286, section 4).
func TestASweepFindsARowTheTargetLacksOnEverySQLServerType(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	types := sqlServerSweptTypes
	pipelines := map[string]string{}
	for i, c := range types {
		table := fmt.Sprintf("src_%02d", i)
		f.Exec("CREATE TABLE " + f.Table(table) + " (id int NOT NULL, note nvarchar(5) NOT NULL, [Mark of] " + c.typ + " NOT NULL)")
		f.Exec(fmt.Sprintf("INSERT INTO %s VALUES (1, N'a', %s), (2, N'a', %s)", f.Table(table), c.below, c.greatest))
		pipelines[fmt.Sprintf("dst_%02d", i)] = watermarkPipeline(f, table, fmt.Sprintf("dst_%02d", i), "mark of")
	}
	dir := projectOf(t, f, pipelines)
	loseGreatest := func(i int) { f.Exec(fmt.Sprintf("DELETE FROM %s WHERE id = 2", f.Table(fmt.Sprintf("src_%02d", i)))) }
	aRowTheTargetLacksOfEachType(t, f, types, loseGreatest, func(sweep bool) engine.RunResult {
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
	types := oracleSweptTypes()
	pipelines := map[string]string{}
	tables := make([]string, len(types))
	for i, c := range types {
		table := o.CreateTable(fmt.Sprintf("SRC_%02d", i), "ID NUMBER(9) NOT NULL, NOTE VARCHAR2(5) NOT NULL, MARK "+c.typ+" NOT NULL")
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (1, 'a', %s)", table, c.below))
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (2, 'a', %s)", table, c.greatest))
		tables[i] = table
		name := fmt.Sprintf("dst_%02d", i)
		pipelines[name] = "source: ora\ntable: " + table + "\ntarget: " + f.Table(name) + "\nstrategy: merge\nkey: [id]\nwatermark: mark\n"
	}
	dir, vars := oracleProject(t, f, o, pipelines)
	loseGreatest := func(i int) { o.Exec("DELETE FROM " + tables[i] + " WHERE id = 2") }
	aRowTheTargetLacksOfEachType(t, f, types, loseGreatest, func(sweep bool) engine.RunResult {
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
	// Back to the very value row 5 has.
	f.Exec("UPDATE " + src + " SET note = N'b', changed_at = '2026-01-05T10:00:00' WHERE id = 7")
	// Its watermark is where it was, and the range that reads row 7 reads it.
	f.Exec("UPDATE " + src + " SET note = N'c' WHERE id = 5")

	result, _, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "10 compared, 0 missing, 2 different, 2 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	// The loss: row 5 is c at the source, and the target keeps a.
	if got := idsIn(f, "dst"); got != "1a 2a 3a 4b 5a 6a 7b 8a 9a 10a" {
		t.Errorf("after the sweep the target holds %s, want row 5 as it was and rows 4 and 7 changed", got)
	}
	// A range holds row 4 and another rows 5 and 7, and the ordinary read
	// rows 9 and 10. Row 5 is read and left out.
	if got := summary(p); got != "5 4 4 null" {
		t.Errorf("the change summary is %s, want 5 4 4 null", got)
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
	withSweep := projectOf(t, f, map[string]string{"dst": overlapPipeline(f, "src", "dst", "changed_at", "1 day")})
	plain := projectOf(t, f, map[string]string{"other": overlapPipeline(f, "src", "other", "changed_at", "1 day")})
	for _, dir := range []string{withSweep, plain} {
		first, _, err := runIn(t, f, dir)
		succeeded(t, first, err)
	}
	// The newest row goes, inside the overlap, and a row arrives far below.
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE id = 10; INSERT INTO " + f.Table("src") + " VALUES (11, N'a', '2026-01-02T12:00:00')")
	result, _, err := sweep(t, f, withSweep)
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

// A sweep has no effect on a pipeline it cannot compare, nor on a run that
// reads every row anyway: each loads as on any run, nothing is refused or
// blocked, and plan and the log say that the sweep has no effect and why, in
// the same words (#321, sections 2, 7 and 11).
func TestASweepHasNoEffectWhereThereIsNothingToCompare(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	for _, table := range []string{"src", "src_wide"} {
		f.Exec("CREATE TABLE " + f.Table(table) + " (id int NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NULL, seq int NOT NULL)")
		f.Exec("INSERT INTO " + f.Table(table) + " VALUES (1, N'a', '2026-01-01T10:00:00', 1), (2, N'a', '2026-01-10T10:00:00', 2)")
	}
	query := "SELECT s.id, s.note, s.changed_at, s.seq FROM " + f.Table("src") + " AS s"
	pipelines := map[string]string{
		"t_full":       fullPipeline(f, "src", "t_full"),
		"t_append":     appendPipeline(f, "src", "t_append"),
		"t_groups":     groupReplacePipeline(f, "src", "t_groups", "note"),
		"t_plain":      mergePipeline(f, "src", "t_plain", "id"),
		"t_query":      queryPipeline(f, query, "t_query", "strategy: merge\nkey: [id]\nwatermark: changed_at\n"),
		"t_newest":     watermarkPipeline(f, "src", "t_newest", "changed_at") + "duplicate_keys: newest\n",
		"t_swept":      watermarkPipeline(f, "src", "t_swept", "changed_at"),
		"t_unrecorded": mergePipeline(f, "src", "t_unrecorded", "id"),
		"t_moved":      watermarkPipeline(f, "src", "t_moved", "changed_at"),
		"t_wider":      watermarkPipeline(f, "src_wide", "t_wider", "changed_at"),
	}
	first, _, err := runIn(t, f, projectOf(t, f, pipelines))
	everySucceeded(t, first, err)

	// What makes a run read every row: a first run, a watermark that is
	// declared now and was not, one moved to another column, and a new column.
	pipelines["t_fresh"] = watermarkPipeline(f, "src", "t_fresh", "changed_at")
	pipelines["t_unrecorded"] = watermarkPipeline(f, "src", "t_unrecorded", "changed_at")
	pipelines["t_moved"] = watermarkPipeline(f, "src", "t_moved", "seq")
	f.Exec("ALTER TABLE " + f.Table("src_wide") + " ADD region int NULL")
	dir := projectOf(t, f, pipelines)
	why := map[string]string{
		"t_full":       "t_full is a full pipeline, and each of its runs reads every row",
		"t_append":     "t_append is an append pipeline, which has no key and no watermark to compare its rows by",
		"t_groups":     "t_groups is a group replace pipeline, which has no key and no watermark to compare its rows by",
		"t_plain":      "t_plain declares no watermark, and each of its runs reads every row",
		"t_unrecorded": "no watermark is recorded for ",
		"t_moved":      "is of changed_at (datetime), and the pipeline declares seq (number), so this run reads every row",
		"t_wider":      "column region is new to ",
		"t_fresh":      "this is the first run into ",
	}

	plan, err := planOf(t, f, engine.PlanRequest{ProjectDir: dir, Sweep: true})
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Sweep || plan.Summary.Blocked != 0 || plan.Summary.WouldRun != len(pipelines) {
		t.Errorf("the plan: sweep %t, summary %+v; want every pipeline to run", plan.Sweep, plan.Summary)
	}
	said := map[string]string{}
	for _, p := range plan.Pipelines {
		switch says, none := why[p.Pipeline]; {
		case p.Sweep == nil:
			t.Errorf("%s: the plan says nothing of the sweep", p.Pipeline)
		case !none:
			if !p.Sweep.Compares || p.Sweep.NoEffect != nil {
				t.Errorf("%s: the plan says %+v, want that it is compared", p.Pipeline, p.Sweep)
			}
		case p.Sweep.Compares || p.Sweep.NoEffect == nil || !strings.Contains(*p.Sweep.NoEffect, says):
			t.Errorf("%s: the plan says %+v, want no effect: %s", p.Pipeline, p.Sweep, says)
		default:
			said[p.Pipeline] = *p.Sweep.NoEffect
		}
	}
	if without, err := planOf(t, f, engine.PlanRequest{ProjectDir: dir}); err != nil || without.Sweep || planned(t, without, "t_swept").Sweep != nil {
		t.Errorf("a plan with no sweep speaks of one: %+v, %v", planned(t, without, "t_swept").Sweep, err)
	}

	result, sink, err := sweep(t, f, dir)
	everySucceeded(t, result, err)
	for _, p := range result.Pipelines {
		lines := saidOfSweep(sink, p.Pipeline)
		if _, none := why[p.Pipeline]; !none {
			if p.Sweep == nil || len(lines) == 0 || !strings.HasPrefix(lines[0], "sweeps: compares the key and changed_at of every row of ") {
				t.Errorf("%s: compared %s, and the log says %q", p.Pipeline, found(p), lines)
			}
			continue
		}
		if p.Sweep != nil {
			t.Errorf("%s: the run compared: %s", p.Pipeline, found(p))
		}
		if want := "--sweep has no effect on " + p.Pipeline + ": " + said[p.Pipeline]; len(lines) != 1 || lines[0] != want {
			t.Errorf("%s: the log says %q, want %q", p.Pipeline, lines, want)
		}
		// As on any run: both rows of the source, and twice in the append's
		// target.
		want := int64(2)
		if p.Pipeline == "t_append" {
			want = 4
		}
		if got := rowsIn(t, f, p.Pipeline); got != want {
			t.Errorf("%s: the target holds %d rows, want %d", p.Pipeline, got, want)
		}
	}
}

// Nor on a merge of an SSAS source, which can declare no watermark: it loads
// as on any run, from the fake server.
func TestASweepHasNoEffectOnAMergeOfAnSSASSource(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: merge\nkey: [region, MONTH]\n")
	c.serve(cubeMonths, []string{"1", "north", "10.5"}, []string{"2", "north", "30"})
	first, err := c.run(t)
	succeeded(t, first, err)
	c.serve(cubeMonths, []string{"2", "north", "31"}, []string{"3", "east", "50.0001"})

	const why = "sales reads an SSAS source, where no pipeline can declare a watermark, and each of its runs reads every row"
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(c.vars)})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	plan, err := eng.Plan(ctx, engine.PlanRequest{ProjectDir: c.dir, Sweep: true})
	if err != nil {
		t.Fatal(err)
	}
	if p := planned(t, plan, "sales"); p.Outcome != engine.PlanWouldRun || p.Sweep == nil || p.Sweep.Compares || p.Sweep.NoEffect == nil || *p.Sweep.NoEffect != why {
		t.Errorf("the plan says %+v of the sweep (block %+v), want no effect: %s", p.Sweep, p.Block, why)
	}

	result, sink, err := sweepWith(t, c.vars, c.dir)
	p := succeeded(t, result, err)
	if p.Sweep != nil || summary(p) != "2 2 1 null" {
		t.Errorf("the run compared %s and its change summary is %s; want none and 2 2 1 null", found(p), summary(p))
	}
	if lines := saidOfSweep(sink, "sales"); len(lines) != 1 || lines[0] != "--sweep has no effect on sales: "+why {
		t.Errorf("the log says %q", lines)
	}
	if got, want := c.landed("Month", "Region", "Amount"), []string{"1|north|10.5000", "2|north|31.0000", "3|east|50.0001"}; !slices.Equal(got, want) {
		t.Errorf("the target's rows:\n got %q\nwant %q", got, want)
	}
}

// A new row and a changed one, days below the overlap, are found and loaded
// from an Oracle table as from a SQL Server one, none twice, and a second
// sweep finds nothing.
func TestASweepLoadsARowAndAChangeFromAnOracleTable(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("SRC", "ID NUMBER(9) NOT NULL, NOTE VARCHAR2(5) NOT NULL, CHANGED_AT TIMESTAMP(3) NOT NULL")
	at := func(day int, time string) string {
		return fmt.Sprintf("TO_TIMESTAMP('2026-01-%02d %s', 'YYYY-MM-DD HH24:MI:SS')", day, time)
	}
	for day := 1; day <= 10; day++ {
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, 'a', %s)", table, day, at(day, "10:00:00")))
	}
	dir, vars := oracleProject(t, f, o, map[string]string{
		"dst": "source: ora\ntable: " + table + "\ntarget: " + f.Table("dst") + "\nstrategy: merge\nkey: [id]\nwatermark: changed_at\noverlap: 1 day\n"})
	first, err := oracleRun(t, vars, dir)
	succeeded(t, first, err)
	o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (11, 'a', %s)", table, at(5, "12:00:00")))
	o.Exec(fmt.Sprintf("UPDATE %s SET NOTE = 'b', CHANGED_AT = %s WHERE ID = 3", table, at(3, "18:00:00")))
	ordinary, err := oracleRun(t, vars, dir)
	succeeded(t, ordinary, err)
	if got := idsIn(f, "dst"); got != "1a 2a 3a 4a 5a 6a 7a 8a 9a 10a" {
		t.Fatalf("an ordinary run loaded what is below its overlap: the target holds %s", got)
	}

	result, sink, err := sweepWith(t, vars, dir)
	p := succeeded(t, result, err)
	if got := idsIn(f, "dst"); got != "1a 2a 3b 4a 5a 6a 7a 8a 9a 10a 11a" {
		t.Errorf("after the sweep the target holds %s", got)
	}
	if got := found(p); got != "11 compared, 1 missing, 1 different, 2 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	if got := summary(p); got != "4 4 3 null" {
		t.Errorf("the change summary is %s, want 4 4 3 null", got)
	}
	if got := watermarkOf(t, f, "dst"); got != "2026-01-10 10:00:00.000000" {
		t.Errorf("the watermark after the sweep is %s", got)
	}
	says(t, closing(t, sink), "the sweep compared 11 rows in ", ": 1 missing, 1 different, read again in 2 ranges")
	again, _, err := sweepWith(t, vars, dir)
	if got := found(succeeded(t, again, err)); got != "11 compared, 0 missing, 0 different, 0 ranges" {
		t.Errorf("a second sweep found: %s", got)
	}
}

// A sweep that is cancelled once its key table is filled and compared leaves
// the target and the watermark as they were, and no table beside the target:
// the next run finds nothing in its way.
func TestACancelledSweepLeavesTheTargetAsItWasAndNothingBesideIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := tenDays(t, f)
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (11, N'a', '2026-01-05T12:00:00')")
	before := loadStateOf(f, "dst")

	compared := false
	run := runCancelling(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Sweep: true}, func(ev engine.Event, cancel func()) {
		// The comparison is made, and the key table is there.
		if is(ev, engine.EventLog, "dst") && strings.HasPrefix(ev.Message, "the sweep compared 11 rows") {
			if !exists(t, f, "scoot_load_dst$keys") {
				t.Error("there is no key table once the comparison is made")
			}
			compared = true
			cancel()
		}
	})
	if run.err != nil {
		t.Fatalf("a cancelled run returned an error: %v", run.err)
	}
	if !compared {
		t.Fatal("the run was not cancelled: the test proves nothing")
	}
	if got := outcomes(run.result); got != "dst:interrupted" {
		t.Errorf("pipelines: %s, want dst:interrupted", got)
	}
	if got := idsIn(f, "dst"); got != "1a 2a 3a 4a 5a 6a 7a 8a 9a 10a" {
		t.Errorf("the target holds %s, want it as it was", got)
	}
	if got := loadStateOf(f, "dst"); strings.Join(got, "\n") != strings.Join(before, "\n") {
		t.Errorf("the load state is %q, want it as it was, %q", got, before)
	}
	if exists(t, f, "scoot_load_dst") || exists(t, f, "scoot_load_dst$keys") {
		t.Error("a table is left beside the target")
	}
	for _, warned := range warningsIn(run.sink) {
		if strings.Contains(warned, "could not be dropped") || strings.Contains(warned, "was not dropped") {
			t.Errorf("a warning: %s", warned)
		}
	}

	next, _, err := sweep(t, f, dir)
	if got := found(succeeded(t, next, err)); got != "11 compared, 1 missing, 0 different, 1 ranges" {
		t.Errorf("the next sweep found: %s", got)
	}
	if got := idsIn(f, "dst"); got != "1a 2a 3a 4a 5a 6a 7a 8a 9a 10a 11a" {
		t.Errorf("after the next sweep the target holds %s", got)
	}
}

// The key read has a connection of its own. Where the source refuses its
// login, the sweep fails with the target and the watermark as they were, and
// no later pipeline of the run asks that source again: one more bad login
// could lock the account (#321, section 3). The password changes once the
// first connection is made.
func TestASweepWhoseSecondLoginIsRefusedFailsAndTheRunAsksNoMore(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01T10:00:00'), (2, N'a', '2026-01-10T10:00:00')")
	// A login of the test's own: the server's log is every test's.
	login := "scoot_reader_" + f.Schema
	password := "Pw-" + f.Schema + f.Project + "!9"
	f.Exec(fmt.Sprintf("CREATE LOGIN %s WITH PASSWORD = %s, CHECK_POLICY = OFF", sqltext.Bracket(login), sqltext.NString(password)))
	t.Cleanup(func() { f.Exec("DROP LOGIN " + sqltext.Bracket(login)) })
	f.Exec(fmt.Sprintf("CREATE USER %[1]s FOR LOGIN %[1]s", sqltext.Bracket(login)))
	t.Cleanup(func() { f.Exec("DROP USER " + sqltext.Bracket(login)) })
	f.Exec(fmt.Sprintf("GRANT SELECT ON %s TO %s", f.Table("src"), sqltext.Bracket(login)))
	vars := f.Env()
	vars["READER"], vars["READER_PASSWORD"] = login, password
	source := strings.NewReplacer(
		"user: {env: "+testdb.EnvMSSQLUser+"}", "user: {env: READER}",
		"password: {env: "+testdb.EnvMSSQLPassword+"}", "password: {env: READER_PASSWORD}").Replace(f.SourceFile())
	files := map[string]string{"scoot_project.yaml": f.ProjectFile(), "sources/src.yaml": source}
	for _, name := range []string{"a", "b"} {
		files["pipelines/"+name+".yaml"] = watermarkPipeline(f, "src", name, "changed_at")
	}
	dir := writeProject(t, files)
	first, _, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: dir}, nil)
	everySucceeded(t, first, err)
	before := loadStateOf(f, "a")

	changed := false
	sink := &watched{on: func(ev engine.Event) {
		// Said before the key read connects.
		if !changed && is(ev, engine.EventLog, "a") && strings.HasPrefix(ev.Message, "sweeps: ") {
			changed = true
			f.Exec(fmt.Sprintf("ALTER LOGIN %s WITH PASSWORD = N'another-one-9431!'", sqltext.Bracket(login)))
		}
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	result, err := local.New(engine.Options{LookupEnv: env(vars), Sink: sink, MinLevel: engine.LevelInfo}).Run(ctx, engine.RunRequest{ProjectDir: dir, Sweep: true})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("the password was never changed: the test proves nothing")
	}
	a, b := partOf(t, result, "a"), partOf(t, result, "b")
	if a.Error == nil || a.Error.Code != engine.FailExtractFailed {
		t.Fatalf("a: %+v, want %s", a.Error, engine.FailExtractFailed)
	}
	says(t, a.Error.Message, "the sweep could not connect to the source src a second time", "refused the login")
	if b.Error == nil || b.Error.Code != engine.BlockSourceUnreachable || !strings.Contains(b.Error.Message, "refused the login") {
		t.Errorf("b: %+v, want %s with the answer a was given", b.Error, engine.BlockSourceUnreachable)
	}
	if logins := f.Query("EXEC sys.xp_readerrorlog 0, 1, N'Login failed', N'" + login + "'"); len(logins) != 1 {
		t.Errorf("the server logged %d failed logins of %s, want 1", len(logins), login)
	}
	if a.Sweep != nil || idsIn(f, "a") != "1a 2a" || strings.Join(loadStateOf(f, "a"), "\n") != strings.Join(before, "\n") {
		t.Errorf("a compared %s, holds %s, and its load state is %q; want none, 1a 2a and %q", found(a), idsIn(f, "a"), loadStateOf(f, "a"), before)
	}
	if exists(t, f, "scoot_load_a") || exists(t, f, "scoot_load_a$keys") {
		t.Error("a table is left beside the target")
	}
}

// A key table that a killed sweep left is dropped by the pipeline's next run,
// swept or not, as a load table is: whatever holds its name is a leftover.
func TestTheNextRunDropsAKeyTableThatAKilledSweepLeft(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]func(*testing.T, *testdb.Fixture, string) (engine.RunResult, *events, error){
		"an ordinary run": runIn,
		"a sweep": func(t *testing.T, f *testdb.Fixture, dir string) (engine.RunResult, *events, error) {
			return sweep(t, f, dir)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			dir := tenDays(t, f)
			f.Exec("CREATE TABLE [" + f.Schema + "].[scoot_load_dst$keys] (other int NOT NULL)")
			f.Exec("INSERT INTO [" + f.Schema + "].[scoot_load_dst$keys] VALUES (1)")
			result, _, err := run(t, f, dir)
			succeeded(t, result, err)
			if exists(t, f, "scoot_load_dst$keys") {
				t.Error("the key table is still there")
			}
		})
	}
}

// The key table of one target is never the load table of another: a target
// named for another's keys is swept beside it in one run, each compared with
// its own source (#321, section 6).
func TestTheKeyTableOfATargetIsNoOtherTargetsLoadTable(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	for table, rows := range map[string]string{
		"src":      "(1, N'a', '2026-01-01T10:00:00'), (2, N'a', '2026-01-10T10:00:00')",
		"src_keys": "(1, N'k', '2026-01-01T10:00:00'), (2, N'k', '2026-01-02T10:00:00'), (3, N'k', '2026-01-10T10:00:00')",
	} {
		f.Exec("CREATE TABLE " + f.Table(table) + " (id int NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NULL)")
		f.Exec("INSERT INTO " + f.Table(table) + " VALUES " + rows)
	}
	dir := projectOf(t, f, map[string]string{
		"dst":       watermarkPipeline(f, "src", "dst", "changed_at"),
		"dst_keys":  watermarkPipeline(f, "src_keys", "dst_keys", "changed_at"),
		"dst__keys": watermarkPipeline(f, "src_keys", "dst__keys", "changed_at"),
	})
	first, _, err := runIn(t, f, dir)
	everySucceeded(t, first, err)
	for _, target := range []string{"dst", "dst_keys", "dst__keys"} {
		f.Exec("DELETE FROM " + f.Table(target) + " WHERE id = 1")
	}
	result, _, err := sweep(t, f, dir)
	everySucceeded(t, result, err)
	for target, want := range map[string]string{"dst": "2 compared, 1 missing, 0 different, 1 ranges", "dst_keys": "3 compared, 1 missing, 0 different, 1 ranges", "dst__keys": "3 compared, 1 missing, 0 different, 1 ranges"} {
		if got := found(partOf(t, result, target)); got != want {
			t.Errorf("%s: the sweep found: %s, want %s", target, got, want)
		}
	}
	if got := idsIn(f, "dst") + " and " + idsIn(f, "dst_keys"); got != "1a 2a and 1k 2k 3k" {
		t.Errorf("the targets hold %s, want 1a 2a and 1k 2k 3k", got)
	}
}

// A row at or past the start of the read is never dropped, whatever a column
// override makes of its watermark value: which rows are below the start is
// told by the source's own value. Here the override rounds the row at the
// watermark to a value below it, and its change is loaded as on any run.
func TestASweepDropsNoRowAtTheStartThatAnOverrideRoundsBelowIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'a', '2026-01-01T10:00:00'), (2, N'a', '2026-01-10T10:00:00.200')")
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at") + "columns:\n  changed_at:\n    type: datetime2(0)\n"})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	// A range is read, and the row at the watermark has changed.
	f.Exec("DELETE FROM " + f.Table("dst") + " WHERE id = 1")
	f.Exec("UPDATE " + f.Table("src") + " SET note = N'b' WHERE id = 2")

	result, _, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "2 compared, 1 missing, 0 different, 1 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	if got := idsIn(f, "dst"); got != "1a 2b" {
		t.Errorf("after the sweep the target holds %s, want 1a 2b", got)
	}
	if got := summary(p); got != "2 2 1 null" {
		t.Errorf("the change summary is %s, want 2 2 1 null", got)
	}
}

// A sweep reads the target a few times over however many rows it finds. The
// server once chose to scan a heap for each row that was different, since it
// expected none (#330). That holds for both statements that join the key table
// to the target: the one that finds the ranges and the count of the rows the
// source no longer has. What is found is the same, also where the target holds
// a key on two rows that a hand put there: a row the target holds with its
// watermark value is not different.
func TestASweepDoesNotReadAHeapOnceForEachRowItFinds(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	// The server tells what a statement read in its plan cache only while it
	// keeps the plan there, which it need not (#452). So the target is in a
	// database of the test's own that keeps what every statement read.
	d := testdb.NewDatabase(t)
	keepPlans(t, d)
	execute(t, d, "CREATE TABLE dbo.src (id int NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NULL)")
	execute(t, d, "INSERT INTO dbo.src VALUES (20000, N'a', '2026-02-01T00:00:00')")
	execute(t, d, "INSERT INTO dbo.src SELECT TOP (19999) n, N'a', DATEADD(minute, n, '2026-01-01') FROM (SELECT ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) AS n FROM sys.all_objects a CROSS JOIN sys.all_objects b) AS v")
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml": strings.Replace(f.ProjectFile(), "database: "+testdb.Database()+"\n", "database: "+d.Database()+"\n", 1),
		"sources/src.yaml":   d.SourceFile(),
		"pipelines/dst.yaml": "source: src\ntable: dbo.src\ntarget: dbo.dst\nstrategy: merge\nkey: [id]\nwatermark: changed_at\n",
	})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)

	// 400 rows that are different, 30 that are missing, one the target holds
	// twice, once as the source has it, and 300 the source does not have.
	execute(t, d, "UPDATE dbo.dst SET changed_at = DATEADD(second, -1, changed_at) WHERE id BETWEEN 5001 AND 5400; "+
		"DELETE dbo.dst WHERE id BETWEEN 6001 AND 6030; "+
		"INSERT INTO dbo.dst SELECT id, N'b', DATEADD(second, -1, changed_at) FROM dbo.src WHERE id = 7000; "+
		"INSERT INTO dbo.dst SELECT id + 30000, N'c', changed_at FROM dbo.src WHERE id BETWEEN 8001 AND 8300")
	result, _, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "20000 compared, 30 missing, 400 different, 2 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	if got := notAtSource(t, p); got != 300 {
		t.Errorf("the sweep counted %d rows the source no longer has, want 300", got)
	}

	// What the server tells below does not rest on a plan it still has.
	execute(t, d, "ALTER DATABASE SCOPED CONFIGURATION CLEAR PROCEDURE_CACHE")
	pages := mssql.Int(value(t, d, "SELECT SUM(used_page_count) FROM sys.dm_db_partition_stats WHERE object_id = OBJECT_ID(N'dbo.dst')"))
	for what, text := range map[string]string{
		"the comparison": "WITH k AS (SELECT k.%",
		"the count of the rows the source no longer has": "SELECT COUNT[_]BIG(*) FROM % AS t WHERE NOT EXISTS (SELECT 1 FROM %$keys] AS k WHERE %",
	} {
		if read := pagesRead(t, d, text); read > 20*pages {
			t.Errorf("%s read %d pages of a target of %d: it read the target once for each row it found", what, read, pages)
		} else {
			t.Logf("%s read %d pages of a target of %d", what, read, pages)
		}
	}
}

// pagesRead is the pages read by the one statement LIKE the pattern that a
// database has kept (keepPlans). The server writes there in the background, so
// a statement that has ended may not be in it yet.
func pagesRead(t *testing.T, d *testdb.OwnDatabase, pattern string) int64 {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(200 * time.Millisecond) {
		rows, err := d.Query(t.Context(), "SELECT s.last_logical_io_reads FROM sys.query_store_query_text AS x JOIN sys.query_store_query AS q ON q.query_text_id = x.query_text_id "+
			"JOIN sys.query_store_plan AS p ON p.query_id = q.query_id JOIN sys.query_store_runtime_stats AS s ON s.plan_id = p.plan_id "+
			"WHERE x.query_sql_text LIKE "+sqltext.NString(pattern))
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 1 {
			return mssql.Int(rows[0][0])
		}
		if len(rows) > 1 || time.Now().After(deadline) {
			t.Fatalf("the server tells of %d statements LIKE %s, want 1", len(rows), pattern)
		}
	}
}
