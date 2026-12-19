package pipelinerun

import (
	"bytes"
	"fmt"
	"os"

	"github.com/druarnfield/scoot/internal/ssas"
)

// EnvXMLATrace names the variable that switches the XMLA trace on: the path
// of a file the plaintext of the wire is appended to (spec #123, section
// 13). It is the only way to switch it on; no project file has a key for it.
const EnvXMLATrace = "SCOOT_XMLA_TRACE"

// xmlaTrace is the open trace file of one SSAS connection.
type xmlaTrace struct {
	f *os.File
}

// openXMLATrace opens the file the variable names for appending. It returns
// nil, with no error, when the variable is unset or empty.
func openXMLATrace(path string) (*xmlaTrace, error) {
	if path == "" {
		return nil, nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("cannot open the trace file named by %s: %w", EnvXMLATrace, err)
	}
	return &xmlaTrace{f: f}, nil
}

// event writes one frame as a header line and its bytes, in one write so
// that connections sharing the file do not interleave a frame.
func (t *xmlaTrace) event(ev ssas.TraceEvent) {
	direction := "received"
	if ev.Sent {
		direction = "sent"
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "\n--- %s %s %s %d bytes\n", ev.Time.UTC().Format("2006-01-02T15:04:05.000Z"), direction, ev.Activity, len(ev.Bytes))
	b.Write(ev.Bytes)
	b.WriteByte('\n')
	_, _ = t.f.Write(b.Bytes())
}

func (t *xmlaTrace) close() {
	if t != nil {
		_ = t.f.Close()
	}
}
