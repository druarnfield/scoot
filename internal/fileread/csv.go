package fileread

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// The CSV format reader (ADR 0025). DuckDB reads every field as text, with
// nothing sniffed: how the file is written and its columns are all given.
// Its declared columns go by position and never look at the header, so the
// header is read first, by scoot's own scan of the file, and each listed
// column found in it. The scan then goes on beside DuckDB's read to the
// file's end: it says which record is malformed, and holds DuckDB to its
// count of them (#402).
//
// The rows cross in batches both ways (#430). DuckDB's text is taken a chunk
// at a time and read where DuckDB holds it; each chunk is converted into one
// batch of the table function, several chunks at once on goroutines of
// their own; and the batches are handed to DuckDB in the order of the
// chunks, which is the order of the file's records.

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
	// the text, or absent, and first the number of its first record: 0 is
	// the header's.
	file   string
	places []int
	first  int64
	// alone says the file has one column, so that a row with no value in it
	// is a blank line and no record.
	alone bool

	// done is closed when the chunk is converted: batch holds its rows and
	// misfits what did not fit of each column.
	done    chan struct{}
	batch   *tablefunc.Batch
	misfits []conversion.Misfits
}

// isBlank says that a row of DuckDB's is a blank line. DuckDB passes over one
// itself, but in a file of one column gives a row with no value for it.
func (c *chunk) isBlank(row int) bool {
	if !c.alone {
		return false
	}
	_, there := c.text.Column(0).At(row)
	return !there
}

// numbered gives each record of the chunk that is a row of the extract: its
// place in the chunk's text, and its number, which is its position in the
// data file from 1, the header not counted. IT IS THE ONE SOURCE OF A
// RECORD'S NUMBER, of a row_number column and of a value that does not fit
// alike. It rests on DuckDB reading records in the file's order (ADR 0024),
// which TestDuckDBReadsRecordsInTheOrderOfTheFile holds it to.
func (c *chunk) numbered() iter.Seq2[int, int64] {
	return func(yield func(row int, number int64) bool) {
		number := c.first - 1
		for row := range c.text.Rows() {
			if c.isBlank(row) {
				continue
			}
			if number++; number == 0 {
				continue // the header
			}
			if !yield(row, number) {
				return
			}
		}
	}
}

// records is how many records the chunk holds, the header one of them.
func (c *chunk) records() int64 {
	n := int64(c.text.Rows())
	if c.alone {
		for row := range c.text.Rows() {
			if c.isBlank(row) {
				n--
			}
		}
	}
	return n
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
			if c.places[i] != absent {
				text[i] = c.text.Column(c.places[i])
			}
		}
		for row, record := range c.numbered() {
			at := conversion.Place{Record: record}
			for i, column := range columns {
				if c.places[i] == absent {
					column.Absent(at)
				} else if field, there := text[i].At(row); there {
					column.Field(field, at)
				} else {
					column.Absent(at)
				}
				hand(b, i, column)
			}
			r.read.handRow(b, Row{Number: record})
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
	scan, err := openScan(r.ctx, file, written)
	if err != nil {
		return 0, err
	}
	defer scan.close()
	first, noBytes, err := scan.first()
	switch {
	case errors.Is(err, errNoRecord) && written.NoHeader:
		return 0, nil
	case errors.Is(err, errNoRecord) && noBytes:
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
	statement, places, drop, err := r.statement(file, written, scan.text.bigEndian || scan.skippedQuote, places, width)
	if err != nil {
		return 0, err
	}
	defer drop()
	duck.Trace(r.ctx, statement)

	// The scan and DuckDB read the file side by side. A malformed record
	// stops DuckDB; a failure of DuckDB's waits for the scan, which says
	// what of the file is wrong.
	ctx, cancel := context.WithCancelCause(r.ctx)
	defer cancel(nil)
	scanned := make(chan error, 1)
	go func() {
		err := scan.rest(ctx, width)
		if err != nil {
			cancel(err)
		}
		scanned <- err
	}()
	var records int64
	err = r.db.ReadText(ctx, statement, func(text *duck.TextRows) error {
		return r.records(ctx, to, text, &chunk{file: file.Name, places: places, first: scan.firstRow(), alone: width == 1}, &records)
	})
	malformed := <-scanned
	switch {
	case malformed != nil:
		return 0, malformed
	case err != nil:
		return 0, refused(file, scan, err)
	case records != scan.records:
		return 0, fmt.Errorf("could not be read faithfully: it holds %s, and DuckDB read %d", numtext.Count(scan.records, "record"), records)
	}
	return records, nil
}

// places are where the listed columns are in a data file, by its first
// record, and how many fields each of its records has. Empty fields at the
// end of a header name nothing, so a record need not have them, unless a
// column is found there by its position.
func (r *csvReader) places(first []field) (places []int, width int, err error) {
	if r.read.CSV.NoHeader {
		places, err = matchPlaces(r.read.Columns, len(first))
		return places, len(first), err
	}
	headers := make([]string, len(first))
	for i, h := range first {
		headers[i] = h.text
	}
	if err := r.read.noFileColumn(headers); err != nil {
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

// statement is the query that reads a data file's rows as text, with where
// each listed column is in its result. rewrite says that DuckDB would read
// the file wrongly as it stands: it is given a copy in UTF-8 that starts at
// the first record, which drop removes.
func (r *csvReader) statement(file DataFile, written CSVKeys, rewrite bool, places []int, width int) (statement string, at []int, drop func(), err error) {
	path, compressed, drop := file.Path, compression(file.Name), func() {}
	if rewrite {
		if path, err = r.rewritten(file, written); err != nil {
			return "", nil, nil, err
		}
		drop = func() { os.Remove(path) }
		written.Encoding, written.SkipRows, compressed = EncodingUTF8, 0, "none"
	}
	all := make([]string, width)
	for i := range all {
		all[i] = fmt.Sprintf("'c%d': 'VARCHAR'", i)
	}
	// Each column of the file is selected once, wherever the listed columns
	// that are found in it stand.
	var selected []string
	selectedAt := map[int]int{absent: absent}
	at = make([]int, len(places))
	for i, place := range places {
		if _, found := selectedAt[place]; !found {
			selectedAt[place] = len(selected)
			selected = append(selected, fmt.Sprintf("c%d", place))
		}
		at[i] = selectedAt[place]
	}
	if selected == nil {
		// The file lacks every column, each optional, and has its rows still.
		selected = []string{"c0"}
	}
	return fmt.Sprintf("SELECT %s FROM read_csv(%s, %s, columns = {%s})",
		strings.Join(selected, ", "), sqltext.String(path), written.options(compressed), strings.Join(all, ", ")), at, drop, nil
}

// rewritten writes a data file's text, from below the lines skip_rows passes
// over, as UTF-8 into DuckDB's temp directory, and returns its path. It ends
// where a byte is not in the file's encoding, which the scan of the file
// itself reports.
func (r *csvReader) rewritten(file DataFile, written CSVKeys) (path string, err error) {
	dir, err := r.db.TempDir(r.ctx)
	if err != nil {
		return "", err
	}
	in, err := openScan(r.ctx, file, written)
	if err != nil {
		return "", err
	}
	defer in.close()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("could not be copied for DuckDB to read: %w", err)
	}
	out, err := os.CreateTemp(dir, "scoot-csv-*.csv")
	if err != nil {
		return "", fmt.Errorf("could not be copied for DuckDB to read: %w", err)
	}
	_, err = io.Copy(out, untilDone{r.ctx, in.unread()})
	if errors.As(err, new(errEncoding)) || errors.As(err, new(errDamaged)) {
		err = nil
	}
	if err = errors.Join(err, out.Close()); err != nil {
		os.Remove(out.Name())
		return "", fmt.Errorf("could not be copied for DuckDB to read: %w", err)
	}
	return out.Name(), nil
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

// records reads the records of the open file from DuckDB's text. One
// goroutine takes the chunks and gives each to the goroutines that convert;
// this one hands the batches over in the order the chunks were taken, and
// counts into records those it has handed over. It returns when every chunk
// taken is converted, so none of DuckDB's text is held afterwards.
//
// Every chunk is as like says, but for its rows and the number of its first.
func (r *csvReader) records(ctx context.Context, to *tablefunc.Batches, text *duck.TextRows, like *chunk, records *int64) error {
	// taken holds the chunks in their order. Its length bounds how far the
	// taking runs ahead of DuckDB, and so the chunks and batches held here.
	taken := make(chan *chunk, r.converting)
	var takeErr error
	go func() {
		defer close(taken)
		first := like.first
		for {
			rows, err := text.Next()
			if rows == nil {
				takeErr = err
				return
			}
			c := &chunk{text: rows, file: like.file, places: like.places, first: first, alone: like.alone, done: make(chan struct{})}
			first += c.records()
			select {
			case r.work <- c:
				// A goroutine has the chunk and will convert it, so this
				// may wait for room: the batches before it are handed
				// over below whatever happens.
				taken <- c
			case <-ctx.Done():
				rows.Close()
				takeErr = context.Cause(ctx)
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

// refused is DuckDB's error of a data file in which the scan found nothing
// malformed.
func refused(file DataFile, scan *scan, err error) error {
	text := err.Error()
	if strings.Contains(text, "Maximum line size") {
		return fmt.Errorf("could not be read: record %d holds %s, and a record may hold 2,000,000 at most",
			scan.longestAt, numtext.Count(scan.longest, "byte"))
	}
	// DuckDB's text goes on with the row itself, which is not for a log, and
	// with settings of its own to try, which scoot does not have.
	for _, from := range []string{"Original Line", "Possible fixes"} {
		text, _, _ = strings.Cut(text, from)
	}
	text = strings.Join(strings.Fields(strings.ReplaceAll(text, file.Path, file.Name)), " ")
	return fmt.Errorf("could not be read: scoot finds nothing malformed in it, and DuckDB refuses it: %s", text)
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
