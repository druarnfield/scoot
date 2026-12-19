package ssas

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
)

// Chunk is one chunk of an extract: its chunk value, and the statement with
// that value at the placeholder.
type Chunk struct {
	Value     ChunkValue
	Statement string
}

// Chunked is an extract read in chunks (ADR 0011, and the SSAS spec #123,
// section 9). Each chunk is its own DuckDB statement on its own DuckDB
// connection: the first chunk value's creates the extract table, and the
// rest insert into it, several at once. A chunk that fails, fails the
// extract.
type Chunked struct {
	// Chunks are in the author's order, and are started in it. There is at
	// least one.
	Chunks []Chunk
	// Connections is the most XMLA connections held at once, the one the
	// first chunk is read on among them.
	Connections int
	// TimeLimit is the time limit of each chunk's statement, from when it
	// is sent until its last row is read: the limit Connection.Query takes.
	TimeLimit time.Duration
	// Open opens another connection to the source.
	Open func(ctx context.Context) (*Connection, error)
	// Finished is told of each chunk that finished: its rows, and how long
	// its statement took. It may be called from several goroutines.
	Finished func(value ChunkValue, rows int64, took time.Duration)
}

// ChunkError is why an extract failed, and the chunk value it failed on.
type ChunkError struct {
	Value ChunkValue
	Err   error
}

func (e *ChunkError) Error() string { return fmt.Sprintf("chunk value %s: %v", e.Value, e.Err) }
func (e *ChunkError) Unwrap() error { return e.Err }

// Begin sends the first chunk value's statement and returns once its schema
// block is read: it is the one whose columns the extract table has, and the
// one `plan` reads the columns of.
func (c *Chunked) Begin(ctx context.Context, conn *Connection) (*Statement, error) {
	first := c.Chunks[0]
	st, err := conn.Query(ctx, first.Statement, c.TimeLimit)
	if err != nil {
		return nil, &ChunkError{Value: first.Value, Err: err}
	}
	return st, nil
}

// Stage reads every chunk into a new DuckDB table and returns how many rows
// it read. first is what Begin returned, and how says how its columns are
// staged, which is how every chunk's are: under the same names, a column
// with no declared type read the same way, and a column the pipeline
// overrides, which the comparison of a chunk's schema block with the
// extract table skips, converted to the override's type in each chunk's
// statement. Its rows are read to their end,
// which creates the table, before any other chunk starts; the others are
// then read up to Connections at a time, each connection reading one chunk
// after another. The first chunk to fail cancels those in flight, and the
// error names its chunk value; the table is then whatever the chunks that
// finished left in it, and is the caller's to drop.
func (c *Chunked) Stage(ctx context.Context, first *Statement, db *duck.DB, duckTable string, how Staging) (int64, error) {
	table := &extractTable{columns: first.rows.Columns(), how: how, first: c.Chunks[0].Value}
	rows, err := first.stage(ctx, db, duckTable, how, nil)
	if err != nil {
		return 0, &ChunkError{Value: c.Chunks[0].Value, Err: err}
	}
	c.finished(c.Chunks[0].Value, rows, first.sent)

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var (
		total   atomic.Int64
		next    atomic.Int64
		once    sync.Once
		failure error
		readers sync.WaitGroup
	)
	total.Store(rows)
	fail := func(chunk Chunk, err error) {
		once.Do(func() {
			failure = &ChunkError{Value: chunk.Value, Err: err}
			cancel(errors.New("another chunk failed"))
		})
	}
	for reader := range min(max(c.Connections, 1), len(c.Chunks)-1) {
		conn := first.conn
		if reader > 0 {
			conn = nil // opened when there is a chunk for it
		}
		readers.Go(func() {
			opened := conn == nil
			defer func() {
				if opened && conn != nil {
					conn.Close()
				}
			}()
			for ctx.Err() == nil {
				i := int(next.Add(1))
				if i >= len(c.Chunks) {
					return
				}
				chunk := c.Chunks[i]
				if conn == nil {
					var err error
					if conn, err = c.Open(ctx); err != nil {
						fail(chunk, err)
						return
					}
				}
				n, err := c.read(ctx, conn, chunk, db, duckTable, table)
				if err != nil {
					fail(chunk, err)
					return
				}
				total.Add(n)
			}
		})
	}
	readers.Wait()
	if failure != nil {
		return 0, failure
	}
	if err := context.Cause(ctx); err != nil {
		return 0, err
	}
	return total.Load(), nil
}

// read reads one chunk after the first into the extract table.
func (c *Chunked) read(ctx context.Context, conn *Connection, chunk Chunk, db *duck.DB, duckTable string, table *extractTable) (int64, error) {
	st, err := conn.Query(ctx, chunk.Statement, c.TimeLimit)
	if err != nil {
		return 0, err
	}
	rows, err := st.stage(ctx, db, duckTable, table.how, table)
	if err != nil {
		return 0, err
	}
	c.finished(chunk.Value, rows, st.sent)
	return rows, nil
}

func (c *Chunked) finished(value ChunkValue, rows int64, sent time.Time) {
	if c.Finished != nil {
		c.Finished(value, rows, time.Since(sent))
	}
}
