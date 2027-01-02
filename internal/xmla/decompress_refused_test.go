package xmla_test

// What the decode stage does after it has refused a block.

import (
	"bytes"
	"io"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
)

// A block has no number on the wire, so a reader that went on after a bad
// one would hand on the next block's text as if nothing were missing.
func TestABlockThatIsRefusedIsTheEndOfItsMessage(t *testing.T) {
	// A match that starts before the block, and then a good block.
	bad := block(16, 0xff, 0xff, 0xff, 0xff, 0x0f, 0x00, 0x04)
	stage, next := xmla.DecodeStage(bytes.NewReader(message(block(3, 'x', 'y', 'z'), bad, abab)))

	p := make([]byte, 64)
	if n, err := stage.Read(p); err != nil || string(p[:n]) != "xyz" {
		t.Fatalf("the first block read as %q, %v", p[:n], err)
	}
	_, refused := stage.Read(p)
	wantKind(t, refused, xmla.Response)
	for i := range 3 {
		if n, err := stage.Read(p); n != 0 || err != refused {
			t.Fatalf("read %d after the refusal gave %q, %v; want no bytes and the refusal again", i+1, p[:n], err)
		}
	}

	// The next message starts clean.
	next(bytes.NewReader(abab))
	got, err := io.ReadAll(stage)
	if err != nil || string(got) != "abababababababab" {
		t.Errorf("the next message read as %q, %v", got, err)
	}
}
