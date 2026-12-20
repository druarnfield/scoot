package xmlatest

import "strings"

// Recorder builds fixtures out of a client's trace: the plaintext of each
// statement's reply, which Server.Reply serves back as it is. It is given the
// frames of the statement activity only, so a fixture holds no handshake token.
//
// A fixture that is committed is recorded from Adventure Works and from
// nothing else (spec #123, "Fixtures"; fixtures_test.go in the package above).
type Recorder struct {
	replies []*strings.Builder
	sending bool
}

// Frame takes one frame of the statement activity, as a trace event gives it. A
// frame sent after one received starts the next statement.
func (r *Recorder) Frame(sent bool, plain []byte) {
	if sent {
		r.sending = true
		return
	}
	if r.sending || len(r.replies) == 0 {
		r.sending = false
		r.replies = append(r.replies, &strings.Builder{})
	}
	r.replies[len(r.replies)-1].Write(plain)
}

// Replies returns the reply to each statement, in order.
func (r *Recorder) Replies() []string {
	out := make([]string, len(r.replies))
	for i, reply := range r.replies {
		out[i] = reply.String()
	}
	return out
}
