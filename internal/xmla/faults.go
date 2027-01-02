package xmla

// The errors a server reports (spec #123, section 7): a soap:Fault in place
// of a reply, or Exception and Messages inside one. They are known by their
// elements and their ErrorCode. The text of a message, faultcode and
// faultstring decide nothing; the last two are not read at all.

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

const nsException = "urn:schemas-microsoft-com:xml-analysis:exception"

const (
	// codeSessionGone: the server does not hold the session. The socket is
	// fine, and nothing more can be asked on it.
	codeSessionGone = "0xC10C000A"
	// codeLockConflict: the statement was cancelled because a processing
	// commit needed its locks. It is the one code worth trying again.
	codeLockConflict = "0xC11C0009"
)

// serverError is one Error element. In a fault and in Messages its code and
// description are attributes; inside a cell they are elements.
type serverError struct {
	CodeAttr        string `xml:"ErrorCode,attr"`
	DescriptionAttr string `xml:"Description,attr"`
	CodeText        string `xml:"ErrorCode"`
	DescriptionText string `xml:"Description"`
}

// code is the error's code as it is documented, in hexadecimal. The wire has
// it in decimal, and SSAS writes the same 32 bits sometimes unsigned and
// sometimes signed.
func (e serverError) code() string {
	s := strings.TrimSpace(e.CodeAttr + e.CodeText)
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n >= -1<<31 && n < 1<<32 {
		return fmt.Sprintf("0x%08X", uint32(n))
	}
	return s
}

func (e serverError) message() string { return e.DescriptionAttr + e.DescriptionText }

// soapFault is a soap:Fault element.
type soapFault struct {
	Errors []serverError `xml:"detail>Error"`
}

// newServerError is the error for what a server reported: the code and
// message of the first error, and every error in the text, in order, with
// repeats dropped.
func newServerError(kind ErrorKind, what string, errs []serverError) *Error {
	e := &Error{Kind: kind}
	var lines []string
	for i, se := range errs {
		code, message := se.code(), se.message()
		if i == 0 {
			e.Code, e.Message = code, message
		}
		line := code + " " + message
		if !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	e.text = what
	if len(lines) > 0 {
		e.text += ": " + strings.Join(lines, "; ")
	}
	return e
}

// statementError is the error for what a server reported about a statement.
// The stale session is a lost connection; everything else is the
// statement's. Any of the errors decides, not the first alone.
func statementError(what string, errs []serverError) *Error {
	e := newServerError(Statement, what, errs)
	has := func(code string) bool {
		return slices.ContainsFunc(errs, func(se serverError) bool { return se.code() == code })
	}
	if has(codeSessionGone) {
		e.Kind = Connection
	} else {
		e.Transient = has(codeLockConflict)
	}
	return e
}

// report collects what a reply's Exception and Messages elements say. The
// zero value has seen neither.
type report struct {
	exception bool
	errs      []serverError
}

// failed says whether the server has reported an error. Messages that hold
// only a Warning are not one.
func (p *report) failed() bool { return p.exception || len(p.errs) > 0 }

// read reads an Exception, a Messages or a soap:Fault element, whose start
// tag was just read, through its end tag and no further. A fault in a reply
// that has begun says what an Exception with its Messages says.
func (p *report) read(dec *xml.Decoder, start *xml.StartElement) error {
	switch start.Name.Local {
	case "Exception":
		p.exception = true
		return xmlError(dec.Skip())
	case "Fault":
		var fault soapFault
		if err := dec.DecodeElement(&fault, start); err != nil {
			return xmlError(err)
		}
		p.exception = true
		p.errs = append(p.errs, fault.Errors...)
		return nil
	}
	var messages struct {
		Errors []serverError `xml:"Error"`
	}
	if err := dec.DecodeElement(&messages, start); err != nil {
		return xmlError(err)
	}
	p.errs = append(p.errs, messages.Errors...)
	return nil
}

// failure is the error for a reply that failed. rest is what came of reading
// the reply after the first sign of the failure: nil when it was read to its
// end, which leaves the connection usable. Once the server has said what is
// wrong, that is the error, whatever becomes of the rest.
func (p *report) failure(rest error) error {
	if len(p.errs) == 0 && rest != nil {
		return rest
	}
	e := statementError("the server failed the statement", p.errs)
	e.whole = rest == nil
	return e
}

// isReport says whether an element is one that reports errors: Exception,
// Messages or a soap:Fault, wherever in the stream it sits.
func isReport(name xml.Name) bool {
	return isFault(name) || name.Space == nsException && (name.Local == "Exception" || name.Local == "Messages")
}

// readRest reads a failed reply to its end through p. Only end tags and more
// reports are read: a connection is not saved by draining a result.
func (p *report) readRest(dec *xml.Decoder) error {
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return xmlError(err)
		}
		if start, ok := tok.(xml.StartElement); ok {
			if !isReport(start.Name) {
				return responseError("an element, %s, follows the server's error", start.Name.Local)
			}
			if err := p.read(dec, &start); err != nil {
				return err
			}
		}
	}
}

// isFault says whether an element is a soap:Fault.
func isFault(name xml.Name) bool { return name.Local == "Fault" && name.Space == nsSOAP }

// readFault reads a soap:Fault, whose start tag was just read. read is the
// error when the fault itself cannot be read; rest is what came of reading
// the reply after it.
func readFault(dec *xml.Decoder, start *xml.StartElement) (errs []serverError, rest, read error) {
	var fault soapFault
	if err := dec.DecodeElement(&fault, start); err != nil {
		return nil, nil, xmlError(err)
	}
	var after report
	return fault.Errors, after.readRest(dec), nil
}

// socketError is an error from the socket, told apart from what the layers
// above it find wrong with the bytes.
type socketError struct{ err error }

func (e *socketError) Error() string { return e.err.Error() }
func (e *socketError) Unwrap() error { return e.err }

// errCut is a socket that closed inside a message. It is not itself
// io.ErrUnexpectedEOF, which io.ReadFull gives for a message that ends early
// on a socket that is open.
var errCut error = &socketError{fmt.Errorf("the server closed the connection inside a message: %w", io.ErrUnexpectedEOF)}

// socketReader marks the errors of a socket. io.EOF stays as it is, for the
// readers above to place.
type socketReader struct{ r io.Reader }

func (s socketReader) Read(p []byte) (int, error) {
	was := enter(PartWire)
	n, err := s.r.Read(p)
	leave(was)
	if err != nil && err != io.EOF {
		err = &socketError{err}
	}
	return n, err
}

// xmlError turns what encoding/xml finds wrong with a document into a
// Response error. An error from the layers below is left as it is.
func xmlError(err error) error {
	var classified *Error
	var socket *socketError
	if err == nil || errors.As(err, &classified) || errors.As(err, &socket) {
		return err
	}
	return &Error{Kind: Response, text: "the server's XML does not parse", err: err}
}
