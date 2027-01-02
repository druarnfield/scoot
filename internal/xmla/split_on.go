//go:build scoot_readsplit

package xmla

// This file is compiled only under the build tag scoot_readsplit: the
// build of the SSAS read floor that says where a read's time goes and
// records a reply to play it back (internal/tools/ssasfloor/read). No
// release is built with it.

import "sync/atomic"

// At is the part the reading goroutine is in: a Part. A program that
// measures reads it from another goroutine, many times a second, and counts
// what it finds. One statement is read at a time.
var At atomic.Uint32

// enter marks the part and returns the one it takes the place of, for leave.
func enter(p Part) Part { return Part(At.Swap(uint32(p))) }

func leave(was Part) { At.Store(uint32(was)) }

// The kinds of BelowEvent.
const (
	// BelowRecord: a DIME record begins. Begins says it is a message's first.
	BelowRecord = iota
	// BelowMessage: the message the last first record began is of this
	// activity and this TYPE.
	BelowMessage
	// BelowFrame: one sealed frame of that message, unsealed.
	BelowFrame
)

// BelowEvent is one thing heard of a message below its decode stage.
type BelowEvent struct {
	Kind int
	// Of a record: whether it begins a message, and the bytes of its data.
	Begins bool
	Record uint32
	// Of a message.
	Activity Activity
	Type     string
	// Of a frame: its plaintext, which for a compressed message is
	// compression blocks as the server wrote them, and the bytes of its
	// token. The plaintext is valid only during the call.
	Frame []byte
	Token int
}

// Below, when set, is given every message as it arrives below its decode
// stage. It runs on the goroutine that reads.
var Below func(BelowEvent)

func heardRecord(first bool, m *dimeMessage) {
	if Below != nil {
		Below(BelowEvent{Kind: BelowRecord, Begins: first, Record: m.remain})
	}
}

func heardMessage(c *Conn, m *dimeMessage) {
	if Below != nil {
		Below(BelowEvent{Kind: BelowMessage, Activity: c.activity, Type: m.Type})
	}
}

func heardFrame(plain []byte, token int) {
	if Below != nil {
		Below(BelowEvent{Kind: BelowFrame, Frame: plain, Token: token})
	}
}
