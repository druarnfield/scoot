package xmla_test

// Data left in a block after its original size is reached (the owner's
// ruling of 2 January 2027). A block has no checksum, and the end of its
// data is the one check it has on itself: a block that says fewer original
// bytes than its data holds was read short, and the rows after it joined on
// as if nothing were missing.

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// sixBlocks is a rowset of 60 rows as a compressed message in blocks of 700
// bytes of text, with where each block starts.
func sixBlocks(t *testing.T) (message []byte, starts []int) {
	t.Helper()
	rows := make([]string, 60)
	for i := range rows {
		rows[i] = cells(idField, fmt.Sprint(100000+i))
	}
	message = xmlatest.Compress([]byte(xmlatest.Rowset(idField, rows...)), 700)
	for at := 0; at < len(message); at += 8 + int(binary.LittleEndian.Uint32(message[at+4:])) {
		starts = append(starts, at)
	}
	if len(starts) < 4 {
		t.Fatalf("the message is %d blocks, want several", len(starts))
	}
	return message, starts
}

// wantBlockRefused fails the test unless the message is refused as a bad
// response that names the block.
func wantBlockRefused(t *testing.T, message []byte, block int, what string) {
	t.Helper()
	got, err := xmla.Decompress(message)
	if err == nil {
		t.Fatalf("%s: read as %d bytes with no error", what, len(got))
	}
	wantKind(t, err, xmla.Response)
	if !strings.Contains(err.Error(), fmt.Sprintf("compression block %d ", block)) {
		t.Fatalf("%s: the error does not name block %d: %v", what, block, err)
	}
}

func TestABlockThatSaysFewerOriginalBytesThanItsDataHoldsIsRefused(t *testing.T) {
	whole, starts := sixBlocks(t)
	for i, at := range starts {
		original := binary.LittleEndian.Uint32(whole[at:])
		compressed := binary.LittleEndian.Uint32(whole[at+4:])
		for lowered := range original {
			if lowered == compressed {
				// Equal sizes are a stored block: another reading of the
				// same bytes, which the decompressor cannot tell from data
				// that was stored.
				continue
			}
			message := append([]byte(nil), whole...)
			binary.LittleEndian.PutUint32(message[at:], lowered)
			wantBlockRefused(t, message, i+1, fmt.Sprintf("block %d says %d original bytes and holds %d", i+1, lowered, original))
		}
	}
}

// A compressed size that takes in the whole of the next block leaves that
// block as data past the original size.
func TestABlockWhoseCompressedSizeSwallowsTheNextBlockIsRefused(t *testing.T) {
	whole, starts := sixBlocks(t)
	for i, at := range starts[:len(starts)-1] {
		next := 8 + binary.LittleEndian.Uint32(whole[starts[i+1]+4:])
		message := append([]byte(nil), whole...)
		binary.LittleEndian.PutUint32(message[at+4:], binary.LittleEndian.Uint32(whole[at+4:])+next)
		wantBlockRefused(t, message, i+1, fmt.Sprintf("block %d takes in block %d", i+1, i+2))
	}
}

// What SSAS 2022 leaves is read: four bytes after a flag word that is used
// up, the flag word it began and had no item for. Nothing else is.
func TestOnlyAFlagWordWithNoItemMayFollowABlocksLastItem(t *testing.T) {
	// 94 bytes of a: a literal and 31 matches, which use up the flag word.
	full := append([]byte{0xff, 0xff, 0xff, 0x7f, 'a'}, make([]byte, 31*2)...)
	// 16 bytes in three items, which leave 29 bits of the flag word.
	part := []byte{0xff, 0xff, 0xff, 0x3f, 'a', 'b', 0x0f, 0x00, 0x04}
	ones := []byte{0xff, 0xff, 0xff, 0xff}
	with := func(data []byte, more ...byte) []byte { return append(append([]byte(nil), data...), more...) }

	for name, tc := range map[string]struct {
		original int
		data     []byte
		read     bool
	}{
		"nothing after a flag word that is used up":        {94, full, true},
		"four bytes after a flag word that is used up":     {94, with(full, ones...), true},
		"four bytes of anything after one":                 {94, with(full, 1, 2, 3, 4), true},
		"three bytes after a flag word that is used up":    {94, with(full, ones[:3]...), false},
		"five bytes after a flag word that is used up":     {94, with(full, 0xff, 0xff, 0xff, 0xff, 0xff), false},
		"eight bytes after a flag word that is used up":    {94, with(full, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff), false},
		"nothing after a flag word with bits left":         {16, part, true},
		"four bytes after a flag word with bits left":      {16, with(part, ones...), false},
		"one byte after a flag word with bits left":        {16, with(part, 'x'), false},
		"an empty block of a flag word and no item":        {0, ones, true},
		"an empty block with an item":                      {0, with(ones, 'a'), false},
		"an empty block of less than a flag word":          {0, ones[:2], false},
		"32 literals under a flag word of zeros, and more": {32, with(make([]byte, 4), []byte(strings.Repeat("a", 32)+"b")...), false},
	} {
		t.Run(name, func(t *testing.T) {
			// A block after it shows the message goes on from the right place.
			got, err := xmla.Decompress(message(block(tc.original, tc.data...), block(3, 'x', 'y', 'z')))
			if !tc.read {
				wantBlockRefused(t, message(block(tc.original, tc.data...), block(3, 'x', 'y', 'z')), 1, name)
				if !strings.Contains(err.Error(), "data is left after the original size is reached") {
					t.Errorf("the refusal does not say why: %v", err)
				}
				return
			}
			if err != nil || len(got) != tc.original+3 || !strings.HasSuffix(string(got), "xyz") {
				t.Fatalf("read as %d bytes, %v; want %d that end in the next block's", len(got), err, tc.original+3)
			}
		})
	}
}
