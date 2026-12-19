package ssas_test

// Acceptance bar 3 and check 14 of the SSAS spec #123: a result of several
// GB, checked for its row count and a flat Go heap. The whole extract is what
// runs: the client, the table function and a DuckDB table that may spill. A
// small one from the fake on every pull request, and the several GB from
// Adventure Works on the SSAS test VM, which `make test-ssas-large` runs.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

const (
	mib = 1 << 20
	// heapCeiling is the most the live Go heap may be while a result of any
	// size is read, and heapGrowth the most its peak may rise from the first
	// half of the result to the second.
	heapCeiling = 64 * mib
	heapGrowth  = 4 * mib
)

// heapWatch samples the live Go heap while a result is read. The heap is
// collected before each sample, so that garbage is not counted.
type heapWatch struct {
	stop    chan struct{}
	samples chan []uint64
}

func watchHeap(every time.Duration) *heapWatch {
	w := &heapWatch{stop: make(chan struct{}), samples: make(chan []uint64, 1)}
	go func() {
		var samples []uint64
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			select {
			case <-w.stop:
				w.samples <- samples
				return
			case <-tick.C:
				runtime.GC()
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				samples = append(samples, m.HeapAlloc)
			}
		}
	}()
	return w
}

func (w *heapWatch) end() []uint64 {
	close(w.stop)
	return <-w.samples
}

// flat is why the samples, taken evenly over one result, are not of a flat
// heap, or nil.
func flat(samples []uint64) error {
	if len(samples) < 10 {
		return fmt.Errorf("%d samples of the heap are too few to judge it by", len(samples))
	}
	peak := func(of []uint64) (most uint64) {
		for _, s := range of {
			most = max(most, s)
		}
		return most
	}
	early, late := peak(samples[:len(samples)/2]), peak(samples[len(samples)/2:])
	if most := max(early, late); most > heapCeiling {
		return fmt.Errorf("the live heap reached %d MiB, want at most %d", most/mib, heapCeiling/mib)
	}
	if late > early+heapGrowth {
		return fmt.Errorf("the live heap's peak rose from %.1f MiB in the first half of the result to %.1f in the second", float64(early)/mib, float64(late)/mib)
	}
	return nil
}

func TestAHeapThatGrowsWithTheResultIsNotFlat(t *testing.T) {
	series := func(from, step uint64) []uint64 {
		out := make([]uint64, 40)
		for i := range out {
			out[i] = from + uint64(i)*step
		}
		return out
	}
	for name, c := range map[string]struct {
		samples []uint64
		want    string
	}{
		"level":               {series(5*mib, 0), ""},
		"growing":             {series(5*mib, mib/2), "rose"},
		"level, but the size": {series(200*mib, 0), "reached 200 MiB"},
		"hardly sampled":      {series(5*mib, 0)[:3], "too few"},
	} {
		err := flat(c.samples)
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
}

// longestLimit is where raising the time limit ends.
const longestLimit = 4 * time.Hour

// raising makes the attempt under the limit, and again under twice the limit
// for as long as it ends at its time limit. It tells say of each raise, and
// returns the limit the last attempt ran under.
func raising(limit time.Duration, say func(format string, args ...any), attempt func(limit time.Duration) error) (time.Duration, error) {
	for {
		err := attempt(limit)
		var reached *ssas.TimeLimitError
		if !errors.As(err, &reached) || 2*limit > longestLimit {
			return limit, err
		}
		say("THE TIME LIMIT WAS RAISED from %s to %s: the result did not finish inside it", limit, 2*limit)
		limit *= 2
	}
}

// large is a result to read whole.
type large struct {
	cfg       ssas.Config
	statement string
	rows      int64
	// key is a DuckDB expression that tells any two rows apart.
	key string
	// least is the fewest bytes the result may be on the wire.
	least int64
	// limit is the time limit of the first attempt, and every how often the
	// heap is sampled.
	limit, every time.Duration
}

// read stages the result and checks its size, its rows and the heap while it
// was read. A result that does not finish inside the time limit is read
// again under a longer one, and the log says so.
func (l large) read(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{TempDir: t.TempDir(), MemoryLimit: "2GiB"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	var (
		n       int64
		samples []uint64
		took    time.Duration
		bytes   int64
	)
	limit, err := raising(l.limit, t.Logf, func(limit time.Duration) error {
		sockets := &xmlatest.Sockets{}
		conn, err := ssas.Open(ssas.WithDial(ctx, sockets.Dial), l.cfg)
		if err != nil {
			return err
		}
		defer conn.Close()
		started, before := time.Now(), sockets.Received()
		st, err := conn.Query(ctx, l.statement, limit)
		if err != nil {
			return err
		}
		heap := watchHeap(l.every)
		n, err = st.Stage(ctx, db, "extract", ssas.Staging{Names: serverNames(st)})
		samples, took, bytes = heap.end(), time.Since(started), sockets.Received()-before
		return err
	})
	if err != nil {
		t.Fatalf("under a time limit of %s: %v", limit, err)
	}

	var peak uint64
	for _, s := range samples {
		peak = max(peak, s)
	}
	t.Logf("%d rows, %.2f GB on the wire, in %s (%.1f MB/s) under a time limit of %s; the live Go heap peaked at %.1f MiB over %d samples",
		n, float64(bytes)/1e9, took.Round(time.Millisecond), float64(bytes)/1e6/took.Seconds(), limit, float64(peak)/mib, len(samples))
	if bytes < l.least {
		t.Errorf("the result was %d bytes on the wire, want at least %d", bytes, l.least)
	}
	if err := flat(samples); err != nil {
		t.Error(err)
	}
	want := [][]string{{fmt.Sprint(l.rows), fmt.Sprint(l.rows)}}
	if got := table(t, db, "SELECT count(*), count(DISTINCT "+l.key+") FROM extract"); n != l.rows || !reflect.DeepEqual(got, want) {
		t.Errorf("Stage read %d rows and the extract table has count, distinct = %v, want %v", n, got, want)
	}
}

// numbered writes a rowset of n rows, each a number and a text of 1000
// characters, without holding it.
func numbered(n int) func(w io.Writer) error {
	fields := []xmlatest.Field{{Name: "id", Type: "xsd:long"}, {Name: "text", Type: "xsd:string"}}
	head, tail, _ := strings.Cut(xmlatest.Rowset(fields, "@"), "<row>@</row>")
	text := strings.Repeat("abcdefghi ", 100)
	return func(w io.Writer) error {
		if _, err := io.WriteString(w, head); err != nil {
			return err
		}
		for i := range n {
			if _, err := fmt.Fprintf(w, "<row><id>%d</id><text>%s</text></row>", i, text); err != nil {
				return err
			}
		}
		_, err := io.WriteString(w, tail)
		return err
	}
}

func TestAResultIsReadWithAFlatHeap(t *testing.T) {
	const rows = 150_000
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Stream(statement, numbered(rows))
	large{
		cfg: config(srv), statement: statement, rows: rows, key: "id",
		least: rows * 1000, limit: time.Hour, every: 50 * time.Millisecond,
	}.read(t)
}

// A result that is stopped at its time limit is read again, whole, under
// twice the limit, and that is said.
func TestATimeLimitTooShortForTheResultIsRaisedAndSaidSo(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	var sent atomic.Int32
	srv.Stream(statement, func(w io.Writer) error {
		if sent.Add(1) == 1 {
			time.Sleep(time.Second)
		}
		return numbered(10)(w)
	})
	var said []string
	var rows int64
	limit, err := raising(500*time.Millisecond, func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) },
		func(limit time.Duration) error {
			st, err := open(t, srv).Query(context.Background(), statement, limit)
			if err != nil {
				return err
			}
			rows, err = st.Stage(context.Background(), duckDB(t), "extract", ssas.Staging{Names: serverNames(st)})
			return err
		})
	if err != nil || limit != time.Second || rows != 10 {
		t.Errorf("read %d rows under a limit of %s: %v; want 10 under 1s", rows, limit, err)
	}
	if len(said) != 1 || !strings.Contains(said[0], "from 500ms to 1s") {
		t.Errorf("it said %q, want one raise from 500ms to 1s", said)
	}
}

// Another failure is not a reason to raise the limit, and the raising ends.
func TestOnlyTheTimeLimitIsRaisedAndNotForEver(t *testing.T) {
	for _, c := range []struct {
		err      error
		attempts int
	}{{errors.New("the connection was lost"), 1}, {&ssas.TimeLimitError{Limit: time.Hour}, 3}} {
		attempts := 0
		_, err := raising(time.Hour, func(string, ...any) {}, func(time.Duration) error { attempts++; return c.err })
		if !errors.Is(err, c.err) || attempts != c.attempts {
			t.Errorf("%v: %d attempts ended with %v, want %d", c.err, attempts, err, c.attempts)
		}
	}
}

// vmCopies is how many times the cross join repeats the internet sales of
// Adventure Works, which makes the result several GB.
const vmCopies = 40

func vmStatement(copies int) string {
	return fmt.Sprintf(`EVALUATE CROSSJOIN(
  SELECTCOLUMNS('Internet Sales',
    "Order Number", 'Internet Sales'[Sales Order Number],
    "Order Line", 'Internet Sales'[Sales Order Line Number],
    "Product Name", RELATED('Product'[Product Name]),
    "Model Name", RELATED('Product'[Model Name]),
    "Color", RELATED('Product'[Color]),
    "Description", RELATED('Product'[Description]),
    "Order Quantity", 'Internet Sales'[Order Quantity],
    "Unit Price", 'Internet Sales'[Unit Price],
    "Extended Amount", 'Internet Sales'[Extended Amount],
    "Product Standard Cost", 'Internet Sales'[Product Standard Cost],
    "Total Product Cost", 'Internet Sales'[Total Product Cost],
    "Sales Amount", 'Internet Sales'[Sales Amount],
    "Tax Amt", 'Internet Sales'[Tax Amt],
    "Freight", 'Internet Sales'[Freight],
    "Order Date", 'Internet Sales'[Order Date],
    "Due Date", 'Internet Sales'[Due Date],
    "Ship Date", 'Internet Sales'[Ship Date]),
  SELECTCOLUMNS(GENERATESERIES(1, %d), "Copy", [Value]))`, copies)
}

// The first attempt runs under the time limit a source file has by default.
func TestVMAResultOfSeveralGBIsReadWithAFlatHeap(t *testing.T) {
	srv := xmlatest.OnVM(t, xmlatest.Tabular)
	large{
		cfg: ssas.Config{
			Host: srv.Host, Port: srv.Port, Instance: srv.Instance, Database: srv.Database,
			User: srv.Account(), Password: srv.Password,
		},
		statement: vmStatement(vmCopies), rows: xmlatest.InternetSalesRows * vmCopies,
		key:   `("[Order Number]", "[Order Line]", "[Copy]")`,
		least: 3e9, limit: 30 * time.Minute, every: time.Second,
	}.read(t)
}
