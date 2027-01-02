package xmla_test

// The decompressor through its one interface, on blocks made by hand from
// the algorithm of [MS-SSAS] 3.2.5. Each expected result was worked out from
// the document's pseudocode, not from the decompressor.

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// block is one compression data block of [MS-SSAS] 2.1.4.
func block(original int, data ...byte) []byte {
	b := binary.LittleEndian.AppendUint32(nil, uint32(original))
	b = binary.LittleEndian.AppendUint32(b, uint32(len(data)))
	return append(b, data...)
}

func message(blocks ...[]byte) []byte { return bytes.Join(blocks, nil) }

// abab is 16 bytes in 9: the literals a and b, then a match of 14 bytes that
// starts 2 back and so runs over its own output. The flag word is two
// literals and a match, and ones to its end.
var abab = block(16,
	0xff, 0xff, 0xff, 0x3f,
	'a', 'b',
	0x0f, 0x00, // 2 back, a length of 7 or more
	0x04, // the low nibble: 4 + 7 + 3 = 14
)

// ninetyFour is 94 bytes of a: a literal and 31 matches of 3 bytes, each 1
// back. That is 32 flags, so the flag word is used up exactly, and four more
// bytes of ones follow inside the compressed size.
var ninetyFour = block(94, append(append([]byte{0xff, 0xff, 0xff, 0x7f, 'a'}, make([]byte, 31*2)...), 0xff, 0xff, 0xff, 0xff)...)

func TestDecompressReadsBlocksMadeByHand(t *testing.T) {
	cases := map[string]struct {
		message []byte
		want    string
	}{
		"no block at all":                       {nil, ""},
		"a match that runs over its own output": {abab, "abababababababab"},
		"a block of equal sizes is stored": {
			// As LZ77 these bytes would be a flag word and a literal.
			block(5, 0, 0, 0, 0, 'x'), "\x00\x00\x00\x00x",
		},
		"the next block is found by the compressed size": {
			message(ninetyFour, block(3, 'x', 'y', 'z')), strings.Repeat("a", 94) + "xyz",
		},
		"two matches share one byte for their lengths": {
			// a, b, then 12 bytes and 14 bytes, both 2 back: the nibbles 2
			// and 4 of the byte 0x42.
			block(28, 0xff, 0xff, 0xff, 0x3f, 'a', 'b', 0x0f, 0x00, 0x42, 0x0f, 0x00),
			strings.Repeat("ab", 14),
		},
		"a length in a byte of its own": {
			// 1 back, nibble 15, then 100: 100 + 15 + 7 + 3 = 125.
			block(126, 0xff, 0xff, 0xff, 0x7f, 'a', 0x07, 0x00, 0x0f, 100),
			strings.Repeat("a", 126),
		},
		"a length in two bytes": {
			// 1 back, nibble 15, byte 255, then 297: 297 - 22 + 15 + 7 + 3 = 300.
			block(301, 0xff, 0xff, 0xff, 0x7f, 'a', 0x07, 0x00, 0x0f, 0xff, 0x29, 0x01),
			strings.Repeat("a", 301),
		},
		"a second flag word": {
			// 33 flags: a literal, 31 matches of 3, and in the next word one
			// more match of 3.
			block(97, append(append([]byte{0xff, 0xff, 0xff, 0x7f, 'a'}, make([]byte, 31*2)...), 0xff, 0xff, 0xff, 0xff, 0, 0)...),
			strings.Repeat("a", 97),
		},
		"an empty block": {message(block(0), abab), "abababababababab"},
		"a block that is larger compressed than original is compressed all the same": {
			// a, b and c as three literals: 7 bytes for 3. No server was
			// seen to send one; the documents allow it.
			message(abab, block(3, 0xff, 0xff, 0xff, 0x1f, 'a', 'b', 'c')), "abababababababababc",
		},
		"an empty block that holds a flag word": {message(block(0, 0xff, 0xff, 0xff, 0xff), abab), "abababababababab"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := xmla.Decompress(c.message)
			if err != nil {
				t.Fatalf("Decompress: %v", err)
			}
			if string(got) != c.want {
				t.Fatalf("got %d bytes %q, want %d bytes %q", len(got), got, len(c.want), c.want)
			}
		})
	}
}

// A long match over a short distance is the case a copy in runs must get
// right: every distance from 1 to 40, over a length that is no multiple of it.
func TestDecompressRepeatsAMatchAtEveryShortDistance(t *testing.T) {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMN"
	for distance := 1; distance <= len(alphabet); distance++ {
		const length = 1000
		// The literals, then one match of 1000 bytes.
		// A flag word of literals and then ones: a word that is all literals
		// is followed by another, for the match.
		var data []byte
		for left := distance; left >= 0; left -= 32 {
			n := min(left, 32)
			data = binary.LittleEndian.AppendUint32(data, uint32(uint64(1)<<(32-n)-1))
			data = append(data, alphabet[distance-left:distance-left+n]...)
			if n < 32 {
				break
			}
		}
		data = binary.LittleEndian.AppendUint16(data, uint16(distance-1)<<3|7)
		data = append(data, 0x0f, 0xff)
		data = binary.LittleEndian.AppendUint16(data, length-3)

		got, err := xmla.Decompress(block(distance+length, data...))
		if err != nil {
			t.Fatalf("distance %d: %v", distance, err)
		}
		want := strings.Repeat(alphabet[:distance], length/distance+2)[:distance+length]
		if string(got) != want {
			t.Fatalf("distance %d: got %q, want %q", distance, got, want)
		}
	}
}

func TestDecompressRefusesWhatItCannotRead(t *testing.T) {
	cases := map[string]struct {
		message []byte
		want    string // in the error
	}{
		"a block larger compressed than original that is not compressed data": {
			// The flag word says a match, and the block holds none.
			message(abab, block(3, 0xff, 0xff, 0xff, 0xff, 'a', 'b', 'c')), "block 2 (3 bytes, 7 compressed)",
		},
		"a message that ends inside a block's header": {
			message(abab, []byte{16, 0, 0}), "block 2",
		},
		"a block that runs past the end of its message": {
			message(abab, abab[:len(abab)-1]), "block 2",
		},
		"a match that starts before the block": {
			block(16, 0xff, 0xff, 0xff, 0x3f, 'a', 'b', 0x17, 0x00, 0x04), "block 1",
		},
		"a match that runs past the original size": {
			block(15, 0xff, 0xff, 0xff, 0x3f, 'a', 'b', 0x0f, 0x00, 0x04), "block 1",
		},
		"data that ends before the original size is reached": {
			block(17, 0xff, 0xff, 0xff, 0x3f, 'a', 'b', 0x0f, 0x00, 0x04), "block 1",
		},
		"data that ends inside a match": {
			block(16, 0xff, 0xff, 0xff, 0x3f, 'a', 'b', 0x0f), "block 1",
		},
		"an original size beyond what is read": {
			block(1<<30, 0xff, 0xff, 0xff, 0x7f, 'a', 0x07, 0x00), "block 1",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := xmla.Decompress(c.message)
			if err == nil {
				t.Fatalf("read as %d bytes, want an error", len(got))
			}
			if got != nil {
				t.Errorf("an error came with %d bytes", len(got))
			}
			wantKind(t, err, xmla.Response)
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("the error is %q, want it to hold %q", err, c.want)
			}
		})
	}
}

// The fake server's compressor and the decompressor are each other's
// inverse, over text that compresses, bytes that do not, and every size
// about a flag word's end.
func TestWhatTheFakeServerCompressesIsReadBack(t *testing.T) {
	noise := make([]byte, 200_000)
	state := uint32(582)
	for i := range noise {
		state = state*1664525 + 1013904223
		noise[i] = byte(state >> 24)
	}
	var rows bytes.Buffer
	if err := xmlatest.WideMixed.Document(1, 3000).Write(&rows); err != nil {
		t.Fatal(err)
	}
	plain := map[string][]byte{
		"a recorded reply":     []byte(fixture(t, "tabular-dax-table.xml")),
		"a workload's rows":    rows.Bytes(),
		"noise":                noise,
		"one byte, many times": bytes.Repeat([]byte{'a'}, 150_000),
		"text and then noise":  append([]byte(strings.Repeat("<row><C0>1</C0></row>", 5000)), noise...),
	}
	for n := range 80 {
		plain[fmt.Sprintf("%d bytes of a phrase", n)] = []byte(strings.Repeat("abcab", 16)[:n])
	}
	for name, want := range plain {
		for _, blockBytes := range []int{0, 1000, 33} {
			compressed := xmlatest.Compress(want, blockBytes)
			got, err := xmla.Decompress(compressed)
			if err != nil {
				t.Fatalf("%s, blocks of %d: %v", name, blockBytes, err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("%s, blocks of %d: %d bytes came back as %d, and first differ at %d", name, blockBytes, len(want), len(got), firstDifference(got, want))
			}
		}
	}
	// Text compresses, and noise is stored: a block of it has equal sizes.
	if text := plain["a workload's rows"]; len(xmlatest.Compress(text, 0)) > len(text)/4 {
		t.Errorf("%d bytes of rows compressed to %d", len(text), len(xmlatest.Compress(text, 0)))
	}
	if got := xmlatest.Compress(noise[:1000], 0); len(got) != 8+1000 || !bytes.Equal(got[8:], noise[:1000]) {
		t.Errorf("1000 bytes of noise compressed to %d, want them stored", len(got))
	}
}

// A block whose last item fills its flag word ends with four bytes of ones,
// as SSAS 2022 was seen to end it, and the block after it is still found.
func TestTheFakeServerEndsAFullFlagWordWithFourBytesOfOnes(t *testing.T) {
	// A literal and 31 matches of three bytes would be 94; one long match
	// is what the fake writes, so take 32 literals: 32 different bytes, and
	// then the same again so that the block is smaller compressed.
	plain := []byte("abcdefghijklmnopqrstuvwxyzABCDE" + "abcdefghijklmnopqrstuvwxyzABCDE")
	got := xmlatest.Compress(plain, 0)
	// 31 literals and a match fill the word. The match is 30 back and 31
	// long: the nibble 15, and then 31 - 3 - 7 - 15 in a byte.
	want := block(len(plain), append(append([]byte{0x01, 0x00, 0x00, 0x00}, plain[:31]...), 30<<3|7, 0x00, 0x0f, 31-3-7-15, 0xff, 0xff, 0xff, 0xff)...)
	if !bytes.Equal(got, want) {
		t.Fatalf("got  %x\nwant %x", got, want)
	}
}
