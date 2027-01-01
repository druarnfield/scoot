package xmla

// The compression data block of [MS-SSAS] 2.1.4 and the decompression of
// 3.2.5, for the capture of ticket #549. The decoder is the one of the
// compression research (#108, docs/research/xmla-response-compression-probe
// on branch research/xmla-response-compression), which follows the
// pseudocode line for line and adds bounds checks; here it also says where
// it stopped, so that a capture can show how a block ends.

import (
	"encoding/binary"
	"errors"
	"io"
)

const typeXMLXpress = "application/xml+xpress"

var errCorruptBlock = errors.New("xpress: corrupt block")

// blockEnd is where the decoder stood when a block's last byte was written.
type blockEnd struct {
	Consumed     int    // bytes of the block's data that were read
	FlagBitsLeft int    // bits of the last flag word not used
	Flags        uint32 // the last flag word
	HalfNibble   bool   // a length nibble was left half used
}

// decompressBlock decodes one block into exactly size bytes. The loop is
// driven by the output size, as in [MS-SSAS] 3.2.5, not by an end marker.
func decompressBlock(in []byte, size int) ([]byte, blockEnd, error) {
	out := make([]byte, 0, size)
	var kind uint32
	kindBit := 0
	haveNibble := false
	var nibble byte
	i := 0
	fail := func() ([]byte, blockEnd, error) { return nil, blockEnd{Consumed: i}, errCorruptBlock }
	for len(out) < size {
		if kindBit == 0 {
			if len(in)-i < 4 {
				return fail()
			}
			kind = binary.LittleEndian.Uint32(in[i:])
			i += 4
			kindBit = 32
		}
		kindBit--
		if kind&(1<<kindBit) == 0 {
			if len(in)-i < 1 {
				return fail()
			}
			out = append(out, in[i])
			i++
			continue
		}
		if len(in)-i < 2 {
			return fail()
		}
		length := int(binary.LittleEndian.Uint16(in[i:]))
		i += 2
		offset := length >> 3
		length &= 7
		if length == 7 {
			if !haveNibble {
				if len(in)-i < 1 {
					return fail()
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
					return fail()
				}
				length = int(in[i])
				i++
				if length == 255 {
					if len(in)-i < 2 {
						return fail()
					}
					length = int(binary.LittleEndian.Uint16(in[i:]))
					i += 2
					if length < 22 {
						return fail()
					}
					length -= 22
				}
				length += 15
			}
			length += 7
		}
		length += 3
		if offset+1 > len(out) || length > size-len(out) {
			return fail()
		}
		for ; length > 0; length-- {
			out = append(out, out[len(out)-offset-1])
		}
	}
	return out, blockEnd{Consumed: i, FlagBitsLeft: kindBit, Flags: kind, HalfNibble: haveNibble}, nil
}

// xpressBlockMax is the most either size of a block may say here. Nothing in
// [MS-SSAS] caps it; the capture says what the server sends.
const xpressBlockMax = 16 << 20

// xpressStoredWhenEqual reads a block whose two sizes are equal as stored.
// [MS-SSAS] does not say so; the capture is what decides it.
var xpressStoredWhenEqual = true

// xpressReader is the decode stage of application/xml+xpress: it reads
// compression data blocks from the unsealed bytes of a message and gives
// their plaintext, a block at a time.
type xpressReader struct {
	r    io.Reader
	in   []byte
	rest []byte
	out  []byte // decompressBlockCopies' storage, used again block after block
}

func (x *xpressReader) Read(p []byte) (int, error) {
	for len(x.rest) == 0 {
		if err := x.next(); err != nil {
			return 0, err
		}
	}
	n := copy(p, x.rest)
	x.rest = x.rest[n:]
	return n, nil
}

func (x *xpressReader) next() error {
	var h [8]byte
	if n, err := readWhole(x.r, h[:]); err != nil {
		if err == io.EOF && n > 0 {
			return responseError("the message ends inside a compression block's header")
		}
		return err
	}
	orig := int(binary.LittleEndian.Uint32(h[0:]))
	comp := int(binary.LittleEndian.Uint32(h[4:]))
	if orig > xpressBlockMax || comp > xpressBlockMax {
		return responseError("a compression block of %d bytes, %d compressed, is larger than is read", orig, comp)
	}
	if cap(x.in) < comp {
		x.in = make([]byte, comp)
	}
	x.in = x.in[:comp]
	if _, err := readWhole(x.r, x.in); err != nil {
		if err == io.EOF {
			return responseError("a compression block of %d bytes runs past the end of its message", comp)
		}
		return err
	}
	if xpressStoredWhenEqual && orig == comp {
		x.rest = append([]byte(nil), x.in...)
		return nil
	}
	var out []byte
	var err error
	if xpressBlockCopies {
		out, err = decompressBlockCopies(x.in, orig, x.out)
		x.out = out
	} else {
		out, _, err = decompressBlock(x.in, orig)
	}
	if err != nil {
		return &Error{Kind: Response, text: "a compression block failed to decompress", err: err}
	}
	x.rest = out
	return nil
}
