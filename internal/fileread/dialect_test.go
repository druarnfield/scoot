package fileread_test

// How a CSV data file is written (file sources spec #394, section 8, ADR
// 0025; #402): the keys of the csv block, each with its default, and
// compression by the file's ending. The files are generated here.

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/klauspost/compress/zstd"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/fileread"
)

// utf16Text is text in UTF-16 of one byte order, with no byte-order mark.
func utf16Text(order binary.AppendByteOrder, text string) string {
	var out []byte
	for _, unit := range utf16.Encode([]rune(text)) {
		out = order.AppendUint16(out, unit)
	}
	return string(out)
}

var bigEndian, littleEndian = binary.BigEndian, binary.LittleEndian

func gzipped(t testing.TB, text string) string {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func zstandard(t testing.TB, text string) string {
	t.Helper()
	w, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	return string(w.EncodeAll([]byte(text), nil))
}

// at is a column found by its position alone.
func at(position int, listed string) fileread.Column {
	c := columns(listed)[0]
	c.Position = position
	return c
}

// readOne reads one data file into the table read, and returns its rows with
// the table's columns left off.
func readOne(t testing.TB, db *duck.DB, name, content string, written fileread.CSVKeys, listed ...fileread.Column) ([]string, error) {
	t.Helper()
	if _, err := db.ExecContext(context.Background(), "DROP TABLE IF EXISTS read"); err != nil {
		t.Fatal(err)
	}
	read := fileread.Read{Format: "csv", CSV: written, Columns: listed, Files: []fileread.DataFile{dataFile(t, name, content)}}
	rows, err := read.Into(context.Background(), db, "read")
	if err != nil {
		if tableExists(t, db, "read") {
			t.Error("the read failed and left the extract table")
		}
		return nil, err
	}
	got := staged(t, db, "read")[1:]
	if int64(len(got)) != rows {
		t.Errorf("the read says %d rows and its table holds %d", rows, len(got))
	}
	return got, nil
}

func TestTheKeysOfTheCSVBlock(t *testing.T) {
	db := duckDB(t)
	two := columns("a nvarchar(20)", "b nvarchar(20)")
	byPosition := []fileread.Column{at(1, "a nvarchar(20)"), at(2, "b nvarchar(20)")}
	for name, tc := range map[string]struct {
		content string
		written fileread.CSVKeys
		listed  []fileread.Column
		want    []string
	}{
		"every default":             {"a,b\n1,\"x,\"\"y\"\"\"\n", fileread.CSVKeys{}, two, []string{`"1" | "x,"y""`}},
		"a semicolon":               {"a;b\n1,5;2\n", fileread.CSVKeys{Delimiter: ";"}, two, []string{`"1,5" | "2"`}},
		"a tab":                     {"a\tb\n1\t\n", fileread.CSVKeys{Delimiter: "\t"}, two, []string{`"1" | NULL`}},
		"a delimiter of two bytes":  {"a§b\n1Â§£\n", fileread.CSVKeys{Delimiter: "§"}, two, []string{`"1Â" | "£"`}},
		"a space":                   {"a b\n1  \n\"x y\" 2\n", fileread.CSVKeys{Delimiter: " "}, two, []string{`"1" | NULL`, `"x y" | "2"`}},
		"another quote":             {"a,b\n'1,''2',\"x\n", fileread.CSVKeys{Quote: "'"}, two, []string{`"1,'2" | ""x"`}},
		"no quote":                  {"a,b\n\"1,\"\"\n", fileread.CSVKeys{NoQuote: true}, two, []string{`""1" | """"`}},
		"an escape":                 {`a,b` + "\n" + `"1\"2\\",\3` + "\n", fileread.CSVKeys{Escape: `\`}, two, []string{`"1"2\" | "\3"`}},
		"skipped lines":             {"Report of \"orders\n\nmade today\na,b\n1,2\n", fileread.CSVKeys{SkipRows: 3}, two, []string{`"1" | "2"`}},
		"a quote in skipped lines":  {"\"Orders, made\ntoday\"\na,b\n1,2\n", fileread.CSVKeys{SkipRows: 2}, two, []string{`"1" | "2"`}},
		"no header":                 {"1,2\n3,4\n", fileread.CSVKeys{NoHeader: true}, byPosition, []string{`"1" | "2"`, `"3" | "4"`}},
		"no header, skipped lines":  {"made today\n1,2\n", fileread.CSVKeys{NoHeader: true, SkipRows: 1}, byPosition, []string{`"1" | "2"`}},
		"no header, one of three":   {"1,2,3\n4,5,6\n", fileread.CSVKeys{NoHeader: true}, []fileread.Column{at(3, "c int")}, []string{"3", "6"}},
		"latin-1":                   {"a,b\ncaf\xe9,\xa35\n", fileread.CSVKeys{Encoding: "latin-1"}, two, []string{`"café" | "£5"`}},
		"latin-1, header and delim": {"\xe9t\xe9\xa7b\n1\xa72\n", fileread.CSVKeys{Encoding: "latin-1", Delimiter: "§"}, columns("été nvarchar(20)", "b int"), []string{`"1" | 2`}},
		"utf-16, no mark":           {utf16Text(littleEndian, "a,b\né,😀\n"), fileread.CSVKeys{Encoding: "utf-16"}, two, []string{`"é" | "😀"`}},
		"utf-16, a mark":            {utf16Text(littleEndian, "\ufeffa,b\né,😀\n"), fileread.CSVKeys{Encoding: "utf-16"}, two, []string{`"é" | "😀"`}},
		"utf-16, big-endian":        {utf16Text(bigEndian, "\ufeffa,b\né,😀\n"), fileread.CSVKeys{Encoding: "utf-16"}, two, []string{`"é" | "😀"`}},
		"big-endian, skip, no header": {
			utf16Text(bigEndian, "\ufeffmade today\r\n1;'2;'\r\n"),
			fileread.CSVKeys{Encoding: "utf-16", SkipRows: 1, NoHeader: true, Delimiter: ";", Quote: "'"}, byPosition, []string{`"1" | "2;"`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := readOne(t, db, "orders.csv", tc.content, tc.written, tc.listed...)
			if err != nil {
				t.Fatal(err)
			}
			same(t, got, tc.want)
		})
	}
}

func TestACompressedFileIsReadByItsEnding(t *testing.T) {
	db := duckDB(t)
	const text = "a,b\n1,2\n3,é\n"
	want := []string{`1 | "2"`, `3 | "é"`}
	listed := columns("a int", "b nvarchar(5)")
	for name, content := range map[string]string{
		"orders.csv":     text,
		"orders.csv.gz":  gzipped(t, text),
		"ORDERS.CSV.GZ":  gzipped(t, text),
		"parts.csv.gz":   gzipped(t, "a,b\n1,2\n") + gzipped(t, "3,é\n"),
		"orders.csv.zst": zstandard(t, text),
		"parts.csv.zst":  zstandard(t, "a,b\n1,2\n") + zstandard(t, "3,é\n"),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := readOne(t, db, name, content, fileread.CSVKeys{}, listed...)
			if err != nil {
				t.Fatal(err)
			}
			same(t, got, want)
		})
	}
	// Beside an encoding, a byte order DuckDB's reader cannot read included.
	for order, text := range map[string]string{"little": utf16Text(littleEndian, "\ufeff"+text), "big": utf16Text(bigEndian, "\ufeff"+text)} {
		got, err := readOne(t, db, "orders.csv.gz", gzipped(t, text), fileread.CSVKeys{Encoding: "utf-16"}, listed...)
		if err != nil {
			t.Fatalf("%s: %v", order, err)
		}
		same(t, got, want)
	}
}

func TestADamagedOrHalfWrittenCompressedFileFailsByName(t *testing.T) {
	db := duckDB(t)
	var text strings.Builder
	text.WriteString("a,b\n")
	for range 5000 {
		text.WriteString("1,2\n")
	}
	gz, zst := gzipped(t, text.String()), zstandard(t, text.String())
	short := zstandard(t, "a,b\n1,2\n3,4\n")
	for name, tc := range map[string]struct{ file, content string }{
		"gzip cut short":                     {"orders.csv.gz", gz[:len(gz)-9]},
		"gzip with a checksum that is wrong": {"orders.csv.gz", gz[:len(gz)-8] + "abcd" + gz[len(gz)-4:]},
		"gzip with more after it":            {"orders.csv.gz", gz + "more"},
		"no gzip at all":                     {"orders.csv.gz", "a,b\n1,2\n"},
		// DuckDB's reader reads these two as far as they go and says nothing.
		"zstd cut short":              {"orders.csv.zst", zst[:len(zst)-6]},
		"a short zstd file cut short": {"orders.csv.zst", short[:len(short)-6]},
		"no zstd at all":              {"orders.csv.zst", "a,b\n1,2\n"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := readOne(t, db, tc.file, tc.content, fileread.CSVKeys{}, columns("a int", "b int")...)
			if err == nil {
				t.Fatalf("it was read as %d rows", len(got))
			}
			if !strings.Contains(err.Error(), "the data file "+tc.file) || !strings.Contains(err.Error(), "damaged or cut short") {
				t.Errorf("got %v\nwant an error that names %s and says it is damaged or cut short", err, tc.file)
			}
		})
	}
}

// The dialect's keys and the conversion's are one block, and hold together
// (#399): the delimiter splits what the marks then read.
func TestTheDialectAndTheConversionsKeysHoldTogether(t *testing.T) {
	db := duckDB(t)
	listed := columns("order_no nvarchar(5)", "net decimal(9,2)", "sold_on date", "spare int")
	listed[1].Header, listed[1].Keys = []string{"Net*"}, fileread.Keys{Symbols: []string{"£"}}
	listed[3].Optional = true
	read := fileread.Read{
		Format: "csv", Columns: listed,
		Files: []fileread.DataFile{dataFile(t, "orders.csv", "made today\nOrder No;Net (GBP);Sold On\nA1;\xa31.204,50;3/4/2026\nA2;-;'27/12/2026'\n")},
		CSV:   fileread.CSVKeys{Delimiter: ";", Quote: "'", SkipRows: 1, Encoding: "latin-1"},
		Block: fileread.Block{DecimalMark: ",", ThousandsMark: ".", Formats: []string{"d/M/yyyy"}, NullWords: []string{"-"}},
	}
	if _, err := read.Into(context.Background(), db, "orders"); err != nil {
		t.Fatal(err)
	}
	same(t, staged(t, db, "orders")[1:], []string{`"A1" | 1204.50 | 2026-04-03 | NULL`, `"A2" | NULL | 2026-12-27 | NULL`})
}

// An optional column takes no value from a file that lacks it, so one that is
// declared nullable: false is reported as any other NULL there is.
func TestAnOptionalColumnThatIsNotNullableFailsTheReadOfAFileThatLacksIt(t *testing.T) {
	spare := columns("spare int!")[0]
	spare.Optional = true
	_, err := readOne(t, duckDB(t), "orders.csv", "id\n1\n2\n", fileread.CSVKeys{}, columns("id int")[0], spare)
	if want := "spare: 2 values do not fit int. orders.csv, record 1: there is no value, and the column is declared nullable: false."; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v, want an error that says %s", err, want)
	}
}
