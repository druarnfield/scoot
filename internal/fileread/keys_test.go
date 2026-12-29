package fileread_test

// The conversion's keys through a CSV read (#399): a column's own keys and
// the block's reach the conversion, a NULL in a column that takes none is
// named by its record, and what does not fit is reported for each column
// across the whole file set.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
)

func TestAColumnIsReadByItsOwnKeysAndTheBlocks(t *testing.T) {
	db := duckDB(t)
	file := dataFile(t, "sales.csv", "id,net,share,sold_on,paid,worked,closed_at\n"+
		"0f8fad5b-d9cb-469f-a165-70867728950e,\"(£1.204,50)\",15%,3/4/2026,ja,36:30,2026-04-03 17:00:00\n"+
		"0F8FAD5B-D9CB-469F-A165-70867728950F,\"12,5\",0.5,27/12/2026,NEIN,0:45,n/a\n"+
		"-,-,-,-,-,-,-\n")
	cols := columns("id uniqueidentifier", "net decimal(18,2)", "share decimal(9,4)", "sold_on date", "paid bit", "worked decimal(9,2)", "closed_at datetime2(0)")
	cols[1].Keys = fileread.Keys{Symbols: []string{"£"}}
	cols[2].Keys = fileread.Keys{Percent: true, DecimalMark: ".", ThousandsMark: ","}
	cols[4].Keys = fileread.Keys{Yes: []string{"ja"}, No: []string{"nein"}}
	cols[5].Keys = fileread.Keys{Duration: "hours"}
	rows, err := fileread.Read{
		Format: "csv", Files: []fileread.DataFile{file}, Columns: cols,
		Block: fileread.Block{DecimalMark: ",", ThousandsMark: ".", Negative: []string{"brackets"}, Formats: []string{"d/M/yyyy"}, NullWords: []string{"-", "N/A"}},
	}.Into(context.Background(), db, "sales")
	if err != nil || rows != 3 {
		t.Fatalf("read %d rows, %v", rows, err)
	}
	same(t, staged(t, db, "sales"), []string{
		"id UUID, net DECIMAL(18,2), share DECIMAL(9,4), sold_on DATE, paid BOOLEAN, worked DECIMAL(9,2), closed_at TIMESTAMP",
		"0f8fad5b-d9cb-469f-a165-70867728950e | -1204.50 | 0.1500 | 2026-04-03 | true | 36.50 | 2026-04-03 17:00:00",
		"0f8fad5b-d9cb-469f-a165-70867728950f | 12.50 | 0.5000 | 2026-12-27 | false | 0.75 | NULL",
		"NULL | NULL | NULL | NULL | NULL | NULL | NULL",
	})
}

func TestADeclarationTheConversionRefusesFailsTheReadByItsColumn(t *testing.T) {
	cols := columns("net decimal(18,2)")
	cols[0].Keys = fileread.Keys{ThousandsMark: "."}
	_, err := fileread.Read{Format: "csv", Files: []fileread.DataFile{dataFile(t, "sales.csv", "net\n1\n")}, Columns: cols}.Into(context.Background(), duckDB(t), "sales")
	if want := `column net: thousands_mark: "." is the decimal mark too`; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v, want an error that says %s", err, want)
	}
}

// The checks before writing follow the conversion: a NULL where the column
// is declared nullable: false is named by its record, with every other value
// that does not fit.
func TestANULLInAColumnThatIsNotNullableFailsTheReadNamingItsRecord(t *testing.T) {
	db := duckDB(t)
	file := dataFile(t, "orders.csv", "order_no,units,net\nA1,5,1.50\nA2,,\nA3,n/a,\"\"\n,7,x\n")
	_, err := fileread.Read{
		Format: "csv", Files: []fileread.DataFile{file}, Columns: columns("order_no nvarchar(5)!", "units int!", "net decimal(9,2)!"),
		Block: fileread.Block{NullWords: []string{"n/a"}},
	}.Into(context.Background(), db, "orders")
	var misfit *fileread.MisfitError
	if !errors.As(err, &misfit) || misfit.Values != 6 {
		t.Fatalf("got %v, want the 6 values that do not fit", err)
	}
	for _, want := range []string{
		"order_no: 1 value does not fit nvarchar(5). orders.csv, record 4: there is no value, and the column is declared nullable: false.",
		`units: 2 values do not fit int. orders.csv, record 2: there is no value, and the column is declared nullable: false. orders.csv, record 3: "n/a" is a null word, and the column is declared nullable: false.`,
		`net: 3 values do not fit decimal(9,2). orders.csv, record 2: there is no value, and the column is declared nullable: false. orders.csv, record 3: "" holds no value, and the column is declared nullable: false. orders.csv, record 4: "x" is not a number`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error lacks\n  %s\nit is\n  %v", want, err)
		}
	}
	if tableExists(t, db, "orders") {
		t.Error("the extract table was left")
	}
}

// A file set read one data file at a time still reports each column once,
// with its count over the whole set and its first five in the order of the
// files.
func TestTheMisfitsOfReadsThatFollowEachOtherAreReportedColumnByColumn(t *testing.T) {
	db := duckDB(t)
	read := func(name, content string) *fileread.MisfitError {
		t.Helper()
		_, err := fileread.Read{Format: "csv", Files: []fileread.DataFile{dataFile(t, name, content)}, Columns: columns("units int", "net decimal(9,2)", "sold_on date")}.
			Into(context.Background(), db, "orders")
		var misfit *fileread.MisfitError
		if !errors.As(err, &misfit) {
			t.Fatalf("reading %s: got %v, want the values that do not fit", name, err)
		}
		return misfit
	}
	whole := read("2026/orders-10.csv", "units,net,sold_on\n1,\"1,5\",2026-10-01\na,2,2026-10-02\nb,3,2026-10-03\nc,4,2026-10-04\n")
	whole.Add(read("2026/orders-11.csv", "units,net,sold_on\nd,1,1/11/2026\ne,2,2026-11-02\nf,3,2026-11-03\ng,4,2026-11-04\n"))
	whole.Add(read("2026/orders-12.csv", "units,net,sold_on\nh,1,2026-12-01\n"))
	if whole.Values != 10 || whole.Files != 3 {
		t.Fatalf("%d values of %d files", whole.Values, whole.Files)
	}
	want := "10 values of the 3 data files read do not fit the types their columns declare. " +
		`units: 8 values do not fit int. 2026/orders-10.csv, record 2: "a" is not a number written as digits, with a sign before them, one point and an exponent at most. ` +
		`2026/orders-10.csv, record 3: "b" is not a number written as digits, with a sign before them, one point and an exponent at most. ` +
		`2026/orders-10.csv, record 4: "c" is not a number written as digits, with a sign before them, one point and an exponent at most. ` +
		`2026/orders-11.csv, record 1: "d" is not a number written as digits, with a sign before them, one point and an exponent at most. ` +
		`2026/orders-11.csv, record 2: "e" is not a number written as digits, with a sign before them, one point and an exponent at most. And 3 more. ` +
		`net: 1 value does not fit decimal(9,2). 2026/orders-10.csv, record 1: "1,5" is not a number written as digits, with a sign before them, one point and an exponent at most; declare decimal_mark: ",". ` +
		`sold_on: 1 value does not fit date. 2026/orders-11.csv, record 1: "1/11/2026" is not ISO text, as 2026-12-27, 2026-12-27 14:05:00 and 14:05 are; declare formats: ["d/M/yyyy"] or formats: ["M/d/yyyy"].`
	if got := whole.Error(); got != want {
		t.Errorf("the report is\n%s\nwant\n%s", got, want)
	}
}
