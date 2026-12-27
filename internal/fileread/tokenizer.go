package fileread

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/druarnfield/scoot/internal/numtext"
)

// Scoot's own tokenizer of a CSV data file (ADR 0025 as amended; #432). It is
// the one reader of the file: it walks every field of every record by the
// keys of the csv block, says which record is malformed and how, and keeps
// where each value is for the conversion.
//
// What counts as a record and as a value is DuckDB's rule, which a test
// holds it to: a blank line is no record, a quote opens a quoted value only
// where a field starts, and spaces around a quoted value are not part of it.

// newline is how a file's lines end.
type newline int

const (
	noNewline newline = iota
	lineFeed
	carriageReturn
	both
)

func (n newline) String() string { return [...]string{"none", "LF", "CR", "CRLF"}[n] }

// field is one field of a file's first record.
type field struct {
	text string
	// empty says there is nothing between its delimiters, not even quotes.
	empty bool
}

// maxRecord is how many bytes of UTF-8 a record may hold, its line break
// counted. It is what DuckDB's reader took, and it is why a quote that is
// never closed does not make the rest of a file one record held in memory.
const maxRecord = 2_000_000

// notation is how a file is written: the keys of its csv block, filled, as
// the tokenizer and the cutting of ranges use them. It is never written once
// made, so every goroutine shares it.
type notation struct {
	delimiter []byte
	// quoting says a value may stand in quotes; quote and escape are then
	// the bytes that open one and that make a quote inside it a character.
	quoting       bool
	quote, escape byte
	// spaces says spaces before an opening quote and after a closing one
	// are not part of the value: they are, where a space is the delimiter.
	spaces bool
	// stops are the bytes that may end an unquoted value.
	stops    [256]bool
	noHeader bool
}

func notationOf(written CSVKeys) *notation {
	d := &notation{delimiter: []byte(written.Delimiter), noHeader: written.NoHeader}
	d.stops['\n'], d.stops['\r'], d.stops[d.delimiter[0]] = true, true, true
	if written.Quote != "" {
		d.quoting, d.quote, d.escape = true, written.Quote[0], written.Escape[0]
		d.spaces = written.Delimiter != " "
	}
	return d
}

// delimited says whether the delimiter stands at text[at:].
func (d *notation) delimited(text []byte, at int) bool {
	return bytes.HasPrefix(text[at:], d.delimiter)
}

// ending is what follows the last byte of a text given to the tokenizer.
type ending struct {
	kind endKind
	// fault is why a faulted text ends where it does.
	fault error
}

type endKind uint8

const (
	// final: the file's text ends there.
	final endKind = iota
	// unfinished: there is more, which the tokenizer was not given. It asks
	// for it with errMore.
	unfinished
	// cut: the text ends where a record does, and more follows it. A
	// carriage return at its end is a whole line break: a line feed after
	// it would have been cut with it.
	cut
	// faulted: the text could not be read or decoded past there.
	faulted
	// overlong: the text's last record goes on for more than a record may
	// hold, and the rest of it was not read.
	overlong
)

// errMore says a record does not end in the text given: the caller reads
// further and asks again.
var errMore = errors.New("the record does not end in these bytes")

// malformed is what is wrong with a record, or with a line above the first:
// words that follow the name of which it is.
type malformed string

func (m malformed) Error() string { return string(m) }

// errTooLong is a record cut off at the most one may hold. inQuotes says a
// quote was open where it was cut.
type errTooLong struct{ inQuotes bool }

func (e errTooLong) Error() string {
	text := fmt.Sprintf("holds more than %s, and a record may hold %s at most", numtext.Count(maxRecord, "byte"), numtext.Grouped(maxRecord))
	if e.inQuotes {
		text += ": it opens a quote that is not closed in them"
	}
	return text
}

// tokenizer reads the records of some text of one file. Each goroutine has
// its own.
type tokenizer struct {
	*notation
	// width is how many fields a record has, 0 while that is not known.
	width int
	// newline is how the file's lines end, none while no line has ended.
	newline newline

	// tokens are the fields of the record last read.
	tokens  []token
	scratch []byte
}

// token is one field of a record: text[from:to], inside its quotes when it
// has them.
type token struct {
	from, to int
	// quoted says the field was written in quotes, and escaped that it
	// holds an escape, which value takes out.
	quoted, escaped bool
}

// empty says there is nothing between the field's delimiters, not even
// quotes: its value is not there.
func (f token) empty() bool { return !f.quoted && f.from == f.to }

// ended is what the tokenizer does when it needs the byte after the text's
// last: nil says there is none, and the record ends with the file.
func (e ending) ended(inQuotes bool) error {
	switch e.kind {
	case unfinished, cut:
		return errMore
	case faulted:
		return e.fault
	case overlong:
		return errTooLong{inQuotes}
	}
	return nil
}

// record reads the record that starts at text[at], which is the start of a
// line, and returns where the next line starts. Its fields are in t.tokens.
// blank says the line was a blank one and no record. A record that is
// malformed gives an error of what is wrong with it.
func (t *tokenizer) record(text []byte, at int, end ending) (next int, blank bool, err error) {
	t.tokens = t.tokens[:0]
	n := len(text)
	i := at
	filled, bare := 0, true
	for {
		var f token
		j := i
		quoted := false
		if t.quoting {
			// Spaces before a quote are not part of the value; before
			// anything else they are.
			if t.spaces {
				for j < n && text[j] == ' ' {
					j++
				}
			}
			switch {
			case j < n && text[j] == t.quote:
				if f, j, err = t.quoted(text, j+1, end); err != nil {
					return 0, false, err
				}
				quoted = true
			case j == n && j > i:
				// Whether a quote follows the spaces is not known.
				if err := end.ended(false); err != nil {
					return 0, false, err
				}
			}
		}
		if !quoted {
			if j, err = t.unquoted(text, i, end); err != nil {
				return 0, false, err
			}
			f = token{from: i, to: j}
		}
		t.tokens = append(t.tokens, f)
		bare = bare && f.empty()
		// Empty fields past the last one are passed over.
		if fields := len(t.tokens); !f.empty() || fields <= t.width || t.width == 0 {
			filled = fields
		}
		if j == n || text[j] == '\n' || text[j] == '\r' {
			i = j
			break
		}
		i = j + len(t.delimiter)
	}
	// The record ends here. A line of one empty field is blank. In a file of
	// one column so is one with more empty fields after it, since DuckDB
	// does not tell the two apart.
	blank = bare && (len(t.tokens) == 1 || t.width == 1)
	if !blank {
		if err := t.checked(filled); err != nil {
			return 0, false, err
		}
	}
	next = i
	if i < n {
		size, err := t.lineBreak(text, i, end)
		if err != nil {
			return 0, false, err
		}
		next += size
	}
	if next-at > maxRecord {
		return 0, false, malformed(fmt.Sprintf("holds %s, and a record may hold %s at most", numtext.Count(int64(next-at), "byte"), numtext.Grouped(maxRecord)))
	}
	return next, blank, nil
}

// unquoted reads a field with no quotes from text[from], and returns where
// the delimiter, the line break or the end that closes it is.
func (t *tokenizer) unquoted(text []byte, from int, end ending) (at int, err error) {
	n := len(text)
	for j := from; ; j++ {
		for j < n && !t.stops[text[j]] {
			j++
		}
		if j == n {
			return n, end.ended(false)
		}
		if c := text[j]; c == '\n' || c == '\r' || len(t.delimiter) == 1 {
			return j, nil
		}
		if n-j < len(t.delimiter) {
			// The first bytes of a delimiter, and then the end.
			if err := end.ended(false); err != nil {
				return 0, err
			}
		} else if t.delimited(text, j) {
			return j, nil
		}
	}
}

// lineBreak is the size of the line break at text[at]. Every one outside
// quotes is the same in one file.
func (t *tokenizer) lineBreak(text []byte, at int, end ending) (size int, err error) {
	found, size := lineFeed, 1
	if text[at] == '\r' {
		found = carriageReturn
		switch {
		case at+1 == len(text) && end.kind == cut:
		case at+1 == len(text):
			// Whether a line feed follows is not known.
			if err := end.ended(false); err != nil {
				return 0, err
			}
		case text[at+1] == '\n':
			found, size = both, 2
		}
	}
	if t.newline == noNewline {
		t.newline = found
	}
	if t.newline != found {
		return 0, malformed(fmt.Sprintf("has the line break %s outside quotes, and the lines before it end in %s: a file that mixes the two is not read", found, t.newline))
	}
	return size, nil
}

// checked holds a record to the number of fields every one has.
func (t *tokenizer) checked(fields int) error {
	if t.width == 0 || fields == t.width {
		return nil
	}
	of := "its header names " + numtext.Count(int64(t.width), "column")
	if t.noHeader {
		of = "its first record has " + fmt.Sprint(t.width)
	}
	return malformed(fmt.Sprintf("has %s, and %s", numtext.Count(int64(fields), "field"), of))
}

// quoted reads a quoted field from after its opening quote, and returns
// where the delimiter, the line break or the end that closes the field is.
func (t *tokenizer) quoted(text []byte, from int, end ending) (f token, at int, err error) {
	f = token{from: from, quoted: true}
	n := len(text)
	j := from
	for {
		k := bytes.IndexByte(text[j:], t.quote)
		stop := n
		if k >= 0 {
			stop = j + k
		}
		if t.escape != t.quote {
			if e := bytes.IndexByte(text[j:stop], t.escape); e >= 0 {
				// The byte after an escape is a character of the value.
				f.escaped = true
				if j+e+1 == n {
					if err := end.ended(true); err != nil {
						return f, 0, err
					}
					return f, 0, malformed("opens a quote that is never closed")
				}
				j += e + 2
				continue
			}
		}
		if k < 0 {
			if err := end.ended(true); err != nil {
				return f, 0, err
			}
			return f, 0, malformed("opens a quote that is never closed")
		}
		j = stop
		if t.escape == t.quote {
			if j+1 == n {
				// Whether this quote closes the value or is the first of
				// two is not known.
				if err := end.ended(true); err != nil {
					return f, 0, err
				}
			} else if text[j+1] == t.quote {
				f.escaped = true
				j += 2
				continue
			}
		}
		f.to = j
		j++
		break
	}
	// Only spaces may stand between the closing quote and the field's end.
	if t.spaces {
		for j < n && text[j] == ' ' {
			j++
		}
	}
	switch {
	case j == n:
		if err := end.ended(false); err != nil {
			return f, 0, err
		}
	case text[j] == '\n' || text[j] == '\r':
	case n-j < len(t.delimiter) && bytes.HasPrefix(t.delimiter, text[j:]):
		// The first bytes of a delimiter, and then the end.
		if err := end.ended(false); err != nil {
			return f, 0, err
		}
		fallthrough
	case !t.delimited(text, j):
		return f, 0, malformed(fmt.Sprintf("holds a quoted value with more after its closing quote: a quote inside quotes is written %c%c", t.escape, t.quote))
	}
	return f, j, nil
}

// value is a field's text. It is the file's own bytes, or where the field
// holds an escape the tokenizer's, good until its next value.
func (t *tokenizer) value(text []byte, f token) []byte {
	raw := text[f.from:f.to]
	if !f.escaped {
		return raw
	}
	out := t.scratch[:0]
	for {
		k := bytes.IndexByte(raw, t.escape)
		if k < 0 || k+1 == len(raw) {
			break
		}
		out = append(out, raw[:k]...)
		out = append(out, raw[k+1])
		raw = raw[k+2:]
	}
	t.scratch = append(out, raw...)
	return t.scratch
}
