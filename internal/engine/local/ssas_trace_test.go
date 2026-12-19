package local_test

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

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
