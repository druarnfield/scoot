// Spike: how fast can Go read an extract table out of an embedded DuckDB?
//
// Throwaway. It builds a 30-column table of generated rows in an in-memory
// DuckDB, then reads all of it back by one mechanism, over one or several
// connections, and prints one JSON line: rows/s, allocations per row, peak RSS
// and a checksum that must agree between mechanisms.
//
//	go run -tags duckdb_arrow . -rows 5000000 -mech raw -readers 4
package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"math/big"
	"os"
	"strconv"
	"runtime"
	"runtime/pprof"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	bindings "github.com/duckdb/duckdb-go-bindings"
	"github.com/duckdb/duckdb-go/v2"
	"github.com/duckdb/duckdb-go/v2/mapping"
)

// The table: 30 columns of the types a SQL Server target is loaded from,
// about 5% NULL in every column but id.
const create = `CREATE TABLE extract AS
SELECT
  i AS id,
  CASE WHEN hash(i,1) % 20 = 0 THEN NULL ELSE 'pool_' || (hash(i,2) % 50)::VARCHAR END AS v0,
  CASE WHEN hash(i,3) % 20 = 0 THEN NULL ELSE 'k' || (hash(i,4) % 7)::VARCHAR END AS v1,
  CASE WHEN hash(i,5) % 20 = 0 THEN NULL ELSE 'category_' || (hash(i,6) % 300)::VARCHAR END AS v2,
  CASE WHEN hash(i,7) % 20 = 0 THEN NULL ELSE 'AB' || (hash(i,8) % 10)::VARCHAR END AS v3,
  CASE WHEN hash(i,9) % 20 = 0 THEN NULL ELSE 'customer number ' || (i % 100000)::VARCHAR END AS v4,
  CASE WHEN hash(i,10) % 20 = 0 THEN NULL ELSE 'unique-' || i::VARCHAR || '-' || md5(i::VARCHAR) END AS v5,
  CASE WHEN hash(i,11) % 20 = 0 THEN NULL ELSE repeat('x', (hash(i,12) % 60)::INT) END AS v6,
  CASE WHEN hash(i,13) % 20 = 0 THEN NULL ELSE md5((i*7)::VARCHAR) END AS v7,
  CASE WHEN hash(i,14) % 20 = 0 THEN NULL ELSE (hash(i,15) % 1000000)::DOUBLE / 7 END AS f0,
  CASE WHEN hash(i,16) % 20 = 0 THEN NULL ELSE (hash(i,17) % 1000)::DOUBLE END AS f1,
  CASE WHEN hash(i,18) % 20 = 0 THEN NULL ELSE i::DOUBLE * 1.5 END AS f2,
  CASE WHEN hash(i,19) % 20 = 0 THEN NULL ELSE -(hash(i,20) % 99999)::DOUBLE / 3 END AS f3,
  CASE WHEN hash(i,21) % 20 = 0 THEN NULL ELSE (hash(i,22) % 1000)::DOUBLE / 1000 END AS f4,
  CASE WHEN hash(i,23) % 20 = 0 THEN NULL ELSE (hash(i,24) % 1000000000000)::BIGINT END AS i0,
  CASE WHEN hash(i,25) % 20 = 0 THEN NULL ELSE i * 3 END AS i1,
  CASE WHEN hash(i,26) % 20 = 0 THEN NULL ELSE (hash(i,27) % 100)::BIGINT END AS i2,
  CASE WHEN hash(i,28) % 20 = 0 THEN NULL ELSE -i END AS i3,
  CASE WHEN hash(i,29) % 20 = 0 THEN NULL ELSE (hash(i,30) % 100000)::INTEGER END AS n0,
  CASE WHEN hash(i,31) % 20 = 0 THEN NULL ELSE (i % 1000)::INTEGER END AS n1,
  CASE WHEN hash(i,32) % 20 = 0 THEN NULL ELSE (hash(i,33) % 30000)::SMALLINT END AS s0,
  CASE WHEN hash(i,34) % 20 = 0 THEN NULL ELSE ((hash(i,35) % 100000000) / 100)::DECIMAL(18,4) END AS d0,
  CASE WHEN hash(i,36) % 20 = 0 THEN NULL ELSE (i / 4)::DECIMAL(18,4) END AS d1,
  CASE WHEN hash(i,37) % 20 = 0 THEN NULL ELSE ((hash(i,38) % 1000000000) / 3)::DECIMAL(38,10) END AS d2,
  CASE WHEN hash(i,39) % 20 = 0 THEN NULL ELSE (i::HUGEINT * 1000000007) END AS h0,
  CASE WHEN hash(i,40) % 20 = 0 THEN NULL ELSE TIMESTAMP '2020-01-01' + to_microseconds((hash(i,41) % 100000000000000)::BIGINT) END AS t0,
  CASE WHEN hash(i,42) % 20 = 0 THEN NULL ELSE TIMESTAMP '2024-06-01 12:00:00' + to_seconds(i) END AS t1,
  CASE WHEN hash(i,43) % 20 = 0 THEN NULL ELSE DATE '2000-01-01' + (hash(i,44) % 10000)::INT END AS dt0,
  CASE WHEN hash(i,45) % 20 = 0 THEN NULL ELSE hash(i,46) % 2 = 0 END AS b0,
  CASE WHEN hash(i,47) % 20 = 0 THEN NULL ELSE ('blob' || (i % 997)::VARCHAR)::BLOB END AS bl0
FROM range(?) t(i)`

// sum is the checksum: wrapping sums of an integer image of every value, so
// it does not depend on the order rows arrive in.
type sum struct {
	Rows, Nulls, Bytes, Ints, Floats, Temporal, Decimals, Bools uint64
}

func (s *sum) add(o sum) {
	s.Rows += o.Rows
	s.Nulls += o.Nulls
	s.Bytes += o.Bytes
	s.Ints += o.Ints
	s.Floats += o.Floats
	s.Temporal += o.Temporal
	s.Decimals += o.Decimals
	s.Bools += o.Bools
}

// value adds a value the binding has already turned into Go.
func (s *sum) value(v any) {
	switch v := v.(type) {
	case nil:
		s.Nulls++
	case string:
		s.Bytes += uint64(len(v))
	case []byte:
		s.Bytes += uint64(len(v))
	case int64:
		s.Ints += uint64(v)
	case int32:
		s.Ints += uint64(int64(v))
	case int16:
		s.Ints += uint64(int64(v))
	case float64:
		s.Floats += math.Float64bits(v)
	case bool:
		if v {
			s.Bools++
		}
	case time.Time:
		s.Temporal += uint64(v.UnixMicro())
	case duckdb.Decimal:
		s.Decimals += low64(v.Value)
	case *big.Int:
		s.Decimals += low64(v)
	default:
		panic(fmt.Sprintf("unexpected %T", v))
	}
}

func low64(b *big.Int) uint64 {
	if b.IsInt64() {
		return uint64(b.Int64())
	}
	m := new(big.Int).And(b, new(big.Int).SetUint64(math.MaxUint64))
	return m.Uint64()
}

type result struct {
	Mech         string   `json:"mech"`
	Rows         int64    `json:"rows"`
	Readers      int      `json:"readers"`
	Bulk         bool     `json:"bulk"`
	Threads      int      `json:"duckdb_threads"`
	CreateSec    float64  `json:"create_s"`
	ReadSec      float64  `json:"read_s"`
	FirstRowSec  float64  `json:"first_row_s"`
	RowsPerSec   float64  `json:"rows_per_s"`
	AllocsPerRow float64  `json:"allocs_per_row"`
	BytesPerRow  float64  `json:"heap_bytes_per_row"`
	RSSBeforeMiB float64  `json:"rss_after_create_mib"`
	PeakRSSMiB   float64  `json:"peak_rss_mib"`
	Load         string   `json:"loadavg_start"`
	LoadEnd      string   `json:"loadavg_end"`
	Sum          sum      `json:"sum"`
	GoTypes      []string `json:"go_types,omitempty"`
}

var firstRow atomic.Int64 // unix nanos of the first row any reader saw

func markFirst() {
	firstRow.CompareAndSwap(0, time.Now().UnixNano())
}

func main() {
	rows := flag.Int64("rows", 1_000_000, "rows to generate")
	mech := flag.String("mech", "raw", "sql | driver | raw | rawstream | arrow | udf | count")
	readers := flag.Int("readers", 1, "connections reading rowid slices at once")
	bulk := flag.Bool("bulk", false, "also build the []any row a go-mssqldb bulk copy takes (decimal and hugeint as string)")
	threads := flag.Int("threads", 0, "DuckDB threads; 0 leaves DuckDB's default")
	types := flag.Bool("types", false, "print the Go type each column arrives as and exit")
	explain := flag.Bool("explain", false, "print the plan of one reader's slice query and exit")
	cpuprofile := flag.String("cpuprofile", "", "write a CPU profile of the read here")
	flag.Parse()

	ctx := context.Background()
	db, err := sql.Open("duckdb", "")
	check(err)
	defer db.Close()
	if *threads > 0 {
		_, err = db.Exec(fmt.Sprintf("SET threads = %d", *threads))
		check(err)
	}
	var nthreads int
	check(db.QueryRow("SELECT current_setting('threads')").Scan(&nthreads))

	res := result{Mech: *mech, Rows: *rows, Readers: *readers, Bulk: *bulk, Threads: nthreads, Load: loadavg()}
	t0 := time.Now()
	_, err = db.Exec(create, *rows)
	check(err)
	res.CreateSec = time.Since(t0).Seconds()
	res.RSSBeforeMiB = rssMiB("VmRSS")

	if *types {
		printTypes(ctx, db)
		return
	}

	if *explain {
		var k, plan string
		check(db.QueryRow(fmt.Sprintf("EXPLAIN SELECT * EXCLUDE (id) FROM extract WHERE rowid >= %d AND rowid < %d", *rows/4, *rows/2)).Scan(&k, &plan))
		fmt.Println(plan)
		return
	}
	if *cpuprofile != "" {
		f, err := os.Create(*cpuprofile)
		check(err)
		check(pprof.StartCPUProfile(f))
		defer pprof.StopCPUProfile()
	}

	// Rowid slices, one per reader, as internal/pipelinerun/slices.go cuts.
	per := (*rows + int64(*readers) - 1) / int64(*readers)
	var ms0, ms1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&ms0)
	var total sum
	var mu sync.Mutex
	var wg sync.WaitGroup
	errs := make(chan error, *readers)
	start := time.Now()
	if *mech == "udf" {
		s, err := readUDF(ctx, db, *bulk)
		check(err)
		total = s
	} else {
		for r := 0; r < *readers; r++ {
			from, to := int64(r)*per, min(int64(r+1)*per, *rows)
			query := fmt.Sprintf("SELECT * EXCLUDE (id) FROM extract WHERE rowid >= %d AND rowid < %d", from, to)
			wg.Add(1)
			go func() {
				defer wg.Done()
				conn, err := db.Conn(ctx)
				if err != nil {
					errs <- err
					return
				}
				defer conn.Close()
				var s sum
				switch *mech {
				case "sql":
					s, err = readSQL(ctx, conn, query, *bulk)
				case "driver":
					s, err = readDriver(ctx, conn, query, *bulk)
				case "raw":
					s, err = readRaw(conn, query, false, *bulk)
				case "rawstream":
					s, err = readRaw(conn, query, true, *bulk)
				case "arrow":
					s, err = readArrow(ctx, conn, query, *bulk)
				case "count":
					var n int64
					err = conn.QueryRowContext(ctx, strings.Replace(query, "SELECT * EXCLUDE (id)", "SELECT count(*)", 1)).Scan(&n)
					s.Rows = uint64(n)
				default:
					err = fmt.Errorf("unknown mechanism %q", *mech)
				}
				if err != nil {
					errs <- err
					return
				}
				mu.Lock()
				total.add(s)
				mu.Unlock()
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			check(err)
		}
	}
	elapsed := time.Since(start)
	runtime.ReadMemStats(&ms1)
	res.ReadSec = elapsed.Seconds()
	if f := firstRow.Load(); f != 0 {
		res.FirstRowSec = time.Duration(f - start.UnixNano()).Seconds()
	}
	res.RowsPerSec = float64(*rows) / elapsed.Seconds()
	res.AllocsPerRow = float64(ms1.Mallocs-ms0.Mallocs) / float64(*rows)
	res.BytesPerRow = float64(ms1.TotalAlloc-ms0.TotalAlloc) / float64(*rows)
	res.PeakRSSMiB = rssMiB("VmHWM")
	res.LoadEnd = loadavg()
	res.Sum = total
	if total.Rows != uint64(*rows) {
		fmt.Fprintf(os.Stderr, "read %d rows, want %d\n", total.Rows, *rows)
		os.Exit(1)
	}
	out, _ := json.Marshal(res)
	fmt.Println(string(out))
	pprof.StopCPUProfile()
}

// readSQL is database/sql: Rows.Next and Scan into *any.
func readSQL(ctx context.Context, conn *sql.Conn, query string, bulk bool) (sum, error) {
	var s sum
	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	out := make([]any, len(cols))
	first := true
	for rows.Next() {
		if first {
			markFirst()
			first = false
		}
		if err := rows.Scan(ptrs...); err != nil {
			return s, err
		}
		s.Rows++
		if bulk {
			toBulk(vals, out)
		}
		for _, v := range vals {
			s.value(v)
		}
	}
	return s, rows.Err()
}

// readDriver is the driver's own Rows.Next under conn.Raw: no database/sql
// conversion, the []driver.Value reused.
func readDriver(ctx context.Context, conn *sql.Conn, query string, bulk bool) (sum, error) {
	var s sum
	err := conn.Raw(func(dc any) error {
		q := dc.(driver.QueryerContext)
		rows, err := q.QueryContext(ctx, query, nil)
		if err != nil {
			return err
		}
		defer rows.Close()
		vals := make([]driver.Value, len(rows.Columns()))
		out := make([]any, len(vals))
		first := true
		for {
			if err := rows.Next(vals); err != nil {
				if err.Error() == "EOF" {
					return nil
				}
				return err
			}
			if first {
				markFirst()
				first = false
			}
			s.Rows++
			if bulk {
				toBulk(vals, out)
			}
			for _, v := range vals {
				s.value(v)
			}
		}
	})
	return s, err
}

// toBulk builds the row a go-mssqldb bulk copy takes. Its makeParam accepts
// int, float or string for a decimal column, not a big.Int, so a DuckDB
// DECIMAL or HUGEINT goes as text.
func toBulk[V any](vals []V, out []any) {
	for i, v := range vals {
		switch v := any(v).(type) {
		case duckdb.Decimal:
			out[i] = v.String()
		case *big.Int:
			out[i] = v.String()
		default:
			out[i] = v
		}
	}
	sink(out)
}

var sinkCount atomic.Int64

//go:noinline
func sink(row []any) {
	if len(row) == 0 {
		sinkCount.Add(1)
	}
}

// readUDF reads through a Go scalar function DuckDB calls a chunk at a time,
// on several of its own threads: SELECT count(*) FROM extract WHERE sink(...).
func readUDF(ctx context.Context, db *sql.DB, bulk bool) (sum, error) {
	var total sum
	var mu sync.Mutex
	conn, err := db.Conn(ctx)
	if err != nil {
		return total, err
	}
	defer conn.Close()
	boolean, _ := duckdb.NewTypeInfo(duckdb.TYPE_BOOLEAN)
	anyType, _ := duckdb.NewTypeInfo(duckdb.TYPE_ANY)
	f := udfSink{cfg: duckdb.ScalarFuncConfig{ResultTypeInfo: boolean, VariadicTypeInfo: anyType, Volatile: true, SpecialNullHandling: true}}
	f.exec = func(ctx context.Context, chunk *duckdb.ChunkIteratorState) error {
		markFirst()
		var s sum
		out := make([]any, chunk.ColumnCount())
		vals := make([]driver.Value, chunk.ColumnCount())
		for row, err := range chunk.Rows() {
			if err != nil {
				return err
			}
			s.Rows++
			for c := range vals {
				vals[c] = *row.GetValuePtr(c)
				s.value(vals[c])
			}
			if bulk {
				toBulk(vals, out)
			}
			if err := row.SetResult(true); err != nil {
				return err
			}
		}
		mu.Lock()
		total.add(s)
		mu.Unlock()
		return nil
	}
	if err := duckdb.RegisterScalarUDF(conn, "scoot_sink", f); err != nil {
		return total, err
	}
	cols := "v0,v1,v2,v3,v4,v5,v6,v7,f0,f1,f2,f3,f4,i0,i1,i2,i3,n0,n1,s0,d0,d1,d2,h0,t0,t1,dt0,b0,bl0"
	var n int64
	err = conn.QueryRowContext(ctx, "SELECT count(*) FROM extract WHERE scoot_sink("+cols+")").Scan(&n)
	return total, err
}

type udfSink struct {
	cfg  duckdb.ScalarFuncConfig
	exec duckdb.ChunkContextExecutorFn
}

func (u udfSink) Config() duckdb.ScalarFuncConfig { return u.cfg }
func (u udfSink) Executor() duckdb.ScalarFuncExecutor {
	return duckdb.ScalarFuncExecutor{ChunkContextExecutor: u.exec}
}

// column is what the raw reader knows of one result column.
type column struct {
	typ      mapping.Type
	internal mapping.Type // a DECIMAL's physical type
	scale    uint8
}

// readRaw is the C API under WithNativeConnection: duckdb_query (or a
// streaming pending result), duckdb_fetch_chunk, and each vector's data read
// in place by its physical layout. Nothing is boxed unless bulk is set.
func readRaw(conn *sql.Conn, query string, stream, bulk bool) (sum, error) {
	var s sum
	err := conn.Raw(func(dc any) error {
		return duckdb.WithNativeConnection(dc.(driver.Conn), func(c mapping.Connection) error {
			var res mapping.Result
			if stream {
				var ps bindings.PreparedStatement
				if bindings.Prepare(c, query, &ps) == bindings.StateError {
					defer bindings.DestroyPrepare(&ps)
					return fmt.Errorf("prepare: %s", bindings.PrepareError(ps))
				}
				defer bindings.DestroyPrepare(&ps)
				var pending bindings.PendingResult
				if bindings.PendingPreparedStreaming(ps, &pending) == bindings.StateError {
					defer bindings.DestroyPending(&pending)
					return fmt.Errorf("pending: %s", bindings.PendingError(pending))
				}
				if bindings.ExecutePending(pending, &res) == bindings.StateError {
					bindings.DestroyPending(&pending)
					defer mapping.DestroyResult(&res)
					return fmt.Errorf("execute: %s", bindings.ResultError(&res))
				}
				bindings.DestroyPending(&pending)
				if !bindings.ResultIsStreaming(res) {
					return fmt.Errorf("result is not streaming")
				}
			} else if mapping.Query(c, query, &res) == mapping.StateError {
				defer mapping.DestroyResult(&res)
				return fmt.Errorf("query: %s", mapping.ResultError(&res))
			}
			defer mapping.DestroyResult(&res)
			n := int(mapping.ColumnCount(&res))
			cols := make([]column, n)
			for i := range cols {
				lt := mapping.ColumnLogicalType(&res, mapping.IdxT(i))
				cols[i].typ = mapping.ColumnType(&res, mapping.IdxT(i))
				if cols[i].typ == duckdb.TYPE_DECIMAL {
					cols[i].internal = mapping.DecimalInternalType(lt)
					cols[i].scale = mapping.DecimalScale(lt)
				}
				mapping.DestroyLogicalType(&lt)
			}
			out := make([]any, n)
			first := true
			for {
				chunk := mapping.FetchChunk(res)
				if chunk.Ptr == nil {
					return nil
				}
				if first {
					markFirst()
					first = false
				}
				size := int(mapping.DataChunkGetSize(chunk))
				if size == 0 {
					mapping.DestroyDataChunk(&chunk)
					return nil
				}
				s.Rows += uint64(size)
				for ci, col := range cols {
					vec := mapping.DataChunkGetVector(chunk, mapping.IdxT(ci))
					readVector(&s, col, mapping.VectorGetData(vec), mapping.VectorGetValidity(vec), size)
				}
				if bulk {
					// The row-major []any a bulk copy takes, built from the
					// chunk's columns: the cost a raw reader still pays.
					vecs := make([]unsafe.Pointer, n)
					masks := make([]unsafe.Pointer, n)
					for ci := range cols {
						vec := mapping.DataChunkGetVector(chunk, mapping.IdxT(ci))
						vecs[ci], masks[ci] = mapping.VectorGetData(vec), mapping.VectorGetValidity(vec)
					}
					for r := 0; r < size; r++ {
						for ci, col := range cols {
							out[ci] = boxed(col, vecs[ci], masks[ci], r)
						}
						sink(out)
					}
				}
				mapping.DestroyDataChunk(&chunk)
			}
		})
	})
	return s, err
}

func valid(mask unsafe.Pointer, r int) bool {
	if mask == nil {
		return true
	}
	return *(*uint64)(unsafe.Add(mask, (r/64)*8))&(1<<(r%64)) != 0
}

// str reads a duckdb_string_t in place: 4-byte length, then 12 bytes inline
// or a pointer at offset 8.
func str(data unsafe.Pointer, r int) string {
	p := unsafe.Add(data, r*16)
	n := *(*uint32)(p)
	if n <= 12 {
		return unsafe.String((*byte)(unsafe.Add(p, 4)), int(n))
	}
	return unsafe.String(*(**byte)(unsafe.Add(p, 8)), int(n))
}

func readVector(s *sum, col column, data, mask unsafe.Pointer, size int) {
	for r := 0; r < size; r++ {
		if !valid(mask, r) {
			s.Nulls++
			continue
		}
		switch col.typ {
		case duckdb.TYPE_VARCHAR, duckdb.TYPE_BLOB:
			s.Bytes += uint64(len(str(data, r)))
		case duckdb.TYPE_DOUBLE:
			s.Floats += math.Float64bits(*(*float64)(unsafe.Add(data, r*8)))
		case duckdb.TYPE_BIGINT:
			s.Ints += uint64(*(*int64)(unsafe.Add(data, r*8)))
		case duckdb.TYPE_INTEGER:
			s.Ints += uint64(int64(*(*int32)(unsafe.Add(data, r*4))))
		case duckdb.TYPE_SMALLINT:
			s.Ints += uint64(int64(*(*int16)(unsafe.Add(data, r*2))))
		case duckdb.TYPE_BOOLEAN:
			if *(*bool)(unsafe.Add(data, r)) {
				s.Bools++
			}
		case duckdb.TYPE_TIMESTAMP:
			s.Temporal += uint64(*(*int64)(unsafe.Add(data, r*8)))
		case duckdb.TYPE_DATE:
			s.Temporal += uint64(int64(*(*int32)(unsafe.Add(data, r*4))) * 86_400_000_000)
		case duckdb.TYPE_HUGEINT:
			s.Decimals += *(*uint64)(unsafe.Add(data, r*16)) // the lower half
		case duckdb.TYPE_DECIMAL:
			switch col.internal {
			case duckdb.TYPE_SMALLINT:
				s.Decimals += uint64(int64(*(*int16)(unsafe.Add(data, r*2))))
			case duckdb.TYPE_INTEGER:
				s.Decimals += uint64(int64(*(*int32)(unsafe.Add(data, r*4))))
			case duckdb.TYPE_BIGINT:
				s.Decimals += uint64(*(*int64)(unsafe.Add(data, r*8)))
			case duckdb.TYPE_HUGEINT:
				s.Decimals += *(*uint64)(unsafe.Add(data, r*16))
			}
		default:
			panic(fmt.Sprintf("raw reader: type %d", col.typ))
		}
	}
}

// boxed is one value as a go-mssqldb bulk copy takes it. Strings and blobs
// are copied out of DuckDB's memory, which is freed with the chunk.
func boxed(col column, data, mask unsafe.Pointer, r int) any {
	if !valid(mask, r) {
		return nil
	}
	switch col.typ {
	case duckdb.TYPE_VARCHAR:
		return strings.Clone(str(data, r))
	case duckdb.TYPE_BLOB:
		return []byte(str(data, r))
	case duckdb.TYPE_DOUBLE:
		return *(*float64)(unsafe.Add(data, r*8))
	case duckdb.TYPE_BIGINT:
		return *(*int64)(unsafe.Add(data, r*8))
	case duckdb.TYPE_INTEGER:
		return *(*int32)(unsafe.Add(data, r*4))
	case duckdb.TYPE_SMALLINT:
		return *(*int16)(unsafe.Add(data, r*2))
	case duckdb.TYPE_BOOLEAN:
		return *(*bool)(unsafe.Add(data, r))
	case duckdb.TYPE_TIMESTAMP:
		return time.UnixMicro(*(*int64)(unsafe.Add(data, r*8))).UTC()
	case duckdb.TYPE_DATE:
		return time.Unix(int64(*(*int32)(unsafe.Add(data, r*4)))*86400, 0).UTC()
	case duckdb.TYPE_HUGEINT:
		lo, hi := *(*uint64)(unsafe.Add(data, r*16)), *(*int64)(unsafe.Add(data, r*16+8))
		return hugeString(lo, hi, 0)
	case duckdb.TYPE_DECIMAL:
		switch col.internal {
		case duckdb.TYPE_SMALLINT:
			return decString(int64(*(*int16)(unsafe.Add(data, r*2))), col.scale)
		case duckdb.TYPE_INTEGER:
			return decString(int64(*(*int32)(unsafe.Add(data, r*4))), col.scale)
		case duckdb.TYPE_BIGINT:
			return decString(*(*int64)(unsafe.Add(data, r*8)), col.scale)
		default:
			lo, hi := *(*uint64)(unsafe.Add(data, r*16)), *(*int64)(unsafe.Add(data, r*16+8))
			return hugeString(lo, hi, col.scale)
		}
	}
	return nil
}

// decString writes an unscaled int64 with scale digits after the point.
func decString(v int64, scale uint8) string {
	neg := v < 0
	u := uint64(v)
	if neg {
		u = -u
	}
	t := strconv.FormatUint(u, 10)
	if scale > 0 {
		for len(t) <= int(scale) {
			t = "0" + t
		}
		t = t[:len(t)-int(scale)] + "." + t[len(t)-int(scale):]
	}
	if neg {
		t = "-" + t
	}
	return t
}

func hugeString(lo uint64, hi int64, scale uint8) string {
	if (hi == 0 && lo>>63 == 0) || (hi == -1 && lo>>63 == 1) {
		return decString(int64(lo), scale)
	}
	b := new(big.Int).SetInt64(hi)
	b.Lsh(b, 64)
	b.Add(b, new(big.Int).SetUint64(lo))
	t := b.String()
	if scale == 0 {
		return t
	}
	return t[:len(t)-int(scale)] + "." + t[len(t)-int(scale):]
}

func printTypes(ctx context.Context, db *sql.DB) {
	rows, err := db.QueryContext(ctx, "SELECT * EXCLUDE (id) FROM extract WHERE v0 IS NOT NULL AND d0 IS NOT NULL AND d2 IS NOT NULL AND h0 IS NOT NULL AND t0 IS NOT NULL AND dt0 IS NOT NULL AND bl0 IS NOT NULL LIMIT 1")
	check(err)
	defer rows.Close()
	cols, _ := rows.ColumnTypes()
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	rows.Next()
	check(rows.Scan(ptrs...))
	for i, c := range cols {
		fmt.Printf("%-4s %-15s scan type %-14v value %T %v\n", c.Name(), c.DatabaseTypeName(), c.ScanType(), vals[i], vals[i])
	}
	printArrowTypes(ctx, db)
}

func rssMiB(field string) float64 {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, field+":") {
			var kb float64
			fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(line, field+":")), "%f", &kb)
			return kb / 1024
		}
	}
	return 0
}

func loadavg() string {
	b, _ := os.ReadFile("/proc/loadavg")
	f := strings.Fields(string(b))
	if len(f) < 3 {
		return ""
	}
	return strings.Join(f[:3], " ")
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
