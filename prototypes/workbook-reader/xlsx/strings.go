// PROTOTYPE for issue #381. Throwaway code, not product code.

package xlsx

// strings.go: the shared strings, held in memory end to end in a few large
// blocks with an offset for each, so that a cell's text is a slice and the
// garbage collector has nothing to follow.

import (
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

const blockSize = 4 << 20

type strRef struct{ block, off, n uint32 }

type sharedStrings struct {
	blocks [][]byte
	refs   []strRef
}

func (s *sharedStrings) add(b []byte) {
	if len(s.blocks) == 0 || len(s.blocks[len(s.blocks)-1])+len(b) > cap(s.blocks[len(s.blocks)-1]) {
		s.blocks = append(s.blocks, make([]byte, 0, max(blockSize, len(b))))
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

// load reads the part. A string is the text of its <t> elements joined,
// those inside a phonetic run left out. The count attributes are not used:
// they are hints, and a wrong one must not matter.
func (s *sharedStrings) load(r io.Reader) error {
	w := newWin(r)
	var cur []byte
	var lastCR bool
	depth, inSI, inT, inPh, root, done := 0, false, false, 0, false, false
	for {
		raw, more, ok := w.text()
		if inT && inPh == 0 {
			var err error
			if cur, err = appendText(cur, raw, &lastCR); err != nil {
				return fmt.Errorf("string %d: %w", len(s.refs)+1, err)
			}
		}
		if more {
			continue
		}
		if !ok {
			if err := w.fail(); err != nil {
				return err
			}
			if !done {
				return errors.New("the part ends before </sst>")
			}
			return nil
		}
		t, kind, err := w.tag()
		if err != nil {
			return fmt.Errorf("after string %d: %w", len(s.refs), err)
		}
		if kind == tagSkip {
			continue
		}
		if kind == tagCDATA {
			if inT && inPh == 0 {
				cur = append(cur, t...)
				lastCR = false
			}
			continue
		}
		name, _, end, self := splitTag(t)
		if !end && !self {
			depth++
		} else if end {
			depth--
		}
		switch string(name) {
		case "sst":
			if end || self {
				if depth != 0 {
					return errors.New("</sst> where an element is still open")
				}
				done = true
			} else {
				root = true
			}
		case "si":
			if !root || done {
				return errors.New("a string outside <sst>")
			}
			switch {
			case self:
				s.add(nil)
			case end:
				if !inSI {
					return errors.New("</si> with no <si>")
				}
				if hasEscape(cur) {
					cur = decodeEscapes(cur)
				}
				if !utf8.Valid(cur) {
					return fmt.Errorf("string %d: %w", len(s.refs)+1, errInvalidUTF8)
				}
				s.add(cur)
				inSI = false
			default:
				if inSI {
					return fmt.Errorf("string %d: <si> inside <si>", len(s.refs)+1)
				}
				inSI, cur, lastCR = true, cur[:0], false
			}
		case "t":
			inT = inSI && !end && !self
		case "rPh":
			if end {
				inPh--
			} else if !self {
				inPh++
			}
		}
		if len(s.refs) > maxSharedStrings {
			return fmt.Errorf("more than %d shared strings", maxSharedStrings)
		}
	}
}

// maxSharedStrings is above what Excel can write: a sheet has 2^20 rows by
// 2^14 columns, but a part of that many strings would pass the size limit
// long before.
const maxSharedStrings = 1 << 28
