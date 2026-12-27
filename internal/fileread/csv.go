package fileread

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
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
// in the file's order, and converts every field. It is the reader of one
// tablefunc.Run.
type csvReader struct {
	ctx     context.Context
	cancel  context.CancelCauseFunc
	db      *duck.DB
	read    Read
	columns []*conversion.Column

	// next is the file to open next, and the rest are of the open one.
	next    int
	file    DataFile
	rows    *sql.Rows
	record  int64
	started time.Time
	fields  []sql.NullString
	into    []any

	mu     sync.Mutex
	closed bool
}

// Read adds rows until the batch is full or the file set has ended. Only at
// the set's end, with every file read, does a value that did not fit fail
// the read.
func (r *csvReader) Read(b *tablefunc.Batch) (bool, error) {
	for _, c := range r.columns {
		c.NextBatch()
	}
	for !b.Full() {
		if r.rows == nil {
			if r.next == len(r.read.Files) {
				return false, misfits(r.read.Files, r.read.Columns, r.columns)
			}
			if err := r.open(r.read.Files[r.next]); err != nil {
				return false, err
			}
			r.next++
		}
		if !r.rows.Next() {
			if err := r.finish(); err != nil {
				return false, err
			}
			continue
		}
		if err := r.rows.Scan(r.into...); err != nil {
			return false, r.failed(err)
		}
		r.record++
		at := conversion.Place{Record: r.record}
		for i, c := range r.columns {
			if field := r.fields[i]; field.Valid {
				c.Field([]byte(field.String), at)
			} else {
				c.Null()
			}
			hand(b, i, c)
		}
		b.Add()
	}
	return true, nil
}

// open reads a file's header and starts the read of its records.
func (r *csvReader) open(file DataFile) error {
	if err := r.ctx.Err(); err != nil {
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
	selected := make([]string, len(places))
	for i, at := range places {
		selected[i] = fmt.Sprintf("c%d", at)
	}
	statement := fmt.Sprintf("SELECT %s FROM read_csv(%s, %s, columns = {%s})",
		strings.Join(selected, ", "), sqltext.String(file.Path), csvOptions, strings.Join(all, ", "))
	duck.Trace(r.ctx, statement)
	rows, err := r.db.QueryContext(r.ctx, statement)
	if err != nil {
		r.file = file
		return r.failed(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		rows.Close()
		return errors.New("the read was stopped")
	}
	r.file, r.rows, r.record, r.started = file, rows, 0, time.Now()
	r.fields = make([]sql.NullString, len(places))
	r.into = make([]any, len(places))
	for i := range r.fields {
		r.into[i] = &r.fields[i]
	}
	for _, c := range r.columns {
		c.From(file.Name)
	}
	return nil
}

// finish ends the read of the open file, at its last record or where DuckDB
// stopped.
func (r *csvReader) finish() error {
	err := r.rows.Err()
	r.mu.Lock()
	r.rows.Close()
	r.rows = nil
	r.mu.Unlock()
	if err != nil {
		return r.failed(err)
	}
	if r.read.FileFinished != nil {
		r.read.FileFinished(Finished{File: r.file.Name, Rows: r.record, Bytes: r.file.Size, Took: time.Since(r.started)})
	}
	return nil
}

// failed is DuckDB's error of the open file, by the file's name. A read
// that was stopped fails with why.
func (r *csvReader) failed(err error) error {
	if r.ctx.Err() != nil {
		return context.Cause(r.ctx)
	}
	text := strings.ReplaceAll(err.Error(), r.file.Path, r.file.Name)
	// What follows advises settings of DuckDB's, which scoot does not have.
	if at := strings.Index(text, "Possible fixes"); at >= 0 {
		text = text[:at]
	}
	text = strings.Join(strings.Fields(text), " ")
	return fmt.Errorf("the data file %s could not be read after record %d: %s", r.file.Name, r.record, text)
}

// Stop ends the read of the open file: its statement is cancelled.
func (r *csvReader) Stop() { r.cancel(errors.New("the read was stopped")) }

// close releases the open file's statement, if the read ended with one.
func (r *csvReader) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	if r.rows != nil {
		r.rows.Close()
		r.rows = nil
	}
}
