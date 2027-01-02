package xmla

// The trace: the plaintext of the wire, handed to the caller a frame at a
// time (spec #123, section 13).

import (
	"fmt"
	"io"
	"time"
)

// Activity says what the connection was doing when a frame was sent or received.
type Activity int

const (
	// ActivityLookup: the instance lookup, on its own socket.
	ActivityLookup Activity = iota + 1
	// ActivityLogin: the rest of Open, from the first Authenticate to the reply
	// that begins the session. It holds the handshake tokens.
	ActivityLogin
	// ActivityStatement: one statement and its response.
	ActivityStatement
	// ActivityClose: the end of the session.
	ActivityClose
)

func (a Activity) String() string {
	switch a {
	case ActivityLookup:
		return "lookup"
	case ActivityLogin:
		return "login"
	case ActivityStatement:
		return "statement"
	case ActivityClose:
		return "close"
	}
	return fmt.Sprintf("Activity(%d)", int(a))
}

// TraceEvent is one frame the client sent or received, above the seal. A
// message that is not sealed, in the lookup and during the handshake, has no
// frames: each of its DIME records is an event in their place, in pieces of at
// most 64 KiB.
//
// A compressed reply is given as the bytes it decompresses to, a compression
// block at a time, whether or not it is sealed: the trace is of plaintext. A
// block that does not arrive whole, or that does not decompress, is no event:
// the error of the second names it by its number, and nothing in the trace
// says that it came.
//
// Nothing is redacted: the bytes hold the statement, the column names and
// every cell, and during the login the handshake tokens. The password is
// never on the wire.
type TraceEvent struct {
	Time     time.Time
	Sent     bool // false: received
	Activity Activity
	// Bytes is the plaintext. It is valid only during the call, and must not
	// be changed.
	Bytes []byte
}

// traced calls the hook, if there is one, with one frame.
func (c *Conn) traced(sent bool, plain []byte) {
	if c.trace != nil {
		c.trace(TraceEvent{Time: time.Now(), Sent: sent, Activity: c.activity, Bytes: plain})
	}
}

// tracedPiece is the most of an unsealed DIME record given to the hook at
// once.
const tracedPiece = 64 << 10

// tracedMessage reads an unsealed message through m and gives the hook each
// of its records as it is read. It stands in the stack only when there is a
// hook.
type tracedMessage struct {
	c    *Conn
	m    *dimeMessage
	buf  []byte
	rest []byte // traced bytes not yet handed out
}

func (t *tracedMessage) Read(p []byte) (int, error) {
	if len(t.rest) == 0 {
		if t.buf == nil {
			t.buf = make([]byte, tracedPiece)
		}
		// The first read finds the record, and the rest of it follows.
		n, err := t.m.Read(t.buf)
		if err != nil {
			return 0, err
		}
		more := min(int64(t.m.remain), int64(len(t.buf)-n))
		// What arrived is traced even when the socket then fails. The
		// failure is met again by the next read.
		got, _ := io.ReadFull(t.m, t.buf[n:n+int(more)])
		t.rest = t.buf[:n+got]
		t.c.traced(false, t.rest)
	}
	n := copy(p, t.rest)
	t.rest = t.rest[n:]
	return n, nil
}
