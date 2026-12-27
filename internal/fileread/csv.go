package fileread

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// The CSV format reader (ADR 0025 as amended; #432). Scoot reads a CSV file
// with a tokenizer of its own, and DuckDB's read_csv is not called: every
// field is text, nothing is sniffed, and how the file is written and its
// columns are all given.
//
// A file is read once. Its start is read first, on one goroutine: the lines
// skip_rows passes over, and the first record, in which each listed column
// is found. The rest is cut into ranges of so many bytes. Each range is
// followed among the file's quotes (ranges.go), so that the ranges become
// blocks of whole records, and each block is tokenized and converted on a
// goroutine of its own. The batches are handed to the table function in the
// order of the blocks, which is the order of the file's records.
//
// A file that is not compressed and is declared UTF-8 is cut where it lies:
// the goroutines read their own ranges of it. Any other is decompressed and
// decoded on one goroutine, and its text is then cut the same way.

// pathless is an error of the file system without the path it holds: a
// message names the data file by its name under the root.
func pathless(err error) error {
	var in *os.PathError
	if errors.As(err, &in) {
		return in.Err
	}
	return err
}

// rangeBytes is how many bytes of a file's text one range holds. On a runner
// of 4 cores a file of 3,000,000 rows by 20 columns was read in 2.63 to 2.76
// seconds at this size, 2.74 to 2.94 at a quarter of it and 2.80 to 3.13 at a
// sixteenth (#432).
var rangeBytes = 4 << 20

// csvReader reads the files of a set one after another, each record of each
// in the file's order, and converts every field. It is the filler of one
// tablefunc.RunFilled.
type csvReader struct {
	ctx    context.Context
	cancel context.CancelCauseFunc
	// db is not read from: DuckDB only says how many goroutines convert.
	db   *duck.DB
	read Read
	// columns hold what did not fit of the whole file set, and no rows:
	// each goroutine that converts has columns of its own.
	columns []*conversion.Column
	// converting is how many goroutines tokenize and convert.
	converting int

	// ranges is how many bytes a range holds.
	ranges int
	// work carries what there is to do to the goroutines that do it.
	work chan func(*worker)
}

// worker is one of the goroutines that tokenize and convert, with columns
// of its own.
type worker struct {
	to      *tablefunc.Batches
	columns []*conversion.Column
	tokens  tokenizer
}

// errStopped is why a read ends when DuckDB wants no more of its rows.
var errStopped = errors.New("the read was stopped")

// Fill reads every file of the set. Only at the set's end, with every file
// read, does a value that did not fit fail the read.
func (r *csvReader) Fill(to *tablefunc.Batches) error {
	r.ranges, r.work = rangeBytes, make(chan func(*worker))
	var working sync.WaitGroup
	for range r.converting {
		// Each has columns of its own, made here: once the goroutines run,
		// the set's columns are this goroutine's alone.
		w := &worker{to: to, columns: make([]*conversion.Column, len(r.columns))}
		for i, c := range r.columns {
			w.columns[i] = c.Another()
		}
		working.Go(func() {
			for job := range r.work {
				job(w)
			}
		})
	}
	defer func() {
		close(r.work)
		working.Wait()
	}()
	for _, file := range r.read.Files {
		if err := r.file(to, file); err != nil {
			return err
		}
	}
	return misfits(r.read.Files, r.read.Columns, r.columns)
}

// Stop ends the read of the open file.
func (r *csvReader) Stop() { r.cancel(errStopped) }

// file reads one data file: its header, then its records.
func (r *csvReader) file(to *tablefunc.Batches, file DataFile) error {
	if r.ctx.Err() != nil {
		return context.Cause(r.ctx)
	}
	started := time.Now()
	records, err := r.fileRecords(to, file)
	switch {
	case r.ctx.Err() != nil:
		return context.Cause(r.ctx)
	case err != nil:
		return fmt.Errorf("the data file %s %w", file.Name, err)
	}
	if r.read.FileFinished != nil {
		r.read.FileFinished(Finished{File: file.Name, Rows: records, Bytes: file.Size, Took: time.Since(started)})
	}
	return nil
}

// fileRecords reads the records of one data file, and says how many. Its
// error is worded to follow the file's name.
func (r *csvReader) fileRecords(to *tablefunc.Batches, file DataFile) (int64, error) {
	written := r.read.CSV.filled()
	in, err := openText(file, written.Encoding)
	if err != nil {
		return 0, err
	}
	defer in.close()
	head := &start{ctx: r.ctx, in: in, tokens: tokenizer{notation: notationOf(written)}}
	if err := head.skip(written.SkipRows); err != nil {
		return 0, err
	}
	first, err := head.first()
	switch {
	case errors.Is(err, errNoRecord) && written.NoHeader:
		return 0, nil
	case errors.Is(err, errNoRecord) && head.read() == 0:
		return 0, errors.New("holds no bytes, and so no header: a CSV file's first record names its columns")
	case errors.Is(err, errNoRecord):
		return 0, errors.New("holds no record, and so no header: a CSV file's first record names its columns")
	case err != nil:
		return 0, err
	}
	places, width, err := r.places(first)
	if err != nil {
		return 0, err
	}
	// The records start with the first record where the file has no header,
	// and after it where that is the header.
	from := head.next
	if written.NoHeader {
		from = head.pos
	}
	ctx, stop := context.WithCancel(r.ctx)
	defer stop()
	c := &cutting{
		r: r, ctx: ctx, stop: stop, notation: head.tokens.notation,
		file: file.Name, places: places, width: width, newline: head.tokens.newline,
		free: make(chan []byte, 2*r.converting+2),
	}
	for range cap(c.free) {
		c.free <- nil
	}
	if in.plain != nil {
		c.unchecked = true
		return c.read(to, plainText{file: in.plain, from: in.mark + head.passed + int64(from)})
	}
	return c.read(to, streamedText{from: io.MultiReader(bytes.NewReader(head.buf[from:]), in)})
}

// places are where the listed columns are in a data file, by its first
// record, and how many fields each of its records has. Empty fields at the
// end of a header name nothing, so a record need not have them, unless a
// column is found there by its position.
func (r *csvReader) places(first []field) (places []int, width int, err error) {
	if r.read.FirstRecord != nil {
		r.read.FirstRecord(texts(first))
	}
	if r.read.CSV.NoHeader {
		places, err = matchPlaces(r.read.Columns, len(first))
		return places, len(first), err
	}
	if err := r.read.noFileColumn(texts(first)); err != nil {
		return nil, 0, err
	}
	if places, err = match(r.read.Columns, first); err != nil {
		return nil, 0, err
	}
	for width = len(first); width > 1 && first[width-1].empty && !slices.Contains(places, width-1); {
		width--
	}
	return places, width, nil
}

// convertingOn is how many goroutines tokenize and convert a file's
// records: as many as DuckDB has threads, and no more than Go runs at once.
// So a DuckDB held to fewer threads holds the read to as few.
func convertingOn(ctx context.Context, db *duck.DB) (int, error) {
	threads, err := db.Threads(ctx)
	if err != nil {
		return 0, err
	}
	return max(1, min(threads, runtime.GOMAXPROCS(0))), nil
}
