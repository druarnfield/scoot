package local_test

import (
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The measurement of a sweep, by the harness of measure_merge_test.go: run by
// hand, the small trial through `make measure-sweep` and one size through
// `make measure-merge MEASURE=UnderASweep`, and skipped otherwise. The figures
// are in docs/maintainers/merge-on-a-large-target.md.

// sweepCase is what a sweep is to find in the target: which of the source's
// rows it lacks, or holds as they were before a change, each told by its place
// in the order of changed_at.
type sweepCase struct {
	name string
	// sweeps is false for the ordinary run a sweep is held beside.
	sweeps bool
	// which is the condition on place of the rows to find, and first and last
	// are the places of the lowest and the highest of them. Empty is none.
	which       string
	first, last int
	// changed has the target hold those rows with an older changed_at, where
	// it otherwise lacks them.
	changed bool
	// apart is how many places lie from one of the rows to the next, where
	// they are not next to each other.
	apart int
}

// mostRanges is the most ranges a sweep reads again: mostRanges of
// internal/pipelinerun/sweep.go.
const mostRanges = 200

// ranges is how many ranges a sweep reads again to find the case's rows, and
// how many rows are in them. Rows next to each other are one range. Of rows
// apart, each is a range of its own while there are ranges left: the gaps are
// as wide as each other, so the lowest stay apart, and the last range takes in
// every row from there to the last one to find.
func (c sweepCase) ranges(toFind int) (ranges, rows int) {
	switch {
	case toFind == 0:
		return 0, 0
	case c.apart == 0:
		return 1, c.last - c.first + 1
	case toFind <= mostRanges:
		return toFind, toFind
	}
	return mostRanges, mostRanges - 1 + c.last - (c.first + (mostRanges-1)*c.apart) + 1
}

// sweepCases are the cases for a number of rows. The ordinary read takes in
// the last thousandth of the rows and one more, and no case has a row to find there:
// a sweep compares only what is below.
func sweepCases(rows int) []sweepCase {
	below := rows - rows/1000 - 1
	scattered := 50 + (below-1-50)/100*100
	return []sweepCase{
		{name: "an ordinary run"},
		{name: "nothing missing", sweeps: true},
		{name: "1% missing together", sweeps: true, which: fmt.Sprintf("place >= %d AND place < %d", rows/2, rows/2+rows/100), first: rows / 2, last: rows/2 + rows/100 - 1},
		{name: "1% changed together", sweeps: true, changed: true, which: fmt.Sprintf("place >= %d AND place < %d", rows/2, rows/2+rows/100), first: rows / 2, last: rows/2 + rows/100 - 1},
		{name: "1% missing scattered", sweeps: true, which: fmt.Sprintf("place %% 100 = 50 AND place < %d", below), first: 50, last: scattered, apart: 100},
	}
}

// TestMeasureMergeUnderASweep times a sweep part by part, on a source and a
// target that hold the same rows but for those the case is about. A sweep
// loads them again, so every round finds the target alike.
func TestMeasureMergeUnderASweep(t *testing.T) {
	rows, rounds := measured(t)
	b := newBench(t, rows)
	for _, d := range []*testdb.OwnDatabase{b.src, b.dst} {
		keepPlans(t, d)
	}
	figures := table{columns: []string{"sweep", "key read", "key fill", "one source row a key", "comparison and ranges", "rows not at source", "the rest of the sweep", "read", "load", "drop what is held", "keys only alike", "locked", "whole run"}}
	for i, key := range []string{"order_id", "order_code"} {
		t.Run(key, func(t *testing.T) {
			for j, layout := range layouts(key)[:2] {
				name := fmt.Sprintf("orders_swept_%d%d", i, j)
				t.Run(layout.name, func(t *testing.T) { b.on(t).sweeps(name, key, layout, rounds, &figures) })
			}
		})
	}
	figures.log(t, fmt.Sprintf("a sweep of %d rows, %d rounds", rows, rounds))
}

// sweeps measures every case on a target of one layout, made for it and
// dropped.
func (b *bench) sweeps(name, key string, layout layout, rounds int, figures *table) {
	t := b.t
	cases := sweepCases(b.rows)
	// The ordinary read: the last thousandth of the rows, and the row the
	// recorded watermark is from.
	read := b.rows/1000 + 1
	dir := b.project(name, fmt.Sprintf("strategy: merge\nkey: [%s]\nwatermark: changed_at\noverlap: %d minutes\n%s", key, b.rows/10_000, layout.index))
	t.Logf("the first run took %s; the target is %s", b.first(dir), b.size(name))
	defer b.dropTarget(name)
	turns, plans, most := map[string][]turn{}, map[string]map[string][]string{}, map[string]taken{}
	for round := range rounds + 1 {
		for i, c := range cases {
			// One sweep makes the target's statistics, for the rounds that
			// count to find.
			if !counted(round, rounds) && i != 1 {
				continue
			}
			toFind := b.setBack(name, c)
			_, between := c.ranges(toFind)
			b.forgetPlans()
			of := b.run(engine.RunRequest{ProjectDir: dir, Sweep: c.sweeps}, read+between, read+toFind)
			b.compared(&of, c, toFind)
			if !counted(round, rounds) {
				continue
			}
			turns[c.name] = append(turns[c.name], of)
			if plans[c.name] == nil {
				plans[c.name] = map[string][]string{}
			}
			for _, part := range parts {
				if _, sent := of.took[part.name]; sent {
					plan, took := b.planUsed(part)
					plans[c.name][part.name] = append(plans[c.name][part.name], plan)
					had := most[c.name+part.name]
					most[c.name+part.name] = taken{max(had.memory, took.memory), max(had.tempdb, took.tempdb)}
				}
			}
			t.Logf("%s: the server waited for %s; the machine's load was %s", c.name, of.waited, machineLoad())
		}
	}
	for _, c := range cases {
		figures.add(t, key+", "+layout.name+", "+c.name, turns[c.name])
		for _, part := range slices.Sorted(maps.Keys(plans[c.name])) {
			took := most[c.name+part]
			t.Logf("%s, %s: %s; at most %d MB of memory and %d MB of tempdb", c.name, part, eachPlan(plans[c.name][part]), took.memory, took.tempdb)
		}
	}
}

// setBack puts the target back to where the case has something to find, and
// returns how many rows that is.
func (b *bench) setBack(name string, c sweepCase) int {
	b.t.Helper()
	if c.which == "" {
		return 0
	}
	what := "DELETE o"
	if c.changed {
		what = "UPDATE o SET changed_at = DATEADD(second, -1, changed_at)"
	}
	n, err := b.dst.Exec(context.Background(), fmt.Sprintf("%s FROM (SELECT changed_at, DATEDIFF_BIG(second, '%s', changed_at) / 6 AS place FROM dbo.%s WITH (TABLOCK)) AS o WHERE %s",
		what, firstOrder(b.rows).Format("2006-01-02 15:04:05"), name, c.which))
	if err != nil {
		b.t.Fatal(err)
	}
	return int(n)
}

// compared checks that a run swept as its case has it, that the server told of
// every part of it, and gives what is left of the sweep's time once the parts
// on the server are taken off: DuckDB's test for a NULL key, and scoot's own.
func (b *bench) compared(of *turn, c sweepCase, toFind int) {
	b.t.Helper()
	if !c.sweeps {
		return
	}
	want := engine.RunSweep{Compared: int64(b.rows), Missing: int64(toFind)}
	if c.changed {
		want.Missing, want.Different = 0, int64(toFind)
	}
	ranges, _ := c.ranges(toFind)
	want.Ranges = ranges
	if s := of.swept; s == nil || s.Compared != want.Compared || s.Missing != want.Missing || s.Different != want.Different || s.Ranges != want.Ranges || s.NotAtSource != 0 {
		b.t.Fatalf("%s: the sweep found %+v, want %+v", c.name, s, want)
	}
	of.took["sweep"] = time.Duration(of.swept.MS) * time.Millisecond
	rest := of.took["sweep"]
	for _, name := range []string{"key read", "key fill", "one source row a key", "comparison and ranges", "rows not at source"} {
		took, told := of.took[name]
		if !told {
			b.t.Fatalf("%s: the server did not tell of the %s: the statement is not written as sweepParts has it", c.name, name)
		}
		rest -= took
	}
	of.took["the rest of the sweep"] = rest
}

// keepPlans has a database keep the plan of every statement and what it cost,
// also of one that asks not to be kept in the server's cache, as the test for
// one row for each key does.
func keepPlans(t *testing.T, d *testdb.OwnDatabase) {
	t.Helper()
	if _, err := d.Exec(context.Background(), "ALTER DATABASE "+sqltext.Bracket(d.Database())+" SET QUERY_STORE = ON (OPERATION_MODE = READ_WRITE, QUERY_CAPTURE_MODE = ALL)"); err != nil {
		t.Fatal(err)
	}
}

// forgetPlans leaves only the next run's to be found.
func (b *bench) forgetPlans() {
	b.t.Helper()
	for _, d := range []*testdb.OwnDatabase{b.src, b.dst} {
		if _, err := d.Exec(context.Background(), "ALTER DATABASE "+sqltext.Bracket(d.Database())+" SET QUERY_STORE CLEAR ALL"); err != nil {
			b.t.Fatal(err)
		}
	}
}

// taken is the memory and the space in tempdb a statement took, in MB.
type taken struct{ memory, tempdb int64 }

// planUsed is the plan the last run had for a part, and what it took.
func (b *bench) planUsed(p part) (string, taken) {
	b.t.Helper()
	for _, d := range []*testdb.OwnDatabase{b.dst, b.src} {
		rows, err := d.Query(context.Background(), `WITH XMLNAMESPACES (DEFAULT 'http://schemas.microsoft.com/sqlserver/2004/07/showplan'),
used AS (SELECT TOP (1) p.plan_id, TRY_CAST(p.query_plan AS xml) AS query_plan, s.max_query_max_used_memory / 128 AS memory, s.max_tempdb_space_used / 128 AS spilt, s.max_dop
	FROM sys.query_store_query_text AS x JOIN sys.query_store_query AS q ON q.query_text_id = x.query_text_id JOIN sys.query_store_plan AS p ON p.query_id = q.query_id
	JOIN sys.query_store_runtime_stats AS s ON s.plan_id = p.plan_id
	WHERE x.query_sql_text LIKE `+sqltext.NString(p.pattern())+` AND x.query_sql_text NOT LIKE N'%query_store%' ORDER BY s.last_execution_time DESC)
SELECT CONCAT(`+planStep+`), u.memory, u.spilt, u.max_dop
FROM used AS u CROSS APPLY u.query_plan.nodes('//RelOp') AS n (r) WHERE `+planSteps)
		if err != nil {
			b.t.Fatal(err)
		}
		if len(rows) > 0 {
			steps := make([]string, len(rows))
			for i, row := range rows {
				steps[i] = strings.Join(strings.Fields(mssql.String(row[0])), " ")
			}
			return fmt.Sprintf("%s (%d threads)", strings.Join(steps, " < "), mssql.Int(rows[0][3])), taken{mssql.Int(rows[0][1]), mssql.Int(rows[0][2])}
		}
	}
	return "no plan was kept", taken{}
}

// waits is how long the server's sessions have waited in all, by what for,
// without the waits of a server that has nothing to do.
func (b *bench) waits() map[string]int64 {
	b.t.Helper()
	of := map[string]int64{}
	for _, row := range b.f.Query(`SELECT wait_type, wait_time_ms FROM sys.dm_os_wait_stats WHERE wait_time_ms > 0
	AND wait_type NOT LIKE N'%SLEEP%' AND wait_type NOT LIKE N'%QUEUE%' AND wait_type NOT LIKE N'XE%' AND wait_type NOT LIKE N'QDS%' AND wait_type NOT LIKE N'HADR%'
	AND wait_type NOT LIKE N'BROKER%' AND wait_type NOT LIKE N'PREEMPTIVE%' AND wait_type NOT LIKE N'SP_SERVER%' AND wait_type NOT LIKE N'SOS_WORK_DISPATCHER' AND wait_type NOT LIKE N'WAITFOR%' AND wait_type NOT LIKE N'PVS%' AND wait_type NOT LIKE N'PWAIT%' AND wait_type NOT LIKE N'%TASK_STOP' AND wait_type NOT LIKE N'PARALLEL_REDO%' AND wait_type NOT IN (N'REQUEST_FOR_DEADLOCK_SEARCH', N'DIRTY_PAGE_POLL', N'SOS_WORKER_MIGRATION', N'CHECKPOINT_QUEUE') AND wait_type NOT LIKE N'CLR%'`) {
		of[mssql.String(row[0])] = mssql.Int(row[1])
	}
	return of
}

// waitedMost is what the sessions waited for longest between two looks.
func waitedMost(before, after map[string]int64) string {
	var names []string
	for name, ms := range after {
		if after[name] = ms - before[name]; after[name] > 0 {
			names = append(names, name)
		}
	}
	slices.SortFunc(names, func(a, b string) int { return int(after[b] - after[a]) })
	var most []string
	for _, name := range names[:min(5, len(names))] {
		most = append(most, fmt.Sprintf("%s %d ms", name, after[name]))
	}
	return strings.Join(most, ", ")
}

// machineLoad is the machine's load average over the last minute, which tells
// a round that something else disturbed. It is unknown but on Linux.
func machineLoad() string {
	load, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return "unknown"
	}
	last, _, _ := strings.Cut(string(load), " ")
	return last
}
