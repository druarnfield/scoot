package xmla_test

// Compression on the wire seam (spec #581, sections 3 and 4): what the client
// asks for on each record, and that each reply is read as what its TYPE says.
// The fake compresses as SSAS 2022 was seen to: when the request asks, and
// never the first reply of a connection.

import (
	"context"
	"fmt"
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

// connReply is one reply as a connection received it.
type connReply struct {
	activity xmla.Activity
	kind     string // its TYPE
}

// notAsSSASAnswers says what is wrong with the replies of one connection
// that opened, asked one statement and closed, or "" when they came as SSAS
// 2022 sends them in both modes (runs 53224764535 and 53242046646): the
// login's first plain, and then four compressed ones, the login's second,
// the session's beginning, which the login's activity takes in, the
// statement's and the session's end.
func notAsSSASAnswers(replies []connReply) string {
	const plain, compressed = "text/xml", "application/xml+xpress"
	activities := []xmla.Activity{xmla.ActivityLogin, xmla.ActivityLogin, xmla.ActivityLogin, xmla.ActivityStatement, xmla.ActivityClose}
	if len(replies) != len(activities) {
		return fmt.Sprintf("%d replies, want %d", len(replies), len(activities))
	}
	for i, r := range replies {
		want := compressed
		if i == 0 {
			want = plain
		}
		if r.activity != activities[i] {
			return fmt.Sprintf("reply %d is of the activity %v, want %v", i+1, r.activity, activities[i])
		}
		if r.kind != want {
			return fmt.Sprintf("reply %d came as %q, want %q", i+1, r.kind, want)
		}
	}
	return ""
}

// The live case below is only as strict as its check: a server that sent
// the login's second reply plain must not pass it.
func TestTheCheckOfALiveConnectionsRepliesRefusesAPlainOneAfterTheFirst(t *testing.T) {
	const plain, compressed = "text/xml", "application/xml+xpress"
	asSSAS := []connReply{
		{xmla.ActivityLogin, plain}, {xmla.ActivityLogin, compressed}, {xmla.ActivityLogin, compressed},
		{xmla.ActivityStatement, compressed}, {xmla.ActivityClose, compressed},
	}
	if why := notAsSSASAnswers(asSSAS); why != "" {
		t.Errorf("what SSAS 2022 sends is refused: %s", why)
	}
	for i := 1; i < len(asSSAS); i++ {
		replies := append([]connReply(nil), asSSAS...)
		replies[i].kind = plain
		if notAsSSASAnswers(replies) == "" {
			t.Errorf("reply %d of %d came plain and the check passed", i+1, len(replies))
		}
	}
	if notAsSSASAnswers(asSSAS[1:]) == "" {
		t.Error("a first reply that came compressed passed the check")
	}
	if notAsSSASAnswers(append([]connReply{{xmla.ActivityLogin, plain}}, asSSAS...)) == "" {
		t.Error("a login of four replies passed the check")
	}
}

// Spec #581, section 3, as SSAS 2022 answers, in both modes: with
// compression asked for on every record, the first reply of a connection is
// still plain, and every reply after it is compressed: the login's second,
// the session's beginning, the statement's and the session's end. The fake
// answers the same way.
func TestSharedEveryReplyButTheConnectionsFirstComesCompressed(t *testing.T) {
	shared(t, func(t *testing.T, at target) {
		// By connection: a reply of another connection's is not this one's.
		seen := map[*xmla.Conn][]connReply{}
		xmla.SeeReplies(t, func(c *xmla.Conn, activity xmla.Activity, contentType string) {
			seen[c] = append(seen[c], connReply{activity, contentType})
		})
		conn, err := xmla.Open(context.Background(), at.cfg)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		wantAnswers(t, at, conn)
		if err := conn.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}

		replies := seen[conn]
		t.Logf("%d connections answered; this one's replies: %v", len(seen), replies)
		if why := notAsSSASAnswers(replies); why != "" {
			t.Errorf("the connection's replies came as %v: %s", replies, why)
		}
	})
}
