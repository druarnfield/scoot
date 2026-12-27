package workbook

// xml_test.go: the reading of a sheet and of the shared strings through
// encoding/xml. ADR 0027 keeps it in the tests only: the tokenizer and this
// must agree on every workbook. It follows the same rules of what a row, a
// cell and a string are, and shares none of the tokenizer's reading of XML.

import (
	"bytes"
	"compress/flate"
	"encoding/xml"
	"fmt"
	"io"
	"testing"
)

type viaXML struct{}

func (viaXML) strings(r io.Reader, s *sharedStrings) error {
	d := xml.NewDecoder(r)
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return s.finish()
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			err = s.tag([]byte(t.Name.Local), false, false)
		case xml.EndElement:
			err = s.tag([]byte(t.Name.Local), true, false)
		case xml.Directive:
			err = errDoctype
		case xml.CharData:
			if s.collect {
				s.cur = append(s.cur, t...)
			}
		}
		if err != nil {
			return err
		}
	}
}

func (viaXML) sheet(r io.Reader, s *sheetRules) error {
	d := xml.NewDecoder(r)
	depth := 0
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return s.finish()
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.Directive:
			err = errDoctype
		case xml.CharData:
			if s.collect {
				s.buf = append(s.buf, t...)
			}
		case xml.StartElement:
			if !s.inCell && !s.rowOpen && !s.inData {
				depth++
			}
			err = xmlStart(s, t, depth)
		case xml.EndElement:
			name := []byte(t.Name.Local)
			switch {
			case s.inCell:
				err = s.inCellTag(name, true, false)
			case s.rowOpen:
				err = s.endRow()
			default:
				s.close(name, depth)
				depth--
			}
		}
		if err != nil {
			return err
		}
	}
}

func xmlStart(s *sheetRules, t xml.StartElement, depth int) error {
	name := []byte(t.Name.Local)
	// each hands a rule the element's attributes that have no prefix.
	each := func(fn func(name, val []byte) error) error {
		for _, a := range t.Attr {
			if a.Name.Space != "" {
				continue
			}
			if err := fn([]byte(a.Name.Local), []byte(a.Value)); err != nil {
				return err
			}
		}
		return nil
	}
	attr := func(want string) ([]byte, bool) {
		for _, a := range t.Attr {
			if a.Name.Space == "" && a.Name.Local == want {
				return []byte(a.Value), true
			}
		}
		return nil, false
	}
	switch {
	case s.inCell:
		return s.inCellTag(name, false, false)
	case s.rowOpen:
		if t.Name.Local != "c" {
			return fmt.Errorf("<%s> inside a row", name)
		}
		s.cellInit()
		if err := each(s.cellAttr); err != nil {
			return err
		}
		return s.cellBegin(false)
	case s.inData:
		if t.Name.Local != "row" {
			return fmt.Errorf("<%s> between rows", name)
		}
		s.rowInit()
		if err := each(s.rowAttr); err != nil {
			return err
		}
		return s.rowBegin(false)
	}
	if err := s.open(name, depth, false); err != nil {
		return err
	}
	switch {
	case s.inCols && t.Name.Local == "col":
		lo, _ := attr("min")
		hi, _ := attr("max")
		hidden, _ := attr("hidden")
		return s.colSpan(lo, hi, hidden)
	case s.inMerges && t.Name.Local == "mergeCell":
		ref, has := attr("ref")
		return s.mergeRef(ref, has)
	}
	return nil
}

func deflate(t testing.TB, body []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.BestSpeed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
