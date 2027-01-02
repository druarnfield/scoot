package xmla_test

// Compression on the wire seam (spec #581, sections 3 and 4): what the client
// asks for on each record, and that each reply is read as what its TYPE says.
// The fake compresses as SSAS 2022 was seen to: when the request asks, and
// never the first reply of a connection.

import (
	"context"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// The OPTIONS bits of [MS-SSAS] 2.1.1.
const (
	optNegotiated     = 0x01
	optRequestBinary  = 0x02
	optRequestXpress  = 0x04
	optResponseBinary = 0x08
	optResponseXpress = 0x10
)

// session opens a connection, reads one statement's rows and closes it.
func session(t *testing.T, srv *xmlatest.Server) [][]xmla.Value {
	t.Helper()
	srv.Reply("EVALUATE 't'", fixture(t, "tabular-dax-table.xml"))
	conn, err := xmla.Open(context.Background(), config(srv))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	rows, err := conn.Query(context.Background(), "EVALUATE 't'")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	read := readAll(t, rows)
	if err := conn.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return read
}

func TestCompressionIsAskedForOnEveryRecordFromTheFirstAndNeverSent(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})

	session(t, srv)

	requests := srv.Requests()
	// Two of the login, the session's beginning, the statement, the
	// session's end.
	if len(requests) != 5 {
		t.Fatalf("the server read %d messages, want 5", len(requests))
	}
	for i, r := range requests {
		if r.Options&optResponseXpress == 0 {
			t.Errorf("message %d does not ask for a compressed reply: OPTIONS %#02x", i+1, r.Options)
		}
		if r.Options&optResponseBinary != 0 {
			t.Errorf("message %d asks for binary XML: OPTIONS %#02x", i+1, r.Options)
		}
		if r.Options&(optRequestBinary|optRequestXpress) != 0 || r.Type != "text/xml" {
			t.Errorf("message %d is not sent as plain text XML: OPTIONS %#02x, TYPE %q", i+1, r.Options, r.Type)
		}
		if negotiated := r.Options&optNegotiated != 0; negotiated != (i > 0) {
			t.Errorf("message %d: the NEGO bit is %v", i+1, negotiated)
		}
	}
}

func TestEveryReplyButTheFirstComesCompressedAndIsRead(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})

	got := session(t, srv)

	wantRows(t, got, readAll(t, mustQuery(t, fixture(t, "tabular-dax-table.xml"))))
	if s := srv.Stats(); s.Replies != 5 || s.CompressedReplies != 4 {
		t.Errorf("the server sent %d replies, %d of them compressed; want 5 and 4", s.Replies, s.CompressedReplies)
	}
}

// Spec #581, section 3: a server with compression switched off answers
// without it, and the reply is read as what its TYPE says.
func TestAServerWithCompressionSwitchedOffIsRead(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{NoCompression: true})

	got := session(t, srv)

	wantRows(t, got, readAll(t, mustQuery(t, fixture(t, "tabular-dax-table.xml"))))
	if s := srv.Stats(); s.Replies != 5 || s.CompressedReplies != 0 {
		t.Errorf("the server sent %d replies, %d of them compressed; want 5 and none", s.Replies, s.CompressedReplies)
	}
}

// Blocks line up with nothing below them: a reply of many small blocks is
// read through frames, records and writes that each cut it elsewhere.
func TestACompressedReplyIsReadThroughEverySplit(t *testing.T) {
	want := readAll(t, mustQuery(t, fixture(t, "tabular-dax-table.xml")))
	for _, blockBytes := range []int{1, 7, 100, 1000} {
		srv := xmlatest.Start(t, xmlatest.Options{BlockBytes: blockBytes, FrameBytes: 37, RecordBytes: 50, WriteBytes: 7})
		wantRows(t, session(t, srv), want)
		if s := srv.Stats(); s.CompressedReplies != 4 {
			t.Errorf("blocks of %d bytes: %d replies were compressed, want 4", blockBytes, s.CompressedReplies)
		}
	}
}

// A streamed reply is compressed as it is written, in blocks of the size
// SSAS sends.
func TestAStreamedReplyComesCompressed(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	w := xmlatest.WideMixed
	const n = 5000
	srv.Stream(w.Statement, w.Document(1, n).Write)
	conn := open(t, srv)
	rows, err := conn.Query(context.Background(), w.Statement)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	skipRows(t, rows, n)
	if rows.Next() || rows.Err() != nil {
		t.Fatalf("after %d rows: another row, or %v", n, rows.Err())
	}
	if s := srv.Stats(); s.CompressedReplies != 3 {
		t.Errorf("%d replies were compressed, want 3: the login's second, the session's and the statement's", s.CompressedReplies)
	}
}

// A compressed reply that cannot be decompressed is the server's bytes being
// wrong, and names the block.
func TestACompressedReplyThatDoesNotDecompressIsAResponseError(t *testing.T) {
	// The text of a reply under the TYPE of a compressed one.
	srv := xmlatest.Start(t, xmlatest.Options{ContentType: "application/xml+xpress"})

	_, err := xmla.Open(context.Background(), config(srv))
	if err == nil {
		t.Fatal("Open read text as compression blocks")
	}
	wantKind(t, err, xmla.Response)
	if !strings.Contains(err.Error(), "compression block 1") {
		t.Errorf("the error does not name the block: %v", err)
	}
}

// The trace is the plaintext of the wire: of a compressed reply, what it
// decompresses to.
func TestTheTraceOfACompressedReplyIsItsPlaintext(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{BlockBytes: 500})
	srv.Reply("EVALUATE 't'", fixture(t, "tabular-dax-table.xml"))
	cfg := config(srv)
	var received = map[xmla.Activity]*strings.Builder{}
	cfg.Trace = func(ev xmla.TraceEvent) {
		if ev.Sent {
			return
		}
		if received[ev.Activity] == nil {
			received[ev.Activity] = &strings.Builder{}
		}
		received[ev.Activity].Write(ev.Bytes)
	}
	conn, err := xmla.Open(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	rows, err := conn.Query(context.Background(), "EVALUATE 't'")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	readAll(t, rows)
	_ = conn.Close()

	if got := received[xmla.ActivityStatement].String(); got != fixture(t, "tabular-dax-table.xml") {
		t.Errorf("the statement's reply was traced as %q", got)
	}
	// The login's second reply is compressed and not sealed.
	if got := received[xmla.ActivityLogin].String(); strings.Count(got, "</soap:Envelope>") != 3 {
		t.Errorf("the login's three replies were traced as %q", got)
	}
	if got := received[xmla.ActivityClose].String(); !strings.HasSuffix(got, "</soap:Envelope>") {
		t.Errorf("the close's reply was traced as %q", got)
	}
}

// Spec #581, section 3, as SSAS 2022 answers: with compression asked for on
// every record, the first reply of a connection is still plain, and every
// reply after the login is compressed: the session's beginning, the
// statement's and the session's end. The fake answers the same way.
//
// What the login's later replies come as is logged and held to nothing: on
// the first run against a Multidimensional server one more plain reply was
// seen before the compressed ones, and the client reads either.
func TestSharedEveryReplyAfterTheLoginComesCompressed(t *testing.T) {
	shared(t, func(t *testing.T, at target) {
		type reply struct {
			activity xmla.Activity
			kind     string
		}
		// By connection: a reply of another connection's is not this one's.
		seen := map[*xmla.Conn][]reply{}
		xmla.SeeReplies(t, func(c *xmla.Conn, activity xmla.Activity, contentType string) {
			seen[c] = append(seen[c], reply{activity, contentType})
		})
		conn, err := xmla.Open(context.Background(), at.cfg)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		wantAnswers(t, at, conn)
		if err := conn.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}

		const plain, compressed = "text/xml", "application/xml+xpress"
		replies := seen[conn]
		t.Logf("%d connections answered; this one's replies: %v", len(seen), replies)
		if len(replies) < 5 || replies[0].kind != plain {
			t.Fatalf("the connection's replies came as %v, want a plain one first and at least four more", replies)
		}
		// The last three: the session's beginning, which the login's
		// activity takes in, the statement and the session's end.
		after := replies[len(replies)-3:]
		if after[0].activity != xmla.ActivityLogin || after[1].activity != xmla.ActivityStatement || after[2].activity != xmla.ActivityClose {
			t.Fatalf("the last three replies are %v, want the session's beginning, the statement's and the session's end", after)
		}
		for _, r := range after {
			if r.kind != compressed {
				t.Errorf("a reply after the login came as %q, want %q: %v", r.kind, compressed, replies)
			}
		}
	})
}
