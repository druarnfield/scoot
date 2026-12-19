// Per-chunk INSERT experiment: one DuckDB statement per chunk, 4 concurrent, with injected failures.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/duckdb/duckdb-go/v2"
)

var (
	store   = flag.String("store", "file", "file | mem")
	failM   = flag.String("fail", "none", "none | err | cancel")
	failCh  = flag.Int("failchunk", 5, "chunk that fails on its first attempt")
	nChunks = flag.Int("chunks", 16, "chunks")
	rowsPer = flag.Int("rows", 500000, "rows per chunk")
	conc    = flag.Int("conc", 4, "concurrent INSERTs")
	single  = flag.Bool("single", false, "baseline: one CREATE TABLE AS over all chunks, one statement")
	regAll  = flag.Bool("regall", false, "register the function on every connection (default: once)")
	dir     = flag.String("dir", os.TempDir(), "dir for db file")
)

var failedOnce atomic.Bool

var errInjected = errors.New("injected failure")

var (
	cancelFns  sync.Map // chunk -> context.CancelFunc
	emittedLog sync.Map // chunk -> rows emitted in last attempt (for reporting)
)

func ti(t duckdb.Type) duckdb.TypeInfo { x, _ := duckdb.NewTypeInfo(t); return x }

func cols() []duckdb.ColumnInfo {
	return []duckdb.ColumnInfo{
		{Name: "chunk_id", T: ti(duckdb.TYPE_BIGINT)}, {Name: "row_id", T: ti(duckdb.TYPE_BIGINT)},
		{Name: "s0", T: ti(duckdb.TYPE_VARCHAR)}, {Name: "s1", T: ti(duckdb.TYPE_VARCHAR)}, {Name: "s2", T: ti(duckdb.TYPE_VARCHAR)},
		{Name: "f0", T: ti(duckdb.TYPE_DOUBLE)}, {Name: "f1", T: ti(duckdb.TYPE_DOUBLE)},
		{Name: "i0", T: ti(duckdb.TYPE_BIGINT)}, {Name: "t0", T: ti(duckdb.TYPE_TIMESTAMP)}, {Name: "b0", T: ti(duckdb.TYPE_BOOLEAN)},
	}
}

type src struct {
	chunks   []int // chunks to emit in order
	ci, pos  int
	attempt  int32
	emitted  int
}

func (s *src) ColumnInfos() []duckdb.ColumnInfo     { return cols() }
func (s *src) Cardinality() *duckdb.CardinalityInfo { return nil }
func (s *src) Init()                                {}
func (s *src) FillChunk(ch duckdb.DataChunk) error {
	n := 0
	for n < duckdb.GetDataChunkCapacity() && s.ci < len(s.chunks) {
		c := s.chunks[s.ci]
		if s.pos >= *rowsPer {
			s.ci++
			s.pos = 0
			continue
		}
		if len(s.chunks) == 1 && c == *failCh && s.pos >= *rowsPer/2 && failedOnce.CompareAndSwap(false, true) {
			emittedLog.Store(c, s.emitted)
			switch *failM {
			case "err":
				return errInjected
			case "cancel":
				if f, ok := cancelFns.Load(c); ok {
					f.(context.CancelFunc)()
					cancelFns.Delete(c)
				}
			}
		}
		i := s.pos
		id := int64(c)*int64(*rowsPer) + int64(i)
		set := func(col int, v any) { _ = duckdb.SetChunkValue(ch, col, n, v) }
		set(0, int64(c))
		set(1, int64(i))
		set(2, fmt.Sprintf("val-%d", id%4000))
		set(3, fmt.Sprintf("id-%d", id))
		set(4, "k"+fmt.Sprint(id*2654435761%1000003))
		set(5, float64(id%100000)/100)
		set(6, float64(id%777)/7)
		set(7, id%1000003)
		set(8, time.UnixMicro(1_700_000_000_000_000+id*1000).UTC())
		set(9, id%3 == 0)
		n++
		s.pos++
		s.emitted++
	}
	return ch.SetSize(n)
}

func register(conn *sql.Conn) error {
	return duckdb.RegisterTableUDF(conn, "rows_fn", duckdb.ChunkTableFunction{
		Config: duckdb.TableFunctionConfig{Arguments: []duckdb.TypeInfo{ti(duckdb.TYPE_BIGINT)}},
		BindArguments: func(_ map[string]any, args ...any) (duckdb.ChunkTableSource, error) {
			c := int(args[0].(int64))
			s := &src{chunks: []int{c}, attempt: 0}
			if c < 0 { // all chunks in one statement
				s.chunks = nil
				for k := 0; k < *nChunks; k++ {
					s.chunks = append(s.chunks, k)
				}
			}
			return s, nil
		},
	})
}

type res struct {
	chunk      int
	err        error
	start, end time.Duration
}

func main() {
	flag.Parse()
	dsn := ""
	if *store == "file" {
		p := *dir + "/perchunk.duckdb"
		os.Remove(p)
		os.Remove(p + ".wal")
		dsn = p
	}
	db, err := sql.Open("duckdb", dsn)
	must(err)
	defer db.Close()
	db.SetMaxOpenConns(64)
	ctx := context.Background()
	t0 := time.Now()

	c0, err := db.Conn(ctx)
	must(err)
	must(register(c0))
	if *single {
		_, err = c0.ExecContext(ctx, "CREATE TABLE extract AS SELECT * FROM rows_fn(-1)")
		must(err)
		el := time.Since(t0).Seconds()
		total := *nChunks * *rowsPer
		fmt.Printf("SINGLE total=%d wall=%.2fs rows/s=%.0f\n", total, el, float64(total)/el)
		c0.Close()
		return
	}
	c0.Close()

	run := func(chunk int, first bool, useCtx context.Context) (r res) {
		r.chunk, r.start = chunk, time.Since(t0)
		defer func() { r.end = time.Since(t0) }()
		conn, err := db.Conn(useCtx)
		if err != nil {
			r.err = err
			return
		}
		defer conn.Close()
		if *regAll {
			if err := register(conn); err != nil && !strings.Contains(err.Error(), "already") {
				r.err = err
				return
			}
		}
		q := fmt.Sprintf("INSERT INTO extract SELECT * FROM rows_fn(%d)", chunk)
		if first {
			q = fmt.Sprintf("CREATE TABLE extract AS SELECT * FROM rows_fn(%d)", chunk)
		}
		_, r.err = conn.ExecContext(useCtx, q)
		return
	}
	stmtCtx := func(chunk int) (context.Context, context.CancelFunc) {
		c, cancel := context.WithCancel(ctx)
		if *failM == "cancel" && chunk == *failCh {
			cancelFns.Store(chunk, cancel)
		}
		return c, cancel
	}

	// chunk 0 creates the table
	cx, cc := stmtCtx(0)
	r0 := run(0, true, cx)
	cc()
	must(r0.err)
	results := []res{r0}
	work := make(chan int)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for w := 0; w < *conc; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := range work {
				cx, cc := stmtCtx(k)
				r := run(k, false, cx)
				cc()
				mu.Lock()
				results = append(results, r)
				mu.Unlock()
			}
		}()
	}
	for k := 1; k < *nChunks; k++ {
		work <- k
	}
	close(work)
	wg.Wait()
	phase1 := time.Since(t0)

	nfail := 0
	for _, r := range results {
		if r.err != nil {
			nfail++
			fmt.Printf("chunk %d FAILED after %.2fs (started %.2fs, ended %.2fs): %v\n", r.chunk, (r.end - r.start).Seconds(), r.start.Seconds(), r.end.Seconds(), r.err)
		}
	}
	if v, ok := emittedLog.Load(*failCh); ok {
		fmt.Printf("failing chunk had emitted %v rows when failure triggered\n", v)
	}
	fmt.Printf("pass 1: %d failed, %.2fs\n", nfail, phase1.Seconds())
	report(db, "after pass 1")

	for _, r := range results {
		if r.err != nil {
			cx, cc := stmtCtx(r.chunk)
			t := time.Now()
			rr := run(r.chunk, false, cx)
			cc()
			fmt.Printf("retry chunk %d: err=%v took %.2fs\n", r.chunk, rr.err, time.Since(t).Seconds())
		}
	}
	total := time.Since(t0).Seconds()
	report(db, "after retry")
	fmt.Printf("total wall=%.2fs, rows/s over pass1 (all %d chunks ok)=%.0f\n", total, *nChunks, float64(*nChunks**rowsPer)/phase1.Seconds())
}

func report(db *sql.DB, label string) {
	rows, err := db.Query("SELECT chunk_id, count(*), count(DISTINCT row_id) FROM extract GROUP BY 1 ORDER BY 1")
	must(err)
	defer rows.Close()
	var bad []string
	nch, tot := 0, 0
	for rows.Next() {
		var c, n, d int
		must(rows.Scan(&c, &n, &d))
		nch++
		tot += n
		if n != *rowsPer || d != n {
			bad = append(bad, fmt.Sprintf("chunk %d count=%d distinct=%d", c, n, d))
		}
	}
	var missing []int
	seen := map[int]bool{}
	r2, _ := db.Query("SELECT DISTINCT chunk_id FROM extract")
	for r2.Next() {
		var c int
		r2.Scan(&c)
		seen[c] = true
	}
	r2.Close()
	for k := 0; k < *nChunks; k++ {
		if !seen[k] {
			missing = append(missing, k)
		}
	}
	fmt.Printf("[%s] chunks present=%d total rows=%d missing chunks=%v anomalies=%v\n", label, nch, tot, missing, bad)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}
