package ssas_test

import (
	"context"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
)

// scoot runs with asynchronous preemption off (ADR 0009), so a goroutine in
// a loop that calls nothing is never taken off its thread. With one thread
// to run Go on, the row reader in the middle of a long result must still
// give way to what stops it: the cancel, or the timer of the time limit
// (acceptance check 18 of the SSAS spec #123). Not parallel: it sets
// GOMAXPROCS.
func TestTheRowReaderCanBeStoppedWithAsyncPreemptionOff(t *testing.T) {
	if !strings.Contains(os.Getenv("GODEBUG"), "asyncpreemptoff=1") {
		t.Fatalf("the test binary runs with GODEBUG=%q: asynchronous preemption is not off", os.Getenv("GODEBUG"))
	}
	const rows = 1_000_000
	srv := serve(t, manyRows(rows))
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))

	// How long the fake takes to reach the schema block of so long a
	// result. Reading the rows takes several times as long.
	var toSchema time.Duration
	t.Run("by a cancel", func(t *testing.T) {
		conn, sent := open(t, srv), time.Now()
		st, err := conn.Query(context.Background(), statement, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		toSchema = time.Since(sent)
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
		if n := read.Load(); n >= rows {
			t.Errorf("all %d rows were read: the result is too short to be stopped in", n)
		}
	})

	t.Run("by the time limit", func(t *testing.T) {
		// Long enough to reach the rows, and too short to read them all.
		limit := 3 * toSchema
		st, err := open(t, srv).Query(context.Background(), statement, limit)
		if err != nil {
			t.Fatal(err)
		}
		err = startStage(context.Background(), t, st).stopped(t, limit+2*time.Second)
		isTheTimeLimit(t, err, limit)
	})
}
