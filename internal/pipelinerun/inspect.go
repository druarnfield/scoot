package pipelinerun

import (
	"cmp"
	"context"
	"maps"
	"path"
	"slices"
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
	// db is the DuckDB an SSAS statement's rows are staged in.
	db *duck.DB
	// ssas is how the SSAS source is reached again, by each further
	// connection a chunked extract reads on, with the source's limits.
	ssas project.ResolvedSSASSource
	// Unreachable is the error of a source that could not be connected to.
	Unreachable string
	// MetadataError is why nothing can be read from a source that needs no
	// connection attempt to know it.
	MetadataError string
}

// ConnectSource tries a source once, under a name no other connection of
// the DuckDB has: lower-case letters, digits and underscores.
func ConnectSource(ctx context.Context, db *duck.DB, name string, src *project.Source, lookup project.Lookup) SourceConnection {
	if src.Oracle != nil {
		return connectOracle(ctx, db, name, src, lookup)
	}
	if src.SSAS != nil {
		return connectSSAS(ctx, db, src, lookup)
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

// connectSSAS opens a connection to an SSAS source, once. It carries the
// statement of one pipeline.
func connectSSAS(ctx context.Context, db *duck.DB, src *project.Source, lookup project.Lookup) SourceConnection {
	cfg, problems := src.SSAS.ResolveAt(src.Path, lookup)
	if len(problems) > 0 {
		return SourceConnection{Unreachable: problems[0].Message}
	}
	conn, err := ssas.Open(ctx, ssasConfig(cfg))
	if err != nil {
		return SourceConnection{Unreachable: err.Error()}
	}
	return SourceConnection{SSAS: conn, db: db, ssas: cfg}
}

func ssasConfig(cfg project.ResolvedSSASSource) ssas.Config {
	return ssas.Config{
		Host: cfg.Host, Port: cfg.Port, Instance: cfg.Instance, Database: cfg.Database, User: cfg.User, Password: cfg.Password,
	}
}

// chunked is the chunked extract of a pipeline whose chunk values are
// listed, or nil: each value rendered into the statement as a literal of
// the pipeline's language, in the author's order. Validation has refused a
// list that is empty or holds a value twice.
func (s Subject) chunked() *ssas.Chunked {
	file := s.Pipeline.File
	if file.Chunks == nil || len(file.Chunks.Values) == 0 {
		return nil
	}
	cfg := s.Connection.ssas
	minutes := cfg.TimeLimitMinutes
	if file.Has("time_limit_minutes") {
		minutes = file.TimeLimitMinutes
	}
	c := &ssas.Chunked{
		Connections: cfg.ChunkConnections,
		TimeLimit:   time.Duration(minutes) * time.Minute,
		Open:        func(ctx context.Context) (*ssas.Connection, error) { return ssas.Open(ctx, ssasConfig(cfg)) },
	}
	for _, written := range file.Chunks.Values {
		value := ssas.ChunkValue{Type: file.Chunks.Type, Text: written}
		c.Chunks = append(c.Chunks, ssas.Chunk{Value: value, Statement: ssas.Render(s.Pipeline.SQL, s.Pipeline.Language, value)})
	}
	// A column is overridden when its entry gives a type: an entry that
	// gives only a nullability changes no type.
	for _, o := range overrides(file) {
		if o.Type != "" {
			c.Overridden = append(c.Overridden, o.Column)
		}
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
		conn := ConnectSource(ctx, db, name, src, lookup)
		defer conn.Close()
		return cmp.Or(conn.Unreachable, conn.MetadataError)
	}
	conn := connectSSAS(ctx, db, src, lookup)
	defer conn.Close()
	if conn.Unreachable != "" {
		return conn.Unreachable
	}
	cfg, _ := src.SSAS.ResolveAt(src.Path, lookup)
	ctx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TimeLimitMinutes)*time.Minute)
	defer cancel()
	if err := conn.SSAS.Check(ctx); err != nil {
		return err.Error()
	}
	return ""
}

// Close releases the connection, when there is one.
func (c SourceConnection) Close() {
	if c.SSAS != nil {
		c.SSAS.Close()
	}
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
// schema, and a managed target's live columns and row count. It reads no source row and writes nothing. Plan and Run both
// decide from what it returns. The error is of the environment: what could
// not be read from the instance or the state schema.
func Inspect(ctx context.Context, s Subject) (Facts, error) {
	file := s.Pipeline.File
	facts := Facts{Input: plan.Input{
		Pipeline: s.Pipeline.Name, Strategy: file.Strategy, ClusteredIndex: file.ClusteredIndex,
		Overrides: overrides(file), CreateSchemas: s.CreateSchemas,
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
		// the connection is closed.
		if s.ColumnsOnly {
			defer conn.Close()
		}
		// A chunked pipeline sends its statement with the first chunk
		// value, in plan and in run alike: that chunk's schema block fixes
		// the extract table's columns.
		chunked := s.chunked()
		var (
			statement *ssas.Statement
			err       error
		)
		if chunked != nil {
			statement, err = chunked.Begin(ctx, conn)
		} else {
			statement, err = conn.Query(ctx, s.Pipeline.SQL)
		}
		if err != nil {
			f.Input.Source.MetadataError = err.Error()
			return
		}
		f.Input.Source.Columns = statement.Columns()
		if s.ColumnsOnly {
			return
		}
		db := s.Connection.db
		f.Extract = func(ctx context.Context, duckTable string) (int64, error) {
			if chunked != nil {
				return chunked.Stage(ctx, statement, db, duckTable)
			}
			return statement.Stage(ctx, db, duckTable)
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
