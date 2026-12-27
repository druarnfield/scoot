package fileread

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/sqltext"
)

// The encodings a CSV data file may be in. Any other needs an extension.
const (
	EncodingUTF8   = "utf-8"
	EncodingUTF16  = "utf-16"
	EncodingLatin1 = "latin-1"
)

// Dialect is how a CSV data file is written: the keys of a pipeline's csv
// block (file sources spec #394, section 8). Each has a fixed default, which
// is its zero value here, and nothing is taken from the file.
type Dialect struct {
	// Delimiter stands between two fields: one character, a comma when
	// empty.
	Delimiter string
	// Quote is the character a field may stand between two of: one byte, a
	// double quote when empty. NoQuote says there is none.
	Quote   string
	NoQuote bool
	// Escape is what makes a quote inside quotes a character of the value:
	// one byte, the quote itself when empty, which is then written twice.
	Escape string
	// NoHeader says the file has no header: its columns are found by
	// position.
	NoHeader bool
	// SkipRows is how many lines stand above the header.
	SkipRows int
	// Encoding is one of the encodings above, UTF-8 when empty.
	Encoding string
}

// filled is the dialect with every default written out. With no quote, Quote
// and Escape are empty.
func (d Dialect) filled() Dialect {
	if d.Delimiter == "" {
		d.Delimiter = ","
	}
	if d.Quote == "" {
		d.Quote = `"`
	}
	if d.Escape == "" {
		d.Escape = d.Quote
	}
	if d.NoQuote {
		d.Quote, d.Escape = "", ""
	}
	if d.Encoding == "" {
		d.Encoding = EncodingUTF8
	}
	return d
}

// compression is how a data file is compressed, by its name's ending, as
// DuckDB names it.
func compression(name string) string {
	switch name = strings.ToLower(name); {
	case strings.HasSuffix(name, ".gz"):
		return "gzip"
	case strings.HasSuffix(name, ".zst"):
		return "zstd"
	}
	return "none"
}

// options are read_csv's settings for a file of a filled dialect. DuckDB is
// told of no header, whatever the file has: told of one it takes the first
// line for it, a blank one included, so scoot passes over the header's
// record itself. An empty value with no quotes is NULL and a quoted one is
// empty text.
func (d Dialect) options(compression string) string {
	return fmt.Sprintf("auto_detect = false, header = false, skip = %d, delim = %s, quote = %s, escape = %s, "+
		"nullstr = '', allow_quoted_nulls = false, compression = %s, encoding = %s",
		d.SkipRows, sqltext.String(d.Delimiter), sqltext.String(d.Quote), sqltext.String(d.Escape),
		sqltext.String(compression), sqltext.String(d.Encoding))
}
