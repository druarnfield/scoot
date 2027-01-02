package xpress

import (
	"errors"
	"fmt"
)

// Item is one literal or one match as Decompress met it.
type Item struct {
	Match    bool
	At       int  // OutputBufferIndex where the item starts
	Distance int  // Offset+1; matches only
	Length   int  // bytes written: 1 for a literal
	Form     Form // how the length was held; matches only
	Word     int  // the 16-bit length as read; FormWord only
	NewHalf  bool // the match read a new length byte (and used its low half)
	OldHalf  bool // the match used the high half of an earlier length byte
}

// Trace says what Decompress did with one block's DATA.
type Trace struct {
	Items     []Item
	FlagWords []uint32 // each flag word, in the order read
	LastFlags int      // flags of the last word that were used (1..32; 0 if no word)
	Read      int      // bytes of DATA the algorithm read: InputBufferIndex at the end
	Unread    int      // bytes of DATA after that
	HalfOpen  bool     // HaveNibble at the end
	HalfValue byte     // the high half left unread, when HalfOpen
}

// Decompress is the algorithm of [MS-SSAS] 3.2.5: data is InputBuffer and
// originalSize is OutputBufferSize. It keeps the document's steps and names.
//
// The document's algorithm has no failure, so these are added, each for a
// step that would leave a buffer: a read past the end of data, a copy from
// before OutputBuffer[0], and a copy past OutputBufferSize.
func Decompress(data []byte, originalSize int) ([]byte, *Trace, error) {
	if originalSize < 0 {
		return nil, nil, errors.New("xpress: negative size")
	}
	tr := &Trace{}
	out := make([]byte, originalSize)
	in := func(i int) (int, error) {
		if i >= len(data) {
			return 0, fmt.Errorf("xpress: read at %d, past the %d bytes of DATA", i, len(data))
		}
		return int(data[i]), nil
	}
	var (
		kind        uint32
		kindBit     = 0
		haveNibble  = false
		nibbleValue = 0
		outIdx      = 0
		inIdx       = 0
	)
	for outIdx < originalSize {
		if kindBit == 0 {
			if inIdx+3 >= len(data) {
				return nil, nil, fmt.Errorf("xpress: flag word at %d, past the %d bytes of DATA", inIdx, len(data))
			}
			kind = uint32(data[inIdx]) + uint32(data[inIdx+1])<<8 +
				uint32(data[inIdx+2])<<16 + uint32(data[inIdx+3])<<24
			inIdx += 4
			kindBit = 32
			tr.FlagWords = append(tr.FlagWords, kind)
		}
		kindBit--
		tr.LastFlags = 32 - kindBit
		if kind&(1<<uint(kindBit)) == 0 {
			c, err := in(inIdx)
			if err != nil {
				return nil, nil, err
			}
			out[outIdx] = byte(c)
			tr.Items = append(tr.Items, Item{At: outIdx, Length: 1})
			inIdx++
			outIdx++
			continue
		}
		it := Item{Match: true, At: outIdx, Form: FormBits}
		lo, err := in(inIdx)
		if err != nil {
			return nil, nil, err
		}
		hi, err := in(inIdx + 1)
		if err != nil {
			return nil, nil, err
		}
		length := lo + hi<<8
		inIdx += 2
		offset := length >> 3
		length &= 7
		if length == 7 {
			it.Form = FormNibble
			if !haveNibble {
				haveNibble = true
				if nibbleValue, err = in(inIdx); err != nil {
					return nil, nil, err
				}
				length = nibbleValue & 15
				inIdx++
				it.NewHalf = true
			} else {
				length = nibbleValue >> 4
				haveNibble = false
				it.OldHalf = true
			}
			if length == 15 {
				it.Form = FormByte
				if length, err = in(inIdx); err != nil {
					return nil, nil, err
				}
				inIdx++
				if length == 255 {
					it.Form = FormWord
					lo, err := in(inIdx)
					if err != nil {
						return nil, nil, err
					}
					hi, err := in(inIdx + 1)
					if err != nil {
						return nil, nil, err
					}
					length = lo + hi<<8
					it.Word = length
					inIdx += 2
					length -= 22 // may go below zero; the steps below bring it back
				}
				length += 15
			}
			length += 7
		}
		length += 3
		it.Distance, it.Length = offset+1, length
		tr.Items = append(tr.Items, it)
		if outIdx-offset-1 < 0 {
			return nil, nil, fmt.Errorf("xpress: match at %d copies from %d bytes back, before the block's first byte", outIdx, offset+1)
		}
		if outIdx+length > originalSize {
			return nil, nil, fmt.Errorf("xpress: match at %d of length %d runs past OutputBufferSize %d", outIdx, length, originalSize)
		}
		for length != 0 {
			out[outIdx] = out[outIdx-offset-1]
			outIdx++
			length--
		}
	}
	tr.Read = inIdx
	tr.Unread = len(data) - inIdx
	tr.HalfOpen = haveNibble
	if haveNibble {
		tr.HalfValue = byte(nibbleValue >> 4)
	}
	return out, tr, nil
}

// Block is one compression data block of a message, as DecompressMessage
// found it.
type Block struct {
	OriginalSize   int
	CompressedSize int
	Data           []byte
	Trace          *Trace
}

// DecompressMessage reads a message as [MS-SSAS] 2.1.4 lays it out, one block
// after another and nothing else, decompresses each block by Decompress, and
// joins the results in the order of the blocks ([MS-SSAS] 3.2.4: "combine
// them into a single decompressed data block").
func DecompressMessage(message []byte) ([]byte, []Block, error) {
	var out []byte
	var blocks []Block
	for pos := 0; pos < len(message); {
		if len(message)-pos < 8 {
			return nil, nil, fmt.Errorf("xpress: block %d: %d bytes left, fewer than a header", len(blocks), len(message)-pos)
		}
		le := func(p []byte) int {
			return int(uint32(p[0]) | uint32(p[1])<<8 | uint32(p[2])<<16 | uint32(p[3])<<24)
		}
		o, c := le(message[pos:]), le(message[pos+4:])
		pos += 8
		if c > len(message)-pos {
			return nil, nil, fmt.Errorf("xpress: block %d: COMPRESSED_SIZE %d, but %d bytes left", len(blocks), c, len(message)-pos)
		}
		data := message[pos : pos+c]
		pos += c
		part, tr, err := Decompress(data, o)
		if err != nil {
			return nil, nil, fmt.Errorf("block %d: %w", len(blocks), err)
		}
		out = append(out, part...)
		blocks = append(blocks, Block{OriginalSize: o, CompressedSize: c, Data: data, Trace: tr})
	}
	return out, blocks, nil
}
