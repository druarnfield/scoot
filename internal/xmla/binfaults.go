package xmla

// The errors a server reports in a reply that came as binary XML: the same
// soap:Fault, Exception and Messages as in text (faults.go), with the text
// reply's kind, code and words. An Error's code and description are
// attributes in a fault and in Messages, and elements inside a cell; an
// attribute with no text is left out of a binary reply, and the numbers of
// an error's Location are numbers, neither of which is read.

import (
	"github.com/druarnfield/scoot/internal/xmla/binxml"
)

// isReportName says whether an element's local name is one that reports
// errors: Exception, Messages or Fault.
func isReportName(local string) bool {
	return local == "Exception" || local == "Messages" || local == "Fault"
}

// element is an element of a server's report, as far as an error is read
// from one: its name, its attributes, its own text and its elements.
type element struct {
	name       binxml.QName
	attributes []attribute
	text       string
	children   []*element
}

type attribute struct {
	name  binxml.QName
	value string
}

func (e *element) attribute(local string) string {
	for _, a := range e.attributes {
		if a.name.Local == local {
			return a.value
		}
	}
	return ""
}

// child is the first element of the local name directly inside e, or nil.
func (e *element) child(local string) *element {
	for _, c := range e.children {
		if c.name.Local == local {
			return c
		}
	}
	return nil
}

// readElement reads the element whose start was just read, through its end
// and no further. A report is small: it is the one thing of a reply that is
// held whole.
func (b *binaryRows) readElement(name binxml.QName, row int) (*element, error) {
	e := &element{name: name}
	if err := b.attributes(row, func(name binxml.QName, value string) {
		e.attributes = append(e.attributes, attribute{name, value})
	}); err != nil {
		return nil, err
	}
	for {
		it, err := b.item(row)
		if err != nil {
			return nil, err
		}
		switch it.Kind {
		case binxml.End:
			return nil, responseError("the reply ends before its document is closed, after row %d", row)
		case binxml.ElementEnd:
			return e, nil
		case binxml.ElementStart:
			child, err := b.readElement(it.Name, row)
			if err != nil {
				return nil, err
			}
			e.children = append(e.children, child)
		case binxml.AtomicValue:
			e.text += valueText(&it)
		case binxml.CDataChunk:
			e.text += it.Text
		}
	}
}

// errorsIn are the Error elements directly inside e, each with its code and
// description, which are attributes here.
func errorsIn(e *element) []serverError {
	var errs []serverError
	for _, c := range e.children {
		if c.name.Local == "Error" {
			errs = append(errs, serverError{CodeAttr: c.attribute("ErrorCode"), DescriptionAttr: c.attribute("Description")})
		}
	}
	return errs
}

// readReport reads an Exception, a Messages or a soap:Fault element, whose
// start was just read, through its end and no further, into p: what
// report.read reads of text.
func (b *binaryRows) readReport(p *report, name binxml.QName, row int) error {
	e, err := b.readElement(name, row)
	if err != nil {
		return err
	}
	switch name.Local {
	case "Exception":
		p.exception = true
	case "Fault":
		p.exception = true
		if detail := e.child("detail"); detail != nil {
			p.errs = append(p.errs, errorsIn(detail)...)
		}
	default:
		p.errs = append(p.errs, errorsIn(e)...)
	}
	return nil
}

// readRest reads a failed reply to its end through p. Only ends and more
// reports are read: a connection is not saved by draining a result.
func (b *binaryRows) readRest(p *report, row int) error {
	for {
		it, err := b.item(row)
		if err != nil {
			return err
		}
		switch it.Kind {
		case binxml.End:
			return nil
		case binxml.ElementStart:
			if !isReportName(it.Name.Local) {
				return responseError("an element, %s, follows the server's error", it.Name.Local)
			}
			if err := b.readReport(p, it.Name, row); err != nil {
				return err
			}
		}
	}
}

// elementInCell is the error for a cell that holds an element, whose start
// was just read, in place of a value. An Error there is the server's: SSAS
// Tabular puts one where an MDX cell raised an error, and the statement
// fails whole, as it does in text (rows.go, reportedInCell). The rest of
// the reply is left unread, which breaks the connection.
func (b *binaryRows) elementInCell(r *Rows, i int, name binxml.QName) error {
	if name.Local != "Error" {
		return r.cellError(i, errorString("the cell holds an element, "+name.Local+", where only a value is read"))
	}
	e, err := b.readElement(name, r.n)
	if err != nil {
		return err
	}
	var se serverError
	if code := e.child("ErrorCode"); code != nil {
		se.CodeText = code.text
	}
	if description := e.child("Description"); description != nil {
		se.DescriptionText = description.text
	}
	failure := statementError(r.place(i)+": the server failed the cell", []serverError{se})
	failure.Column, failure.Row = r.cols[i].Name, r.n
	return failure
}
