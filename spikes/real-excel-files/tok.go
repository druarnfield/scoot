package main

// tok.go: the same reader as own.go with a hand-written tokenizer in place of
// encoding/xml, for the sheet XML and the shared strings. It knows just
// enough XML for what spreadsheet writers emit: elements, attributes in
// either quote, the five named entities and numeric character references,
// namespace prefixes (stripped), comments and processing instructions
// (skipped). It does not handle CDATA, a DOCTYPE, or check that the XML is
// well formed beyond what it needs. It is a measurement aid.

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"unicode/utf8"
)

type scanner struct {
	r   io.Reader
	buf []byte
	pos int
	end int
	err error
}

func newScanner(r io.Reader) *scanner {
	return &scanner{r: r, buf: make([]byte, 1<<20)}
}

func (s *scanner) fill() bool {
	if s.err != nil {
		return false
	}
	n, err := s.r.Read(s.buf)
	s.pos, s.end = 0, n
	if err != nil {
		s.err = err
	}
	return n > 0
}

func (s *scanner) peek() (byte, bool) {
	if s.pos >= s.end && !s.fill() {
		return 0, false
	}
	return s.buf[s.pos], true
}

func (s *scanner) next() (byte, bool) {
	if s.pos >= s.end && !s.fill() {
		return 0, false
	}
	c := s.buf[s.pos]
	s.pos++
	return c, true
}

// text reads up to the next '<' (consumed). If keep, the raw bytes are
// appended to dst.
func (s *scanner) text(dst []byte, keep bool) ([]byte, bool) {
	for {
		if s.pos >= s.end && !s.fill() {
			return dst, false
		}
		i := bytes.IndexByte(s.buf[s.pos:s.end], '<')
		if i < 0 {
			if keep {
				dst = append(dst, s.buf[s.pos:s.end]...)
			}
			s.pos = s.end
			continue
		}
		if keep {
			dst = append(dst, s.buf[s.pos:s.pos+i]...)
		}
		s.pos += i + 1
		return dst, true
	}
}

// skipTo consumes through the first occurrence of c.
func (s *scanner) skipTo(c byte) bool {
	for {
		if s.pos >= s.end && !s.fill() {
			return false
		}
		i := bytes.IndexByte(s.buf[s.pos:s.end], c)
		if i >= 0 {
			s.pos += i + 1
			return true
		}
		s.pos = s.end
	}
}

type tag struct {
	end, selfClose bool
	name           []byte
	attrs          [][2][]byte
	scratch        []byte
}

var errEOFInTag = errors.New("end of data inside a tag")

// readTag reads a tag after its '<'. Attributes are parsed only when
// wantAttrs says so for the tag's name; otherwise the tag is skipped.
// Comments and processing instructions come back with an empty name.
func (s *scanner) readTag(t *tag, wantAttrs func(name []byte) bool) error {
	t.end, t.selfClose = false, false
	t.name = t.name[:0]
	t.attrs = t.attrs[:0]
	t.scratch = t.scratch[:0]
	c, ok := s.next()
	if !ok {
		return errEOFInTag
	}
	switch c {
	case '/':
		t.end = true
	case '?':
		if !s.skipTo('>') {
			return errEOFInTag
		}
		return nil
	case '!':
		// a comment: skip to "-->"
		prev2, prev1 := byte(0), byte(0)
		for {
			c, ok := s.next()
			if !ok {
				return errEOFInTag
			}
			if c == '>' && prev1 == '-' && prev2 == '-' {
				return nil
			}
			prev2, prev1 = prev1, c
		}
	default:
		s.pos--
	}
	// name
	for {
		c, ok := s.next()
		if !ok {
			return errEOFInTag
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '>' || c == '/' {
			s.pos--
			break
		}
		if c == ':' {
			t.name = t.name[:0] // strip a namespace prefix
			continue
		}
		t.name = append(t.name, c)
	}
	parse := !t.end && wantAttrs(t.name)
	// attributes
	var q byte
	var nameStart, valStart int
	state := 0 // 0 between attrs, 1 in name, 2 after name, 3 in value
	for {
		c, ok := s.next()
		if !ok {
			return errEOFInTag
		}
		switch state {
		case 0:
			switch c {
			case '>':
				return nil
			case '/':
				t.selfClose = true
			case ' ', '\t', '\n', '\r':
			default:
				state = 1
				nameStart = len(t.scratch)
				if parse {
					t.scratch = append(t.scratch, c)
				}
			}
		case 1:
			if c == '=' {
				state = 2
				valStart = len(t.scratch)
			} else if parse && c != ' ' {
				if c == ':' {
					t.scratch = t.scratch[:nameStart]
				} else {
					t.scratch = append(t.scratch, c)
				}
			}
		case 2:
			if c == '"' || c == '\'' {
				q = c
				state = 3
			}
		case 3:
			if c == q {
				state = 0
				if parse {
					t.attrs = append(t.attrs, [2][]byte{t.scratch[nameStart:valStart:valStart], t.scratch[valStart:]})
				}
			} else if parse {
				t.scratch = append(t.scratch, c)
			}
		}
	}
}

// unescape decodes XML entities in place, appending to dst.
func unescape(dst, src []byte) []byte {
	for {
		i := bytes.IndexByte(src, '&')
		if i < 0 {
			return append(dst, src...)
		}
		dst = append(dst, src[:i]...)
		src = src[i:]
		j := bytes.IndexByte(src, ';')
		if j < 0 {
			return append(dst, src...)
		}
		ent := src[1:j]
		switch string(ent) {
		case "amp":
			dst = append(dst, '&')
		case "lt":
			dst = append(dst, '<')
		case "gt":
			dst = append(dst, '>')
		case "quot":
			dst = append(dst, '"')
		case "apos":
			dst = append(dst, '\'')
		default:
			var n uint64
			var err error = errors.New("")
			if len(ent) > 1 && ent[0] == '#' {
				if ent[1] == 'x' {
					n, err = strconv.ParseUint(string(ent[2:]), 16, 32)
				} else {
					n, err = strconv.ParseUint(string(ent[1:]), 10, 32)
				}
			}
			if err != nil {
				dst = append(dst, src[:j+1]...)
			} else {
				dst = utf8.AppendRune(dst, rune(n))
			}
		}
		src = src[j+1:]
	}
}

func hasAmp(b []byte) bool { return bytes.IndexByte(b, '&') >= 0 }

func sharedStringsTok(z *zip.Reader) ([]string, error) {
	f, err := findPart(z, "xl/sharedStrings.xml")
	if err != nil {
		return nil, nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	s := newScanner(rc)
	var out []string
	var t tag
	var raw, cur []byte
	inT, inPh := false, false
	want := func(n []byte) bool { return string(n) == "sst" }
	for {
		raw = raw[:0]
		var ok bool
		raw, ok = s.text(raw, inT && !inPh)
		if inT && !inPh {
			if hasAmp(raw) {
				cur = unescape(cur, raw)
			} else {
				cur = append(cur, raw...)
			}
		}
		if !ok {
			if s.err != nil && s.err != io.EOF {
				return nil, s.err
			}
			return out, nil
		}
		if err := s.readTag(&t, want); err != nil {
			return nil, fmt.Errorf("shared strings: %w", err)
		}
		switch string(t.name) {
		case "sst":
			for _, a := range t.attrs {
				if string(a[0]) == "uniqueCount" {
					n, _ := strconv.Atoi(string(a[1]))
					out = make([]string, 0, n)
				}
			}
		case "si":
			if t.end {
				out = append(out, string(cur))
			} else {
				cur = cur[:0]
			}
		case "t":
			inT = !t.end && !t.selfClose
		case "rPh":
			inPh = !t.end && !t.selfClose
		}
	}
}

func readOwnTok(p, _ string, e emit) error {
	zr, err := zip.OpenReader(p)
	if err != nil {
		return err
	}
	defer zr.Close()
	sst, err := sharedStringsTok(&zr.Reader)
	if err != nil {
		return err
	}
	part, err := sheetPart(&zr.Reader, sheetName)
	if err != nil {
		return err
	}
	rc, err := part.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	s := newScanner(rc)
	var t tag
	var raw, val []byte
	var typ []byte
	row, col := 0, 0
	have, inV, inIsT, sawEnd := false, false, false, false
	want := func(n []byte) bool {
		return len(n) == 1 && n[0] == 'c' || len(n) == 3 && string(n) == "row"
	}
	for {
		keep := inV || inIsT
		raw = raw[:0]
		var ok bool
		raw, ok = s.text(raw, keep)
		if keep {
			if hasAmp(raw) {
				val = unescape(val, raw)
			} else {
				val = append(val, raw...)
			}
		}
		if !ok {
			if s.err != nil && s.err != io.EOF {
				return fmt.Errorf("sheet XML near row %d: %w", row, s.err)
			}
			if !sawEnd {
				return fmt.Errorf("sheet XML ends near row %d before </sheetData>", row)
			}
			return nil
		}
		if err := s.readTag(&t, want); err != nil {
			return fmt.Errorf("sheet XML near row %d: %w", row, err)
		}
		switch string(t.name) {
		case "sheetData":
			sawEnd = sawEnd || t.end
		case "row":
			if !t.end {
				row++
				col = 0
				for _, a := range t.attrs {
					if string(a[0]) == "r" {
						row, _ = strconv.Atoi(string(a[1]))
					}
				}
			}
		case "c":
			if t.end {
				if have && len(val) > 0 {
					v, err := cellValue(string(typ), val, sst)
					if err != nil {
						return fmt.Errorf("row %d column %d: %w", row, col, err)
					}
					e(row, col, v)
				}
				continue
			}
			col++
			typ = typ[:0]
			have = false
			val = val[:0]
			for _, a := range t.attrs {
				switch string(a[0]) {
				case "r":
					col = colIndex(string(a[1]))
				case "t":
					typ = append(typ, a[1]...)
				}
			}
		case "v":
			inV = !t.end && !t.selfClose
			if inV {
				have = true
			}
		case "t":
			if string(typ) == "inlineStr" {
				inIsT = !t.end && !t.selfClose
				if inIsT {
					have = true
				}
			}
		}
	}
}
