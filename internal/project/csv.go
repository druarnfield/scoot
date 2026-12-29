package project

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/druarnfield/scoot/internal/conversion"
)

// The rules of the csv block and of how a column is found in a CSV file
// (file sources spec #394, sections 7, 8 and 18; ADR 0025).

// CSVKeys is the dialect of a pipeline's CSV files, as its csv block says
// with its words read. The zero value is every default. The block's other
// keys are the conversion's (Pipeline.FileBlock).
type CSVKeys struct {
	Delimiter string
	Quote     string
	NoQuote   bool
	Escape    string
	NoHeader  bool
	SkipRows  int
	Encoding  string
}

// CSVKeys is how the pipeline's CSV files are written.
func (p *Pipeline) CSVKeys() CSVKeys { return p.File.CSVKeys() }

// CSVKeys is how the pipeline's CSV files are written.
func (f *PipelineFile) CSVKeys() CSVKeys {
	b := f.CSV
	if b == nil {
		return CSVKeys{}
	}
	d := CSVKeys{
		Delimiter: b.Delimiter, Quote: b.Quote, Escape: b.Escape,
		NoHeader: b.Has("header_rows") && b.HeaderRows == 0, SkipRows: b.SkipRows, Encoding: b.Encoding,
	}
	if d.Delimiter == delimiterWord {
		d.Delimiter = "\t"
	}
	if d.Quote == noQuoteWord {
		d.Quote, d.NoQuote = "", true
	}
	return d
}

// csvBlock checks the csv block, which belongs to format csv: the dialect
// here, and the conversion's keys by the conversion's own rules (ADR 0026).
func (c check) csvBlock(pipeline *Pipeline) {
	file := &pipeline.File
	if file.seen["csv"] && file.Has("format") && slices.Contains(formats, file.Format) && file.Format != FormatCSV {
		c.add(file.At("csv"), "csv: is the block of format: csv, and this pipeline's format is %s", file.Format)
		return
	}
	b := file.CSV
	if b == nil {
		return // there is none, or it could not be read, which is reported
	}
	c.csvCharacters(b, file.CSVKeys())
	if b.Has("header_rows") && b.HeaderRows != 0 && b.HeaderRows != 1 {
		c.add(b.At("header_rows"), "header_rows: %d is neither 1 nor 0: a CSV file's header is one row, or none; lines above it are skip_rows", b.HeaderRows)
	}
	if b.Has("skip_rows") && b.SkipRows < 0 {
		c.add(b.At("skip_rows"), "skip_rows: %d is less than 0", b.SkipRows)
	}
	if b.Has("encoding") && !slices.Contains(encodings, b.Encoding) {
		c.add(b.At("encoding"), "encoding: %q is not an encoding scoot reads; it is %s", b.Encoding, orList(encodings))
	}
	for _, p := range conversion.BlockProblems(pipeline.FileBlock()) {
		c.add(keyAt(&b.Fields, p), "%s", p.Message)
	}
}

// csvCharacters checks the delimiter, the quote and the escape: each is one
// character, and the delimiter is neither of the others.
func (c check) csvCharacters(b *CSV, d CSVKeys) {
	const lineBreaks = "\r\n"
	delimiter, quote := ",", `"`
	if b.Has("delimiter") {
		delimiter = ""
		switch {
		case utf8.RuneCountInString(d.Delimiter) != 1:
			c.add(b.At("delimiter"), "delimiter: %q is not one character, or the word %s", b.Delimiter, delimiterWord)
		case strings.Contains(lineBreaks, d.Delimiter):
			c.add(b.At("delimiter"), "delimiter: a line break ends a record, and cannot be the delimiter")
		default:
			delimiter = d.Delimiter
		}
	}
	// DuckDB takes one byte for each of these two.
	oneByte := func(s string) bool { return len(s) == 1 && s[0] < utf8.RuneSelf }
	switch {
	case d.NoQuote:
		quote = ""
	case !b.Has("quote"):
	case !oneByte(b.Quote):
		c.add(b.At("quote"), "quote: %q is not one ASCII character, or the word %s", b.Quote, noQuoteWord)
		quote = ""
	case strings.Contains(" "+lineBreaks, b.Quote):
		c.add(b.At("quote"), "quote: a space or a line break cannot be the quote")
		quote = ""
	default:
		quote = b.Quote
	}
	switch {
	case quote == "" || quote != delimiter:
	case b.Has("quote"):
		c.add(b.At("quote"), "quote: %q is the delimiter too", b.Quote)
	default:
		c.add(b.At("delimiter"), "delimiter: %q is the quote too, which is %s unless quote: says another", delimiter, quote)
	}
	switch {
	case !b.Has("escape"):
	case d.NoQuote:
		c.add(b.At("escape"), "escape: is what makes a quote inside quotes a character, and quote: %s says there are no quotes", noQuoteWord)
	case !oneByte(b.Escape):
		c.add(b.At("escape"), "escape: %q is not one ASCII character", b.Escape)
	case strings.Contains(" "+lineBreaks, b.Escape):
		c.add(b.At("escape"), "escape: a space or a line break cannot be the escape")
	case b.Escape == delimiter:
		c.add(b.At("escape"), "escape: %q is the delimiter too", b.Escape)
	}
}

// foundByKeys are the keys that say how a column is found in a data file.
var foundByKeys = []string{"header", "column", "optional"}

// foundBy checks how a column is found in a data file.
func (c check) foundBy(name string, entry *ColumnOverride, format string, noHeader bool) {
	if entry.Has("header") {
		switch {
		case len(entry.Header) == 0:
			c.add(entry.At("header"), "header: at least one is needed")
		case slices.ContainsFunc(entry.Header, func(h string) bool { return strings.TrimSpace(h) == "" }):
			c.add(entry.At("header"), "header: must not be empty: a column with no header is found by column:")
		case noHeader:
			c.add(entry.At("header"), "header: header_rows: 0 says the files have no header to find %s by", orAny(entry.Header))
		}
	}
	if entry.Has("column") {
		switch place := entry.Column; {
		case format == FormatExcel && place.Letters == "":
			c.add(entry.At("column"), "column: %d is a number, and a workbook's column is found by its letter, as Excel names it: A for the first", place.Number)
		case format == FormatExcel && place.Number == 0:
			c.add(entry.At("column"), "column: %q is not a column's letter as Excel names one, from A to XFD", place.Letters)
		case format != FormatExcel && place.Letters != "":
			c.add(entry.At("column"), "column: %q is not a position: a column of a %s file is found by its number, and the first is 1", place.Letters, format)
		case place.Number < 1:
			c.add(entry.At("column"), "column: %d is not a position: the first column is 1", place.Number)
		}
	}
	switch {
	case !noHeader || entry.seen["column"]:
	case format == FormatExcel:
		c.add(entry.Pos(), "%s: header_rows: 0 reads every column by its letter, so it needs column:, its letter on the sheet", name)
	default:
		c.add(entry.Pos(), "%s: header_rows: 0 reads by position, so it needs column:, its place in the file from 1", name)
	}
}

// orAny is orList for a list that may hold one word.
func orAny(words []string) string {
	if len(words) == 1 {
		return words[0]
	}
	return orList(words)
}
