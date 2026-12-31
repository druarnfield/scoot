package extract

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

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
	switch src.Type {
	case project.SourceOracle:
		to, err = connectOracle(ctx, db, src, lookup)
	case project.SourceSQLServer:
		to, err = connectSQLServer(ctx, db, src, lookup)
	case project.SourceSSAS:
		to, err = connectSSAS(ctx, db, src, lookup, o)
	case project.SourceLocal:
		to, err = connectLocal(ctx, db, src, lookup)
	case project.SourceSFTP:
		to, err = connectSFTP(ctx, db, src, lookup)
	case project.SourceFTP:
		to, err = connectFTP(ctx, db, src, lookup)
	case project.SourceS3:
		to, err = connectS3(ctx, db, src, lookup)
	case "":
		err = fmt.Errorf("the source %s has no type", src.Name)
	default:
		err = &project.UnnamedKindError{Switch: "the connection", Kind: src.Type}
	}
	switch {
	case err == nil:
		if files, ok := to.(*fileSource); ok {
			files.lookup = lookup
		}
		return &Connection{source: to}, nil
	case ctx.Err() != nil || errors.Is(err, ErrLoginRefused):
		return nil, err
	}
	return nil, &failure{name: ErrUnreachable, err: err}
}

// Checked is what Check found of a source that answered.
type Checked struct {
	// Note says which setting is in force where the connection is not sure
	// to be encrypted, for a kind that says so, and what else its kind has
	// to say of the server; empty when it has nothing.
	Note string
	// AgeUnknown is why the age of a data file cannot be told from the
	// source's listing, so that no pipeline can declare settled_for on it;
	// empty where it can, and for a source with no data files.
	AgeUnknown string
}

// Check tries a source once. The error is why it does not answer, or nil when
// it does.
func Check(ctx context.Context, db *duck.DB, src *project.Source, lookup project.Lookup) (Checked, error) {
	conn, err := Connect(ctx, db, src, lookup, ConnectOptions{})
	if err != nil {
		return Checked{}, err
	}
	defer conn.Close()
	var out Checked
	if out.Note, err = conn.source.check(ctx); err != nil {
		return Checked{}, err
	}
	if files, ok := conn.source.(*fileSource); ok {
		out.AgeUnknown = files.ageUnknown
	}
	return out, nil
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
	from  []source.Column
	stage func(ctx context.Context, duckTable string) (int64, error)
}

func (d *described) columns() []source.Column { return d.from }

func (d *described) extract(ctx context.Context, duckTable string) (int64, error) {
	return d.stage(ctx, duckTable)
}

func (d *described) close() (reusable bool) { return true }

// describedSelect is a described source query whose SELECT scoot generates, a
// table's or the one around a query, so it can be told where to start, to
// name fewer columns and to read ranges of one. send sends that SELECT, of
// the columns it is given.
type describedSelect struct {
	from  []source.Column
	send  func(ctx context.Context, duckTable string, columns []source.Column, start *source.Start) (int64, error)
	start *source.Start
}

func (d *describedSelect) columns() []source.Column { return d.from }

func (d *describedSelect) extract(ctx context.Context, duckTable string) (int64, error) {
	return d.send(ctx, duckTable, d.from, d.start)
}

func (d *describedSelect) close() (reusable bool) { return true }

func (d *describedSelect) startAt(start source.Start) { d.start = &start }

func (d *describedSelect) readOnly(names []string) error {
	var only []source.Column
	for _, name := range names {
		if !slices.ContainsFunc(d.from, func(c source.Column) bool { return strings.EqualFold(c.Name, name) }) {
			return fmt.Errorf("the source query has no column %s", name)
		}
	}
	for _, c := range d.from {
		if slices.ContainsFunc(names, func(name string) bool { return strings.EqualFold(c.Name, name) }) {
			only = append(only, c)
		}
	}
	d.from = only
	return nil
}

func (d *describedSelect) alsoRead(ranges []source.Range) error {
	if d.start == nil {
		return errors.New("the source query starts nowhere, so it reads every row: there is no range to read as well")
	}
	d.start.Also = append(d.start.Also, ranges...)
	return nil
}

// catalogued is a source whose columns come from its metadata, for a source
// object of type O and for a query alike, and whose extract is then one
// statement: an Oracle or a SQL Server source.
type catalogued[O any] interface {
	TableColumns(ctx context.Context, object O) ([]source.Column, error)
	QueryColumns(ctx context.Context, statement string) ([]source.Column, error)
	Stage(ctx context.Context, duckTable string, object O, columns []source.Column, start *source.Start) (int64, error)
	// StageQuery sends the query as written, and StageQueryFrom as the source of
	// a SELECT of the columns given, which may be some of the query's, from the
	// start when one is given. CheckQueryFrom says why the
	// source does not take the query so; empty when it does.
	StageQuery(ctx context.Context, duckTable, statement string, columns []source.Column) (int64, error)
	StageQueryFrom(ctx context.Context, duckTable, statement string, columns []source.Column, start *source.Start) (int64, error)
	CheckQueryFrom(ctx context.Context, statement string, columns []source.Column) (problem string, err error)
	Close()
}

// cataloguedSource is a connected source of that sort. parse reads a source object
// as written, and missing says an error of TableColumns is that there is no
// such object. note, when set, gives the note of Check.
type cataloguedSource[O any] struct {
	src     catalogued[O]
	parse   func(string) (O, error)
	missing func(error) bool
	note    func(context.Context) (string, error)
}

// open reads the columns and holds nothing on the source. A query is
// described, never run: no row is read.
func (s *cataloguedSource[O]) open(ctx context.Context, q Query, _ Options) (opened, error) {
	if q.Object == "" {
		columns, err := s.src.QueryColumns(ctx, q.Statement)
		if err != nil {
			return nil, err
		}
		if q.Startable {
			return s.openStartable(ctx, q.Statement, columns)
		}
		return &described{from: columns, stage: func(ctx context.Context, duckTable string) (int64, error) {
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
	return &describedSelect{from: columns, send: func(ctx context.Context, duckTable string, columns []source.Column, start *source.Start) (int64, error) {
		return s.src.Stage(ctx, duckTable, object, columns, start)
	}}, nil
}

// openStartable opens a query that can be told where to start. It is refused
// here, on the first run as on any other, when it cannot be the source of a
// SELECT.
func (s *cataloguedSource[O]) openStartable(ctx context.Context, statement string, columns []source.Column) (opened, error) {
	switch problem, err := s.src.CheckQueryFrom(ctx, statement, columns); {
	case err != nil:
		return nil, err
	case problem != "":
		return nil, &UnwrappableQueryError{problem: problem}
	}
	return &describedSelect{from: columns, send: func(ctx context.Context, duckTable string, columns []source.Column, start *source.Start) (int64, error) {
		return s.src.StageQueryFrom(ctx, duckTable, statement, columns, start)
	}}, nil
}

// check has nothing left to ask: connecting asked a trivial query.
func (s *cataloguedSource[O]) check(ctx context.Context) (string, error) {
	if s.note == nil {
		return "", nil
	}
	return s.note(ctx)
}

func (s *cataloguedSource[O]) close() { s.src.Close() }
