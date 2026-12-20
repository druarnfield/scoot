package pipelinerun

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/state"
)

// SourceConnection is a source connected to, or why it is not: a failed
// attempt is a fact a decision is made from, not an error.
type SourceConnection struct {
	// Server is the connection to a SQL Server source, Oracle the one to an
	// Oracle source and SSAS the one to an SSAS source; all are nil when
	// there is none.
	Server *mssql.Server
	Oracle *oracle.Database
	SSAS   *ssas.Connection
	// db is the DuckDB an SSAS statement's rows are staged in, and ssas
	// the SSAS source as resolved, which holds its time limit and is how
	// each further connection of a chunked extract reaches it again.
	db   *duck.DB
	ssas project.ResolvedSSASSource
	// trace is the open trace file of an SSAS connection, if one was asked
	// for. Every connection of the pipeline writes to it.
	trace *xmlaTrace
	// Unreachable is the error of a source that could not be connected to.
	Unreachable string
	// refused says Unreachable is the source's refusal of the login, which
	// a run does not try again for its other pipelines.
	refused bool
	// MetadataError is why nothing can be read from a source that needs no
	// connection attempt to know it.
	MetadataError string
}

// RefusedLogins are the sources that refused the login during one run, each
// with the error it gave. A run of several pipelines shares one, so a wrong
// password is one bad login and not one for each pipeline, which could lock
// the account (SSAS spec #123, section 7). A source that could not be reached
// is not remembered: it may have come back. The pipelines of a run are run
// one after another, so it is not for several goroutines.
type RefusedLogins struct {
	errors map[string]string
}

// of is the error the source refused the login with, if it has.
func (l *RefusedLogins) of(source string) (string, bool) {
	if l == nil {
		return "", false
	}
	text, refused := l.errors[source]
	return text, refused
}

func (l *RefusedLogins) remember(source, text string) {
	if l == nil {
		return
	}
	if l.errors == nil {
		l.errors = map[string]string{}
	}
	l.errors[source] = text
}

// ConnectSource tries a source once, under a name no other connection of
// the DuckDB has: lower-case letters, digits and underscores. warn, when not
// nil, is given the warning an SSAS connection makes when it is traced.
//
// A run gives retried, and an SSAS source that cannot be connected to is
// then tried again as a chunk is, since its first connection is the first
// chunk's: retried is told of each failed attempt that is tried again.
// Without it, as in plan, the source is tried once.
func ConnectSource(ctx context.Context, db *duck.DB, name string, src *project.Source, lookup project.Lookup, warn func(format string, args ...any), retried func(ssas.Retry)) SourceConnection {
	if src.Oracle != nil {
		return connectOracle(ctx, db, name, src, lookup)
	}
	if src.SSAS != nil {
		return connectSSAS(ctx, db, src, lookup, warn, retried)
	}
	cfg, problems := src.SQLServer.ResolveAt(src.Path, lookup)
	if len(problems) > 0 {
		return SourceConnection{Unreachable: problems[0].Message}
	}
	// The resolved source is the connection's configuration field for field.
	server, err := mssql.Connect(ctx, db, name, mssql.Config(cfg))
	if err != nil {
		return SourceConnection{Unreachable: err.Error()}
	}
	return SourceConnection{Server: server}
}

func connectOracle(ctx context.Context, db *duck.DB, name string, src *project.Source, lookup project.Lookup) SourceConnection {
	cfg, problems := src.Oracle.ResolveAt(src.Path, lookup)
	if len(problems) > 0 {
		return SourceConnection{Unreachable: problems[0].Message}
	}
	database, err := oracle.Connect(ctx, db, name, oracle.Config{
		Host: cfg.Host, Port: cfg.Port, ServiceName: cfg.ServiceName, User: cfg.User, Password: cfg.Password,
	})
	if err != nil {
		return SourceConnection{Unreachable: err.Error()}
	}
	return SourceConnection{Oracle: database}
}

// connectSSAS opens the first connection to an SSAS source: the one a
// pipeline's values statement and its first statement are sent on, or
// doctor's fixed statement. It is tried once, or as ConnectSource says when
// retried is given. A chunked extract opens further connections of its own
// (Subject.extract); what all of them share is ssasConfig, which is what
// makes SCOOT_XMLA_TRACE apply to run, plan and doctor alike. warn, when not
// nil, is given the warning that the trace file holds real names and data.
func connectSSAS(ctx context.Context, db *duck.DB, src *project.Source, lookup project.Lookup, warn func(format string, args ...any), retried func(ssas.Retry)) SourceConnection {
	cfg, problems := src.SSAS.ResolveAt(src.Path, lookup)
	if len(problems) > 0 {
		return SourceConnection{Unreachable: problems[0].Message}
	}
	path, _ := lookup(EnvXMLATrace)
	trace, err := openXMLATrace(path)
	if err != nil {
		return SourceConnection{Unreachable: err.Error()}
	}
	if trace != nil && warn != nil {
		warn("%s names %s: it will hold the real names and data of the cube, so treat it as you would the data, and never attach it to an issue", EnvXMLATrace, path)
	}
	var conn *ssas.Connection
	if retried != nil {
		conn, err = ssas.OpenRetrying(ctx, ssasConfig(cfg, trace), retried)
	} else {
		conn, err = ssas.Open(ctx, ssasConfig(cfg, trace))
	}
	if err != nil {
		trace.close()
		return SourceConnection{Unreachable: err.Error(), refused: ssas.Refused(err)}
	}
	return SourceConnection{SSAS: conn, db: db, ssas: cfg, trace: trace}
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
		Trace: hook,
	}
}

// chunkValues are the chunk values of a chunked pipeline, in the author's
// order, or nil for one that is not chunked: those listed, which validation
// has refused when there are none or one is there twice, or those its values
// statement returns, which is run to its end for them, under the time limit
// the pipeline's own statement has. A values statement is tried once, in a
// run as in plan: no retry is the values statement's.
func (s Subject) chunkValues(ctx context.Context, conn *ssas.Connection) ([]ssas.ChunkValue, error) {
	chunks := s.Pipeline.File.Chunks
	if chunks == nil {
		return nil, nil
	}
	if s.Pipeline.ValuesStatement != "" {
		return conn.ChunkValues(ctx, s.Pipeline.ValuesStatement, s.Pipeline.TimeLimit(s.Connection.ssas))
	}
	values := make([]ssas.ChunkValue, len(chunks.Values))
	for i, written := range chunks.Values {
		values[i] = ssas.ChunkValue{Type: chunks.Type, Text: written}
	}
	return values, nil
}

// extract is the extract of an SSAS pipeline. One with chunk values is read
// in a chunk for each: each value rendered into the statement as a literal
// of the pipeline's language, in the order given. One with none is read
// whole, as one chunk: its statement as written. Each statement runs under
// the pipeline's time limit, every connection the extract opens is traced
// as the pipeline's own is, and a run reads a chunk that fails again, where
// plan reads a schema block once.
func (s Subject) extract(values []ssas.ChunkValue) *ssas.Chunked {
	cfg, trace := s.Connection.ssas, s.Connection.trace
	c := &ssas.Chunked{
		Connections: cfg.ChunkConnections,
		TimeLimit:   s.Pipeline.TimeLimit(cfg),
		Open:        func(ctx context.Context) (*ssas.Connection, error) { return ssas.Open(ctx, ssasConfig(cfg, trace)) },
		Once:        s.ColumnsOnly,
		Retried:     s.Retried,
	}
	if len(values) == 0 {
		c.Whole, c.Chunks = true, []ssas.Chunk{{Statement: s.Pipeline.SQL}}
		return c
	}
	for _, value := range values {
		c.Chunks = append(c.Chunks, ssas.Chunk{Value: value, Statement: ssas.Render(s.Pipeline.SQL, s.Pipeline.Language, value)})
	}
	if s.ChunkFinished != nil {
		c.Finished = func(value ssas.ChunkValue, rows int64, took time.Duration) {
			s.ChunkFinished(value.String(), rows, took)
		}
	}
	return c
}

// CheckSource tries a source once and returns why it does not answer, or
// nothing when it does. Connecting to a SQL Server or an Oracle source asks
// it a trivial query. An SSAS source is sent one fixed statement, under the
// source's time limit, because a wrong database does not fail at login.
func CheckSource(ctx context.Context, db *duck.DB, name string, src *project.Source, lookup project.Lookup) string {
	if src.SSAS == nil {
		conn := ConnectSource(ctx, db, name, src, lookup, nil, nil)
		defer conn.Close()
		return cmp.Or(conn.Unreachable, conn.MetadataError)
	}
	conn := connectSSAS(ctx, db, src, lookup, nil, nil)
	defer conn.Close()
	if conn.Unreachable != "" {
		return conn.Unreachable
	}
	if err := conn.SSAS.Check(ctx, conn.ssas.TimeLimit()); err != nil {
		return err.Error()
	}
	return ""
}

// Close releases the connection, when there is one.
func (c SourceConnection) Close() {
	if c.SSAS != nil {
		c.SSAS.Close()
	}
	c.trace.close()
	if c.Server != nil {
		c.Server.Close()
	}
	if c.Oracle != nil {
		c.Oracle.Close()
	}
}

// Subject is one pipeline and where to read what a decision about it is
// made from.
type Subject struct {
	// Environment reads the instance the target is on.
	Environment mssql.Executor
	// Project is the project's name.
	Project string
	// StateSchemaExists is false when the environment has no state schema:
	// it then holds no record, and no target is managed.
	StateSchemaExists bool
	Pipeline          *project.Pipeline
	Source            *project.Source
	// Connection is the attempt to connect to the source.
	Connection SourceConnection
	// Target is the target, its database filled in.
	Target definition.Table
	// CreateSchemas is the environment's create_schemas.
	CreateSchemas bool
	// FullRefresh says the run is a full refresh.
	FullRefresh bool
	// ColumnsOnly says no row will be read. An SSAS connection, whose server
	// starts on the rows as soon as it has the statement, is then closed once
	// the statement's schema block is read, and there is no Extract.
	ColumnsOnly bool
	// ChunkFinished, when set, is told of each chunk of a chunked extract
	// that finished: its chunk value, its rows and how long its statement
	// took. It may be called from several goroutines.
	ChunkFinished func(value string, rows int64, took time.Duration)
	// Retried, when set, is told of each failed attempt at a chunk of an
	// SSAS extract that is tried again, when it fails. It may be called
	// from several goroutines.
	Retried func(ssas.Retry)
	// Succeeded is the pipeline's earlier success under the run's run key,
	// or nil. When it is set nothing of the source or the target is read:
	// the pipeline is skipped whatever they hold.
	Succeeded *plan.EarlierSuccess
}

// Facts are what plan.Decide is given for one pipeline, and what a run
// needs of the source to read it.
type Facts struct {
	Input plan.Input
	// Extract reads the source's rows into a new DuckDB table through the
	// generated SELECT, or the author's query as written, and returns how
	// many it read; nil when the source's metadata could not be read, and
	// for an SSAS source under ColumnsOnly.
	Extract func(ctx context.Context, duckTable string) (int64, error)
}

// read is what a pipeline reads, as a message names it.
func read(p *project.Pipeline) string {
	switch file := p.File; {
	case file.QueryFile != "":
		return "the query file " + path.Join(project.QueriesDir, file.QueryFile)
	case file.Table == "":
		return "the query"
	default:
		return file.Table
	}
}

// Inspect reads everything a decision about one pipeline is made from, and
// nothing else: the source's column metadata, whether the target's
// database, schema and table exist, the target's record in the state
// schema, and a managed target's live columns and row count. It writes
// nothing and reads no source row, but for those of an SSAS pipeline's
// values statement, which it runs to its end. Plan and Run both decide from
// what it returns. The error is of the environment: what could
// not be read from the instance or the state schema.
func Inspect(ctx context.Context, s Subject) (Facts, error) {
	file := s.Pipeline.File
	facts := Facts{Input: plan.Input{
		Pipeline: s.Pipeline.Name, Strategy: file.Strategy, ClusteredIndex: file.ClusteredIndex,
		Overrides: overrides(file), Rename: file.Rename, CreateSchemas: s.CreateSchemas,
		Protected: file.Protected, FullRefresh: s.FullRefresh,
		Source: plan.Source{
			Name: s.Source.Name, Type: s.Source.Type, Object: read(s.Pipeline), Query: file.Table == "",
			Unreachable: s.Connection.Unreachable, MetadataError: s.Connection.MetadataError,
		},
	}}
	if file.Strategy == project.StrategyGroupReplace {
		facts.Input.GroupBy = file.GroupBy
	}
	if s.Succeeded != nil {
		facts.Input.Succeeded = s.Succeeded
		facts.Input.Target.Name = s.Target.String()
		return facts, nil
	}

	if s.Connection.Server != nil || s.Connection.Oracle != nil || s.Connection.SSAS != nil {
		facts.readSource(ctx, s)
	}

	there, err := mssql.ReadTarget(ctx, s.Environment, s.Target.Database, s.Target.Schema, s.Target.Name)
	if err != nil {
		return Facts{}, err
	}
	facts.Input.Target = plan.Target{
		Name: s.Target.String(), DatabaseExists: there.DatabaseExists, SchemaExists: there.SchemaExists, TableExists: there.TableExists,
		Collation: there.Collation, CodePage: there.CodePage,
	}
	if s.StateSchemaExists {
		recorded, err := state.ReadTarget(ctx, s.Environment, s.Project, s.Target.Key())
		if err != nil {
			return Facts{}, err
		}
		if recorded != nil {
			// The record is what makes the target managed, and what the
			// guard on a changed strategy or grouping columns reads.
			t := &facts.Input.Target
			t.Managed, t.Strategy, t.GroupBy = true, recorded.Strategy, recorded.GroupBy
		}
	}
	if facts.Input.Target.TableExists && facts.Input.Target.Managed {
		if err := facts.readTarget(ctx, s); err != nil {
			return Facts{}, err
		}
	}
	return facts, nil
}

// overrides are a pipeline's column overrides, in name order: each with the
// type, the nullability or both that its entry gives.
func overrides(file project.PipelineFile) []definition.Override {
	var out []definition.Override
	for _, name := range slices.Sorted(maps.Keys(file.Columns)) {
		entry := file.Columns[name]
		o := definition.Override{Column: name}
		if entry.Has("type") {
			o.Type = entry.Type
		}
		if entry.Has("nullable") {
			nullable := entry.Nullable
			o.Nullable = &nullable
		}
		out = append(out, o)
	}
	return out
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

// readTarget reads a managed target's live definition, its clustered index
// and its row count, all from metadata.
func (f *Facts) readTarget(ctx context.Context, s Subject) error {
	object, err := source.ParseSQLServerObject(s.Target.Quoted())
	if err != nil {
		return err
	}
	columns, err := mssql.Columns(ctx, s.Environment, object)
	if err != nil {
		return err
	}
	rows, err := mssql.TableRows(ctx, s.Environment, s.Target.Database, s.Target.Schema, s.Target.Name)
	if err != nil {
		return err
	}
	index, err := mssql.ClusteredIndex(ctx, s.Environment, s.Target.Database, s.Target.Schema, s.Target.Name)
	if err != nil {
		return err
	}
	f.Input.Target.Columns = definition.OfLiveTable(columns).Columns
	f.Input.Target.Rows = &rows
	f.Input.Target.ClusteredIndex = index
	return nil
}

// readSource reads the source's column metadata; a failure is a fact.
func (f *Facts) readSource(ctx context.Context, s Subject) {
	file := s.Pipeline.File
	if conn := s.Connection.SSAS; conn != nil {
		// The statement is sent as written, and its schema block is all the
		// metadata there is. The server is already at work on the rows: an
		// extract reads them from this same statement, so nothing is run
		// twice to learn its columns, and where there will be no extract
		// the connection is closed. Its time limit starts here, for plan and
		// for a run alike, and runs until the extract has read its last row.
		if s.ColumnsOnly {
			defer conn.Close()
		}
		// The chunk values come first, on the same connection. A values
		// statement that fails is the source's failure; one that returns
		// what cannot be chunk values is a fault of its own.
		values, err := s.chunkValues(ctx, conn)
		var invalid *ssas.InvalidChunkValuesError
		switch {
		case errors.As(err, &invalid):
			f.Input.Source.InvalidChunkValues = invalid.Error()
			return
		case err != nil:
			f.Input.Source.MetadataError = "its values statement failed: " + err.Error()
			return
		}
		// A chunked pipeline sends its statement with the first chunk
		// value, in plan and in run alike: that chunk's schema block fixes
		// the extract table's columns. Chunked or not, the statement is
		// under the same time limit, and in a run an attempt that fails is
		// tried again as any attempt at a chunk is.
		extract := s.extract(values)
		statement, err := extract.Begin(ctx, conn)
		if err != nil {
			f.Input.Source.MetadataError = err.Error()
			return
		}
		columns := statement.Columns()
		f.Input.Source.Columns = columns
		if s.ColumnsOnly {
			return
		}
		db := s.Connection.db
		f.Extract = func(ctx context.Context, duckTable string) (int64, error) {
			// The target column names, by the function a decision names
			// them with: names it refuses have blocked the pipeline. A
			// column override names a column by its target column name.
			names, err := definition.NameSSASColumns(source.Names(columns), file.Rename)
			if err != nil {
				return 0, err
			}
			read := readings(columns, names, overrides(file))
			// Only a chunked extract converts an overridden column in
			// its statements: read whole, the check stage converts it.
			how := ssas.Staging{Names: names, Readings: read}
			if !extract.Whole {
				how.Conversions = conversions(names, overrides(file))
			}
			return extract.Stage(ctx, statement, db, duckTable, how)
		}
		return
	}
	if file.Table == "" {
		if database := s.Connection.Oracle; database != nil {
			// The DuckDB type of each result column is all the metadata
			// there is; describing the query reads no row. The extract is
			// the query exactly as written.
			query := s.Pipeline.SQL
			columns, err := database.QueryColumns(ctx, query)
			if err != nil {
				f.Input.Source.MetadataError = err.Error()
				return
			}
			f.Input.Source.Columns = columns
			f.Extract = func(ctx context.Context, duckTable string) (int64, error) {
				return database.StageQuery(ctx, duckTable, query, columns)
			}
			return
		}
		// A query is described on the source, never run: no row is read.
		// The extract is the query exactly as written.
		server, query := s.Connection.Server, s.Pipeline.SQL
		columns, err := server.QueryColumns(ctx, query)
		if err != nil {
			f.Input.Source.MetadataError = err.Error()
			return
		}
		f.Input.Source.Columns = columns
		f.Extract = func(ctx context.Context, duckTable string) (int64, error) {
			return server.Stage(ctx, duckTable, query)
		}
		return
	}
	if database := s.Connection.Oracle; database != nil {
		object, err := source.ParseOracleObject(file.Table)
		if err != nil {
			f.Input.Source.MetadataError = err.Error()
			return
		}
		columns, err := database.TableColumns(ctx, object)
		if err != nil {
			f.Input.Source.MetadataError = err.Error()
			return
		}
		f.Input.Source.Columns = columns
		f.Extract = func(ctx context.Context, duckTable string) (int64, error) {
			return database.Stage(ctx, duckTable, object, columns)
		}
		return
	}
	object, err := source.ParseSQLServerObject(file.Table)
	if err != nil {
		f.Input.Source.MetadataError = err.Error()
		return
	}
	server := s.Connection.Server
	columns, err := server.TableColumns(ctx, object)
	if err != nil {
		f.Input.Source.MetadataError = err.Error()
		return
	}
	f.Input.Source.Columns = columns
	f.Extract = func(ctx context.Context, duckTable string) (int64, error) {
		return server.Stage(ctx, duckTable, source.SQLServerSelect(object, columns))
	}
}
