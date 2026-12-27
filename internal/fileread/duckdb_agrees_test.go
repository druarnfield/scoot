package fileread_test

// Scoot reads a CSV file with a tokenizer of its own (ADR 0025 as amended;
// #432), and what counts as a record and as a value is DuckDB's rule. This
// holds the tokenizer to it, now that it stands alone: files generated here
// are read by scoot and by DuckDB's own read_csv, under every key of the csv
// block, and whatever scoot reads DuckDB must read to the same values.
//
// Scoot refuses files DuckDB reads, on purpose (a file that mixes its line
// breaks, a damaged compressed file), so a file scoot refuses shows nothing.
//
// One difference is known and kept out of the files: the pinned DuckDB
// (v2.0.1) passes over one space before an opening quote and no more, so
// that with two the quotes are characters of the value. Scoot passes over
// any number, as it does after a closing quote, where DuckDB does too.

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// widest is how many columns of a generated file are compared.
const widest = 6

// duckDBsOptions are read_csv's settings for a file written by the keys,
// with nothing sniffed. DuckDB is told of no header whatever the file has:
// told of one it takes a blank first line for it. An empty value with no
// quotes is NULL and a quoted one is empty text.
func duckDBsOptions(written fileread.CSVKeys, compression string) string {
	delimiter, quote, encoding := written.Delimiter, written.Quote, written.Encoding
	if delimiter == "" {
		delimiter = ","
	}
	if quote == "" {
		quote = `"`
	}
	escape := written.Escape
	if escape == "" {
		escape = quote
	}
	if written.NoQuote {
		quote, escape = "", ""
	}
	if encoding == "" {
		encoding = "utf-8"
	}
	return fmt.Sprintf("auto_detect = false, header = false, skip = %d, delim = %s, quote = %s, escape = %s, "+
		"nullstr = '', allow_quoted_nulls = false, compression = %s, encoding = %s",
		written.SkipRows, sqltext.String(delimiter), sqltext.String(quote), sqltext.String(escape),
		sqltext.String(compression), sqltext.String(encoding))
}

// textRows are the rows of a query whose columns are all text. A value of
// nothing but white space is empty text, as the conversion lands it in a
// text column.
func textRows(t testing.TB, db *duck.DB, query string, columns int) ([][]sql.NullString, error) {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][]sql.NullString
	for rows.Next() {
		values, into := make([]sql.NullString, columns), make([]any, columns)
		for i := range values {
			into[i] = &values[i]
		}
		if err := rows.Scan(into...); err != nil {
			return nil, err
		}
		for i, v := range values {
			if v.Valid && strings.TrimSpace(v.String) == "" {
				values[i].String = ""
			}
		}
		out = append(out, values)
	}
	return out, rows.Err()
}

// values are the awkward values a generated file's fields are drawn from.
var values = []string{
	"a", "12", "", "", " ", " x ", "x,y", "x;y", "x y", "line\nbreak", "\n", "5\" nail", "\"", "\"\"", "'", "it's", "\\", "\\\"", "a\\b", "é", "£5", "x\ty", "#1", "-",
}

// written renders one value as a file of the keys holds it: in quotes where
// it must be, and sometimes where it need not be, with spaces around them.
func writtenValue(random *rand.Rand, value string, keys fileread.CSVKeys, lineBreak string) (text string, ok bool) {
	delimiter, quote := keys.Delimiter, keys.Quote
	if delimiter == "" {
		delimiter = ","
	}
	if quote == "" {
		quote = `"`
	}
	escape := keys.Escape
	if escape == "" {
		escape = quote
	}
	value = strings.ReplaceAll(value, "\n", lineBreak)
	needs := strings.Contains(value, delimiter) || strings.ContainsAny(value, "\r\n") || strings.HasPrefix(strings.TrimLeft(value, " "), quote)
	if keys.NoQuote {
		return value, !needs
	}
	if !needs && (value == "" || random.IntN(3) > 0) {
		return value, true
	}
	if escape != quote {
		value = strings.ReplaceAll(value, escape, escape+escape)
	}
	text = quote + strings.ReplaceAll(value, quote, escape+quote) + quote
	if delimiter != " " {
		text = strings.Repeat(" ", random.IntN(2)) + text + strings.Repeat(" ", random.IntN(2))
	}
	return text, true
}

// generated is a file of the keys: lines to skip, a header where the keys
// have one, and records of awkward values, with blank lines among them.
// noise, one time in so many, puts in a piece that may make the file
// malformed.
func generated(random *rand.Rand, keys fileread.CSVKeys, width int) string {
	delimiter := keys.Delimiter
	if delimiter == "" {
		delimiter = ","
	}
	lineBreak := []string{"\n", "\r\n"}[random.IntN(2)]
	var b strings.Builder
	for range keys.SkipRows {
		// DuckDB takes a quote in a skipped line to open a quoted value.
		b.WriteString([]string{"made today", "", "by hand, at night", "é;é"}[random.IntN(4)] + lineBreak)
	}
	if !keys.NoHeader {
		for i := range width {
			if i > 0 {
				b.WriteString(delimiter)
			}
			fmt.Fprintf(&b, "c%d", i+1)
		}
		b.WriteString(lineBreak)
	}
	for range random.IntN(12) {
		if random.IntN(6) == 0 {
			b.WriteString(lineBreak)
		}
		for i := range width {
			if i > 0 {
				b.WriteString(delimiter)
			}
			for {
				if text, ok := writtenValue(random, values[random.IntN(len(values))], keys, lineBreak); ok {
					b.WriteString(text)
					break
				}
			}
		}
		if random.IntN(25) == 0 {
			b.WriteString([]string{delimiter, delimiter + delimiter, "\"", "\"x\" y", "\r", "\n"}[random.IntN(6)])
		}
		if random.IntN(40) > 0 {
			b.WriteString(lineBreak)
		}
	}
	return b.String()
}

func TestWhateverScootReadsDuckDBReadsToTheSameValues(t *testing.T) {
	blocks := []fileread.CSVKeys{
		{}, {NoHeader: true}, {SkipRows: 2}, {NoHeader: true, SkipRows: 1},
		{Delimiter: ";"}, {Delimiter: "\t"}, {Delimiter: " "}, {Delimiter: "é"}, {Delimiter: "|", NoHeader: true},
		{Quote: "'"}, {NoQuote: true}, {NoQuote: true, NoHeader: true}, {Escape: `\`}, {Escape: `\`, Quote: "'", NoHeader: true},
		{Encoding: "utf-16"}, {Encoding: "utf-16", NoHeader: true, Delimiter: ";"}, {Encoding: "latin-1"}, {Encoding: "latin-1", Delimiter: "é", SkipRows: 1},
	}
	const files = 40
	db := duckDB(t)
	ctx := context.Background()
	for at, keys := range blocks {
		t.Run(fmt.Sprintf("%+v", keys), func(t *testing.T) {
			random := rand.New(rand.NewPCG(432, uint64(at)))
			read := 0
			for n := range files {
				width := 1 + random.IntN(4)
				content := generated(random, keys, width)
				name, compressed, encoded := "x.csv", "none", content
				switch keys.Encoding {
				case "utf-16":
					encoded = utf16Text(littleEndian, content)
				case "latin-1":
					encoded = latin1(t, content)
				}
				if n%5 == 4 {
					name, compressed, encoded = "x.csv.gz", "gzip", gzipped(t, encoded)
				}
				file := dataFile(t, name, encoded)

				listed := make([]fileread.Column, widest)
				for i := range listed {
					listed[i] = fileread.Column{Name: fmt.Sprintf("c%d", i+1), Type: "nvarchar(max)", Nullable: true, Optional: true}
					if keys.NoHeader {
						listed[i].Position = i + 1
					}
				}
				if _, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS scoots"); err != nil {
					t.Fatal(err)
				}
				// Small ranges, so that the cutting is held to DuckDB too.
				size := []int{4 << 20, 16, 3}[n%3]
				if _, err := fileread.CutAt(fileread.Read{Format: "csv", CSV: keys, Columns: listed, Files: []fileread.DataFile{file}}, size).Into(ctx, db, "scoots"); err != nil {
					continue
				}
				read++
				got, err := textRows(t, db, "SELECT * FROM scoots ORDER BY rowid", widest)
				if err != nil {
					t.Fatal(err)
				}

				fields, err := fileread.FirstRecordWidth(file, keys)
				if err != nil {
					// No record at all, which scoot reads as no rows where
					// no header is asked for.
					if len(got) != 0 {
						t.Fatalf("%q: scoot read %d rows of a file whose first record it cannot read: %v", content, len(got), err)
					}
					continue
				}
				all, selected := make([]string, fields), make([]string, widest)
				for i := range all {
					all[i] = fmt.Sprintf("'f%d': 'VARCHAR'", i)
				}
				for i := range selected {
					if selected[i] = "NULL"; i < fields {
						selected[i] = fmt.Sprintf("f%d", i)
					}
				}
				want, err := textRows(t, db, fmt.Sprintf("SELECT %s FROM read_csv(%s, %s, columns = {%s})",
					strings.Join(selected, ", "), sqltext.String(file.Path), duckDBsOptions(keys, compressed), strings.Join(all, ", ")), widest)
				if err != nil {
					t.Fatalf("%q: scoot read it and DuckDB refuses it: %v", content, err)
				}
				// In a file of one column DuckDB gives a blank line as a row
				// with no value, and the header is a row to it.
				if fields == 1 {
					want = slices.DeleteFunc(want, func(row []sql.NullString) bool { return !row[0].Valid })
				}
				if !keys.NoHeader && len(want) > 0 {
					want = want[1:]
				}
				if !slices.EqualFunc(got, want, func(a, b []sql.NullString) bool { return slices.Equal(a, b) }) {
					t.Fatalf("%q in ranges of %d:\nscoot read  %+v\nDuckDB read %+v", content, size, got, want)
				}
			}
			if read < files/3 {
				t.Errorf("only %d of %d files were read: they are too often malformed to show anything", read, files)
			}
		})
	}
}
