package binxml

import (
	"fmt"
	"io"
)

// input is the bytes of a document and how far they have been read. It is
// the only thing in the package that knows where the bytes come from: a
// document that is whole and in memory, which Decode reads, or one that
// arrives from a source, which a Reader reads (the SSAS reader spec #581,
// section 5). The scanner above it asks for the next byte or the next n
// bytes and is told when there are no more.
//
// Of a document in memory nothing here allocates. Of one that arrives it
// keeps a buffer of the bytes not yet read: the buffer grows with the bytes
// that have arrived, never with a length the document gives.
type input struct {
	// doc is the document, or of one that arrives the bytes in hand.
	doc []byte
	pos int
	// base is how many bytes of the document came before doc[0].
	base int
	// src is where the rest of a document that arrives comes from. It is
	// nil for a document in memory.
	src io.Reader
	// err is what src ended with: io.EOF at the document's end.
	err error
	// cut is set once the document has ended too soon.
	cut bool
}

// minBuffer is the least an input reads of its source at a time.
const minBuffer = 64 << 10

// offset is the number of bytes read so far.
func (in *input) offset() int { return in.base + in.pos }

// more says whether a byte is left to read. It is true too when the source
// has failed, so that the read that follows gives the source's error.
func (in *input) more() bool {
	return in.pos < len(in.doc) || in.fill(1) || in.failed()
}

// failed says whether the source ended with an error that is not its end.
func (in *input) failed() bool { return in.err != nil && in.err != io.EOF }

// fill reads from the source until n bytes are in hand, and says whether
// they are. The bytes handed out before are no longer valid after it.
func (in *input) fill(n uint64) bool {
	for uint64(len(in.doc)-in.pos) < n {
		if in.src == nil || in.err != nil {
			return false
		}
		in.read()
	}
	return true
}

// read reads once from the source, after making room: the bytes already
// read are dropped, and a buffer that is full of unread ones is doubled.
func (in *input) read() {
	if in.pos > 0 {
		in.base += in.pos
		in.doc = in.doc[:copy(in.doc, in.doc[in.pos:])]
		in.pos = 0
	}
	if len(in.doc) == cap(in.doc) {
		grown := make([]byte, len(in.doc), max(2*cap(in.doc), minBuffer))
		copy(grown, in.doc)
		in.doc = grown
	}
	// A source that gives nothing and no error, again and again, would
	// never end.
	for range 100 {
		n, err := in.src.Read(in.doc[len(in.doc):cap(in.doc)])
		in.doc = in.doc[:len(in.doc)+n]
		in.err = err
		if n > 0 || err != nil {
			return
		}
	}
	in.err = io.ErrNoProgress
}

// ended is the error of a document whose bytes ran out inside what: the
// source's own error when it failed, and otherwise the refusal of a
// document that ends too soon, which names the document's length, where the
// missing bytes would be.
func (in *input) ended(what string) error {
	// A length that no document holds is known to be past the end before
	// the end is reached: the rest is read past, to find where that is.
	for in.src != nil && in.err == nil {
		in.pos = len(in.doc)
		in.read()
	}
	if in.failed() {
		return in.err
	}
	in.cut = true
	return &Error{Offset: in.base + len(in.doc), Reason: "the document ends inside " + what}
}

// byte reads one byte of what.
func (in *input) byte(what string) (byte, error) {
	if in.pos >= len(in.doc) && !in.fill(1) {
		return 0, in.ended(what)
	}
	b := in.doc[in.pos]
	in.pos++
	return b, nil
}

// peek is the next byte, unread.
func (in *input) peek() (byte, bool) {
	if in.pos >= len(in.doc) && !in.fill(1) {
		return 0, false
	}
	return in.doc[in.pos], true
}

// ahead is the next n bytes of what, unread: take gives the same bytes.
func (in *input) ahead(n uint64, what string) ([]byte, error) {
	if n > uint64(len(in.doc)-in.pos) && !in.fill(n) {
		return nil, in.ended(what)
	}
	return in.doc[in.pos : in.pos+int(n)], nil
}

// take reads the next n bytes of what. n may be any length a document
// gives: one past the bytes that are there is a document that ends too
// soon. The bytes are the document's own, or the buffer's: they are not to
// be changed, and are valid until the next read.
func (in *input) take(n uint64, what string) ([]byte, error) {
	p, err := in.ahead(n, what)
	if err != nil {
		return nil, err
	}
	in.pos += int(n)
	return p, nil
}

// refuse is an *Error at a byte of the document.
func refuse(at int, format string, args ...any) error {
	return &Error{Offset: at, Reason: fmt.Sprintf(format, args...)}
}
