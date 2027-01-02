// Package extract is the one interface to a source, whatever its kind (ADR
// 0012): Oracle, SQL Server, SSAS and file sources all sit behind it, and
// nothing outside it tells them apart.
//
// A source fills a named extract table and says how many rows it read; no
// row that is loaded crosses the interface. The order is the same for every kind: Connect,
// open a source query, which gives its columns, then extract from it or
// close it. A plan is open, read the columns, close. Cancel is the context
// alone.
//
// An opened source query may be told to start at a value of one of its
// columns before it is extracted, where the kind can add a filter to what it
// sends: an SSAS source cannot. A statement has to be opened as Startable for
// it, since it is then sent in another way.
//
// A source query whose SELECT scoot generates, the read of a source object or
// of a statement opened as Startable, may also be told to read only some of
// its columns, and ranges of the start's column besides the rows from the
// start. An SSAS source offers neither.
//
// A source query over data files may also be asked about its files before it
// is extracted: their hashes, their footers, whether one gives a row, and to
// read only some of them (files.go, parquet.go). And what one file holds may
// be asked for as Go values, for scoot preview and scoot suggest to show a
// person (preview.go): nothing of that is loaded. Any other source query
// answers with an error.
//
// Two things are left room for and not built. A preview of a table or a
// statement is the same read with a row limit, one more field of Options.
// Browsing what a source holds is a capability a kind may lack.
package extract

import (
	"context"
	"errors"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/ssas"
)

// Query is a source query: a source object as written, a statement as
// written, or the data files a pipeline picks and how it reads them. The
// rest are extras, which a kind that has no use for them ignores.
type Query struct {
	// Exactly one of Object, Statement and Files is set.
	Object    string
	Statement string
	// Files is set by a pipeline that reads data files.
	Files *Files
	// Startable says the statement can be told where to start: an Oracle or a
	// SQL Server source then sends it as the source of a SELECT, whether or not
	// it is told, and opening one that cannot be sent so is an
	// UnwrappableQueryError. Otherwise it is sent as written. A source object
	// can always be told.
	Startable bool

	// Language is the statement's language, for a kind that has several.
	Language string
	// Rename is the extract column's name for a column, by the source's
	// name for it.
	Rename map[string]string
	// Overrides are the column overrides of the target, for a source that
	// does not say every column's type.
	Overrides []definition.Override
	// Chunks says the statement is read in chunks; nil when it is not.
	Chunks *Chunks
}

// Chunks says where the chunk values of a chunked read come from: Values,
// each of the type named, or the values statement that returns them.
type Chunks struct {
	Type      string
	Values    []string
	Statement string
}

// Options say how a source query is read. A zero Options reads it whole.
type Options struct {
	// TimeLimit is the read's own time limit; zero leaves it to the kind.
	// Only an SSAS source has one: an Oracle or SQL Server read is
	// unlimited and does not look at it.
	TimeLimit time.Duration
	// Once says nothing that fails while the source query is opened is
	// tried again: a plan asks once. The listing of a file source whose
	// connection was lost is the exception: a plan's connection stands idle
	// between two pipelines, and may have died meanwhile.
	Once bool
	// ColumnsOnly says no row of the source query will be read: a plan
	// reads its columns and closes it. An SSAS source then asks for the
	// reply as text whatever its response_encoding, since no cell is
	// handed on; no other kind looks at it.
	ColumnsOnly bool
	// Progress is told how the read goes.
	Progress Progress
}

// Progress is told of what happens inside a read, by a kind in which
// anything does. Each may be nil, and may be called from several goroutines.
type Progress struct {
	// ChunkFinished is told of each chunk that finished.
	ChunkFinished func(Chunk)
	// Retried is told of each failed attempt that is tried again, when it
	// fails.
	Retried func(Retry)
	// ValuesStatementRan is told, once, that the source query's values
	// statement was run to its end, whatever its values: its rows are
	// source rows, read while the source query is opened. One that failed,
	// or was refused at its columns with no row read, is not told of.
	ValuesStatementRan func()
	// FileFinished is told of each data file read to its end.
	FileFinished func(FileRead)
	// FilesFetched is told once the file set of an extract was fetched from
	// a source whose data files are not on this machine.
	FilesFetched func(Fetched)
}

// Fetched is what an extract fetched before it read: how many data files,
// their bytes together, and how long the fetch took.
type Fetched struct {
	Files, Bytes int64
	Took         time.Duration
}

// Chunk is one finished chunk of a read.
type Chunk struct {
	// Value is the chunk value, as a message names it.
	Value string
	Rows  int64
	// Took is how long the chunk's statement took.
	Took time.Duration
}

// Retry is one failed attempt that is tried again.
type Retry struct {
	// Chunk is the chunk value of the chunk the attempt was at; nil when
	// the read is not chunked, and for a first connection to the source.
	Chunk *string
	// File is the data file the attempt was to fetch, by its name under the
	// root; empty for any other attempt, a listing's among them.
	File string
	// Attempt is the attempt that failed, counted from 1, and Of how many
	// there can be.
	Attempt, Of int
	// Err is why this attempt failed.
	Err error
}

// The failures named in common, for errors.Is. The error itself carries the
// kind's own text and the kind's own error under it. Any other failure has no
// name here, and a cancel is none.
var (
	ErrUnreachable  = errors.New("could not connect to the source")
	ErrLoginRefused = errors.New("the source refused the login")
	ErrNoSuchObject = errors.New("the source has no such object")
	ErrTimeLimit    = errors.New("the read reached its time limit")
)

// failure is a kind's error under one of the names above.
type failure struct{ name, err error }

func (f *failure) Error() string   { return f.err.Error() }
func (f *failure) Unwrap() []error { return []error{f.name, f.err} }

// LoginRefusal is what the source said that refused the login an error is of,
// for the pipelines after the one that asked: they do not connect, so it holds
// nothing of the attempts made, nor of the chunk they were made at. It is false
// for an error that is no refused login.
func LoginRefusal(err error) (said string, refused bool) {
	if !errors.Is(err, ErrLoginRefused) {
		return "", false
	}
	var named *failure
	if errors.As(err, &named) && named.name == ErrLoginRefused {
		err = named.err
	}
	var chunk *ssas.ChunkError
	if errors.As(err, &chunk) {
		err = chunk.Err
	}
	var tried *ssas.AttemptsError
	if errors.As(err, &tried) {
		err = tried.Err
	}
	return err.Error(), true
}

// InvalidChunkValuesError is why what a values statement returned cannot be
// the chunk values. The source did not fail: the pipeline is at fault.
type InvalidChunkValuesError struct{ err error }

func (e *InvalidChunkValuesError) Error() string { return e.err.Error() }
func (e *InvalidChunkValuesError) Unwrap() error { return e.err }

// UnwrappableQueryError is why a source does not take a query opened as
// Startable as the source of a SELECT, with what to do about it. The query
// itself has no error: the pipeline is at fault.
type UnwrappableQueryError struct{ problem string }

func (e *UnwrappableQueryError) Error() string { return e.problem }

// connected is a connected source of one kind: what each kind implements.
type connected interface {
	// open opens a source query and returns once its columns are known.
	open(ctx context.Context, q Query, o Options) (opened, error)
	// check asks the source something it must answer. The note is as Check
	// gives it.
	check(ctx context.Context) (note string, err error)
	// close releases the connection, and with it whatever is open on it.
	close()
}

// opened is a source query of one kind, its columns known.
type opened interface {
	columns() []source.Column
	// extract fills the table and returns its row count. It returns
	// promptly from a cancelled read by whatever its driver needs.
	extract(ctx context.Context, duckTable string) (int64, error)
	// close gives the query up unread, and reports whether the connection
	// can carry another.
	close() (reusable bool)
}

// startable is an opened source query that can be told where to start. A kind
// that cannot limit a read does not implement it.
type startable interface {
	// startAt has extract read only the rows at or past the start, and those
	// with no value there.
	startAt(source.Start)
}

// narrowable is an opened source query that can be told to read only some of
// its columns, and ranged one that can be told to read ranges of a column as
// well as the rows from a start. A source query whose SELECT scoot does not
// generate implements neither.
type narrowable interface {
	// readOnly has columns and extract give only the columns named, in the
	// source query's order. The error is of a name it has no column for.
	readOnly(names []string) error
}

type ranged interface {
	// alsoRead has extract read the rows inside any of the ranges too. The
	// error is of a source query that has not been told where to start.
	alsoRead([]source.Range) error
}

// columnsLacking is an opened source query that may have no row and then lack
// columns, as an MDX statement does. Only an SSAS source has one.
type columnsLacking interface {
	noRow() bool
	addColumns([]definition.Column)
}

// Connection is one connection to a source, for one pipeline run: it is
// opened fresh, carries one extract and is never pooled. It is not safe for
// concurrent use.
type Connection struct {
	source connected
	query  *SourceQuery
	spent  bool
}

var errSpent = errors.New("the connection to the source is spent: another source query needs a new one")

// Open opens a source query and returns once its columns are known; no row
// of it has been read. One source query is open at a time.
func (c *Connection) Open(ctx context.Context, q Query, o Options) (*SourceQuery, error) {
	switch {
	case c.spent:
		return nil, errSpent
	case c.query != nil:
		return nil, errors.New("the source query before it is still open")
	}
	query, err := c.source.open(ctx, q, o)
	if err != nil {
		c.spent = true
		return nil, err
	}
	c.query = &SourceQuery{conn: c, opened: query}
	return c.query, nil
}

// Spent reports whether the connection is of no further use: it has carried
// its extract, or a source query on it was cancelled or failed, or was given
// up on a source that had begun to answer it.
func (c *Connection) Spent() bool { return c.spent }

// Close releases the connection, and a source query still open on it. Closing
// a nil Connection does nothing.
func (c *Connection) Close() {
	if c == nil {
		return
	}
	c.spent, c.query = true, nil
	c.source.close()
}

// SourceQuery is an open source query. It is extracted from once, or closed.
type SourceQuery struct {
	conn   *Connection
	opened opened
}

// Columns are the extract's columns, in its order, as the source gives them.
func (q *SourceQuery) Columns() []source.Column { return q.opened.columns() }

// NoRow reports whether the query is an MDX statement with no row, in any of
// its chunks: the server names the columns of an axis only when it has a
// member, so Columns lacks some or all of them. The extract is then empty.
func (q *SourceQuery) NoRow() bool {
	query, ok := q.opened.(columnsLacking)
	return ok && query.noRow()
}

// AddColumns gives a source query with no row columns it lacks, each by the
// source's name for it and with the type the target has: Columns and the
// extract table then have them first.
func (q *SourceQuery) AddColumns(columns []definition.Column) {
	if query, ok := q.opened.(columnsLacking); ok {
		query.addColumns(columns)
	}
}

// StartAt has Extract read only the rows whose value in one column is at or
// past the start's, and the rows with no value there. The column is one of
// Columns. It is an error for a source query that cannot be told where to
// start.
func (q *SourceQuery) StartAt(start source.Start) error {
	query, ok := q.opened.(startable)
	if !ok {
		return errors.New("this source query cannot be told where to start: only the read of a table, or of a query opened to be, can")
	}
	query.startAt(start)
	return nil
}

// ReadOnly has Extract read only the columns named, by the source's names for
// them and whatever their case, and Columns give only those, in the source
// query's order. It is an error for a source query that cannot be told, and
// for a name it has no column for.
func (q *SourceQuery) ReadOnly(columns []string) error {
	query, ok := q.opened.(narrowable)
	if !ok {
		return errors.New("this source query cannot be told to read some of its columns only: only the read of a table, or of a query opened to be told where to start, can")
	}
	return query.readOnly(columns)
}

// AlsoRead has Extract read the rows whose value in the start's column is
// inside any of the ranges, besides the rows from the start. It is called
// after StartAt, and is an error for a source query that cannot be told.
func (q *SourceQuery) AlsoRead(ranges []source.Range) error {
	query, ok := q.opened.(ranged)
	if !ok {
		return errors.New("this source query cannot be told to read ranges of a column: only the read of a table, or of a query opened to be told where to start, can")
	}
	return query.alsoRead(ranges)
}

// Extract reads the rows into a new DuckDB table and returns how many it
// read. The rows so far are counted into the context's counter
// (duck.CountRows). The connection is spent by it, whatever comes of it.
func (q *SourceQuery) Extract(ctx context.Context, duckTable string) (int64, error) {
	if q.conn.query != q {
		return 0, errors.New("the source query is no longer open")
	}
	q.conn.query, q.conn.spent = nil, true
	return q.opened.extract(ctx, duckTable)
}

// Close gives the source query up with its rows unread. After Extract it
// does nothing.
func (q *SourceQuery) Close() {
	if q.conn.query != q {
		return
	}
	q.conn.query = nil
	q.conn.spent = !q.opened.close()
}
