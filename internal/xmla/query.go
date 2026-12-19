package xmla

// Query: one statement sent as an Execute with Format=Tabular, and the head
// of its response read up to the end of the schema block (spec #123,
// sections 3 and 4, "Reading a response").

import (
	"bufio"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// ErrBroken is the error from Query on a connection that cannot be used
// again: its last response was not read to the end, or its session is gone.
var ErrBroken = errors.New("xmla: the connection is broken")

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
// The context does not yet stop a statement in flight.
func (c *Conn) Query(ctx context.Context, statement string) (*Rows, error) {
	switch {
	case c.closed:
		return nil, errors.New("xmla: query on a closed connection")
	case c.broken:
		return nil, ErrBroken
	case c.rows != nil:
		return nil, errors.New("xmla: query while the rows of the statement before it are still open")
	}
	rows, err := c.query(statement)
	if err != nil {
		return nil, c.fail(err)
	}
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

func (c *Conn) query(statement string) (*Rows, error) {
	if err := c.send(executeEnvelope(c.sessionID, c.database, statement)); err != nil {
		return nil, err
	}
	message, err := c.receive()
	if err != nil {
		return nil, err
	}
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
			if isReport(t.Name) {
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
