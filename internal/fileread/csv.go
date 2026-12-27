package fileread

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// The CSV format reader (ADR 0025). DuckDB reads every field as text, with
// nothing sniffed: the delimiter, the quote and the columns are all given.
// Its declared columns go by position and never look at the header, so the
// header is read first, here, and each listed column found in it.
//
// The rows cross in batches both ways (#430). DuckDB's text is taken a chunk
// at a time and read where DuckDB holds it; each chunk is converted into one
// batch of the table function, several chunks at once on goroutines of
// their own; and the batches are handed to DuckDB in the order of the
// chunks, which is the order of the file's records.

// csvOptions are the settings of every read: a comma, a double quote that
// is doubled to write one, and no compression. An empty value with no quotes
// is NULL and a quoted one is empty text.
const csvOptions = `auto_detect = false, header = true, delim = ',', quote = '"', escape = '"', ` +
	`nullstr = '', allow_quoted_nulls = false, compression = 'none'`

// csvHeader reads a data file's first record.
func csvHeader(file DataFile) ([]string, error) {
	f, err := os.Open(file.Path)
	if err != nil {
		return nil, fmt.Errorf("the data file %s could not be opened: %w", file.Name, pathless(err))
	}
	defer f.Close()
	in := bufio.NewReader(f)
	// A UTF-8 byte-order mark is dropped.
	if mark, _ := in.Peek(3); bytes.Equal(mark, []byte("\xef\xbb\xbf")) {
		_, _ = in.Discard(3)
	}
	r := csv.NewReader(in)
	r.FieldsPerRecord = -1
	header, err := r.Read()
	switch {
	case errors.Is(err, io.EOF):
		return nil, fmt.Errorf("the data file %s holds no bytes, and so no header: a CSV file's first record names its columns", file.Name)
	case err != nil:
		var parse *csv.ParseError
		if errors.As(err, &parse) {
			err = parse.Err
		}
		return nil, fmt.Errorf("the header of the data file %s could not be read: %w", file.Name, pathless(err))
	}
	return header, nil
}

// pathless is an error of the file system without the path it holds: a
// message names the data file by its name under the root.
func pathless(err error) error {
	var in *os.PathError
	if errors.As(err, &in) {
		return in.Err
	}
	return err
}

// csvReader reads the files of a set one after another, each record of each
// in the file's order, and converts every field. It is the filler of one
// tablefunc.RunFilled.
type csvReader struct {
	ctx    context.Context
	cancel context.CancelCauseFunc
	db     *duck.DB
	read   Read
	// columns hold what did not fit of the whole file set, and no rows:
	// each goroutine that converts has columns of its own.
	columns []*conversion.Column
	// converting is how many goroutines convert.
	converting int

	// work carries the chunks to the goroutines that convert them.
	work chan *chunk
}

// chunk is some records of one data file on their way through the
// conversion: DuckDB's text, then a batch of the table function.
type chunk struct {
	text *duck.TextChunk
	// file is the data file's name, places where each of its columns is in
	// the text, and first the number of its first record.
	file   string
	places []int
	first  int64

	// done is closed when the chunk is converted: batch holds its rows and
	// misfits what did not fit of each column.
	done    chan struct{}
	batch   *tablefunc.Batch
	misfits []conversion.Misfits
}

// errStopped is why a read ends when DuckDB wants no more of its rows.
var errStopped = errors.New("the read was stopped")

// Fill reads every file of the set. Only at the set's end, with every file
// read, does a value that did not fit fail the read.
func (r *csvReader) Fill(to *tablefunc.Batches) error {
	r.work = make(chan *chunk)
	var converting sync.WaitGroup
	for range r.converting {
		// Each has columns of its own, made here: once the goroutines run,
		// the set's columns are this goroutine's alone.
		columns := make([]*conversion.Column, len(r.columns))
		for i, c := range r.columns {
			columns[i] = c.Another()
		}
		converting.Go(func() { r.convert(to, columns) })
	}
	defer func() {
		close(r.work)
		converting.Wait()
	}()
	for _, file := range r.read.Files {
		if err := r.file(to, file); err != nil {
			return err
		}
	}
	return misfits(r.read.Files, r.read.Columns, r.columns)
}

// Stop ends the read of the open file: its statement is interrupted.
func (r *csvReader) Stop() { r.cancel(errStopped) }

// convert is one of the goroutines that convert: it turns each chunk it is
// given into a batch, on columns of its own.
func (r *csvReader) convert(to *tablefunc.Batches, columns []*conversion.Column) {
	text := make([]duck.TextColumn, len(columns))
	for c := range r.work {
		b := to.Empty()
		for i, column := range columns {
			column.NextBatch()
			column.From(c.file)
			text[i] = c.text.Column(c.places[i])
		}
		for row := range c.text.Rows() {
			at := conversion.Place{Record: c.first + int64(row)}
			for i, column := range columns {
				if field, there := text[i].At(row); there {
					column.Field(field, at)
				} else {
					column.Absent(at)
				}
				hand(b, i, column)
			}
			b.Add()
		}
		// The text is DuckDB's: nothing of it is held past here.
		c.text.Close()
		c.batch, c.misfits = b, make([]conversion.Misfits, len(columns))
		for i, column := range columns {
			c.misfits[i] = column.TakeMisfits()
		}
		close(c.done)
	}
}

// file reads one data file: its header, then its records.
func (r *csvReader) file(to *tablefunc.Batches, file DataFile) error {
	if r.ctx.Err() != nil {
		return context.Cause(r.ctx)
	}
	header, err := csvHeader(file)
	if err != nil {
		return err
	}
	places, err := match(file.Name, r.read.Columns, header)
	if err != nil {
		return err
	}
	all := make([]string, len(header))
	for i := range header {
		all[i] = fmt.Sprintf("'c%d': 'VARCHAR'", i)
	}
	// Each column of the file is selected once, wherever the listed columns
	// that are found in it stand.
	var selected []string
	selectedAt := map[int]int{}
	chunkPlaces := make([]int, len(places))
	for i, at := range places {
		if _, found := selectedAt[at]; !found {
			selectedAt[at] = len(selected)
			selected = append(selected, fmt.Sprintf("c%d", at))
		}
		chunkPlaces[i] = selectedAt[at]
	}
	statement := fmt.Sprintf("SELECT %s FROM read_csv(%s, %s, columns = {%s})",
		strings.Join(selected, ", "), sqltext.String(file.Path), csvOptions, strings.Join(all, ", "))
	duck.Trace(r.ctx, statement)

	started := time.Now()
	var records int64
	err = r.db.ReadText(r.ctx, statement, func(text *duck.TextRows) error {
		return r.records(to, text, file.Name, chunkPlaces, &records)
	})
	switch {
	case r.ctx.Err() != nil:
		return context.Cause(r.ctx)
	case err != nil:
		return failed(file, records, err)
	}
	if r.read.FileFinished != nil {
		r.read.FileFinished(Finished{File: file.Name, Rows: records, Bytes: file.Size, Took: time.Since(started)})
	}
	return nil
}

// records reads the records of the open file from DuckDB's text. One
// goroutine takes the chunks and gives each to the goroutines that convert;
// this one hands the batches over in the order the chunks were taken, and
// counts into records those it has handed over. It returns when every chunk
// taken is converted, so none of DuckDB's text is held afterwards.
func (r *csvReader) records(to *tablefunc.Batches, text *duck.TextRows, file string, places []int, records *int64) error {
	// taken holds the chunks in their order. Its length bounds how far the
	// taking runs ahead of DuckDB, and so the chunks and batches held here.
	taken := make(chan *chunk, r.converting)
	var takeErr error
	go func() {
		defer close(taken)
		first := int64(1)
		for {
			rows, err := text.Next()
			if rows == nil {
				takeErr = err
				return
			}
			c := &chunk{text: rows, file: file, places: places, first: first, done: make(chan struct{})}
			first += int64(rows.Rows())
			select {
			case r.work <- c:
				// A goroutine has the chunk and will convert it, so this
				// may wait for room: the batches before it are handed
				// over below whatever happens.
				taken <- c
			case <-r.ctx.Done():
				rows.Close()
				takeErr = context.Cause(r.ctx)
				return
			}
		}
	}()
	for c := range taken {
		<-c.done
		for i, m := range c.misfits {
			r.columns[i].AddMisfits(m)
		}
		rows := int64(c.batch.Len())
		if to.Hand(c.batch) {
			*records += rows
		} else {
			// DuckDB's statement has ended: the taking stops, and the
			// chunks already taken are waited for.
			r.cancel(errStopped)
		}
	}
	return takeErr
}

// failed is DuckDB's error of a data file, by the file's name.
func failed(file DataFile, records int64, err error) error {
	text := strings.ReplaceAll(err.Error(), file.Path, file.Name)
	// What follows advises settings of DuckDB's, which scoot does not have.
	if at := strings.Index(text, "Possible fixes"); at >= 0 {
		text = text[:at]
	}
	text = strings.Join(strings.Fields(text), " ")
	return fmt.Errorf("the data file %s could not be read after record %d: %s", file.Name, records, text)
}

// convertingOn is how many goroutines convert a file's records: as many as
// DuckDB has threads, and no more than Go runs at once. So a DuckDB held to
// fewer threads holds the conversion to as few.
func convertingOn(ctx context.Context, db *duck.DB) (int, error) {
	threads, err := db.Threads(ctx)
	if err != nil {
		return 0, err
	}
	return max(1, min(threads, runtime.GOMAXPROCS(0))), nil
}
