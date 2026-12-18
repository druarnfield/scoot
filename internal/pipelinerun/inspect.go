package pipelinerun

import (
	"context"
	"path"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/state"
)

// SourceConnection is a source connected to, or why it is not: a failed
// attempt is a fact a decision is made from, not an error.
type SourceConnection struct {
	// Server is the connection; nil when there is none.
	Server *mssql.Server
	// Unreachable is the error of a source that could not be connected to.
	Unreachable string
	// MetadataError is why nothing can be read from a source that needs no
	// connection attempt to know it.
	MetadataError string
}

// ConnectSource tries a source once, under a name no other connection of
// the DuckDB has: lower-case letters, digits and underscores.
func ConnectSource(ctx context.Context, db *duck.DB, name string, src *project.Source, lookup project.Lookup) SourceConnection {
	if src.SQLServer == nil {
		return SourceConnection{MetadataError: "this engine reads only a SQL Server source; an Oracle source is not built yet"}
	}
	cfg, problems := src.SQLServer.ResolveAt(src.Path, lookup)
	if len(problems) > 0 {
		return SourceConnection{Unreachable: problems[0].Message}
	}
	server, err := mssql.Connect(ctx, db, name, mssql.Config{
		Host: cfg.Host, Port: cfg.Port, Database: cfg.Database, User: cfg.User, Password: cfg.Password,
		TrustServerCertificate: cfg.TrustServerCertificate, HostNameInCertificate: cfg.HostNameInCertificate,
	})
	if err != nil {
		return SourceConnection{Unreachable: err.Error()}
	}
	return SourceConnection{Server: server}
}

// Close releases the connection, when there is one.
func (c SourceConnection) Close() {
	if c.Server != nil {
		c.Server.Close()
	}
}

// Subject is one pipeline and where to read what a decision about it is
// made from.
type Subject struct {
	// Environment reads the instance the target is on.
	Environment mssql.Runner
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
}

// Facts are what plan.Decide is given for one pipeline, and what a run
// needs of the source to read it.
type Facts struct {
	Input plan.Input
	// Object and Columns are the source object and its columns; empty when
	// the source's metadata could not be read.
	Object  source.SQLServerObject
	Columns []source.Column
	// Query is the query of a query or query_file pipeline, which is the
	// extract's statement exactly as written; empty for a table pipeline.
	Query string
}

// Select is the one statement that reads the extract from the source: the
// author's query as written, or the SELECT scoot generates for a table.
func (f Facts) Select() string {
	if f.Query != "" {
		return f.Query
	}
	return source.SQLServerSelect(f.Object, f.Columns)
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
		CreateSchemas: s.CreateSchemas,
		Source: plan.Source{
			Name: s.Source.Name, Object: read(s.Pipeline), Query: file.Table == "",
			Unreachable: s.Connection.Unreachable, MetadataError: s.Connection.MetadataError,
		},
	}}
	if file.Strategy == project.StrategyGroupReplace {
		facts.Input.GroupBy = file.GroupBy
	}

	if s.Connection.Server != nil {
		facts.readSource(ctx, s)
	}

	there, err := mssql.ReadTarget(ctx, s.Environment, s.Target.Database, s.Target.Schema, s.Target.Name)
	if err != nil {
		return Facts{}, err
	}
	facts.Input.Target = plan.Target{
		Name: s.Target.String(), DatabaseExists: there.DatabaseExists, SchemaExists: there.SchemaExists, TableExists: there.TableExists,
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

// readTarget reads a managed target's live definition and its row count,
// both from metadata.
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
	f.Input.Target.Columns = definition.OfLiveTable(columns).Columns
	f.Input.Target.Rows = &rows
	return nil
}

// readSource reads the source's column metadata; a failure is a fact.
func (f *Facts) readSource(ctx context.Context, s Subject) {
	file := s.Pipeline.File
	if file.Table == "" {
		// A query is described on the source, never run: no row is read.
		columns, err := s.Connection.Server.QueryColumns(ctx, s.Pipeline.SQL)
		if err != nil {
			f.Input.Source.MetadataError = err.Error()
			return
		}
		f.Query = s.Pipeline.SQL
		f.Input.Source.Columns = columns
		return
	}
	object, err := source.ParseSQLServerObject(file.Table)
	if err != nil {
		f.Input.Source.MetadataError = err.Error()
		return
	}
	columns, err := s.Connection.Server.TableColumns(ctx, object)
	if err != nil {
		f.Input.Source.MetadataError = err.Error()
		return
	}
	f.Object, f.Columns = object, columns
	f.Input.Source.Columns = columns
}
