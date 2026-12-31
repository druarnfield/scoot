// SKETCH for #527.
//
// Package ssas is the description of the ssas source kind: the kind that is
// least like the others. No SELECT is generated for it, it takes no
// watermark, it reads in chunks, and it may learn its columns late. It
// imports no DuckDB and no XMLA client.
//
// The contract has no method that exists for SSAS alone. What is its own is
// in four places:
//
//   - the server's column names are turned into target names inside Derive
//     (#524, point 7);
//   - "takes no watermark" is an answer of Watermark, with its reason;
//   - "opening does not prove the read" is an answer of OpeningProvesRead;
//   - chunks and columns known late are not asked of the description at
//     all: chunks are a field of the query (#524, point 5), and the late
//     columns an optional interface of the opened query, in ssasconn.
package ssas

import (
	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind"
)

// Kind is the ssas source kind.
var Kind sourcekind.Description = kind{}

type kind struct{}

func (kind) Name() string { return "ssas" }

func (kind) Wording() sourcekind.Wording {
	return sourcekind.Wording{A: "an ssas", ASource: "an SSAS source"}
}

func (kind) New() sourcekind.Declaration { return &Source{} }

func (kind) Schema() sourcekind.Schema {
	// An instance's port is looked up, so a source never gives both.
	return sourcekind.Schema{Extra: map[string]any{"not": map[string]any{"required": []any{"port", "instance"}}}}
}

// Reads: a statement in DAX or MDX, never rewritten.
func (kind) Reads() sourcekind.Reads { return sourcekind.Statements{} }

// Derive: plan/decide.go:1119-1130 and :1154, in one. The server's names
// are met here alone.
func (kind) Derive(e sourcekind.Extract) (sourcekind.Derived, error) {
	names, err := NameColumns(source.Names(e.Columns), e.Rename)
	if err != nil {
		// plan.invalidSSASNames, moved here with its two sentences: a
		// rename key the statement does not return (rename_column_missing),
		// or names that collide (column_name_collision).
		return sourcekind.Derived{}, refusedNames(e, err)
	}
	columns := make([]source.Column, len(e.Columns))
	copy(columns, e.Columns)
	for i, name := range names {
		columns[i].Name = name
	}
	// A statement's columns are what its schema block declares.
	def, err := FromStatement(columns)
	return sourcekind.Derived{Definition: def, Columns: columns}, err
}

func refusedNames(sourcekind.Extract, error) *sourcekind.Refusal { panic("sketch") }

// Watermark: none. validate says "watermark: an ssas source takes no
// watermark: " and then Reason (project/validate.go:435). The strategy is
// written out because this package cannot import project's constant.
func (kind) Watermark() sourcekind.Watermark {
	return sourcekind.NoWatermark{
		Reason: "scoot would have to add a filter to the statement, and it never rewrites a DAX or MDX statement; to read only some periods, use strategy group_replace with chunks",
	}
}

// OpeningProvesRead: no. Opening an MDX or DAX statement reads its schema
// and may read no row, so a clean plan does not prove the account may read
// the rows (cli/plan.go:162).
func (kind) OpeningProvesRead() bool { return false }

// ---- The declaration (project.SSASSource) ----

type Source struct {
	sourcekind.Fields `yaml:"-"`

	Type             string                   `yaml:"type" scoot:"required"`
	Host             sourcekind.Value[string] `yaml:"host" scoot:"required"`
	Port             sourcekind.Value[int]    `yaml:"port"`
	Instance         sourcekind.Value[string] `yaml:"instance"`
	Database         sourcekind.Value[string] `yaml:"database" scoot:"required"`
	User             sourcekind.Value[string] `yaml:"user" scoot:"required"`
	Password         sourcekind.Value[string] `yaml:"password" scoot:"required,ref"`
	ChunkConnections int                      `yaml:"chunk_connections"`
	TimeLimitMinutes int                      `yaml:"time_limit_minutes"`
}

// Check: the ssas arm of project/validate.go:128.
func (s *Source) Check(r sourcekind.Report) {
	sourcekind.CheckConnection(r, sourcekind.Connection{
		Host: s.Host, Port: s.Port, User: s.User, Password: s.Password,
		Named: map[string]sourcekind.Value[string]{"database": s.Database, "instance": s.Instance},
	})
	if s.Has("port") && s.Has("instance") {
		r.Add(s.At("instance"), "instance: it cannot be combined with port, because the port of an instance is looked up; remove one of the two")
	}
	if s.Has("chunk_connections") && s.ChunkConnections < 1 {
		r.Add(s.At("chunk_connections"), "chunk_connections: at least 1 is needed, found %d", s.ChunkConnections)
	}
	sourcekind.CheckTimeLimit(r, &s.Fields, s.TimeLimitMinutes)
}

func (s *Source) Secrets() []sourcekind.Value[string] {
	return []sourcekind.Value[string]{s.Password}
}

func (s *Source) ResolveProblems(path string, lookup sourcekind.Lookup) []engine.Problem {
	_, problems := s.ResolveAt(path, lookup)
	return problems
}

// Resolved was project.ResolvedSSASSource.
type Resolved struct { /* Host, Port, Instance, Database, User, Password, ChunkConnections, TimeLimit */
}

func (s *Source) ResolveAt(path string, lookup sourcekind.Lookup) (Resolved, []engine.Problem) {
	panic("sketch")
}

// ---- From definition/ssas.go and definition/ssasnames.go ----

func FromStatement(columns []source.Column) (definition.Definition, error)    { panic("sketch") }
func NameColumns(server []string, rename map[string]string) ([]string, error) { panic("sketch") }
func ShortName(server string) string                                          { panic("sketch") }
func ServerName(target string) string                                         { panic("sketch") }

// WHAT DOES NOT FIT, in two places:
//
//  1. THE RULES OF AN SSAS PIPELINE CANNOT MOVE HERE. #523 (point 2) and
//     #524 (point 5) put "what a pipeline may declare" and the chunk rules
//     in the description. But those rules read project.PipelineFile
//     (language, chunks, the placeholder, the read-only guard, rename, the
//     time limit: project/ssas.go and guard.go, 372 lines), and this
//     package cannot import project, which imports the list that imports
//     this package. So the sketch has the description ANSWER (Reads returns
//     Statements) and leaves the rules of a statement pipeline in project,
//     named for what the pipeline gives and not for the kind. project then
//     names no kind, yet a second kind that took statements would get
//     SSAS's rules. The other way is to move the pipeline file's types
//     below sourcekind too, which is most of project/schema.go.
//
//  2. pipelinerun CALLS TWO OF THE FUNCTIONS ABOVE.
//     pipelinerun/inspect.go:465 and :476 (takeColumns) call NameSSASColumns
//     and ServerSSASName, and pipelinerun may name no kind
//     (TestTheEngineNamesNoSourceKind). Either the two stay in definition,
//     against #523 point 4, or takeColumns' naming moves behind
//     connected.ColumnsLacking, which then takes the target's columns and
//     the rename and names them itself in ssasconn.
