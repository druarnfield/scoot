package xmla_test

// The two forms a reply comes in. The plain one is kept for good: it is what
// a server with compression switched off sends (spec #581, section 3), and
// the fake compresses unless it is told not to, so a test reads it only when
// it asks.

import (
	"testing"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

var forms = map[string]xmlatest.Options{
	"compressed": {},
	"plain":      {NoCompression: true},
}

// wantReplyForm fails the test unless the statements' replies the fake sent were
// of the form the test was named for.
func wantReplyForm(t *testing.T, srv *xmlatest.Server, form string) {
	t.Helper()
	s := srv.Stats()
	// All but the connection's first reply are compressed, or none is.
	want := s.Replies - s.Connections
	if form == "plain" {
		want = 0
	}
	if s.Replies == 0 || s.CompressedReplies != want {
		t.Errorf("the server sent %d replies on %d connections, %d of them compressed; the %s form is %d", s.Replies, s.Connections, s.CompressedReplies, form, want)
	}
}
