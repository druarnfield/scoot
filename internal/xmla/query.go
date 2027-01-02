package xmla

// Query: one statement sent as an Execute with Format=Tabular, and the head
// of its response read up to the end of the schema block (spec #123,
// sections 3 and 4, "Reading a response").

import (
	"bufio"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"unicode/utf8"
)

// ErrBroken is the error from Query on a connection that cannot be used
// again: its last response was not read to the end, or its session is gone.
// Cancel, the deadline, a lost socket, a Response error, the stale session
// and rows closed before their end all leave it so. The client reads no
// response to its end to save a connection and never logs in again by
// itself: the caller opens another.
var ErrBroken = errors.New("xmla: the connection is broken")

// ErrClosed is the error of rows whose connection was closed before they
// were read to their end. It is not a cancel: errors.Is holds for neither
// context.Canceled nor context.DeadlineExceeded.
var ErrClosed = errors.New("xmla: the connection was closed before the statement's rows were read to their end")

// statement is one statement's hold on its context, from the moment it is
// sent until its last row is read (spec #123, section 6).
type statement struct {
	ctx context.Context
	// stop takes the context's hold off the socket. It reports false when
	// the context had ended first.
	stop func() bool
	// stopped is set, before the socket is closed, when the context ended
	// with the statement still in flight.
	stopped atomic.Bool
}

// begin ties the socket to the statement's context: when the context ends,
// by cancel or by its deadline, the socket is closed, which ends a read or a
// write in flight. Nothing else is done: no XMLA Cancel is sent, and the
// server is left to find the session idle.
func (c *Conn) begin(ctx context.Context) *statement {
	s := &statement{ctx: ctx}
	s.stop = context.AfterFunc(ctx, func() {
		s.stopped.Store(true)
		_ = c.nc.Close()
	})
	c.stmt = s
	return s
}

// end is called once when a statement is over, with the error that ended it
// or nil when its response was read to the end. It returns the error for
// the caller. A context that ended first wins over whatever the closed
// socket made of the read, and leaves the connection broken even when the
// last byte had arrived.
func (c *Conn) end(s *statement, err error) error {
	c.stmt = nil
	// stop reports false too when it was called before, so the context is
	// asked whether it ended.
	if !s.stop() && s.ctx.Err() != nil {
		c.broken = true
		return stopError(s.ctx)
	}
	if err != nil {
		return c.fail(err)
	}
	return nil
}

// stopError is the error of a statement its context stopped. It is not an
// *Error and has no kind: errors.Is finds context.Canceled or
// context.DeadlineExceeded in it, and the context's cause when it has one of
// its own.
func stopError(ctx context.Context) error {
	err := ctx.Err()
	text := "xmla: the statement was cancelled"
	if errors.Is(err, context.DeadlineExceeded) {
		text = "xmla: the statement ran past its deadline"
	}
	if cause := context.Cause(ctx); cause != nil && cause != err {
		return fmt.Errorf("%s: %w: %w", text, err, cause)
	}
	return fmt.Errorf("%s: %w", text, err)
}

const (
	nsRowset  = "urn:schemas-microsoft-com:xml-analysis:rowset"
	nsEmpty   = "urn:schemas-microsoft-com:xml-analysis:empty"
	nsCellset = "urn:schemas-microsoft-com:xml-analysis:mddataset"
	nsSchema  = "http://www.w3.org/2001/XMLSchema"
	nsSOAP    = "http://schemas.xmlsoap.org/soap/envelope/"
)

// executeEnvelope is an Execute of one statement under the connection's
// session ([MS-SSAS] 3.1.4.3). Format=Tabular asks for a rowset whatever the
// statement's language.
// carried says whether XML can carry a text as it is written: every character
// is one XML 1.0 allows (production 2) and the text is UTF-8. Escaping
// replaces any other with U+FFFD and reports nothing.
func carried(text string) error {
	for i, r := range text {
		allowed := r == 0x9 || r == 0xA || r == 0xD || r >= 0x20 && r <= 0xD7FF ||
			r >= 0xE000 && r <= 0xFFFD || r >= 0x10000 && r <= 0x10FFFF
		if r == utf8.RuneError {
			if _, size := utf8.DecodeRuneInString(text[i:]); size == 1 {
				return fmt.Errorf("a byte at offset %d that is not UTF-8", i)
			}
		}
		if !allowed {
			return fmt.Errorf("the character U+%04X at offset %d", r, i)
		}
	}
	return nil
}

func executeEnvelope(sessionID, database, statement string) []byte {
	var b strings.Builder
	b.WriteString(`<Envelope xmlns="` + nsSOAP + `"><Header><Session xmlns="` + nsXMLA + `" mustUnderstand="1" SessionId="`)
	_ = xml.EscapeText(&b, []byte(sessionID))
	b.WriteString(`"/></Header><Body><Execute xmlns="` + nsXMLA + `"><Command><Statement>`)
	_ = xml.EscapeText(&b, []byte(statement))
	b.WriteString(`</Statement></Command><Properties><PropertyList>`)
	if database != "" {
		b.WriteString(`<Catalog>`)
		_ = xml.EscapeText(&b, []byte(database))
		b.WriteString(`</Catalog>`)
	}
	b.WriteString(`<Format>Tabular</Format></PropertyList></Properties></Execute></Body></Envelope>`)
	return []byte(b.String())
}

// Query sends one statement, DAX or MDX alike, and returns once the schema
// block of its response is read: Columns is known before the first row. The
// rows must be read to their end, or closed, before the next Query.
//
// The statement is sent exactly as written. One that holds a character XML
// cannot carry, or bytes that are not UTF-8, is refused before anything is
// sent, and the connection stays as it was.
//
// The context covers the statement until its last row is read. When it is
// cancelled or reaches its deadline the socket is closed, Query or Rows.Err
// gives an error for which errors.Is holds of context.Canceled or
// context.DeadlineExceeded, and the connection is broken. The client has no
// time limit of its own: a statement with no deadline waits as long as the
// server is silent.
func (c *Conn) Query(ctx context.Context, statement string) (*Rows, error) {
	return c.QueryAs(ctx, statement, Text)
}

// QueryAs is Query with the statement's reply asked for in a response
// encoding: text XML, as Query asks, or binary XML. The choice is the
// statement's own: one connection may ask for a different one each time.
//
// It sets what is asked and not what is read. A server answers in what it
// has, and the reply is read as what it says it is; the rows are the same
// rows either way, but for what a Value says of itself (value.go).
func (c *Conn) QueryAs(ctx context.Context, statement string, as Encoding) (*Rows, error) {
	switch {
	case c.closed:
		return nil, errors.New("xmla: query on a closed connection")
	case c.broken:
		return nil, ErrBroken
	case c.rows != nil:
		return nil, errors.New("xmla: query while the rows of the statement before it are still open")
	}
	// A statement is sent exactly as written or not at all.
	if err := carried(statement); err != nil {
		return nil, fmt.Errorf("xmla: the statement was not sent: it holds %w, which XML cannot carry", err)
	}
	if err := carried(c.database); err != nil {
		return nil, fmt.Errorf("xmla: the statement was not sent: the database's name holds %w, which XML cannot carry", err)
	}
	if ctx.Err() != nil {
		// A context that had already ended sends nothing, and closes the
		// socket as it would have a moment later.
		c.broken = true
		_ = c.nc.Close()
		return nil, stopError(ctx)
	}
	c.activity = ActivityStatement
	st := c.begin(ctx)
	rows, err := c.query(statement, as)
	if err != nil {
		return nil, c.end(st, err)
	}
	rows.st = st
	c.rows = rows
	return rows, nil
}

// fail classifies the error of a statement, one the layers below did not
// classify having come from the socket, and marks the connection broken
// unless the response was read to its end and its session still stands.
func (c *Conn) fail(err error) error {
	var classified *Error
	if !errors.As(err, &classified) {
		classified = &Error{Kind: Connection, text: "the connection was lost during the statement", err: err}
		err = classified
	}
	if !classified.whole || classified.Kind != Statement {
		c.broken = true
	}
	return err
}

func (c *Conn) query(statement string, as Encoding) (*Rows, error) {
	if err := c.sendAsking(executeEnvelope(c.sessionID, c.database, statement), as.asks()); err != nil {
		return nil, err
	}
	// The reply is read as what its TYPE says, whatever was asked.
	message, binary, err := c.receiveReply()
	if err != nil {
		return nil, err
	}
	if binary {
		return c.readBinaryRowset(message)
	}
	return c.readRowset(message)
}

// readRowset reads the head of a response, through the schema block. The
// rows it returns read the rest.
func (c *Conn) readRowset(message io.Reader) (*Rows, error) {
	// One buffer serves the XML decoder and then the row reader. The decoder
	// takes a reader that gives single bytes as it is, and reads no further
	// than the token it returns, so the row reader carries on from the byte
	// after the schema block.
	if c.body == nil {
		c.body = bufio.NewReaderSize(message, 64<<10)
	} else {
		c.body.Reset(message)
	}
	dec := xml.NewDecoder(c.body)

	var open []string // the elements open so far, innermost last
	var said report
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil, responseError("the server's reply holds no rowset")
		}
		if err != nil {
			return nil, xmlError(err)
		}
		switch t := tok.(type) {
		case xml.EndElement:
			open = open[:len(open)-1]
		case xml.StartElement:
			// A fault before the rowset is the reply itself, read below.
			if isReport(t.Name) && !isFault(t.Name) {
				if err := said.read(dec, &t); err != nil {
					return nil, err
				}
				if said.failed() {
					return nil, said.failure(said.readRest(dec))
				}
				continue
			}
			open = append(open, t.Name.Local)
			switch {
			case isFault(t.Name):
				errs, rest, err := readFault(dec, &t)
				if err != nil {
					return nil, err
				}
				failure := statementError("the server refused the statement", errs)
				failure.whole = rest == nil
				return nil, failure
			case t.Name.Local != "root":
				continue
			case t.Name.Space == nsCellset:
				return nil, responseError("the server answered with a cellset, which is not read; only a rowset is")
			case t.Name.Space == nsEmpty:
				// An empty result, which may hold the server's error.
				continue
			case t.Name.Space != nsRowset:
				return nil, responseError("the server's reply holds no rowset")
			}
			cols, names, err := readSchemaBlock(dec, &said)
			if err != nil {
				return nil, err
			}
			return newRows(c, cols, names, open), nil
		}
	}
}

// schemaBlock is the xsd:schema that opens every rowset: the complex type
// named row lists the columns in order.
type schemaBlock struct {
	Types []struct {
		Name     string `xml:"name,attr"`
		Elements []struct {
			Field string `xml:"urn:schemas-microsoft-com:xml-sql field,attr"`
			Name  string `xml:"name,attr"`
			Type  string `xml:"type,attr"`
		} `xml:"sequence>element"`
	} `xml:"complexType"`
}

// readSchemaBlock reads the schema block, which must be the first element of
// the rowset, through its end tag and no further. It returns the columns and
// the name of the element that carries each one in a row. Exception and
// Messages before it are read into said.
func readSchemaBlock(dec *xml.Decoder, said *report) ([]Column, [][]byte, error) {
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil, nil, responseError("the rowset ends before its schema block")
		}
		if err != nil {
			return nil, nil, xmlError(err)
		}
		switch t := tok.(type) {
		case xml.EndElement:
			return nil, nil, responseError("the rowset has no schema block")
		case xml.StartElement:
			if isReport(t.Name) {
				if err := said.read(dec, &t); err != nil {
					return nil, nil, err
				}
				if said.failed() {
					return nil, nil, said.failure(said.readRest(dec))
				}
				continue
			}
			if t.Name.Local != "schema" || t.Name.Space != nsSchema {
				return nil, nil, responseError("the rowset opens with %s, not with its schema block", t.Name.Local)
			}
			var block schemaBlock
			if err := dec.DecodeElement(&block, &t); err != nil {
				if err == io.EOF {
					return nil, nil, responseError("the reply ends inside the schema block")
				}
				return nil, nil, xmlError(err)
			}
			for _, typ := range block.Types {
				if typ.Name != "row" {
					continue
				}
				cols := make([]Column, len(typ.Elements))
				names := make([][]byte, len(typ.Elements))
				for i, e := range typ.Elements {
					if e.Name == "" {
						return nil, nil, responseError("column %d of the schema block has no element name", i+1)
					}
					cols[i] = Column{Name: e.Field, Type: kindOf(e.Type), XSDType: e.Type}
					if e.Field == "" {
						cols[i].Name = e.Name
					}
					names[i] = []byte(e.Name)
				}
				return cols, names, nil
			}
			return nil, nil, responseError("the schema block declares no row type")
		}
	}
}
