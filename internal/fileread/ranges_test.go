package fileread_test

// A CSV file is cut into ranges, each tokenized and converted on a goroutine
// of its own (ADR 0025 as amended; #432). Nothing an author sees may rest on
// where a range starts: these read the same files with ranges of a few bytes,
// so that one starts inside every kind of value, and hold the table, the
// record numbers and the errors to those of a file read in one range. The
// files are generated here.

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/fileread"
)

// rangeSizes are the sizes a file is cut at: so small that a range starts in
// every byte of a value, and one that takes a small file whole.
var rangeSizes = []int{1, 2, 3, 5, 7, 64, 4 << 20}

// readCut reads one data file cut into ranges of a size, and returns its rows
// with each record's number first.
func readCut(t testing.TB, db *duck.DB, size int, name, content string, written fileread.CSVKeys, listed ...fileread.Column) ([]string, error) {
	t.Helper()
	if _, err := db.ExecContext(context.Background(), "DROP TABLE IF EXISTS cut"); err != nil {
		t.Fatal(err)
	}
	read := fileread.Read{
		Format: "csv", CSV: written, Columns: listed, Files: []fileread.DataFile{dataFile(t, name, content)},
		RowColumns: []fileread.RowColumn{{Name: "record_no", From: fileread.RowNumber}},
	}
	if _, err := fileread.CutAt(read, size).Into(context.Background(), db, "cut"); err != nil {
		return nil, err
	}
	return staged(t, db, "cut")[1:], nil
}

// encodings are the ways a text is written to a file: how it is cut and
// decoded differs for each, and what is read must not.
var encodings = map[string]struct {
	file    string
	written fileread.CSVKeys
	encode  func(t testing.TB, text string) string
}{
	"plain":   {"x.csv", fileread.CSVKeys{}, func(_ testing.TB, s string) string { return s }},
	"gzip":    {"x.csv.gz", fileread.CSVKeys{}, gzipped},
	"zstd":    {"x.csv.zst", fileread.CSVKeys{}, zstandard},
	"utf-16":  {"x.csv", fileread.CSVKeys{Encoding: "utf-16"}, func(_ testing.TB, s string) string { return utf16Text(littleEndian, s) }},
	"latin-1": {"x.csv", fileread.CSVKeys{Encoding: "latin-1"}, latin1},
}

// latin1 is text in Latin-1, each of whose characters must be below 256.
func latin1(t testing.TB, text string) string {
	out := make([]byte, 0, len(text))
	for _, r := range text {
		if r > 0xff {
			t.Fatalf("%q is not in Latin-1", r)
		}
		out = append(out, byte(r))
	}
	return string(out)
}

func TestAFileReadsTheSameWhereverItsRangesStart(t *testing.T) {
	db := duckDB(t)
	three := []fileread.Column{at(1, "a nvarchar(max)"), at(2, "b nvarchar(max)"), at(3, "c nvarchar(max)")}
	for name, tc := range map[string]struct {
		content string
		written fileread.CSVKeys
		want    []string
	}{
		"quoted line breaks and delimiters": {
			"1,\"x,\ny\",z\n2,\"\n;\n\",\"\"\"\"\n3,,\"\"\n",
			fileread.CSVKeys{NoHeader: true},
			[]string{"1 | \"1\" | \"x,\ny\" | \"z\"", "2 | \"2\" | \"\n;\n\" | \"\"\"", `3 | "3" | NULL | ""`},
		},
		"a quote in the middle of a value": {
			"1,5\" nail,\"x\"\n2,a\"b\"c,\"y\"\n",
			fileread.CSVKeys{NoHeader: true},
			[]string{`1 | "1" | "5" nail" | "x"`, `2 | "2" | "a"b"c" | "y"`},
		},
		"spaces around a quoted value": {
			"1,   \"x,\n\"  ,y\n  \"2\"  , z ,\" .\"\n",
			fileread.CSVKeys{NoHeader: true},
			[]string{"1 | \"1\" | \"x,\n\" | \"y\"", `2 | "2" | " z " | " ."`},
		},
		"CRLF, blank lines and no line break at the end": {
			"1,\"a\r\nb\",c\r\n\r\n\r\n2,d,e\r\n3,f,\"g\"",
			fileread.CSVKeys{NoHeader: true},
			[]string{"1 | \"1\" | \"a\r\nb\" | \"c\"", `2 | "2" | "d" | "e"`, `3 | "3" | "f" | "g"`},
		},
		"lines that end in a carriage return": {
			"1,\"a\rb\",c\r\r2,d,e\r3,f,\"g\"\r",
			fileread.CSVKeys{NoHeader: true},
			[]string{"1 | \"1\" | \"a\rb\" | \"c\"", `2 | "2" | "d" | "e"`, `3 | "3" | "f" | "g"`},
		},
		"an escape that is not the quote": {
			`1,"x\"y\\","\"` + "\n" + `"` + "\n" + `2,\,"\,"` + "\n",
			fileread.CSVKeys{NoHeader: true, Escape: `\`},
			[]string{"1 | \"1\" | \"x\"y\\\" | \"\"\n\"", `2 | "2" | "\" | ","`},
		},
		"a delimiter of two bytes": {
			"1§ \"x§\n\"§é\n2§§\"§\"\n",
			fileread.CSVKeys{NoHeader: true, Delimiter: "§"},
			[]string{"1 | \"1\" | \"x§\n\" | \"é\"", `2 | "2" | NULL | "§"`},
		},
		"a space between the fields": {
			"1 \"x \n\" y\n2  \" .\"\n",
			fileread.CSVKeys{NoHeader: true, Delimiter: " "},
			[]string{"1 | \"1\" | \"x \n\" | \"y\"", `2 | "2" | NULL | " ."`},
		},
		"no quote": {
			"1,\"x,y\"\n2,\",\n",
			fileread.CSVKeys{NoHeader: true, NoQuote: true},
			[]string{`1 | "1" | ""x" | "y""`, `2 | "2" | """ | NULL`},
		},
		"skipped lines and a header": {
			"made \"today\nby hand\nc,b,a\n\"1\n\",2,3\n4,5,6\n",
			fileread.CSVKeys{SkipRows: 2},
			nil, // set below: the columns are found by name
		},
	} {
		for encoding, how := range encodings {
			t.Run(name+", "+encoding, func(t *testing.T) {
				if encoding == "latin-1" && strings.Contains(tc.content, "§") {
					// The delimiter is one byte there, and its test is the plain one.
					t.Skip()
				}
				written, listed, want := tc.written, three, tc.want
				written.Encoding = how.written.Encoding
				if want == nil {
					listed = columns("a nvarchar(max)", "b nvarchar(max)", "c nvarchar(max)")
					want = []string{"1 | \"3\" | \"2\" | \"1\n\"", `2 | "6" | "5" | "4"`}
				}
				sizes := rangeSizes
				if encoding != "plain" {
					// How the text is cut does not differ by how it was decoded.
					sizes = []int{1, 5, 4 << 20}
				}
				for _, size := range sizes {
					got, err := readCut(t, db, size, how.file, how.encode(t, tc.content), written, listed...)
					if err != nil {
						t.Fatalf("in ranges of %d: %v", size, err)
					}
					// The record's number is the last column of the table.
					for i, row := range got {
						at := strings.LastIndex(row, " | ")
						got[i] = row[at+3:] + " | " + row[:at]
					}
					if !slices.Equal(got, want) {
						t.Fatalf("in ranges of %d:\ngot  %q\nwant %q", size, got, want)
					}
				}
			})
		}
	}
}

// awkward are the pieces a generated file is made of: each is a value, or
// part of one, that a range may start inside.
var awkward = []string{
	"a", "12", " ", "  ", ",", ",", ",", "\"", "\"\"", "\"x\"", "\"x,y\"", "\"x\ny\"", "\"x\"\"y\"", " \"x\" ", "\n", "\n", "\n", "\n\n", "é", "5\" nail", ",\"\"", "\\", "\\\"",
}

// A file made at random of the awkward pieces reads the same at every range
// size as in one range: the same rows with the same numbers, or the same
// error.
func TestAGeneratedFileReadsTheSameAtEveryRangeSize(t *testing.T) {
	db := duckDB(t)
	blocks := []fileread.CSVKeys{
		{NoHeader: true}, {NoHeader: true, Escape: `\`}, {NoHeader: true, NoQuote: true}, {NoHeader: true, Delimiter: " "},
		{NoHeader: true, Delimiter: "é"}, {NoHeader: true, SkipRows: 1}, {}, {SkipRows: 2},
	}
	random := rand.New(rand.NewPCG(432, 1))
	read, failed := 0, 0
	for n := range 160 {
		written := blocks[random.IntN(len(blocks))]
		listed := make([]fileread.Column, widest)
		for i := range listed {
			listed[i] = fileread.Column{Name: fmt.Sprintf("c%d", i+1), Type: "nvarchar(max)", Nullable: true, Optional: true}
			if written.NoHeader {
				listed[i].Position = i + 1
			}
		}
		// Half are files of awkward values that are mostly well formed, and
		// half are the pieces in any order, which mostly are not.
		content := generated(random, written, 1+random.IntN(4))
		if n%2 == 1 {
			lineBreak := []string{"\n", "\r\n"}[random.IntN(2)]
			var b strings.Builder
			for range 1 + random.IntN(60) {
				b.WriteString(strings.ReplaceAll(awkward[random.IntN(len(awkward))], "\n", lineBreak))
			}
			content = b.String()
		}
		whole, wholeErr := readCut(t, db, 4<<20, "x.csv", content, written, listed...)
		if wholeErr != nil {
			failed++
		} else {
			read++
		}
		for _, size := range []int{1, 3, 7} {
			got, err := readCut(t, db, size, "x.csv", content, written, listed...)
			if fmt.Sprint(err) != fmt.Sprint(wholeErr) {
				t.Fatalf("file %d, %+v, %q: in ranges of %d the error is\n  %v\nand in one range\n  %v", n, written, content, size, err, wholeErr)
			}
			if !slices.Equal(got, whole) {
				t.Fatalf("file %d, %+v, %q: in ranges of %d the rows are\n  %q\nand in one range\n  %q", n, written, content, size, got, whole)
			}
		}
	}
	if read < 20 || failed < 20 {
		t.Errorf("%d files were read and %d refused: too few of one to show anything", read, failed)
	}
}

// The first malformed record is the first in the file's order, whichever
// range found one first, and it is numbered by the records of every range
// before its own.
func TestTheFirstMalformedRecordIsTheFirstInTheFilesOrder(t *testing.T) {
	db := duckDB(t)
	var b strings.Builder
	b.WriteString("a,b\n")
	for n := 1; n <= 5000; n++ {
		switch n {
		case 3210:
			b.WriteString("only one\n")
		case 3300, 4000, 4999:
			b.WriteString("1,\"x\"y\n")
		default:
			fmt.Fprintf(&b, "%d,\"x\n\ny\"\n\n", n)
		}
	}
	for _, size := range []int{64, 1000, 4 << 20} {
		_, err := readCut(t, db, size, "orders.csv", b.String(), fileread.CSVKeys{}, columns("a int", "b nvarchar(10)")...)
		if want := "the data file orders.csv could not be read: record 3210 has 1 field, and its header names 2 columns"; err == nil || err.Error() != want {
			t.Errorf("in ranges of %d: got %v, want %s", size, err, want)
		}
	}
}

// The values of a column that do not fit are counted whole, and the first
// five kept are the first five in the file's order, each under its record's
// own number.
func TestTheFirstFiveValuesThatDoNotFitAreTheFirstInTheFilesOrder(t *testing.T) {
	db := duckDB(t)
	var b strings.Builder
	b.WriteString("a,b\n")
	for n := 1; n <= 3000; n++ {
		if n%400 == 0 {
			fmt.Fprintf(&b, "z%d,\"x\n\"\n", n)
		} else {
			fmt.Fprintf(&b, "%d,\"x\n\"\n\n", n)
		}
	}
	for _, size := range []int{50, 777, 4 << 20} {
		_, err := readCut(t, db, size, "orders.csv", b.String(), fileread.CSVKeys{}, columns("a int", "b nvarchar(10)")...)
		var misfit *fileread.MisfitError
		if !errors.As(err, &misfit) {
			t.Fatalf("in ranges of %d: got %v, want the values that do not fit", size, err)
		}
		var records []int64
		for _, m := range misfit.Columns[0].First {
			records = append(records, m.Place.Record)
		}
		if misfit.Values != 7 || !slices.Equal(records, []int64{400, 800, 1200, 1600, 2000}) {
			t.Errorf("in ranges of %d: %d values did not fit, the first kept at records %v; want 7, at 400, 800, 1200, 1600 and 2000", size, misfit.Values, records)
		}
	}
}

// A record may hold 2,000,000 bytes. A quote that is never closed makes the
// rest of the file one record, which is refused at the limit and not read
// into memory.
func TestARecordsSizeIsLimitedSoAnOpenQuoteDoesNotReadTheRestOfTheFile(t *testing.T) {
	db := duckDB(t)
	listed := columns("a nvarchar(max)", "b nvarchar(max)")
	rest := strings.Repeat("3,x\n", 3_000_000)
	for name, tc := range map[string]struct{ content, want string }{
		"an open quote far from the end": {
			"a,b\n1,x\n2,\"x\n" + rest,
			"record 2 holds more than 2,000,000 bytes, and a record may hold 2,000,000 at most: it opens a quote that is not closed in them",
		},
		"a long record": {
			"a,b\n1,x\n2," + strings.Repeat("x", 9_000_000) + "\n3,x\n",
			"record 2 holds more than 2,000,000 bytes, and a record may hold 2,000,000 at most",
		},
		"a long header": {
			"a,b" + strings.Repeat(",c", 1_500_000) + "\n1,x\n",
			"its header holds more than 2,000,000 bytes, and a record may hold 2,000,000 at most",
		},
		"a long line above the header": {
			strings.Repeat("x", 3_000_000) + "\na,b\n1,x\n",
			"a line above its header holds more than 2,000,000 bytes, and a line may hold 2,000,000 at most",
		},
	} {
		for encoding, file := range map[string]string{"plain": "orders.csv", "gzip": "orders.csv.gz"} {
			t.Run(name+", "+encoding, func(t *testing.T) {
				content, written := tc.content, fileread.CSVKeys{}
				if strings.HasPrefix(tc.want, "a line") {
					written.SkipRows = 1
				}
				if encoding == "gzip" {
					content = gzipped(t, content)
				}
				_, err := readOne(t, db, file, content, written, listed...)
				if want := "the data file " + file + " could not be read: " + tc.want; err == nil || !strings.HasPrefix(err.Error(), want) {
					t.Errorf("got  %v\nwant %s", err, want)
				}
			})
		}
	}
	// At the limit a record is read.
	longest := "a,b\n1," + strings.Repeat("x", 2_000_000-3) + "\n"
	if got, err := readOne(t, db, "orders.csv", longest, fileread.CSVKeys{}, columns("a int")...); err != nil || len(got) != 1 {
		t.Errorf("a record of 2,000,000 bytes: %d rows, %v; want it read", len(got), err)
	}
}
