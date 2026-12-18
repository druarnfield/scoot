package probe

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"strings"
	"testing"

	"github.com/klauspost/compress/xpress"
)

// The two Plain LZ77 examples in [MS-XCA] section 3.1 (v20240423).
var xcaVectors = []struct {
	name string
	in   []byte
	want string
}{
	{
		name: "alphabet",
		in: append([]byte{0x3f, 0x00, 0x00, 0x00},
			[]byte("abcdefghijklmnopqrstuvwxyz")...),
		want: "abcdefghijklmnopqrstuvwxyz",
	},
	{
		name: "abc x 100",
		in:   []byte{0xff, 0xff, 0xff, 0x1f, 0x61, 0x62, 0x63, 0x17, 0x00, 0x0f, 0xff, 0x26, 0x01},
		want: strings.Repeat("abc", 100),
	},
}

// The [MS-SSAS] 3.2.5 decoder reproduces the [MS-XCA] 3.1 outputs.
func TestSSASDecoderOnXCAVectors(t *testing.T) {
	for _, v := range xcaVectors {
		got, err := decompressBlock(v.in, len(v.want))
		if err != nil || string(got) != v.want {
			t.Errorf("%s: got %q, %v", v.name, got, err)
		}
	}
}

// klauspost/compress/xpress reproduces them too.
func TestKlauspostOnXCAVectors(t *testing.T) {
	for _, v := range xcaVectors {
		got, err := xpress.AppendDecompressed(nil, v.in)
		if err != nil || string(got) != v.want {
			t.Errorf("%s: got %q, %v", v.name, got, err)
		}
	}
}

// The two decoders end a block differently. [MS-XCA] 2.4 ends on a match flag
// with no input left, which relies on the encoder padding the last flag group
// with ones. [MS-SSAS] 3.2.5 ends when the output reaches ORIGINAL_SIZE and
// never reads the padding. A stream whose padding bits are zero is valid under
// [MS-SSAS] and truncated under [MS-XCA]. Whether SSAS ever pads with zeros is
// unknown; this only shows the two readings part there.
func TestTerminationDiffers(t *testing.T) {
	zeroPadded := append([]byte{0x00, 0x00, 0x00, 0x00}, []byte("abcdefghijklmnopqrstuvwxyz")...)
	if got, err := decompressBlock(zeroPadded, 26); err != nil || string(got) != "abcdefghijklmnopqrstuvwxyz" {
		t.Fatalf("SSAS decoder: %q, %v", got, err)
	}
	if _, err := xpress.AppendDecompressed(nil, zeroPadded); err == nil {
		t.Fatalf("klauspost accepted a zero-padded final flag group; the finding needs revising")
	}
}

// Differential check: wherever klauspost decodes a random stream, the
// [MS-SSAS] decoder told that output length produces the same bytes.
func TestDifferentialRandom(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	agreed := 0
	for n := 0; n < 300000; n++ {
		in := make([]byte, 4+r.Intn(60))
		r.Read(in)
		want, err := xpress.AppendDecompressed(nil, in)
		if err != nil || len(want) == 0 {
			continue
		}
		got, err := decompressBlock(in, len(want))
		if err != nil {
			// klauspost accepts the [MS-XCA] LE32 length escape, which
			// [MS-SSAS] 3.2.5 lacks; a zero LE16 length is corrupt there.
			continue
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("mismatch on %x", in)
		}
		agreed++
	}
	if agreed < 1000 {
		t.Fatalf("only %d streams compared", agreed)
	}
	t.Logf("%d random streams decoded identically", agreed)
}

func frame(orig int, body []byte) []byte {
	h := make([]byte, 8)
	binary.LittleEndian.PutUint32(h[0:], uint32(orig))
	binary.LittleEndian.PutUint32(h[4:], uint32(len(body)))
	return append(h, body...)
}

// A message of several [MS-SSAS] 2.1.4 blocks concatenates their outputs.
// The stored block (sizes equal) is synthetic; nothing here comes from SSAS.
func TestFrames(t *testing.T) {
	msg := append(frame(26, xcaVectors[0].in), frame(300, xcaVectors[1].in)...)
	msg = append(msg, frame(5, []byte("<row>"))...)
	got, err := decodeFrames(msg, true)
	want := "abcdefghijklmnopqrstuvwxyz" + strings.Repeat("abc", 100) + "<row>"
	if err != nil || string(got) != want {
		t.Fatalf("got %q, %v", got, err)
	}
	// Read strictly, without the stored-block convention, the same bytes
	// decode as an LZ77 block: flag word "<row" then one byte for 32 items,
	// which runs out of input.
	if _, err := decodeFrames(msg, false); err == nil {
		t.Fatalf("strict reading accepted a stored block")
	}
}
