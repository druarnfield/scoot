package workbook

// strings.go: the shared strings, held in memory end to end in a few large
// blocks with an offset for each, so that a cell's text is a slice and the
// garbage collector has nothing to follow; and the rules of the shared
// strings' part, which every reading of it follows.

import (
	"errors"
	"fmt"
)

// A block is 64 KB at first and each one after it twice the last, up to
// 4 MB, so that a workbook of a few strings does not pay for a large one.
const (
	firstBlock = 64 << 10
	blockSize  = 4 << 20
)

type strRef struct{ block, off, n uint32 }

type sharedStrings struct {
	blocks [][]byte
	refs   []strRef

	// The part as it is read. A string is the text of its <t> elements
	// joined, those inside a phonetic run left out. The count attributes
	// are not used: they are hints, and a wrong one must not matter.
	cur              []byte
	depth, inPh      int
	root, done, inSI bool
	collect          bool
}

func (s *sharedStrings) add(b []byte) {
	if len(s.blocks) == 0 || len(s.blocks[len(s.blocks)-1])+len(b) > cap(s.blocks[len(s.blocks)-1]) {
		size := min(firstBlock<<min(len(s.blocks), 6), blockSize)
		s.blocks = append(s.blocks, make([]byte, 0, max(size, len(b))))
	}
	i := len(s.blocks) - 1
	off := len(s.blocks[i])
	s.blocks[i] = append(s.blocks[i], b...)
	s.refs = append(s.refs, strRef{uint32(i), uint32(off), uint32(len(b))})
}

func (s *sharedStrings) get(i int) []byte {
	r := s.refs[i]
	return s.blocks[r.block][r.off : r.off+r.n : r.off+r.n]
}

// place says where in the part the reading stands, for a failure.
func (s *sharedStrings) place() string {
	if s.inSI {
		return fmt.Sprintf("string %d", len(s.refs)+1)
	}
	return fmt.Sprintf("after string %d", len(s.refs))
}

// tag takes each start and end tag of the part, by its local name.
func (s *sharedStrings) tag(name []byte, end, self bool) error {
	if !end && s.depth == 0 {
		if s.root {
			return errors.New("a second root element")
		}
		if string(name) != "sst" {
			return fmt.Errorf("the root element is <%s>, not the shared strings", name)
		}
		s.root, s.done = true, self
		s.depth += 1 - b2i(self)
		return nil
	}
	if end {
		s.depth--
	} else if !self {
		s.depth++
	}
	switch string(name) {
	case "sst":
		if end && s.depth == 0 {
			s.done = true
		}
	case "si":
		return s.si(end, self)
	case "t":
		s.collect = s.inSI && !end && !self && s.inPh == 0
	case "rPh":
		if end {
			s.inPh--
		} else if !self {
			s.inPh++
		}
	}
	return nil
}

func (s *sharedStrings) si(end, self bool) error {
	switch {
	case end:
		if !s.inSI || s.depth != 1 {
			return errors.New("</si> out of place")
		}
		if err := checkText(s.cur); err != nil {
			return err
		}
		if hasEscape(s.cur) {
			s.cur = decodeEscapes(s.cur)
		}
		s.add(s.cur)
		s.inSI, s.collect, s.inPh = false, false, 0
	case s.inSI:
		return errors.New("<si> inside <si>")
	case s.depth != 2-b2i(self):
		return errors.New("a string outside <sst>")
	case self:
		s.add(nil)
	default:
		s.inSI, s.cur = true, s.cur[:0]
	}
	if len(s.refs) > maxSharedStrings {
		return fmt.Errorf("more than %d shared strings", maxSharedStrings)
	}
	return nil
}

// finish is called at the part's end.
func (s *sharedStrings) finish() error {
	if !s.done {
		return errors.New("the part ends before </sst>")
	}
	s.cur = nil
	return nil
}

// maxSharedStrings is above what Excel can write: a sheet has 2^20 rows by
// 2^14 columns, but a part of that many strings would pass the size limit
// long before.
const maxSharedStrings = 1 << 28
