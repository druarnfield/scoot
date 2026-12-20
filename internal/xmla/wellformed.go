package xmla

// What XML 1.0 forbids inside the text and the tags the row tokenizer reads.
// encoding/xml refuses the same, which the fuzz target FuzzRows checks.

import (
	"bytes"
	"errors"
	"unicode/utf8"
)

var (
	errText      = errors.New("the text holds a character or a \"]]>\" that XML does not allow")
	errAttribute = errors.New("an attribute is not well formed, or is one that is not read")
)

// suspect marks the bytes that make a text worth a second look: the control
// characters XML forbids, ']', and every byte outside ASCII.
var suspect = func() (t [256]bool) {
	for c := range t {
		t[c] = c < 0x20 && c != '\t' && c != '\n' && c != '\r' || c == ']' || c >= utf8.RuneSelf
	}
	return t
}()

// scanPiece is how much of a cell is walked without a function call (see
// rows.go).
const scanPiece = 4 << 10

// checkText reports text, as written, that XML does not allow between tags. It leaves references to unescape.
func checkText(text []byte) error {
	if anySuspect(text) && (!allowed(text) || bytes.Contains(text, []byte("]]>"))) {
		return errText
	}
	return nil
}

func anySuspect(b []byte) bool {
	for len(b) > 0 {
		n := min(len(b), scanPiece)
		if holdsSuspect(b[:n]) {
			return true
		}
		b = b[n:]
	}
	return false
}

// holdsSuspect is not inlined, so that each piece is a function call.
//
//go:noinline
func holdsSuspect(b []byte) bool {
	for _, c := range b {
		if suspect[c] {
			return true
		}
	}
	return false
}

// allowed reports whether text is UTF-8 and every character one of XML's.
func allowed(text []byte) bool {
	return utf8.Valid(text) && bytes.IndexFunc(text, forbidden) < 0
}

// forbidden reports a character outside XML 1.0's production 2. Text that is
// UTF-8 holds no surrogate and nothing past U+10FFFF.
func forbidden(r rune) bool {
	return r < 0x20 && r != '\t' && r != '\n' && r != '\r' || r == 0xFFFE || r == 0xFFFF
}

// checkAttributes checks the attributes of one start tag, as written. Names
// are ASCII with at most one prefix, and a value holds no reference: SSAS
// writes xsi:type and xsi:nil, and no others have been seen.
func checkAttributes(attrs []byte) error {
	for attrs = trimSpace(attrs); len(attrs) > 0; attrs = trimSpace(attrs) {
		eq := bytes.IndexByte(attrs, '=')
		if eq < 0 || !asciiName(bytes.TrimRight(attrs[:eq], " \t\r\n")) {
			return errAttribute
		}
		attrs = trimSpace(attrs[eq+1:])
		if len(attrs) == 0 || attrs[0] != '"' && attrs[0] != '\'' {
			return errAttribute
		}
		end := bytes.IndexByte(attrs[1:], attrs[0])
		if end < 0 {
			return errAttribute
		}
		value := attrs[1 : 1+end]
		if bytes.IndexByte(value, '<') >= 0 || bytes.IndexByte(value, '&') >= 0 || anySuspect(value) && !allowed(value) {
			return errAttribute
		}
		attrs = attrs[end+2:]
	}
	return nil
}

func trimSpace(b []byte) []byte { return bytes.TrimLeft(b, " \t\r\n") }

const (
	nameLetters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ_"
	nameBytes   = nameLetters + "0123456789-."
)

// asciiName reports whether b is an ASCII XML name, with or without a prefix.
func asciiName(b []byte) bool {
	if prefix, local, ok := bytes.Cut(b, []byte(":")); ok {
		return asciiPart(prefix) && asciiPart(local)
	}
	return asciiPart(b)
}

func asciiPart(b []byte) bool {
	return len(b) > 0 && bytes.IndexByte([]byte(nameLetters), b[0]) >= 0 && len(bytes.TrimLeft(b, nameBytes)) == 0
}
