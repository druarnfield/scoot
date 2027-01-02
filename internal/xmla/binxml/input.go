package binxml

import "fmt"

// input is the bytes of a document and how far they have been read. It is
// the only thing in the package that knows the document is whole and in
// memory: the scanner above it asks for the next byte or the next n bytes
// and is told when there are no more, so a reader that fills as a reply
// arrives can take its place (the SSAS reader spec #581, section 5).
//
// Nothing here allocates. A length read from the document is held against
// the bytes that are there before anything is made of it.
type input struct {
	doc []byte
	pos int
}

// offset is the number of bytes read so far.
func (in *input) offset() int { return in.pos }

// more says whether a byte is left.
func (in *input) more() bool { return in.pos < len(in.doc) }

// ended is the refusal of a document that ends too soon: it names the
// document's length, which is where the missing bytes would be.
func (in *input) ended(what string) error {
	return &Error{Offset: len(in.doc), Reason: "the document ends inside " + what}
}

// byte reads one byte of what.
func (in *input) byte(what string) (byte, error) {
	if in.pos >= len(in.doc) {
		return 0, in.ended(what)
	}
	b := in.doc[in.pos]
	in.pos++
	return b, nil
}

// peek is the next byte, unread.
func (in *input) peek() (byte, bool) {
	if in.pos >= len(in.doc) {
		return 0, false
	}
	return in.doc[in.pos], true
}

// take reads the next n bytes of what. n may be any length a document
// gives: one past the bytes that are there is a document that ends too
// soon. The bytes are the document's own and are not to be changed or kept.
func (in *input) take(n uint64, what string) ([]byte, error) {
	if n > uint64(len(in.doc)-in.pos) {
		return nil, in.ended(what)
	}
	p := in.doc[in.pos : in.pos+int(n)]
	in.pos += int(n)
	return p, nil
}

// refuse is an *Error at a byte of the document.
func refuse(at int, format string, args ...any) error {
	return &Error{Offset: at, Reason: fmt.Sprintf(format, args...)}
}
