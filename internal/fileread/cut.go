package fileread

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// The records of one CSV data file on their way through (ADR 0025 as
// amended; #432): its text cut into ranges, the ranges made blocks of whole
// records, and each block tokenized, converted and handed over in the
// file's order.
//
// A record's number is the records of every block before its own, plus its
// place in its block. Each block counts its own records, and is told the
// count before it by the block before. So the first malformed record and
// the first values that do not fit are the first in the file's order,
// whichever goroutine met one first.

// cutting is the read of one data file's records.
type cutting struct {
	r *csvReader
	// ctx ends when no more of the file is to be read: the read has failed
	// or been stopped.
	ctx  context.Context
	stop context.CancelFunc
	*notation

	// file is the data file's name, places where each listed column is
	// among a record's fields, or absent, width how many fields a record
	// has, and newline how the lines of the file's start ended.
	file    string
	places  []int
	width   int
	newline newline

	// unchecked says nobody has yet held the text to its encoding: it is a
	// file's own bytes, which whoever converts a block checks.
	unchecked bool

	// free holds the memory the ranges are read into. There is only so
	// much, which is what holds the reading to the pace of DuckDB.
	free chan []byte
}

// span is one range of the file's text: buf[lead:], with the bytes of the
// text before it in buf[:lead].
type span struct {
	buf  []byte
	lead int
	// load, when set, reads the range's bytes from the file.
	load func() error

	// followed is closed when the range is read and followed: first and
	// ends are what follow gave for each state it may start in, and err why
	// it could not be read.
	followed chan struct{}
	first    [states]int
	ends     [states]state
	err      error
}

// block is some whole records of the file: the first starts at its text's
// first byte, and the last ends with it, or with the file.
type block struct {
	// buf is the memory the text is in, and end what follows the text.
	buf  []byte
	text []byte
	end  ending
	// before is the block before this one, until this one is numbered.
	before *block

	// numbered is closed when records, how many records the block holds,
	// and first, how many the file has before it, are known.
	numbered chan struct{}
	records  int64
	first    int64
	// done is closed when the block is converted: batches hold its rows,
	// misfits what did not fit of each column, and err is why the record
	// after its records could not be read.
	done    chan struct{}
	batches []*tablefunc.Batch
	misfits []conversion.Misfits
	err     error
}

// A file's text is where its ranges come from.
type (
	// plainText is a file that is cut where it lies: its bytes from from
	// on are the text, and each range is read by whoever follows it.
	plainText struct {
		file *os.File
		from int64
	}
	// streamedText is text that is only had in order, as a compressed file's
	// is, and one of another encoding's.
	streamedText struct{ from io.Reader }
)

// buffer is memory for a range of so many bytes with its lead, or nil when
// the read has ended. It waits while every one is in use.
func (c *cutting) buffer(ctx context.Context, size int) []byte {
	select {
	case buf := <-c.free:
		// Room besides for the end of the range's last record, which is
		// in the range after it.
		if need := leadBytes + size + size/8 + 4096; cap(buf) < need {
			buf = make([]byte, 0, need)
		}
		return buf[:0]
	case <-ctx.Done():
		return nil
	}
}

func (c *cutting) release(buf []byte) { c.free <- buf }

// do gives the goroutines something to do, and says whether one took it.
func (c *cutting) do(ctx context.Context, job func(*worker)) bool {
	select {
	case c.r.work <- job:
		return true
	case <-ctx.Done():
		return false
	}
}

// read reads the file's records from its text, and says how many.
func (c *cutting) read(to *tablefunc.Batches, text any) (int64, error) {
	// feeding ends when no more ranges are wanted, which may be before the
	// read ends: what is cut already is still read.
	feeding, enough := context.WithCancel(c.ctx)
	defer enough()
	spans, blocks := make(chan *span, c.r.converting), make(chan *block, c.r.converting)
	// fault is why the text ended before the file did.
	var fault error
	go func() {
		defer close(spans)
		switch text := text.(type) {
		case plainText:
			fault = c.cutPlain(feeding, text, spans)
		case streamedText:
			fault = c.cutStreamed(feeding, text, spans)
		}
	}()
	go func() {
		defer close(blocks)
		defer enough()
		c.stitch(spans, blocks, &fault)
	}()

	var records int64
	var failed error
	for b := range blocks {
		<-b.done
		if failed != nil || c.ctx.Err() != nil {
			continue
		}
		if b.err != nil {
			failed = c.failure(records+b.records+1, b.err)
			c.stop()
			continue
		}
		for i, m := range b.misfits {
			c.r.columns[i].AddMisfits(m)
		}
		for _, batch := range b.batches {
			if !to.Hand(batch) {
				// DuckDB's statement has ended.
				c.r.cancel(errStopped)
				break
			}
		}
		records += b.records
	}
	// The ranges are all given out or given up by now.
	for range spans {
	}
	return records, failed
}

// failure is the failure of the file by its record that could not be read.
func (c *cutting) failure(record int64, err error) error {
	if err == errMore {
		return fmt.Errorf("could not be read: scoot lost its place at record %d, which is a fault in scoot and not in the file", record)
	}
	return located(fmt.Sprintf("record %d", record), err)
}

// send gives a range to be followed and puts it in the order of the ranges.
func (c *cutting) send(ctx context.Context, s *span, spans chan<- *span) bool {
	s.followed = make(chan struct{})
	if !c.do(ctx, func(*worker) { c.follow(s) }) {
		return false
	}
	select {
	case spans <- s:
		return true
	case <-ctx.Done():
		return false
	}
}

// cutPlain cuts a file that is read where it lies into ranges.
func (c *cutting) cutPlain(ctx context.Context, text plainText, spans chan<- *span) error {
	info, err := text.file.Stat()
	if err != nil {
		return err
	}
	size := info.Size()
	for from := text.from; from < size; from += int64(c.r.ranges) {
		length := int(min(int64(c.r.ranges), size-from))
		buf := c.buffer(ctx, c.r.ranges)
		if buf == nil {
			return nil
		}
		s := &span{lead: int(min(leadBytes, from-text.from))}
		at := from - int64(s.lead)
		if from == text.from {
			// A record starts with the first range, as after a line break.
			buf, s.lead = append(buf, '\n'), 1
		}
		s.buf = buf[:s.lead+length]
		s.load = func() error {
			n, err := text.file.ReadAt(s.buf[len(buf):], at)
			if n == len(s.buf)-len(buf) {
				return nil
			}
			return err
		}
		if !c.send(ctx, s, spans) {
			return nil
		}
	}
	return nil
}

// cutStreamed cuts text that is had in order into ranges, on this
// goroutine, and returns why the text ended before its file did.
func (c *cutting) cutStreamed(ctx context.Context, text streamedText, spans chan<- *span) error {
	from := untilDone{ctx, text.from}
	// A record starts with the first range, as after a line break.
	before := []byte{'\n'}
	for {
		buf := c.buffer(ctx, c.r.ranges)
		if buf == nil {
			return nil
		}
		buf = append(buf, before...)
		s := &span{lead: len(buf)}
		n, err := io.ReadFull(from, buf[s.lead:s.lead+c.r.ranges])
		if n == 0 {
			c.release(buf)
		} else {
			s.buf = buf[:s.lead+n]
			before = append(before[:0], s.buf[max(0, len(s.buf)-leadBytes):]...)
			if !c.send(ctx, s, spans) {
				return nil
			}
		}
		switch {
		case err == io.EOF || err == io.ErrUnexpectedEOF || ctx.Err() != nil:
			return nil
		case err != nil:
			return err
		}
	}
}

// untilDone reads until its context ends.
type untilDone struct {
	ctx  context.Context
	from io.Reader
}

func (u untilDone) Read(p []byte) (int, error) {
	if u.ctx.Err() != nil {
		return 0, context.Cause(u.ctx)
	}
	return u.from.Read(p)
}

// follow reads a range, where that is still to do, and follows it from each
// state it may start in.
func (c *cutting) follow(s *span) {
	defer close(s.followed)
	if s.err = c.ctx.Err(); s.err != nil {
		return
	}
	if s.load != nil {
		if s.err = s.load(); s.err != nil {
			return
		}
	}
	for _, from := range c.startStates() {
		s.first[from], s.ends[from] = c.notation.follow(s.buf, s.lead, from)
	}
}

// stitch goes through the ranges in their order and makes blocks of them:
// each range's start picks which of its ends is the next one's start, and a
// block is the records that start in one range, the last of them ended by
// the first bytes of the ranges after it. Each block is given to be
// converted and put in the order of the blocks. fault is why the text ended
// before the file did, known once the ranges have ended.
func (c *cutting) stitch(spans <-chan *span, blocks chan<- *block, fault *error) {
	var open, last *block
	send := func(b *block, end ending) bool {
		b.end, b.before, last = end, last, b
		b.numbered, b.done = make(chan struct{}), make(chan struct{})
		if !c.do(c.ctx, func(w *worker) { w.convert(c, b) }) {
			return false
		}
		select {
		case blocks <- b:
			return true
		case <-c.ctx.Done():
			return false
		}
	}
	at := atField
	// tail is how many bytes of the open block are of ranges after its own:
	// all of them are of its last record.
	tail := 0
	var failed error
	for s := range spans {
		select {
		case <-s.followed:
		case <-c.ctx.Done():
			return
		}
		if c.ctx.Err() != nil {
			return
		}
		if failed = s.err; failed != nil {
			break
		}
		first := s.first[at]
		at = s.ends[at]
		switch {
		case open == nil:
			open = &block{buf: s.buf, text: s.buf[s.lead:]}
		case first < 0:
			open.text = append(open.text, s.buf[s.lead:]...)
			tail += len(s.buf) - s.lead
			c.release(s.buf)
		default:
			open.text = append(open.text, s.buf[s.lead:first]...)
			if !send(open, ending{kind: cut}) {
				return
			}
			open, tail = &block{buf: s.buf, text: s.buf[first:]}, 0
		}
		if tail > maxRecord {
			// The record goes on for more than one may hold: no more of
			// it, or of the file, is read.
			send(open, ending{kind: overlong})
			return
		}
	}
	if failed == nil {
		failed = *fault
	}
	end := ending{kind: final}
	if failed != nil {
		end = ending{kind: faulted, fault: textFault(failed)}
	}
	if open == nil {
		if failed == nil {
			return
		}
		open = &block{}
	}
	send(open, end)
}

// convert is what a goroutine does with a block: it tokenizes each record,
// converts its fields into columns of its own, and fills the block's
// batches from them once the number of its first record is known.
func (w *worker) convert(c *cutting, b *block) {
	defer close(b.done)
	numbered := false
	defer func() {
		if !numbered {
			close(b.numbered)
		}
	}()
	if c.ctx.Err() != nil {
		return
	}
	text, end := b.text, b.end
	if c.unchecked {
		if at := firstNotUTF8(text); at >= 0 {
			text, end = text[:at], ending{kind: faulted, fault: malformed(notUTF8(text[at]))}
		}
	}
	w.tokens.notation, w.tokens.width, w.tokens.newline = c.notation, c.width, c.newline
	for _, column := range w.columns {
		column.NextBatch()
		column.From(c.file)
	}
	for at := 0; b.err == nil; {
		if at == len(text) {
			// Text that ends where it should not ends in the record after
			// the last.
			if end.kind == faulted || end.kind == overlong {
				b.err = end.ended(false)
			}
			break
		}
		next, blank, err := w.tokens.record(text, at, end)
		if err != nil {
			b.err = err
			break
		}
		if at = next; blank {
			continue
		}
		b.records++
		place := conversion.Place{Record: b.records}
		for i, column := range w.columns {
			if p := c.places[i]; p == absent || w.tokens.tokens[p].empty() {
				column.Absent(place)
			} else {
				column.Field(w.tokens.value(text, w.tokens.tokens[p]), place)
			}
		}
	}
	// The values are the columns' own now, and the text is done with.
	if b.buf != nil {
		c.release(b.buf)
	}
	b.buf, b.text = nil, nil

	if b.before != nil {
		select {
		case <-b.before.numbered:
		case <-c.ctx.Done():
			return
		}
		b.first, b.before = b.before.first+b.before.records, nil
	}
	numbered = true
	close(b.numbered)
	if b.err != nil {
		return
	}
	var batch *tablefunc.Batch
	for row := range int(b.records) {
		if batch == nil || batch.Full() {
			batch = w.to.Empty()
			b.batches = append(b.batches, batch)
		}
		for i, column := range w.columns {
			handAt(batch, i, column, row)
		}
		c.r.read.handRow(batch, Row{Number: b.first + int64(row) + 1})
		batch.Add()
	}
	b.misfits = make([]conversion.Misfits, len(w.columns))
	for i, column := range w.columns {
		m := column.TakeMisfits()
		for j := range m.First {
			m.First[j].Place.Record += b.first
		}
		b.misfits[i] = m
	}
}
