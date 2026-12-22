package ssas_test

import (
	"context"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// scoot runs with asynchronous preemption off (ADR 0009), so a goroutine in
// a loop that calls nothing is never taken off its thread. With one thread
// to run Go on, the row reader in the middle of a long result must still
// give way to what stops it: the cancel, or the timer of the time limit
// (acceptance check 18 of the SSAS spec #123). Not parallel: it sets
// GOMAXPROCS.
//
// On Windows scoot leaves asynchronous preemption on (the restart of ADR 0009
// is built off Windows only), so the test binary there starts itself again
// with it off and runs the same cases.
func TestTheRowReaderCanBeStoppedWithAsyncPreemptionOff(t *testing.T) {
	if !strings.Contains(os.Getenv("GODEBUG"), "asyncpreemptoff=1") {
		if runtime.GOOS != "windows" {
			t.Fatalf("the test binary runs with GODEBUG=%q: asynchronous preemption is not off", os.Getenv("GODEBUG"))
		}
		withAsyncPreemptionOff(t)
		return
	}
	// A result with no end: however fast the machine, only what stops the
	// reader ends the read.
	srv := xmlatest.Start(t, xmlatest.Options{})
	document := manyRows(1000)
	first := strings.Index(document, "<row>")
	head, rows := document[:first], document[first:strings.LastIndex(document, "</row>")+len("</row>")]
	srv.Stream(statement, func(w io.Writer) error {
		_, err := io.WriteString(w, head)
		for err == nil {
			_, err = io.WriteString(w, rows)
		}
		return err
	})
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))

	t.Run("by a cancel", func(t *testing.T) {
		st, err := open(t, srv).Query(context.Background(), statement, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		var read atomic.Int64
		s := startStage(duck.CountRows(ctx, &read), t, st)
		// Cancelled from this goroutine, which runs only when the reader
		// gives way, once rows are flowing.
		for read.Load() == 0 {
			select {
			case err := <-s.done:
				t.Fatalf("Stage returned before any row was counted: %v", err)
			default:
				time.Sleep(time.Millisecond)
			}
		}
		cancel()
		at := time.Now()
		isTheCancel(t, s.stopped(t, time.Minute))
		if took := time.Since(at); took > 2*time.Second {
			t.Errorf("the reader went on for %s after the cancel", took)
		}
	})

	t.Run("by the time limit", func(t *testing.T) {
		// The rows never end, so the limit falls among them however fast
		// the machine is.
		const limit = 2 * time.Second
		st, err := open(t, srv).Query(context.Background(), statement, limit)
		if err != nil {
			t.Fatal(err)
		}
		var read atomic.Int64
		s := startStage(duck.CountRows(context.Background(), &read), t, st)
		// The rows so far are looked at while the statement runs: one that
		// is stopped takes its rows back out of the count.
		flowing := false
		for !flowing && len(s.done) == 0 {
			flowing = read.Load() > 0
			time.Sleep(time.Millisecond)
		}
		if !flowing {
			t.Error("no row was read before the limit")
		}
		isTheTimeLimit(t, s.stopped(t, limit+2*time.Second), limit)
		if left := read.Load(); left != 0 {
			t.Errorf("the stopped statement left %d rows in the count of rows so far", left)
		}
	})
}

// withAsyncPreemptionOff runs the test again in a new test binary with
// asyncpreemptoff=1 added to GODEBUG, and fails unless each of its cases
// passed there.
func withAsyncPreemptionOff(t *testing.T) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.count=1", "-test.v")
	godebug := "asyncpreemptoff=1"
	for _, kv := range os.Environ() {
		if value, ok := strings.CutPrefix(kv, "GODEBUG="); ok {
			if value != "" {
				godebug = value + "," + godebug
			}
			continue
		}
		cmd.Env = append(cmd.Env, kv)
	}
	cmd.Env = append(cmd.Env, "GODEBUG="+godebug)
	out, err := cmd.CombinedOutput()
	for _, want := range []string{"--- PASS: " + t.Name() + "/by_a_cancel", "--- PASS: " + t.Name() + "/by_the_time_limit"} {
		if err != nil || !strings.Contains(string(out), want) {
			t.Fatalf("with GODEBUG=%s the test did not pass (%v):\n%s", godebug, err, out)
		}
	}
	t.Logf("passed with GODEBUG=%s", godebug)
}
