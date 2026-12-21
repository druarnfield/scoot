package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// kind is the Go type a driver gives for a column, which fixes the DuckDB
// type the hand-off gives DuckDB for it.
type kind uint8

const (
	kString  kind = iota // VARCHAR
	kBytes               // BLOB
	kFloat64             // DOUBLE
	kFloat32             // FLOAT
	kInt64               // BIGINT
	kBool                // BOOLEAN
	kTime                // TIMESTAMP
)

func (k kind) duck() string {
	return [...]string{"VARCHAR", "BLOB", "DOUBLE", "FLOAT", "BIGINT", "BOOLEAN", "TIMESTAMP"}[k]
}

// kindOf maps a driver's name for a column type to its kind.
func kindOf(db, name string) (kind, error) {
	n := strings.ToUpper(name)
	if db == "ora" {
		switch {
		case n == "NUMBER":
			return kString, nil // go-ora gives every NUMBER as exact text
		case n == "IBDOUBLE", n == "BINARY_DOUBLE":
			return kFloat64, nil
		case n == "IBFLOAT", n == "BINARY_FLOAT":
			return kFloat32, nil
		case n == "DATE", strings.HasPrefix(n, "TIMESTAMP"):
			return kTime, nil
		case n == "CHAR", n == "NCHAR", n == "LONGVARCHAR", n == "LONG", n == "OCICLOBLOCATOR", n == "VARCHAR2", n == "NVARCHAR2", n == "CLOB", n == "NCLOB":
			return kString, nil
		case n == "RAW", n == "LONGRAW", n == "OCIBLOBLOCATOR", n == "LONG RAW", n == "BLOB":
			return kBytes, nil
		}
		return 0, fmt.Errorf("go-ora column type %q has no kind here", name)
	}
	switch n {
	case "BIGINT", "INT", "SMALLINT", "TINYINT":
		return kInt64, nil
	case "BIT":
		return kBool, nil
	case "DECIMAL", "NUMERIC", "MONEY", "SMALLMONEY":
		return kString, nil // go-mssqldb gives a decimal as text bytes
	case "FLOAT", "REAL":
		return kFloat64, nil
	case "NVARCHAR", "NCHAR", "VARCHAR", "CHAR", "NTEXT", "TEXT":
		return kString, nil
	case "DATETIME2", "DATETIME", "DATE", "SMALLDATETIME":
		return kTime, nil
	case "VARBINARY", "BINARY":
		return kBytes, nil
	}
	return 0, fmt.Errorf("go-mssqldb column type %q has no kind here", name)
}

// column is one column of a batch. Only the slice of its kind is used.
type column struct {
	null []bool
	str  []string
	byt  [][]byte
	f64  []float64
	f32  []float32
	i64  []int64
	bl   []bool
	tm   []time.Time
	// Packed strings (ticket #193): a string or bytes column's values end to
	// end in buf, row r ending at end[r]. No Go string or slice a value.
	buf []byte
	end []uint32
}

// packed is whether string and bytes columns are kept packed.
var packed bool

// span is row r's bytes in a packed column.
func (c *column) span(r int) []byte {
	start := uint32(0)
	if r > 0 {
		start = c.end[r-1]
	}
	return c.buf[start:c.end[r]]
}

func (b *batch) reset() {
	b.n = 0
	for i := range b.cols {
		b.cols[i].buf = b.cols[i].buf[:0]
	}
}

// batch is up to cap rows, a column at a time.
type batch struct {
	n    int
	cols []column
}

func newBatch(kinds []kind, size int) *batch {
	b := &batch{cols: make([]column, len(kinds))}
	for i, k := range kinds {
		c := &b.cols[i]
		c.null = make([]bool, size)
		switch k {
		case kString, kBytes:
			if packed {
				c.end = make([]uint32, size)
			} else if k == kString {
				c.str = make([]string, size)
			} else {
				c.byt = make([][]byte, size)
			}
		case kFloat64:
			c.f64 = make([]float64, size)
		case kFloat32:
			c.f32 = make([]float32, size)
		case kInt64:
			c.i64 = make([]int64, size)
		case kBool:
			c.bl = make([]bool, size)
		case kTime:
			c.tm = make([]time.Time, size)
		}
	}
	return b
}

// put writes one row of driver values at the batch's end.
func (b *batch) put(kinds []kind, row []driver.Value) error {
	r := b.n
	for i, v := range row {
		c := &b.cols[i]
		if v == nil {
			c.null[r] = true
			continue
		}
		c.null[r] = false
		ok := true
		switch kinds[i] {
		case kString:
			switch x := v.(type) {
			case string:
				c.str[r] = x
			case []byte:
				c.str[r] = string(x)
			default:
				ok = false
			}
		case kBytes:
			c.byt[r], ok = v.([]byte)
		case kFloat64:
			switch x := v.(type) {
			case float64:
				c.f64[r] = x
			case float32:
				c.f64[r] = float64(x)
			default:
				ok = false
			}
		case kFloat32:
			c.f32[r], ok = v.(float32)
		case kInt64:
			c.i64[r], ok = v.(int64)
		case kBool:
			c.bl[r], ok = v.(bool)
		case kTime:
			c.tm[r], ok = v.(time.Time)
		}
		if !ok {
			return fmt.Errorf("column %d: a %T where kind %s was expected", i+1, v, kinds[i].duck())
		}
	}
	b.n++
	return nil
}

// stream is the rows of one or more driver statements on their way out:
// reader goroutines fill batches and put them on one bounded queue.
type stream struct {
	names []string
	kinds []kind
	size  int // rows a batch
	queue chan *batch
	free  chan *batch
	// ready is closed once names and kinds are known, or the open failed.
	ready chan struct{}
	once  sync.Once
	rows  atomic.Int64

	mu  sync.Mutex
	err error
}

func (s *stream) fail(err error) {
	s.mu.Lock()
	if s.err == nil && err != nil {
		s.err = err
	}
	s.mu.Unlock()
}

func (s *stream) failure() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

func (s *stream) get() *batch {
	select {
	case b := <-s.free:
		b.reset()
		return b
	default:
		return newBatch(s.kinds, s.size)
	}
}

func (s *stream) recycle(b *batch) {
	select {
	case s.free <- b:
	default:
	}
}

// opener opens one statement on its own connection and calls read with its
// columns, their driver type names and a function that fetches the next row
// into dest (io.EOF at the end).
type opener func(ctx context.Context, query string, read func(names, types []string, next func(dest []driver.Value) error) error) error

// rawOpener reads the driver's own rows under Conn.Raw, with no Scan.
func rawOpener(conn *sql.Conn) opener {
	return func(ctx context.Context, query string, read func(names, types []string, next func(dest []driver.Value) error) error) error {
		return conn.Raw(func(dc any) error {
			var rows driver.Rows
			if q, ok := dc.(driver.QueryerContext); ok {
				var err error
				if rows, err = q.QueryContext(ctx, query, nil); err != nil {
					return err
				}
			} else {
				// go-mssqldb queries only through a statement.
				p, ok := dc.(driver.ConnPrepareContext)
				if !ok {
					return errors.New("the driver connection cannot query")
				}
				stmt, err := p.PrepareContext(ctx, query)
				if err != nil {
					return err
				}
				defer stmt.Close()
				sq, ok := stmt.(driver.StmtQueryContext)
				if !ok {
					return errors.New("the driver statement cannot query")
				}
				if rows, err = sq.QueryContext(ctx, nil); err != nil {
					return err
				}
			}
			defer rows.Close()
			names := rows.Columns()
			types := make([]string, len(names))
			tn, ok := rows.(driver.RowsColumnTypeDatabaseTypeName)
			if !ok {
				return errors.New("the driver's rows do not name their column types")
			}
			for i := range names {
				types[i] = tn.ColumnTypeDatabaseTypeName(i)
			}
			return read(names, types, rows.Next)
		})
	}
}

// sqlOpener reads through database/sql: Scan into a row of any.
func sqlOpener(conn *sql.Conn) opener {
	return func(ctx context.Context, query string, read func(names, types []string, next func(dest []driver.Value) error) error) error {
		rows, err := conn.QueryContext(ctx, query)
		if err != nil {
			return err
		}
		defer rows.Close()
		names, err := rows.Columns()
		if err != nil {
			return err
		}
		cts, err := rows.ColumnTypes()
		if err != nil {
			return err
		}
		types := make([]string, len(names))
		for i, ct := range cts {
			types[i] = ct.DatabaseTypeName()
		}
		vals := make([]any, len(names))
		ptrs := make([]any, len(names))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		err = read(names, types, func(dest []driver.Value) error {
			if !rows.Next() {
				if err := rows.Err(); err != nil {
					return err
				}
				return io.EOF
			}
			if err := rows.Scan(ptrs...); err != nil {
				return err
			}
			for i, v := range vals {
				dest[i] = v
			}
			return nil
		})
		return err
	}
}

// mode is what a reader does with each row.
type mode int

const (
	modeQueue   mode = iota // fill batches and queue them for a hand-off
	modeBatches             // fill batches and drop them
	modeDiscard             // fetch and drop
)

// start runs one reader goroutine a query and closes the queue when the
// last one ends. db names the driver, for kindOf.
func (s *stream) start(ctx context.Context, db string, opens []opener, queries []string, m mode) {
	var wg sync.WaitGroup
	for i := range opens {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := opens[i](ctx, queries[i], func(names, types []string, next func(dest []driver.Value) error) error {
				kinds := make([]kind, len(names))
				for c := range names {
					k, err := kindOf(db, types[c])
					if err != nil {
						return fmt.Errorf("column %s: %w", names[c], err)
					}
					kinds[c] = k
				}
				s.once.Do(func() {
					s.names, s.kinds = names, kinds
					close(s.ready)
				})
				dest := make([]driver.Value, len(names))
				var b *batch
				if m != modeDiscard {
					b = s.get()
				}
				var n int64
				defer func() { s.rows.Add(n) }()
				for {
					if err := next(dest); err == io.EOF {
						break
					} else if err != nil {
						return err
					}
					n++
					if m == modeDiscard {
						continue
					}
					if err := b.put(kinds, dest); err != nil {
						return err
					}
					if b.n == s.size {
						if m == modeBatches {
							b.n = 0
							continue
						}
						select {
						case s.queue <- b:
						case <-ctx.Done():
							return context.Cause(ctx)
						}
						b = s.get()
					}
				}
				if m == modeQueue && b.n > 0 {
					select {
					case s.queue <- b:
					case <-ctx.Done():
						return context.Cause(ctx)
					}
				}
				return nil
			})
			s.fail(err)
			s.once.Do(func() { close(s.ready) })
		}()
	}
	go func() {
		wg.Wait()
		close(s.queue)
	}()
}

func newStream(size, depth int) *stream {
	return &stream{size: size, queue: make(chan *batch, depth), free: make(chan *batch, depth+2), ready: make(chan struct{})}
}
