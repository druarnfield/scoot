package fileread

import "strings"

// The encodings a CSV data file may be in.
const (
	EncodingUTF8   = "utf-8"
	EncodingUTF16  = "utf-16"
	EncodingLatin1 = "latin-1"
	// EncodingWindows1252 is what Excel on Windows saves a CSV file in:
	// Latin-1 with a euro sign, curly quotes and long dashes where Latin-1
	// has control characters.
	EncodingWindows1252 = "windows-1252"
)

// CSVKeys is how a CSV data file is written: the keys of a pipeline's csv
// block (file sources spec #394, section 8). Each has a fixed default, which
// is its zero value here, and nothing is taken from the file.
type CSVKeys struct {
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

// filled is the keys with every default written out. With no quote, Quote
// and Escape are empty.
func (d CSVKeys) filled() CSVKeys {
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

// compression is how a data file is compressed, by its name's ending.
func compression(name string) string {
	switch name = strings.ToLower(name); {
	case strings.HasSuffix(name, ".gz"):
		return "gzip"
	case strings.HasSuffix(name, ".zst"):
		return "zstd"
	}
	return "none"
}
