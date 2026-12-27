package csvtokenizer

import (
	"bytes"
	"errors"
)

// The tokenizer of the tracer's one dialect: a comma between fields, a
// double quote around a field that needs one, a quote inside it written
// twice, and a record ended by \n or \r\n. An empty field with no quotes is
// told apart from a quoted one.

// field is one field of a record: buf[from:to], inside its quotes when it
// has them.
type field struct {
	from, to int
	// quoted says the field was written in quotes, and doubled that it
	// holds a quote written twice, which value takes out.
	quoted, doubled bool
}

// record is the tokenizer of one goroutine: the fields of the record it
// last read, and memory it reuses.
type record struct {
	fields []field
	// end is how the record ended.
	end     lineEnd
	scratch []byte
}

// lineEnd is how a record ended: with the file, with \n or with \r\n.
type lineEnd uint8

const (
	noEnd lineEnd = iota
	lf
	crlf
)

// errMore says the record does not end in the bytes given: the caller reads
// further and asks again.
var errMore = errors.New("the record does not end in these bytes")

// What a malformed record is refused for.
var (
	errOpenQuote  = errors.New("a quoted value is never closed")
	errAfterQuote = errors.New("a closing quote is followed by something other than a comma or the end of the line")
	errLoneReturn = errors.New("a carriage return outside quotes is not followed by a line feed")
)

// ends are the bytes that end an unquoted field. A quote does not: it opens
// a quoted field only as a field's first byte.
var ends = [256]bool{',': true, '\n': true, '\r': true}

// read tokenizes the record that starts at buf[at] and returns where the
// next one starts. whole says buf runs to the end of the file, so a record
// with no line end is the last and not one cut short. A blank line is a
// record of one field that is not there.
func (r *record) read(buf []byte, at int, whole bool) (next int, err error) {
	r.fields, r.end = r.fields[:0], noEnd
	n := len(buf)
	i := at
	for {
		var f field
		if i < n && buf[i] == '"' {
			f, i, err = quotedField(buf, i, whole)
			if err != nil {
				return 0, err
			}
			// After the closing quote: a comma, a line end, or the file's.
			if i < n && !ends[buf[i]] {
				return 0, errAfterQuote
			}
		} else {
			j := i
			for j < n && !ends[buf[j]] {
				j++
			}
			f = field{from: i, to: j}
			i = j
		}
		r.fields = append(r.fields, f)
		switch {
		case i == n:
			if !whole {
				return 0, errMore
			}
			return n, nil
		case buf[i] == '\n':
			r.end = lf
			return i + 1, nil
		case buf[i] == '\r':
			if i+1 == n && !whole {
				return 0, errMore
			}
			if i+1 == n || buf[i+1] != '\n' {
				return 0, errLoneReturn
			}
			r.end = crlf
			return i + 2, nil
		}
		i++ // the comma
	}
}

// quotedField reads the field whose opening quote is buf[at], and returns
// where the byte after its closing quote is.
func quotedField(buf []byte, at int, whole bool) (field, int, error) {
	f := field{from: at + 1, quoted: true}
	n := len(buf)
	j := at + 1
	for {
		k := bytes.IndexByte(buf[j:], '"')
		if k < 0 {
			if whole {
				return f, 0, errOpenQuote
			}
			return f, 0, errMore
		}
		j += k
		if j+1 == n && !whole {
			// The next byte says whether this quote closes the field.
			return f, 0, errMore
		}
		if j+1 < n && buf[j+1] == '"' {
			f.doubled = true
			j += 2
			continue
		}
		f.to = j
		return f, j + 1, nil
	}
}

// value is a field's text. It is valid until the next call of value or of
// read, and is the file's own bytes unless the field holds a doubled quote.
func (r *record) value(buf []byte, f field) []byte {
	raw := buf[f.from:f.to]
	if !f.doubled {
		return raw
	}
	out := r.scratch[:0]
	for {
		k := bytes.IndexByte(raw, '"')
		if k < 0 {
			break
		}
		out = append(out, raw[:k+1]...)
		raw = raw[k+2:]
	}
	r.scratch = append(out, raw...)
	return r.scratch
}

// null says the field is an empty value with no quotes: not there.
func (f field) null() bool { return !f.quoted && f.from == f.to }

// state is where a byte of the file stands among its quotes.
type state uint8

const (
	// unquoted: outside any quoted value.
	unquoted state = iota
	// quoted: inside a quoted value.
	quoted
	// closing: inside a quoted value, and the byte before is a quote that
	// either closes the value or is the first of a doubled one. The next
	// byte says which.
	closing
)

// A quote opens a quoted value only where a value starts: after a comma, a
// line end, or nothing. Anywhere else outside a quoted value it is a
// character of the value, as DuckDB has it, so a count of the quotes does
// not say where a value is open. Both functions below follow the quotes
// alone, a search for the next at a time, and look at the byte before each.

// after is the state after buf, when buf[at] is in the state s. buf[at-1]
// is the byte of the file before it; at 0 a record starts.
func after(buf []byte, at int, s state) state {
	for at < len(buf) {
		switch s {
		case closing:
			if s = unquoted; buf[at] == '"' {
				s = quoted
				at++
			}
		case quoted:
			k := bytes.IndexByte(buf[at:], '"')
			if k < 0 {
				return quoted
			}
			at += k + 1
			s = closing
		case unquoted:
			k := bytes.IndexByte(buf[at:], '"')
			if k < 0 {
				return unquoted
			}
			at += k
			if at == 0 || buf[at-1] == ',' || buf[at-1] == '\n' {
				s = quoted
			}
			at++
		}
	}
	return s
}

// firstRecord is where the first record that starts after buf[at] starts,
// when buf[at] is in the state s, or len(buf) when none starts in buf.
func firstRecord(buf []byte, at int, s state) int {
	for at < len(buf) {
		switch s {
		case closing:
			if s = unquoted; buf[at] == '"' {
				s = quoted
				at++
			}
		case quoted:
			k := bytes.IndexByte(buf[at:], '"')
			if k < 0 {
				return len(buf)
			}
			at += k + 1
			s = closing
		case unquoted:
			k := bytes.IndexAny(buf[at:], "\"\n")
			if k < 0 {
				return len(buf)
			}
			at += k
			if buf[at] == '\n' {
				return at + 1
			}
			if at == 0 || buf[at-1] == ',' || buf[at-1] == '\n' {
				s = quoted
			}
			at++
		}
	}
	return len(buf)
}
