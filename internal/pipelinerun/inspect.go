package pipelinerun

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"path"
	"slices"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/state"
)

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
	// Connection is the connection to the source; nil when there is none,
	// and Unreachable is then why, if it was tried.
	Connection  *extract.Connection
	Unreachable string
	// Target is the target, its database filled in.
	Target definition.Table
	// CreateSchemas is the environment's create_schemas.
	CreateSchemas bool
	// FullRefresh says the run is a full refresh.
	FullRefresh bool
	// ColumnsOnly says no row will be read. The source query is then closed
	// once its columns are read, and there is no Extract.
	ColumnsOnly bool
	// Progress is told how the extract goes, from when the source query is
	// opened.
	Progress extract.Progress
	// Succeeded is the pipeline's earlier success under the run's run key,
	// or nil. When it is set nothing of the source or the target is read:
	// the pipeline is skipped whatever they hold.
	Succeeded *plan.EarlierSuccess
}

// Facts are what plan.Decide is given for one pipeline, and what a run
// needs of the source to read it.
type Facts struct {
	Input plan.Input
	// Extract reads the source's rows into a new DuckDB table and returns
	// how many it read; nil when the source's metadata could not be read,
	// and under ColumnsOnly.
	Extract func(ctx context.Context, duckTable string) (int64, error)
	// After has Extract read only what is past a watermark. PROTOTYPE (#252).
	After func(column source.Column, value string) error
	// From has it read a window. PROTOTYPE (#259).
	From func(column source.Column, period, written, from string)
}

// reads is what a pipeline asks its source for, as its watermark records it.
// PROTOTYPE (#252).
func reads(p *project.Pipeline) string {
	if p.File.Table != "" {
		return p.File.Table
	}
	sum := sha256.Sum256([]byte(p.SQL))
	return "query sha256:" + hex.EncodeToString(sum[:6])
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
		Watermark: file.Watermark, Reads: reads(s.Pipeline), Window: file.Window,
		Source: plan.Source{
			Name: s.Source.Name, Type: s.Source.Type, Object: read(s.Pipeline), Query: file.Table == "",
			Unreachable: s.Unreachable,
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

	// A window picks its chunks by what is recorded, so there the source comes
	// last; otherwise it is read, and let go of, first. PROTOTYPE (#259).
	sourceLast := file.Window != nil && file.Chunks != nil
	if s.Connection != nil && !sourceLast {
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
			// Load state is of the rows: with no table there is none.
			// PROTOTYPE (#252).
			if t.TableExists {
				if t.Watermark, t.WatermarkProblem, err = state.ReadWatermark(ctx, s.Environment, s.Project, s.Target.Key()); err != nil {
					return Facts{}, err
				}
				if t.Window, t.WindowProblem, err = state.ReadWindow(ctx, s.Environment, s.Project, s.Target.Key()); err != nil {
					return Facts{}, err
				}
			}
		}
	}
	if facts.Input.Target.TableExists && facts.Input.Target.Managed {
		if err := facts.readTarget(ctx, s); err != nil {
			return Facts{}, err
		}
	}
	if s.Connection != nil && sourceLast {
		facts.readSource(ctx, s)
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

// readSource opens the pipeline's source query for its columns; a failure is
// a fact. With no row to read, the query is closed at once.
func (f *Facts) readSource(ctx context.Context, s Subject) {
	q := queryOf(s.Pipeline)
	if s.Pipeline.File.Window != nil && q.Chunks != nil { // PROTOTYPE (#259)
		q.Within = func(typ string, values []string) (keep []bool, err error) {
			keep, f.Input.Source.WindowChunks, err = plan.PickChunks(f.Input, typ, values)
			f.Input.Source.AllChunks = len(values)
			return keep, err
		}
	}
	query, err := s.Connection.Open(ctx, q, extract.Options{
		TimeLimit: s.Pipeline.OwnTimeLimit(), Once: s.ColumnsOnly, Progress: s.Progress,
	})
	var invalid *extract.InvalidChunkValuesError
	switch {
	case errors.As(err, &invalid):
		f.Input.Source.InvalidChunkValues = invalid.Error()
		return
	case err != nil:
		f.Input.Source.MetadataError = err.Error()
		return
	}
	f.Input.Source.Columns = query.Columns()
	if s.ColumnsOnly {
		query.Close()
		return
	}
	f.Extract, f.After, f.From = query.Extract, query.After, query.From
}

// queryOf is the pipeline's source query, with everything of the pipeline a
// source may read it by.
func queryOf(p *project.Pipeline) extract.Query {
	q := extract.Query{
		Object: p.File.Table, Statement: p.SQL, Language: p.Language,
		Rename: p.File.Rename, Overrides: overrides(p.File),
		Watermark: p.File.Watermark != "" || p.File.Window != nil,
	}
	if chunks := p.File.Chunks; chunks != nil {
		q.Chunks = &extract.Chunks{Type: chunks.Type, Values: chunks.Values, Statement: p.ValuesStatement}
	}
	return q
}
