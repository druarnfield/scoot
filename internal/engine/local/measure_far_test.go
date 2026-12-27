package local_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The measurement of a sweep whose source is on another server than its
// target (#368). It is run by hand: against the dev servers through
// `make measure-sweep-dev-servers`, and against the test databases, to try the
// harness, through `make measure-sweep-far`. Every other test run skips it.
// The target is the SQL Server the harness calls 2019 and the SQL Server
// source the one it calls 2017, whatever versions they are.

// farSource is a source on another server than the target.
type farSource struct {
	// file is its source file, and env the variables that refers to beyond
	// the fixture's.
	file string
	env  map[string]string
	// ready empties its memory, where the bench does not.
	ready func()
	// plan is how it read for the last statement of a part of the run.
	plan func(part string) (string, taken)
	// waited is what its sessions have waited for so far; nil where that is
	// not known.
	waited func() map[string]int64
	// wire and target are what crosses the network from and to each server.
	wire, target *wire
}

// crossed is what a run moved over the network, in bytes: from the source,
// how much of that by the time a sweep's keys were there, and to and from the
// target.
type crossed struct{ fromSource, keys, toTarget, fromTarget int64 }

// engine is scoot as a run is measured with it, and what to add to the run's
// figures at its end. A source on another server is timed where scoot is: the
// key read ends when its last row has arrived, which scoot is asked to tell
// twenty times a second.
func (s *farSource) engine(b *bench) (engine.Engine, func(*turn, engine.PipelineResult)) {
	if s.ready != nil {
		s.ready()
	}
	keys := &keysArrived{rows: int64(b.rows), from: s.wire}
	var waited map[string]int64
	if s.waited != nil {
		waited = s.waited()
	}
	source, target := s.wire.moved(), s.target.moved()
	eng := local.NewProgress(engine.Options{LookupEnv: env(b.env()), Sink: keys}, 50*time.Millisecond)
	return eng, func(of *turn, p engine.PipelineResult) {
		// The connections are closed by now, and the last look has them.
		now, there := s.wire.moved(), s.target.moved()
		of.crossed = crossed{fromSource: now.received - source.received, toTarget: there.sent - target.sent, fromTarget: there.received - target.received}
		if s.waited != nil {
			of.waited += "; the source's for " + waitedMost(waited, s.waited())
		}
		of.took["read"] = of.took["extract"]
		if p.Sweep == nil {
			return
		}
		of.took["read"] -= time.Duration(p.Sweep.MS) * time.Millisecond
		if keys.told {
			of.took["key read"] = keys.took
			of.crossed.keys = keys.received - source.received
		}
	}
}

// farColumns are the figures of a run from a source on another server.
var farColumns = []string{"whole run", "sweep", "key read", "key fill", "one source row a key", "comparison and ranges", "rows not at source", "the rest of the sweep", "read", "check", "load", "drop what is held", "apply", "delete", "insert", "locked"}

// farCases are the runs to hold beside each other: an ordinary run, a sweep of
// each of the three amounts missing, and a reread from the first of the rows
// missing together on.
func farCases(rows int) []sweepCase {
	var of []sweepCase
	for _, name := range []string{"an ordinary run", "nothing missing", "1% missing together", "1% missing scattered"} {
		all := sweepCases(rows)
		of = append(of, all[slices.IndexFunc(all, func(c sweepCase) bool { return c.name == name })])
	}
	return append(of, rereadCases(rows)[0])
}

// A wide order has 900 bytes of text more, in four columns. A tenth of it is
// the order's own.
const wideText = 225

// wideColumns are those columns and their values, as SQL Server and Oracle
// write them. n is the order's number in each.
func wideColumns(oracle bool) (columns, values string) {
	for i := range 4 {
		if oracle {
			columns += fmt.Sprintf(", DETAIL_%d VARCHAR2(250) NOT NULL", i+1)
			values += fmt.Sprintf(", RPAD('line %d, ' || MOD(N, 9973) || ' ', %d, 'of the order ')", i+1, wideText)
			continue
		}
		columns += fmt.Sprintf(", detail_%d varchar(250) NOT NULL", i+1)
		values += fmt.Sprintf(", LEFT(CONCAT('line %d, ', n %% 9973, ' ', REPLICATE('of the order ', %d)), %d)", i+1, wideText/13+1, wideText)
	}
	return columns, values
}

// farRows is how many rows the source has: those of SCOOT_MEASURE_MERGE_ROWS,
// or for wide ones those its variable names.
func farRows(t *testing.T, narrow int, wide, oracle bool) int {
	t.Helper()
	if !wide {
		return narrow
	}
	name := "SCOOT_MEASURE_WIDE_ROWS"
	if oracle {
		name = "SCOOT_MEASURE_ORACLE_WIDE_ROWS"
	}
	asked := os.Getenv(name)
	if asked == "" {
		return narrow
	}
	rows, err := strconv.Atoi(asked)
	if err != nil || rows <= 0 || rows%10_000 != 0 {
		t.Fatalf("%s is %q: it must be a multiple of 10000", name, asked)
	}
	return rows
}

func TestMeasureSweepFromAnotherServer(t *testing.T) {
	narrow, rounds := measured(t)
	figures := table{columns: farColumns}
	defer figures.log(t, fmt.Sprintf("a sweep whose source is on another server, %d rounds", rounds))
	for _, source := range []string{"mssql", "oracle"} {
		t.Run(source, func(t *testing.T) {
			for _, width := range []string{"narrow", "wide"} {
				t.Run(width, func(t *testing.T) {
					// The tables are made in one statement each, which
					// nothing stops: with too little time they are not begun.
					if end, limited := t.Deadline(); limited && time.Until(end) < 3*timeToStop() {
						t.Fatalf("not measured: %s are left", time.Until(end).Round(time.Second))
					}
					wide := width == "wide"
					rows := farRows(t, narrow, wide, source == "oracle")
					b := newFarBench(t, rows, source == "oracle", wide)
					b.label = fmt.Sprintf("%s, %d %s rows, ", source, rows, width)
					b.measure(rounds, &figures)
				})
			}
		})
	}
}

// newFarBench makes the orders on the source's server, with an index of the
// watermark and the key, and the database of the target on its own.
func newFarBench(t *testing.T, rows int, oracle, wide bool) *bench {
	t.Helper()
	began := time.Now()
	b := &bench{t: t, f: testdb.New(t), rows: rows, dst: testdb.NewDatabase(t), far: &farSource{}}
	data, log, columns, values := 128+rows/2500, 128+rows/2000, "", ""
	if wide {
		// Wide rows are about seven times as long. The log has room for a
		// tenth of the table, and grows for more.
		data, log = 128+rows/300, 128+rows/500
		columns, values = wideColumns(oracle)
	}
	sized(t, b.dst, data, log)
	b.listens()
	size := ""
	if oracle {
		size = b.fromOracle(columns, values)
	} else {
		size = b.fromSQLServer(data, columns, values)
	}
	target, _ := testdb.MSSQL("")
	b.far.target = newWire(t, target.Host, target.Port)
	b.keepsPlans()
	t.Logf("%d orders, %s, made in %s", rows, size, time.Since(began).Round(time.Second))
	return b
}

func (b *bench) fromSQLServer(data int, columns, values string) (size string) {
	b.t.Helper()
	b.src, b.sourceObject = testdb.NewDatabase2017(b.t), "dbo.orders"
	sized(b.t, b.src, data, 128+b.rows/2000)
	ordersOf(b.t, b.src, b.rows, columns, values)
	// The clustered index's key, the order's number, is in it as well.
	indexSQLServer(b.t, b.src)("changed_at")
	b.far.file = b.src.SourceFile()
	b.far.waited = func() map[string]int64 { return waitsOn(b.t, b.src) }
	b.far.plan = func(part string) (string, taken) {
		pattern := "%[[]order_id], [[]changed_at] FROM%[[]orders]%"
		if part == "read" {
			pattern = "%FROM%[[]orders]%[[]changed_at]%>=%"
		}
		plan, took, _ := planKeptIn(b.t, b.src, pattern)
		return plan, took
	}
	at, _ := testdb.MSSQL2017("")
	b.far.wire = newWire(b.t, at.Host, at.Port)
	rows, err := b.src.Query(context.Background(), "SELECT CONCAT(SUM(used_page_count) / 128, N' MiB') FROM sys.dm_db_partition_stats WHERE object_id = OBJECT_ID(N'dbo.orders') AND index_id = 1")
	if err != nil {
		b.t.Fatal(err)
	}
	return fmt.Sprint(rows[0][0])
}

func (b *bench) fromOracle(columns, values string) (size string) {
	b.t.Helper()
	o := testdb.NewOracle(b.t)
	b.sourceObject, _ = oracleOrdersOf(b.t, o, b.rows, columns, values)
	indexOracle(o, b.sourceObject)("CHANGED_AT, ORDER_ID")
	b.far.file, b.far.env = o.SourceFile(), o.Env()
	b.far.ready = func() {
		o.Admin("ALTER SYSTEM FLUSH BUFFER_CACHE")
		o.Admin("ALTER SYSTEM FLUSH SHARED_POOL")
	}
	b.far.plan = func(part string) (string, taken) {
		pattern := `SELECT "ORDER_ID", "CHANGED_AT" FROM%` + o.Name("ORDERS") + `%`
		if part == "read" {
			pattern = `%` + o.Name("ORDERS") + `%WHERE "CHANGED_AT" >=%`
		}
		return planKeptByOracle(o, pattern) + "; " + spentByOracle(o, pattern), taken{}
	}
	at, _ := testdb.Oracle()
	b.far.wire = newWire(b.t, at.Host, at.Port)
	return fmt.Sprintf("%v MiB", o.Query(fmt.Sprintf("SELECT ROUND(SUM(BYTES) / 1048576) FROM DBA_SEGMENTS WHERE OWNER = '%s' AND SEGMENT_NAME = '%s'", testdb.OracleSchema, o.Name("ORDERS")))[0][0])
}

// measure makes the runs of every case, on a heap with a key of whole numbers,
// and those of `full` on a target of its own.
func (b *bench) measure(rounds int, figures *table) {
	t, began := b.t, time.Now()
	defer func() {
		from, to := b.far.wire.moved(), b.far.target.moved()
		t.Logf("%s%s in all; %s MB came from the source and %s MB from the target, and %s MB went to the target",
			b.label, time.Since(began).Round(time.Second), megabytes(from.received), megabytes(to.received), megabytes(to.sent))
	}()
	cases := chosen(t, append(farCases(b.rows), sweepCase{name: "full"}))
	isFull := func(c sweepCase) bool { return c.name == "full" }
	if slices.ContainsFunc(cases, isFull) {
		b.fulls(rounds, figures)
		cases = slices.DeleteFunc(cases, isFull)
	}
	if len(cases) > 0 {
		b.sweeps("orders_swept", "order_id", layouts("order_id")[0], cases, rounds, figures)
	}
}

// fulls times runs of a full pipeline, which each replace every row.
func (b *bench) fulls(rounds int, figures *table) {
	const name = "orders_full"
	dir := b.project(name, "strategy: full\n")
	b.t.Logf("%sfull: the first run took %s; the target is %s", b.label, b.first(dir), b.size(name))
	defer b.dropTarget(name)
	of := &measuredCase{}
	defer func() { of.log(b.t, b.label+"full", figures) }()
	for range max(rounds, 1) {
		of.turns = append(of.turns, b.run(engine.RunRequest{ProjectDir: dir}, b.rows, b.rows))
		b.t.Logf("full: the server waited for %s; the machine's load was %s", of.turns[len(of.turns)-1].waited, machineLoad())
	}
}

func megabytes(n int64) string { return fmt.Sprintf("%.1f", float64(n)/1e6) }

// spreadOver is the middle one of a figure of each run, in megabytes of a
// million bytes, as a network's traffic is billed, and the least and the most.
func spreadOver(turns []turn, of func(crossed) int64) string {
	var all []int64
	for _, one := range turns {
		all = append(all, of(one.crossed))
	}
	slices.Sort(all)
	return fmt.Sprintf("%s (%s to %s)", megabytes(all[len(all)/2]), megabytes(all[0]), megabytes(all[len(all)-1]))
}

// logCrossed prints what the runs of a case moved over the network.
func logCrossed(t *testing.T, name string, turns []turn) {
	t.Helper()
	t.Logf("%s: %s MB came from the source, %s of them by the end of the key read, and %s from the target; %s went to the target", name,
		spreadOver(turns, func(c crossed) int64 { return c.fromSource }), spreadOver(turns, func(c crossed) int64 { return c.keys }),
		spreadOver(turns, func(c crossed) int64 { return c.fromTarget }), spreadOver(turns, func(c crossed) int64 { return c.toTarget }))
}
