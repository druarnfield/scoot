package oracle_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"runtime/metrics"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The measurement of how many rows Oracle sends at a time (#388): the same
// reads with one number of rows a fetch after another, from an Oracle close by
// and from one at a distance (docs/maintainers/oracle-rows-a-fetch.md). It is
// run by hand, through `make measure-oracle-fetch` and `make
// measure-oracle-fetch-dev-servers`, and every other test run skips it.

// The orders of the measurement of a sweep across servers, near enough: 170
// bytes a row, and wide ones with 900 more.
var (
	narrowOrders = floorTable{name: "ORDERS",
		columns: `ORDER_ID NUMBER(18) NOT NULL, ORDER_CODE VARCHAR2(20) NOT NULL, CUSTOMER_ID NUMBER(9) NOT NULL,
			ORDER_DATE DATE NOT NULL, STATUS VARCHAR2(10) NOT NULL, QUANTITY NUMBER(9) NOT NULL, AMOUNT NUMBER(18,4) NOT NULL, DISCOUNT NUMBER(9,4) NOT NULL,
			NOTE VARCHAR2(60) NOT NULL, CREATED_AT DATE NOT NULL, CHANGED_AT DATE NOT NULL, CHANGED_OR_NULL DATE,
			VERSION_ID NUMBER(18) NOT NULL, VERSION_CODE VARCHAR2(20) NOT NULL`,
		row: `I, 'ORD-' || LPAD(I, 12, '0'), MOD(I, 50021), DATE '2015-01-01' + TRUNC(I * 6 / 86400),
			DECODE(MOD(I, 4), 0, 'open', 1, 'packed', 2, 'sent', 'paid'), 1 + MOD(I, 12), MOD(I, 99991) / 7, MOD(I, 31) / 100,
			'left with the neighbour at number ' || MOD(I, 9973), DATE '2015-01-01' + I * 6 / 86400, DATE '2015-01-01' + MOD(I * 618007, 1000003) * 6 / 86400,
			CASE WHEN MOD(I, 100000) <> 0 THEN DATE '2015-01-01' + MOD(I * 618007, 1000003) * 6 / 86400 END,
			MOD(I * 618007, 1000003), 'ORD-' || LPAD(MOD(I * 618007, 1000003), 12, '0')`}
	wideOrders = widened(narrowOrders)
	// Documents of 12,000 characters each. Scoot has a LOB sent complete in its
	// row, so these are the longest rows of all.
	documents = floorTable{name: "DOCUMENTS",
		columns: "ID NUMBER(18) NOT NULL, BODY CLOB",
		row:     "I, TO_CLOB(RPAD('document ' || I || ' ', 4000, 'a word or two ')) || RPAD('and more ', 4000, 'of the same ') || RPAD('and more ', 4000, 'of the same ')"}
)

func widened(table floorTable) floorTable {
	table.name = "WIDE_ORDERS"
	for i := range 4 {
		table.columns += fmt.Sprintf(", DETAIL_%d VARCHAR2(250) NOT NULL", i+1)
		table.row += fmt.Sprintf(", RPAD('line %d, ' || MOD(I, 9973) || ' ', 225, 'of the order ')", i+1)
	}
	return table
}

// fetchedRead is one read to repeat at every number of rows a fetch.
type fetchedRead struct {
	name  string
	table *madeOnce
	// only are the columns it reads; every one when there are none.
	only []string
}

// madeOnce is a table that is made when the first read of it is measured.
type madeOnce struct {
	floorTable
	rows int
	name func() string
}

// fetch is what one read took.
type fetch struct {
	took time.Duration
	session
	// heap is the most memory scoot's Go objects held, DuckDB's not counted.
	heap int64
	// cancelled is how long a read cancelled at its first rows took to return
	// and its connection to close; 0 when the read had ended before.
	cancelled time.Duration
}

func TestMeasureRowsAFetch(t *testing.T) {
	rows, _ := strconv.Atoi(os.Getenv("SCOOT_MEASURE_FETCH_ROWS"))
	if rows <= 0 {
		t.Skip("a measurement: run `make measure-oracle-fetch`")
	}
	wide, _ := strconv.Atoi(os.Getenv("SCOOT_MEASURE_FETCH_WIDE_ROWS"))
	rounds, _ := strconv.Atoi(os.Getenv("SCOOT_MEASURE_FETCH_ROUNDS"))
	if wide <= 0 || rounds <= 0 {
		t.Fatalf("%d wide rows and %d rounds: both must be 1 or more", wide, rounds)
	}
	sizes, err := fetchSizes(os.Getenv("SCOOT_MEASURE_FETCH_SIZES"))
	if err != nil {
		t.Fatal(err)
	}
	o := testdb.NewOracle(t)
	t.Logf("a round trip to Oracle's server takes %s", roundTrip(t))
	once := func(table floorTable, rows int) *madeOnce {
		m := &madeOnce{floorTable: table, rows: rows}
		m.name = sync.OnceValue(func() string { return m.make(o, m.rows) })
		return m
	}
	orders := once(narrowOrders, rows)
	reads := []fetchedRead{
		{name: "keys", table: orders, only: []string{"ORDER_ID", "CHANGED_AT"}},
		{name: "narrow", table: orders},
		{name: "wide", table: once(wideOrders, wide)},
		{name: "lobs", table: once(documents, max(rows/50, 1))},
	}
	for _, table := range floorTables {
		reads = append(reads, fetchedRead{name: "floor-" + strings.ToLower(table.name), table: once(table, rows/5*table.per5)})
	}
	report := "| Read | Rows a fetch | Seconds | Round trips | Oracle waited for scoot | MB sent | Bytes a packet | Scoot's memory, MB | The session's memory, MB | A cancel took |\n|---|---|---|---|---|---|---|---|---|---|\n"
	defer func() {
		t.Logf("%d rounds, each figure the middle one, with the least and the most:\n%s", rounds, report)
	}()
	for _, read := range reads {
		t.Run(read.name, func(t *testing.T) {
			taken := measureRead(t, read, sizes, rounds)
			for _, size := range sizes {
				report += fetchLine(read, size, taken[size])
			}
		})
	}
}

// stopsBefore is the time a measurement leaves itself to end a table's making,
// which nothing stops, and to drop its tables.
const stopsBefore = 2 * time.Minute

// measureRead reads the table at every number of rows a fetch, round after
// round, each round starting with another of them. A read before them, which is
// not counted, has the table in Oracle's memory for all of them alike.
func measureRead(t *testing.T, read fetchedRead, sizes []int, rounds int) map[int][]fetch {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	if end, limited := t.Deadline(); limited {
		ctx, cancel = context.WithDeadline(ctx, end.Add(-stopsBefore))
	}
	defer cancel()
	db, err := duck.Open(ctx, duck.Options{TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	taken := map[int][]fetch{}
	if err := ctx.Err(); err != nil {
		t.Errorf("not measured: %v", err)
		return taken
	}
	name := read.table.name()
	if _, err := readOnce(ctx, t, db, name, read, sizes[0]); err != nil {
		t.Errorf("the read that is not counted: %v", err)
		return taken
	}
	for round := range rounds {
		for i := range sizes {
			size := sizes[(round+i)%len(sizes)]
			one, err := readOnce(ctx, t, db, name, read, size)
			if err != nil {
				t.Errorf("round %d, %d rows a fetch: %v", round+1, size, err)
				return taken
			}
			taken[size] = append(taken[size], one)
			t.Logf("round %d, %d rows a fetch: %.2f s, %d round trips", round+1, size, one.took.Seconds(), one.trips)
		}
	}
	return taken
}

// readOnce makes the read on a connection of its own, as a run has, into a
// DuckDB table it drops again, and then once more to cancel it.
func readOnce(ctx context.Context, t *testing.T, db *duck.DB, table string, read fetchedRead, size int) (fetch, error) {
	t.Helper()
	d := fetching(t, db, size)
	defer d.Close()
	object, err := source.ParseOracleObject(table)
	if err != nil {
		return fetch{}, err
	}
	columns, err := d.TableColumns(ctx, object)
	if err != nil {
		return fetch{}, err
	}
	if len(read.only) > 0 {
		columns = slices.DeleteFunc(columns, func(c source.Column) bool { return !slices.Contains(read.only, c.Name) })
	}
	runtime.GC()
	before := sessionOf(t, d)
	heap := watchHeap()
	started := time.Now()
	n, err := d.Stage(ctx, "fetched", object, columns, nil)
	one := fetch{took: time.Since(started), heap: heap()}
	if err != nil {
		return fetch{}, err
	}
	if n != int64(read.table.rows) {
		return fetch{}, fmt.Errorf("read %d rows, want %d", n, read.table.rows)
	}
	after := sessionOf(t, d)
	one.session = session{trips: after.trips - before.trips, sent: after.sent - before.sent, packets: after.packets - before.packets, idle: after.idle - before.idle, memory: after.memory}
	if _, err := db.ExecContext(ctx, "DROP TABLE fetched"); err != nil {
		return fetch{}, err
	}

	stopped, cancel := context.WithCancel(ctx)
	defer cancel()
	var rows atomic.Int64
	at := make(chan time.Time, 1)
	go func() {
		for rows.Load() == 0 && stopped.Err() == nil {
			time.Sleep(time.Millisecond)
		}
		at <- time.Now()
		cancel()
	}()
	_, err = d.Stage(duck.CountRows(stopped, &rows), "cancelled", object, columns, nil)
	// A run closes the connection of a cancelled read before it returns.
	d.Close()
	returned := time.Now()
	cancel()
	switch {
	case err == nil:
		if _, err := db.ExecContext(ctx, "DROP TABLE cancelled"); err != nil {
			return fetch{}, err
		}
	case errors.Is(err, context.Canceled):
		one.cancelled = returned.Sub(<-at)
	default:
		return fetch{}, err
	}
	return one, nil
}

// watchHeap looks at the memory of Go's objects a hundred times a second, and
// what it returns ends that and says the most it saw.
func watchHeap() (most func() int64) {
	stop, seen := make(chan struct{}), make(chan int64)
	go func() {
		sample := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
		peak := int64(0)
		for {
			metrics.Read(sample)
			peak = max(peak, int64(sample[0].Value.Uint64()))
			select {
			case <-stop:
				seen <- peak
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	}()
	return func() int64 { close(stop); return <-seen }
}

// roundTrip is the middle one of the times twenty connections to Oracle's port
// took to open, which is one round trip each, and the least and the most.
func roundTrip(t *testing.T) string {
	t.Helper()
	cfg, _ := testdb.Oracle()
	var took []time.Duration
	for range 20 {
		started := time.Now()
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)), 10*time.Second)
		if err != nil {
			t.Fatal("Oracle's port does not answer")
		}
		took = append(took, time.Since(started))
		_ = conn.Close()
	}
	return middle(took, func(d time.Duration) string { return fmt.Sprintf("%.2f ms", float64(d.Microseconds())/1000) })
}

// middle is the middle one of some figures, and the least and the most.
func middle[T cmp.Ordered](of []T, as func(T) string) string {
	of = slices.Sorted(slices.Values(of))
	return fmt.Sprintf("%s (%s to %s)", as(of[len(of)/2]), as(of[0]), as(of[len(of)-1]))
}

// fetchLine is a read's figures at one number of rows a fetch.
func fetchLine(read fetchedRead, size int, taken []fetch) string {
	name := fmt.Sprintf("| %s, %d rows | %d |", read.name, read.table.rows, size)
	if len(taken) == 0 {
		return name + " not measured |\n"
	}
	var took, idle, cancelled []time.Duration
	var trips, sent, packet, heap, memory []int64
	for _, one := range taken {
		took, idle = append(took, one.took), append(idle, time.Duration(one.idle)*time.Microsecond)
		trips, sent, packet = append(trips, one.trips), append(sent, one.sent), append(packet, one.sent/(one.packets+one.trips))
		heap, memory = append(heap, one.heap), append(memory, one.memory)
		if one.cancelled > 0 {
			cancelled = append(cancelled, one.cancelled)
		}
	}
	seconds := func(d time.Duration) string { return fmt.Sprintf("%.2f", d.Seconds()) }
	whole := func(n int64) string { return strconv.FormatInt(n, 10) }
	megabytes := func(n int64) string { return fmt.Sprintf("%.1f", float64(n)/1e6) }
	only := func(of []int64, as func(int64) string) string { return as(slices.Sorted(slices.Values(of))[len(of)/2]) }
	stopped := "-"
	if len(cancelled) > 0 {
		stopped = middle(cancelled, seconds)
	}
	return fmt.Sprintf("%s %s | %s | %s | %s | %s | %s | %s | %s |\n", name, middle(took, seconds), only(trips, whole), middle(idle, seconds),
		only(sent, megabytes), only(packet, whole), middle(heap, megabytes), middle(memory, megabytes), stopped)
}

// fetchSizes reads the numbers of rows a fetch to measure. The driver takes 25
// as asking it to work the number out itself, from the declared widths, and
// more than 65,535 it does not send as they are.
func fetchSizes(asked string) ([]int, error) {
	var sizes []int
	for _, word := range strings.Fields(asked) {
		n, err := strconv.Atoi(word)
		if err != nil || n < 1 || n > 65_535 || n == 25 {
			return nil, fmt.Errorf("%q is no number of rows a fetch to measure: it must be from 1 to 65535, and not 25", word)
		}
		sizes = append(sizes, n)
	}
	if len(sizes) == 0 {
		return nil, errors.New("SCOOT_MEASURE_FETCH_SIZES names no number of rows a fetch")
	}
	return sizes, nil
}

// fetching is a connection to the Oracle test database that has Oracle send
// so many rows at a time, and stages into db.
func fetching(t *testing.T, db *duck.DB, rows int) *oracle.Database {
	t.Helper()
	cfg, _ := testdb.Oracle()
	d, err := oracle.ConnectFetching(context.Background(), db, cfg, rows)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

// Scoot has Oracle send 25,000 rows at a time (ADR 0015): 200,000 rows are
// eight fetches, and the statement's description and end a few trips more.
func TestOracleSends25000RowsAtATime(t *testing.T) {
	t.Parallel()
	d, ctx := connected(t), context.Background()
	const query = "SELECT LEVEL AS N FROM DUAL CONNECT BY LEVEL <= 200000"
	columns, err := d.QueryColumns(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	before := sessionOf(t, d)
	if _, err := d.StageQuery(ctx, "fetched", query, columns); err != nil {
		t.Fatal(err)
	}
	if trips := sessionOf(t, d).trips - before.trips; trips < 8 || trips > 14 {
		t.Errorf("200,000 rows took %d round trips, want 8 to 14", trips)
	}
}

// 65,535 rows are the most a fetch can ask for. The first fetch comes with the
// execute and has the number in four bytes; for every other the driver writes
// it in two, and of one that needs three it writes the first two: 100,000
// (01 86 A0) asks for 390 (01 86), and says nothing.
func TestAFetchHoldsAtMost65535Rows(t *testing.T) {
	t.Parallel()
	testdb.NewOracle(t) // skips without the Oracle test database
	ctx := context.Background()
	const rows = 200_000
	query := fmt.Sprintf("SELECT LEVEL AS N FROM DUAL CONNECT BY LEVEL <= %d", rows)
	for _, c := range []struct{ asked, least, most int64 }{
		{asked: 1_000, least: 200, most: 210},
		{asked: 10_000, least: 20, most: 30},
		{asked: 65_535, least: 4, most: 14},
		{asked: 100_000, least: 100_000 / 390, most: 100_000/390 + 10},
	} {
		d := fetching(t, duckOf(connected(t)), int(c.asked))
		columns, err := d.QueryColumns(ctx, query)
		if err != nil {
			t.Fatal(err)
		}
		before := sessionOf(t, d)
		n, err := d.StageQuery(ctx, fmt.Sprintf("rows_%d", c.asked), query, columns)
		if err != nil {
			t.Fatal(err)
		}
		if n != rows {
			t.Fatalf("%d rows a fetch: read %d rows, want %d", c.asked, n, rows)
		}
		if trips := sessionOf(t, d).trips - before.trips; trips < c.least || trips > c.most {
			t.Errorf("%d rows a fetch: %d rows took %d round trips, want %d to %d", c.asked, rows, trips, c.least, c.most)
		}
	}
}

// session is what Oracle has counted of one session so far.
type session struct {
	// trips are the round trips with scoot, sent the bytes to it, and packets
	// how often Oracle sent one with more of the same fetch to come.
	trips, sent, packets int64
	// idle is how long it waited for scoot to ask for more, in microseconds.
	idle int64
	// memory is the most the session has held on the server, in bytes.
	memory int64
}

// sessionOf asks the session itself, which takes a few round trips of its own.
func sessionOf(t *testing.T, d *oracle.Database) session {
	t.Helper()
	rows, err := d.Query(context.Background(), `SELECT NAME, TO_CHAR(VALUE) FROM V$MYSTAT JOIN V$STATNAME USING (STATISTIC#)
			WHERE NAME IN ('SQL*Net roundtrips to/from client', 'bytes sent via SQL*Net to client', 'session pga memory max')
		UNION ALL SELECT EVENT, TO_CHAR(TOTAL_WAITS) FROM V$SESSION_EVENT WHERE SID = SYS_CONTEXT('USERENV', 'SID') AND EVENT = 'SQL*Net more data to client'
		UNION ALL SELECT EVENT, TO_CHAR(TIME_WAITED_MICRO) FROM V$SESSION_EVENT WHERE SID = SYS_CONTEXT('USERENV', 'SID') AND EVENT = 'SQL*Net message from client'`)
	if err != nil {
		t.Fatal(err)
	}
	var s session
	into := map[string]*int64{
		"SQL*Net roundtrips to/from client": &s.trips, "bytes sent via SQL*Net to client": &s.sent, "session pga memory max": &s.memory,
		"SQL*Net more data to client": &s.packets, "SQL*Net message from client": &s.idle,
	}
	for _, row := range rows {
		if _, err := fmt.Sscan(fmt.Sprint(row[1]), into[fmt.Sprint(row[0])]); err != nil {
			t.Fatalf("%v: %v", row, err)
		}
	}
	return s
}

func TestTheRowsOfAFetchToMeasureAreThoseTheDriverAsksFor(t *testing.T) {
	t.Parallel()
	got, err := fetchSizes(" 1000 5000  65535 ")
	if err != nil || fmt.Sprint(got) != "[1000 5000 65535]" {
		t.Errorf("read as %v, %v", got, err)
	}
	for _, refused := range []string{"", "0", "-5", "many", "1000 65536", "25"} {
		if got, err := fetchSizes(refused); err == nil {
			t.Errorf("%q is read as %v, want an error", refused, got)
		}
	}
}
