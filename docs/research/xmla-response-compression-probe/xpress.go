// Package probe is a throwaway check for docs/research/xmla-response-compression.md.
//
// decompressBlock follows the decompression pseudocode in [MS-SSAS] section
// 3.2.5 line for line, adding only bounds checks. decodeFrames follows the
// compression data block layout in [MS-SSAS] section 2.1.4. Neither has been
// run against an Analysis Services server.
package probe

import (
	"encoding/binary"
	"errors"
	"fmt"
)

var errCorrupt = errors.New("xpress: corrupt block")

// decompressBlock decodes one compressed block into exactly size bytes. The
// loop is driven by the output size, as in [MS-SSAS] 3.2.5, not by an
// end-of-data marker.
func decompressBlock(in []byte, size int) ([]byte, error) {
	out := make([]byte, 0, size)
	var kind uint32
	kindBit := 0
	haveNibble := false
	var nibble byte
	i := 0
	need := func(n int) error {
		if len(in)-i < n {
			return errCorrupt
		}
		return nil
	}
	for len(out) < size {
		if kindBit == 0 {
			if err := need(4); err != nil {
				return nil, err
			}
			kind = binary.LittleEndian.Uint32(in[i:])
			i += 4
			kindBit = 32
		}
		kindBit--
		if kind&(1<<kindBit) == 0 {
			if err := need(1); err != nil {
				return nil, err
			}
			out = append(out, in[i])
			i++
			continue
		}
		if err := need(2); err != nil {
			return nil, err
		}
		length := int(binary.LittleEndian.Uint16(in[i:]))
		i += 2
		offset := length >> 3
		length &= 7
		if length == 7 {
			if !haveNibble {
				if err := need(1); err != nil {
					return nil, err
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
				if err := need(1); err != nil {
					return nil, err
				}
				length = int(in[i])
				i++
				if length == 255 {
					if err := need(2); err != nil {
						return nil, err
					}
					length = int(binary.LittleEndian.Uint16(in[i:]))
					i += 2
					if length < 22 {
						return nil, errCorrupt
					}
					length -= 22
				}
				length += 15
			}
			length += 7
		}
		length += 3
		if offset+1 > len(out) || length > size-len(out) {
			return nil, errCorrupt
		}
		for ; length > 0; length-- {
			out = append(out, out[len(out)-offset-1])
		}
	}
	return out, nil
}

// decodeFrames walks a decrypted message as a run of [MS-SSAS] 2.1.4
// compression data blocks: ORIGINAL_SIZE (LE32), COMPRESSED_SIZE (LE32),
// then COMPRESSED_SIZE bytes.
//
// storedWhenEqual treats a block whose two sizes are equal as stored, not
// compressed. [MS-SSAS] does not say this; it is what a third-party decoder
// does against Power BI's XMLA endpoint. It is a switch here so the test can
// show what changes when the assumption is wrong.
func decodeFrames(msg []byte, storedWhenEqual bool) ([]byte, error) {
	var out []byte
	for len(msg) > 0 {
		if len(msg) < 8 {
			return nil, fmt.Errorf("xpress: %d trailing bytes, short of a block header", len(msg))
		}
		orig := int(binary.LittleEndian.Uint32(msg[0:]))
		comp := int(binary.LittleEndian.Uint32(msg[4:]))
		msg = msg[8:]
		if comp > len(msg) {
			return nil, fmt.Errorf("xpress: block wants %d bytes, %d left", comp, len(msg))
		}
		body := msg[:comp]
		msg = msg[comp:]
		if storedWhenEqual && orig == comp {
			out = append(out, body...)
			continue
		}
		b, err := decompressBlock(body, orig)
		if err != nil {
			return nil, err
		}
		out = append(out, b...)
	}
	return out, nil
}
