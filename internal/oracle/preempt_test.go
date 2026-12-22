package oracle_test

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	go_ora "github.com/sijms/go-ora/v3"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// longValue decodes one long CLOB value in one call of the sink, with one
// thread to run Go on, and counts how often another goroutine got to run
// meanwhile.
type longValue struct {
	dec   *oracle.Decoder
	value []byte
	took  time.Duration
	turns int64
}

func (r *longValue) Read(b *tablefunc.Batch) (bool, error) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	r.dec.Into(b)
	var turns atomic.Int64
	var stop atomic.Bool
	defer stop.Store(true)
	go func() {
		for !stop.Load() {
			turns.Add(1)
			time.Sleep(time.Millisecond)
		}
	}()
	began := time.Now()
	err := r.dec.RawValue(0, r.value)
	r.took, r.turns = time.Since(began), turns.Load()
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
	// 64 million characters of UTF-16: long enough that the scheduler asks
	// the decoder to give way many times over while it decodes them.
	value := make([]byte, 128<<20)
	for i := 1; i < len(value); i += 2 {
		value[i] = 'a'
	}
	dec, err := oracle.NewDecoder([]go_ora.RawColumn{{Name: "C", DataType: tLongVarChar, TypeName: "NCLOB", CharsetID: 2000, CharsetForm: 2, Raw: true}}, noCoders{})
	if err != nil {
		t.Fatal(err)
	}
	db, err := duck.Open(context.Background(), duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := &longValue{dec: dec, value: value}
	if _, err := tablefunc.Run(context.Background(), db, tablefunc.Statement{Table: tableName}, dec.Columns(), r); err != nil {
		t.Fatal(err)
	}
	// A decoder that walks the whole value in one loop gives way once, at
	// the call that starts the loop.
	t.Logf("the value took %s to decode, and another goroutine had %d turns meanwhile", r.took, r.turns)
	if r.turns < 5 {
		t.Errorf("another goroutine had %d turns in the %s the value took to decode: the decoder did not give way", r.turns, r.took)
	}
}
