//go:build scoot_readsplit

package main

// The build that measures (docs/maintainers/benchmarks.md, "The headroom,
// and where a read's time goes"). scoot built with the tag scoot_readsplit
// marks which part of the read its reading goroutine is in, and the
// function's side of the hand-off to DuckDB likewise. A goroutine here
// looks at both about every millisecond and counts what it finds, so a part
// is told from another by where the read was, and a part that waits counts
// as one that works does. On a read that sums up what landed, the reply is
// also heard below its decode stage: digested, and with -record written to
// a file.

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"sync/atomic"
	"time"

	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/tablefunc"
	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

const (
	spanConnect = iota + 1
	spanOpen
	spanExtract
	spanDone
)

// partNames are the parts of the reading goroutine, by their number.
var partNames = map[uint32]string{
	uint32(xmla.PartOther):      "other",
	uint32(xmla.PartWire):       "wire",
	uint32(xmla.PartUnseal):     "unseal",
	uint32(xmla.PartDecompress): "decompress",
	uint32(xmla.PartXML):        "xml",
	uint32(xmla.PartValue):      "values",
	uint32(xmla.PartBinary):     "tokens",
	uint32(ssas.PartBatch):      "batch",
	uint32(ssas.PartHanding):    "handing",
}

var duckNames = map[uint32]string{
	tablefunc.PartDuckDB:  "own",
	tablefunc.PartWaiting: "waiting",
	tablefunc.PartCopying: "copying",
}

// every is how often the parts are looked at.
const every = time.Millisecond

type measuring struct {
	at      atomic.Int32 // the span
	began   [spanDone + 1]time.Time
	stop    chan struct{}
	stopped chan struct{}

	samples int64
	parts   [16]int64
	duck    [4]int64

	heard *heard
}

// measure starts the goroutine that looks. It counts from the first span.
func measure(r request) (*measuring, error) {
	m := &measuring{stop: make(chan struct{}), stopped: make(chan struct{})}
	if r.digest || r.record != "" {
		m.heard = &heard{digest: sha256.New()}
		if r.record != "" {
			file, err := os.Create(r.record)
			if err != nil {
				return nil, err
			}
			m.heard.file, m.heard.buffered = file, bufio.NewWriterSize(file, 1<<20)
		}
		xmla.Below = m.heard.hear
	}
	go m.look()
	return m, nil
}

func (m *measuring) look() {
	defer close(m.stopped)
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-tick.C:
		}
		span := m.at.Load()
		if span < spanConnect || span >= spanDone {
			continue
		}
		m.samples++
		m.parts[xmla.At.Load()%uint32(len(m.parts))]++
		if span == spanExtract {
			m.duck[tablefunc.At.Load()%uint32(len(m.duck))]++
		}
	}
}

func (m *measuring) begins(span int) {
	m.began[span] = time.Now()
	m.at.Store(int32(span))
}

// end stops the looking. It may be called twice.
func (m *measuring) end() {
	select {
	case <-m.stop:
	default:
		close(m.stop)
	}
	<-m.stopped
	if m.heard != nil {
		xmla.Below = nil
		if m.heard.file != nil {
			_ = m.heard.file.Close()
			m.heard.file = nil
		}
	}
}

// result puts what was counted and heard into the read's result.
func (m *measuring) result(res *result) error {
	var kept error
	if m.heard != nil {
		kept = m.heard.flush()
	}
	m.end()
	if kept != nil {
		return kept
	}
	s := &split{Samples: m.samples, Parts: map[string]int64{}, DuckDB: map[string]int64{}, Spans: map[string]float64{
		"connect": m.began[spanOpen].Sub(m.began[spanConnect]).Seconds(),
		"open":    m.began[spanExtract].Sub(m.began[spanOpen]).Seconds(),
		"extract": m.began[spanDone].Sub(m.began[spanExtract]).Seconds(),
	}}
	for part, name := range partNames {
		s.Parts[name] = m.parts[part]
	}
	var named int64
	for _, n := range s.Parts {
		named += n
	}
	if named != m.samples {
		return fmt.Errorf("%d of %d samples found the read in a part that has no name", m.samples-named, m.samples)
	}
	for part, name := range duckNames {
		s.DuckDB[name] = m.duck[part]
	}
	res.Split = s
	if m.heard != nil {
		if m.heard.messages != 1 {
			return fmt.Errorf("%d replies to a statement were heard, and a read of the floor has one", m.heard.messages)
		}
		out := m.heard.out
		out.SHA256 = hex.EncodeToString(m.heard.digest.Sum(nil))
		res.Below = &out
	}
	return nil
}

// heard is the statement's reply as xmla.Below gives it: digested in the
// form of a recording, and written to the file when there is one.
type heard struct {
	digest   hash.Hash
	file     *os.File
	buffered *bufio.Writer
	to       *xmlatest.RecordedWriter

	statement bool   // the message that is arriving is a statement's reply
	first     uint32 // the first record of the message that is arriving
	messages  int
	out       below
	err       error
}

func (h *heard) hear(e xmla.BelowEvent) {
	if h.err != nil {
		return
	}
	switch {
	case e.Kind == xmla.BelowRecord && e.Begins:
		// Which message it begins is said next.
		h.statement, h.first = false, e.Record
	case e.Kind == xmla.BelowMessage:
		if h.statement = e.Activity == xmla.ActivityStatement; !h.statement {
			return
		}
		if h.messages++; h.messages > 1 {
			return
		}
		var w io.Writer = h.digest
		if h.buffered != nil {
			w = io.MultiWriter(h.digest, h.buffered)
		}
		h.out.Type = e.Type
		if h.to, h.err = xmlatest.NewRecordedWriter(w, e.Type); h.err == nil {
			h.out.Records++
			h.err = h.to.Record(h.first)
		}
	case !h.statement || h.messages > 1:
	case e.Kind == xmla.BelowRecord:
		h.out.Records++
		h.err = h.to.Record(e.Record)
	case e.Kind == xmla.BelowFrame:
		h.out.Frames++
		h.out.Bytes += int64(len(e.Frame))
		h.err = h.to.Frame(e.Frame)
	}
}

// flush ends the recording's file.
func (h *heard) flush() error {
	if h.buffered != nil && h.err == nil {
		h.err = h.buffered.Flush()
	}
	if h.file != nil {
		h.err = errors.Join(h.err, h.file.Close())
		h.file = nil
	}
	return h.err
}
