package xmla_test

// The decompressor's fuzz target. Its seeds run as an ordinary test; to fuzz:
//
//	go test -run '^$' -fuzz '^FuzzDecompress$' -fuzztime 1m -fuzzminimizetime 20x ./internal/xmla

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/iotest"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// FuzzDecompress reads the bytes twice over.
//
// As a compressed message: whatever they are, the decompressor gives bytes or
// a Response error and never both, and gives the same however the bytes
// arrive.
//
// As a message to compress: what the fake server makes of them, in blocks of
// the size given, is read back to the same bytes, and every block of it is
// read alike by the second decoder.
func FuzzDecompress(f *testing.F) {
	recorded, _ := filepath.Glob(filepath.Join(blocksDir, "*.block"))
	for _, file := range recorded {
		b, err := os.ReadFile(file)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b, uint16(0))
	}
	for _, name := range []string{"tabular-dax-table.xml", "md-mdx-typed.xml"} {
		b, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b, uint16(0))
		f.Add(xmlatest.Compress(b, 0), uint16(100))
		f.Add(xmlatest.Compress(b, 700), uint16(33))
	}
	f.Add(message(abab, ninetyFour, block(3, 'x', 'y', 'z')), uint16(1))
	f.Add(block(301, 0xff, 0xff, 0xff, 0x7f, 'a', 0x07, 0x00, 0x0f, 0xff, 0x29, 0x01), uint16(7))
	f.Add(block(3, 0xff, 0xff, 0xff, 0x1f, 'a', 'b', 'c'), uint16(0))
	f.Add([]byte{}, uint16(0))

	f.Fuzz(func(t *testing.T, data []byte, blockBytes uint16) {
		got, err := xmla.Decompress(data)
		if err != nil {
			var xe *xmla.Error
			if got != nil || !errors.As(err, &xe) || xe.Kind != xmla.Response {
				t.Fatalf("a message that is not read gave %d bytes and %T: %v", len(got), err, err)
			}
		}
		slow, slowErr := xmla.DecompressFrom(iotest.OneByteReader(bytes.NewReader(data)))
		if !bytes.Equal(got, slow) || (err == nil) != (slowErr == nil) || err != nil && err.Error() != slowErr.Error() {
			t.Fatalf("read whole: %d bytes, %v; read a byte at a time: %d bytes, %v", len(got), err, len(slow), slowErr)
		}

		compressed := xmlatest.Compress(data, int(blockBytes))
		back, err := xmla.Decompress(compressed)
		if err != nil {
			t.Fatalf("what the fake compressed is not read: %v", err)
		}
		if !bytes.Equal(back, data) {
			t.Fatalf("%d bytes came back as %d; they first differ at byte %d", len(data), len(back), firstDifference(back, data))
		}
		for i, b := range blocksOf(t, compressed) {
			b.readAlike(t, "block "+string(rune('0'+i%10)))
			b.kind(t, "a block of the fake's")
		}
	})
}
