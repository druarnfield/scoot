package local_test

import (
	"context"
	"fmt"
	"maps"
	"os"
	"regexp"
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
// in the order of changed_at. Or it is a run to hold a sweep beside.
type sweepCase struct {
	name string
	// sweeps is false for a run a sweep is held beside.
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
	// gone has the target hold a hundredth more rows, whose keys the source
	// does not have.
	gone bool
	// instead is how the rows are loaded without a sweep; empty for an
	// ordinary run, which does not find them.
	instead string
}

// The ways to load what a sweep would find without one: an ordinary merge
// whose source returns those rows and the ordinary read's and no other, a
// reread from the lowest of them on, and a reread of every row.
const (
	bySameRows   = "same rows"
	byRereadFrom = "reread from"
	byReread     = "reread"
)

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
	together := func(name string, n int) sweepCase {
		return sweepCase{name: name, sweeps: true, which: fmt.Sprintf("place >= %d AND place < %d", rows/2, rows/2+n), first: rows / 2, last: rows/2 + n - 1}
	}
	// One row in every apart places, n of them or as many as there are.
	scattered := func(name string, apart, n int) sweepCase {
		first := apart / 2
		n = min(n, (below-1-first)/apart+1)
		return sweepCase{name: name, sweeps: true, which: fmt.Sprintf("place %% %d = %d AND place < %d", apart, first, first+(n-1)*apart+1), first: first, last: first + (n-1)*apart, apart: apart}
	}
	instead := func(c sweepCase, name, how string) sweepCase {
		c.name, c.sweeps, c.instead = name, false, how
		return c
	}
	changed := together("1% changed together", rows/100)
	changed.changed = true
	outage, thinly := together("1% missing together", rows/100), scattered("1% missing scattered", 100, rows)
	return []sweepCase{
		{name: "an ordinary run"},
		{name: "nothing missing", sweeps: true},
		together("0.1% missing together", rows/1000),
		outage,
		changed,
		scattered("0.1% missing scattered", 1000, rows),
		thinly,
		scattered("missing in 200 places", below/mostRanges, mostRanges),
		{name: "1% no longer at the source", sweeps: true, gone: true},
		instead(outage, "1% missing together, a merge of the same rows", bySameRows),
		instead(thinly, "1% missing scattered, a merge of the same rows", bySameRows),
	}
}

// rereadCases are what a sweep would find, loaded by a reread.
func rereadCases(rows int) []sweepCase {
	var of []sweepCase
	for _, c := range sweepCases(rows) {
		switch {
		case !c.sweeps:
			continue
		case c.name == "1% missing together":
			c.name, c.instead = "1% missing together, a reread from there on", byRereadFrom
		case c.name == "1% missing scattered":
			c.name, c.instead = "1% missing scattered, a reread of every row", byReread
		default:
			continue
		}
		c.sweeps = false
		of = append(of, c)
	}
	return of
}

// chosen are the cases whose name SCOOT_MEASURE_SWEEP_CASES, a regular
// expression, is found in, or all of them.
func chosen(t *testing.T, all []sweepCase) []sweepCase {
	t.Helper()
	asked, err := regexp.Compile(os.Getenv("SCOOT_MEASURE_SWEEP_CASES"))
	if err != nil {
		t.Fatal(err)
	}
	of := slices.DeleteFunc(all, func(c sweepCase) bool { return !asked.MatchString(c.name) })
	if len(of) == 0 {
		t.Fatalf("SCOOT_MEASURE_SWEEP_CASES is %q, and no case has it in its name", asked)
	}
	return of
}

// sweepColumns are the figures of a sweep.
var sweepColumns = []string{"sweep", "key read", "key fill", "one source row a key", "comparison and ranges", "rows not at source", "the rest of the sweep", "read", "load", "drop what is held", "keys only alike", "locked", "whole run"}

// TestMeasureMergeUnderASweep times a sweep part by part, on a source and a
// target that hold the same rows but for those the case is about, beside an
// ordinary run and an ordinary merge of the same rows. Each run loads them
// again, so every round finds the target alike.
func TestMeasureMergeUnderASweep(t *testing.T) {
	rows, rounds := measured(t)
	b := newBench(t, rows)
	b.keepsPlans()
	cases, figures := chosen(t, sweepCases(rows)), table{columns: sweepColumns}
	defer figures.log(t, fmt.Sprintf("a sweep of %d rows, %d rounds", rows, rounds))
	for i, key := range []string{"order_id", "order_code"} {
		t.Run(key, func(t *testing.T) {
			for j, layout := range layouts(key) {
				name := fmt.Sprintf("orders_swept_%d%d", i, j)
				t.Run(layout.name, func(t *testing.T) { b.on(t).sweeps(name, key, layout, cases, rounds, &figures) })
			}
		})
	}
}

// keyAndLayout is a kind of target.
type keyAndLayout struct {
	key    string
	layout layout
}

// furthestApart are the two targets that differ most: a heap with a key of
// whole numbers, and an index on a key of text.
func furthestApart() []keyAndLayout {
	return []keyAndLayout{{"order_id", layouts("order_id")[0]}, {"order_code", layouts("order_code")[1]}}
}

// TestMeasureMergeRereadBesideASweep times the other way to load what a sweep
// finds, a reread, on the two targets furthest apart. It has a test of its own
// because one takes many times as long as a sweep.
func TestMeasureMergeRereadBesideASweep(t *testing.T) {
	rows, rounds := measured(t)
	b := newBench(t, rows)
	b.keepsPlans()
	figures := table{columns: []string{"read", "load", "keys only alike", "delete", "insert", "locked", "whole run"}}
	defer figures.log(t, fmt.Sprintf("rereads of %d rows, %d rounds", rows, rounds))
	for _, on := range furthestApart() {
		t.Run(on.key, func(t *testing.T) {
			t.Run(on.layout.name, func(t *testing.T) {
				b.on(t).sweeps("reread_by_"+on.key, on.key, on.layout, rereadCases(rows), rounds, &figures)
			})
		})
	}
}

// sweeps measures every case on a target of one layout, made for it and
// dropped. What was measured is printed also where the measurement is stopped.
func (b *bench) sweeps(name, key string, layout layout, cases []sweepCase, rounds int, figures *table) {
	t := b.t
	pipeline := fmt.Sprintf("strategy: merge\nkey: [%s]\nwatermark: changed_at\noverlap: %d minutes\n%s", key, b.rows/10_000, layout.index)
	dir := b.project(name, pipeline)
	t.Logf("the first run took %s; the target is %s", b.first(dir), b.size(name))
	defer b.dropTarget(name)
	took := map[string]*measuredCase{}
	defer func() {
		for _, c := range cases {
			if of := took[c.name]; of != nil {
				of.log(t, b.label+key+", "+layout.name+", "+c.name, figures)
			}
		}
	}()
	// One run makes the target's statistics, for the rounds that count to
	// find: a sweep where a case sweeps.
	warm := max(0, slices.IndexFunc(cases, func(c sweepCase) bool { return c.sweeps }))
	for round := range rounds + 1 {
		for i, c := range cases {
			if !counted(round, rounds) && i != warm {
				continue
			}
			of := b.sweepsOnce(name, dir, pipeline, c)
			if !counted(round, rounds) {
				continue
			}
			if took[c.name] == nil {
				took[c.name] = &measuredCase{plans: map[string][]string{}, most: map[string]taken{}}
			}
			took[c.name].add(b, of)
			t.Logf("%s: the server waited for %s; the machine's load was %s", c.name, of.waited, machineLoad())
		}
	}
}

// sweepsOnce sets the target back for a case, makes its run and checks it.
func (b *bench) sweepsOnce(name, dir, pipeline string, c sweepCase) turn {
	b.t.Helper()
	toFind := b.setBack(name, c)
	// The ordinary read: the last thousandth of the rows, and the row the
	// recorded watermark is from.
	read := b.rows/1000 + 1
	req, reads, loads := engine.RunRequest{ProjectDir: dir, Sweep: c.sweeps}, read, read+toFind
	switch c.instead {
	case bySameRows:
		req.ProjectDir = b.sameRows(name, pipeline, c, read)
		req.RereadFrom = firstOrder(b.rows).Format("2006-01-02 15:04:05")
		reads = read + toFind
	case byRereadFrom:
		req.RereadFrom = firstOrder(b.rows).Add(time.Duration(c.first) * orderEvery).Format("2006-01-02 15:04:05")
		reads = b.rows - c.first
		loads = reads
	case byReread:
		req.Reread, reads, loads = true, b.rows, b.rows
	default:
		if c.sweeps {
			_, between := c.ranges(toFind)
			reads += between
		} else if toFind > 0 {
			b.t.Fatalf("%s: an ordinary run does not load them", c.name)
		}
	}
	b.forgetPlans()
	of := b.run(req, reads, loads)
	gone := b.takeGone(name, c)
	b.compared(&of, c, toFind, gone)
	return of
}

// sameRows makes a project whose source is a view of the rows a sweep loads for
// a case and no other: the rows to find, and the last ones, which the ordinary
// read takes in.
func (b *bench) sameRows(name, pipeline string, c sweepCase, read int) (dir string) {
	b.t.Helper()
	if _, err := b.src.Exec(context.Background(), fmt.Sprintf("CREATE OR ALTER VIEW dbo.orders_to_load AS SELECT o.* FROM dbo.orders AS o CROSS APPLY (SELECT DATEDIFF_BIG(second, '%s', o.changed_at) / 6 AS place) AS p WHERE (%s) OR place >= %d",
		firstOrder(b.rows).Format("2006-01-02 15:04:05"), c.which, b.rows-read)); err != nil {
		b.t.Fatal(err)
	}
	from := *b
	from.sourceObject = "dbo.orders_to_load"
	return from.project(name, pipeline)
}

// measuredCase is what the counted rounds of a case took.
type measuredCase struct {
	turns []turn
	plans map[string][]string
	most  map[string]taken
}

// add takes in a run, whose plans the databases still hold.
func (m *measuredCase) add(b *bench, of turn) {
	b.t.Helper()
	m.turns = append(m.turns, of)
	for _, part := range parts {
		if _, sent := of.took[part.name]; sent {
			plan, took := b.planUsed(part)
			m.plans[part.name] = append(m.plans[part.name], plan)
			had := m.most[part.name]
			m.most[part.name] = taken{max(had.memory, took.memory), max(had.tempdb, took.tempdb)}
		}
	}
}

func (m *measuredCase) log(t *testing.T, name string, figures *table) {
	t.Helper()
	figures.add(t, name, m.turns)
	for _, part := range slices.Sorted(maps.Keys(m.plans)) {
		t.Logf("%s, %s: %s; at most %d MB of memory and %d MB of tempdb", name, part, eachPlan(m.plans[part]), m.most[part].memory, m.most[part].tempdb)
	}
	var keys, fill, run []int64
	for _, of := range m.turns {
		run = append(run, of.space.runLog)
		if of.swept != nil {
			keys, fill = append(keys, of.space.keyTable), append(fill, of.space.fillLog)
		}
	}
	if len(keys) > 0 {
		t.Logf("%s: the key table was %s MB, and its fill wrote %s MB to the log", name, spreadMB(keys), spreadMB(fill))
	}
	t.Logf("%s: the whole run wrote %s MB to the target's log", name, spreadMB(run))
	if m.turns[0].crossed != (crossed{}) {
		logCrossed(t, name, m.turns)
	}
}

// setBack puts the target back to where the case has something to find, and
// returns how many rows that is.
func (b *bench) setBack(name string, c sweepCase) int {
	b.t.Helper()
	ctx, cancel := b.inTime()
	defer cancel()
	if c.gone {
		if _, err := b.dst.Exec(ctx, addGone(name, b.rows)); err != nil {
			b.t.Fatal(err)
		}
	}
	if c.which == "" {
		return 0
	}
	what := "DELETE o"
	if c.changed {
		what = "UPDATE o SET changed_at = DATEADD(second, -1, changed_at)"
	}
	n, err := b.dst.Exec(ctx, fmt.Sprintf("%s FROM (SELECT changed_at, DATEDIFF_BIG(second, '%s', changed_at) / 6 AS place FROM dbo.%s WITH (TABLOCK)) AS o WHERE %s",
		what, firstOrder(b.rows).Format("2006-01-02 15:04:05"), name, c.which))
	if err != nil {
		b.t.Fatal(err)
	}
	return int(n)
}

// addGone is the statement that gives a target a hundredth more rows, copies
// of some of its own under keys the source does not have.
func addGone(name string, rows int) string {
	const rest = "customer_id, order_date, status, quantity, amount, discount, note, created_at, changed_at, changed_or_null, version_id, version_code"
	return fmt.Sprintf("INSERT INTO dbo.%s WITH (TABLOCK) (order_id, order_code, %s) SELECT order_id + %d, REPLACE(order_code, 'ORD-', 'OLD-'), %[2]s FROM dbo.%[1]s WHERE order_id %% 100 = 50", name, rest, rows)
}

// takeGone takes those rows out again, and returns how many there were.
func (b *bench) takeGone(name string, c sweepCase) int {
	b.t.Helper()
	if !c.gone {
		return 0
	}
	ctx, cancel := b.inTime()
	defer cancel()
	n, err := b.dst.Exec(ctx, fmt.Sprintf("DELETE FROM dbo.%s WITH (TABLOCK) WHERE order_id > %d", name, b.rows))
	if err != nil {
		b.t.Fatal(err)
	}
	if want := int64(b.rows / 100); n != want {
		b.t.Fatalf("%s: the target held %d rows the source has not, want %d", c.name, n, want)
	}
	return int(n)
}

// compared checks that a run swept as its case has it, that the server told of
// every part of it, and gives what is left of the sweep's time once the parts
// on the server are taken off: DuckDB's test for a NULL key, and scoot's own.
func (b *bench) compared(of *turn, c sweepCase, toFind, gone int) {
	b.t.Helper()
	if !c.sweeps {
		return
	}
	want := engine.RunSweep{Compared: int64(b.rows), Missing: int64(toFind), NotAtSource: int64(gone)}
	if c.changed {
		want.Missing, want.Different = 0, int64(toFind)
	}
	ranges, _ := c.ranges(toFind)
	want.Ranges = ranges
	if s := of.swept; s == nil || s.Compared != want.Compared || s.Missing != want.Missing || s.Different != want.Different || s.Ranges != want.Ranges || s.NotAtSource != want.NotAtSource {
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
	if of.space.keyTable == 0 {
		b.t.Fatalf("%s: the key table was never seen", c.name)
	}
}

// keepsPlans has both databases keep their plans.
func (b *bench) keepsPlans() {
	b.t.Helper()
	for _, d := range b.keep() {
		keepPlans(b.t, d)
	}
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
	for _, d := range b.keep() {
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
	if b.far != nil && (p.name == "key read" || p.name == "read") {
		return b.far.plan(p.name)
	}
	for _, d := range b.keep() {
		if plan, took, kept := planKeptIn(b.t, d, p.pattern()); kept {
			return plan, took
		}
	}
	return "no plan was kept", taken{}
}

// planKeptIn is the plan a database has kept of the last statement LIKE the
// pattern, and what the statement took.
func planKeptIn(t *testing.T, d *testdb.OwnDatabase, pattern string) (string, taken, bool) {
	t.Helper()
	rows, err := d.Query(context.Background(), `WITH XMLNAMESPACES (DEFAULT 'http://schemas.microsoft.com/sqlserver/2004/07/showplan'),
used AS (SELECT TOP (1) p.plan_id, TRY_CAST(p.query_plan AS xml) AS query_plan, s.max_query_max_used_memory / 128 AS memory, s.max_tempdb_space_used / 128 AS spilt, s.max_dop
	FROM sys.query_store_query_text AS x JOIN sys.query_store_query AS q ON q.query_text_id = x.query_text_id JOIN sys.query_store_plan AS p ON p.query_id = q.query_id
	JOIN sys.query_store_runtime_stats AS s ON s.plan_id = p.plan_id
	WHERE x.query_sql_text LIKE `+sqltext.NString(pattern)+` AND x.query_sql_text NOT LIKE N'%query_store%' ORDER BY s.last_execution_time DESC)
SELECT CONCAT(`+planStep+`), u.memory, u.spilt, u.max_dop
FROM used AS u CROSS APPLY u.query_plan.nodes('//RelOp') AS n (r) WHERE `+planSteps)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		return "no plan was kept", taken{}, false
	}
	steps := make([]string, len(rows))
	for i, row := range rows {
		steps[i] = strings.Join(strings.Fields(mssql.String(row[0])), " ")
	}
	return fmt.Sprintf("%s (%d threads)", strings.Join(steps, " < "), mssql.Int(rows[0][3])), taken{mssql.Int(rows[0][1]), mssql.Int(rows[0][2])}, true
}

// waits is how long the server's sessions have waited in all, by what for,
// without the waits of a server that has nothing to do.
func (b *bench) waits() map[string]int64 {
	b.t.Helper()
	return waitsOn(b.t, b.dst)
}

// waitsOn is the same of the server a database is on.
func waitsOn(t *testing.T, d *testdb.OwnDatabase) map[string]int64 {
	t.Helper()
	of := map[string]int64{}
	rows, err := d.Query(context.Background(), `SELECT wait_type, wait_time_ms FROM sys.dm_os_wait_stats WHERE wait_time_ms > 0
	AND wait_type NOT LIKE N'%SLEEP%' AND wait_type NOT LIKE N'%QUEUE%' AND wait_type NOT LIKE N'XE%' AND wait_type NOT LIKE N'QDS%' AND wait_type NOT LIKE N'HADR%'
	AND wait_type NOT LIKE N'BROKER%' AND wait_type NOT LIKE N'PREEMPTIVE%' AND wait_type NOT LIKE N'SP_SERVER%' AND wait_type NOT LIKE N'SOS_WORK_DISPATCHER' AND wait_type NOT LIKE N'WAITFOR%' AND wait_type NOT LIKE N'PVS%' AND wait_type NOT LIKE N'PWAIT%' AND wait_type NOT LIKE N'%TASK_STOP' AND wait_type NOT LIKE N'PARALLEL_REDO%' AND wait_type NOT IN (N'REQUEST_FOR_DEADLOCK_SEARCH', N'DIRTY_PAGE_POLL', N'SOS_WORKER_MIGRATION', N'CHECKPOINT_QUEUE') AND wait_type NOT LIKE N'CLR%'`)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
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
