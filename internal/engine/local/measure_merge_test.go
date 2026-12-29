package local_test

import (
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/project"
	sourcepkg "github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The measurements of merge on a large target. They are run by hand, through
// `make measure-merge`, and skip themselves otherwise. How to read them, and
// the figures the advice of docs/explanation/choosing-a-strategy.md rests on,
// are in
// docs/maintainers/merge-on-a-large-target.md.

// measured is how large the orders table is and how often each case is timed.
func measured(t *testing.T) (rows, rounds int) {
	t.Helper()
	rows, _ = strconv.Atoi(os.Getenv("SCOOT_MEASURE_MERGE_ROWS"))
	rounds, _ = strconv.Atoi(os.Getenv("SCOOT_MEASURE_MERGE_ROUNDS"))
	if rows <= 0 {
		t.Skip("a measurement: set SCOOT_MEASURE_MERGE_ROWS to the rows of the target, 10000000 for the figures in the docs, and SCOOT_MEASURE_MERGE_ROUNDS")
	}
	// A thousandth of the rows has to be a whole number of minutes.
	if rows%10_000 != 0 || rounds < 0 {
		t.Fatalf("%d rows and %d rounds: the rows must be a multiple of 10000, and the rounds 0 or more", rows, rounds)
	}
	roomFor(t, rows)
	return rows, rounds
}

// roomFor stops a measurement that would time the disk and not the merge: the
// server must have eight times the table's size in memory, which is 12 GB for
// ten million rows. A run of hours once went to a server of 3 GB.
func roomFor(t *testing.T, rows int) {
	t.Helper()
	const rowBytes, times = 170, 8
	has := testdb.New(t).Query("SELECT CONVERT(bigint, physical_memory_kb) / 1024 FROM sys.dm_os_sys_info")[0][0].(int64)
	if needs := int64(rows) * rowBytes * times >> 20; has < needs {
		t.Fatalf("SQL Server has %d MB of memory, and %d rows need %d MB to be measured: "+
			"SCOOT_TEST_MSSQL_MEMORY_MB=16384 make measure-merge DATABASE_SET=2 ROWS=%[2]d gives it a server of its own with 16 GB", has, rows, needs)
	}
}

// counted reports whether a round is one of the figures. The first makes the
// tables' statistics and is not, unless it is the only one asked for.
func counted(round, rounds int) bool { return round > 0 || rounds == 0 }

// shares are the parts of the rows a run reads, in thousandths: those of these
// that SCOOT_MEASURE_MERGE_CHANGED names as percentages, or all of them.
func shares(t *testing.T, all ...int) []int {
	t.Helper()
	asked := strings.Fields(os.Getenv("SCOOT_MEASURE_MERGE_CHANGED"))
	if len(asked) == 0 {
		return all
	}
	chosen := slices.DeleteFunc(slices.Clone(all), func(part int) bool { return !slices.Contains(asked, strings.TrimSuffix(percent(part), "%")) })
	if len(chosen) == 0 {
		t.Fatalf("SCOOT_MEASURE_MERGE_CHANGED is %q, and none of it is measured here", asked)
	}
	return chosen
}

func percent(thousandths int) string {
	return strconv.FormatFloat(float64(thousandths)/10, 'f', -1, 64) + "%"
}

// The orders are stamped six seconds apart, and the last just before this
// moment.
const orderEvery = 6 * time.Second

var lastOrder = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func firstOrder(rows int) time.Time { return lastOrder.Add(-time.Duration(rows) * orderEvery) }

// from is the stamp that the given thousandths of the rows are at or past.
func from(rows, thousandths int) time.Time {
	return lastOrder.Add(-time.Duration(rows/1000*thousandths) * orderEvery)
}

// scatter is a number with no factor in common with the rows, about six tenths
// of them: order n is given place n * scatter % rows, so orders stamped one
// after the other are far apart in the table.
func scatter(rows int) int {
	common := func(a, b int) int {
		for b != 0 {
			a, b = b, a%b
		}
		return a
	}
	n := rows/1000*618 | 1
	for common(n, rows) != 1 {
		n += 2
	}
	return n
}

// orders makes the source's table in a SQL Server database: rows of about 170
// bytes, their primary key the clustered index. An order's place is where it
// stands in the order of changed_at.
//
//	changed_at       NOT NULL, scattered over the table
//	changed_or_null  the same in a nullable column, NULL in one row of 100,000
//	created_at       NOT NULL, in the order of the key
//	version_code, version_id  one value for each two rows next to each other by changed_at
func orders(t *testing.T, d *testdb.OwnDatabase, rows int) { ordersOf(t, d, rows, "", "") }

// ordersOf is orders with more columns, as a CREATE TABLE writes them after a
// comma, and what fills them, with n for the order's number.
func ordersOf(t *testing.T, d *testdb.OwnDatabase, rows int, columns, values string) {
	t.Helper()
	for _, statement := range []string{
		`CREATE TABLE dbo.orders (
	order_id bigint NOT NULL CONSTRAINT pk_orders PRIMARY KEY CLUSTERED, order_code varchar(20) NOT NULL, customer_id int NOT NULL,
	order_date date NOT NULL, status varchar(10) NOT NULL, quantity int NOT NULL, amount decimal(18,4) NOT NULL, discount decimal(9,4) NOT NULL,
	note varchar(60) NOT NULL, created_at datetime2(3) NOT NULL, changed_at datetime2(3) NOT NULL, changed_or_null datetime2(3) NULL,
	version_id bigint NOT NULL, version_code varchar(20) NOT NULL` + columns + `)`,
		fmt.Sprintf(`WITH ten AS (SELECT n FROM (VALUES (0),(1),(2),(3),(4),(5),(6),(7),(8),(9)) AS v (n)),
numbers AS (SELECT TOP (%[1]d) ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) AS n FROM ten a, ten b, ten c, ten d, ten e, ten f, ten g, ten h),
placed AS (SELECT n, n * CAST(%[2]d AS bigint) %% %[1]d AS place, CAST('%[3]s' AS datetime2(3)) AS first FROM numbers)
INSERT INTO dbo.orders WITH (TABLOCK)
SELECT n, CONCAT('ORD-', RIGHT(CONCAT('000000000000', n), 12)), n %% 50021, DATEADD(second, (n - 1) * 6, first),
	CASE n %% 4 WHEN 0 THEN 'open' WHEN 1 THEN 'packed' WHEN 2 THEN 'sent' ELSE 'paid' END, 1 + n %% 12, (n %% 99991) / 7.0, (n %% 31) / 100.0,
	CONCAT('left with the neighbour at number ', n %% 9973), DATEADD(second, (n - 1) * 6, first), DATEADD(second, place * 6, first),
	CASE WHEN n %% 100000 <> 0 THEN DATEADD(second, place * 6, first) END, place / 2, CONCAT('ORD-', RIGHT(CONCAT('000000000000', place / 2), 12))%[4]s
FROM placed ORDER BY n`, rows, scatter(rows), firstOrder(rows).Format("2006-01-02 15:04:05"), values),
	} {
		if _, err := d.Exec(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
}

// roomy sets a measured database up: SIMPLE recovery, and files that need not
// grow while a run is timed.
func roomy(t *testing.T, d *testdb.OwnDatabase, rows int) {
	t.Helper()
	// Room for two tables of the orders' size, and a log for a tenth of them
	// deleted and inserted with their index.
	sized(t, d, 128+rows/2500, 128+rows/2000)
}

// sized gives a database SIMPLE recovery and files of so many MB.
func sized(t *testing.T, d *testdb.OwnDatabase, data, log int) {
	t.Helper()
	name := sqltext.Bracket(d.Database())
	files, err := d.Query(context.Background(), "SELECT name, type FROM sys.database_files ORDER BY type")
	if err != nil {
		t.Fatal(err)
	}
	sizes := []int{data, log}
	for i, file := range files {
		if _, err := d.Exec(context.Background(), fmt.Sprintf("ALTER DATABASE %s SET RECOVERY SIMPLE; ALTER DATABASE %[1]s MODIFY FILE (NAME = %s, SIZE = %dMB, FILEGROWTH = 256MB)",
			name, sqltext.Bracket(mssql.String(file[0])), sizes[i])); err != nil {
			t.Fatal(err)
		}
	}
}

// cold empties the server's memory of a database, by taking it offline and
// back. What it had yet to write is written first.
func cold(t *testing.T, databases ...*testdb.OwnDatabase) {
	t.Helper()
	for _, d := range databases {
		if _, err := d.Exec(context.Background(), fmt.Sprintf("CHECKPOINT; USE master; ALTER DATABASE %s SET OFFLINE WITH ROLLBACK IMMEDIATE; ALTER DATABASE %[1]s SET ONLINE; USE %[1]s",
			sqltext.Bracket(d.Database()))); err != nil {
			t.Fatal(err)
		}
	}
}

// bench is a project whose source and target are databases of their own.
type bench struct {
	t            *testing.T
	f            *testdb.Fixture
	rows         int
	src, dst     *testdb.OwnDatabase
	session      string
	sourceObject string
	// far is the source where it is on another server than the target; nil
	// where both are on one. src is then nil unless it is a SQL Server.
	far *farSource
	// label starts the name of each of its cases in the figures.
	label string
}

func newBench(t *testing.T, rows int) *bench {
	t.Helper()
	b := &bench{t: t, f: testdb.New(t), rows: rows, src: testdb.NewDatabase(t), dst: testdb.NewDatabase(t), sourceObject: "dbo.orders"}
	roomy(t, b.src, rows)
	roomy(t, b.dst, rows)
	began := time.Now()
	orders(t, b.src, rows)
	for _, column := range []string{"changed_at", "created_at"} {
		if _, err := b.src.Exec(context.Background(), "CREATE INDEX ix_"+column+" ON dbo.orders ("+column+")"); err != nil {
			t.Fatal(err)
		}
	}
	size, err := b.src.Query(context.Background(), "SELECT CONCAT(SUM(used_page_count) / 128, N' MiB') FROM sys.dm_db_partition_stats WHERE object_id = OBJECT_ID(N'dbo.orders') AND index_id = 1")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d orders, %s, made in %s", rows, mssql.String(size[0][0]), time.Since(began).Round(time.Second))

	// The server itself says when each statement on the target ended, how
	// long it took and what it read.
	b.listens()
	return b
}

// listens names the event session, and drops it when the test ends.
func (b *bench) listens() {
	b.session = "scoot_measure_" + strings.TrimPrefix(b.dst.Database(), "scoot_testrun_")
	b.t.Cleanup(func() { b.listen(false) })
}

// here are the databases of the bench on the target's server.
func (b *bench) here() []*testdb.OwnDatabase {
	if b.far != nil {
		return []*testdb.OwnDatabase{b.dst}
	}
	return []*testdb.OwnDatabase{b.dst, b.src}
}

// keep are its databases on any SQL Server, which keep their plans.
func (b *bench) keep() []*testdb.OwnDatabase {
	if b.src == nil {
		return []*testdb.OwnDatabase{b.dst}
	}
	return []*testdb.OwnDatabase{b.dst, b.src}
}

// env are the variables its projects refer to.
func (b *bench) env() map[string]string {
	vars := b.f.Env()
	if b.far != nil {
		maps.Copy(vars, b.far.env)
	}
	return vars
}

// listen makes the event session anew, empty, or only drops it.
func (b *bench) listen(on bool) {
	b.t.Helper()
	statement := fmt.Sprintf("IF EXISTS (SELECT 1 FROM sys.server_event_sessions WHERE name = %s) DROP EVENT SESSION %s ON SERVER", sqltext.NString(b.session), sqltext.Bracket(b.session))
	if on {
		var of []string
		for _, d := range b.here() {
			of = append(of, "sqlserver.database_name = "+sqltext.NString(d.Database()))
		}
		only := fmt.Sprintf(" (ACTION (sqlserver.session_id) WHERE (%s) AND sqlserver.client_app_name <> N'scoot testdb')", strings.Join(of, " OR "))
		statement += fmt.Sprintf("; CREATE EVENT SESSION %s ON SERVER ADD EVENT sqlserver.sql_batch_completed%s, ADD EVENT sqlserver.commit_tran_completed%[2]s ADD TARGET package0.ring_buffer WITH (MAX_DISPATCH_LATENCY = 1 SECONDS, EVENT_RETENTION_MODE = NO_EVENT_LOSS); ALTER EVENT SESSION %[1]s ON SERVER STATE = START",
			sqltext.Bracket(b.session), only)
	}
	b.f.Exec(statement)
}

// project writes a project with one pipeline, named as its target is.
func (b *bench) project(name, pipeline string) string {
	b.t.Helper()
	at := func(text string, d *testdb.OwnDatabase) string {
		return strings.Replace(text, "database: "+testdb.Database()+"\n", "database: "+d.Database()+"\n", 1)
	}
	source := ""
	if b.far != nil {
		source = b.far.file
	} else {
		source = at(b.f.SourceFile(), b.src)
	}
	return writeProject(b.t, map[string]string{
		"scoot_project.yaml":          at(b.f.ProjectFile(), b.dst),
		"sources/src.yaml":            source,
		"pipelines/" + name + ".yaml": "source: src\ntable: " + b.sourceObject + "\ntarget: dbo." + name + "\n" + pipeline,
	})
}

// part is a part of a pipeline run that is one statement on the server, or one
// for each connection of a load.
type part struct {
	name string
	// text tells the statement: what it holds, with a % for what may stand
	// between.
	text string
}

// is reports whether a statement is the part's.
func (p part) is(statement string) bool {
	// Oracle's column names are in capitals.
	statement = strings.ToLower(statement)
	for _, piece := range strings.Split(strings.ToLower(p.text), "%") {
		at := strings.Index(statement, piece)
		if at < 0 {
			return false
		}
		statement = statement[at+len(piece):]
	}
	return true
}

// pattern is the same for LIKE.
func (p part) pattern() string { return "%" + strings.ReplaceAll(p.text, "[", "[[]") + "%" }

// The parts, of which a statement is the first that fits: those of a sweep's
// key table come before those of the load table.
var parts = append(slices.Clone(sweepParts), []part{
	{"key in two ways", "WITH f AS (SELECT"},
	{"older versions", "DELETE v FROM"},
	{"one row a key", "HAVING COUNT_BIG(*) > 1"},
	{"keys only alike", " AS l INNER JOIN "},
	{"late rows", "CONVERT(nvarchar(60), MIN("},
	{"build index", "CREATE CLUSTERED INDEX"},
	{"delete", "DELETE t FROM"},
	{"insert", ") SELECT [order_id]"},
	{"truncate", "TRUNCATE TABLE"},
	{"read", "[version_code] FROM %[orders"},
}...)

// sweepParts are the parts only a sweep has: the read of every key, the fill
// of the key table, its test for one row for each key, the comparison with the
// target, which also chooses the ranges to read again (definition.Found), the
// count of the target's rows the source no longer has
// (definition.NotAtSource), and the delete of what a range brought in that the
// target holds. No case sweeps under duplicate_keys: newest, so the statements
// only that has are not among them.
var sweepParts = []part{
	{"key read", "[order_%], [changed_at] FROM %[orders]"},
	{"key fill", "INSERT BULK %$keys]"},
	{"one source row a key", "$keys] AS l GROUP BY % HAVING COUNT_BIG(*) > 1"},
	{"comparison and ranges", "WITH k AS (SELECT k.%$keys] AS k%GROUP BY r.part"},
	{"rows not at source", "SELECT COUNT_BIG(*) FROM % AS t WHERE NOT EXISTS (SELECT 1 FROM %$keys] AS k"},
	{"drop what is held", "DELETE l FROM"},
}

// turn is one timed run: each part's time, the pages it read, and the time all
// its threads were on a processor, which a busy machine changes little.
type turn struct {
	took  map[string]time.Duration
	pages map[string]int64
	cpu   map[string]time.Duration
	// swept is what a sweep compared and found.
	swept *engine.RunSweep
	// waited is what the server's sessions waited for longest.
	waited string
	// began is when each part began, as the server tells the time.
	began map[string]int64
	// space is what the run took of the target's database.
	space space
	// crossed is what the run moved between the servers and this machine,
	// where the source is on another server.
	crossed crossed
}

// inTime is a context for one run.
func (b *bench) inTime() (context.Context, context.CancelFunc) { return inTime(b.t) }

// run makes one run with nothing of either database in memory, checks that it
// did what the case is to measure, and takes its times.
func (b *bench) run(req engine.RunRequest, rows, inserted int) turn {
	b.t.Helper()
	cold(b.t, b.keep()...)
	b.listen(true)
	waited := b.waits()
	seen := b.watch(req)
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(b.env())})
	var over func(*turn, engine.PipelineResult)
	if b.far != nil {
		eng, over = b.far.engine(b)
	}
	ctx, cancel := b.inTime()
	defer cancel()
	result, err := eng.Run(ctx, req)
	samples := seen()
	everySucceeded(b.t, result, err)
	p := result.Pipelines[0]
	if *p.RowsExtracted != int64(rows) || *p.RowsInserted != int64(inserted) {
		b.t.Fatalf("%s read %d rows and inserted %d, want %d and %d", p.Pipeline, *p.RowsExtracted, *p.RowsInserted, rows, inserted)
	}
	ms := func(n *int64) time.Duration { return time.Duration(*n) * time.Millisecond }
	of := turn{swept: p.Sweep, waited: waitedMost(waited, b.waits()), pages: map[string]int64{}, cpu: map[string]time.Duration{}, took: map[string]time.Duration{
		"extract": ms(p.ExtractMS), "check": ms(p.CheckMS), "load": ms(p.LoadMS), "apply": ms(p.ApplyMS), "whole run": time.Duration(result.DurationMS) * time.Millisecond,
	}}
	b.server(&of)
	if over != nil {
		over(&of, p)
	}
	of.space = spaceOf(samples, of)
	b.t.Logf("%s read %d rows: %s in all, the target locked for %s", p.Pipeline, rows, of.took["whole run"], of.took["locked"].Round(time.Millisecond))
	return of
}

// server adds what the server says of the run: the time of each part that is
// one statement, and how long the target was locked. Both the delete and the
// truncate lock the whole table as they start, and the commit lets it go.
func (b *bench) server(of *turn) {
	b.t.Helper()
	// Events reach the ring buffer within about a second.
	for deadline := time.Now().Add(10 * time.Second); !b.told(of); time.Sleep(200 * time.Millisecond) {
		if time.Now().After(deadline) {
			b.t.Fatal("the server did not tell when the target was locked and let go")
		}
	}
}

// told is one look at what the server has told so far, and reports whether the
// commit is in it: it ends the run's last transaction that is looked at.
func (b *bench) told(of *turn) bool {
	b.t.Helper()
	events := b.f.Query(`DECLARE @heard xml = (SELECT CAST(t.target_data AS xml) FROM sys.dm_xe_session_targets AS t
	JOIN sys.dm_xe_sessions AS s ON s.address = t.event_session_address WHERE s.name = ` + sqltext.NString(b.session) + `);
SELECT e.value('@name', 'nvarchar(60)'), DATEDIFF_BIG(microsecond, '2026-01-01', e.value('@timestamp', 'datetime2(6)')),
	e.value('(action[@name="session_id"]/value)[1]', 'bigint'), ISNULL(e.value('(data[@name="duration"]/value)[1]', 'bigint'), 0),
	ISNULL(e.value('(data[@name="logical_reads"]/value)[1]', 'bigint'), 0), ISNULL(e.value('(data[@name="batch_text"]/value)[1]', 'nvarchar(max)'), N''),
	ISNULL(e.value('(data[@name="cpu_time"]/value)[1]', 'bigint'), 0)
FROM @heard.nodes('RingBufferTarget/event') AS n (e) ORDER BY 2`)
	took, pages, cpu, began := map[string]time.Duration{}, map[string]int64{}, map[string]time.Duration{}, map[string]int64{}
	var session, locked, freed int64
	for _, ev := range events {
		at, by, lasted, text := mssql.Int(ev[1]), mssql.Int(ev[2]), mssql.Int(ev[3]), mssql.String(ev[5])
		if mssql.String(ev[0]) == "commit_tran_completed" {
			if by == session && locked > 0 && freed == 0 {
				freed = at
			}
			continue
		}
		for _, part := range parts {
			if !part.is(text) {
				continue
			}
			// A load's connections work side by side: the part lasts from the
			// first one's start to the last one's end.
			if first, more := began[part.name]; !more || at-lasted < first {
				began[part.name] = at - lasted
			}
			took[part.name] = max(took[part.name], time.Duration(at-began[part.name])*time.Microsecond)
			pages[part.name] += mssql.Int(ev[4])
			cpu[part.name] += time.Duration(mssql.Int(ev[6])) * time.Microsecond
			if part.name == "delete" || part.name == "truncate" {
				session, locked = by, at-lasted
			}
			break
		}
	}
	if freed == 0 {
		return false
	}
	of.began = began
	took["locked"] = time.Duration(freed-locked) * time.Microsecond
	maps.Copy(of.took, took)
	maps.Copy(of.pages, pages)
	maps.Copy(of.cpu, cpu)
	return true
}

// spread is the middle one of the times in seconds, and the least and the
// most.
func spread(took []time.Duration) string {
	took = slices.Sorted(slices.Values(took))
	places := 2
	if took[len(took)-1] < time.Second {
		places = 3
	}
	s := func(d time.Duration) string { return strconv.FormatFloat(d.Seconds(), 'f', places, 64) }
	return fmt.Sprintf("%s (%s to %s)", s(took[len(took)/2]), s(took[0]), s(took[len(took)-1]))
}

// table is the figures of some cases, a line for each.
type table struct {
	columns []string
	lines   []string
}

func (tb *table) add(t *testing.T, name string, turns []turn) {
	t.Helper()
	line, pages, cpu := "| "+name, "", ""
	for _, column := range tb.columns {
		var took, busy []time.Duration
		for _, one := range turns {
			if d, sent := one.took[column]; sent {
				took = append(took, d)
			}
			if d, sent := one.cpu[column]; sent {
				busy = append(busy, d)
			}
		}
		if len(took) == 0 {
			line += " | -"
			continue
		}
		line += " | " + spread(took)
		if n, sent := turns[len(turns)-1].pages[column]; sent {
			pages += fmt.Sprintf("; %s %d", column, n)
			cpu += fmt.Sprintf("; %s %s", column, spread(busy))
		}
	}
	tb.lines = append(tb.lines, line+" |")
	t.Logf("%s |\n    pages%s\n    processor%s", line, strings.TrimPrefix(pages, ";"), strings.TrimPrefix(cpu, ";"))
}

func (tb *table) log(t *testing.T, title string) {
	t.Helper()
	t.Logf("%s, in seconds:\n| | %s |\n|%s\n%s", title, strings.Join(tb.columns, " | "), strings.Repeat("---|", len(tb.columns)+1), strings.Join(tb.lines, "\n"))
}

// planStep is the arguments of CONCAT that word one step r of a plan, and
// planSteps the end of a query that has it list the steps that read a table or
// join two, outermost first.
const (
	planStep = `r.value('@PhysicalOp', 'nvarchar(60)'), N' ' + r.value('(*/Object/@Table)[1]', 'nvarchar(200)'), N' ' + r.value('(*/Object/@Index)[1]', 'nvarchar(200)'),
	CASE WHEN r.value('(IndexScan/@Lookup)[1]', 'nvarchar(5)') IN (N'1', N'true') THEN N' (lookup)' END,
	CASE WHEN r.value('@Parallel', 'nvarchar(5)') IN (N'1', N'true') AND r.value('@PhysicalOp', 'nvarchar(60)') LIKE N'%Scan' THEN N' (parallel)' END`
	planSteps = `r.value('@PhysicalOp', 'nvarchar(60)') IN (N'Table Scan', N'Index Scan', N'Index Seek', N'Clustered Index Scan', N'Clustered Index Seek', N'RID Lookup', N'Hash Match', N'Nested Loops', N'Merge Join', N'Adaptive Join')
ORDER BY r.value('@NodeId', 'int')`
)

// showplan is the query that lists how a plan kept in the server's cache reads
// its tables and joins them, outermost first, for the statements whose text is
// LIKE the pattern.
func showplan(pattern string) string {
	return `WITH XMLNAMESPACES (DEFAULT 'http://schemas.microsoft.com/sqlserver/2004/07/showplan')
SELECT CONCAT(` + planStep + `)
FROM sys.dm_exec_cached_plans AS c CROSS APPLY sys.dm_exec_sql_text(c.plan_handle) AS x CROSS APPLY sys.dm_exec_query_plan(c.plan_handle) AS p
CROSS APPLY p.query_plan.nodes('//RelOp') AS n (r) CROSS APPLY sys.dm_exec_plan_attributes(c.plan_handle) AS a
WHERE a.attribute = N'dbid' AND a.value = DB_ID() AND c.cacheobjtype = N'Compiled Plan' AND x.text LIKE ` + sqltext.NString(pattern) + ` AND x.text NOT LIKE N'%dm_exec%'
	AND ` + planSteps
}

// planKept is showplan's answer on one line, the databases' names left out.
func planKept(t *testing.T, d *testdb.OwnDatabase, pattern string) string {
	t.Helper()
	rows, err := d.Query(context.Background(), showplan(pattern))
	if err != nil {
		t.Fatal(err)
	}
	steps := make([]string, len(rows))
	for i, row := range rows {
		steps[i] = strings.Join(strings.Fields(mssql.String(row[0])), " ")
	}
	if len(steps) == 0 {
		return "no plan was kept"
	}
	return strings.Join(steps, " < ")
}

// eachPlan is the plans of the counted rounds on one line: the one they all
// had, or each with the number of rounds that had it.
func eachPlan(rounds []string) string {
	var different []string
	had := map[string]int{}
	for _, plan := range rounds {
		if had[plan]++; had[plan] == 1 {
			different = append(different, plan)
		}
	}
	if len(different) == 1 {
		return different[0]
	}
	for i, plan := range different {
		different[i] = fmt.Sprintf("in %d of %d rounds %s", had[plan], len(rounds), plan)
	}
	return strings.Join(different, "; ")
}

// layout is a way a target is laid out: a heap, a clustered index on the key,
// or one that starts with another column.
type layout struct{ name, index string }

func layouts(key string) []layout {
	return []layout{
		{"heap", ""},
		{"index on the key", "clustered_index: [" + key + "]\n"},
		{"index on the date, then the key", "clustered_index: [order_date, " + key + "]\n"},
	}
}

// TestMeasureMergeIntoATarget merges a thousandth, a hundredth and a tenth of
// the rows into a target that holds them all. Each run reads the same rows
// again and replaces them, so every round finds the target alike.
//
// A plain merge has a key of whole numbers and no overlap, so it neither
// compares keys that are only alike nor counts late rows. The other has a key
// of text and an overlap that takes in every row but one: the most that both
// tests can cost.
func TestMeasureMergeIntoATarget(t *testing.T) {
	rows, rounds := measured(t)
	b := newBench(t, rows)
	figures := table{columns: []string{"extract", "check", "load", "one row a key", "keys only alike", "late rows", "apply", "delete", "insert", "locked", "whole run"}}
	number := 0
	for _, c := range []mergeCase{
		{"tested, scattered", "order_code", "changed_at"},
		{"plain, scattered", "order_id", "changed_at"},
		{"plain, newest keys", "order_id", "created_at"},
		{"tested, newest keys", "order_code", "created_at"},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, layout := range layouts(c.key) {
				number++
				name := fmt.Sprintf("orders_%02d", number)
				t.Run(layout.name, func(t *testing.T) { b.on(t).merges(name, c, layout, rounds, &figures) })
			}
		})
	}
	figures.log(t, fmt.Sprintf("merge into %d rows, %d rounds", rows, rounds))
}

// mergeCase is a merge to measure: its key and its watermark.
type mergeCase struct{ name, key, watermark string }

// on is the bench for a test within the one it was made for.
func (b *bench) on(t *testing.T) *bench {
	within := *b
	within.t = t
	return &within
}

// merges measures one case on a target of one layout, made for it and dropped.
func (b *bench) merges(name string, c mergeCase, layout layout, rounds int, figures *table) {
	t := b.t
	pipeline := "strategy: merge\nkey: [" + c.key + "]\nwatermark: " + c.watermark + "\n" + layout.index
	t.Logf("the first run took %s; the target is %s", b.first(b.project(name, pipeline)), b.size(name))
	defer b.dropTarget(name)
	turns := map[int][]turn{}
	statements := []struct{ name, pattern string }{
		{"delete", "DELETE t FROM%"}, {"keys only alike", "%AS l INNER JOIN%"}, {"late rows", "%CONVERT(nvarchar(60), MIN(%"},
	}
	plans, changes := map[string][]string{}, shares(t, 1, 10, 100)
	for round := range rounds + 1 {
		for _, changed := range changes {
			read, req := b.rows/1000*changed, engine.RunRequest{}
			if c.key == "order_id" {
				req = engine.RunRequest{ProjectDir: b.project(name, pipeline), RereadFrom: from(b.rows, changed).Format("2006-01-02 15:04:05")}
			} else {
				// The recorded watermark is the last order's, and is read
				// again too.
				req.ProjectDir = b.project(name, pipeline+fmt.Sprintf("overlap: %d minutes\n", read/10))
				read++
			}
			of := b.run(req, read, read)
			if !counted(round, rounds) {
				continue
			}
			turns[changed] = append(turns[changed], of)
			for _, statement := range statements {
				if _, sent := of.took[statement.name]; sent {
					which := percent(changed) + ", " + statement.name
					plans[which] = append(plans[which], planKept(t, b.dst, statement.pattern))
				}
			}
		}
	}
	t.Logf("after %d merges the target is %s", (rounds+1)*len(changes), b.size(name))
	for _, changed := range changes {
		figures.add(t, c.name+", "+layout.name+", "+percent(changed), turns[changed])
		for _, statement := range statements {
			if which := percent(changed) + ", " + statement.name; len(plans[which]) > 0 {
				t.Logf("%s: %s", which, eachPlan(plans[which]))
			}
		}
	}
}

// first makes the first run of a pipeline, which is not one of the figures.
func (b *bench) first(dir string) time.Duration {
	b.t.Helper()
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(b.env())})
	ctx, cancel := b.inTime()
	defer cancel()
	result, err := eng.Run(ctx, engine.RunRequest{ProjectDir: dir})
	everySucceeded(b.t, result, err)
	if got := *result.Pipelines[0].RowsExtracted; got != int64(b.rows) {
		b.t.Fatalf("the first run read %d rows, want %d", got, b.rows)
	}
	return time.Duration(result.DurationMS) * time.Millisecond
}

// size is the rows of a target and the space they take.
func (b *bench) size(name string) string {
	b.t.Helper()
	rows, err := b.dst.Query(context.Background(), "SELECT CONCAT(SUM(row_count), N' rows in ', SUM(used_page_count) / 128, N' MiB') FROM sys.dm_db_partition_stats WHERE object_id = OBJECT_ID(N'dbo."+name+"')")
	if err != nil {
		b.t.Fatal(err)
	}
	return mssql.String(rows[0][0])
}

func (b *bench) dropTarget(name string) {
	b.t.Helper()
	if _, err := b.dst.Exec(context.Background(), "DROP TABLE dbo."+name); err != nil {
		b.t.Fatal(err)
	}
}

// TestMeasureMergeBesideFull loads every row each time, which is what a merge
// is worth using instead of.
func TestMeasureMergeBesideFull(t *testing.T) {
	rows, rounds := measured(t)
	b := newBench(t, rows)
	figures := table{columns: []string{"extract", "check", "load", "build index", "apply", "locked", "whole run"}}
	for i, layout := range layouts("order_id") {
		t.Run(layout.name, func(t *testing.T) {
			on, name := b.on(t), fmt.Sprintf("orders_full_%d", i)
			defer on.dropTarget(name)
			dir := on.project(name, "strategy: full\n"+layout.index)
			on.first(dir)
			var turns []turn
			for range max(rounds, 1) {
				turns = append(turns, on.run(engine.RunRequest{ProjectDir: dir}, rows, rows))
			}
			figures.add(t, "full, "+layout.name, turns)
		})
	}
	figures.log(t, fmt.Sprintf("full, %d rows, %d rounds", rows, rounds))
}

// TestMeasureMergeKeepingTheNewest merges a source that holds two versions of
// every key, under duplicate_keys: newest. A key of text is tested for being
// written in two ways, and one of whole numbers never is.
func TestMeasureMergeKeepingTheNewest(t *testing.T) {
	rows, rounds := measured(t)
	b := newBench(t, rows)
	figures := table{columns: []string{"extract", "load", "key in two ways", "older versions", "one row a key", "keys only alike", "locked", "whole run"}}
	for _, key := range []string{"version_id", "version_code"} {
		t.Run(key, func(t *testing.T) { b.on(t).newest(key, rounds, &figures) })
	}
	figures.log(t, fmt.Sprintf("newest, %d rows, two for each key, %d rounds", rows, rounds))
}

// newest measures the merges of one key, and the full refresh, which has every
// version of every key to tell apart.
func (b *bench) newest(key string, rounds int, figures *table) {
	t := b.t
	name := "orders_by_" + key
	dir := b.project(name, "strategy: merge\nkey: ["+key+"]\nwatermark: changed_at\nduplicate_keys: newest\n")
	defer b.dropTarget(name)
	each := shares(t, 1, 10, 100, 1000)
	if each[0] == 1000 {
		// A full refresh needs only a target that is there, and to keep the
		// newest once more to make it would take as long again.
		b.first(b.project(name, "strategy: full\n"))
	} else {
		b.first(dir)
	}
	turns := map[int][]turn{}
	for round := range rounds + 1 {
		for _, changed := range each {
			read := b.rows / 1000 * changed
			req := engine.RunRequest{ProjectDir: dir, RereadFrom: from(b.rows, changed).Format("2006-01-02 15:04:05")}
			if changed == 1000 {
				req = engine.RunRequest{ProjectDir: dir, FullRefresh: true}
			}
			if of := b.run(req, read, read/2); counted(round, rounds) {
				turns[changed] = append(turns[changed], of)
			}
		}
	}
	for _, changed := range each {
		figures.add(t, key+", "+percent(changed), turns[changed])
	}
}

// readCase is one watermark column of the source, and the indexes it is tried
// with: the columns of each, empty for none.
type readCase struct {
	column  string
	name    string
	indexes []string
}

// reading is one extract: what is read, from what value of which column on, and
// for a sweep the only columns, or the ranges read as well.
type reading struct {
	query  extract.Query
	column string
	at     time.Time
	only   []string
	also   []sourcepkg.Range
}

// inTime is a context for one step of a measurement: an hour at most, and less
// where the whole measurement ends before that, so that it stops by itself,
// says which step it stopped in and drops its databases. The time left for that
// is a minute, and one more for each 2.5 million rows: what a stopped merge
// changed has to be undone first.
func inTime(t *testing.T) (context.Context, context.CancelFunc) {
	limit := time.Hour
	if end, limited := t.Deadline(); limited {
		limit = min(limit, time.Until(end)-timeToStop())
	}
	return context.WithTimeout(context.Background(), limit)
}

// timeToStop is the time inTime leaves.
func timeToStop() time.Duration {
	rows, _ := strconv.Atoi(os.Getenv("SCOOT_MEASURE_MERGE_ROWS"))
	return time.Minute + time.Duration(rows)*time.Minute/2_500_000
}

// read times one extract into a DuckDB table of its own.
func read(t *testing.T, src *project.Source, r reading) (time.Duration, int64) {
	t.Helper()
	ctx, cancel := inTime(t)
	defer cancel()
	db, err := duck.Open(ctx, duck.Options{TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := extract.Connect(ctx, db, src, func(string) (string, bool) { return "", false }, extract.ConnectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	query, err := conn.Open(ctx, r.query, extract.Options{Once: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.only) > 0 {
		err = query.ReadOnly(r.only)
	} else {
		err = startAt(query, r)
	}
	if err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	rows, err := query.Extract(ctx, "stage")
	if err != nil {
		t.Fatal(err)
	}
	return time.Since(began), rows
}

// startAt has a query read from the value on, and the ranges.
func startAt(query *extract.SourceQuery, r reading) error {
	for _, c := range query.Columns() {
		if !strings.EqualFold(c.Name, r.column) {
			continue
		}
		if err := query.StartAt(sourcepkg.Start{Column: c, Value: r.at.Format(sourcepkg.WatermarkTime)}); err != nil {
			return err
		}
	}
	if len(r.also) == 0 {
		return nil
	}
	return query.AlsoRead(r.also)
}

// reads measures the extract of each case, index by index. index makes the
// index of the columns given, or drops the one there; ready empties the
// source's memory, and plan says how the source read the last extract.
func reads(t *testing.T, src *project.Source, object string, rows, rounds int, cases []readCase, index func(columns string), ready func(), plan func(column string) string) {
	t.Helper()
	lines := ""
	for _, c := range cases {
		for _, columns := range c.indexes {
			if columns != "" {
				index(columns)
			}
			for _, changed := range shares(t, 1, 10, 100) {
				var took []time.Duration
				var how []string
				for round := range rounds + 1 {
					ready()
					d, n := read(t, src, reading{query: extract.Query{Object: object}, column: c.column, at: from(rows, changed)})
					// A few rows have no value in the nullable column, and are
					// read whatever the start is.
					if want := int64(rows / 1000 * changed); n < want || n > want+int64(rows/100_000) {
						t.Fatalf("%s: %s: read %d rows, want %d", c.column, percent(changed), n, want)
					}
					if counted(round, rounds) {
						took, how = append(took, d), append(how, plan(c.column))
						t.Logf("%s, %s: %.2fs", c.name, percent(changed), d.Seconds())
					}
				}
				on := "none"
				if columns != "" {
					on = "(" + columns + ")"
				}
				line := fmt.Sprintf("| %s | %s | %s | %s | %s |", c.name, on, percent(changed), spread(took), eachPlan(how))
				t.Log(line)
				lines += line + "\n"
			}
			if columns != "" {
				index("")
			}
		}
	}
	t.Logf("extract from %d rows, %d rounds, in seconds:\n| Watermark | Index | Changed | Extract | How |\n|---|---|---|---|---|\n%s", rows, rounds, lines)
}

func given[T string | int | bool](v T) project.Value[T] {
	return project.Value[T]{Literal: v, Pos: project.Pos{Line: 1}}
}

// sqlServerOrders is a source that reads the orders of a SQL Server database.
func sqlServerOrders(d *testdb.OwnDatabase) *project.Source {
	cfg, _ := testdb.MSSQL(d.Database())
	return &project.Source{Name: "src", Type: project.SourceSQLServer, SQLServer: &project.SQLServerSource{
		Host: given(cfg.Host), Port: given(cfg.Port), Database: given(cfg.Database), User: given(cfg.User), Password: given(cfg.Password), TrustServerCertificate: given(true),
	}}
}

// TestMeasureMergeReadOfASQLServerSource measures what an index on the
// watermark is worth at a SQL Server source, and says how the server read.
func TestMeasureMergeReadOfASQLServerSource(t *testing.T) {
	rows, rounds := measured(t)
	d := testdb.NewDatabase(t)
	roomy(t, d, rows)
	orders(t, d, rows)
	reads(t, sqlServerOrders(d), "dbo.orders", rows, rounds, []readCase{
		{"changed_at", "NOT NULL, scattered", []string{"", "changed_at"}},
		{"changed_or_null", "nullable, scattered", []string{"", "changed_or_null"}},
		{"created_at", "NOT NULL, newest keys", []string{"created_at"}},
	}, indexSQLServer(t, d), func() { cold(t, d) }, func(column string) string {
		return planKept(t, d, "%WHERE [[]"+column+"]%>=%")
	})
}

// oracleOrders makes the orders in Oracle, with their primary key and
// statistics, and a source that reads them.
func oracleOrders(t *testing.T, o *testdb.OracleFixture, rows int) (object string, src *project.Source) {
	t.Helper()
	return oracleOrdersOf(t, o, rows, "", "")
}

// oracleOrdersOf is oracleOrders with more columns, as ordersOf has them.
func oracleOrdersOf(t *testing.T, o *testdb.OracleFixture, rows int, columns, values string) (object string, src *project.Source) {
	t.Helper()
	object = o.CreateTable("ORDERS", `ORDER_ID NUMBER(18) NOT NULL, ORDER_CODE VARCHAR2(20) NOT NULL, CUSTOMER_ID NUMBER(9) NOT NULL,
		ORDER_DATE DATE NOT NULL, STATUS VARCHAR2(10) NOT NULL, QUANTITY NUMBER(9) NOT NULL, AMOUNT NUMBER(18,4) NOT NULL, DISCOUNT NUMBER(9,4) NOT NULL,
		NOTE VARCHAR2(60) NOT NULL, CREATED_AT DATE NOT NULL, CHANGED_AT DATE NOT NULL, CHANGED_OR_NULL DATE,
		VERSION_ID NUMBER(18) NOT NULL, VERSION_CODE VARCHAR2(20) NOT NULL`+columns)
	// A million rows a statement, each committed, so no statement needs more
	// undo or memory than XE has.
	const step = 1000
	for at := 0; at < rows; at += step * step {
		o.Exec(fmt.Sprintf(`INSERT /*+ APPEND */ INTO %s SELECT N, 'ORD-' || LPAD(N, 12, '0'), MOD(N, 50021), TRUNC(FIRST + (N - 1) * 6 / 86400),
				DECODE(MOD(N, 4), 0, 'open', 1, 'packed', 2, 'sent', 'paid'), 1 + MOD(N, 12), MOD(N, 99991) / 7, MOD(N, 31) / 100,
				'left with the neighbour at number ' || MOD(N, 9973), FIRST + (N - 1) * 6 / 86400, FIRST + PLACE * 6 / 86400,
				CASE WHEN MOD(N, 100000) <> 0 THEN FIRST + PLACE * 6 / 86400 END, TRUNC(PLACE / 2), 'ORD-' || LPAD(TRUNC(PLACE / 2), 12, '0')%[7]s
			FROM (SELECT N, MOD(N * %[2]d, %[3]d) AS PLACE, TO_DATE('%s', 'YYYY-MM-DD HH24:MI:SS') AS FIRST
				FROM (SELECT %d + (a.L - 1) * %d + b.L AS N FROM (SELECT LEVEL AS L FROM DUAL CONNECT BY LEVEL <= %[6]d) a
					CROSS JOIN (SELECT LEVEL AS L FROM DUAL CONNECT BY LEVEL <= %[6]d) b) WHERE N <= %[3]d)`,
			object, scatter(rows), rows, firstOrder(rows).Format("2006-01-02 15:04:05"), at, step, values))
	}
	o.Admin(fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s PRIMARY KEY (ORDER_ID)", object, o.Name("PK")))
	o.Admin(fmt.Sprintf("BEGIN DBMS_STATS.GATHER_TABLE_STATS('%s', '%s'); END;", testdb.OracleSchema, o.Name("ORDERS")))
	cfg, _ := testdb.Oracle()
	return object, &project.Source{Name: "ora", Type: project.SourceOracle, Oracle: &project.OracleSource{
		Host: given(cfg.Host), Port: given(cfg.Port), ServiceName: given(cfg.ServiceName), User: given(cfg.User), Password: given(cfg.Password),
	}}
}

// TestMeasureMergeReadOfAnOracleSource is the same for an Oracle source. An
// index of one column holds no entry for a NULL there, so the nullable column
// is tried with a second index, on it and a constant, that does.
func TestMeasureMergeReadOfAnOracleSource(t *testing.T) {
	rows, rounds := measured(t)
	o := testdb.NewOracle(t)
	object, src := oracleOrders(t, o, rows)
	reads(t, src, object, rows, rounds, []readCase{
		{"CHANGED_AT", "NOT NULL, scattered", []string{"", "CHANGED_AT"}},
		{"CHANGED_OR_NULL", "nullable, scattered", []string{"", "CHANGED_OR_NULL", "CHANGED_OR_NULL, 0"}},
		{"CREATED_AT", "NOT NULL, newest keys", []string{"CREATED_AT"}},
	}, indexOracle(o, object), func() { o.Admin("ALTER SYSTEM FLUSH BUFFER_CACHE") }, func(column string) string {
		return planKeptByOracle(o, `%`+o.Name("ORDERS")+`%WHERE "`+column+`" >=%`)
	})
}
