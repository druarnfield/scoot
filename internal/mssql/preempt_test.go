package mssql_test

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	mssqldb "github.com/microsoft/go-mssqldb"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// longValue decodes one long nvarchar(max) value in one call of the sink,
// with one thread to run Go on, and measures the longest that another
// goroutine, which asks to run every millisecond, was kept waiting meanwhile.
type longValue struct {
	dec    *mssql.Decoder
	value  []byte
	took   time.Duration
	waited time.Duration
}

func (r *longValue) Read(b *tablefunc.Batch) (bool, error) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	r.dec.Into(b)
	began := time.Now()
	var last, longest atomic.Int64 // nanoseconds since began
	var stop atomic.Bool
	defer stop.Store(true)
	ran := func() {
		now := int64(time.Since(began))
		longest.Store(max(longest.Load(), now-last.Swap(now)))
	}
	go func() {
		for !stop.Load() {
			ran()
			time.Sleep(time.Millisecond)
		}
	}()
	err := r.dec.RawValue(0, r.value, false)
	stop.Store(true)
	ran()
	r.took, r.waited = time.Since(began), time.Duration(longest.Load())
	if err != nil {
		return false, err
	}
	return false, r.dec.RawRowEnd()
}

func (r *longValue) Stop() {}

// scoot runs with asynchronous preemption off (ADR 0009), so a goroutine in
// a loop that calls nothing is never taken off its thread. A decoder in the
// middle of a long value must still give way: the collector, a cancel and a
// timer all wait on it. Not parallel: it sets GOMAXPROCS.
func TestADecoderInALongValueGivesWayWithAsyncPreemptionOff(t *testing.T) {
	if !strings.Contains(os.Getenv("GODEBUG"), "asyncpreemptoff=1") {
		// The test binary starts itself again with it off: nothing has
		// opened a DuckDB yet, which is what turns it off for scoot.
		cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.count=1", "-test.v")
		cmd.Env = append(os.Environ(), "GODEBUG=asyncpreemptoff=1")
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()) {
			t.Fatalf("with GODEBUG=asyncpreemptoff=1 the test did not pass (%v):\n%s", err, out)
		}
		return
	}
	// 128 million characters of UTF-16: long enough that the scheduler asks
	// the decoder to give way many times over while it decodes them.
	value := make([]byte, 256<<20)
	// Another program on the machine can keep the other goroutine waiting
	// too, so the decoder is given three goes at showing that it gives way.
	var r *longValue
	for range 3 {
		dec := &mssql.Decoder{}
		if err := dec.RawColumns([]mssqldb.RawColumn{{Name: "c", TypeID: tNVarChar, Size: sizeMax}}); err != nil {
			t.Fatal(err)
		}
		r = &longValue{dec: dec, value: value}
		if _, err := tablefunc.Run(context.Background(), openDuck(t), tablefunc.Statement{Table: decodedTable, Select: dec.Select()}, dec.Columns(), r); err != nil {
			t.Fatal(err)
		}
		// A decoder that walks the whole value in one loop gives way only
		// at the calls around the loop: the other goroutine waits out the
		// loop, which is most of the time the value takes. Decoded in one
		// loop into room made beforehand, it waited three quarters of it.
		t.Logf("the value took %s to decode, and another goroutine waited at most %s to run meanwhile", r.took, r.waited)
		if r.waited <= r.took/4 {
			return
		}
	}
	t.Errorf("another goroutine waited %s to run in the %s the value took to decode: the decoder did not give way", r.waited, r.took)
}
