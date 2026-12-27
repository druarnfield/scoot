package fileread_test

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"runtime/pprof"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/fileread"
)

// A scratch measurement of #432, on its branch only until it is measured.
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

func TestScratchMeasure(t *testing.T) {
	rows, _ := strconv.Atoi(os.Getenv("SCOOT_SCRATCH_ROWS"))
	if rows == 0 {
		t.Skip("scratch")
	}
	path := scratchFile(t, rows)
	info, _ := os.Stat(path)
	ctx := context.Background()
	columns := make([]fileread.Column, len(scratchColumns))
	typed := make([]string, len(scratchColumns))
	for i, c := range scratchColumns {
		columns[i] = fileread.Column{Name: c.name, Type: c.typ, Nullable: true}
		typed[i] = fmt.Sprintf("'%s': '%s'", c.name, c.duck)
	}
	rounds, _ := strconv.Atoi(os.Getenv("SCOOT_SCRATCH_ROUNDS"))
	for round := range max(rounds, 1) {
		db, err := duck.Open(ctx, duck.Options{})
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		if _, err := db.ExecContext(ctx, fmt.Sprintf("CREATE TABLE typed AS SELECT * FROM read_csv('%s', auto_detect = false, header = true, delim = ',', quote = '\"', escape = '\"', columns = {%s})", path, strings.Join(typed, ", "))); err != nil {
			t.Fatal(err)
		}
		duckTook := time.Since(start)
		if _, err := db.ExecContext(ctx, "DROP TABLE typed"); err != nil {
			t.Fatal(err)
		}
		if set := os.Getenv("SCOOT_SCRATCH_SET"); set != "" {
			if _, err := db.ExecContext(ctx, set); err != nil {
				t.Fatal(err)
			}
		}
		if prof := os.Getenv("SCOOT_SCRATCH_PROFILE"); prof != "" && round == 0 {
			f, _ := os.Create(prof)
			_ = pprof.StartCPUProfile(f)
			defer pprof.StopCPUProfile()
		}
		start = time.Now()
		n, err := fileread.Read{Format: fileread.CSV, Columns: columns, Files: []fileread.DataFile{{Name: "orders.csv", Path: path, Size: info.Size()}}}.Into(ctx, db, "extract")
		if err != nil {
			t.Fatal(err)
		}
		took := time.Since(start)
		if round == 0 {
			pprof.StopCPUProfile()
		}
		var sum string
		if err := db.QueryRowContext(ctx, "SELECT CAST(sum(CAST(hash(CAST(e AS VARCHAR)) % 1000000007 AS HUGEINT) * (rowid % 1000003 + 1)) AS VARCHAR) FROM extract e").Scan(&sum); err != nil {
			t.Fatal(err)
		}
		load, _ := os.ReadFile("/proc/loadavg")
		t.Logf("round %d: %d rows, %d MiB: %s read %.2fs, duckdb typed %.2fs, ratio %.2f, sum %s (load %s)", round, n, info.Size()>>20, os.Getenv("SCOOT_SCRATCH_LABEL"), took.Seconds(), duckTook.Seconds(), took.Seconds()/duckTook.Seconds(), sum, strings.Fields(string(load))[0])
		db.Close()
	}
}
