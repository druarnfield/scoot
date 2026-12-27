// PROTOTYPE for issue #381. Throwaway code, not product code.

package xlsx

// ref_xml.go: the same reading of a sheet and of the shared strings through
// encoding/xml. ADR 0027 keeps it for the tests only: the tokenizer and this
// must agree on every workbook. It shares the rules for what a cell is with
// the tokenizer (sheetReader's methods) and none of its lexing.

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

// ViaXML makes a book read its shared strings and sheets through
// encoding/xml. Set it in Options.
func (s *sharedStrings) loadXML(r io.Reader) error {
	d := xml.NewDecoder(r)
	var cur []byte
	var path []string
	inSI, inT, inPh, done := false, false, 0, false
	for {
		tok, err := d.Token()
		if err == io.EOF {
			if !done {
				return errors.New("the part ends before </sst>")
			}
			return nil
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			path = append(path, t.Name.Local)
			switch t.Name.Local {
			case "si":
				if len(path) != 2 || path[0] != "sst" {
					return errors.New("a string outside <sst>")
				}
				inSI, cur = true, cur[:0]
			case "t":
				inT = inSI
			case "rPh":
				inPh++
			}
		case xml.EndElement:
			path = path[:len(path)-1]
			switch t.Name.Local {
			case "sst":
				done = true
			case "si":
				if hasEscape(cur) {
					cur = decodeEscapes(cur)
				}
				if !utf8.Valid(cur) {
					return fmt.Errorf("string %d: %w", len(s.refs)+1, errInvalidUTF8)
				}
				s.add(cur)
				inSI = false
			case "t":
				inT = false
			case "rPh":
				inPh--
			}
		case xml.Directive:
			return errDoctype
		case xml.CharData:
			if inT && inPh == 0 {
				cur = append(cur, t...)
			}
		}
	}
}

func (sr *sheetReader) runXML(r io.Reader) error {
	d := xml.NewDecoder(r)
	depth := 0
	attr := func(t xml.StartElement, name string) []byte {
		for _, a := range t.Attr {
			if a.Name.Local == name {
				return []byte(a.Value)
			}
		}
		return nil
	}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			switch {
			case sr.inData:
				return errors.New("the sheet ends before </sheetData>")
			case !sr.rootDone:
				return errors.New("the sheet ends before </worksheet>")
			case !sr.sawData:
				return errors.New("the sheet has no <sheetData>")
			}
			return nil
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.Directive:
			return errDoctype
		case xml.CharData:
			if sr.collect {
				sr.buf = append(sr.buf, t...)
			}
		case xml.StartElement:
			name := t.Name.Local
			switch {
			case sr.inCell:
				if err := sr.inCellTag([]byte(name), false, false); err != nil {
					return err
				}
			case sr.rowOpen:
				if name != "c" {
					return fmt.Errorf("<%s> inside a row", name)
				}
				sr.cellInit()
				for _, a := range t.Attr {
					if a.Name.Space == "" {
						if err := sr.cellAttr(a.Name.Local, []byte(a.Value)); err != nil {
							return err
						}
					}
				}
				if err := sr.cellBegin(false); err != nil {
					return err
				}
			case sr.inData:
				if name != "row" {
					return fmt.Errorf("<%s> between rows", name)
				}
				sr.rowInit()
				for _, a := range t.Attr {
					if a.Name.Space == "" {
						if err := sr.rowAttr(a.Name.Local, []byte(a.Value)); err != nil {
							return err
						}
					}
				}
				if err := sr.rowBegin(false); err != nil {
					return err
				}
			default:
				if depth == 0 && name != "worksheet" {
					return fmt.Errorf("the root element is <%s>, not a worksheet", name)
				}
				depth++
				switch name {
				case "sheetData":
					if depth != 2 || sr.sawData {
						return errors.New("<sheetData> out of place")
					}
					sr.sawData, sr.inData = true, true
				case "cols":
					sr.inCols = depth == 2
				case "col":
					if sr.inCols {
						if err := sr.colSpanOf(attr(t, "min"), attr(t, "max"), attr(t, "hidden")); err != nil {
							return err
						}
					}
				case "mergeCells":
					sr.inMerges = depth == 2
				case "mergeCell":
					if sr.inMerges {
						ref := attr(t, "ref")
						if ref == nil {
							return errors.New("a merged cell with no ref")
						}
						if err := sr.mergeRef(string(ref)); err != nil {
							return err
						}
					}
				}
			}
		case xml.EndElement:
			name := t.Name.Local
			switch {
			case sr.inCell:
				if err := sr.inCellTag([]byte(name), true, false); err != nil {
					return err
				}
			case sr.rowOpen:
				if err := sr.endRow(); err != nil {
					return err
				}
			case sr.inData:
				sr.inData = false
				depth--
			default:
				depth--
				switch name {
				case "cols":
					sr.inCols = false
				case "mergeCells":
					sr.inMerges = false
				}
				if depth == 0 {
					sr.rootDone = true
				}
			}
		}
	}
}
