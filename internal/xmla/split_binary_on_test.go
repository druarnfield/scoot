//go:build scoot_readsplit

package xmla_test

// What a build with the tag scoot_readsplit tells of a read whose reply
// came as binary XML (#597): decoding the binary tokens is a part of its
// own. Run with go test -tags scoot_readsplit.

import (
	"context"
	"sync"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// partsOfARead reads the statement's rows, asked for as the response
// encoding, and gives every part another goroutine found the read in, with
// the part that was there when the rows had ended.
func partsOfARead(t *testing.T, as xmla.Encoding, want int) (found map[xmla.Part]bool, after xmla.Part) {
	t.Helper()
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply("SELECT it", splitRows(want))
	conn := splitOpen(t, srv)
	rows, err := conn.QueryAs(context.Background(), "SELECT it", as)
	if err != nil {
		t.Fatal(err)
	}
	if rows.Binary() != (as == xmla.Binary) {
		t.Fatalf("asked for %v, the reply came as binary XML: %v", as, rows.Binary())
	}
	xmla.At.Store(uint32(xmla.PartCaller))

	found = map[xmla.Part]bool{}
	stop := make(chan struct{})
	var looking sync.WaitGroup
	looking.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				found[xmla.Part(xmla.At.Load())] = true
			}
		}
	})
	n := 0
	for rows.Next() {
		n++
	}
	close(stop)
	looking.Wait()
	if rows.Err() != nil || n != want {
		t.Fatalf("read %d rows of %d, %v", n, want, rows.Err())
	}
	return found, xmla.Part(xmla.At.Load())
}

// A row of a binary reply is read in the part of the binary tokens, and its
// values in the part of the values, as a text reply's are. When the rows
// have ended the part is the caller's again.
func TestABinaryReplysRowsAreReadInAPartOfTheirOwn(t *testing.T) {
	found, after := partsOfARead(t, xmla.Binary, 200_000)
	if !found[xmla.PartBinary] || !found[xmla.PartValue] {
		t.Errorf("the read was found in the parts %v: not in the binary tokens' (%d) and the values' (%d)", found, xmla.PartBinary, xmla.PartValue)
	}
	if after != xmla.PartCaller {
		t.Errorf("after the rows the part is %d, and it was the caller's, %d", after, xmla.PartCaller)
	}
}

// A text reply has no binary tokens.
func TestATextReplysRowsAreNeverInThePartOfTheBinaryTokens(t *testing.T) {
	found, _ := partsOfARead(t, xmla.Text, 50_000)
	if found[xmla.PartBinary] {
		t.Errorf("the read of a text reply was found in the part of the binary tokens: %v", found)
	}
}

// Every part has a number of its own, and the caller's come after them.
func TestThePartsOfTheClientHaveNumbersOfTheirOwn(t *testing.T) {
	parts := []xmla.Part{xmla.PartOther, xmla.PartWire, xmla.PartUnseal, xmla.PartDecompress, xmla.PartXML, xmla.PartValue, xmla.PartBinary}
	seen := map[xmla.Part]bool{}
	for _, p := range parts {
		if seen[p] || p >= xmla.PartCaller {
			t.Errorf("the part %d is another's number, or the caller's (%d on)", p, xmla.PartCaller)
		}
		seen[p] = true
	}
}
