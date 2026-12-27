package fileread

import "bytes"

// Where a range of a CSV file's text stands among the file's quotes (ADR
// 0025 as amended; #432). A file is cut into ranges of so many bytes, and a
// line break is the end of a record only outside quotes, so whoever reads a
// range must know whether its first byte is inside a quoted value. That is
// not known until every range before it is read. So each range is followed
// from every state it may start in, all ranges at once, and the ranges are
// then gone through in order: each one's start picks which of its ends is
// the next one's start.
//
// A count of the quotes would not do: a quote opens a quoted value only
// where a field starts, and anywhere else outside one it is a character
// (5" nail). The following looks for quotes alone, a search at a time, and
// at what stands before each.

// state is where a byte of the text stands among its quotes.
type state uint8

const (
	// atField: outside quotes, with nothing but spaces since the delimiter
	// or the line break before. A quote here opens a quoted value.
	atField state = iota
	// inValue: outside quotes, in a value or after a closing quote. A quote
	// here is a character.
	inValue
	// inQuotes: inside a quoted value.
	inQuotes
	// closing: inside a quoted value whose escape is its quote, and the
	// byte before is a quote: it closed the value, or is the first of two.
	closing
	// escaped: inside a quoted value, and the byte before is an escape that
	// is not the quote: this byte is a character whatever it is.
	escaped
	states
)

// startStates are the states a range of a file so written may start in.
func (d *notation) startStates() []state {
	switch {
	case !d.quoting:
		return []state{atField}
	case d.escape == d.quote:
		return []state{atField, inValue, inQuotes, closing}
	}
	return []state{atField, inValue, inQuotes, escaped}
}

// leadBytes is how many bytes of the text before a range are held with it:
// the last says whether a line ended there, and a delimiter of several bytes
// may have started there.
const leadBytes = 3

// follow goes through the range buf[lead:], whose first byte is in the state
// s, with buf[:lead] the bytes of the text before it, of which there is one
// at least. It returns where in buf the first record starts that starts in
// the range, or -1 when none does, and the state the byte after the range
// is in.
func (d *notation) follow(buf []byte, lead int, s state) (first int, end state) {
	n := len(buf)
	first = -1
	i := lead
	// Outside quotes: buf[since:i] is outside them, and fresh says a field
	// may still start at since.
	quoted, since, fresh := false, lead, s == atField
	switch s {
	case inQuotes:
		quoted = true
	case escaped:
		quoted, i = true, i+1
	case closing:
		if buf[i] == d.quote {
			quoted, i = true, i+1
		}
	default:
		// A record starts with the range where a line ended just before it.
		if before := buf[lead-1]; before == '\n' || before == '\r' && buf[lead] != '\n' {
			first = lead
		}
	}
	for i < n {
		if quoted {
			var in state
			if i, in = d.through(buf, i); in != inValue {
				return first, in
			}
			quoted, since, fresh = false, i, false
			continue
		}
		// To the next quote, or until a record has started to the next
		// line break.
		p := i
		switch {
		case first < 0:
			for p < n && buf[p] != '\n' && buf[p] != '\r' && (!d.quoting || buf[p] != d.quote) {
				p++
			}
		case !d.quoting:
			p = n
		default:
			if k := bytes.IndexByte(buf[i:], d.quote); k >= 0 {
				p = i + k
			} else {
				p = n
			}
		}
		if p == n {
			break
		}
		i = p + 1
		switch {
		case buf[p] == '\n' || buf[p] == '\r':
			first = lineAfter(buf, p)
		case d.fieldStartsAt(buf, p, since, fresh):
			quoted = true
		}
	}
	switch {
	case quoted:
		return first, inQuotes
	case !d.quoting || d.fieldStartsAt(buf, n, since, fresh):
		return first, atField
	}
	return first, inValue
}

// through goes through a quoted value from buf[i], which is inside it, and
// returns where the byte after its closing quote is, as inValue. Where the
// range ends first it returns the state the byte after the range is in.
func (d *notation) through(buf []byte, i int) (at int, in state) {
	n := len(buf)
	for i < n {
		k := bytes.IndexByte(buf[i:], d.quote)
		stop := n
		if k >= 0 {
			stop = i + k
		}
		if d.escape != d.quote {
			if e := bytes.IndexByte(buf[i:stop], d.escape); e >= 0 {
				if i+e+1 == n {
					return n, escaped
				}
				i += e + 2
				continue
			}
		}
		switch {
		case k < 0:
			return n, inQuotes
		case d.escape != d.quote:
		case stop+1 == n:
			return n, closing
		case buf[stop+1] == d.quote:
			i = stop + 2
			continue
		}
		return stop + 1, inValue
	}
	return n, inQuotes
}

// lineAfter is where the line starts that follows the line break at buf[p],
// or -1 when that is not in buf: the range after this one then starts with
// it, and its own first byte and the one before say so.
func lineAfter(buf []byte, p int) int {
	next := p + 1
	if buf[p] == '\r' && next < len(buf) && buf[next] == '\n' {
		next++
	}
	if next >= len(buf) {
		return -1
	}
	return next
}

// fieldStartsAt says whether a field starts at buf[p] or in the spaces just
// before it, when buf[since:p] is outside quotes: whether a quote at p would
// open a quoted value.
func (d *notation) fieldStartsAt(buf []byte, p, since int, fresh bool) bool {
	q := p - 1
	if d.spaces {
		for q >= since && buf[q] == ' ' {
			q--
		}
	}
	if q < since {
		return fresh
	}
	return buf[q] == '\n' || buf[q] == '\r' || bytes.HasSuffix(buf[:q+1], d.delimiter)
}
