package workbook

// tokenizer.go: the seam the cells are read through, and the tokenizer
// written by hand that sits behind it.
//
// The tokenizer is the source of the reader's speed (ADR 0027). It checks
// the XML it reads and no more: in a sheet's cells it follows the elements
// it knows, and elsewhere each element must be closed by its own end tag. A
// name with a character XML forbids, in an element it has no use for, is
// not noticed.

import (
	"bytes"
	"fmt"
	"io"
)

// reading is the one seam: how the XML of the two parts that hold cells is
// turned into what the rules of those parts take. The product has one
// reading, the tokenizer. The tests keep a second, through encoding/xml,
// and hold the two to agree.
type reading interface {
	// strings reads the shared strings' part to its end.
	strings(r io.Reader, to *sharedStrings) error
	// sheet reads a sheet's part to its end.
	sheet(r io.Reader, to *sheetRules) error
}

type tokenizer struct{}

func (tokenizer) strings(r io.Reader, s *sharedStrings) error {
	w := newWin(r)
	var lastCR bool
	for {
		raw, more, ok := w.text()
		if s.collect {
			var err error
			if s.cur, err = appendText(s.cur, raw, &lastCR); err != nil {
				return err
			}
		}
		if more {
			continue
		}
		if !ok {
			if err := w.fail(); err != nil {
				return err
			}
			return s.finish()
		}
		t, kind, err := w.tag()
		if err != nil {
			return err
		}
		lastCR = false
		switch kind {
		case tagCDATA:
			if s.collect {
				s.cur = append(s.cur, t...)
			}
		case tagElem:
			name, _, end, self := splitTag(t)
			if err := s.tag(name, end, self); err != nil {
				return err
			}
		}
	}
}

func (tokenizer) sheet(r io.Reader, s *sheetRules) error {
	t := &sheetTokenizer{w: newWin(r), s: s, rowAttr: s.rowAttr, cellAttr: s.cellAttr}
	return t.run()
}

// sheetTokenizer is one pass over a sheet's part.
type sheetTokenizer struct {
	w *win
	s *sheetRules
	// open are the names of the open elements outside the cells, as
	// written, so that each must be closed by its own end tag.
	open [][]byte
	// The rules' two functions that take an attribute, made once: a method
	// value made for each cell would be an allocation for each cell.
	rowAttr, cellAttr func(name, val []byte) error
}

func (t *sheetTokenizer) run() error {
	w, s := t.w, t.s
	for {
		raw, more, ok := w.text()
		if s.collect && len(raw) > 0 {
			var err error
			if s.buf, err = appendText(s.buf, raw, &s.lastCR); err != nil {
				return err
			}
		}
		if more {
			continue
		}
		if !ok {
			if err := w.fail(); err != nil {
				return err
			}
			return s.finish()
		}
		tg, kind, err := w.tag()
		if err != nil {
			return err
		}
		if kind != tagElem {
			if kind == tagCDATA && s.collect {
				s.buf = append(s.buf, tg...)
				s.lastCR = false
			}
			continue
		}
		name, attrs, end, self := splitTag(tg)
		switch {
		case s.inCell:
			err = s.inCellTag(name, end, self)
		case s.rowOpen:
			err = t.inRow(tg, name, attrs, end, self)
		case s.inData:
			err = t.betweenRows(tg, name, attrs, end, self)
		case end:
			err = t.closeOutside(tg, name)
		default:
			err = t.openOutside(tg, name, attrs, self)
		}
		if err != nil {
			return err
		}
	}
}

func (t *sheetTokenizer) inRow(tg, name, attrs []byte, end, self bool) error {
	s := t.s
	switch {
	case string(name) == "c" && !end:
		s.cellInit()
		if err := eachAttr(attrs, "the cell's", t.cellAttr); err != nil {
			return err
		}
		return s.cellBegin(self)
	case string(name) == "row" && end:
		return s.endRow()
	}
	// Nothing else belongs in a row.
	return fmt.Errorf("<%s> inside a row", clip(tg))
}

func (t *sheetTokenizer) betweenRows(tg, name, attrs []byte, end, self bool) error {
	s := t.s
	switch {
	case string(name) == "row" && !end:
		s.rowInit()
		if err := eachAttr(attrs, "the row's", t.rowAttr); err != nil {
			return err
		}
		return s.rowBegin(self)
	case string(name) == "sheetData" && end:
		return t.closeOutside(tg, name)
	}
	return fmt.Errorf("<%s> between rows", clip(tg))
}

func (t *sheetTokenizer) closeOutside(tg, name []byte) error {
	full := bytes.TrimRight(tg[1:], " \t\r\n")
	if len(t.open) == 0 || !bytes.Equal(full, t.open[len(t.open)-1]) {
		return fmt.Errorf("<%s> closes nothing that is open", clip(tg))
	}
	t.s.close(name, len(t.open))
	t.open = t.open[:len(t.open)-1]
	return nil
}

func (t *sheetTokenizer) openOutside(tg, name, attrs []byte, self bool) error {
	s := t.s
	depth := len(t.open) + 1
	if err := s.open(name, depth, self); err != nil {
		return err
	}
	if !self {
		full := bytes.TrimRight(tg[:len(tg)-len(attrs)], " \t\r\n")
		t.open = append(t.open, append([]byte(nil), full...))
	}
	switch {
	case s.inData && s.skipCells:
		// Only the layout is wanted: step over the cells without reading
		// them.
		if !t.w.skipToEnd(s.ctx, "sheetData") {
			if err := t.w.fail(); err != nil {
				return err
			}
			return s.finish()
		}
		// The tag's own bytes are gone from the window by now.
		s.close([]byte("sheetData"), depth)
		t.open = t.open[:len(t.open)-1]
	case s.inCols && string(name) == "col":
		var min, max, hidden []byte
		err := eachAttr(attrs, "a column's", func(name, val []byte) error {
			switch string(name) {
			case "min":
				min = val
			case "max":
				max = val
			case "hidden":
				hidden = val
			}
			return nil
		})
		if err != nil {
			return err
		}
		return s.colSpan(min, max, hidden)
	case s.inMerges && string(name) == "mergeCell":
		var ref []byte
		has := false
		err := eachAttr(attrs, "a merged cell's", func(name, val []byte) error {
			if string(name) == "ref" {
				ref, has = val, true
			}
			return nil
		})
		if err != nil {
			return err
		}
		return s.mergeRef(ref, has)
	}
	return nil
}

// eachAttr hands each attribute of a tag to fn, its name with any prefix
// and its value as written. whose names the element in the failure of
// attributes that will not parse.
func eachAttr(attrs []byte, whose string, fn func(name, val []byte) error) error {
	for rest := attrs; ; {
		name, val, r, ok := nextAttr(rest)
		if !ok {
			return fmt.Errorf("%s attributes will not parse", whose)
		}
		if name == nil {
			return nil
		}
		rest = r
		if err := fn(name, val); err != nil {
			return err
		}
	}
}
