package xmla

import (
	"bytes"
	"io"
	"testing"
	"time"
)

// OpenLimit and EndSessionWait are the two fixed waits, shown to the tests.
func OpenLimit() time.Duration      { return openLimit }
func EndSessionWait() time.Duration { return endSessionWait }

// SetOpenLimit shortens Open's fixed limit for one test.
func SetOpenLimit(t *testing.T, d time.Duration) {
	old := openLimit
	openLimit = d
	t.Cleanup(func() { openLimit = old })
}

// SetEndSessionWait shortens Close's wait for one test.
func SetEndSessionWait(t *testing.T, d time.Duration) {
	old := endSessionWait
	endSessionWait = d
	t.Cleanup(func() { endSessionWait = old })
}

// EndSession ends the connection's session on the server and leaves the
// connection believing it still has one.
func EndSession(c *Conn) { c.endSession() }

// SetDatabase makes the connection's next statements name another database.
// A caller cannot: the database is fixed when the connection is opened.
func SetDatabase(c *Conn, database string) { c.database = database }

// Decompress is the decompressor's one interface, bytes in and bytes out, as
// testdata/documents/README.md gives it.
func Decompress(message []byte) ([]byte, error) { return decompress(message) }

// SeeReplies calls seen with the TYPE of every message received, on any
// connection, and the connection it came on, until the test ends.
func SeeReplies(t *testing.T, seen func(c *Conn, activity Activity, contentType string)) {
	replySeen = seen
	t.Cleanup(func() { replySeen = nil })
}

// Block is one compression data block as it was read.
type Block = readBlock

// SeeBlocks calls seen with every compression block read, on any connection,
// until the test ends.
func SeeBlocks(t *testing.T, seen func(Block)) {
	blockSeen = seen
	t.Cleanup(func() { blockSeen = nil })
}

// DecompressFrom is Decompress for a message that arrives through a reader,
// as the decode stage meets it.
func DecompressFrom(r io.Reader) ([]byte, error) {
	var out bytes.Buffer
	if _, err := io.Copy(&out, &blockReader{r: r}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// DecodeStage is the decode stage of a compressed message over r, as a
// connection keeps it, and the function that starts it on the next message,
// as receive does.
func DecodeStage(r io.Reader) (stage io.Reader, next func(io.Reader)) {
	b := &blockReader{}
	b.reset(r)
	return b, b.reset
}
