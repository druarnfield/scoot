package xmla_test

// The trace hook, seen from the caller (spec #123, section 13): what it is
// given, when, and on which goroutine.

import (
	"bytes"
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// tracer keeps a copy of every event: the bytes are the caller's only during
// the call.
type tracer struct{ events []xmla.TraceEvent }

func (tr *tracer) hook(ev xmla.TraceEvent) {
	ev.Bytes = bytes.Clone(ev.Bytes)
	tr.events = append(tr.events, ev)
}

// text joins the bytes of every event of one phase and direction.
func (tr *tracer) text(phase xmla.Phase, sent bool) string {
	var b strings.Builder
	for _, ev := range tr.events {
		if ev.Phase == phase && ev.Sent == sent {
			b.Write(ev.Bytes)
		}
	}
	return b.String()
}

func TestTheTraceHoldsEveryPhaseInBothDirections(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE"}})
	document := fixture(t, "dax-typed-row.xml")
	srv.Reply("EVALUATE t", document)
	var tr tracer
	cfg := named(srv, "FINANCE")
	cfg.Trace = tr.hook
	before := time.Now()

	conn, err := xmla.Open(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	rows, err := conn.Query(context.Background(), "EVALUATE t")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	readAll(t, rows)
	_ = conn.Close()

	type step struct {
		phase xmla.Phase
		sent  bool
	}
	var got []step
	for _, ev := range tr.events {
		got = append(got, step{ev.Phase, ev.Sent})
		if ev.Time.Before(before) || ev.Time.After(time.Now()) {
			t.Errorf("an event is timed %v, outside the test", ev.Time)
		}
		before = ev.Time
	}
	want := []step{
		{xmla.PhaseLookup, true}, {xmla.PhaseLookup, false},
		// Two rounds of the handshake, and the session begun.
		{xmla.PhaseLogin, true}, {xmla.PhaseLogin, false},
		{xmla.PhaseLogin, true}, {xmla.PhaseLogin, false},
		{xmla.PhaseLogin, true}, {xmla.PhaseLogin, false},
		{xmla.PhaseStatement, true}, {xmla.PhaseStatement, false},
		{xmla.PhaseClose, true}, {xmla.PhaseClose, false},
	}
	if !slices.Equal(got, want) {
		t.Errorf("events:\n got %v\nwant %v", got, want)
	}

	// Nothing is redacted.
	if got := tr.text(xmla.PhaseStatement, false); got != document {
		t.Errorf("the statement's reply is traced as\n%s\nwant it as the server wrote it", got)
	}
	for _, tc := range []struct {
		phase xmla.Phase
		sent  bool
		holds string
	}{
		{xmla.PhaseLookup, true, "FINANCE"},
		{xmla.PhaseLookup, false, "INSTANCE_PORT_NUMBER"},
		{xmla.PhaseLogin, true, "<SspiHandshake>TlRMTVNTUA"}, // "NTLMSSP" in base64
		{xmla.PhaseLogin, false, "<SspiHandshake>TlRMTVNTUA"},
		{xmla.PhaseLogin, true, "<BeginSession "},
		{xmla.PhaseStatement, true, "<Statement>EVALUATE t</Statement>"},
		{xmla.PhaseClose, true, "<EndSession "},
	} {
		if got := tr.text(tc.phase, tc.sent); !strings.Contains(got, tc.holds) {
			t.Errorf("phase %v, sent %v, lacks %q:\n%s", tc.phase, tc.sent, tc.holds, got)
		}
	}
	for _, ev := range tr.events {
		if bytes.Contains(ev.Bytes, []byte(cfg.Password)) {
			t.Errorf("the password is in the trace: %s", ev.Bytes)
		}
	}
}

func TestEachSealedFrameIsOneTraceEvent(t *testing.T) {
	document := fixture(t, "dax-table.xml")
	// The frames span the DIME records; the events follow the frames.
	srv := xmlatest.Start(t, xmlatest.Options{FrameBytes: 100, RecordBytes: 33})
	long := "EVALUATE t -- " + strings.Repeat("x", 7000)
	srv.Reply(long, document)
	var tr tracer
	cfg := config(srv)
	cfg.Trace = tr.hook
	conn, err := xmla.Open(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = conn.Close() }()
	tr.events = nil

	rows, err := conn.Query(context.Background(), long)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	readAll(t, rows)

	var sent, received []int
	for _, ev := range tr.events {
		if ev.Sent {
			sent = append(sent, len(ev.Bytes))
		} else {
			received = append(received, len(ev.Bytes))
		}
	}
	if len(sent) != 3 || sent[0] != 2888 || sent[1] != 2888 {
		t.Errorf("the request of three frames is traced in pieces of %v bytes", sent)
	}
	var want []int
	for n := len(document); n > 0; n -= 100 {
		want = append(want, min(n, 100))
	}
	if !reflect.DeepEqual(received, want) {
		t.Errorf("the reply is traced in pieces of %v bytes, want %v", received, want)
	}
	if got := tr.text(xmla.PhaseStatement, true); !strings.Contains(got, long) {
		t.Error("the pieces of the request do not join up to the statement")
	}
}

// A message that is not sealed has no frames: the events follow its DIME
// records.
func TestEachRecordOfAnUnsealedMessageIsOneTraceEvent(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{RecordBytes: 50, Browser: &xmlatest.Browser{Instance: "FINANCE"}})
	var tr tracer
	cfg := named(srv, "FINANCE")
	cfg.Trace = tr.hook
	conn, err := xmla.Open(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	_ = conn.Close()

	var sizes []int
	for _, ev := range tr.events {
		if ev.Phase == xmla.PhaseLookup && !ev.Sent {
			sizes = append(sizes, len(ev.Bytes))
		}
	}
	if len(sizes) < 3 {
		t.Fatalf("the Browser's reply is traced in pieces of %v bytes, want many", sizes)
	}
	for _, n := range sizes[:len(sizes)-1] {
		if n != 50 {
			t.Errorf("the Browser's reply is traced in pieces of %v bytes, want 50 each but the last", sizes)
			break
		}
	}
}

func TestTracingALargeResultBuffersNothing(t *testing.T) {
	const n = 20_000
	document := bigRowset(n)
	srv := xmlatest.Start(t, xmlatest.Options{FrameBytes: 7268, RecordBytes: 7288})
	srv.Reply("EVALUATE t", document)
	traced := 0
	cfg := config(srv)
	cfg.Trace = func(ev xmla.TraceEvent) {
		if len(ev.Bytes) > 7268 {
			t.Errorf("an event holds %d bytes, more than one frame", len(ev.Bytes))
		}
		if ev.Phase == xmla.PhaseStatement && !ev.Sent {
			traced += len(ev.Bytes)
		}
	}
	conn, err := xmla.Open(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = conn.Close() }()

	rows, err := conn.Query(context.Background(), "EVALUATE t")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if traced == 0 || traced > 2*7268 {
		t.Errorf("%d of %d bytes were traced when the columns were known, want a frame or two", traced, len(document))
	}
	checkBigRowset(t, rows, n)
	if traced != len(document) {
		t.Errorf("%d bytes were traced in all, want %d", traced, len(document))
	}
}

// A panic unwinds the goroutine it happens on and no other, so one that the
// caller can recover shows the hook ran on the caller's goroutine. It also
// shows the client does not catch it.
func TestTheTraceHookRunsOnTheReadingAndWritingGoroutine(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{FrameBytes: 7268})
	srv.Reply("EVALUATE t", bigRowset(5_000))
	armed := func(xmla.TraceEvent) bool { return false }
	cfg := config(srv)
	cfg.Trace = func(ev xmla.TraceEvent) {
		if armed(ev) {
			panic("from the hook")
		}
	}
	recovered := func(f func()) (r any) {
		defer func() { r = recover() }()
		f()
		return nil
	}

	conn := func() *xmla.Conn {
		c, err := xmla.Open(context.Background(), cfg)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
	c := conn()
	armed = func(ev xmla.TraceEvent) bool { return ev.Phase == xmla.PhaseStatement && ev.Sent }
	if recovered(func() { _, _ = c.Query(context.Background(), "EVALUATE t") }) == nil {
		t.Error("a panic in the hook for a sent frame did not reach the caller of Query")
	}

	armed = func(xmla.TraceEvent) bool { return false }
	c = conn()
	rows, err := c.Query(context.Background(), "EVALUATE t")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	armed = func(ev xmla.TraceEvent) bool { return ev.Phase == xmla.PhaseStatement && !ev.Sent }
	if recovered(func() {
		for rows.Next() {
		}
	}) == nil {
		t.Error("a panic in the hook for a received frame did not reach the caller of Next")
	}
	armed = func(xmla.TraceEvent) bool { return false }
}

func TestASlowTraceHookCountsAgainstTheTimeLimit(t *testing.T) {
	xmla.SetOpenLimit(t, 100*time.Millisecond)
	srv := xmlatest.Start(t, xmlatest.Options{})
	cfg := config(srv)
	cfg.Trace = func(xmla.TraceEvent) { time.Sleep(60 * time.Millisecond) }

	conn, err := xmla.Open(context.Background(), cfg)
	if err == nil {
		_ = conn.Close()
		t.Fatal("Open succeeded past its limit")
	}
	wantKind(t, err, xmla.Connection)
}
