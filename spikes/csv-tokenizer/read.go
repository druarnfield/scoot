package csvtokenizer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/duckdb/duckdb-go/v2/mapping"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// Read is the read of one CSV file by the spike's tokenizer: what
// fileread.Read is for one file, with DuckDB's read_csv taken out. The file
// is cut into ranges of Range bytes, each read, tokenized and converted on a
// goroutine of its own, and the batches are handed to the table function in
// the order of the ranges, which is the order of the file's records.
type Read struct {
	Columns []fileread.Column
	File    fileread.DataFile
	// Range is how many bytes of the file one range holds; 0 is 4 MiB.
	Range int
	// Workers is how many goroutines read ranges; 0 is as many as DuckDB
	// has threads, as the read of #430 has.
	Workers int
	// Hold, when set, has every batch converted and held before the first
	// is handed over, and is told when the handing started: the measure of
	// the hand-back alone.
	Hold func(started time.Time, batches int)
	// Keep, when set, has nothing handed to the table function: it is given
	// every batch as the conversion's own columns, in the order of the
	// file, once all are converted. The measure of the read with no
	// hand-back, and what the trial of other hand-backs lands.
	Keep func(batches [][]*conversion.Column)
	// Took, when set, is told how long the pass that finds where each range
	// starts took.
	Took func(finding time.Duration)
}

const (
	defaultRange = 4 << 20
	// tail is how far past a range's end its first read goes, to end the
	// record that starts in the range. A longer record is read further.
	tail = 64 << 10
)

// Into reads the file into a new DuckDB table and returns how many rows it
// read, as fileread.Read.Into does.
func (r Read) Into(ctx context.Context, db *duck.DB, duckTable string) (int64, error) {
	into := make([]tablefunc.Column, len(r.Columns))
	converted := make([]*conversion.Column, len(r.Columns))
	selected := make([]string, len(r.Columns))
	for i, c := range r.Columns {
		column, err := conversion.NewColumn(conversion.Spec{Type: c.Type})
		if err != nil {
			return 0, fmt.Errorf("column %s: %w", c.Name, err)
		}
		declared, err := definition.ParseWritableType(c.Type)
		if err != nil {
			return 0, fmt.Errorf("column %s: %w", c.Name, err)
		}
		converted[i], into[i] = column, handed(c.Name, column)
		name := sqltext.DuckName(c.Name)
		selected[i] = fmt.Sprintf("CAST(%s AS %s) AS %s", name, declared.DuckDB(), name)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	if r.Range == 0 {
		r.Range = defaultRange
	}
	if r.Workers == 0 {
		threads, err := db.Threads(ctx)
		if err != nil {
			return 0, err
		}
		r.Workers = max(1, min(threads, runtime.GOMAXPROCS(0)))
	}
	reader := &reader{ctx: ctx, cancel: cancel, read: r, columns: converted}
	return tablefunc.RunFilled(ctx, db, tablefunc.Statement{Table: duckTable, Select: strings.Join(selected, ", ")}, into, reader)
}

// reader is the filler of one tablefunc.RunFilled.
type reader struct {
	ctx    context.Context
	cancel context.CancelCauseFunc
	read   Read
	// columns hold what did not fit of the whole file, and no rows.
	columns []*conversion.Column

	// reading ends when no more ranges are to be read: the read has failed
	// or been stopped.
	reading context.Context
	stop    context.CancelFunc

	file *os.File
	size int64
	// width is how many columns the header names, and places where each
	// listed column is among them.
	width  int
	places []int
	// end is how the header's line ended, and so how every line must.
	end lineEnd

	// direct, when set, is the hand-back of IntoDirect: the ranges' rows
	// are written into DuckDB chunks of these types, and no batch is made.
	direct *direct
	kinds  []tablefunc.Column
	types  []mapping.LogicalType
}

// span is one range of the file on its way through: the records that start
// in [from, to).
type span struct {
	from, to int64
	// starts is the state of the byte at from among the file's quotes.
	starts state
	// first says a record starts at from: the range is the file's first.
	first bool

	// done is closed when the range is read. records is how many it held,
	// batches their rows, and misfits what did not fit of each column, each
	// placed by its record's number within the range.
	done    chan struct{}
	records int64
	batches []*tablefunc.Batch
	kept    [][]*conversion.Column
	chunks  []filled
	misfits []conversion.Misfits
	// err is why the range's record after records could not be read.
	err error
}

var errStopped = errors.New("the read was stopped")

// Stop ends the read.
func (r *reader) Stop() { r.cancel(errStopped) }

// Fill reads the file.
func (r *reader) Fill(to *tablefunc.Batches) error {
	name := r.read.File.Name
	f, err := os.Open(r.read.File.Path)
	if err != nil {
		return fmt.Errorf("the data file %s could not be opened: %w", name, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	r.file, r.size = f, info.Size()

	header, start, err := r.header()
	if err != nil {
		return fmt.Errorf("the header of the data file %s could not be read: %w", name, err)
	}
	r.width = len(header)
	if r.places, err = match(name, r.read.Columns, header); err != nil {
		return err
	}
	started := time.Now()
	spans, err := r.spans(start)
	if err != nil {
		return err
	}
	if r.read.Took != nil {
		r.read.Took(time.Since(started))
	}

	r.reading, r.stop = context.WithCancel(r.ctx)
	defer r.stop()
	work := make(chan *span)
	// taken holds the ranges in their order. Its length bounds how far the
	// reading runs ahead of DuckDB, and so the batches held here.
	taken := make(chan *span, r.read.Workers)
	var reading sync.WaitGroup
	for range r.read.Workers {
		columns := make([]*conversion.Column, len(r.columns))
		for i, c := range r.columns {
			columns[i] = c.Another()
			columns[i].From(name)
		}
		reading.Go(func() {
			w := &worker{r: r, to: to, columns: columns, window: window{file: r.file, size: r.size}}
			for s := range work {
				if r.reading.Err() == nil {
					w.span(s)
				}
				close(s.done)
			}
		})
	}
	go func() {
		defer close(taken)
		for _, s := range spans {
			select {
			case work <- s:
				taken <- s
			case <-r.reading.Done():
				return
			}
		}
	}()
	err = r.hand(to, taken)
	close(work)
	reading.Wait()
	if err != nil {
		return err
	}
	if r.ctx.Err() != nil {
		return context.Cause(r.ctx)
	}
	return misfits(name, r.read.Columns, r.columns)
}

// hand takes the ranges in their order and hands their batches to DuckDB.
// A record's number is known here: the records of every range before its
// own, counted as the ranges go by, and its place within its range.
func (r *reader) hand(to *tablefunc.Batches, taken <-chan *span) error {
	var (
		before int64
		failed error
		held   []*tablefunc.Batch
		kept   [][]*conversion.Column
	)
	for s := range taken {
		<-s.done
		// Whatever becomes of the range, a chunk of it nobody took is
		// DuckDB's memory, and is given back.
		defer func() {
			for i := range s.chunks {
				mapping.DestroyDataChunk(&s.chunks[i].chunk)
			}
		}()
		if r.reading.Err() != nil {
			continue
		}
		if s.err != nil {
			failed = fmt.Errorf("the data file %s could not be read: record %d: %w", r.read.File.Name, before+s.records+1, s.err)
			r.stop()
			continue
		}
		for i, m := range s.misfits {
			for j := range m.First {
				m.First[j].Place.Record += before
			}
			r.columns[i].AddMisfits(m)
		}
		before += s.records
		for i, c := range s.chunks {
			select {
			case r.direct.chunks <- c:
				s.chunks[i] = filled{}
			case <-r.ctx.Done():
			}
		}
		kept = append(kept, s.kept...)
		if r.read.Hold != nil {
			held = append(held, s.batches...)
			continue
		}
		for _, b := range s.batches {
			if !to.Hand(b) {
				r.cancel(errStopped)
				break
			}
		}
	}
	if failed == nil && r.read.Keep != nil {
		r.read.Keep(kept)
	}
	if failed == nil && r.read.Hold != nil {
		r.read.Hold(time.Now(), len(held))
		for _, b := range held {
			if !to.Hand(b) {
				break
			}
		}
	}
	return failed
}

// header reads the file's first record, the names of its columns, and says
// where the record after it starts. A UTF-8 byte-order mark is dropped.
func (r *reader) header() ([]string, int64, error) {
	if r.size == 0 {
		return nil, 0, errors.New("it holds no bytes, and so no header")
	}
	w := window{file: r.file, size: r.size}
	if err := w.load(0, tail); err != nil {
		return nil, 0, err
	}
	at := 0
	if bytes.HasPrefix(w.buf, []byte("\xef\xbb\xbf")) {
		at = 3
	}
	var rec record
	for {
		next, err := rec.read(w.buf, at, w.whole())
		if errors.Is(err, errMore) {
			if err := w.more(); err != nil {
				return nil, 0, err
			}
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		r.end = rec.end
		names := make([]string, len(rec.fields))
		for i, f := range rec.fields {
			names[i] = string(rec.value(w.buf, f))
		}
		return names, int64(next), nil
	}
}

// spans cuts the file's records, which start at start, into ranges, and
// finds the state each starts in among the file's quotes. Every range is
// followed at once, each on one goroutine, from each of the three states it
// may start in; then the ranges are gone through in order, each one's start
// picking which of its three ends is the next one's start.
func (r *reader) spans(start int64) ([]*span, error) {
	var spans []*span
	for from := start; from < r.size; from += int64(r.read.Range) {
		spans = append(spans, &span{from: from, to: min(from+int64(r.read.Range), r.size), done: make(chan struct{})})
	}
	ends := make([][3]state, len(spans))
	errs := make([]error, r.read.Workers)
	next := make(chan int)
	var counting sync.WaitGroup
	for w := range r.read.Workers {
		counting.Go(func() {
			buf := make([]byte, r.read.Range+1)
			for k := range next {
				s := spans[k]
				// With the byte before the range, but for the first.
				lead := int64(min(k, 1))
				part := buf[:lead+s.to-s.from]
				if _, err := r.file.ReadAt(part, s.from-lead); err != nil {
					errs[w] = err
					continue
				}
				for _, from := range []state{unquoted, quoted, closing} {
					ends[k][from] = after(part, int(lead), from)
				}
			}
		})
	}
	for k := range spans {
		next <- k
	}
	close(next)
	counting.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("the data file %s could not be read: %w", r.read.File.Name, err)
	}
	starts := unquoted
	for k, s := range spans {
		s.starts, s.first = starts, k == 0
		starts = ends[k][starts]
	}
	return spans, nil
}

// window is some bytes of the file held in memory, from off.
type window struct {
	file *os.File
	size int64
	off  int64
	buf  []byte
}

// load holds the n bytes from off, or as many as the file has.
func (w *window) load(off, n int64) error {
	n = min(n, w.size-off)
	if int64(cap(w.buf)) < n {
		w.buf = make([]byte, n)
	}
	w.off, w.buf = off, w.buf[:n]
	return w.fill(0)
}

// more holds as many bytes again, after those held.
func (w *window) more() error {
	had := len(w.buf)
	n := int(min(int64(max(had, tail)), w.size-w.off-int64(had)))
	if n == 0 {
		return io.ErrUnexpectedEOF
	}
	w.buf = append(w.buf, make([]byte, n)...)
	return w.fill(had)
}

func (w *window) fill(from int) error {
	if _, err := w.file.ReadAt(w.buf[from:], w.off+int64(from)); err != nil {
		return err
	}
	return nil
}

// whole says the window runs to the end of the file.
func (w *window) whole() bool { return w.off+int64(len(w.buf)) == w.size }

// worker is one goroutine that reads ranges, with columns of its own.
type worker struct {
	r       *reader
	to      *tablefunc.Batches
	columns []*conversion.Column
	window  window
	rec     record
	// at is where the open range's next record starts, and end where the
	// range ends, in the window.
	at, end int
}

// batchRows is how many rows a batch of the table function holds.
const batchRows = 2048

// span reads one range: the bytes, then each record that starts in it,
// tokenized and converted a batch at a time.
func (w *worker) span(s *span) {
	w.open(s)
	for {
		for _, c := range w.columns {
			c.NextBatch()
		}
		rows := w.convert(s, batchRows)
		if rows == 0 {
			break
		}
		if w.r.read.Keep != nil {
			// The columns themselves are kept, and the worker takes new
			// ones. What did not fit is not carried over: a kept read is
			// of a file that fits.
			s.kept = append(s.kept, w.columns)
			columns := make([]*conversion.Column, len(w.columns))
			for i, c := range w.columns {
				columns[i] = c.Another()
			}
			w.columns = columns
			continue
		}
		if w.r.direct != nil {
			s.chunks = append(s.chunks, filled{chunk: chunkOf(w.r.types, w.r.kinds, w.columns, rows), rows: rows})
			continue
		}
		b := w.to.Empty()
		for row := range rows {
			for i, c := range w.columns {
				hand(b, i, c, row)
			}
			b.Add()
		}
		s.batches = append(s.batches, b)
	}
	w.close(s)
}

// open reads a range's bytes and finds its first record.
func (w *worker) open(s *span) {
	// The byte before the range says whether a record starts at its first.
	lead := int64(1)
	if s.first {
		lead = 0
	}
	w.at, w.end = 0, 0
	if err := w.window.load(s.from-lead, lead+s.to-s.from+tail); err != nil {
		s.err = err
		return
	}
	w.end = int(lead + s.to - s.from)
	switch {
	case s.first:
	case s.starts == unquoted && w.window.buf[0] == '\n':
		w.at = 1
	default:
		w.at = firstRecord(w.window.buf[:w.end], 1, s.starts)
	}
}

// close ends a range: what did not fit of it is the range's.
func (w *worker) close(s *span) {
	s.misfits = make([]conversion.Misfits, len(w.columns))
	for i, c := range w.columns {
		s.misfits[i] = c.TakeMisfits()
	}
}

// convert tokenizes the next records of the open range, room of them at
// most, and converts each into the worker's columns. It returns how many;
// none says the range has ended, or failed.
func (w *worker) convert(s *span, room int) int {
	rows := 0
	for rows < room && w.at < w.end && s.err == nil {
		next, err := w.rec.read(w.window.buf, w.at, w.window.whole())
		if errors.Is(err, errMore) {
			if err = w.window.more(); err == nil {
				continue
			}
		}
		if err == nil {
			err = w.check(w.window.buf[w.at:next])
		}
		if err == nil && len(w.rec.fields) == 1 && w.rec.fields[0].null() && w.r.width > 1 {
			// A blank line is passed over, and is no record. Where the
			// header names one column it is a record whose value is not
			// there, as DuckDB has it.
			w.at = next
			continue
		}
		if err != nil {
			s.err = err
			return 0
		}
		s.records++
		place := conversion.Place{Record: s.records}
		for i, c := range w.columns {
			if f := w.rec.fields[w.r.places[i]]; f.null() {
				c.Null()
			} else {
				c.Field(w.rec.value(w.window.buf, f), place)
			}
		}
		rows++
		w.at = next
	}
	return rows
}

// check refuses a record that has not the header's fields, holds a byte
// that is not UTF-8, or ends its line as the header does not. Empty fields
// beyond the last header are passed over.
func (w *worker) check(raw []byte) error {
	fields := w.rec.fields
	if w.rec.end != noEnd && w.rec.end != w.r.end {
		return errors.New("its line ends as the header's does not: a file's lines end all with a line feed or all with a carriage return and a line feed")
	}
	if len(fields) == 1 && fields[0].null() {
		return nil
	}
	if len(fields) < w.r.width {
		return fmt.Errorf("it has %d fields where the header has %d", len(fields), w.r.width)
	}
	for _, f := range fields[w.r.width:] {
		if !f.null() {
			return fmt.Errorf("it has %d fields where the header has %d", len(fields), w.r.width)
		}
	}
	if !utf8.Valid(raw) {
		return errors.New("it holds a byte that is not UTF-8")
	}
	return nil
}

// match finds each listed column in the header, by fileread's rule for a
// name, and returns the place of each.
func match(file string, columns []fileread.Column, header []string) ([]int, error) {
	places := map[string]int{}
	for i, name := range header {
		key := fileread.HeaderKey(name)
		if _, twice := places[key]; twice {
			places[key] = -1
			continue
		}
		places[key] = i
	}
	at := make([]int, len(columns))
	for i, c := range columns {
		place, found := places[fileread.HeaderKey(c.Name)]
		if !found || place < 0 {
			return nil, fmt.Errorf("the data file %s has no one column %s", file, c.Name)
		}
		at[i] = place
	}
	return at, nil
}

// handed, hand and misfits are fileread's own, which it does not export.

func handed(name string, c *conversion.Column) tablefunc.Column {
	out := tablefunc.Column{Name: name, Kind: tablefunc.Text}
	switch c.Holds() {
	case conversion.Integers:
		out.Kind = tablefunc.Integer
	case conversion.Decimals:
		out.Kind = tablefunc.Decimal
		out.Precision, out.Scale = c.PrecisionScale()
	case conversion.Floats:
		out.Kind = tablefunc.Double
	case conversion.Booleans:
		out.Kind = tablefunc.Boolean
	case conversion.Dates, conversion.Times, conversion.Timestamps:
		out.Kind = tablefunc.Timestamp
	}
	return out
}

const dayMicros = 86_400_000_000

func hand(b *tablefunc.Batch, at int, c *conversion.Column, row int) {
	if c.IsNull(row) {
		b.Null(at)
		return
	}
	switch c.Holds() {
	case conversion.Integers:
		b.Int(at, c.Int(row))
	case conversion.Decimals:
		if c.IsWide() {
			b.WideDecimal(at, c.Wide(row).Big())
		} else {
			b.Decimal(at, c.Int(row))
		}
	case conversion.Floats:
		b.Double(at, c.Float(row))
	case conversion.Booleans:
		b.Bool(at, c.Bool(row))
	case conversion.Dates:
		b.Timestamp(at, c.Int(row)*dayMicros)
	case conversion.Times, conversion.Timestamps:
		b.Timestamp(at, c.Int(row))
	default:
		b.Text(at, string(c.Text(row)))
	}
}

func misfits(file string, columns []fileread.Column, converted []*conversion.Column) error {
	var total int64
	var reports []string
	for i, c := range converted {
		count, _ := c.Misfits()
		if count == 0 {
			continue
		}
		total += count
		reports = append(reports, c.Report(columns[i].Name))
	}
	if total == 0 {
		return nil
	}
	return fmt.Errorf("%d values of the data file %s do not fit the types its columns declare. %s", total, file, strings.Join(reports, " "))
}
