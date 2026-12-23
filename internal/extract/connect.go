package extract

import (
	"context"
	"errors"
	"fmt"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// ConnectOptions say how a source is connected to.
type ConnectOptions struct {
	// Retry says a first connection that fails is tried again where the
	// kind retries its reads, as a run does. Without it the source is tried
	// once.
	Retry bool
	// Progress is told of each failed attempt that is tried again.
	Progress Progress
	// Warn, when set, is given a warning the connection makes.
	Warn func(format string, args ...any)
}

// Connect connects to a declared source: the one place a declaration becomes
// a source of its kind. db is the DuckDB its reads are staged in, and lookup
// resolves the source's connection values.
//
// The error is ErrLoginRefused or, but for a cancel, ErrUnreachable.
func Connect(ctx context.Context, db *duck.DB, src *project.Source, lookup project.Lookup, o ConnectOptions) (*Connection, error) {
	var (
		to  connected
		err error
	)
	switch {
	case src.Oracle != nil:
		to, err = connectOracle(ctx, db, src, lookup)
	case src.SQLServer != nil:
		to, err = connectSQLServer(ctx, db, src, lookup)
	case src.SSAS != nil:
		to, err = connectSSAS(ctx, db, src, lookup, o)
	default:
		err = fmt.Errorf("the source %s has no type", src.Name)
	}
	switch {
	case err == nil:
		return &Connection{source: to}, nil
	case ctx.Err() != nil || errors.Is(err, ErrLoginRefused):
		return nil, err
	}
	return nil, &failure{name: ErrUnreachable, err: err}
}

// Check tries a source once. The error is why it does not answer, or nil when
// it does; the note then says which setting is in force where the connection
// is not sure to be encrypted, for a kind that says so.
func Check(ctx context.Context, db *duck.DB, src *project.Source, lookup project.Lookup) (note string, err error) {
	conn, err := Connect(ctx, db, src, lookup, ConnectOptions{})
	if err != nil {
		return "", err
	}
	defer conn.Close()
	return conn.source.check(ctx)
}

// unresolved is the error of connection values that cannot be read, or nil.
func unresolved(problems []engine.Problem) error {
	if len(problems) == 0 {
		return nil
	}
	return errors.New(problems[0].Message)
}

// described is an open source query that holds nothing on its source: its
// columns came from metadata, and stage sends the one statement of the
// extract.
type described struct {
	cols  []source.Column
	stage func(ctx context.Context, duckTable string) (int64, error)
	after func(column source.Column, value string)
	from  func(column source.Column, period, written, from string) // PROTOTYPE (#259)
}

func (d *described) columns() []source.Column { return d.cols }

func (d *described) extract(ctx context.Context, duckTable string) (int64, error) {
	return d.stage(ctx, duckTable)
}

func (d *described) close() (reusable bool) { return true }

// catalogued is a source whose columns come from its metadata, for a source
// object of type O and for a query alike, and whose extract is then one
// statement: an Oracle or a SQL Server source.
type catalogued[O any] interface {
	TableColumns(ctx context.Context, object O) ([]source.Column, error)
	QueryColumns(ctx context.Context, statement string) ([]source.Column, error)
	Stage(ctx context.Context, duckTable string, object O, columns []source.Column) (int64, error)
	StageQuery(ctx context.Context, duckTable, statement string, columns []source.Column) (int64, error)
	// Filter is a WHERE clause put after what Stage and StageQuery send.
	// PROTOTYPE (#252).
	Filter(where string)
	Close()
}

// cataloguedSource is a connected source of that sort. parse reads a source object
// as written, and missing says an error of TableColumns is that there is no
// such object. note, when set, gives the note of Check.
type cataloguedSource[O any] struct {
	src     catalogued[O]
	parse   func(string) (O, error)
	missing func(error) bool
	note    func() string
	// after and wrap are the source's own SQL for a watermark.
	after func(column source.Column, value string) string
	wrap  func(sql string) string
	// from is the same for a window. PROTOTYPE (#259).
	from func(column source.Column, period, written, from string) string
}

// open reads the columns and holds nothing on the source. A query is
// described, never run: no row is read.
func (s *cataloguedSource[O]) open(ctx context.Context, q Query, _ Options) (opened, error) {
	after := func(column source.Column, value string) { s.src.Filter(s.after(column, value)) }
	from := func(column source.Column, period, written, first string) {
		s.src.Filter(s.from(column, period, written, first))
	}
	if q.Object == "" {
		if q.Watermark {
			q.Statement = s.wrap(q.Statement)
		}
		columns, err := s.src.QueryColumns(ctx, q.Statement)
		if err != nil {
			return nil, err
		}
		return &described{cols: columns, after: after, from: from, stage: func(ctx context.Context, duckTable string) (int64, error) {
			return s.src.StageQuery(ctx, duckTable, q.Statement, columns)
		}}, nil
	}
	object, err := s.parse(q.Object)
	if err != nil {
		return nil, err
	}
	columns, err := s.src.TableColumns(ctx, object)
	switch {
	case s.missing(err):
		return nil, &failure{name: ErrNoSuchObject, err: err}
	case err != nil:
		return nil, err
	}
	return &described{cols: columns, after: after, from: from, stage: func(ctx context.Context, duckTable string) (int64, error) {
		return s.src.Stage(ctx, duckTable, object, columns)
	}}, nil
}

// check has nothing left to ask: connecting asked a trivial query.
func (s *cataloguedSource[O]) check(context.Context) (string, error) {
	if s.note == nil {
		return "", nil
	}
	return s.note(), nil
}

func (s *cataloguedSource[O]) close() { s.src.Close() }
