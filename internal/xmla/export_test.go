package xmla

import (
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
