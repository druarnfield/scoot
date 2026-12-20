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
// rest insert into it, several at once. A chunk that fails is read again,
// twice, on a new connection each time, when another attempt can cure its
// failure; a chunk that fails all the same fails the extract.
//
// An extract that is not chunked is read as one chunk: it is Whole.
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
	// Whole says the extract is not chunked: its one chunk is the statement
	// as written and has no chunk value, so no error and no retry names
	// one, and Finished is not told of it.
	Whole bool
	// Once says a failed attempt at the first chunk value's schema block is
	// not tried again: `plan` reads it once.
	Once bool
	// Retried, when set, is told of each failed attempt that is tried
	// again, when it fails. It may be called from several goroutines.
	Retried func(Retry)
	// Finished is told of each chunk that finished: its rows, and how long
	// its statement took. It may be called from several goroutines.
	Finished func(value ChunkValue, rows int64, took time.Duration)

	// first counts the attempts at the first chunk, from Begin on.
	first *tries
}

// ChunkError is why an extract failed, and the chunk value it failed on.
type ChunkError struct {
	Value ChunkValue
	Err   error
}

func (e *ChunkError) Error() string { return fmt.Sprintf("chunk value %s: %v", e.Value, e.Err) }
func (e *ChunkError) Unwrap() error { return e.Err }

// failure is the error of the extract when this chunk failed with err.
func (c *Chunked) failure(chunk Chunk, err error) error {
	if c.Whole {
		return err
	}
	return &ChunkError{Value: chunk.Value, Err: err}
}

// tries starts the count of the attempts at a chunk.
func (c *Chunked) tries(chunk Chunk) *tries {
	t := &tries{retried: c.Retried}
	if !c.Whole {
		t.value = &chunk.Value
	}
	return t
}

// Begin sends the first chunk value's statement and returns once its schema
// block is read: it is the one whose columns the extract table has, and the
// one `plan` reads the columns of. An attempt that fails is tried again as
// any attempt at a chunk is, unless Once, and the attempts it took to open
// the connection count with it.
func (c *Chunked) Begin(ctx context.Context, conn *Connection) (*Statement, error) {
	first := c.Chunks[0]
	c.first = c.tries(first)
	c.first.failed = conn.failed
	st, err := conn.Query(ctx, first.Statement, c.TimeLimit)
	for err != nil && !c.Once && c.first.again(ctx, err) {
		if err = conn.Reopen(ctx); err == nil {
			st, err = conn.Query(ctx, first.Statement, c.TimeLimit)
		}
	}
	if err != nil {
		return nil, c.failure(first, c.first.spent(err))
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
// after another. A failed attempt at a chunk leaves none of its rows, and
// the chunk is read again while the others carry on. The first chunk to
// fail for good cancels those in flight, and the error names its chunk
// value; the table is then whatever the chunks that finished left in it,
// and is the caller's to drop.
func (c *Chunked) Stage(ctx context.Context, first *Statement, db *duck.DB, duckTable string, how Staging) (int64, error) {
	table := &extractTable{columns: first.rows.Columns(), how: how, first: c.Chunks[0].Value}
	if c.first == nil {
		c.first = c.tries(c.Chunks[0])
	}
	sent := first.sent
	rows, err := first.stage(ctx, db, duckTable, how, nil, true)
	for err != nil && c.first.again(ctx, err) {
		// Read again, the first chunk still creates the table, and its
		// columns must be the ones the table was decided to have.
		sent = time.Now()
		rows, err = c.read(ctx, first.conn, true, c.Chunks[0], db, duckTable, table, true)
	}
	if err != nil {
		return 0, c.failure(c.Chunks[0], c.first.spent(err))
	}
	c.finished(c.Chunks[0].Value, rows, sent)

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
			failure = c.failure(chunk, err)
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
				tries := c.tries(chunk)
				for fresh := false; ; {
					var (
						n   int64
						err error
					)
					if conn == nil {
						conn, err = c.Open(ctx)
					}
					if err == nil {
						sent := time.Now()
						if n, err = c.read(ctx, conn, fresh, chunk, db, duckTable, table, false); err == nil {
							c.finished(chunk.Value, n, sent)
							total.Add(n)
							break
						}
					}
					if !tries.again(ctx, err) {
						fail(chunk, tries.spent(err))
						return
					}
					// Every retry is on a new connection.
					fresh = conn != nil
				}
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

// read is one attempt at a chunk: its statement is sent, on the connection
// opened afresh when the attempt is a retry, and its rows are read into the
// extract table, which the attempt creates when it is the first chunk's.
func (c *Chunked) read(ctx context.Context, conn *Connection, fresh bool, chunk Chunk, db *duck.DB, duckTable string, table *extractTable, create bool) (int64, error) {
	if fresh {
		if err := conn.Reopen(ctx); err != nil {
			return 0, err
		}
	}
	st, err := conn.Query(ctx, chunk.Statement, c.TimeLimit)
	if err != nil {
		return 0, err
	}
	return st.stage(ctx, db, duckTable, table.how, table, create)
}

func (c *Chunked) finished(value ChunkValue, rows int64, sent time.Time) {
	if c.Finished != nil && !c.Whole {
		c.Finished(value, rows, time.Since(sent))
	}
}
