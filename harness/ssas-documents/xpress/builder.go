// Package xpress makes and reads the compression data blocks of [MS-SSAS]
// 2.1.4, whose DATA is read by the algorithm of [MS-SSAS] 3.2.5.
//
// It holds three things, each made from the documents alone:
//
//   - Builder, which writes a block's DATA one item at a time, so that a block
//     can hold anything the algorithm of 3.2.5 reads;
//   - Compress, a compressor after the Plain LZ77 compressor of [MS-XCA]
//     2.3.4, kept inside what [MS-SSAS] 3.2.5 can read;
//   - Decompress, the algorithm of [MS-SSAS] 3.2.5 itself, with every read
//     and write checked against its buffer.
package xpress

import "fmt"

// The limits of one match, from the arithmetic of [MS-SSAS] 3.2.5.
const (
	MinMatch    = 3         // Length field 0, then "INCREMENT Length by 3"
	MaxMatch    = 65535 + 3 // the 16-bit length 0xFFFF: -22 +15 +7 +3
	MaxDistance = 1 << 13   // Offset is 13 bits, and the copy is from Offset+1 back
)

// Form says which of the encodings of a match's length is written.
type Form int

const (
	// FormShortest is the one encoding [MS-XCA] 2.3.4 would write.
	FormShortest Form = iota
	// FormBits holds the length in the 3 low bits of the match: 3 to 9.
	FormBits
	// FormNibble adds half a byte: 10 to 24.
	FormNibble
	// FormByte adds a byte after a half byte of 15: 25 to 279.
	FormByte
	// FormWord adds 16 bits after a byte of 255. [MS-SSAS] 3.2.5 gives it the
	// length word+3 for every word, so it holds 3 to 65538.
	FormWord
)

// Builder writes the DATA of one block item by item, and keeps the bytes the
// items stand for. The zero value is ready to use.
type Builder struct {
	out       []byte // DATA so far
	orig      []byte // what DATA decompresses to so far
	flagPos   int    // where the current flag word is in out
	flagCount int    // flags used in the current word; 0 when there is none open
	flags     uint32
	nibblePos int // 1 + index of a length byte whose high half is free; 0 if none
	items     int
	ended     bool
}

// Unended reports whether neither EndAsXCA nor Append has been called.
func (b *Builder) Unended() bool { return !b.ended }

// Items is the number of literals and matches written.
func (b *Builder) Items() int { return b.items }

// Len is the number of original bytes the items stand for.
func (b *Builder) Len() int { return len(b.orig) }

// HalfByteOpen reports whether a length byte has its high half still free,
// which the next long match would use.
func (b *Builder) HalfByteOpen() bool { return b.nibblePos != 0 }

func (b *Builder) flag(bit uint32) {
	if b.flagCount == 0 {
		// The algorithm reads a flag word only when it needs a flag, so the
		// word is placed only now.
		b.flagPos = len(b.out)
		b.out = append(b.out, 0, 0, 0, 0)
		b.flags = 0
	}
	b.flagCount++
	b.flags |= bit << (32 - b.flagCount) // the high bit is the first flag
	b.putFlags(b.flags)
	if b.flagCount == 32 {
		b.flagCount = 0
	}
	b.items++
}

func (b *Builder) putFlags(v uint32) {
	b.out[b.flagPos] = byte(v)
	b.out[b.flagPos+1] = byte(v >> 8)
	b.out[b.flagPos+2] = byte(v >> 16)
	b.out[b.flagPos+3] = byte(v >> 24)
}

// Literal writes one byte as a literal.
func (b *Builder) Literal(c byte) *Builder {
	b.flag(0)
	b.out = append(b.out, c)
	b.orig = append(b.orig, c)
	return b
}

// Literals writes each byte of p as a literal.
func (b *Builder) Literals(p []byte) *Builder {
	for _, c := range p {
		b.Literal(c)
	}
	return b
}

// Text writes each byte of s as a literal.
func (b *Builder) Text(s string) *Builder { return b.Literals([]byte(s)) }

// Match writes a match in the shortest encoding of its length.
func (b *Builder) Match(distance, length int) *Builder {
	return b.MatchForm(distance, length, FormShortest)
}

// MatchForm writes a match of length bytes copied from distance bytes back,
// with its length in the given form. It panics when the match cannot be
// written so: a wrong case must not be written quietly.
func (b *Builder) MatchForm(distance, length int, form Form) *Builder {
	if distance < 1 || distance > MaxDistance {
		panic(fmt.Sprintf("xpress: distance %d is outside 1..%d", distance, MaxDistance))
	}
	if distance > len(b.orig) {
		panic(fmt.Sprintf("xpress: distance %d reaches before the block's first byte (at %d)", distance, len(b.orig)))
	}
	if length < MinMatch || length > MaxMatch {
		panic(fmt.Sprintf("xpress: length %d is outside %d..%d", length, MinMatch, MaxMatch))
	}
	if form == FormShortest {
		switch {
		case length < 10:
			form = FormBits
		case length < 25:
			form = FormNibble
		case length < 280:
			form = FormByte
		default:
			form = FormWord
		}
	}
	ok := false
	switch form {
	case FormBits:
		ok = length <= 9
	case FormNibble:
		ok = length >= 10 && length <= 24
	case FormByte:
		ok = length >= 25 && length <= 279
	case FormWord:
		ok = true
	}
	if !ok {
		panic(fmt.Sprintf("xpress: length %d does not fit form %d", length, form))
	}

	b.flag(1)
	head := (distance - 1) << 3
	if form == FormBits {
		head |= length - 3
		b.out = append(b.out, byte(head), byte(head>>8))
	} else {
		head |= 7
		b.out = append(b.out, byte(head), byte(head>>8))
		half := 15
		if form == FormNibble {
			half = length - 10
		}
		if b.nibblePos == 0 {
			b.out = append(b.out, byte(half))
			b.nibblePos = len(b.out) // 1 + its index
		} else {
			b.out[b.nibblePos-1] |= byte(half << 4)
			b.nibblePos = 0
		}
		switch form {
		case FormByte:
			b.out = append(b.out, byte(length-25))
		case FormWord:
			w := length - 3
			b.out = append(b.out, 255, byte(w), byte(w>>8))
		}
	}
	for i := 0; i < length; i++ {
		b.orig = append(b.orig, b.orig[len(b.orig)-distance])
	}
	return b
}

// FillFlags sets the flags of the open flag word that no item has used to
// the matching bits of pattern. The algorithm of [MS-SSAS] 3.2.5 never looks
// at them when the block ends there; [MS-XCA] 2.3.4 writes ones. Call it
// after the last item. With no word open it does nothing.
func (b *Builder) FillFlags(pattern uint32) *Builder {
	if b.flagCount == 0 {
		return b
	}
	unused := uint32(1)<<(32-b.flagCount) - 1
	b.flags = b.flags&^unused | pattern&unused
	b.putFlags(b.flags)
	return b
}

// FillHalfByte sets the free high half of the open length byte, which
// [MS-XCA] 2.3.4 leaves zero and [MS-SSAS] 3.2.5 reads only if another long
// match follows. Call it after the last item. It panics with no byte open.
func (b *Builder) FillHalfByte(v byte) *Builder {
	if b.nibblePos == 0 {
		panic("xpress: no length byte has a free half")
	}
	b.out[b.nibblePos-1] = b.out[b.nibblePos-1]&0x0f | v<<4
	return b
}

// EndAsXCA ends the block as the compressor of [MS-XCA] 2.3.4 ends it: the
// unused flags are ones, and when every flag of the last word is used (or no
// item was written at all) one more flag word of ones follows, which the
// algorithm of [MS-SSAS] 3.2.5 never reads.
func (b *Builder) EndAsXCA() *Builder {
	if b.ended {
		panic("xpress: block ended twice")
	}
	b.ended = true
	if b.flagCount == 0 {
		b.out = append(b.out, 0xff, 0xff, 0xff, 0xff)
		return b
	}
	return b.FillFlags(0xffffffff)
}

// Append adds bytes to DATA as they are, after everything written so far.
func (b *Builder) Append(p ...byte) *Builder {
	b.ended = true
	b.out = append(b.out, p...)
	return b
}

// Data returns a copy of the block's DATA.
func (b *Builder) Data() []byte { return append([]byte(nil), b.out...) }

// Original returns a copy of the bytes the items stand for.
func (b *Builder) Original() []byte { return append([]byte(nil), b.orig...) }

// Block returns the whole block: the header of [MS-SSAS] 2.1.4 and DATA.
func (b *Builder) Block() []byte { return AppendBlock(nil, len(b.orig), b.out) }

// AppendBlock appends to message one compression data block of [MS-SSAS]
// 2.1.4: ORIGINAL_SIZE and COMPRESSED_SIZE, 32 bits each and little-endian,
// then DATA. COMPRESSED_SIZE is the length of DATA.
func AppendBlock(message []byte, originalSize int, data []byte) []byte {
	if originalSize < 0 || int64(originalSize) > 0xffffffff || int64(len(data)) > 0xffffffff {
		panic("xpress: a size does not fit 32 bits")
	}
	o, c := uint32(originalSize), uint32(len(data))
	message = append(message,
		byte(o), byte(o>>8), byte(o>>16), byte(o>>24),
		byte(c), byte(c>>8), byte(c>>16), byte(c>>24))
	return append(message, data...)
}
