package xmla

// The head of a reply that came as binary XML, read up to the end of the
// schema block: the twin of readRowset and readSchemaBlock in query.go
// (the SSAS reader spec #581, section 5). The schema block arrives as in
// text, element for element: sql:field holds each column's real name and
// type its declared type, so the columns a caller sees are the text
// reply's. Only name differs: it is the column's number, C0 or C00, which
// is the element a row carries the column in.

import (
	"io"

	"github.com/druarnfield/scoot/internal/xmla/binxml"
)

const (
	nsXSI = "http://www.w3.org/2001/XMLSchema-instance"
	nsSQL = "urn:schemas-microsoft-com:xml-sql"
)

// readBinaryRowset reads the head of a response that is binary XML, through
// the schema block. The rows it returns read the rest.
func (c *Conn) readBinaryRowset(message io.Reader) (*Rows, error) {
	if c.binary == nil {
		c.binary = &binaryRows{}
	}
	b := c.binary
	b.reset(message)
	var said report
	for {
		it, err := b.item(0)
		if err != nil {
			return nil, err
		}
		switch it.Kind {
		case binxml.End:
			// A reply that holds no element at all ends here too.
			return nil, responseError("the server's reply holds no rowset")
		case binxml.ElementStart:
		default:
			continue
		}
		name := it.Name
		// A fault before the rowset is the reply itself, read below.
		if isReportName(name.Local) && name.URI == nsException {
			if err := b.readReport(&said, name, 0); err != nil {
				return nil, err
			}
			if said.failed() {
				return nil, said.failure(b.readRest(&said, 0))
			}
			continue
		}
		switch {
		case name.Local == "Fault" && name.URI == nsSOAP:
			var fault report
			if err := b.readReport(&fault, name, 0); err != nil {
				return nil, err
			}
			var after report
			failure := statementError("the server refused the statement", fault.errs)
			failure.whole = b.readRest(&after, 0) == nil
			return nil, failure
		case name.Local != "root":
			continue
		case name.URI == nsCellset:
			return nil, responseError("the server answered with a cellset, which is not read; only a rowset is")
		case name.URI == nsEmpty:
			// An empty result, which may hold the server's error.
			continue
		case name.URI != nsRowset:
			return nil, responseError("the server's reply holds no rowset")
		}
		cols, err := b.readSchemaBlock(&said)
		if err != nil {
			return nil, err
		}
		rows := &Rows{c: c, cols: cols, bin: b, row: make([]Value, len(cols)), seen: make([]bool, len(cols))}
		return rows, nil
	}
}

// readSchemaBlock reads the schema block, which must be the first element
// of the rowset, whose start was just read, through its end and no further.
// It returns the columns, and keeps the element that carries each one in a
// row and what each declares. Exception and Messages before it are read
// into said.
func (b *binaryRows) readSchemaBlock(said *report) ([]Column, error) {
	// The root's own attributes.
	if err := b.attributes(0, nil); err != nil {
		return nil, err
	}
	for {
		it, err := b.item(0)
		if err != nil {
			return nil, err
		}
		switch it.Kind {
		case binxml.End:
			return nil, responseError("the rowset ends before its schema block")
		case binxml.ElementEnd:
			return nil, responseError("the rowset has no schema block")
		case binxml.ElementStart:
		default:
			continue
		}
		if isReportName(it.Name.Local) && (it.Name.URI == nsException || it.Name.URI == nsSOAP) {
			if err := b.readReport(said, it.Name, 0); err != nil {
				return nil, err
			}
			if said.failed() {
				return nil, said.failure(b.readRest(said, 0))
			}
			continue
		}
		if it.Name.Local != "schema" || it.Name.URI != nsSchema {
			return nil, responseError("the rowset opens with %s, not with its schema block", it.Name.Local)
		}
		return b.readColumns()
	}
}

// readColumns reads the schema block after its start, through its end: the
// complex type named row lists the columns in order, each an element of its
// sequence.
func (b *binaryRows) readColumns() ([]Column, error) {
	var (
		cols  []Column
		names []string
		found bool     // the row type has been read
		inRow bool     // the complex type being read is the first named row
		path  []string // the elements open inside the schema block
	)
	for {
		it, err := b.item(0)
		if err != nil {
			return nil, err
		}
		switch it.Kind {
		case binxml.End:
			return nil, responseError("the reply ends inside the schema block")
		case binxml.ElementEnd:
			if len(path) == 0 {
				if !found {
					return nil, responseError("the schema block declares no row type")
				}
				b.names = names
				b.declared = make([]declared, len(cols))
				for i, col := range cols {
					b.declared[i] = declaredOf(col.XSDType)
				}
				return cols, nil
			}
			if len(path) == 1 && inRow {
				inRow = false
			}
			path = path[:len(path)-1]
			continue
		case binxml.ElementStart:
		default:
			continue
		}
		path = append(path, it.Name.Local)
		var field, name, typ string
		if err := b.attributes(0, func(a binxml.QName, value string) {
			switch {
			case a.Local == "field" && a.URI == nsSQL:
				field = value
			case a.Local == "name" && a.URI == "":
				name = value
			case a.Local == "type" && a.URI == "":
				typ = value
			}
		}); err != nil {
			return nil, err
		}
		switch {
		case len(path) == 1 && it.Name.Local == "complexType" && name == "row" && !found:
			found, inRow = true, true
		case inRow && len(path) == 3 && path[1] == "sequence" && it.Name.Local == "element":
			if name == "" {
				return nil, responseError("column %d of the schema block has no element name", len(cols)+1)
			}
			col := Column{Name: field, Type: kindOf(typ), XSDType: typ}
			if field == "" {
				col.Name = name
			}
			cols = append(cols, col)
			names = append(names, name)
		}
	}
}
