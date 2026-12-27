package fileread_test

// A CSV data file read into an extract table (file sources spec #394,
// sections 7, 8 and 16): every field as text with DuckDB's sniffer off, each
// column found by its header's name, and every value converted by the one
// conversion. The files are generated here.

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/fileread"
)

func duckDB(t testing.TB) *duck.DB {
	t.Helper()
	db, err := duck.Open(context.Background(), duck.Options{TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// dataFile writes a data file and returns it as a file set holds one.
func dataFile(t testing.TB, name, content string) fileread.DataFile {
	t.Helper()
	path := filepath.Join(t.TempDir(), filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return fileread.DataFile{Name: name, Path: path, Size: int64(len(content))}
}

// columns reads a list of columns as "name type", a closing "!" for one that
// is not nullable.
func columns(listed ...string) []fileread.Column {
	var out []fileread.Column
	for _, c := range listed {
		name, typ, _ := strings.Cut(c, " ")
		out = append(out, fileread.Column{Name: name, Type: strings.TrimSuffix(typ, "!"), Nullable: !strings.HasSuffix(typ, "!")})
	}
	return out
}

// staged are the rows of a table in the order they were read, each column as
// DuckDB prints it and a NULL as NULL, with the column's DuckDB type first.
func staged(t testing.TB, db *duck.DB, table string) []string {
	t.Helper()
	ctx := context.Background()
	described, err := db.QueryContext(ctx, "SELECT column_name, data_type FROM information_schema.columns WHERE table_name = ? ORDER BY ordinal_position", table)
	if err != nil {
		t.Fatal(err)
	}
	defer described.Close()
	var columns, types []string
	for described.Next() {
		var name, typ string
		if err := described.Scan(&name, &typ); err != nil {
			t.Fatal(err)
		}
		columns, types = append(columns, name+" "+typ), append(types, typ)
	}
	out := []string{strings.Join(columns, ", ")}
	rows, err := db.QueryContext(ctx, "SELECT CAST(COLUMNS(*) AS VARCHAR) FROM "+table+" ORDER BY rowid")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		values, into := make([]sql.NullString, len(types)), make([]any, len(types))
		for i := range values {
			into[i] = &values[i]
		}
		if err := rows.Scan(into...); err != nil {
			t.Fatal(err)
		}
		shown := make([]string, len(values))
		for i, v := range values {
			switch {
			case !v.Valid:
				shown[i] = "NULL"
			case types[i] == "VARCHAR":
				shown[i] = `"` + v.String + `"`
			default:
				shown[i] = v.String
			}
		}
		out = append(out, strings.Join(shown, " | "))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func tableExists(t testing.TB, db *duck.DB, table string) bool {
	t.Helper()
	var n int
	if err := db.QueryRowContext(context.Background(), "SELECT count(*) FROM information_schema.tables WHERE table_name = ?", table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

func same(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the extract table holds\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestACSVFileIsReadIntoTheTypesItsColumnsDeclare(t *testing.T) {
	db := duckDB(t)
	file := dataFile(t, "orders.csv", ""+
		"order_no,units,net,paid,ordered_on,packed_at,closes,weight,ref\n"+
		"0010441,5,1204.50,yes,2026-12-20,2026-12-20 14:05:00,17:30,1.5E-3,12345678901234567890.25\n"+
		"0010442,-7,0.005,N,2026-12-21,2026-12-21T09:00:00.125Z,09:00:01,2,-1\n")
	var finished []fileread.Finished
	rows, err := fileread.Read{
		Format: "csv", Files: []fileread.DataFile{file},
		Columns: columns("order_no nvarchar(20)", "units int", "net decimal(18,2)", "paid bit", "ordered_on date",
			"packed_at datetime2(3)", "closes time(0)", "weight float", "ref decimal(38,2)"),
		FileFinished: func(f fileread.Finished) { finished = append(finished, f) },
	}.Into(context.Background(), db, "orders")
	if err != nil || rows != 2 {
		t.Fatalf("read %d rows, %v; want 2", rows, err)
	}
	same(t, staged(t, db, "orders"), []string{
		"order_no VARCHAR, units INTEGER, net DECIMAL(18,2), paid BOOLEAN, ordered_on DATE, packed_at TIMESTAMP, closes TIME, weight DOUBLE, ref DECIMAL(38,2)",
		`"0010441" | 5 | 1204.50 | true | 2026-12-20 | 2026-12-20 14:05:00 | 17:30:00 | 0.0015 | 12345678901234567890.25`,
		`"0010442" | -7 | 0.01 | false | 2026-12-21 | 2026-12-21 09:00:00.125 | 09:00:01 | 2.0 | -1.00`,
	})
	if len(finished) != 1 || finished[0].File != "orders.csv" || finished[0].Rows != 2 || finished[0].Bytes != file.Size {
		t.Errorf("the files finished are %+v, want orders.csv once with 2 rows and %d bytes", finished, file.Size)
	}
}

// The sniffer would read these columns as numbers and dates.
func TestNothingIsSniffed(t *testing.T) {
	db := duckDB(t)
	file := dataFile(t, "codes.csv", "code,seen\n007,2026-12-20\n1e3,20/12/2026\n")
	if _, err := (fileread.Read{Format: "csv", Files: []fileread.DataFile{file}, Columns: columns("code varchar(10)", "seen nvarchar(10)")}).Into(context.Background(), db, "codes"); err != nil {
		t.Fatal(err)
	}
	same(t, staged(t, db, "codes"), []string{"code VARCHAR, seen VARCHAR", `"007" | "2026-12-20"`, `"1e3" | "20/12/2026"`})
}

func TestAColumnIsFoundByItsHeadersNameWhereverItIs(t *testing.T) {
	db := duckDB(t)
	// The header's names differ from the list's in case, spaces, a line
	// break, - and /, and the file has columns the list does not.
	file := dataFile(t, "orders.csv", "Notes,\"Net\nAmount\",Order No,internal-code,Units/Each ,_x\nfirst,1.50,A1,zz,5,1\nsecond,2.25,A2,zz,6,1\n")
	if _, err := (fileread.Read{Format: "csv", Files: []fileread.DataFile{file}, Columns: columns("order_no nvarchar(5)", "units_each int", "net_amount decimal(9,2)")}).Into(context.Background(), db, "orders"); err != nil {
		t.Fatal(err)
	}
	same(t, staged(t, db, "orders"), []string{
		"order_no VARCHAR, units_each INTEGER, net_amount DECIMAL(9,2)",
		`"A1" | 5 | 1.50`, `"A2" | 6 | 2.25`,
	})
}

func TestAListedColumnTheFileLacksFailsNamingTheDataFile(t *testing.T) {
	db := duckDB(t)
	file := dataFile(t, "2026/orders.csv", "order_no,net\nA1,1.50\n")
	_, err := fileread.Read{Format: "csv", Files: []fileread.DataFile{file}, Columns: columns("order_no nvarchar(5)", "units int", "discount int", "net decimal(9,2)")}.Into(context.Background(), db, "orders")
	want := "the data file 2026/orders.csv has no column units or discount: its header names order_no and net"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v\nwant an error that says %s", err, want)
	}
	if tableExists(t, db, "orders") {
		t.Error("the extract table was made")
	}
}

func TestAListedNameThatTwoColumnsOfTheFileHaveFails(t *testing.T) {
	db := duckDB(t)
	file := dataFile(t, "orders.csv", "Order No,order_no,net,Net,memo,memo\nA1,A1,1,1,x,y\n")
	read := fileread.Read{Format: "csv", Files: []fileread.DataFile{file}, Columns: columns("order_no nvarchar(5)")}
	_, err := read.Into(context.Background(), db, "orders")
	want := `the data file orders.csv has two columns for order_no: "Order No", the 1st, and "order_no", the 2nd`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v\nwant an error that says %s", err, want)
	}
	// One that is not listed is passed over.
	file = dataFile(t, "orders.csv", "order_no,memo,memo\nA1,x,y\n")
	read.Files = []fileread.DataFile{file}
	if _, err := read.Into(context.Background(), db, "orders"); err != nil {
		t.Errorf("two columns of a name that is not listed: %v", err)
	}
}

func TestAnEmptyValueWithNoQuotesIsNULLAndAQuotedOneIsEmptyText(t *testing.T) {
	db := duckDB(t)
	file := dataFile(t, "orders.csv", "note,units,paid,ordered_on\n"+
		",,,\n"+
		"\"\",\"\",\"\",\"\"\n"+
		"\"  \",  ,\" \",\"  \"\n"+
		"  kept  , 5 , yes , 2026-12-20 \n"+
		"NULL,6,no,2026-12-21\n")
	if _, err := (fileread.Read{Format: "csv", Files: []fileread.DataFile{file}, Columns: columns("note nvarchar(10)", "units int", "paid bit", "ordered_on date")}).Into(context.Background(), db, "orders"); err != nil {
		t.Fatal(err)
	}
	same(t, staged(t, db, "orders"), []string{
		"note VARCHAR, units INTEGER, paid BOOLEAN, ordered_on DATE",
		`NULL | NULL | NULL | NULL`,
		`"" | NULL | NULL | NULL`,
		`"" | NULL | NULL | NULL`,
		`"  kept  " | 5 | true | 2026-12-20`,
		`"NULL" | 6 | false | 2026-12-21`,
	})
}

func TestAValueInQuotesKeepsItsLineBreaksDelimitersAndQuotes(t *testing.T) {
	db := duckDB(t)
	file := dataFile(t, "notes.csv", "\ufeffid,note\r\n1,\"two\nlines\"\r\n2,\"a, b\"\r\n3,\"she said \"\"no\"\"\"\r\n")
	if _, err := (fileread.Read{Format: "csv", Files: []fileread.DataFile{file}, Columns: columns("id int", "note nvarchar(40)")}).Into(context.Background(), db, "notes"); err != nil {
		t.Fatal(err)
	}
	same(t, staged(t, db, "notes"), []string{"id INTEGER, note VARCHAR", "1 | \"two\nlines\"", `2 | "a, b"`, `3 | "she said "no""`})
}

func TestEveryValueThatDoesNotFitIsReportedAcrossEveryColumnAndNoTableIsLeft(t *testing.T) {
	db := duckDB(t)
	file := dataFile(t, "2026/orders.csv", "order_no,units,net,ordered_on\n"+
		"A1,5,1.50,2026-12-20\n"+
		"A2,five,\"1,204.50\",2026-12-21\n"+
		"A3,\"6\nor so\",2.00,21/12/2026\n"+
		"A4-is-too-long,7,3.00,2026-12-22\n")
	var finished []fileread.Finished
	rows, err := fileread.Read{
		Format: "csv", Files: []fileread.DataFile{file},
		Columns:      columns("order_no nvarchar(5)", "units int", "net decimal(9,2)", "ordered_on date"),
		FileFinished: func(f fileread.Finished) { finished = append(finished, f) },
	}.Into(context.Background(), db, "orders")
	if err == nil {
		t.Fatalf("read %d rows and no error", rows)
	}
	for _, want := range []string{
		"5 values of the data file 2026/orders.csv do not fit the types its columns declare",
		`order_no: 1 value does not fit nvarchar(5). 2026/orders.csv, record 4: "A4-is-too-long" is longer than 5 UTF-16 code units.`,
		`units: 2 values do not fit int. 2026/orders.csv, record 2: "five" is not a number`,
		// The record is counted, not the line: the value above it holds a line break.
		`; 2026/orders.csv, record 3: "6\nor so" is not a number`,
		`net: 1 value does not fit decimal(9,2). 2026/orders.csv, record 2: "1,204.50" is not a number`,
		`ordered_on: 1 value does not fit date. 2026/orders.csv, record 3: "21/12/2026" is not ISO text`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error lacks\n  %s\nit is\n  %v", want, err)
		}
	}
	if tableExists(t, db, "orders") {
		t.Error("the extract table was left")
	}
	// The file was read to its end before the run failed.
	if len(finished) != 1 || finished[0].Rows != 4 {
		t.Errorf("the files finished are %+v, want the one, with its 4 rows", finished)
	}
}

func TestAHeaderAndNoRowsIsAGoodFileOfNoRows(t *testing.T) {
	db := duckDB(t)
	file := dataFile(t, "orders.csv", "order_no,units\n")
	rows, err := fileread.Read{Format: "csv", Files: []fileread.DataFile{file}, Columns: columns("order_no nvarchar(5)", "units int")}.Into(context.Background(), db, "orders")
	if err != nil || rows != 0 {
		t.Fatalf("read %d rows, %v; want none and no error", rows, err)
	}
	same(t, staged(t, db, "orders"), []string{"order_no VARCHAR, units INTEGER"})
}

func TestAFileOfNoBytesFailsByName(t *testing.T) {
	db := duckDB(t)
	file := dataFile(t, "orders.csv", "")
	_, err := fileread.Read{Format: "csv", Files: []fileread.DataFile{file}, Columns: columns("order_no nvarchar(5)")}.Into(context.Background(), db, "orders")
	if want := "the data file orders.csv holds no bytes, and so no header"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v, want an error that says %s", err, want)
	}
}

func TestARowWithTooFewOrTooManyFieldsFailsNamingTheDataFile(t *testing.T) {
	db := duckDB(t)
	for name, content := range map[string]string{"too few": "a,b\n1,2\n3\n", "too many": "a,b\n1,2\n3,4,5\n"} {
		file := dataFile(t, "orders.csv", content)
		_, err := fileread.Read{Format: "csv", Files: []fileread.DataFile{file}, Columns: columns("a int", "b int")}.Into(context.Background(), db, "orders")
		if err == nil || !strings.Contains(err.Error(), "the data file orders.csv could not be read") || !strings.Contains(err.Error(), "Expected Number of Columns: 2") {
			t.Errorf("%s: got %v, want an error that names orders.csv and says 2 columns were expected", name, err)
		}
		if strings.Contains(fmt.Sprint(err), "ignore_errors") {
			t.Errorf("%s: the error advises a setting scoot does not have: %v", name, err)
		}
		if tableExists(t, db, "orders") {
			t.Errorf("%s: the extract table was left", name)
		}
	}
}

func TestTheFilesOfAFileSetAreReadInTheOrderGivenEachMatchedByItsOwnHeader(t *testing.T) {
	db := duckDB(t)
	first := dataFile(t, "2026/orders-11.csv", "order_no,units\nA1,1\nA2,2\n")
	second := dataFile(t, "2026/orders-12.csv", "units,spare,order_no\n3,x,A3\n")
	var finished []string
	rows, err := fileread.Read{
		Format: "csv", Files: []fileread.DataFile{first, second}, Columns: columns("order_no nvarchar(5)", "units int"),
		FileFinished: func(f fileread.Finished) { finished = append(finished, fmt.Sprintf("%s %d", f.File, f.Rows)) },
	}.Into(context.Background(), db, "orders")
	if err != nil || rows != 3 {
		t.Fatalf("read %d rows, %v; want 3", rows, err)
	}
	same(t, staged(t, db, "orders"), []string{"order_no VARCHAR, units INTEGER", `"A1" | 1`, `"A2" | 2`, `"A3" | 3`})
	if got := strings.Join(finished, ", "); got != "2026/orders-11.csv 2, 2026/orders-12.csv 1" {
		t.Errorf("the files finished are %s", got)
	}
}

// ADR 0024: a record's number rests on the order DuckDB reads records in,
// which is not a documented promise. This holds DuckDB to it, on a file of
// many of its buffers.
func TestRecordsAreReadInTheOrderOfTheFile(t *testing.T) {
	const records = 400_000
	var b strings.Builder
	b.WriteString("n,pad\n")
	for i := 1; i <= records; i++ {
		fmt.Fprintf(&b, "%d,\"%s\"\n", i, strings.Repeat("x", i%90))
	}
	db := duckDB(t)
	file := dataFile(t, "long.csv", b.String())
	rows, err := fileread.Read{Format: "csv", Files: []fileread.DataFile{file}, Columns: columns("n int", "pad varchar(100)")}.Into(context.Background(), db, "long")
	if err != nil || rows != records {
		t.Fatalf("read %d rows, %v; want %d", rows, err, records)
	}
	var outOfPlace int
	if err := db.QueryRowContext(context.Background(), "SELECT count(*) FROM long WHERE n <> rowid + 1").Scan(&outOfPlace); err != nil {
		t.Fatal(err)
	}
	if outOfPlace != 0 {
		t.Errorf("%d records were read out of the file's order", outOfPlace)
	}
	// And a value that does not fit is named by its record.
	file = dataFile(t, "long.csv", b.String()+"x,\n")
	_, err = fileread.Read{Format: "csv", Files: []fileread.DataFile{file}, Columns: columns("n int", "pad varchar(100)")}.Into(context.Background(), db, "long2")
	if want := fmt.Sprintf(`long.csv, record %d: "x" is not a number`, records+1); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v, want an error that says %s", err, want)
	}
}

func TestAFormatThatIsNotBuiltIsRefused(t *testing.T) {
	_, err := fileread.Read{Format: "parquet", Columns: columns("a int")}.Into(context.Background(), duckDB(t), "orders")
	if err == nil || !strings.Contains(err.Error(), "parquet") {
		t.Errorf("got %v, want an error that names the format", err)
	}
}

func TestAReadStopsWhenItsContextEnds(t *testing.T) {
	db := duckDB(t)
	file := dataFile(t, "orders.csv", "a\n1\n")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (fileread.Read{Format: "csv", Files: []fileread.DataFile{file}, Columns: columns("a int")}).Into(ctx, db, "orders"); err == nil {
		t.Error("a read under an ended context gave no error")
	}
	if tableExists(t, db, "orders") {
		t.Error("the extract table was left")
	}
}
