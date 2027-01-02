package extract

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/ssas"
)

// ssasSource is a connected SSAS source: its first connection, the one a
// values statement and a first statement are sent on, or doctor's fixed
// statement. A chunked extract opens further connections of its own.
type ssasSource struct {
	conn *ssas.Connection
	// db is the DuckDB the rows are staged in.
	db *duck.DB
	// cfg is the source as resolved, which holds its time limit and is how
	// each further connection reaches it again.
	cfg project.ResolvedSSASSource
	// trace is the open trace file, if one was asked for. Every connection
	// writes to it.
	trace *xmlaTrace
}

// connectSSAS opens the first connection. What every connection shares is
// ssasConfig, which is what makes SCOOT_XMLA_TRACE apply to run, plan and
// doctor alike. The warning is that the trace file holds real names and data.
func connectSSAS(ctx context.Context, db *duck.DB, src *project.Source, lookup project.Lookup, o ConnectOptions) (connected, error) {
	cfg, problems := src.SSAS.ResolveAt(src.Path, lookup)
	if err := unresolved(problems); err != nil {
		return nil, err
	}
	path, _ := lookup(engine.EnvXMLATrace)
	trace, err := openXMLATrace(path)
	if err != nil {
		return nil, err
	}
	if trace != nil && o.Warn != nil {
		o.Warn("%s names %s: it will hold the real names and data of the cube, so treat it as you would the data, and never attach it to an issue", engine.EnvXMLATrace, path)
	}
	var conn *ssas.Connection
	if o.Retry {
		conn, err = ssas.OpenRetrying(ctx, ssasConfig(cfg, trace), retriedHook(o.Progress))
	} else {
		conn, err = ssas.Open(ctx, ssasConfig(cfg, trace))
	}
	if err != nil {
		trace.close()
		return nil, ssasFailure(err)
	}
	return &ssasSource{conn: conn, db: db, cfg: cfg, trace: trace}, nil
}

// ssasConfig is how a connection to the resolved source is opened, traced
// into the trace file when there is one.
func ssasConfig(cfg project.ResolvedSSASSource, trace *xmlaTrace) ssas.Config {
	var hook func(ssas.TraceEvent)
	if trace != nil {
		hook = trace.event
	}
	return ssas.Config{
		Host: cfg.Host, Port: cfg.Port, Instance: cfg.Instance, Database: cfg.Database, User: cfg.User, Password: cfg.Password,
		ResponseEncoding: responseEncoding(cfg),
		Trace:            hook,
	}
}

// responseEncoding is the resolved source's response encoding as the SSAS
// reader takes it.
func responseEncoding(cfg project.ResolvedSSASSource) ssas.ResponseEncoding {
	if cfg.ResponseEncoding == project.ResponseBinary {
		return ssas.ResponseBinary
	}
	return ssas.ResponseText
}

// ssasFailure puts an SSAS error under the name it has in common. A lost
// connection has none: the source was connected to.
func ssasFailure(err error) error {
	var limit *ssas.TimeLimitError
	switch {
	case errors.As(err, &limit):
		return &failure{name: ErrTimeLimit, err: err}
	case ssas.Refused(err):
		return &failure{name: ErrLoginRefused, err: err}
	}
	return err
}

// retriedHook is the common hook as the SSAS reader calls it; nil stays nil.
func retriedHook(p Progress) func(ssas.Retry) {
	if p.Retried == nil {
		return nil
	}
	return func(r ssas.Retry) {
		told := Retry{Attempt: r.Attempt, Of: r.Of, Err: r.Err}
		if r.Value != nil {
			value := r.Value.String()
			told.Chunk = &value
		}
		p.Retried(told)
	}
}

// open sends the statement as written, and its schema block is all the
// metadata there is. The server is already at work on the rows: the extract
// reads them from this same statement, so nothing is run twice to learn its
// columns (ADR 0010). Its time limit starts here and runs until the extract
// has read its last row.
func (s *ssasSource) open(ctx context.Context, q Query, o Options) (_ opened, err error) {
	if o.Once {
		// There will be no extract, so a connection that failed is held no
		// longer than one that is closed unread.
		defer func() {
			if err != nil {
				s.conn.Close()
			}
		}()
	}
	if q.Object != "" {
		return nil, errors.New("an SSAS source has no source objects: it is read with a statement")
	}
	limit := cmp.Or(o.TimeLimit, s.cfg.TimeLimit())
	// The chunk values come first, on the same connection. A values
	// statement that fails is the source's failure; one that returns what
	// cannot be chunk values is a fault of its own.
	values, err := s.chunkValues(ctx, q.Chunks, limit)
	var invalid *ssas.InvalidChunkValuesError
	// The statement ran to its end where it gave values, and where the rows
	// it gave cannot be chunk values. One refused at its columns did not: no
	// row of it was read.
	ranToItsEnd := err == nil || errors.As(err, &invalid) && !invalid.Unread
	if told := o.Progress.ValuesStatementRan; told != nil && q.Chunks != nil && q.Chunks.Statement != "" && ranToItsEnd {
		told()
	}
	switch {
	case errors.As(err, &invalid):
		return nil, &InvalidChunkValuesError{err: invalid}
	case err != nil:
		return nil, ssasFailure(fmt.Errorf("its values statement failed: %w", err))
	}
	// A chunked read sends its statement with the first chunk value, whether
	// its rows will be read or not: that chunk's schema block fixes the
	// extract table's columns. Chunked or not, the statement is under the
	// same time limit, and unless it is asked once an attempt that fails is
	// tried again as any attempt at a chunk is.
	chunked := s.chunked(q, o, values, limit)
	statement, err := chunked.Begin(ctx, s.conn)
	if err != nil {
		return nil, ssasFailure(err)
	}
	return &ssasQuery{source: s, query: q, chunked: chunked, statement: statement}, nil
}

// chunkValues are the chunk values of a chunked read, in the author's order,
// or nil for one that is not chunked: those listed, which validation has
// refused when there are none or one is there twice, or those its values
// statement returns, which is run to its end for them, under the time limit
// the read's own statement has. A values statement is tried once, in a run as
// in plan: no retry is the values statement's.
func (s *ssasSource) chunkValues(ctx context.Context, chunks *Chunks, limit time.Duration) ([]ssas.ChunkValue, error) {
	if chunks == nil {
		return nil, nil
	}
	if chunks.Statement != "" {
		return s.conn.ChunkValues(ctx, chunks.Statement, limit)
	}
	values := make([]ssas.ChunkValue, len(chunks.Values))
	for i, written := range chunks.Values {
		values[i] = ssas.ChunkValue{Type: chunks.Type, Text: written}
	}
	return values, nil
}

// chunked is the extract. One with chunk values is read in a chunk for each:
// each value rendered into the statement as a literal of its language, in the
// order given. One with none is read whole, as one chunk: its statement as
// written. Each statement runs under the time limit, and every connection the
// extract opens is traced as the first is.
func (s *ssasSource) chunked(q Query, o Options, values []ssas.ChunkValue, limit time.Duration) *ssas.Chunked {
	c := &ssas.Chunked{
		Connections: s.cfg.ChunkConnections,
		TimeLimit:   limit,
		Open:        func(ctx context.Context) (*ssas.Connection, error) { return ssas.Open(ctx, ssasConfig(s.cfg, s.trace)) },
		MDX:         q.Language == project.LanguageMDX,
		Once:        o.Once,
		ColumnsOnly: o.ColumnsOnly,
		Retried:     retriedHook(o.Progress),
	}
	if len(values) == 0 {
		c.Whole, c.Chunks = true, []ssas.Chunk{{Statement: q.Statement}}
		return c
	}
	for _, value := range values {
		c.Chunks = append(c.Chunks, ssas.Chunk{Value: value, Statement: ssas.Render(q.Statement, q.Language, value)})
	}
	if told := o.Progress.ChunkFinished; told != nil {
		c.Finished = func(value ssas.ChunkValue, rows int64, took time.Duration) {
			told(Chunk{Value: value.String(), Rows: rows, Took: took})
		}
	}
	return c
}

// check sends one fixed statement, under the source's time limit, because a
// wrong database does not fail at login.
func (s *ssasSource) check(ctx context.Context) (string, error) {
	return "", ssasFailure(s.conn.Check(ctx, s.cfg.TimeLimit()))
}

func (s *ssasSource) close() {
	s.conn.Close()
	s.trace.close()
}

// ssasQuery is an SSAS statement whose schema block is read.
type ssasQuery struct {
	source    *ssasSource
	query     Query
	chunked   *ssas.Chunked
	statement *ssas.Statement
	// added are the columns the statement was given, the first it has.
	added []definition.Column
}

func (q *ssasQuery) columns() []source.Column { return q.statement.Columns() }

func (q *ssasQuery) noRow() bool { return q.statement.NoRow() }

func (q *ssasQuery) addColumns(columns []definition.Column) {
	q.added = columns
	q.statement.AddColumns(definition.Definition{Columns: columns}.Names())
}

// extract stages the columns under their target column names, by the function
// a decision names them with: names it refuses have blocked the pipeline. A
// column override names a column by its target column name.
func (q *ssasQuery) extract(ctx context.Context, duckTable string) (int64, error) {
	columns := q.columns()
	names, err := definition.NameSSASColumns(source.Names(columns), q.query.Rename)
	if err != nil {
		return 0, err
	}
	how := ssas.Staging{Names: names, Readings: readings(columns, names, q.query.Overrides)}
	if responseEncoding(q.source.cfg) == ssas.ResponseBinary {
		if err := printedUnderBinary(names, how.Readings, q.query.Overrides); err != nil {
			return 0, err
		}
	}
	// Only a chunked extract converts an overridden column in its
	// statements: read whole, the check stage converts it.
	if !q.chunked.Whole {
		how.Conversions = conversions(names, q.query.Overrides)
	}
	if q.added != nil {
		how.Conversions = q.asTarget(names, how.Conversions)
	}
	rows, err := q.chunked.Stage(ctx, q.statement, q.source.db, duckTable, how)
	return rows, ssasFailure(err)
}

// asTarget is the conversions with one for each added column, a string with no
// value, to the target's type for it: the extract table then has the types the
// target's definition is checked and loaded by. A column whose type an override
// declares is converted to that instead, here or in the check stage.
func (q *ssasQuery) asTarget(names []string, conversions []*ssas.Conversion) []*ssas.Conversion {
	out := make([]*ssas.Conversion, len(names))
	copy(out, conversions)
	for i, c := range q.added {
		if _, overridden := overrideType(names[i], q.query.Overrides); overridden {
			continue
		}
		// One that does not parse states a collation, and stays a string.
		if t, err := definition.ParseWritableType(c.Type); err == nil {
			out[i] = &ssas.Conversion{Type: t.String(), DuckDB: t.DuckDB()}
		}
	}
	return out
}

// close closes the connection: the server started on the rows as soon as it
// had the statement.
func (q *ssasQuery) close() (reusable bool) {
	q.source.conn.Close()
	return false
}

// readings says how each column of an SSAS statement that declares no type
// is read: as the type its column override declares says, and as a double
// with none (SSAS spec #123, section 10). names are the columns' target
// column names, which are what an override names a column by, ignoring
// case, as it does in the definition. The check before writing then
// converts the staged column to the declared type itself.
func readings(columns []source.Column, names []string, overrides []definition.Override) []ssas.Reading {
	read := make([]ssas.Reading, len(columns))
	for i, c := range columns {
		if c.Type != "" {
			// A declared column is parsed by the server's type.
			continue
		}
		if declared, ok := overrideType(names[i], overrides); ok {
			read[i] = readingOf(declared)
		}
	}
	return read
}

// printedUnderBinary refuses, by name, the first undeclared column whose
// column override reads each cell as the server printed it, for a source
// that asks for binary XML: binary XML does not carry that text, so the
// column would land none (the SSAS reader spec #581, section 7). It is
// refused before a row is read, until such a statement is sent to the text
// reader by itself (#599).
func printedUnderBinary(names []string, read []ssas.Reading, overrides []definition.Override) error {
	for i, reading := range read {
		if reading.As != ssas.AsText {
			continue
		}
		declared, _ := overrideType(names[i], overrides)
		return fmt.Errorf("column %s declares no type and its column override, %s, reads each cell as the server printed it, "+
			"which binary XML does not carry: set `response_encoding: text` on the source to read it as text", names[i], declared)
	}
	return nil
}

// overrideType is the type a column override declares for the column with
// this target column name, ignoring case; ok is false when none does. An
// entry that gives only a nullability declares no type, and a type that is
// not writable has blocked the pipeline before any extract.
func overrideType(name string, overrides []definition.Override) (declared definition.WritableType, ok bool) {
	for _, o := range overrides {
		if o.Type == "" || !strings.EqualFold(o.Column, name) {
			continue
		}
		if t, err := definition.ParseWritableType(o.Type); err == nil {
			declared, ok = t, true
		}
	}
	return declared, ok
}

// readingOf is the reading of an undeclared column that a declared type
// asks for. An exact number is read exactly, a whole number as a decimal
// with no decimal places; a date or time of day with a date takes only date
// cells; and under any other type, a string above all, each cell is kept as
// the server printed it.
func readingOf(t definition.WritableType) ssas.Reading {
	switch t.Name {
	case "decimal", "numeric", "money", "smallmoney":
		precision, scale, _ := t.PrecisionScale()
		return ssas.Reading{As: ssas.AsDecimal, Precision: precision, Scale: scale}
	case "bigint", "int", "smallint", "tinyint":
		return ssas.Reading{As: ssas.AsDecimal, Precision: 19}
	case "float", "real":
		return ssas.Reading{As: ssas.AsDouble}
	case "date", "datetime", "datetime2", "smalldatetime":
		return ssas.Reading{As: ssas.AsTime}
	}
	return ssas.Reading{As: ssas.AsText}
}

// conversions are, for each column of a chunked extract, the type its
// column override declares, or nil with none: an entry that gives only a
// nullability changes no type. names are the columns' target column names,
// which are what an override names a column by, ignoring case. Each chunk's
// statement converts a column the server declares a type for to it, so the
// extract table's type comes from the override whatever type each chunk
// declares for the column (SSAS spec #123, sections 9 and 10).
func conversions(names []string, overrides []definition.Override) []*ssas.Conversion {
	out := make([]*ssas.Conversion, len(names))
	for i, name := range names {
		if declared, ok := overrideType(name, overrides); ok {
			out[i] = &ssas.Conversion{Type: declared.String(), DuckDB: declared.DuckDB()}
		}
	}
	return out
}
