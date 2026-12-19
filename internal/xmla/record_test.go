package xmla_test

// Recording a fixture through the trace hook, and serving it back.

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// record makes cfg's trace keep the replies to statements in the recorder.
func record(cfg *xmla.Config, rec *xmlatest.Recorder) {
	cfg.Trace = func(ev xmla.TraceEvent) {
		if ev.Activity == xmla.ActivityStatement {
			rec.Frame(ev.Sent, ev.Bytes)
		}
	}
}

func TestAFixtureIsRecordedThroughTheTraceHookAndServedBack(t *testing.T) {
	source := xmlatest.Start(t, xmlatest.Options{FrameBytes: 700, RecordBytes: 512})
	source.Reply("EVALUATE 't'", fixture(t, "tabular-dax-table.xml"))
	source.Reply("EVALUATE ROW()", fixture(t, "tabular-dax-typed-row.xml"))
	var rec xmlatest.Recorder
	cfg := config(source)
	record(&cfg, &rec)
	conn, err := xmla.Open(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	var first [][][]xmla.Value
	for _, statement := range []string{"EVALUATE 't'", "EVALUATE ROW()"} {
		rows, err := conn.Query(context.Background(), statement)
		if err != nil {
			t.Fatalf("Query: %v", err)
		}
		first = append(first, readAll(t, rows))
	}
	_ = conn.Close()

	replies := rec.Replies()
	if want := []string{fixture(t, "tabular-dax-table.xml"), fixture(t, "tabular-dax-typed-row.xml")}; !reflect.DeepEqual(replies, want) {
		t.Fatalf("recorded\n%q\nwant the two statements' replies and nothing else\n%q", replies, want)
	}
	for i, reply := range replies {
		if strings.Contains(reply, "SspiHandshake") {
			t.Errorf("reply %d holds a handshake token", i+1)
		}
		rows := mustQuery(t, reply)
		wantRows(t, readAll(t, rows), first[i])
	}
}
