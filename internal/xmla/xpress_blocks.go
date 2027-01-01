package xmla

import "encoding/binary"

// xpressBlockCopies has the decode stage use decompressBlockCopies. For the
// measurement of ticket #550: the arm that says what compression costs with
// a decoder that copies runs and not bytes.
var xpressBlockCopies bool

// AskForCompressionWithBlockCopies is AskForCompression with the decoder
// that copies in runs.
func AskForCompressionWithBlockCopies() {
	AskForCompression()
	xpressBlockCopies = true
}

// decompressBlockCopies decodes as decompressBlock does, into out's storage
// when it is large enough. A flag word of 32 literals is copied at once, and
// a match that does not overlap itself is copied as one run.
func decompressBlockCopies(in []byte, size int, out []byte) ([]byte, error) {
	if cap(out) < size {
		out = make([]byte, 0, size)
	}
	out = out[:0]
	var kind uint32
	kindBit := 0
	haveNibble := false
	var nibble byte
	i := 0
	for len(out) < size {
		if kindBit == 0 {
			if len(in)-i < 4 {
				return nil, errCorruptBlock
			}
			kind = binary.LittleEndian.Uint32(in[i:])
			i += 4
			kindBit = 32
			if kind == 0 && len(in)-i >= 32 && size-len(out) >= 32 {
				out = append(out, in[i:i+32]...)
				i += 32
				kindBit = 0
				continue
			}
		}
		kindBit--
		if kind&(1<<kindBit) == 0 {
			if len(in)-i < 1 {
				return nil, errCorruptBlock
			}
			out = append(out, in[i])
			i++
			continue
		}
		if len(in)-i < 2 {
			return nil, errCorruptBlock
		}
		length := int(binary.LittleEndian.Uint16(in[i:]))
		i += 2
		offset := length >> 3
		length &= 7
		if length == 7 {
			if !haveNibble {
				if len(in)-i < 1 {
					return nil, errCorruptBlock
				}
				haveNibble = true
				nibble = in[i]
				length = int(in[i] & 15)
				i++
			} else {
				length = int(nibble >> 4)
				haveNibble = false
			}
			if length == 15 {
				if len(in)-i < 1 {
					return nil, errCorruptBlock
				}
				length = int(in[i])
				i++
				if length == 255 {
					if len(in)-i < 2 {
						return nil, errCorruptBlock
					}
					length = int(binary.LittleEndian.Uint16(in[i:]))
					i += 2
					if length < 22 {
						return nil, errCorruptBlock
					}
					length -= 22
				}
				length += 15
			}
			length += 7
		}
		length += 3
		if offset+1 > len(out) || length > size-len(out) {
			return nil, errCorruptBlock
		}
		from := len(out) - offset - 1
		if offset+1 >= length {
			out = append(out, out[from:from+length]...)
			continue
		}
		// The match runs into what it writes: the run it repeats doubles
		// with each copy.
		for length > 0 {
			n := min(length, len(out)-from)
			out = append(out, out[from:from+n]...)
			length -= n
		}
	}
	return out, nil
}
