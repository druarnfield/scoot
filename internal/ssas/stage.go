package ssas

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"

	"github.com/duckdb/duckdb-go/v2"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/xmla"
)

// The table function (ADR 0010). It is the engine's own: its one argument
// is the key of an attempt, a name made at random for one Stage call and
// forgotten when that call returns, so no statement but the one Stage runs
// can call it.
const rowsFunction = "scoot_ssas_rows"

// blockRows is how many rows the reader hands over at once, one DuckDB
// vector, and queueDepth how many such batches may wait for DuckDB. They
// are fixed: memory in Go follows the batches in flight, never the size of
// the result (SSAS spec #123, section 8).
const (
	blockRows  = 2048
	queueDepth = 4
)

// attempts are the Stage calls in flight, by key. An attempt's state lives
// here and not in the function's bind callback, which DuckDB calls more
// than once for a statement: every bind of one key is given the same
// attempt.
var attempts sync.Map // string -> *attempt

// attempt is one statement's rows on their way into DuckDB.
type attempt struct {
	ctx   context.Context
	names []string
	kinds []xmla.Kind
	// readings holds, for a column of kind xmla.None, how its cells are
	// read.
	readings []Reading
	columns  []duckdb.ColumnInfo
	// written is how many rows the function has handed DuckDB.
	written int

	// queue carries the batches from the reader goroutine to the function.
	// It is bounded, so a slow DuckDB slows the reader, and closed after
	// the last batch.
	queue chan rowBlock
	// free returns the batches the function has emptied to the reader.
	free chan []xmla.Value
	// stop is closed when the DuckDB statement has ended.
	stop chan struct{}
	// read is closed when the reader goroutine has returned.
	read chan struct{}

	mu sync.Mutex
	// err is why the function failed its statement.
	err error
	// ended says the function saw the end of the rows.
	ended bool
}

// rowBlock is a batch: up to blockRows rows, value after value, a row at a time.
type rowBlock struct {
	values []xmla.Value
	rows   int
	// err is the error that ended the statement after these rows.
	err error
}

// duckType is the DuckDB type a column of a kind is staged as: the table of
// the SSAS spec #123, section 10. It reports false for a kind with none.
func duckType(kind xmla.Kind) (duckdb.TypeInfo, bool) {
	var (
		info duckdb.TypeInfo
		err  error
	)
	switch kind {
	case xmla.Int:
		info, err = duckdb.NewTypeInfo(duckdb.TYPE_BIGINT)
	case xmla.Float:
		info, err = duckdb.NewTypeInfo(duckdb.TYPE_DOUBLE)
	case xmla.Decimal:
		info, err = duckdb.NewDecimalInfo(decimalWidth, decimalScale)
	case xmla.String:
		info, err = duckdb.NewTypeInfo(duckdb.TYPE_VARCHAR)
	case xmla.Time:
		info, err = duckdb.NewTypeInfo(duckdb.TYPE_TIMESTAMP)
	case xmla.Bool:
		info, err = duckdb.NewTypeInfo(duckdb.TYPE_BOOLEAN)
	default:
		return nil, false
	}
	return info, err == nil
}

// register makes the table function known to the DuckDB, once.
func register(ctx context.Context, db *duck.DB) error {
	return db.Once(rowsFunction, func() error {
		conn, err := db.Conn(ctx)
		if err != nil {
			return err
		}
		defer conn.Close()
		key, err := duckdb.NewTypeInfo(duckdb.TYPE_VARCHAR)
		if err != nil {
			return err
		}
		err = duckdb.RegisterTableUDF(conn, rowsFunction, duckdb.ChunkTableFunction{
			Config: duckdb.TableFunctionConfig{Arguments: []duckdb.TypeInfo{key}},
			BindArguments: func(_ map[string]any, args ...any) (duckdb.ChunkTableSource, error) {
				if len(args) == 1 {
					if key, ok := args[0].(string); ok {
						if a, found := attempts.Load(key); found {
							return a.(*attempt), nil
						}
					}
				}
				return nil, errors.New(rowsFunction + " is scoot's own: it reads the rows of the statement scoot is staging, and nothing else can call it")
			},
		})
		if err != nil {
			return fmt.Errorf("register %s: %w", rowsFunction, err)
		}
		return nil
	})
}

// Stage reads the statement's rows into a new DuckDB table, as one DuckDB
// statement, and returns how many it read. The table's columns are the
// statement's in its order, under the names given, each as the DuckDB type
// of its declared type. A column that declares none is read as read says,
// which holds a Reading for each of the statement's columns in order and
// may be nil or short: a column with none is read as a double. A cell that
// does not fit its reading fails the statement, naming the column, the row
// and the cell's type. A statement
// that ends in error, even after its last row, fails the DuckDB statement
// and leaves no table. The rows so far are counted into the context's
// counter (duck.CountRows). A statement is staged once.
func (s *Statement) Stage(ctx context.Context, db *duck.DB, duckTable string, names []string, read []Reading) (int64, error) {
	if s.staged || s.conn.statement != s {
		return 0, errors.New("ssas: the statement's rows are no longer there to stage")
	}
	s.staged = true
	// Whatever happens, the rows are not left open on the connection.
	defer s.Close()

	// The DuckDB statement runs under both contexts: the caller's, and the
	// statement's own, which carries the time limit. Either ending stops
	// the other, so the socket is closed whichever it was.
	run, end := context.WithCancelCause(ctx)
	defer end(nil)
	defer context.AfterFunc(ctx, func() { s.stop(context.Cause(ctx)) })()
	defer context.AfterFunc(s.ctx, func() { end(context.Cause(s.ctx)) })()

	a, err := s.attempt(run, names, read)
	if err != nil {
		return 0, err
	}
	if err := register(ctx, db); err != nil {
		return 0, err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return 0, err
	}
	key := hex.EncodeToString(random[:])
	attempts.Store(key, a)
	defer attempts.Delete(key)

	go a.fill(s.rows)
	var n int64
	err = db.QueryRowContext(run, fmt.Sprintf("CREATE TABLE %s AS SELECT * FROM %s('%s') WHERE %s",
		sqltext.DuckName(duckTable), rowsFunction, key, duck.RowCounter)).Scan(&n)
	// Why the statement was stopped, if it was: read before the reader is.
	cause := context.Cause(run)

	// The DuckDB statement has ended. A reader still at work has nobody to
	// read for: it is stopped, where it waits on the queue or on the
	// server, and waited for.
	close(a.stop)
	select {
	case <-a.read:
	default:
		s.stop(nil)
		<-a.read
	}
	a.mu.Lock()
	failed, ended := a.err, a.ended
	a.mu.Unlock()
	switch {
	case failed != nil:
		// The function's own error, not DuckDB's wording of it.
		return 0, stopped(cause, failed)
	case err != nil:
		return 0, stopped(cause, err)
	case !ended:
		// DuckDB stopped asking before the rows ended: the table is short.
		_, _ = db.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS "+sqltext.DuckName(duckTable))
		return 0, errors.New("ssas: the DuckDB statement ended before the statement's rows did")
	}
	return n, nil
}

// attempt is the state of one staging of the statement's rows, its columns
// under these names, its undeclared columns read as read says.
func (s *Statement) attempt(ctx context.Context, names []string, read []Reading) (*attempt, error) {
	if len(names) != len(s.columns) {
		return nil, fmt.Errorf("ssas: %d names for the statement's %d columns", len(names), len(s.columns))
	}
	a := &attempt{
		ctx:   ctx,
		queue: make(chan rowBlock, queueDepth),
		// Every batch there can be at once: those waiting, the one the
		// reader fills and the one the function empties.
		free: make(chan []xmla.Value, queueDepth+2),
		stop: make(chan struct{}),
		read: make(chan struct{}),
	}
	for i, col := range s.rows.Columns() {
		var reading Reading
		info, ok := duckType(col.Type)
		if col.Type == xmla.None {
			if i < len(read) {
				reading = read[i]
			}
			var err error
			if info, err = reading.duckType(); err != nil {
				return nil, fmt.Errorf("column %s cannot be read as %s: %w", names[i], reading, err)
			}
		} else if !ok {
			return nil, fmt.Errorf("column %s is %s, which is not staged", names[i], col.XSDType)
		}
		a.names = append(a.names, names[i])
		a.kinds = append(a.kinds, col.Type)
		a.readings = append(a.readings, reading)
		a.columns = append(a.columns, duckdb.ColumnInfo{Name: names[i], T: info})
	}
	return a, nil
}

// fill is the reader goroutine: it reads the rows a batch at a time and
// puts each batch on the queue, waiting while the queue is full.
func (a *attempt) fill(rows *xmla.Rows) {
	defer close(a.read)
	defer close(a.queue)
	width := len(a.kinds)
	for {
		var b rowBlock
		select {
		case b.values = <-a.free:
		default:
			b.values = make([]xmla.Value, blockRows*width)
		}
		for b.rows < blockRows && rows.Next() {
			copy(b.values[b.rows*width:], rows.Row())
			b.rows++
		}
		last := b.rows < blockRows
		if last {
			b.err = rows.Err()
		}
		select {
		case a.queue <- b:
		case <-a.stop:
			return
		}
		if last {
			return
		}
	}
}

// ColumnInfos, Cardinality and Init make the attempt the function's source.
func (a *attempt) ColumnInfos() []duckdb.ColumnInfo { return a.columns }

func (a *attempt) Cardinality() *duckdb.CardinalityInfo { return nil }

func (a *attempt) Init() {}

// FillChunk hands DuckDB the next batch. It runs on a DuckDB thread, and
// watches the context while it waits on the queue.
func (a *attempt) FillChunk(chunk duckdb.DataChunk) error {
	for {
		var (
			b    rowBlock
			more bool
		)
		select {
		case b, more = <-a.queue:
		case <-a.ctx.Done():
			return a.fail(context.Cause(a.ctx))
		}
		if !more {
			a.mu.Lock()
			a.ended = true
			a.mu.Unlock()
			return chunk.SetSize(0)
		}
		if b.err != nil {
			// The rows before the error go with it: the statement fails.
			return a.fail(b.err)
		}
		if b.rows == 0 {
			continue
		}
		if err := a.write(chunk, b); err != nil {
			return a.fail(err)
		}
		a.written += b.rows
		select {
		case a.free <- b.values:
		default:
		}
		return chunk.SetSize(b.rows)
	}
}

// fail records why the function failed its statement.
func (a *attempt) fail(err error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.err == nil {
		a.err = err
	}
	return a.err
}

// write puts a batch's values into the chunk's vectors.
func (a *attempt) write(chunk duckdb.DataChunk, b rowBlock) error {
	width := len(a.kinds)
	for col, kind := range a.kinds {
		if kind == xmla.None {
			reading := a.readings[col]
			for row := range b.rows {
				if err := reading.set(chunk, col, row, &b.values[row*width+col]); err != nil {
					return fmt.Errorf("column %s, row %d: %w", a.names[col], a.written+row+1, err)
				}
			}
			continue
		}
		for row := range b.rows {
			if err := setValue(chunk, col, row, kind, &b.values[row*width+col]); err != nil {
				return fmt.Errorf("column %s: %w", a.names[col], err)
			}
		}
	}
	return nil
}
