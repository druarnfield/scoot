package ssas

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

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
	// arrived is how many rows the reader has read from the server. It is
	// the reader's until read is closed.
	arrived int64
	// disagree is, for a column a chunk declares another type for than the
	// extract table has, the error a value in it is; nil for an attempt
	// that creates its table.
	disagree []error
	// selected is the select list of the DuckDB statement, and refusals
	// the errors it raises for a value that does not convert.
	selected string
	refusals []string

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
	// ended says the function saw the end of the rows, and late that err
	// is the error the rows ended in.
	ended, late bool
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
	return s.stage(ctx, db, duckTable, Staging{Names: names, Readings: read}, nil, true)
}

// Staging says how the columns of a statement are staged: under which
// names, and how a column is read or converted on its way. Each holds an
// entry for each of the statement's columns, in order.
type Staging struct {
	// Names are the columns' names in the extract table.
	Names []string
	// Readings say how a column that declares no type is read, as Stage
	// has them. It may be nil or short.
	Readings []Reading
	// Conversions hold, for a column whose type the pipeline overrides,
	// the type it declares; nil for any other column. It may be nil or
	// short, and only a chunked extract gives any.
	Conversions []*Conversion
}

// Conversion is the type a column override declares for a column of a
// chunked extract. Each chunk's statement converts a column the first chunk
// value's schema block declares a type for to it, so the extract table has
// the override's type whatever each chunk declares (SSAS spec #123, section
// 10). A column with no declared type is read as its Reading says, in every
// chunk, and is not converted here.
type Conversion struct {
	// Type is the type as a message names it, and DuckDB the DuckDB type
	// the column is converted to.
	Type, DuckDB string
}

// conversion is the column's conversion, or nil.
func (g Staging) conversion(i int) *Conversion {
	if i < len(g.Conversions) {
		return g.Conversions[i]
	}
	return nil
}

// stage is Stage when it creates the table, and otherwise inserts the
// statement's rows into the extract table that is already there. With a
// table to agree with, the statement's schema block is compared with that
// table's columns first: a later chunk's is, and so is the first chunk's
// when it is read again. Either way it is one DuckDB statement of its own,
// on a DuckDB connection of its own, which leaves none of its rows when it
// fails (ADR 0011).
func (s *Statement) stage(ctx context.Context, db *duck.DB, duckTable string, how Staging, into *extractTable, create bool) (staged int64, err error) {
	if s.staged || s.conn.statement != s {
		return 0, errors.New("ssas: the statement's rows are no longer there to stage")
	}
	s.staged = true
	// Whatever happens, the rows are not left open on the connection.
	defer s.Close()

	// The rows so far are the caller's to report. A statement that fails
	// leaves none of its rows, so it takes back the ones it counted: a
	// chunk that is read again is not counted twice.
	var counted atomic.Int64
	defer func() {
		if err != nil {
			duck.UncountRows(ctx, counted.Load())
		}
	}()

	// The DuckDB statement runs under both contexts: the caller's, and the
	// statement's own, which carries the time limit. Either ending stops
	// the other, so the socket is closed whichever it was.
	run, end := context.WithCancelCause(duck.CountRows(ctx, &counted))
	defer end(nil)
	defer context.AfterFunc(ctx, func() { s.stop(context.Cause(ctx)) })()
	defer context.AfterFunc(s.ctx, func() { end(context.Cause(s.ctx)) })()

	a, err := s.attempt(run, how, into)
	if err != nil {
		return 0, err
	}
	if err := register(run, db); err != nil {
		return 0, stopped(context.Cause(run), err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return 0, err
	}
	key := hex.EncodeToString(random[:])
	attempts.Store(key, a)
	defer attempts.Delete(key)

	conn, err := db.Conn(run)
	if err != nil {
		return 0, stopped(context.Cause(run), err)
	}
	defer conn.Close()
	does := "CREATE TABLE %s AS"
	if !create {
		does = "INSERT INTO %s"
	}
	go a.fill(s.rows)
	var n int64
	err = conn.QueryRowContext(run, fmt.Sprintf(does+" SELECT %s FROM %s('%s') WHERE %s",
		sqltext.DuckName(duckTable), a.selected, rowsFunction, key, duck.RowCounter)).Scan(&n)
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
	failed, ended, late := a.err, a.ended, a.late
	a.mu.Unlock()
	switch {
	case failed != nil && late:
		// The rows ended in error: said with how many had arrived.
		return 0, stopped(cause, s.conn.rowsFailure(failed, a.arrived))
	case failed != nil:
		// The function's own error, not DuckDB's wording of it.
		return 0, stopped(cause, failed)
	case err != nil:
		return 0, stopped(cause, a.refusal(err))
	case !ended:
		// DuckDB stopped asking before the rows ended: the table is short.
		if create {
			_, _ = db.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS "+sqltext.DuckName(duckTable))
		}
		return 0, errors.New("ssas: the DuckDB statement ended before the statement's rows did")
	}
	return n, nil
}

// extractTable is the extract table a later chunk's rows are inserted into:
// what its insert must agree with (SSAS spec #123, section 9).
type extractTable struct {
	// columns are those of the first chunk value's schema block, which
	// fixed the table's, and how says how they were staged.
	columns []xmla.Column
	how     Staging
	// first is the first chunk value.
	first ChunkValue
}

// declared is a column's declared type as a message names it.
func declared(col xmla.Column) string {
	if col.XSDType == "" {
		return "no declared type"
	}
	return col.XSDType
}

// agree compares the chunk's schema block with the extract table's columns,
// before its insert starts. The columns must be the same ones in the same
// order, by the names the server gave them: those are all a chunk's column
// has, so a message about a column that is not the table's gives the
// server's names. For each column it returns the kind the function hands
// DuckDB, and for a column the chunk declares another type for, the error
// that a value in it is, which names the column as the extract table does:
// the chunk may hold none. A column whose type the pipeline overrides is
// left out of the comparison: it is handed over as the chunk declares it,
// and DuckDB converts it in the chunk's statement.
func (t *extractTable) agree(columns []xmla.Column) (kinds []xmla.Kind, disagree []error, err error) {
	for i, col := range columns {
		if i >= len(t.columns) {
			return nil, nil, fmt.Errorf("the chunk's statement returned the column %s, which the first chunk value's, %s, did not: the first chunk value fixes the extract table's columns", col.Name, t.first)
		}
		if at := t.columns[i]; col.Name != at.Name {
			return nil, nil, fmt.Errorf("column %d of the chunk's statement is %s, and of the first chunk value's, %s, it is %s: the first chunk value fixes the extract table's columns", i+1, col.Name, t.first, at.Name)
		}
	}
	if len(columns) < len(t.columns) {
		return nil, nil, fmt.Errorf("the chunk's statement returned no column %s, which the first chunk value's, %s, did: the first chunk value fixes the extract table's columns", t.columns[len(columns)].Name, t.first)
	}
	kinds, disagree = make([]xmla.Kind, len(columns)), make([]error, len(columns))
	for i, col := range columns {
		at := t.columns[i]
		kinds[i] = col.Type
		if col.Type == at.Type || t.how.conversion(i) != nil {
			continue
		}
		kinds[i] = at.Type
		disagree[i] = fmt.Errorf("column %s is %s in the chunk and %s in the extract table, whose columns the first chunk value, %s, fixed. "+
			"A chunk may declare another type only for a column it holds no value in, and the server types a column with no value xsd:long: "+
			"declare the column's type under the pipeline's columns, or put first a chunk value that has data in it",
			t.how.Names[i], declared(col), declared(at), t.first)
	}
	return kinds, disagree, nil
}

// attempt is the state of one staging of the statement's rows, its columns
// staged as how says, into a new table or into the one that is there.
func (s *Statement) attempt(ctx context.Context, how Staging, into *extractTable) (*attempt, error) {
	columns := s.rows.Columns()
	kinds := make([]xmla.Kind, len(columns))
	for i, col := range columns {
		kinds[i] = col.Type
	}
	// The columns of the extract table: this statement's, or those of the
	// first chunk value's.
	table := columns
	var disagree []error
	if into != nil {
		var err error
		if kinds, disagree, err = into.agree(columns); err != nil {
			return nil, err
		}
		table = into.columns
	}
	names := how.Names
	if len(names) != len(columns) {
		return nil, fmt.Errorf("ssas: %d names for the statement's %d columns", len(names), len(columns))
	}
	a := &attempt{
		disagree: disagree,
		ctx:      ctx,
		queue:    make(chan rowBlock, queueDepth),
		// Every batch there can be at once: those waiting, the one the
		// reader fills and the one the function empties.
		free: make(chan []xmla.Value, queueDepth+2),
		stop: make(chan struct{}),
		read: make(chan struct{}),
	}
	var converted []string
	for i, col := range columns {
		var reading Reading
		info, ok := duckType(kinds[i])
		if kinds[i] == xmla.None {
			if i < len(how.Readings) {
				reading = how.Readings[i]
			}
			var err error
			if info, err = reading.duckType(); err != nil {
				return nil, fmt.Errorf("column %s cannot be read as %s: %w", names[i], reading, err)
			}
		} else if !ok {
			return nil, fmt.Errorf("column %s is %s, which is not staged", names[i], col.XSDType)
		}
		a.names = append(a.names, names[i])
		a.kinds = append(a.kinds, kinds[i])
		a.readings = append(a.readings, reading)
		a.columns = append(a.columns, duckdb.ColumnInfo{Name: names[i], T: info})
		// An overridden column the extract table's schema block declares
		// a type for is converted to the override's in the statement. A
		// value that does not convert fails it, with an error of scoot's
		// own that names the column and never holds the value.
		if to := how.conversion(i); to != nil && table[i].Type != xmla.None {
			q := sqltext.DuckName(names[i])
			refusal := fmt.Sprintf("column %s holds a value that does not convert to %s, the type the pipeline's columns declare for it", names[i], to.Type)
			// The error DuckDB raises opens with a mark that numbers the
			// refusal, which is how it is known again whatever DuckDB
			// writes around it and however it writes the name.
			mark := fmt.Sprintf(refusalMark, len(a.refusals))
			a.refusals = append(a.refusals, refusal)
			converted = append(converted, fmt.Sprintf("CASE WHEN %[1]s IS NOT NULL AND TRY_CAST(%[1]s AS %[2]s) IS NULL THEN error(%[3]s) ELSE CAST(%[1]s AS %[2]s) END AS %[1]s",
				q, to.DuckDB, sqltext.String(mark+refusal)))
		}
	}
	a.selected = "*"
	if converted != nil {
		a.selected = "* REPLACE (" + strings.Join(converted, ", ") + ")"
	}
	return a, nil
}

// refusal is the error of a DuckDB statement that failed with err: the
// attempt's own words when it was a value that does not convert, since
// DuckDB puts its own around them.
func (a *attempt) refusal(err error) error {
	for i, refusal := range a.refusals {
		if strings.Contains(err.Error(), fmt.Sprintf(refusalMark, i)) {
			return errors.New(refusal)
		}
	}
	return err
}

// refusalMark opens the error a statement raises for a value that does not
// convert: the number of the attempt's refusal, in a form no column name or
// type is written in.
const refusalMark = "scoot refusal #%d#: "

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
		a.arrived += int64(b.rows)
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
			a.mu.Lock()
			a.late = a.err == nil
			a.mu.Unlock()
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
		for row := range b.rows {
			if a.disagree != nil && a.disagree[col] != nil && b.values[row*width+col].Kind != xmla.Null {
				return a.disagree[col]
			}
		}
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
