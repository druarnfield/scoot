package fileread_test

// A Parquet data file read into an extract table (file sources spec #394,
// section 9, ADR 0025): the types are the file's own, each column is found
// by its name, and the files of one file set are compared by their footers.
// The files are written here.

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
	p "github.com/druarnfield/scoot/internal/fileread/parquettest"
)

// parquetFile has DuckDB write a Parquet file from a query.
func parquetFile(t testing.TB, name, query string) fileread.DataFile {
	t.Helper()
	path := filepath.Join(t.TempDir(), filepath.FromSlash(name))
	return fileread.DataFile{Name: name, Path: path, Size: p.Write(t, path, query)}
}

// footerFile writes a Parquet file by hand that states columns and holds no
// row.
func footerFile(t testing.TB, name string, columns ...p.Column) fileread.DataFile {
	t.Helper()
	path := filepath.Join(t.TempDir(), filepath.FromSlash(name))
	p.Footer(t, path, columns...)
	return fileread.DataFile{Name: name, Path: path}
}

// stated is a footer's columns as "name TYPE", in the file's order.
func stated(t testing.TB, file fileread.DataFile) []string {
	t.Helper()
	footer, err := fileread.ReadFooter(context.Background(), duckDB(t), file)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range footer.Columns {
		out = append(out, c.Name+" "+c.Type)
	}
	return out
}

func sameList(t testing.TB, what string, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s:\n  %s\nwant\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

const everyDuckDBType = `SELECT true AS flag, -8::TINYINT AS i8, -16::SMALLINT AS i16, -32::INTEGER AS i32, -64::BIGINT AS i64,
	255::UTINYINT AS u8, 65535::USMALLINT AS u16, 4294967295::UINTEGER AS u32, 18446744073709551615::UBIGINT AS u64,
	1.25::FLOAT AS f32, 1.125::DOUBLE AS f64, 12345678.1234::DECIMAL(12,4) AS amount, DATE '2026-03-04' AS day,
	TIME '05:06:07.123456' AS at_time, TIME_NS '05:06:07.1234567' AS at_time_ns,
	TIMESTAMP_MS '2026-03-04 05:06:07.123' AS at_ms, TIMESTAMP '2026-03-04 05:06:07.123456' AS at_us, TIMESTAMP_NS '2026-03-04 05:06:07.1234567' AS at_ns,
	TIMESTAMPTZ '2026-03-04 05:06:07.123456+00' AS at_utc,
	'héllo' AS name, '{"a":1}'::JSON AS doc, '\x00\x01'::BLOB AS photo, '01234567-89ab-cdef-0123-456789abcdef'::UUID AS id,
	[1, 2] AS tags, {'a': 1} AS point, MAP {'k': 1} AS counts, INTERVAL 1 DAY AS span, TIMETZ '05:06:07+00' AS at_time_utc`

// A footer states each column's type, and scoot spells it one way whatever
// wrote the file. A nested column is one column, whatever is inside it.
func TestAFooterStatesEachColumnsTypeInOneSpelling(t *testing.T) {
	t.Parallel()
	sameList(t, "a file DuckDB wrote states", stated(t, parquetFile(t, "every.parquet", everyDuckDBType)), []string{
		"flag BOOLEAN", "i8 INT8", "i16 INT16", "i32 INT32", "i64 INT64", "u8 UINT8", "u16 UINT16", "u32 UINT32", "u64 UINT64",
		"f32 FLOAT", "f64 DOUBLE", "amount DECIMAL(12,4)", "day DATE", "at_time TIME(MICROS)", "at_time_ns TIME(NANOS)",
		"at_ms TIMESTAMP(MILLIS)", "at_us TIMESTAMP(MICROS)", "at_ns TIMESTAMP(NANOS)", "at_utc TIMESTAMP(MICROS,UTC)",
		"name STRING", "doc JSON", "photo BYTE_ARRAY", "id UUID", "tags LIST", "point STRUCT", "counts MAP", "span INTERVAL", "at_time_utc TIME(MICROS,UTC)",
	})
	// The types DuckDB's writer lacks, and the old spellings of a type that
	// has only a converted type.
	sameList(t, "a file another writer wrote states", stated(t, footerFile(t, "other.parquet",
		p.Column{Name: "half", Type: p.FixedLenByteArray, Length: 2, Converted: p.NoConverted, Logical: p.LogicalFloat16},
		p.Column{Name: "old_at", Type: p.Int96, Converted: p.NoConverted},
		p.Column{Name: "wide", Type: p.FixedLenByteArray, Length: 17, Converted: p.Decimal, Precision: 40, Scale: 10},
		p.Column{Name: "sum", Type: p.FixedLenByteArray, Length: 32, Converted: p.NoConverted},
		p.Column{Name: "at_utc_ns", Type: p.Int64, Converted: p.NoConverted, Logical: p.LogicalTimestampNanosUTC},
		p.Column{Name: "time_utc_ns", Type: p.Int64, Converted: p.NoConverted, Logical: p.LogicalTimeNanosUTC},
		p.Column{Name: "old_time", Type: p.Int32, Converted: p.TimeMillis},
		p.Column{Name: "old_stamp", Type: p.Int64, Converted: p.TimestampMillis, Required: true},
		p.Column{Name: "old_text", Type: p.ByteArray, Converted: p.UTF8},
		p.Column{Name: "nothing", Type: p.Int32, Converted: p.NoConverted, Logical: p.LogicalUnknown},
		p.Column{Name: "plain", Type: p.Int32, Converted: p.NoConverted},
	)), []string{
		"half FLOAT16", "old_at INT96", "wide DECIMAL(40,10)", "sum FIXED_LEN_BYTE_ARRAY(32)", "at_utc_ns TIMESTAMP(NANOS,UTC)", "time_utc_ns TIME(NANOS,UTC)",
		"old_time TIME(MILLIS)", "old_stamp TIMESTAMP(MILLIS)", "old_text STRING", "nothing NULL", "plain INT32",
	})
}

// DuckDB cannot open a file that has a BSON column, not even its footer, so
// the file fails by name and says why.
func TestAFileWithABSONColumnFailsByName(t *testing.T) {
	t.Parallel()
	file := footerFile(t, "2026/events.parquet", p.Column{Name: "id", Type: p.Int32, Converted: p.NoConverted}, p.Column{Name: "doc", Type: p.ByteArray, Converted: p.BSON})
	_, err := fileread.ReadFooter(context.Background(), duckDB(t), file)
	want := "the data file 2026/events.parquet cannot be read: it has a BSON column, and scoot's DuckDB reads no file that has one, whatever the pipeline lists"
	if err == nil || err.Error() != want {
		t.Errorf("got\n  %v\nwant\n  %s", err, want)
	}
	// What is not a Parquet file says so.
	_, err = fileread.ReadFooter(context.Background(), duckDB(t), dataFile(t, "notes.parquet", "id,name\n1,a\n"))
	if err == nil || !strings.HasPrefix(err.Error(), "the data file notes.parquet is not a Parquet file scoot's DuckDB can read: ") || strings.Contains(err.Error(), "/tmp") {
		t.Errorf("a file that is not Parquet: %v", err)
	}
}

// readParquet reads Parquet files into a table and returns it as staged.
func readParquet(t testing.TB, columns []fileread.Column, files ...fileread.DataFile) ([]string, error) {
	t.Helper()
	db := duckDB(t)
	// The machine's zone is not UTC, and the read must not care.
	if _, err := db.ExecContext(context.Background(), "SET GLOBAL TimeZone = 'Australia/Perth'"); err != nil {
		t.Fatal(err)
	}
	rows, err := fileread.Read{Format: fileread.Parquet, Columns: columns, Files: files}.Into(context.Background(), db, "extract")
	if err != nil {
		if tableExists(t, db, "extract") {
			t.Errorf("a failed read left its table")
		}
		return nil, err
	}
	out := staged(t, db, "extract")
	if int(rows) != len(out)-1 {
		t.Errorf("the read says %d rows and the table has %d", rows, len(out)-1)
	}
	return out, nil
}

// untyped are columns listed with no type.
func untyped(names ...string) []fileread.Column {
	var out []fileread.Column
	for _, name := range names {
		out = append(out, fileread.Column{Name: name, Nullable: true})
	}
	return out
}

// A column with no declared type is staged as the DuckDB type scoot writes
// into the SQL Server type its file's type lands as, with the value the
// file holds. A timestamp adjusted to UTC stays that instant.
func TestAParquetColumnIsStagedUnderItsFilesType(t *testing.T) {
	t.Parallel()
	file := parquetFile(t, "every.parquet", everyDuckDBType+` UNION ALL SELECT `+strings.TrimSuffix(strings.Repeat("NULL, ", 28), ", "))
	got, err := readParquet(t, untyped("flag", "i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64", "f32", "f64", "amount", "day",
		"at_time", "at_time_ns", "at_ms", "at_us", "at_ns", "at_utc", "name", "doc", "photo", "id"), file)
	if err != nil {
		t.Fatal(err)
	}
	sameList(t, "the table holds", got, []string{
		"flag BOOLEAN, i8 SMALLINT, i16 SMALLINT, i32 INTEGER, i64 BIGINT, u8 UTINYINT, u16 INTEGER, u32 BIGINT, u64 DECIMAL(20,0), " +
			"f32 FLOAT, f64 DOUBLE, amount DECIMAL(12,4), day DATE, at_time TIME, at_time_ns TIME_NS, at_ms TIMESTAMP, at_us TIMESTAMP, at_ns TIMESTAMP_NS, " +
			"at_utc TIMESTAMP WITH TIME ZONE, name VARCHAR, doc VARCHAR, photo BLOB, id UUID",
		`true | -8 | -16 | -32 | -64 | 255 | 65535 | 4294967295 | 18446744073709551615 | 1.25 | 1.125 | 12345678.1234 | 2026-03-04 | ` +
			`05:06:07.123456 | 05:06:07.1234567 | 2026-03-04 05:06:07.123 | 2026-03-04 05:06:07.123456 | 2026-03-04 05:06:07.1234567 | ` +
			`2026-03-04 13:06:07.123456+08 | "héllo" | "{"a":1}" | \x00\x01 | 01234567-89ab-cdef-0123-456789abcdef`,
		strings.TrimSuffix(strings.Repeat("NULL | ", 23), " | "),
	})
}

// A declared type is a column override: the file's own typed value is
// converted to it by DuckDB's cast, in UTC, and columns are found by name
// whatever their order and case. A column that is not listed is not read.
func TestADeclaredTypeConvertsTheFilesValue(t *testing.T) {
	t.Parallel()
	file := parquetFile(t, "orders.parquet", `SELECT * FROM (VALUES
		(1::BIGINT, 12.345::DOUBLE, TIMESTAMPTZ '2026-03-04 05:06:07+00', '2026-03-05', 'a', 7),
		(2, NULL, NULL, NULL, NULL, 8)) AS t(Id, Net, PackedAt, due, note, internal)`)
	got, err := readParquet(t, columns("due date", "id int!", "net decimal(9,2)", "packedat datetime2(3)", "NOTE nvarchar(10)"), file)
	if err != nil {
		t.Fatal(err)
	}
	sameList(t, "the table holds", got, []string{
		"due DATE, id INTEGER, net DECIMAL(9,2), packedat TIMESTAMP, NOTE VARCHAR",
		`2026-03-05 | 1 | 12.35 | 2026-03-04 05:06:07 | "a"`,
		`NULL | 2 | NULL | NULL | NULL`,
	})
}

// A value that does not convert fails the read, naming the file, the record
// counted from 1 and the value, for every such column.
func TestAValueThatDoesNotConvertFailsTheReadNamingTheRecord(t *testing.T) {
	t.Parallel()
	file := parquetFile(t, "2026/orders.parquet", `SELECT * FROM (VALUES ('1', 100000::BIGINT), ('two', 2), (NULL, 3), ('4', 4), ('five', 500000),
		('s', 6), ('s', 7), ('s', 8), ('s', 9), ('s', 10)) AS t(units, amount)`)
	_, err := readParquet(t, columns("units int", "amount smallint"), file)
	var misfit *fileread.MisfitError
	if !errors.As(err, &misfit) || misfit.Values != 9 {
		t.Fatalf("got %v, want the failure of 9 values that do not fit", err)
	}
	want := `9 values of the data file 2026/orders.parquet do not fit the types its columns declare. ` +
		`units: 7 values do not fit int. 2026/orders.parquet, record 2: "two" is STRING and does not convert. 2026/orders.parquet, record 5: "five" is STRING and does not convert. ` +
		`2026/orders.parquet, record 6: "s" is STRING and does not convert. 2026/orders.parquet, record 7: "s" is STRING and does not convert. ` +
		`2026/orders.parquet, record 8: "s" is STRING and does not convert. And 2 more. ` +
		`amount: 2 values do not fit smallint. 2026/orders.parquet, record 1: "100000" is INT64 and does not convert. 2026/orders.parquet, record 5: "500000" is INT64 and does not convert.`
	if err.Error() != want {
		t.Errorf("got\n  %v\nwant\n  %s", err, want)
	}
}

// A listed column the file lacks fails the read and names the file, unless
// it is optional, which gives NULL of its declared type, or of the type the
// other files of the set agreed on.
func TestAListedColumnAParquetFileLacks(t *testing.T) {
	t.Parallel()
	file := parquetFile(t, "2026/orders.parquet", `SELECT 1 AS id, 'a' AS note`)
	_, err := readParquet(t, untyped("id", "region"), file)
	if want := "the data file 2026/orders.parquet has no column region: its columns are id and note"; err == nil || err.Error() != want {
		t.Errorf("got\n  %v\nwant\n  %s", err, want)
	}
	got, err := readParquet(t, []fileread.Column{
		{Name: "id", Nullable: true}, {Name: "region", Type: "nvarchar(10)", Optional: true, Nullable: true},
		{Name: "units", Optional: true, FileType: "INT64", Nullable: true},
	}, file)
	if err != nil {
		t.Fatal(err)
	}
	sameList(t, "the table holds", got, []string{"id INTEGER, region VARCHAR, units BIGINT", "1 | NULL | NULL"})
	// With no type and no file to take one from there is nothing to stage.
	_, err = readParquet(t, []fileread.Column{{Name: "id", Nullable: true}, {Name: "units", Optional: true, Nullable: true}}, file)
	if want := "the data file 2026/orders.parquet has no column units, which is optional, and nothing gives its type: give units a type under the pipeline's columns"; err == nil || err.Error() != want {
		t.Errorf("got\n  %v\nwant\n  %s", err, want)
	}
}

// Two columns of one name, which a Parquet file may have, fail the read
// when the name is loaded and not otherwise. A type with no SQL Server type
// fails it too, whatever the pipeline declares for it, and so does a file
// whose type is not the one its file set was compared under.
func TestAParquetColumnThatCannotBeLoadedFailsTheRead(t *testing.T) {
	t.Parallel()
	twice := footerFile(t, "twice.parquet", p.Column{Name: "id", Type: p.Int32, Converted: p.NoConverted},
		p.Column{Name: "Code", Type: p.Int32, Converted: p.NoConverted}, p.Column{Name: "code", Type: p.Int64, Converted: p.NoConverted})
	if _, err := readParquet(t, untyped("id"), twice); err != nil {
		t.Errorf("a name that is twice in the file and not loaded: %v", err)
	}
	_, err := readParquet(t, untyped("id", "code"), twice)
	if want := "the data file twice.parquet has two columns named code, Code and code: a column is found by its name, whatever its case, so neither can be loaded"; err == nil || err.Error() != want {
		t.Errorf("got\n  %v\nwant\n  %s", err, want)
	}

	nested := parquetFile(t, "nested.parquet", `SELECT 1 AS id, [1, 2] AS tags`)
	_, err = readParquet(t, columns("id int", "tags nvarchar(100)"), nested)
	if want := "the data file nested.parquet has the column tags as LIST, a type with no SQL Server type: leave tags out of the pipeline's columns"; err == nil || err.Error() != want {
		t.Errorf("got\n  %v\nwant\n  %s", err, want)
	}

	_, err = readParquet(t, []fileread.Column{{Name: "id", FileType: "INT64", Nullable: true}}, nested)
	if want := "the data file nested.parquet has the column id as INT32, and its file set was compared with id as INT64: the file changed since its footer was read"; err == nil || err.Error() != want {
		t.Errorf("got\n  %v\nwant\n  %s", err, want)
	}
}

// The row number is the record's position in its file, from 1: DuckDB's
// own counts from 0.
func TestAParquetRowNumberCountsFromOne(t *testing.T) {
	t.Parallel()
	file := parquetFile(t, "rows.parquet", `SELECT 'r' || i AS name FROM range(1, 4) AS t(i)`)
	db := duckDB(t)
	read := fileread.Read{
		Format: fileread.Parquet, Columns: untyped("name"), Files: []fileread.DataFile{file},
		RowColumns: []fileread.RowColumn{{Name: "line", From: fileread.RowNumber}}, FileColumns: []string{"line"},
	}
	if _, err := read.Into(context.Background(), db, "extract"); err != nil {
		t.Fatal(err)
	}
	// After the columns of the data, and BIGINT, as every format's reader
	// hands it in: the check before writing converts it.
	sameList(t, "the table holds", staged(t, db, "extract"), []string{"name VARCHAR, line BIGINT", `"r1" | 1`, `"r2" | 2`, `"r3" | 3`})

	// A Parquet file has no sheet.
	read.RowColumns[0].From = fileread.SheetName
	if _, err := read.Into(context.Background(), db, "sheets"); err == nil || err.Error() != "column line: a parquet file gives no sheet_name" {
		t.Errorf("a sheet's name: %v", err)
	}
}

// A file that has a column of a file column's name fails the read, listed or
// not, as a CSV file does.
func TestAParquetColumnWithTheNameOfAFileColumnFailsTheRead(t *testing.T) {
	t.Parallel()
	file := parquetFile(t, "2026/rows.parquet", `SELECT 1 AS id, 'x' AS "Source File"`)
	db := duckDB(t)
	_, err := fileread.Read{Format: fileread.Parquet, Columns: untyped("id"), Files: []fileread.DataFile{file}, FileColumns: []string{"month", "source_file"}}.Into(context.Background(), db, "extract")
	want := `the data file 2026/rows.parquet has a column "Source File", the 2nd, and source_file is a file column of the pipeline: give the file column another name`
	if err == nil || err.Error() != want {
		t.Errorf("got\n  %v\nwant\n  %s", err, want)
	}
}

// Each file read to its end is reported, with its rows and its size.
func TestEachParquetFileReadIsReported(t *testing.T) {
	t.Parallel()
	one, two := parquetFile(t, "a.parquet", `SELECT 1 AS id UNION ALL SELECT 2`), parquetFile(t, "b.parquet", `SELECT 3::INTEGER AS id`)
	db := duckDB(t)
	var finished []string
	rows, err := fileread.Read{Format: fileread.Parquet, Columns: untyped("id"), Files: []fileread.DataFile{one, two}, FileFinished: func(f fileread.Finished) {
		finished = append(finished, fmt.Sprintf("%s %d rows, %d bytes, took %v", f.File, f.Rows, f.Bytes, f.Took > 0))
	}}.Into(context.Background(), db, "extract")
	if err != nil || rows != 3 {
		t.Fatalf("%d rows, %v", rows, err)
	}
	sameList(t, "the table holds", staged(t, db, "extract"), []string{"id INTEGER", "1", "2", "3"})
	sameList(t, "the files reported", finished, []string{
		fmt.Sprintf("a.parquet 2 rows, %d bytes, took true", one.Size), fmt.Sprintf("b.parquet 1 rows, %d bytes, took true", two.Size),
	})
}
