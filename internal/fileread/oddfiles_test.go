package fileread_test

// Malformed and odd CSV files (file sources spec #394, section 8, ADR 0025;
// #402): a file scoot cannot read faithfully fails by name, with the record
// as a row_number column counts it, and an odd file that can be read is.

import (
	"context"
	"fmt"
	"math/rand/v2"
	"runtime"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
)

func TestAMalformedFileFailsNamingTheRecord(t *testing.T) {
	db := duckDB(t)
	header, byPosition := columns("a nvarchar(max)", "b nvarchar(max)"), []fileread.Column{at(1, "a nvarchar(max)"), at(2, "b nvarchar(max)")}
	// A line break inside quotes, blank lines and skipped lines move a line's
	// number and not a record's.
	const three = "a,b\n1,\"x\n\ny\"\n\n\n2,x\n3,x\n"
	many := "a,b\n" + strings.Repeat("1,2\n", 700_000)
	for name, tc := range map[string]struct {
		content string
		written fileread.CSVKeys
		listed  []fileread.Column
		want    string
	}{
		"too few fields":              {three + "4\n5,x\n", fileread.CSVKeys{}, header, "record 4 has 1 field, and its header names 2 columns"},
		"too many":                    {three + "4,x,,y\n", fileread.CSVKeys{}, header, "record 4 has 4 fields, and its header names 2 columns"},
		"a quoted empty one too many": {three + "4,x,\"\"\n", fileread.CSVKeys{}, header, "record 4 has 3 fields, and its header names 2 columns"},
		"a space too many":            {three + "4,x, \n", fileread.CSVKeys{}, header, "record 4 has 3 fields, and its header names 2 columns"},
		"a line of spaces":            {three + "  \n", fileread.CSVKeys{}, header, "record 4 has 1 field, and its header names 2 columns"},
		"too few, no header":          {"1,x\n2\n", fileread.CSVKeys{NoHeader: true}, byPosition, "record 2 has 1 field, and its first record has 2"},
		"too few, below many":         {many + "2\n" + many, fileread.CSVKeys{}, header, "record 700001 has 1 field"},
		"an unterminated quote":       {three + "4,\"x\n5,x\n6,x\n", fileread.CSVKeys{}, header, "record 4 opens a quote that is never closed"},
		"one closed by a later one":   {three + "4,\"x\n5,\"x\"\n6,x\n", fileread.CSVKeys{}, header, `record 4 holds a quoted value with more after its closing quote: a quote inside quotes is written ""`},
		"one in the header":           {"a,\"b\n1,2\n", fileread.CSVKeys{}, header, "its header opens a quote that is never closed"},
		"an escaped end":              {`a,b` + "\n" + `1,"x\"` + "\n", fileread.CSVKeys{Escape: `\`}, header, "record 1 opens a quote that is never closed"},
		"a byte that is not UTF-8":    {three + "4,caf\xe9\n", fileread.CSVKeys{}, header, "record 4 holds the byte 0xe9, which is not UTF-8 where it stands: where the file is Latin-1, declare encoding: latin-1"},
		"one in a skipped line":       {"caf\xe9\na,b\n1,2\n", fileread.CSVKeys{SkipRows: 1}, header, "a line above its header holds the byte 0xe9"},
		"one in a column not listed":  {"a,b,c\n1,2,3\n4,5,\xff\n", fileread.CSVKeys{}, header, "record 2 holds the byte 0xff"},
		"one at the end":              {three + "4,x\xc3", fileread.CSVKeys{}, header, "record 4 holds the byte 0xc3"},
		"UTF-16 read as UTF-8":        {utf16Text(littleEndian, "\ufeffa,b\n1,2\n"), fileread.CSVKeys{}, header, "its header holds the byte 0xff, which is not UTF-8 where it stands: where the file is UTF-16, declare encoding: utf-16"},
		"a byte that is not Latin-1":  {"a,b\n1,\x805\n", fileread.CSVKeys{Encoding: "latin-1"}, header, "record 1 holds the byte 0x80, which is no character in Latin-1"},
		"half a surrogate pair":       {utf16Text(littleEndian, "a,b\n1,2\n3,") + "\x00\xd8\n\x00", fileread.CSVKeys{Encoding: "utf-16"}, header, "record 2 holds half of a surrogate pair"},
		"half of one, big-endian":     {utf16Text(bigEndian, "\ufeffa,b\n1,2\n3,") + "\xd8\x00\x00\n", fileread.CSVKeys{Encoding: "utf-16"}, header, "record 2 holds half of a surrogate pair"},
		"an odd byte of UTF-16":       {utf16Text(littleEndian, "a,b\n1,2\n3,4") + "x", fileread.CSVKeys{Encoding: "utf-16"}, header, "record 2 ends in part of a character of UTF-16"},
		"LF, then CRLF":               {"a,b\n1,2\n3,4\r\n", fileread.CSVKeys{}, header, "record 2 has the line break CRLF outside quotes, and the lines before it end in LF: a file that mixes the two is not read"},
		"CRLF, then LF":               {"a,b\r\n1,2\n3,4\r\n", fileread.CSVKeys{}, header, "record 1 has the line break LF outside quotes, and the lines before it end in CRLF"},
		"a CR in a file of LF":        {"a,b\n1,2\r3\n", fileread.CSVKeys{}, header, "record 1 has the line break CR outside quotes"},
		// DuckDB reads this one and says nothing.
		"mixed after an empty field": {"a,b\n1,2,\r\n3,4\n", fileread.CSVKeys{}, header, "record 1 has the line break CRLF outside quotes"},
		"a skipped line that mixes":  {"made today\r\na,b\n1,2\n", fileread.CSVKeys{SkipRows: 1}, header, "its header has the line break LF outside quotes"},
		"mixed below many":           {many + "3,4\r\n", fileread.CSVKeys{}, header, "record 700001 has the line break CRLF outside quotes"},
		"a record of over 2 MB":      {three + "4," + strings.Repeat("x", 2_100_000) + "\n5,x\n", fileread.CSVKeys{}, header, "record 4 holds 2,100,003 bytes, and a record may hold 2,000,000 at most"},
		"fewer lines than skipped":   {"made today\nby hand\n", fileread.CSVKeys{SkipRows: 3}, header, "it has 2 lines, and skip_rows passes over 3"},
		"big-endian with no mark": {
			utf16Text(bigEndian, "a,b\n1,2\n"), fileread.CSVKeys{Encoding: "utf-16"}, header,
			"it is UTF-16 with the high byte of each character first (big-endian) and has no byte-order mark",
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := readOne(t, db, "2026/orders.csv", tc.content, tc.written, tc.listed...)
			if err == nil {
				t.Fatalf("it was read as %d rows", len(got))
			}
			if want := "the data file 2026/orders.csv could not be read: " + tc.want; !strings.HasPrefix(err.Error(), want) {
				t.Errorf("got  %v\nwant %s", err, want)
			}
		})
	}
}

func TestAnOddFileThatCanBeReadIs(t *testing.T) {
	db := duckDB(t)
	two, one := columns("a nvarchar(20)", "b nvarchar(20)"), columns("a nvarchar(20)")
	none := fileread.CSVKeys{NoHeader: true}
	for name, tc := range map[string]struct {
		content string
		written fileread.CSVKeys
		listed  []fileread.Column
		want    []string
	}{
		"a byte-order mark":               {"\ufeffa,b\n1,2\n", fileread.CSVKeys{}, two, []string{`"1" | "2"`}},
		"a mark and no header":            {"\ufeff1,2\n", none, []fileread.Column{at(1, "a nvarchar(20)")}, []string{`"1"`}},
		"CRLF":                            {"a,b\r\n1,2\r\n3,4", fileread.CSVKeys{}, two, []string{`"1" | "2"`, `"3" | "4"`}},
		"other line breaks in quotes":     {"a,b\r\n1,\"2\n3\"\r\n", fileread.CSVKeys{}, two, []string{"\"1\" | \"2\n3\""}},
		"blank lines":                     {"\n\na,b\n\n1,2\n\n\n3,4\n\n", fileread.CSVKeys{}, two, []string{`"1" | "2"`, `"3" | "4"`}},
		"blank lines, CRLF":               {"\r\na,b\r\n\r\n1,2\r\n\r\n", fileread.CSVKeys{}, two, []string{`"1" | "2"`}},
		"blank lines of one column":       {"\na\n\n1\n\n\n\"\"\n 3\n\n", fileread.CSVKeys{}, one, []string{`"1"`, `""`, `" 3"`}},
		"and with no header":              {"\n1\n\n2\n", none, []fileread.Column{at(1, "a nvarchar(20)")}, []string{`"1"`, `"2"`}},
		"empty fields past the header":    {"a,b\n1,2,\n3,4,,,\n5,6\n", fileread.CSVKeys{}, two, []string{`"1" | "2"`, `"3" | "4"`, `"5" | "6"`}},
		"empty fields in the header":      {"a,b,,\n1,2\n3,4,,\n", fileread.CSVKeys{}, two, []string{`"1" | "2"`, `"3" | "4"`}},
		"no line break at the end":        {"a,b\n1,2", fileread.CSVKeys{}, two, []string{`"1" | "2"`}},
		"a header and no rows":            {"a,b", fileread.CSVKeys{}, two, nil},
		"no bytes and no header":          {"", none, []fileread.Column{at(1, "a nvarchar(20)")}, nil},
		"skipped lines only, no header":   {"made today\n", fileread.CSVKeys{NoHeader: true, SkipRows: 1}, []fileread.Column{at(1, "a nvarchar(20)")}, nil},
		"spaces around a quoted value":    {"a, \"b\" \n \"1\" , 2 \n", fileread.CSVKeys{}, two, []string{`"1" | " 2 "`}},
		"a number sign is no comment":     {"a,b\n#1,2\n", fileread.CSVKeys{}, two, []string{`"#1" | "2"`}},
		"a header of a row's own numbers": {"1,2\n1,2\n", none, []fileread.Column{at(2, "b int")}, []string{"2", "2"}},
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

// A file of no bytes is good only where no header is asked of it, compressed
// or not.
func TestAFileOfNoRecordAndNoHeaderFailsByName(t *testing.T) {
	db := duckDB(t)
	for name, tc := range map[string]struct{ file, content, want string }{
		"no bytes":            {"orders.csv", "", "the data file orders.csv holds no bytes, and so no header"},
		"no bytes compressed": {"orders.csv.gz", gzipped(t, ""), "the data file orders.csv.gz holds no bytes, and so no header"},
		"no bytes at all":     {"orders.csv.zst", "", "the data file orders.csv.zst holds no bytes, and so no header"},
		"blank lines":         {"orders.csv", "\n\n", "the data file orders.csv holds no record, and so no header"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := readOne(t, db, tc.file, tc.content, fileread.CSVKeys{}, columns("a int")...); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want an error that says %s", err, tc.want)
			}
			if tc.content == "\n\n" {
				return
			}
			got, err := readOne(t, db, tc.file, tc.content, fileread.CSVKeys{NoHeader: true}, at(1, "a int"))
			if err != nil || len(got) != 0 {
				t.Errorf("with no header: %d rows, %v; want none and no error", len(got), err)
			}
		})
	}
}

// The number of a value's record is the one a malformed record is named by:
// blank lines, skipped lines and the header are not counted, in a file of
// one column too, where DuckDB gives a blank line as a row.
func TestAValueThatDoesNotFitIsNamedByTheRecordCountedTheSameWay(t *testing.T) {
	db := duckDB(t)
	for name, tc := range map[string]struct {
		content string
		written fileread.CSVKeys
		listed  fileread.Column
		record  int
	}{
		"blank lines":           {"\na,b\n\n1,\"x\n\n\"\n\nz,x\n", fileread.CSVKeys{}, columns("a int")[0], 2},
		"one column":            {"\na\n\n1\n\n\nz\n", fileread.CSVKeys{}, columns("a int")[0], 2},
		"one column, no header": {"\n1\n\n2\n\nz\n", fileread.CSVKeys{NoHeader: true}, at(1, "a int"), 3},
		"many of one column":    {"a\n" + strings.Repeat("1\n\n", 50_000) + "z\n", fileread.CSVKeys{}, columns("a int")[0], 50_001},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := readOne(t, db, "orders.csv", tc.content, tc.written, tc.listed)
			if want := fmt.Sprintf(`orders.csv, record %d: "z" is not a number`, tc.record); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("got %v, want an error that says %s", err, want)
			}
		})
	}
}

// Scoot's own scan and DuckDB must agree on what a record is, or a record's
// number is wrong. Any file scoot reads, DuckDB read to the same count: where
// they differ the read fails, and says so. Small files made of the characters
// that matter find such a case.
func TestTheScanAndDuckDBAgreeOnEveryFile(t *testing.T) {
	const files = 600
	pieces := []string{"a", "1", " ", ",", ",", "\"", "\"", "\"\"", "\\", "é", "\n", "\n", "\n", "\"x,\ny\"", ",\"x\"", "'"}
	blocks := []fileread.CSVKeys{
		{NoHeader: true}, {NoHeader: true, Escape: `\`}, {NoHeader: true, NoQuote: true},
		{NoHeader: true, SkipRows: 1}, {NoHeader: true, Quote: "'"}, {NoHeader: true, Delimiter: " "}, {NoHeader: true, Delimiter: "é"},
	}
	parts := max(1, min(4, runtime.GOMAXPROCS(0)/2))
	for part := range parts {
		t.Run(fmt.Sprint(part), func(t *testing.T) {
			t.Parallel()
			db := duckDB(t)
			if _, err := db.ExecContext(context.Background(), "SET threads = 1"); err != nil {
				t.Fatal(err)
			}
			random := rand.New(rand.NewPCG(402, uint64(part)))
			read := 0
			for range files / parts {
				var b strings.Builder
				lineBreak := []string{"\n", "\r\n"}[random.IntN(2)]
				for range 1 + random.IntN(14) {
					b.WriteString(strings.ReplaceAll(pieces[random.IntN(len(pieces))], "\n", lineBreak))
				}
				written := blocks[random.IntN(len(blocks))]
				_, err := fileread.Read{
					Format: "csv", CSV: written, Columns: []fileread.Column{at(1, "a nvarchar(max)")},
					Files: []fileread.DataFile{dataFile(t, "small.csv", b.String())},
				}.Into(context.Background(), db, "small")
				switch {
				case err == nil:
					read++
					if _, err := db.ExecContext(context.Background(), "DROP TABLE small"); err != nil {
						t.Fatal(err)
					}
				case strings.Contains(err.Error(), "faithfully"), strings.Contains(err.Error(), "scoot finds nothing malformed"):
					t.Errorf("%+v, %q: %v", written, b.String(), err)
				}
			}
			if read < files/parts/10 {
				t.Errorf("only %d of the files were read: they are too often malformed to show anything", read)
			}
		})
	}
}
