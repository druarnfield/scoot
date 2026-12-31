// SKETCH for #527. Declarations only: nothing here reads a source.
//
// Package sourcekind is the contract of a source kind before anything
// connects: the description. It imports no DuckDB and sits below project.
// Each kind's package (internal/kinds/<kind>) implements Description, the
// pure list (internal/kinds) holds them, and project, plan and cli read the
// list.
//
// It may import engine, source and definition: neither source nor definition
// imports project today (checked with go list at 315892c).
package sourcekind

import (
	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
)

// Description is one source kind, as everything that runs before a
// connection asks of it. This is the whole interface: eight methods, each
// required, and "none" is a value one returns (#524, point 1).
type Description interface {
	// Name is the kind as a source file's `type` writes it. It is also the
	// plan's source_type and a record's source_kind, so it never changes.
	Name() string
	// Wording is the kind as a sentence names it.
	Wording() Wording
	// New is an empty declaration of the kind, for the loader to decode a
	// source file into and for the schema to read by reflection.
	New() Declaration
	// Schema is what the schema of a source file of the kind has beyond its
	// struct.
	Schema() Schema
	// Reads says what a pipeline on the kind gives it to read, which decides
	// the keys the pipeline may declare. For a kind of file source the
	// answer holds the file facts (#524, point 9).
	Reads() Reads
	// Derive derives the target definition from the columns the source
	// gave. A step only this kind takes is inside it (#524, point 7).
	Derive(Extract) (Derived, error)
	// Watermark says what a watermark is on the kind (#524, point 6).
	Watermark() Watermark
	// OpeningProvesRead says whether opening a source query proves the
	// account may read its rows (#524, point 11).
	OpeningProvesRead() bool
}

// Declaration is one source file's keys, decoded: the kind's own struct
// behind three methods. project.Source holds one in place of its seven
// pointer fields. The kind's connection asserts it back to its own type to
// resolve it: that is the one type assertion the design has between the two
// halves of a kind.
//
// EnvVars is not here. Today it lists every Value field by hand for four
// kinds; the sketch has project collect them by reflection, as the decoder
// already walks the struct. If that is not wanted it is a fourth method.
type Declaration interface {
	// Check reports what is wrong with the keys as written.
	Check(Report)
	// Secrets are the values of the secret keys. An explicit list, so that
	// a key left out cannot be printed by an oversight of reflection.
	Secrets() []Value[string]
	// ResolveProblems are the problems of reading the connection values.
	ResolveProblems(path string, lookup Lookup) []engine.Problem
}

// Wording is a kind in a sentence. The schema's title is ASource with its
// first letter raised ("An S3 file source").
type Wording struct {
	// A is the kind's name with its article: "an s3", "a local".
	// project/files.go:40 aKind, byte for byte.
	A string
	// ASource is "an SSAS source", "an S3 file source", "an Oracle source".
	ASource string
}

// Schema is the extra rules of a source file's JSON schema.
type Schema struct {
	// Extra is merged into the object: SSAS's `not`, SFTP's `allOf`.
	Extra map[string]any
	// Enums are the closed value sets of string keys, by the Go field's
	// name. Type is not listed: it is always the kind's name.
	// (project/jsonschema.go:95 keys them "S3Source.TLSMin"; every kind's
	// struct is now called Source, so the key is the field alone.)
	Enums map[string][]string
}

// ---- What a pipeline gives a kind to read: one method, three answers ----

// Reads is Statements, TablesAndQueries or DataFiles.
type Reads interface{ reads() }

// Statements: the pipeline gives a statement in the server's own language,
// which scoot never rewrites (ssas). project applies the rules of a
// statement pipeline: statementKeys, language, chunks, the placeholder, the
// read-only guard, rename, the time limit.
type Statements struct{}

// TablesAndQueries: the pipeline gives a table, a query or a query file
// (oracle, sqlserver).
type TablesAndQueries struct{}

// DataFiles: the pipeline gives files and a format (local, sftp, ftp, s3).
// The two fields are the file facts a description states (#525, point 7).
type DataFiles struct {
	// InPlace says the data files are read where they are; otherwise they
	// are fetched to copies first.
	InPlace bool
	// ListedWhole says a file the source lists is never half written (s3),
	// so settled_for waits for nothing.
	ListedWhole bool
}

func (Statements) reads()       {}
func (TablesAndQueries) reads() {}
func (DataFiles) reads()        {}

// ---- The watermark: one method, three answers ----

// Watermark is NoWatermark, StartAtSource or RowAge.
type Watermark interface{ watermark() }

// NoWatermark: no pipeline on the kind can declare one (ssas).
type NoWatermark struct {
	// Reason is the kind's own, as validate gives it after "<a kind> source
	// takes no watermark: ". The sentences that only name the kind
	// (duplicate_keys, overlap, the sweep) are built from Wording.
	Reason string
}

// StartAtSource: the read can start at a value of the column, by a filter
// in the SELECT scoot generates (oracle, sqlserver). Less and Cut exist on
// this answer alone, so plan's two panics go.
type StartAtSource struct {
	// Family is the type family of a column, of a table or of a query; ""
	// when the column cannot carry a watermark.
	Family func(c source.Column, query bool) source.Family
	// Less is a recorded value less the overlap.
	Less func(c source.Column, value string, o source.Overlap) string
	// Cut is a start held to what its column can hold.
	Cut func(source.Start) string
}

// RowAge: the watermark is only the age of a row (ADR 0022). The family is
// taken from the type the column lands as, by shared code in plan, so the
// answer carries nothing.
type RowAge struct{}

func (NoWatermark) watermark()   {}
func (StartAtSource) watermark() {}
func (RowAge) watermark()        {}

// ---- The derivation ----

// Extract is what plan knows of an extract when it asks for the derivation.
type Extract struct {
	// Object is what the pipeline reads, as a message names it.
	Object  string
	Columns []source.Column
	// Query says the columns are a query's and not a table's.
	Query bool
	// Rename is the pipeline's rename. Only ssas reads it.
	Rename map[string]string
	// Parquet is set when the format is Parquet: how many of the last
	// columns are the pipeline's file columns and not the data's.
	Parquet *ParquetColumns
}

// ParquetColumns says where a Parquet extract's file columns start.
type ParquetColumns struct{ Parts, From int }

// Derived is a derivation. Columns are the extract's columns as they are
// named from here on: ssas gives them their target names, every other kind
// returns them as given.
type Derived struct {
	Definition definition.Definition
	Columns    []source.Column
}

// Refusal is a derivation refused for a reason of the kind's own, with the
// block plan gives byte for byte: the SSAS names that collide, a SQL Server
// query's code-page strings. Any other error of Derive is a refused type,
// which plan words itself as it does today (in.refusedType).
type Refusal struct {
	Code    engine.PipelineErrorCode
	Message string
}

func (r *Refusal) Error() string { return r.Message }
