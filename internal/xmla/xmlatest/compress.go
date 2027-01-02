package xmlatest

// The fake's compression: the compression data blocks of [MS-SSAS] 2.1.4,
// written as SSAS 2022 was seen to write them (spec #581, section 4).
//
//   - A block holds at most 65,535 bytes of original data.
//   - A block that is no smaller compressed is stored: its data is the
//     original bytes, and its two sizes are equal.
//   - The unused bits of a block's last flag word are ones. A flag word is
//     begun as soon as the one before is full, so when the last item fills
//     its word, four bytes of ones follow it inside the compressed size.
//
// The matches are found by a small greedy search. It is not the server's, so
// the sizes are not the server's either.

import "encoding/binary"

const (
	// SSASBlockBytes is the most original data SSAS 2022 puts in one block.
	SSASBlockBytes = 0xFFFF

	// ContentTypeCompressed is the TYPE of a compressed text reply.
	ContentTypeCompressed = "application/xml+xpress"

	// optionCompressedReply is RESP_XPRESS, the bit of OPTIONS that asks for
	// a compressed reply ([MS-SSAS] 2.1.1), and that the server echoes.
	optionCompressedReply = 0x10

	blockWindow  = 8192 // the furthest back a match may start
	blockHashLen = 1 << 13
)

// compressor writes compression data blocks. It keeps its tables, so that
// once they are made it allocates nothing.
type compressor struct {
	head [blockHashLen]int32 // where each hash of three bytes was last seen, plus 1
	prev []int32             // the place before that with the same hash, plus 1
}

// appendBlock appends plain, at most SSASBlockBytes long, as one block.
func (c *compressor) appendBlock(out, plain []byte) []byte {
	start := len(out)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(plain)))
	out = append(out, 0, 0, 0, 0) // COMPRESSED_SIZE, once known
	out = c.deflate(out, plain)
	if len(out)-start-8 >= len(plain) {
		out = append(out[:start+8], plain...)
	}
	binary.LittleEndian.PutUint32(out[start+4:], uint32(len(out)-start-8))
	return out
}

// appendBadBlock appends a block that says original bytes and does not
// decompress: a flag word of matches, and a match of three bytes that starts
// one byte back, before the block.
func appendBadBlock(out []byte, original int) []byte {
	data := []byte{0xff, 0xff, 0xff, 0xff, 0, 0}
	if original == len(data) {
		// Equal sizes would make it a stored block.
		data = append(data, 0, 0)
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(original))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(data)))
	return append(out, data...)
}

// deflate appends the LZ77 data of plain, which the algorithm of [MS-SSAS]
// 3.2.5 reads back.
func (c *compressor) deflate(out, plain []byte) []byte {
	clear(c.head[:])
	if c.prev == nil {
		c.prev = make([]int32, SSASBlockBytes)
	}
	prev := c.prev[:len(plain)]

	flagsAt := len(out) // where the flag word being filled is
	out = append(out, 0, 0, 0, 0)
	var flags uint32
	used := 0
	nibbleAt := -1 // the byte whose high nibble is free, or -1
	flag := func(match bool) {
		flags <<= 1
		if match {
			flags |= 1
		}
		if used++; used == 32 {
			binary.LittleEndian.PutUint32(out[flagsAt:], flags)
			flagsAt, flags, used = len(out), 0, 0
			out = append(out, 0, 0, 0, 0)
		}
	}
	hash := func(i int) uint32 {
		v := uint32(plain[i]) | uint32(plain[i+1])<<8 | uint32(plain[i+2])<<16
		return v * 2654435761 >> 19 % blockHashLen
	}
	insert := func(i int) {
		if i+3 <= len(plain) {
			h := hash(i)
			prev[i] = c.head[h]
			c.head[h] = int32(i + 1)
		}
	}

	// An item's bytes go in before its flag is counted: the flag that fills
	// a word begins the next word after them.
	for i := 0; i < len(plain); {
		best, distance := 0, 0
		if i+3 <= len(plain) {
			tries := 16
			for at := int(c.head[hash(i)]) - 1; at >= 0 && i-at <= blockWindow && tries > 0; at, tries = int(prev[at])-1, tries-1 {
				n := 0
				for i+n < len(plain) && plain[at+n] == plain[i+n] {
					n++
				}
				if n > best {
					best, distance = n, i-at
				}
			}
		}
		if best < 3 {
			out = append(out, plain[i])
			flag(false)
			insert(i)
			i++
			continue
		}

		length := best - 3
		out = binary.LittleEndian.AppendUint16(out, uint16(distance-1)<<3|uint16(min(length, 7)))
		if length >= 7 {
			length -= 7
			nibble := byte(min(length, 15))
			if nibbleAt < 0 {
				nibbleAt = len(out)
				out = append(out, nibble)
			} else {
				out[nibbleAt] |= nibble << 4
				nibbleAt = -1
			}
			if length >= 15 {
				length -= 15
				if length < 255 {
					out = append(out, byte(length))
				} else {
					// The decoder takes 22 from these two bytes and adds
					// 15, 7 and 3: they hold the match's length less 3.
					out = append(out, 255)
					out = binary.LittleEndian.AppendUint16(out, uint16(best-3))
				}
			}
		}
		flag(true)
		for end := i + best; i < end; i++ {
			insert(i)
		}
	}
	for ; used > 0 && used < 32; used++ {
		flags = flags<<1 | 1
	}
	if used == 0 {
		flags = 0xFFFFFFFF
	}
	binary.LittleEndian.PutUint32(out[flagsAt:], flags)
	return out
}

// Compress returns plain as the data of a compressed message: blocks of at
// most blockBytes of original data each, or of SSASBlockBytes when that is 0
// or more. It is what the fake sends for a compressed reply.
func Compress(plain []byte, blockBytes int) []byte {
	if blockBytes <= 0 || blockBytes > SSASBlockBytes {
		blockBytes = SSASBlockBytes
	}
	var (
		c   compressor
		out []byte
	)
	if len(plain) == 0 {
		return nil
	}
	for _, part := range chunks(plain, blockBytes, SSASBlockBytes) {
		out = c.appendBlock(out, part)
	}
	return out
}
