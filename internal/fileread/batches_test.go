package fileread_test

// A CSV file's rows cross from DuckDB to the conversion and back in batches,
// and are converted on several cores (#430). Nothing an author can see
// changes: these hold the order of the rows, the record numbers and the
// report of what did not fit on files of many batches. The files are
// generated here.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/fileread"
)

// orders writes the records from first to last of a file of orders. Every
// value follows from the record's number n, so the table can be checked
// against n alone. badUnits and badDay name the records whose units and day
// do not fit.
func orders(first, last int, badUnits, badDay func(n int) bool) string {
	var b strings.Builder
	b.WriteString("n,units,net,weight,day,placed,paid,note\n")
	for n := first; n <= last; n++ {
		units := fmt.Sprint(n % 500)
		if badUnits != nil && badUnits(n) {
			units = fmt.Sprintf("u%d", n)
		}
		day := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, n%1000).Format("2006-01-02")
		if badDay != nil && badDay(n) {
			day = fmt.Sprintf("d%d", n)
		}
		note := ""
		if n%7 != 0 {
			note = fmt.Sprintf("\"note %d, of an order\"", n)
		}
		fmt.Fprintf(&b, "%d,%s,%d.%02d,%g,%s,2026-12-27 10:%02d:%02d.%03d,%s,%s\n",
			n, units, n/100, n%100, float64(n)/4, day, n%60, n/60%60, n%1000, []string{"no", "yes"}[n%2], note)
	}
	return b.String()
}

var orderColumns = columns("n int", "units smallint", "net decimal(12,2)", "weight float", "day date", "placed datetime2(3)", "paid bit", "note nvarchar(40)")

// wrongOrders counts the rows of a table of orders that are not what their
// place in the file set says, the first row being record 1.
const wrongOrders = `SELECT count(*) FROM (SELECT rowid + 1 AS r, * FROM %s) WHERE n IS DISTINCT FROM r
	OR units IS DISTINCT FROM r %% 500 OR net IS DISTINCT FROM CAST(r AS DECIMAL(12,2)) / 100 OR weight IS DISTINCT FROM r / 4.0
	OR day IS DISTINCT FROM DATE '2020-01-01' + CAST(r %% 1000 AS INTEGER)
	OR placed IS DISTINCT FROM TIMESTAMP '2026-12-27 10:00:00' + to_minutes(r %% 60) + to_seconds(r // 60 %% 60) + to_milliseconds(r %% 1000)
	OR paid IS DISTINCT FROM (r %% 2 = 1) OR note IS DISTINCT FROM CASE WHEN r %% 7 <> 0 THEN 'note ' || r || ', of an order' END`

func TestAFileSetOfManyBatchesLandsEveryRowInItsPlace(t *testing.T) {
	const firstFile, all = 150_000, 210_000
	db := duckDB(t)
	files := []fileread.DataFile{
		dataFile(t, "2026/orders-11.csv", orders(1, firstFile, nil, nil)),
		dataFile(t, "2026/orders-12.csv", orders(firstFile+1, all, nil, nil)),
	}
	var finished []string
	rows, err := fileread.Read{Format: "csv", Files: files, Columns: orderColumns,
		FileFinished: func(f fileread.Finished) { finished = append(finished, fmt.Sprintf("%s %d", f.File, f.Rows)) },
	}.Into(context.Background(), db, "orders")
	if err != nil || rows != all {
		t.Fatalf("read %d rows, %v; want %d", rows, err, all)
	}
	var count, wrong int
	if err := db.QueryRowContext(context.Background(), "SELECT count(*) FROM orders").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(context.Background(), fmt.Sprintf(wrongOrders, "orders")).Scan(&wrong); err != nil {
		t.Fatal(err)
	}
	if count != all || wrong != 0 {
		t.Errorf("the table holds %d rows, %d of them not what their place in the files says; want %d and none", count, wrong, all)
	}
	if got, want := strings.Join(finished, ", "), fmt.Sprintf("2026/orders-11.csv %d, 2026/orders-12.csv %d", firstFile, all-firstFile); got != want {
		t.Errorf("the files finished are %s, want %s", got, want)
	}
}

func TestWhatDoesNotFitInAFileOfManyBatchesIsCountedWholeAndItsFirstFiveAreTheFilesFirst(t *testing.T) {
	const firstFile, all = 200_000, 260_000
	db := duckDB(t)
	badUnits := func(n int) bool { return n%1000 == 0 }
	badDay := func(n int) bool { return n%1500 == 0 || n > firstFile && n%7 == 3 }
	files := []fileread.DataFile{
		dataFile(t, "2026/orders-11.csv", orders(1, firstFile, badUnits, badDay)),
		dataFile(t, "2026/orders-12.csv", orders(firstFile+1, all, badUnits, badDay)),
	}
	var finished int
	_, err := fileread.Read{Format: "csv", Files: files, Columns: orderColumns, FileFinished: func(fileread.Finished) { finished++ }}.Into(context.Background(), db, "orders")
	var misfit *fileread.MisfitError
	if !errors.As(err, &misfit) {
		t.Fatalf("got %v, want the values that do not fit", err)
	}
	days := 0
	for n := 1; n <= all; n++ {
		if badDay(n) {
			days++
		}
	}
	if want := int64(all/1000 + days); misfit.Values != want {
		t.Errorf("%d values did not fit, want %d", misfit.Values, want)
	}
	for _, want := range []string{
		"8,998 values of the 2 data files read do not fit the types their columns declare",
		`units: 260 values do not fit smallint. 2026/orders-11.csv, record 1000: "u1000" is not a number written as digits, with a sign before them, one point and an exponent at most; ` +
			`2026/orders-11.csv, record 2000: "u2000" is not a number written as digits, with a sign before them, one point and an exponent at most; ` +
			`2026/orders-11.csv, record 3000: "u3000" is not a number written as digits, with a sign before them, one point and an exponent at most; ` +
			`2026/orders-11.csv, record 4000: "u4000" is not a number written as digits, with a sign before them, one point and an exponent at most; ` +
			`2026/orders-11.csv, record 5000: "u5000" is not a number written as digits, with a sign before them, one point and an exponent at most; and 255 more.`,
		`day: 8738 values do not fit date. 2026/orders-11.csv, record 1500: "d1500" is not ISO text`,
		`; 2026/orders-11.csv, record 7500: "d7500" is not ISO text, as 2026-12-27, 2026-12-27 14:05:00 and 14:05 are; and 8733 more.`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error lacks\n  %s\nit is\n  %v", want, err)
		}
	}
	if tableExists(t, db, "orders") {
		t.Error("the extract table was left")
	}
	if finished != 2 {
		t.Errorf("%d files were read to their end, want both", finished)
	}

	// A later file's records are numbered from its own first.
	_, err = fileread.Read{Format: "csv", Files: files[1:], Columns: orderColumns}.Into(context.Background(), db, "orders")
	if want := `units: 60 values do not fit smallint. 2026/orders-12.csv, record 1000: "u201000" is not a number`; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v, want an error that says %s", err, want)
	}
}

func TestAFileIsReadTheSameWhenDuckDBHasOneThread(t *testing.T) {
	const all = 30_000
	db := duckDB(t)
	if _, err := db.ExecContext(context.Background(), "SET threads = 1"); err != nil {
		t.Fatal(err)
	}
	file := dataFile(t, "orders.csv", orders(1, all, nil, nil))
	rows, err := fileread.Read{Format: "csv", Files: []fileread.DataFile{file}, Columns: orderColumns}.Into(context.Background(), db, "orders")
	if err != nil || rows != all {
		t.Fatalf("read %d rows, %v; want %d", rows, err, all)
	}
	var wrong int
	if err := db.QueryRowContext(context.Background(), fmt.Sprintf(wrongOrders, "orders")).Scan(&wrong); err != nil {
		t.Fatal(err)
	}
	if wrong != 0 {
		t.Errorf("%d rows are not what their place in the file says", wrong)
	}
}

func TestAReadOfManyBatchesStopsPartWayWhenItsContextEnds(t *testing.T) {
	db := duckDB(t)
	file := dataFile(t, "orders.csv", orders(1, 400_000, nil, nil))
	ctx, cancel := context.WithCancelCause(context.Background())
	why := errors.New("the run was cancelled")
	stop := time.AfterFunc(30*time.Millisecond, func() { cancel(why) })
	defer stop.Stop()
	started := time.Now()
	_, err := fileread.Read{Format: "csv", Files: []fileread.DataFile{file}, Columns: orderColumns}.Into(ctx, db, "orders")
	if !errors.Is(err, why) {
		t.Errorf("got %v after %s, want the cancel's cause", err, time.Since(started))
	}
	if tableExists(t, db, "orders") {
		t.Error("the extract table was left")
	}
}
