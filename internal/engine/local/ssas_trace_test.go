package local_test

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// openOn counts this process's open files that are the file named.
func openOn(t *testing.T, file string) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skipf("open files cannot be listed here: %v", err)
	}
	n := 0
	for _, e := range entries {
		if target, err := os.Readlink(filepath.Join("/proc/self/fd", e.Name())); err == nil && target == file {
			n++
		}
	}
	return n
}

// Plan writes the trace as a run does, for every pipeline of the source,
// and leaves the file closed: a source is connected to again for each of its
// pipelines, and each connection's hold on the file ends with it.
func TestPlanWritesTheXMLATraceAndClosesTheFile(t *testing.T) {
	// Not parallel: the collector closes a file nothing refers to, and
	// would hide one plan forgot. It is off while plan runs.
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	c := newCube(t, "strategy: full\n")
	c.pipeline(t, "months", "EVALUATE Months", "strategy: full\n")
	c.pipeline(t, "years", "EVALUATE Years", "strategy: full\n")
	fields := []xmlatest.Field{{Name: "Sales[Id]", Type: "xsd:long"}}
	for _, statement := range []string{cubeStatement, "EVALUATE Months", "EVALUATE Years"} {
		c.srv.Reply(statement, cubeRowset(fields, []string{"1"}))
	}
	file := filepath.Join(t.TempDir(), "wire.trace")
	c.vars["SCOOT_XMLA_TRACE"] = file

	if result := c.plan(t); result.Summary.WouldRun != 3 {
		t.Fatalf("summary = %+v, want 3 pipelines that would run", result.Summary)
	}
	wire, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("no trace file: %v", err)
	}
	for _, want := range []string{cubeStatement, "EVALUATE Months", "EVALUATE Years"} {
		if !strings.Contains(string(wire), want) {
			t.Errorf("the trace lacks %q", want)
		}
	}
	if strings.Contains(string(wire), xmlatest.Password) {
		t.Error("the trace holds the password")
	}
	if n := openOn(t, file); n != 0 {
		t.Errorf("plan left the trace file open %d times", n)
	}
}

// Doctor writes the trace too: its fixed statement and the reply.
func TestDoctorWritesTheXMLATrace(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	c.serveFixed()
	file := filepath.Join(t.TempDir(), "wire.trace")
	c.vars["SCOOT_XMLA_TRACE"] = file

	if check := c.connects(t); !check.OK {
		t.Fatalf("source_connects: %+v", check)
	}
	wire, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("no trace file: %v", err)
	}
	if !strings.Contains(string(wire), `EVALUATE ROW("ok", 1)`) && !strings.Contains(string(wire), `EVALUATE ROW(&#34;ok&#34;, 1)`) {
		t.Errorf("the trace lacks doctor's statement:\n%s", wire)
	}
	if strings.Contains(string(wire), xmlatest.Password) {
		t.Error("the trace holds the password")
	}
	if n := openOn(t, file); n != 0 {
		t.Errorf("doctor left the trace file open %d times", n)
	}
}

// Every connection of a chunked extract is traced, not the first alone: each
// chunk's statement is in the file, and as many sessions begin there as the
// server saw.
func TestEveryConnectionOfAChunkedExtractIsTraced(t *testing.T) {
	t.Parallel()
	c := newChunkedCube(t, "1, 2, 3, 4", "strategy: full\n")
	c.source(t, "chunk_connections: 4\n")
	months := []string{"1", "2", "3", "4"}
	for _, month := range months {
		// Slow enough that the chunks are in flight together.
		c.srv.ReplyAfter(monthOf(month), manyMonths(month, 10), 300*time.Millisecond)
	}
	file := filepath.Join(t.TempDir(), "wire.trace")
	c.vars["SCOOT_XMLA_TRACE"] = file

	result, err := c.run(t)
	everySucceeded(t, result, err)
	wire, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("no trace file: %v", err)
	}
	for _, month := range months {
		if !strings.Contains(string(wire), "Sales[Month] = "+month+")") {
			t.Errorf("the trace lacks the statement of chunk %s", month)
		}
	}
	stats := c.srv.Stats()
	if stats.Connections < 2 {
		t.Fatalf("the server saw %d connections: the chunks did not run on connections of their own", stats.Connections)
	}
	if begun := strings.Count(string(wire), "<BeginSession"); begun != stats.SessionsBegun {
		t.Errorf("the trace holds %d sessions begun, and the server saw %d", begun, stats.SessionsBegun)
	}
}
