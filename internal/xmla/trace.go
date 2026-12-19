package xmla

// The trace: the plaintext of the wire, handed to the caller a frame at a
// time (spec #123, section 13).

import (
	"fmt"
	"io"
	"time"
)

// Phase says what the connection was doing when a frame was sent or received.
type Phase int

const (
	// PhaseLookup: the instance lookup, on its own socket.
	PhaseLookup Phase = iota + 1
	// PhaseLogin: the rest of Open, from the first Authenticate to the reply
	// that begins the session. It holds the handshake tokens.
	PhaseLogin
	// PhaseStatement: one statement and its response.
	PhaseStatement
	// PhaseClose: the end of the session.
	PhaseClose
)

func (p Phase) String() string {
	switch p {
	case PhaseLookup:
		return "lookup"
	case PhaseLogin:
		return "login"
	case PhaseStatement:
		return "statement"
	case PhaseClose:
		return "close"
	}
	return fmt.Sprintf("Phase(%d)", int(p))
}

// TraceEvent is one frame the client sent or received, above the seal. A
// message that is not sealed, in the lookup and during the handshake, has no
// frames: each of its DIME records is an event in their place, in pieces of at
// most 64 KiB.
//
// Nothing is redacted: the bytes hold the statement, the column names and
// every cell, and during the login the handshake tokens. The password is
// never on the wire.
type TraceEvent struct {
	Time  time.Time
	Sent  bool // false: received
	Phase Phase
	// Bytes is the plaintext. It is valid only during the call, and must not
	// be changed.
	Bytes []byte
}

// traced calls the hook, if there is one, with one frame.
func (c *Conn) traced(sent bool, plain []byte) {
	if c.trace != nil {
		c.trace(TraceEvent{Time: time.Now(), Sent: sent, Phase: c.phase, Bytes: plain})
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
