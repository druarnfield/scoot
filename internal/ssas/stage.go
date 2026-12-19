package ssas

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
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
	ctx     context.Context
	names   []string
	kinds   []xmla.Kind
	columns []duckdb.ColumnInfo
	// disagree is, for a column a chunk declares another type for than the
	// extract table has, the error a value in it is; nil for an attempt
	// that creates its table.
	disagree []error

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
// statement's, each as the DuckDB type of its declared type. A statement
// that ends in error, even after its last row, fails the DuckDB statement
// and leaves no table. The rows so far are counted into the context's
// counter (duck.CountRows). A statement is staged once.
func (s *Statement) Stage(ctx context.Context, db *duck.DB, duckTable string) (int64, error) {
	return s.stage(ctx, db, duckTable, nil)
}

// stage is Stage, or with a table the statement's rows are inserted into
// the extract table that is already there: as one DuckDB statement of its
// own, on a DuckDB connection of its own, which leaves none of its rows
// when it fails (ADR 0011).
func (s *Statement) stage(ctx context.Context, db *duck.DB, duckTable string, into *extractTable) (int64, error) {
	if s.staged || s.conn.statement != s {
		return 0, errors.New("ssas: the statement's rows are no longer there to stage")
	}
	s.staged = true
	// Whatever happens, the rows are not left open on the connection.
	defer s.Close()
	if s.limit > 0 {
		// The limit runs from when the statement was sent, and takes in the
		// time DuckDB spends taking the rows.
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadlineCause(ctx, s.sent.Add(s.limit), &TimeLimitError{Limit: s.limit})
		defer cancel()
	}

	a, err := s.attempt(ctx, into)
	if err != nil {
		return 0, err
	}
	if err := register(ctx, db); err != nil {
		return 0, cancelled(ctx, err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return 0, err
	}
	key := hex.EncodeToString(random[:])
	attempts.Store(key, a)
	defer attempts.Delete(key)

	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, cancelled(ctx, err)
	}
	defer conn.Close()
	does := "CREATE TABLE %s AS"
	if into != nil {
		does = "INSERT INTO %s"
	}
	go a.fill(s.rows)
	var n int64
	err = conn.QueryRowContext(ctx, fmt.Sprintf(does+" SELECT * FROM %s('%s') WHERE %s",
		sqltext.DuckName(duckTable), rowsFunction, key, duck.RowCounter)).Scan(&n)

	// The DuckDB statement has ended. A reader still at work has nobody to
	// read for: it is stopped, where it waits on the queue or on the
	// server, and waited for.
	close(a.stop)
	select {
	case <-a.read:
	default:
		s.conn.socket.abort()
		<-a.read
	}
	a.mu.Lock()
	failed, ended := a.err, a.ended
	a.mu.Unlock()
	switch {
	case failed != nil:
		// The function's own error, not DuckDB's wording of it.
		return 0, cancelled(ctx, failed)
	case err != nil:
		return 0, cancelled(ctx, err)
	case !ended:
		// DuckDB stopped asking before the rows ended: the table is short.
		if into == nil {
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
	// fixed the table's.
	columns []xmla.Column
	// overridden are the columns the pipeline overrides, by name ignoring
	// case. The comparison skips them.
	overridden []string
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
// order. For each column it returns the kind the function hands DuckDB, and
// for a column the chunk declares another type for, the error that a value
// in it is: the chunk may hold none. An overridden column is left out of
// the comparison: it is handed over as the chunk declares it, and DuckDB
// converts it in the chunk's statement.
func (t *extractTable) agree(columns []xmla.Column) (kinds []xmla.Kind, disagree []error, err error) {
	for i, col := range columns {
		if i >= len(t.columns) {
			return nil, nil, fmt.Errorf("the chunk has the column %s, which the extract table has not: the first chunk value, %s, fixed its columns", col.Name, t.first)
		}
		if at := t.columns[i]; col.Name != at.Name {
			return nil, nil, fmt.Errorf("column %d of the chunk is %s, and of the extract table %s: the first chunk value, %s, fixed its columns", i+1, col.Name, at.Name, t.first)
		}
	}
	if len(columns) < len(t.columns) {
		return nil, nil, fmt.Errorf("the chunk has no column %s, which the extract table has: the first chunk value, %s, fixed its columns", t.columns[len(columns)].Name, t.first)
	}
	kinds, disagree = make([]xmla.Kind, len(columns)), make([]error, len(columns))
	for i, col := range columns {
		at := t.columns[i]
		kinds[i] = col.Type
		if col.Type == at.Type || slices.ContainsFunc(t.overridden, func(name string) bool { return strings.EqualFold(name, col.Name) }) {
			continue
		}
		kinds[i] = at.Type
		disagree[i] = fmt.Errorf("column %s is %s in the chunk and %s in the extract table, whose columns the first chunk value, %s, fixed. "+
			"A chunk may declare another type only for a column it holds no value in, and the server types a column with no value xsd:long: "+
			"declare the column's type under the pipeline's columns, or put first a chunk value that has data in it",
			col.Name, declared(col), declared(at), t.first)
	}
	return kinds, disagree, nil
}

// attempt is the state of one staging of the statement's rows.
func (s *Statement) attempt(ctx context.Context, into *extractTable) (*attempt, error) {
	columns := s.rows.Columns()
	kinds := make([]xmla.Kind, len(columns))
	for i, col := range columns {
		kinds[i] = col.Type
	}
	var disagree []error
	if into != nil {
		var err error
		if kinds, disagree, err = into.agree(columns); err != nil {
			return nil, err
		}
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
	for i, col := range columns {
		info, ok := duckType(kinds[i])
		if !ok {
			declared := col.XSDType
			if declared == "" {
				declared = "of no declared type"
			}
			return nil, fmt.Errorf("column %s is %s, which is not staged", col.Name, declared)
		}
		a.names = append(a.names, col.Name)
		a.kinds = append(a.kinds, kinds[i])
		a.columns = append(a.columns, duckdb.ColumnInfo{Name: col.Name, T: info})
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
			if err := setValue(chunk, col, row, kind, &b.values[row*width+col]); err != nil {
				return fmt.Errorf("column %s: %w", a.names[col], err)
			}
		}
	}
	return nil
}
