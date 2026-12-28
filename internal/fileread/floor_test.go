package fileread_test

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// csvFloorColumns are the 20 columns of the CSV read floor's file: each as a
// pipeline declares it, and the type DuckDB's own read is told.
var csvFloorColumns = []struct{ name, declared, duck string }{
	{"id", "bigint", "BIGINT"}, {"customer", "int", "INTEGER"}, {"store", "smallint", "SMALLINT"}, {"lines", "tinyint", "UTINYINT"},
	{"amount", "decimal(12,2)", "DECIMAL(12,2)"}, {"tax", "decimal(12,2)", "DECIMAL(12,2)"}, {"rate", "decimal(9,4)", "DECIMAL(9,4)"}, {"total", "decimal(28,6)", "DECIMAL(28,6)"},
	{"weight", "float", "DOUBLE"}, {"score", "real", "FLOAT"},
	{"ordered", "date", "DATE"}, {"shipped", "date", "DATE"}, {"placed", "datetime2(6)", "TIMESTAMP"}, {"changed", "datetime2(3)", "TIMESTAMP"},
	{"paid", "bit", "BOOLEAN"}, {"gift", "bit", "BOOLEAN"},
	{"code", "varchar(12)", "VARCHAR"}, {"city", "nvarchar(40)", "VARCHAR"}, {"note", "nvarchar(100)", "VARCHAR"}, {"reference", "char(16)", "VARCHAR"},
}

// writeCSVFloorFile writes the floor's file of so many rows: made-up orders,
// the same bytes every time, comma-separated with a header. One city in seven
// is quoted for the delimiter in it, one holds letters outside ASCII, and one
// note in three is empty.
func writeCSVFloorFile(t *testing.T, path string, rows int) int64 {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := bufio.NewWriterSize(f, 1<<20)
	names := make([]string, len(csvFloorColumns))
	for i, c := range csvFloorColumns {
		names[i] = c.name
	}
	fmt.Fprintln(w, strings.Join(names, ","))
	cities := []string{"Aldermoor", "Brackwater", "Coldharbour", "Dunmere", "Eastfell", `"Fen, Upper"`, "Zürichberg"}
	words := []string{"true", "false", "yes", "no"}
	day := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range rows {
		ordered := day.AddDate(0, 0, i%2000)
		placed := ordered.Add(time.Duration(i%86400)*time.Second + time.Duration(i%1000000)*time.Microsecond)
		note := ""
		if i%3 != 0 {
			note = "a note of order " + strconv.Itoa(i) + " with some words in it"
		}
		fmt.Fprintf(w, "%d,%d,%d,%d,%d.%02d,%d.%02d,0.%04d,%d.%06d,%g,%g,%s,%s,%s,%s,%s,%d,C%09d,%s,%s,REF%013d\n",
			i+1, i%500000, i%3000, i%200, i%100000, i%100, i%9000, i%100, i%10000, int64(i)*1000003, i%1000000,
			float64(i)*1.25, float64(i%1000)/8,
			ordered.Format("2006-01-02"), ordered.AddDate(0, 0, 3).Format("2006-01-02"),
			placed.Format("2006-01-02 15:04:05.000000"), placed.Format("2006-01-02T15:04:05.000"),
			words[i%4], i%2, i%1000000, cities[i%len(cities)], note, i)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}

// The CSV read floor (file sources spec #394, section 26): a generated file
// of 3,000,000 rows by 20 columns, read by scoot as an extract reads one data
// file, every field as text and then the conversion into the extract table,
// and by DuckDB's own read_csv with the types declared and nothing sniffed,
// into a table. The two are timed turn about and repeated, each in a DuckDB of
// its own, and must land the same values. The figure is the middle one of the
// rounds' ratios, scoot's time over DuckDB's, and may be at most 2.5
// (docs/maintainers/benchmarks.md has what it was set from).
//
// It is Read.Into that is timed, which for one data file and no name part is
// what writes the extract table. What an extract does around it (listing the
// file, hashing it, moving the rows of a file set) is not the reader's and is
// left out.
//
// It is a measurement, so it runs only when asked, with the file's rows in
// SCOOT_CSV_FLOOR_ROWS: 3,000,000 is the spec's size. `make
// test-csv-read-floor` runs it, and the workflow "CSV read floor" runs that on
// a GitHub runner, started by hand. A development machine's figure is not the
// floor's.
func TestCSVReadFloor(t *testing.T) {
	asked := os.Getenv("SCOOT_CSV_FLOOR_ROWS")
	if asked == "" {
		t.Skip("a measurement: set SCOOT_CSV_FLOOR_ROWS to the file's rows, 3000000 for the spec's size")
	}
	rows, err := strconv.Atoi(asked)
	if err != nil || rows <= 0 {
		t.Fatalf("SCOOT_CSV_FLOOR_ROWS is %q, not a number of rows", asked)
	}
	const rounds, floor = 5, 2.5
	ctx := context.Background()

	path := filepath.Join(t.TempDir(), "orders.csv")
	size := writeCSVFloorFile(t, path, rows)

	columns := make([]fileread.Column, len(csvFloorColumns))
	typed := make([]string, len(csvFloorColumns))
	for i, c := range csvFloorColumns {
		columns[i] = fileread.Column{Name: c.name, Type: c.declared, Nullable: true}
		typed[i] = fmt.Sprintf("%s: %s", sqltext.String(c.name), sqltext.String(c.duck))
	}
	statement := fmt.Sprintf("CREATE TABLE landed AS SELECT * FROM read_csv(%s, auto_detect = false, header = true, delim = ',', quote = '\"', escape = '\"', columns = {%s})",
		sqltext.String(path), strings.Join(typed, ", "))

	// timed reads the file into the table landed of a new DuckDB, and returns
	// how long that took and a digest of what landed.
	timed := func(side string, read func(*duck.DB) error) (time.Duration, string) {
		db, err := duck.Open(ctx, duck.Options{TempDir: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		started := time.Now()
		if err := read(db); err != nil {
			t.Fatalf("%s: %v", side, err)
		}
		took := time.Since(started)
		var landed int
		var digest string
		if err := db.QueryRowContext(ctx, "SELECT count(*), CAST(sum(CAST(hash(l) % 1000000007 AS HUGEINT) * (rowid % 1000003 + 1)) AS VARCHAR) FROM landed l").Scan(&landed, &digest); err != nil {
			t.Fatalf("%s: what landed: %v", side, err)
		}
		if landed != rows {
			t.Fatalf("%s landed %d rows, want %d", side, landed, rows)
		}
		return took, digest
	}
	byDuckDB := func(db *duck.DB) error {
		_, err := db.ExecContext(ctx, statement)
		return err
	}
	byScoot := func(db *duck.DB) error {
		_, err := fileread.Read{Format: fileread.CSV, Columns: columns,
			Files: []fileread.DataFile{{Name: "orders.csv", Path: path, Size: size}}}.Into(ctx, db, "landed")
		return err
	}

	var duckdb, scoot []time.Duration
	var ratios []float64
	// SPIKE (#433): in each round scoot reads the file again with candidate
	// A and with candidate B, and what each lands is checked as the first
	// read's is.
	var measured tablefunc.Measured
	byWrite := func(write int) func(db *duck.DB) error {
		return func(db *duck.DB) error {
			defer tablefunc.SetWrite(tablefunc.SetWrite(tablefunc.Writes[write]))
			taken, started := tablefunc.Took(), time.Now()
			err := byScoot(db)
			measured.Add(write, time.Since(started), tablefunc.Took().Since(taken))
			return err
		}
	}
	byToday := byWrite(0)
	for round := range rounds {
		var typedTook, scootTook time.Duration
		var typedDigest, scootDigest string
		// Who goes first changes from round to round.
		if round%2 == 0 {
			typedTook, typedDigest = timed("DuckDB's read", byDuckDB)
			scootTook, scootDigest = timed("scoot's read", byToday)
		} else {
			scootTook, scootDigest = timed("scoot's read", byToday)
			typedTook, typedDigest = timed("DuckDB's read", byDuckDB)
		}
		if scootDigest != typedDigest {
			t.Fatalf("round %d: scoot and DuckDB landed different values", round+1)
		}
		for write := 1; write < len(tablefunc.Writes); write++ {
			if _, digest := timed("scoot's read by the "+tablefunc.Writes[write]+" write", byWrite(write)); digest != typedDigest {
				t.Fatalf("round %d: the %s write and DuckDB landed different values", round+1, tablefunc.Writes[write])
			}
		}
		duckdb, scoot = append(duckdb, typedTook), append(scoot, scootTook)
		ratios = append(ratios, float64(scootTook)/float64(typedTook))
	}

	middle := func(times []time.Duration) time.Duration {
		sorted := slices.Clone(times)
		slices.Sort(sorted)
		return sorted[len(sorted)/2].Round(time.Millisecond)
	}
	t.Logf("DuckDB %v, scoot %v", duckdb, scoot)
	slices.Sort(ratios)
	ratio, within := ratios[len(ratios)/2], "yes"
	if ratio > floor {
		within = "**no**"
	}
	report := fmt.Sprintf("## CSV read floor\n\nThe file read %d times by each side, turn about, on %d cores. The figure is the middle one of the rounds' ratios, scoot's time over DuckDB's. The floor is %.2f.\n\n"+
		"| rows | columns | file | DuckDB's typed read, middle | scoot, middle | ratio, middle (least to most) | within the floor |\n|---|---|---|---|---|---|---|\n"+
		"| %d | %d | %d MiB | %v | %v | %.2f (%.2f to %.2f) | %s |\n",
		rounds, runtime.GOMAXPROCS(0), floor, rows, len(columns), size>>20, middle(duckdb), middle(scoot), ratio, ratios[0], ratios[len(ratios)-1], within)
	report += fmt.Sprintf("\n## The three writes, on a CSV read\n\nOver DuckDB's typed read, middle over middle: today's write %.2f, candidate A %.2f, candidate B %.2f. The write and the waits are summed over the rounds.\n\n| %s |\n|%s|\n%s",
		float64(measured.Middle(0))/float64(middle(duckdb)), float64(measured.Middle(1))/float64(middle(duckdb)), float64(measured.Middle(2))/float64(middle(duckdb)),
		"read | "+tablefunc.MeasuredHead, "---|"+tablefunc.MeasuredRule, measured.Rows("CSV"))
	t.Log("\n" + report)
	if summary := os.Getenv("GITHUB_STEP_SUMMARY"); summary != "" {
		if err := os.WriteFile(summary, []byte(report), 0o644); err != nil {
			t.Errorf("write the job's summary: %v", err)
		}
	}
	if ratio > floor {
		t.Errorf("scoot's read takes %.2f times DuckDB's typed read, over the floor of %.2f", ratio, floor)
	}
}
