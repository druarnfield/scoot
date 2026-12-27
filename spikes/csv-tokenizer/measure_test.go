package csvtokenizer

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/duckdb/duckdb-go/v2"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// The measurement of the ticket, on the file #430 measured: the same
// generator, and so the same bytes. It runs only when asked:
//
//	SCOOT_SCRATCH_DIR=<a folder outside the repo> SCOOT_SCRATCH_ROWS=3000000 SCOOT_SCRATCH_ROUNDS=3 \
//	  go test -run TestMeasure -v -timeout 30m ./spikes/csv-tokenizer
//
// SCOOT_SCRATCH_PROFILE, SCOOT_SCRATCH_PROFILE_HANDBACK and
// SCOOT_SCRATCH_PROFILE_UNORDERED name files for a CPU profile of the first
// round's spike read, of its hand-back alone and of its read in no order;
// SCOOT_SCRATCH_PROFILE_DIRECT of its read with chunks written directly.
// SCOOT_SCRATCH_LANDINGS=1 adds the trial of other hand-backs,
// SCOOT_SCRATCH_RANGE gives the bytes of a range, and SCOOT_SCRATCH_SET a
// statement every round's DuckDB runs first, such as "SET threads = 4".

var scratchColumns = []struct{ name, typ, duck string }{
	{"id", "bigint", "BIGINT"}, {"customer", "int", "INTEGER"}, {"store", "smallint", "SMALLINT"}, {"lines", "tinyint", "UTINYINT"},
	{"amount", "decimal(12,2)", "DECIMAL(12,2)"}, {"tax", "decimal(12,2)", "DECIMAL(12,2)"}, {"rate", "decimal(9,4)", "DECIMAL(9,4)"}, {"total", "decimal(28,6)", "DECIMAL(28,6)"},
	{"weight", "float", "DOUBLE"}, {"score", "real", "FLOAT"},
	{"ordered", "date", "DATE"}, {"shipped", "date", "DATE"}, {"placed", "datetime2(6)", "TIMESTAMP"}, {"changed", "datetime2(3)", "TIMESTAMP"},
	{"paid", "bit", "BOOLEAN"}, {"gift", "bit", "BOOLEAN"},
	{"code", "varchar(12)", "VARCHAR"}, {"city", "nvarchar(40)", "VARCHAR"}, {"note", "nvarchar(100)", "VARCHAR"}, {"reference", "char(16)", "VARCHAR"},
}

func scratchFile(t *testing.T, rows int) string {
	path := fmt.Sprintf("%s/orders_%d.csv", os.Getenv("SCOOT_SCRATCH_DIR"), rows)
	if _, err := os.Stat(path); err == nil {
		return path
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := bufio.NewWriterSize(f, 1<<20)
	names := make([]string, len(scratchColumns))
	for i, c := range scratchColumns {
		names[i] = c.name
	}
	fmt.Fprintln(w, strings.Join(names, ","))
	cities := []string{"Aldermoor", "Brackwater", "Coldharbour", "Dunmere", "Eastfell", "\"Fen, Upper\"", "Zürichberg"}
	day := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range rows {
		d := day.AddDate(0, 0, i%2000)
		s := d.Add(time.Duration(i%86400) * time.Second).Add(time.Duration(i%1000000) * time.Microsecond)
		note := ""
		if i%3 != 0 {
			note = "a note of order " + strconv.Itoa(i) + " with some words in it"
		}
		fmt.Fprintf(w, "%d,%d,%d,%d,%d.%02d,%d.%02d,0.%04d,%d.%06d,%g,%g,%s,%s,%s,%s,%s,%d,C%09d,%s,%s,REF%013d\n",
			i+1, i%500000, i%3000, i%200, i%100000, i%100, i%9000, i%100, i%10000, int64(i)*1000003, i%1000000,
			float64(i)*1.25, float64(i%1000)/8,
			d.Format("2006-01-02"), d.AddDate(0, 0, 3).Format("2006-01-02"), s.Format("2006-01-02 15:04:05.000000"), s.Format("2006-01-02T15:04:05.000"),
			[]string{"true", "false", "yes", "no"}[i%4], i%2, i%1000000, cities[i%len(cities)], note, i)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return path
}

// load is the machine's load average over the last minute.
func load() string {
	text, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return "?"
	}
	return strings.Fields(string(text))[0]
}

// The checksum #430 took: every row's content and its place.
const placedSum = "SELECT CAST(sum(CAST(hash(CAST(e AS VARCHAR)) %% 1000000007 AS HUGEINT) * (rowid %% 1000003 + 1)) AS VARCHAR) FROM %s e"

// And one of the content alone, whatever order the rows are in.
const contentSum = "SELECT CAST(sum(CAST(hash(CAST(e AS VARCHAR)) %% 1000000007 AS HUGEINT)) AS VARCHAR) FROM %s e"

func sumOf(t *testing.T, db *duck.DB, query, table string) string {
	t.Helper()
	var sum string
	if err := db.QueryRowContext(context.Background(), fmt.Sprintf(query, table)).Scan(&sum); err != nil {
		t.Fatal(err)
	}
	return sum
}

func exec(t *testing.T, db *duck.DB, statement string) {
	t.Helper()
	if _, err := db.ExecContext(context.Background(), statement); err != nil {
		t.Fatal(err)
	}
}

func TestMeasure(t *testing.T) {
	rows, _ := strconv.Atoi(os.Getenv("SCOOT_SCRATCH_ROWS"))
	if rows == 0 {
		t.Skip("a measurement, run when asked for")
	}
	path := scratchFile(t, rows)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	columns := make([]fileread.Column, len(scratchColumns))
	typed := make([]string, len(scratchColumns))
	for i, c := range scratchColumns {
		columns[i] = fileread.Column{Name: c.name, Type: c.typ, Nullable: true}
		typed[i] = fmt.Sprintf("'%s': '%s'", c.name, c.duck)
	}
	file := fileread.DataFile{Name: "orders.csv", Path: path, Size: info.Size()}
	size, _ := strconv.Atoi(os.Getenv("SCOOT_SCRATCH_RANGE"))
	rounds, _ := strconv.Atoi(os.Getenv("SCOOT_SCRATCH_ROUNDS"))
	t.Logf("%d rows, %d MiB, %d cores", rows, info.Size()>>20, numCPU())

	for round := range max(rounds, 1) {
		db, err := duck.Open(ctx, duck.Options{})
		if err != nil {
			t.Fatal(err)
		}

		// A setting of DuckDB's for the whole round: "SET threads = 4".
		if set := os.Getenv("SCOOT_SCRATCH_SET"); set != "" {
			exec(t, db, set)
		}

		// DuckDB's own typed read.
		at := load()
		start := time.Now()
		exec(t, db, fmt.Sprintf("CREATE TABLE typed AS SELECT * FROM read_csv('%s', auto_detect = false, header = true, delim = ',', quote = '\"', escape = '\"', columns = {%s})", path, strings.Join(typed, ", ")))
		duckTook := time.Since(start)
		exec(t, db, "DROP TABLE typed")
		t.Logf("round %d: duckdb typed %.2fs (load %s)", round, duckTook.Seconds(), at)

		// The read as #430 left it.
		at = load()
		start = time.Now()
		n, err := fileread.Read{Format: fileread.CSV, Columns: columns, Files: []fileread.DataFile{file}}.Into(ctx, db, "current")
		if err != nil {
			t.Fatal(err)
		}
		currentTook := time.Since(start)
		currentSum := sumOf(t, db, placedSum, "current")
		exec(t, db, "DROP TABLE current")
		t.Logf("round %d: current read %.2fs, ratio %.2f (load %s): %d rows, sum %s", round, currentTook.Seconds(), currentTook.Seconds()/duckTook.Seconds(), at, n, currentSum)

		// The spike.
		if prof := os.Getenv("SCOOT_SCRATCH_PROFILE"); prof != "" && round == 0 {
			f, err := os.Create(prof)
			if err != nil {
				t.Fatal(err)
			}
			_ = pprof.StartCPUProfile(f)
		}
		var finding time.Duration
		at = load()
		start = time.Now()
		n, err = Read{Columns: columns, File: file, Range: size, Took: func(d time.Duration) { finding = d }}.Into(ctx, db, "spike")
		if err != nil {
			t.Fatal(err)
		}
		spikeTook := time.Since(start)
		pprof.StopCPUProfile()
		spikeSum := sumOf(t, db, placedSum, "spike")
		spikeContent := sumOf(t, db, contentSum, "spike")
		exec(t, db, "DROP TABLE spike")
		t.Logf("round %d: spike read %.2fs, ratio %.2f (load %s): %d rows, sum %s; finding the ranges took %.3fs", round, spikeTook.Seconds(), spikeTook.Seconds()/duckTook.Seconds(), at, n, spikeSum, finding.Seconds())
		if spikeSum != currentSum {
			t.Errorf("round %d: the spike's table is not the current read's", round)
		}

		// The spike with nothing handed back: the tokenizer and the
		// conversion alone.
		var kept [][]*conversion.Column
		at = load()
		start = time.Now()
		if _, err = (Read{Columns: columns, File: file, Range: size, Keep: func(b [][]*conversion.Column) { kept = b }}).Into(ctx, db, "none"); err != nil {
			t.Fatal(err)
		}
		t.Logf("round %d: spike, tokenized and converted and not handed back %.2fs (load %s): %d batches", round, time.Since(start).Seconds(), at, len(kept))
		exec(t, db, "DROP TABLE none")

		// The hand-back alone: every batch converted first.
		var handing time.Time
		var batches int
		prof := os.Getenv("SCOOT_SCRATCH_PROFILE_HANDBACK")
		if _, err = (Read{Columns: columns, File: file, Range: size, Hold: func(started time.Time, n int) {
			if prof != "" && round == 0 {
				if f, err := os.Create(prof); err == nil {
					_ = pprof.StartCPUProfile(f)
				}
			}
			at = load()
			handing, batches = time.Now(), n
		}}).Into(ctx, db, "held"); err != nil {
			t.Fatal(err)
		}
		handTook := time.Since(handing)
		pprof.StopCPUProfile()
		heldSum := sumOf(t, db, placedSum, "held")
		exec(t, db, "DROP TABLE held")
		t.Logf("round %d: hand-back alone %.2fs, ratio %.2f (load %s): %d batches, sum %s", round, handTook.Seconds(), handTook.Seconds()/duckTook.Seconds(), at, batches, heldSum)
		if heldSum != currentSum {
			t.Errorf("round %d: the held table is not the current read's", round)
		}

		// The whole read with DuckDB's chunks written by the goroutines
		// that convert, in the file's order.
		if prof := os.Getenv("SCOOT_SCRATCH_PROFILE_DIRECT"); prof != "" && round == 0 {
			if f, err := os.Create(prof); err == nil {
				_ = pprof.StartCPUProfile(f)
			}
		}
		at = load()
		start = time.Now()
		if _, err = (Read{Columns: columns, File: file, Range: size}).IntoDirect(ctx, db, "direct"); err != nil {
			t.Fatal(err)
		}
		directTook := time.Since(start)
		pprof.StopCPUProfile()
		directSum := sumOf(t, db, placedSum, "direct")
		exec(t, db, "DROP TABLE direct")
		t.Logf("round %d: spike read, chunks written directly %.2fs, ratio %.2f (load %s): sum %s", round, directTook.Seconds(), directTook.Seconds()/duckTook.Seconds(), at, directSum)
		if directSum != currentSum {
			t.Errorf("round %d: the direct table is not the current read's", round)
		}

		// The whole read by a table function on several threads, in no
		// order.
		exec(t, db, "SET preserve_insertion_order = false")
		if prof := os.Getenv("SCOOT_SCRATCH_PROFILE_UNORDERED"); prof != "" && round == 0 {
			if f, err := os.Create(prof); err == nil {
				_ = pprof.StartCPUProfile(f)
			}
		}
		at = load()
		start = time.Now()
		if _, err = (Read{Columns: columns, File: file, Range: size}).IntoUnordered(ctx, db, "unordered"); err != nil {
			t.Fatal(err)
		}
		unorderedTook := time.Since(start)
		pprof.StopCPUProfile()
		exec(t, db, "SET preserve_insertion_order = true")
		t.Logf("round %d: spike read in no order %.2fs, ratio %.2f (load %s): same rows as the spike's ordered table %v", round, unorderedTook.Seconds(), unorderedTook.Seconds()/duckTook.Seconds(), at,
			sumOf(t, db, contentSum, "unordered") == spikeContent)
		exec(t, db, "DROP TABLE unordered")

		if os.Getenv("SCOOT_SCRATCH_LANDINGS") != "" {
			landings(t, db, round, columns, kept, currentSum, duckTook)
		}
		db.Close()
	}
}

// landings lands the kept batches through a table function of the spike's
// own that DuckDB calls on 1, 4 and 16 threads, with DuckDB keeping the
// order of the rows and not.
func landings(t *testing.T, db *duck.DB, round int, columns []fileread.Column, kept [][]*conversion.Column, currentSum string, duckTook time.Duration) {
	content := ""
	for _, trial := range []struct {
		threads int
		ordered bool
	}{{1, true}, {4, true}, {16, true}, {4, false}, {16, false}} {
		exec(t, db, fmt.Sprintf("SET preserve_insertion_order = %v", trial.ordered))
		at := load()
		took := land(t, db, columns, kept, trial.threads)
		placed, sum := sumOf(t, db, placedSum, "landed"), sumOf(t, db, contentSum, "landed")
		if content == "" {
			content = sum
		}
		exec(t, db, "DROP TABLE landed")
		t.Logf("round %d: a table function on %d threads, order kept by DuckDB %v: %.2fs, ratio %.2f (load %s); rows in file order %v, same rows %v",
			round, trial.threads, trial.ordered, took.Seconds(), took.Seconds()/duckTook.Seconds(), at, placed == currentSum, sum == content)
	}
	exec(t, db, "SET preserve_insertion_order = true")
}

func numCPU() int {
	text, _ := os.ReadFile("/proc/cpuinfo")
	return strings.Count(string(text), "processor\t")
}

// landing is a table function of the spike's own that DuckDB may call on
// several threads: each call takes the next kept batch and writes it, with
// the calls the table function of ADR 0015 makes.
type landing struct {
	infos   []duckdb.ColumnInfo
	batches [][]*conversion.Column
	next    atomic.Int64
	threads int
}

func (l *landing) ColumnInfos() []duckdb.ColumnInfo     { return l.infos }
func (l *landing) Cardinality() *duckdb.CardinalityInfo { return nil }
func (l *landing) NewLocalState() any                   { return &struct{}{} }
func (l *landing) Init() duckdb.ParallelTableSourceInfo {
	return duckdb.ParallelTableSourceInfo{MaxThreads: l.threads}
}

func (l *landing) FillChunk(_ any, chunk duckdb.DataChunk) error {
	k := int(l.next.Add(1)) - 1
	if k >= len(l.batches) {
		return chunk.SetSize(0)
	}
	batch := l.batches[k]
	for col, c := range batch {
		if err := write(chunk, col, c, c.Len()); err != nil {
			return err
		}
	}
	return chunk.SetSize(batch[0].Len())
}

var landed atomic.Int64

// land lands the kept batches in a table named landed through a table
// function DuckDB may call on so many threads, and returns how long the
// statement took.
func land(t *testing.T, db *duck.DB, columns []fileread.Column, kept [][]*conversion.Column, threads int) time.Duration {
	t.Helper()
	ctx := context.Background()
	l := &landing{batches: kept, threads: threads}
	selected := make([]string, len(columns))
	for i, c := range columns {
		column, err := conversion.NewColumn(conversion.Spec{Type: c.Type})
		if err != nil {
			t.Fatal(err)
		}
		info, err := typeInfo(handed(c.Name, column))
		if err != nil {
			t.Fatal(err)
		}
		l.infos = append(l.infos, duckdb.ColumnInfo{Name: c.Name, T: info})
		declared, _ := definition.ParseWritableType(c.Type)
		name := sqltext.DuckName(c.Name)
		selected[i] = fmt.Sprintf("CAST(%s AS %s) AS %s", name, declared.DuckDB(), name)
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	name := fmt.Sprintf("spike_rows_%d", landed.Add(1))
	err = duckdb.RegisterTableUDF(conn, name, duckdb.ParallelChunkTableFunction{
		BindArguments: func(map[string]any, ...any) (duckdb.ParallelChunkTableSource, error) { return l, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := conn.ExecContext(ctx, fmt.Sprintf("CREATE TABLE landed AS SELECT %s FROM %s()", strings.Join(selected, ", "), name)); err != nil {
		t.Fatal(err)
	}
	return time.Since(start)
}

// TestMeasureUnordered times the read in no order alone, a few times over:
// SCOOT_SCRATCH_WORKERS gives the threads DuckDB may call the function on.
func TestMeasureUnordered(t *testing.T) {
	rows, _ := strconv.Atoi(os.Getenv("SCOOT_SCRATCH_ROWS"))
	if rows == 0 || os.Getenv("SCOOT_SCRATCH_UNORDERED") == "" {
		t.Skip("a measurement, run when asked for")
	}
	path := scratchFile(t, rows)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	columns := make([]fileread.Column, len(scratchColumns))
	for i, c := range scratchColumns {
		columns[i] = fileread.Column{Name: c.name, Type: c.typ, Nullable: true}
	}
	file := fileread.DataFile{Name: "orders.csv", Path: path, Size: info.Size()}
	size, _ := strconv.Atoi(os.Getenv("SCOOT_SCRATCH_RANGE"))
	workers, _ := strconv.Atoi(os.Getenv("SCOOT_SCRATCH_WORKERS"))
	rounds, _ := strconv.Atoi(os.Getenv("SCOOT_SCRATCH_ROUNDS"))
	db, err := duck.Open(ctx, duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec(t, db, "SET preserve_insertion_order = false")
	if set := os.Getenv("SCOOT_SCRATCH_SET"); set != "" {
		exec(t, db, set)
	}
	if prof := os.Getenv("SCOOT_SCRATCH_PROFILE_UNORDERED"); prof != "" {
		f, err := os.Create(prof)
		if err != nil {
			t.Fatal(err)
		}
		_ = pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}
	for round := range max(rounds, 1) {
		at := load()
		start := time.Now()
		n, err := Read{Columns: columns, File: file, Range: size, Workers: workers}.IntoUnordered(ctx, db, "unordered")
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("round %d: spike read in no order, %d workers: %.2fs (load %s): %d rows", round, workers, time.Since(start).Seconds(), at, n)
		exec(t, db, "DROP TABLE unordered")
	}
}
