//go:build scoot_readsplit

package xmla_test

// What a build with the tag scoot_readsplit tells of a read: the reply as it
// arrived below the decode stage, and the part of the read the reading
// goroutine is in. Run with go test -tags scoot_readsplit.

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

func splitRows(n int) string {
	fields := []xmlatest.Field{{Name: "[Customer].[Name]", Type: "xsd:string"}, {Name: "[Measures].[Amount]", Type: "xsd:double"}}
	rows := make([]string, n)
	for i := range rows {
		name, amount := xmlatest.ElementName(fields[0].Name), xmlatest.ElementName(fields[1].Name)
		rows[i] = fmt.Sprintf("<%s>customer %d</%s><%s>%d.5</%s>", name, i, name, amount, i, amount)
	}
	return xmlatest.Rowset(fields, rows...)
}

func splitOpen(t *testing.T, srv *xmlatest.Server) *xmla.Conn {
	t.Helper()
	conn, err := xmla.Open(context.Background(), xmla.Config{
		Host: srv.Host(), Port: srv.Port(), Database: "bench",
		User: xmlatest.User, Domain: xmlatest.Domain, Password: xmlatest.Password,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// The frames of the statement's reply, joined, are the compression blocks the
// server sent: they decompress to the document it was given.
func TestABuildThatMeasuresHearsTheReplyBelowItsDecodeStage(t *testing.T) {
	document := splitRows(5000)
	srv := xmlatest.Start(t, xmlatest.Options{FrameBytes: 7268, RecordBytes: 7288})
	srv.Reply("SELECT it", document)

	type message struct {
		activity xmla.Activity
		kind     string
		records  []uint32
		frames   bytes.Buffer
		sealed   int
	}
	var heard []*message
	xmla.Below = func(e xmla.BelowEvent) {
		switch {
		case e.Kind == xmla.BelowRecord && e.Begins:
			heard = append(heard, &message{records: []uint32{e.Record}})
		case e.Kind == xmla.BelowRecord:
			m := heard[len(heard)-1]
			m.records = append(m.records, e.Record)
		case e.Kind == xmla.BelowMessage:
			heard[len(heard)-1].activity, heard[len(heard)-1].kind = e.Activity, e.Type
		case e.Kind == xmla.BelowFrame:
			m := heard[len(heard)-1]
			m.frames.Write(e.Frame)
			m.sealed += 4 + len(e.Frame) + e.Token
		}
	}
	t.Cleanup(func() { xmla.Below = nil })

	conn := splitOpen(t, srv)
	rows, err := conn.Query(context.Background(), "SELECT it")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for rows.Next() {
		n++
	}
	if rows.Err() != nil || n != 5000 {
		t.Fatalf("read %d rows, %v", n, rows.Err())
	}

	var replies []*message
	for _, m := range heard {
		if m.activity == xmla.ActivityStatement {
			replies = append(replies, m)
		}
	}
	if len(replies) != 1 {
		t.Fatalf("%d messages of the statement were heard, want 1", len(replies))
	}
	reply := replies[0]
	if reply.kind != xmlatest.ContentTypeCompressed {
		t.Errorf("the reply's type is %q", reply.kind)
	}
	plain, err := xmla.Decompress(reply.frames.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(plain), document) {
		t.Errorf("the frames heard decompress to %d bytes that do not hold the document of %d", len(plain), len(document))
	}
	total := 0
	for _, r := range reply.records {
		total += int(r)
	}
	if len(reply.records) < 2 || total != reply.sealed {
		t.Errorf("%d records of %d bytes were heard, and frames that are %d bytes sealed", len(reply.records), total, reply.sealed)
	}
}

// The part is the innermost one entered, and what was there before is there
// again afterwards. While the server is silent the read waits on the wire.
func TestABuildThatMeasuresSaysWhichPartOfTheReadItIsIn(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.ReplyAfter("SELECT it", splitRows(10), 300*time.Millisecond)
	conn := splitOpen(t, srv)
	xmla.At.Store(uint32(xmla.PartCaller))

	var waiting atomic.Bool
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
			}
			if xmla.Part(xmla.At.Load()) == xmla.PartWire {
				waiting.Store(true)
			}
			time.Sleep(time.Millisecond)
		}
	}()
	rows, err := conn.Query(context.Background(), "SELECT it")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
	}
	close(stop)
	<-done
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	if !waiting.Load() {
		t.Error("the read was never seen waiting on the wire, through 300 ms of silence")
	}
	if got := xmla.Part(xmla.At.Load()); got != xmla.PartCaller {
		t.Errorf("after the read the part is %d, want the caller's own, %d", got, xmla.PartCaller)
	}
}

// heardReply keeps the statement's reply as Below gives it.
type heardReply struct {
	xmlatest.Recorded
	statement bool
	first     uint32 // the first record of the message that is arriving
	messages  int
}

func (r *heardReply) hear(e xmla.BelowEvent) {
	switch {
	case e.Kind == xmla.BelowRecord && e.Begins:
		// Which message it begins is said next.
		r.statement, r.first = false, e.Record
	case e.Kind == xmla.BelowMessage:
		if r.statement = e.Activity == xmla.ActivityStatement; r.statement {
			r.messages++
			r.Type, r.Records = e.Type, append(r.Records, r.first)
		}
	case !r.statement:
	case e.Kind == xmla.BelowRecord:
		r.Records = append(r.Records, e.Record)
	case e.Kind == xmla.BelowFrame:
		r.Frames = append(r.Frames, bytes.Clone(e.Frame))
	}
}

// A reply recorded from one server and played back by another reaches the
// client as the same frames in the same records, and reads as the same rows.
func TestARecordedReplyIsPlayedBackAsItWasHeard(t *testing.T) {
	first := xmlatest.Start(t, xmlatest.Options{FrameBytes: 7268, RecordBytes: 9000})
	first.Reply("SELECT it", splitRows(5000))
	t.Cleanup(func() { xmla.Below = nil })

	read := func(srv *xmlatest.Server) *heardReply {
		t.Helper()
		heard := &heardReply{}
		xmla.Below = heard.hear
		conn := splitOpen(t, srv)
		rows, err := conn.Query(context.Background(), "SELECT it")
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for rows.Next() {
			n++
		}
		if rows.Err() != nil || n != 5000 {
			t.Fatalf("read %d rows, %v", n, rows.Err())
		}
		if heard.messages != 1 {
			t.Fatalf("%d replies were heard", heard.messages)
		}
		return heard
	}
	was := read(first)

	// Through a file, as the floor keeps it.
	var file bytes.Buffer
	w, err := xmlatest.NewRecordedWriter(&file, was.Type)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range was.Records {
		_ = w.Record(n)
	}
	for _, f := range was.Frames {
		_ = w.Frame(f)
	}
	kept, err := xmlatest.ReadRecorded(&file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := xmlatest.ReadRecorded(strings.NewReader("<xml/> and not a recording")); err == nil {
		t.Error("a file that is no recording was read as one")
	}

	second, err := xmlatest.Serve(xmlatest.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(second.Close)
	if err := second.PlayBack("SELECT it", kept); err != nil {
		t.Fatal(err)
	}
	again := read(second)
	if len(again.Frames) != len(was.Frames) || len(was.Frames) < 3 || len(was.Records) < 3 {
		t.Fatalf("%d frames were played back, of %d", len(again.Frames), len(was.Frames))
	}
	for i := range was.Frames {
		if !bytes.Equal(again.Frames[i], was.Frames[i]) {
			t.Fatalf("frame %d was played back as other bytes", i+1)
		}
	}
	if fmt.Sprint(again.Records) != fmt.Sprint(was.Records) || again.Type != was.Type {
		t.Errorf("played back as %s in records of %v, recorded as %s in %v", again.Type, again.Records[:3], was.Type, was.Records[:3])
	}

	short := was.Recorded
	short.Records = short.Records[:len(short.Records)-1]
	if err := second.PlayBack("SELECT it", &short); err == nil {
		t.Error("a recording whose records hold less than its frames was taken")
	}
}
