// Package tablefunc is the one hand-off of rows read in Go into DuckDB, for
// every source kind that reads them (ADR 0015, superseding ADR 0010 for the
// hand-off). It knows no driver: a kind's reader decodes each value once
// into a typed column of a Batch, and Run lands the rows with one DuckDB
// statement, CREATE TABLE … AS SELECT <stage expressions> FROM the function.
//
// What it promises a kind: an error from the reader at any point, even after
// the last row, fails the DuckDB statement and leaves no extract table; and
// columns it cannot stage are refused before any DuckDB statement starts.
// Batch size and queue depth are fixed, and are not settings.
//
// A kind is a Reader, which fills one batch at a time as its driver gives it
// rows, or a Filler, which fills several at once on goroutines of its own
// and hands them over in order. Either way DuckDB is given one batch at a
// time, by one thread.
package tablefunc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	mapping "github.com/duckdb/duckdb-go-bindings"
	"github.com/duckdb/duckdb-go/v2"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// The function's name. Its one argument is the key of a Run, a name made at
// random for that call and forgotten when it returns, so no statement but
// the one Run sends can call it.
const rowsFunction = "scoot_rows"

// batchRows is how many rows a batch holds, one DuckDB vector, and
// queueDepth how many batches may wait for DuckDB. Memory in Go follows the
// batches in flight, never the size of the result.
const (
	batchRows  = 2048
	queueDepth = 4
)

// Kind is the type of a column at the seam, and so of its vector.
type Kind int

const (
	// Integer is a BIGINT.
	Integer Kind = iota
	// Double is a DOUBLE.
	Double
	// Decimal is a DECIMAL(Precision,Scale), set as a count of its
	// smallest units.
	Decimal
	// Text is a VARCHAR.
	Text
	// Bytes is a BLOB.
	Bytes
	// Boolean is a BOOLEAN.
	Boolean
	// Timestamp is a TIMESTAMP, set as microseconds.
	Timestamp
)

// String names the kind.
func (k Kind) String() string {
	switch k {
	case Integer:
		return "integer"
	case Double:
		return "double"
	case Decimal:
		return "decimal"
	case Text:
		return "text"
	case Bytes:
		return "bytes"
	case Boolean:
		return "boolean"
	case Timestamp:
		return "timestamp"
	}
	return fmt.Sprintf("kind %d", int(k))
}

// Column is one column the function returns: its name and its kind.
type Column struct {
	Name string
	Kind Kind
	// Precision and Scale are a Decimal's.
	Precision, Scale int
}

// Valid says whether the function can return the column, and if not, why.
func (c Column) Valid() error {
	_, err := c.typeInfo()
	return err
}

func (c Column) typeInfo() (duckdb.TypeInfo, error) {
	switch c.Kind {
	case Integer:
		return duckdb.NewTypeInfo(duckdb.TYPE_BIGINT)
	case Double:
		return duckdb.NewTypeInfo(duckdb.TYPE_DOUBLE)
	case Decimal:
		if c.Precision < 1 || c.Precision > 38 || c.Scale < 0 || c.Scale > c.Precision {
			return nil, fmt.Errorf("a decimal(%d,%d) has no DuckDB type: the precision is 1 to 38 and the scale 0 to the precision", c.Precision, c.Scale)
		}
		return duckdb.NewDecimalInfo(uint8(c.Precision), uint8(c.Scale))
	case Text:
		return duckdb.NewTypeInfo(duckdb.TYPE_VARCHAR)
	case Bytes:
		return duckdb.NewTypeInfo(duckdb.TYPE_BLOB)
	case Boolean:
		return duckdb.NewTypeInfo(duckdb.TYPE_BOOLEAN)
	case Timestamp:
		return duckdb.NewTypeInfo(duckdb.TYPE_TIMESTAMP)
	}
	return nil, errors.New("no column is of " + c.Kind.String())
}

// Reader is a kind's side of the hand-off: it reads its source's rows into
// batches. Read runs on a goroutine of its own, one call at a time.
type Reader interface {
	// Read adds rows to b until b is full or the rows have ended, and
	// reports whether more may follow. An error, with the rows or after
	// the last, fails the DuckDB statement; Run returns it as it is.
	Read(b *Batch) (more bool, err error)
	// Stop makes a Read in progress, or the next, return soon. Run calls
	// it, from another goroutine, when the DuckDB statement has ended and
	// the reader has not: nobody is reading for it. Unblocking the driver
	// is the kind's work.
	Stop()
}

// Filler is a kind's side of the hand-off when it fills its batches on
// goroutines of its own, several at once: a kind whose rows are all there to
// be decoded, as a data file's are, and not one that waits on a driver for
// each.
type Filler interface {
	// Fill takes empty batches, fills them and hands each over, in the
	// order of the rows, until the rows have ended. It runs on a goroutine
	// of its own. An error, with the rows or after the last, fails the
	// DuckDB statement; RunFilled returns it as it is.
	Fill(to *Batches) error
	// Stop makes a Fill in progress return soon, as a Reader's does.
	Stop()
}

// Batches is where a Filler takes its batches from and hands them over.
type Batches struct{ a *attempt }

// Empty is a batch of no rows, to fill. Any goroutine may call it. A batch
// that is not handed over is simply dropped.
func (q *Batches) Empty() *Batch {
	var b *Batch
	select {
	case b = <-q.a.free:
		b.reset()
	default:
		b = newBatch(q.a.columns)
	}
	b.prepare(q.a)
	return b
}

// Hand gives DuckDB a batch: its rows follow those of every batch handed
// before it. It waits while the queue is full, which is what slows a filler
// down to DuckDB's pace, and reports false when the DuckDB statement has
// ended and no batch is wanted: the filler stops. One goroutine at a time
// may call it. The batch is not the filler's afterwards.
func (q *Batches) Hand(b *Batch) bool {
	b.seal()
	select {
	case q.a.queue <- b:
		return true
	default:
	}
	// SPIKE (#433): the queue is full; how long for is counted.
	started := time.Now()
	defer func() { spent.blocked.Add(int64(time.Since(started))) }()
	select {
	case q.a.queue <- b:
		return true
	case <-q.a.stop:
		return false
	}
}

// oneAtATime is a Reader as a Filler: it fills one batch at a time.
type oneAtATime struct{ Reader }

func (r oneAtATime) Fill(to *Batches) error {
	for {
		b := to.Empty()
		more, err := r.Read(b)
		if err != nil {
			return err
		}
		if !to.Hand(b) || !more {
			return nil
		}
	}
}

// Statement is the DuckDB statement Run sends.
type Statement struct {
	// Table is the extract table.
	Table string
	// Insert adds the rows to the table that is there, where Run would
	// otherwise create it.
	Insert bool
	// Select is the select list over the function's columns: the stage
	// expressions. Empty is "*".
	Select string
}

// ErrEndedEarly is the error of a DuckDB statement that stopped asking for
// rows before the reader's had ended. It leaves no table and no rows, as any
// other failure does.
var ErrEndedEarly = errors.New("the DuckDB statement ended before the source's rows did")

// Run lands the reader's rows, of these columns, with one DuckDB statement on
// a DuckDB connection of its own, and returns how many rows it landed. The
// rows are counted into the context's counter (duck.CountRows) as DuckDB
// sees them.
//
// An error of the reader's is returned as it is. When the context ended
// first the error is its cause, or holds it (errors.Is); the statement fails and leaves no
// table, or for an insert none of its rows. Any other error is DuckDB's.
// Columns the function cannot return are refused before any statement.
//
// The statement is a DuckDB transaction of its own, committed once Run has
// read how many rows it landed. So a cancel that comes when DuckDB has already
// finished is either a success with the table or an error without it.
func Run(ctx context.Context, db *duck.DB, st Statement, columns []Column, r Reader) (int64, error) {
	return RunFilled(ctx, db, st, columns, oneAtATime{r})
}

// RunFilled is Run for a kind that fills its batches itself, several at
// once. Everything Run promises holds.
func RunFilled(ctx context.Context, db *duck.DB, st Statement, columns []Column, r Filler) (int64, error) {
	if len(columns) == 0 {
		return 0, errors.New("tablefunc: a statement of no columns")
	}
	infos := make([]duckdb.ColumnInfo, len(columns))
	for i, col := range columns {
		info, err := col.typeInfo()
		if err != nil {
			return 0, fmt.Errorf("column %s: %w", col.Name, err)
		}
		infos[i] = duckdb.ColumnInfo{Name: col.Name, T: info}
	}
	if err := register(ctx, db); err != nil {
		return 0, err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return 0, err
	}
	key := hex.EncodeToString(random[:])
	a := newAttempt(ctx, columns, infos)
	attempts.Store(key, a)
	defer attempts.Delete(key)
	defer a.dropTypes()

	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	// DuckDB would commit the statement by itself as it ends, and a cancel
	// that came before its count was read would then be an error with the
	// table there. The transaction is not the context's to end, so nothing
	// but this function decides which it is.
	tx, err := conn.BeginTx(context.WithoutCancel(ctx), nil)
	if err != nil {
		return 0, err
	}

	does := "CREATE TABLE %s AS"
	if st.Insert {
		does = "INSERT INTO %s"
	}
	selected := st.Select
	if selected == "" {
		selected = "*"
	}
	go a.filled(r)
	var n int64
	err = tx.QueryRowContext(ctx, fmt.Sprintf(does+" SELECT %s FROM %s('%s') WHERE %s",
		sqltext.DuckName(st.Table), selected, rowsFunction, key, duck.RowCounter)).Scan(&n)

	// The statement has ended. A reader still at work has nobody to read
	// for: it is stopped and waited for.
	close(a.stop)
	select {
	case <-a.read:
	default:
		r.Stop()
		<-a.read
	}
	a.letGo()
	if err := a.outcome(err); err != nil {
		if undo := tx.Rollback(); undo != nil {
			return 0, fmt.Errorf("%w (and DuckDB could not undo the statement: %w)", err, undo)
		}
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}

// outcome is why the attempt failed, or nil, once its statement has ended
// with err.
func (a *attempt) outcome(err error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case a.err != nil:
		return a.err
	case err != nil && a.ctx.Err() != nil:
		// The context ended the statement before the function saw it, or
		// ended after it and before its count was read.
		return fmt.Errorf("%w: %w", context.Cause(a.ctx), err)
	case err != nil:
		return err
	case !a.ended:
		return ErrEndedEarly
	}
	return nil
}

// attempts are the Run calls in flight, by key. An attempt's state lives
// here and not in the function's bind callback, which DuckDB calls more than
// once for a statement: every bind of one key is given the same attempt.
var attempts sync.Map // string -> *attempt

// register makes the function known to the DuckDB, once.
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
				return nil, errors.New(rowsFunction + " is scoot's own: it reads the rows of the source scoot is extracting, and nothing else can call it")
			},
		})
		if err != nil {
			return fmt.Errorf("register %s: %w", rowsFunction, err)
		}
		return nil
	})
}

// attempt is one Run's rows on their way into DuckDB.
type attempt struct {
	ctx     context.Context
	columns []Column
	infos   []duckdb.ColumnInfo

	// queue carries the batches from the reader goroutine to the function.
	// It is bounded, so a slow DuckDB slows the reader, and closed after
	// the last batch.
	queue chan *Batch
	// free returns the batches the function has emptied to the reader.
	free chan *Batch
	// stop is closed when the DuckDB statement has ended.
	stop chan struct{}
	// read is closed when the reader goroutine has returned.
	read chan struct{}

	mu sync.Mutex
	// err is why the function failed its statement.
	err error
	// ended says the function saw the end of the rows.
	ended bool

	// SPIKE (#433), candidate B: the columns' DuckDB types, and the chunk
	// the function's output last pointed at.
	types []mapping.LogicalType
	last  mapping.DataChunk

	// SPIKE (#433): where the bulk write joins a column's long values. Only
	// the function's thread uses it.
	long []byte
}

func newAttempt(ctx context.Context, columns []Column, infos []duckdb.ColumnInfo) *attempt {
	var types []mapping.LogicalType
	if writeMode == "direct" {
		types = directTypes(columns)
	}
	return &attempt{
		ctx: ctx, columns: columns, infos: infos, types: types,
		queue: make(chan *Batch, queueDepth),
		// Every batch there can be at once: those waiting, the one the
		// reader fills and the one the function empties.
		free: make(chan *Batch, queueDepth+2),
		stop: make(chan struct{}),
		read: make(chan struct{}),
	}
}

// fill is the reader goroutine: it has the reader fill a batch at a time and
// puts each on the queue, waiting while the queue is full.
func (a *attempt) fill(r Reader) { a.filled(oneAtATime{r}) }

// filled is the filler goroutine. The filler's error goes on the queue as a
// batch of its own, after the rows it handed over.
func (a *attempt) filled(r Filler) {
	defer close(a.read)
	defer close(a.queue)
	to := &Batches{a}
	if err := r.Fill(to); err != nil {
		b := to.Empty()
		b.err = err
		to.Hand(b)
	}
}

// ColumnInfos, Cardinality and Init make the attempt the function's source.
func (a *attempt) ColumnInfos() []duckdb.ColumnInfo { return a.infos }

func (a *attempt) Cardinality() *duckdb.CardinalityInfo { return nil }

func (a *attempt) Init() {}

// FillChunk hands DuckDB the next batch. It runs on a DuckDB thread, and
// watches the context while it waits on the queue.
func (a *attempt) FillChunk(chunk duckdb.DataChunk) error {
	for {
		var (
			b    *Batch
			more bool
		)
		select {
		case b, more = <-a.queue:
		default:
			// SPIKE (#433): no batch is ready; how long for is counted.
			waited := time.Now()
			select {
			case b, more = <-a.queue:
				spent.starved.Add(int64(time.Since(waited)))
			case <-a.ctx.Done():
				return a.fail(context.Cause(a.ctx))
			}
		}
		if !more {
			a.mu.Lock()
			a.ended = true
			a.mu.Unlock()
			return chunk.SetSize(0)
		}
		if b.err != nil {
			// The rows before the error go with it: the statement fails.
			b.release()
			return a.fail(b.err)
		}
		if b.rows == 0 {
			b.release()
			continue
		}
		started := time.Now()
		if err := a.write(chunk, b); err != nil {
			return a.fail(err)
		}
		spent.write.Add(int64(time.Since(started)))
		spent.rows.Add(int64(b.rows))
		spent.batches.Add(1)
		// DuckDB has the rows: the batch lets go of their text now, not when
		// it is filled again, or every batch waiting on the free list would
		// hold a batch of rows already written.
		rows := b.rows
		b.reset()
		select {
		case a.free <- b:
		default:
		}
		return chunk.SetSize(rows)
	}
}

// fail records why the function failed its statement: the first reason.
func (a *attempt) fail(err error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.err == nil {
		a.err = err
	}
	return a.err
}

// write puts a batch's vectors into the chunk's.
func (a *attempt) write(chunk duckdb.DataChunk, b *Batch) error {
	switch {
	case b.d.on:
		return a.writeDirect(&chunk, b)
	case writeMode == "bulk":
		return a.writeBulk(&chunk, b)
	}
	for col := range b.cols {
		v := &b.cols[col]
		var err error
		for row := range b.rows {
			if v.null[row] {
				err = chunk.SetValue(col, row, nil)
			} else {
				switch v.kind {
				case Integer:
					err = duckdb.SetChunkValue(chunk, col, row, v.ints[row])
				case Double:
					err = duckdb.SetChunkValue(chunk, col, row, v.floats[row])
				case Decimal:
					if v.wide != nil && v.wide[row] != nil {
						err = duckdb.SetChunkValue(chunk, col, row, v.wide[row])
					} else {
						err = duckdb.SetChunkValue(chunk, col, row, v.ints[row])
					}
				case Text:
					err = duckdb.SetChunkValue(chunk, col, row, v.texts[row])
				case Bytes:
					err = duckdb.SetChunkValue(chunk, col, row, v.bytes[row])
				case Boolean:
					err = duckdb.SetChunkValue(chunk, col, row, v.bools[row])
				case Timestamp:
					// The binding takes a timestamp only as a Go time; in
					// UTC its microseconds are the ones set.
					err = duckdb.SetChunkValue(chunk, col, row, time.UnixMicro(v.ints[row]).UTC())
				}
			}
			if err != nil {
				return fmt.Errorf("column %s: %w", a.columns[col].Name, err)
			}
		}
	}
	return nil
}
