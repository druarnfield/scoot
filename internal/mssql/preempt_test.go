package mssql_test

import (
	"context"
	"runtime"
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

// Go can take a goroutine off its thread in the middle of a loop, but not in
// the middle of one large clearing or copying of memory. A decoder in the
// middle of a long value must give way all the same: a cancel, a timer and
// the collector wait on it. Not parallel: it sets GOMAXPROCS.
func TestADecoderInALongValueGivesWay(t *testing.T) {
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
		t.Logf("the value took %s to decode, and another goroutine waited at most %s to run meanwhile", r.took, r.waited)
		if r.waited <= r.took/4 {
			return
		}
	}
	t.Errorf("another goroutine waited %s to run in the %s the value took to decode: the decoder did not give way", r.waited, r.took)
}
