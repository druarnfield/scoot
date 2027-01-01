package xmla

import (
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

// The capture of ticket #549.

// Option bits of [MS-SSAS] 2.1.1.
const (
	RespSX     byte = 0x08
	RespXpress byte = 0x10
)

// SetCaptureOptions has every connection ask for the RESP bits: on every
// record from the first, or only once the login is done.
func SetCaptureOptions(t *testing.T, bits byte, afterLoginOnly bool) {
	captureOptions = func(c *Conn) byte {
		if afterLoginOnly && c.seal == nil {
			return 0
		}
		return bits
	}
	t.Cleanup(func() { captureOptions = nil })
}

// Seen is one message received.
type Seen struct {
	Activity Activity
	Type     string
	Options  byte
}

// SeeMessages calls seen with every message received.
func SeeMessages(t *testing.T, seen func(Seen)) {
	messageSeen = func(a Activity, typ string, options byte) { seen(Seen{a, typ, options}) }
	t.Cleanup(func() { messageSeen = nil })
}

// RawReply is the response to one statement below the decode stage.
type RawReply struct {
	Type     string
	Options  byte
	Unsealed []byte // every frame's plaintext, in order
	Records  int    // DIME records
	Wire     int64  // bytes of those records, headers and padding included
}

// Raw sends a statement and reads its whole response without decoding it.
func Raw(c *Conn, statement string, limit time.Duration) (RawReply, error) {
	c.activity = ActivityStatement
	_ = c.nc.SetDeadline(time.Now().Add(limit))
	defer func() { _ = c.nc.SetDeadline(time.Time{}) }()
	if err := c.send(executeEnvelope(c.sessionID, c.database, statement)); err != nil {
		return RawReply{}, err
	}
	m, err := readDIMEMessage(c.br)
	if err != nil {
		return RawReply{}, err
	}
	c.frames.r, c.frames.plain = m, nil
	plain, err := io.ReadAll(&c.frames)
	return RawReply{Type: m.Type, Options: m.Options, Unsealed: plain, Records: m.records, Wire: m.wire}, err
}

// BlockEnd is where the decoder stood at the end of a block.
type BlockEnd = blockEnd

// DecompressBlock is the decoder of [MS-SSAS] 3.2.5.
func DecompressBlock(in []byte, size int) ([]byte, BlockEnd, error) {
	return decompressBlock(in, size)
}

// SetStoredWhenEqual sets how a block of equal sizes is read.
func SetStoredWhenEqual(t *testing.T, stored bool) {
	old := xpressStoredWhenEqual
	xpressStoredWhenEqual = stored
	t.Cleanup(func() { xpressStoredWhenEqual = old })
}
