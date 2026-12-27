package fileread

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/druarnfield/scoot/internal/numtext"
)

// Scoot's own reading of a CSV data file (ADR 0025; #402). DuckDB gives the
// rows, and is not enough alone: it reads a zstd file that was cut short as
// far as it goes, a big-endian UTF-16 file as no rows, a wrong byte in a
// column that is not loaded without a word, and names a malformed row by a
// line that is wrong below a quoted line break. So the scan reads the whole
// file beside it, by the same dialect: it finds the header, counts the
// records, and says which one is malformed and how. It keeps no value but
// the first record's.
//
// What counts as a record is DuckDB's rule, and a test holds the two
// together: a blank line is none, and spaces around a quoted field are not
// part of its value.

// newline is how a file's lines end.
type newline int

const (
	noNewline newline = iota
	lineFeed
	carriageReturn
	both
)

func (n newline) String() string { return [...]string{"none", "LF", "CR", "CRLF"}[n] }

// field is one field of the first record.
type field struct {
	text string
	// empty says there is nothing between its delimiters, not even quotes.
	empty bool
}

// scan is the scan of one data file.
type scan struct {
	ctx     context.Context
	text    *text
	dialect Dialect
	// stops are the bytes that end a run of an unquoted field's.
	stops [256]bool

	// buf[pos:] is read and not yet scanned, and base how many bytes of the
	// text are before buf. end is why no more is read.
	buf  []byte
	pos  int
	base int64
	end  error

	newline newline
	// skipped says the lines above the header are passed over, and headed
	// that the header is.
	skipped, headed bool
	// skippedQuote says one of those lines holds a quote. DuckDB takes it to
	// open a quoted value, and would then skip more than the lines.
	skippedQuote bool
	// width is how many fields a record has, 0 while that is not known.
	width int
	// records are the records read whole, the header not one of them: the
	// record being read is the one after them.
	records int64
	// longest is the size of the longest record in bytes of UTF-8, and
	// longestAt its number.
	longest, longestAt int64
}

const scanBytes = 256 << 10

// openScan opens a data file, of a filled dialect, and passes over the lines
// above its header.
func openScan(ctx context.Context, file DataFile, dialect Dialect) (*scan, error) {
	in, err := openText(file, dialect.Encoding)
	if err != nil {
		return nil, err
	}
	s := &scan{ctx: ctx, text: in, dialect: dialect, buf: make([]byte, 0, scanBytes)}
	s.stops['\n'], s.stops['\r'], s.stops[dialect.Delimiter[0]] = true, true, true
	if err := s.skip(dialect.SkipRows); err != nil {
		in.close()
		return nil, err
	}
	return s, nil
}

func (s *scan) close() { s.text.close() }

// unread is the text the scan has not come to.
func (s *scan) unread() io.Reader {
	return io.MultiReader(bytes.NewReader(s.buf[s.pos:]), s.text)
}

// errNoRecord is a file that holds no record.
var errNoRecord = errors.New("the file holds no record")

// first reads the first record, which is the header where the file has one,
// or errNoRecord. empty says the file holds no byte.
func (s *scan) first() (fields []field, empty bool, err error) {
	found, err := s.record(&fields)
	switch {
	case err != nil:
		return nil, false, err
	case !found:
		return nil, s.base+int64(len(s.buf)) == 0, errNoRecord
	}
	if s.dialect.NoHeader {
		s.records = 1
	} else {
		s.headed = true
	}
	return fields, false, nil
}

// firstRow is the number of the first row DuckDB gives of the file: a
// record is numbered from 1, and the header, which is a row to DuckDB, is 0.
func (s *scan) firstRow() int64 {
	if s.dialect.NoHeader {
		return 1
	}
	return 0
}

// rest reads every record after the first, each of width fields, until the
// context ends. Its error is of the first that is malformed.
func (s *scan) rest(ctx context.Context, width int) error {
	s.ctx, s.width = ctx, width
	for {
		start := s.base + int64(s.pos)
		found, err := s.record(nil)
		if err != nil || !found {
			return err
		}
		s.records++
		if size := s.base + int64(s.pos) - start; size > s.longest {
			s.longest, s.longestAt = size, s.records
		}
	}
}

// more reads on, keeping what is not yet scanned, and says whether there was
// any more.
func (s *scan) more() (bool, error) {
	if s.end == nil {
		if s.ctx.Err() != nil {
			return false, context.Cause(s.ctx)
		}
		s.base += int64(s.pos)
		s.buf = s.buf[:copy(s.buf[:cap(s.buf)], s.buf[s.pos:])]
		s.pos = 0
		n, err := s.text.Read(s.buf[len(s.buf):cap(s.buf)])
		s.buf, s.end = s.buf[:len(s.buf)+n], err
		if n > 0 {
			return true, nil
		}
	}
	switch {
	case s.end == nil || s.end == io.EOF:
		return false, nil
	case errors.As(s.end, new(errDamaged)):
		return false, s.end
	case errors.As(s.end, new(errEncoding)):
		return false, s.fault("%v", s.end)
	}
	return false, fmt.Errorf("could not be read: %w", pathless(s.end))
}

// at reads until n bytes are there to scan, and says whether they are.
func (s *scan) at(n int) (bool, error) {
	for len(s.buf)-s.pos < n {
		if more, err := s.more(); !more {
			return false, err
		}
	}
	return true, nil
}

// fault is a file that is malformed, by the record that is.
func (s *scan) fault(format string, args ...any) error {
	where := fmt.Sprintf("record %d", s.records+1)
	switch {
	case !s.skipped:
		where = "a line above its header"
		if s.dialect.NoHeader {
			where = "a line above its first record"
		}
	case !s.headed && !s.dialect.NoHeader:
		where = "its header"
	}
	return fmt.Errorf("could not be read: %s %s", where, fmt.Sprintf(format, args...))
}

// skip passes over lines, which are not records: a quote in one is a
// character like any other.
func (s *scan) skip(lines int) error {
	for line := range lines {
		any := false
		for {
			there, err := s.at(1)
			if err != nil {
				return err
			}
			if !there {
				if !any && (line > 0 || s.base+int64(len(s.buf)) > 0) {
					return fmt.Errorf("could not be read: it has %s, and skip_rows passes over %d", numtext.Count(int64(line), "line"), lines)
				}
				break
			}
			any = true
			rest := s.buf[s.pos:]
			to := bytes.IndexAny(rest, "\r\n")
			ended := to >= 0
			if !ended {
				to = len(rest)
			}
			if s.dialect.Quote != "" && bytes.IndexByte(rest[:to], s.dialect.Quote[0]) >= 0 {
				s.skippedQuote = true
			}
			s.pos += to
			if !ended {
				continue
			}
			if err := s.lineBreak(); err != nil {
				return err
			}
			break
		}
	}
	s.skipped = true
	return nil
}

// lineBreak passes over the line break the scan stands at. Every one outside
// quotes is the same in one file.
func (s *scan) lineBreak() error {
	found, size := lineFeed, 1
	if s.buf[s.pos] == '\r' {
		found = carriageReturn
		pair, err := s.at(2)
		if err != nil {
			return err
		}
		if pair && s.buf[s.pos+1] == '\n' {
			found, size = both, 2
		}
	}
	if s.newline == noNewline {
		s.newline = found
	}
	if s.newline != found {
		return s.fault("has the line break %s outside quotes, and the lines before it end in %s: a file that mixes the two is not read", found, s.newline)
	}
	s.pos += size
	return nil
}

// record reads the next record, passing over blank lines, and says whether
// there was one. Its fields are added to into, unless that is nil.
func (s *scan) record(into *[]field) (bool, error) {
	fields, filled, bare := 0, 0, true
	for {
		empty, err := s.field(into)
		if err != nil {
			return false, err
		}
		fields++
		bare = bare && empty
		// Empty fields past the last one are passed over.
		if !empty || fields <= s.width || s.width == 0 {
			filled = fields
		}
		there, err := s.at(1)
		if err != nil {
			return false, err
		}
		if there && s.buf[s.pos] != '\n' && s.buf[s.pos] != '\r' {
			s.pos += len(s.dialect.Delimiter)
			continue
		}
		// The record ends here. A line of one empty field is blank. In a
		// file of one column so is one with more empty fields after it,
		// since DuckDB does not tell the two apart.
		blank := bare && (fields == 1 || s.width == 1)
		if !blank {
			if err := s.checked(filled); err != nil {
				return false, err
			}
		}
		if there {
			if err := s.lineBreak(); err != nil {
				return false, err
			}
		}
		if !blank || !there {
			return !blank, nil
		}
		if into != nil {
			*into = (*into)[:0]
		}
		fields, filled = 0, 0
	}
}

// checked holds a record to the number of fields every one has.
func (s *scan) checked(fields int) error {
	if s.width == 0 || fields == s.width {
		return nil
	}
	of := "its header names " + numtext.Count(int64(s.width), "column")
	if s.dialect.NoHeader {
		of = "its first record has " + fmt.Sprint(s.width)
	}
	return s.fault("has %s, and %s", numtext.Count(int64(fields), "field"), of)
}

// field reads one field, up to the delimiter, the line break or the end that
// closes it, and says whether it is empty and not in quotes.
func (s *scan) field(into *[]field) (empty bool, err error) {
	quoting := s.dialect.Quote != ""
	var value []byte
	size := 0
	take := func(b []byte) {
		size += len(b)
		if into != nil {
			value = append(value, b...)
		}
	}
	closed := func() (bool, error) {
		if into != nil {
			*into = append(*into, field{text: string(value), empty: size == 0})
		}
		return size == 0, nil
	}
	// Spaces before a quote are not part of the value; before anything else
	// they are.
	if quoting {
		spaces, err := s.spaces()
		if err != nil {
			return false, err
		}
		there, err := s.at(1)
		if err != nil {
			return false, err
		}
		if there && s.buf[s.pos] == s.dialect.Quote[0] {
			s.pos++
			return false, s.quoted(into)
		}
		for range spaces {
			take([]byte{' '})
		}
	}
	for {
		there, err := s.at(1)
		if err != nil {
			return false, err
		}
		if !there {
			return closed()
		}
		rest := s.buf[s.pos:]
		n := 0
		for n < len(rest) && !s.stops[rest[n]] {
			n++
		}
		take(rest[:n])
		s.pos += n
		if n == len(rest) {
			continue
		}
		if b := s.buf[s.pos]; b == '\n' || b == '\r' {
			return closed()
		}
		delimiter, err := s.delimiter()
		if err != nil {
			return false, err
		}
		if delimiter {
			return closed()
		}
		take(s.buf[s.pos : s.pos+1])
		s.pos++
	}
}

// delimiter says whether the scan stands at one.
func (s *scan) delimiter() (bool, error) {
	n := len(s.dialect.Delimiter)
	if n > 1 {
		if there, err := s.at(n); !there {
			return false, err
		}
	}
	return string(s.buf[s.pos:s.pos+n]) == s.dialect.Delimiter, nil
}

// spaces passes over spaces, and says how many. A space that is the
// delimiter is none.
func (s *scan) spaces() (int, error) {
	n := 0
	for s.dialect.Delimiter != " " {
		there, err := s.at(1)
		if err != nil {
			return 0, err
		}
		if !there || s.buf[s.pos] != ' ' {
			break
		}
		s.pos++
		n++
	}
	return n, nil
}

// quoted reads a quoted field from after its opening quote.
func (s *scan) quoted(into *[]field) error {
	quote, escape := s.dialect.Quote[0], s.dialect.Escape[0]
	var value []byte
	take := func(b []byte) {
		if into != nil {
			value = append(value, b...)
		}
	}
	for {
		there, err := s.at(1)
		if err != nil {
			return err
		}
		if !there {
			return s.fault("opens a quote that is never closed")
		}
		rest := s.buf[s.pos:]
		n := bytes.IndexByte(rest, quote)
		if n < 0 {
			n = len(rest)
		}
		if escape != quote {
			if to := bytes.IndexByte(rest[:n], escape); to >= 0 {
				n = to
			}
		}
		take(rest[:n])
		s.pos += n
		if n == len(rest) {
			continue
		}
		pair, err := s.at(2)
		if err != nil {
			return err
		}
		if s.buf[s.pos] == escape && pair && (escape != quote || s.buf[s.pos+1] == quote) {
			take(s.buf[s.pos+1 : s.pos+2])
			s.pos += 2
			continue
		}
		if s.buf[s.pos] == escape && escape != quote {
			s.pos++
			continue // the end, which the next turn meets
		}
		s.pos++
		break
	}
	// Only spaces may stand between the closing quote and the field's end.
	if _, err := s.spaces(); err != nil {
		return err
	}
	there, err := s.at(1)
	if err != nil {
		return err
	}
	if there && s.buf[s.pos] != '\n' && s.buf[s.pos] != '\r' {
		delimiter, err := s.delimiter()
		if err != nil {
			return err
		}
		if !delimiter {
			return s.fault("holds a quoted value with more after its closing quote: a quote inside quotes is written %s%s", s.dialect.Escape, s.dialect.Quote)
		}
	}
	if into != nil {
		*into = append(*into, field{text: string(value)})
	}
	return nil
}
