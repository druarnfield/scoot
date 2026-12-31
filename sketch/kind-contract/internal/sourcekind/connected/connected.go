// SKETCH for #527. Declarations only.
//
// Package connected is the contract of a connected source kind: what
// extract.connected and extract.opened are today, exported so that a kind's
// connection can live in its own directory (#523, point 6). It imports
// DuckDB, so no pure package imports it.
//
// extract imports it and every connection; no connection imports extract.
package connected

import (
	"context"
	"errors"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind"
)

// Connection is the second half of a kind: one line of extract's list.
type Connection struct {
	// Kind is the description the connection is of. The test of #528 holds
	// the two lists to the same kinds by it.
	Kind sourcekind.Description
	// Connect turns a declaration into a connected source.
	Connect func(ctx context.Context, db *duck.DB, src Declared, lookup sourcekind.Lookup, o ConnectOptions) (Source, error)
}

// Declared is a source as declared: what project.Source holds, without
// project. The connection asserts Declaration to its kind's own type.
type Declared struct {
	Name, Path  string
	Declaration sourcekind.Declaration
}

// ConnectOptions: extract/connect.go:16, moved whole. Every kind is handed
// them, and only ssas reads Retry and Warn. That removes the one place
// where the seven connect functions differ in signature.
type ConnectOptions struct {
	Retry    bool
	Progress Progress
	Warn     func(format string, args ...any)
}

// Source is a connected source of one kind: extract/extract.go:173
// `connected`, exported.
type Source interface {
	// Open opens a source query and returns once its columns are known.
	Open(ctx context.Context, q Query, o Options) (Opened, error)
	// Check asks the source something it must answer.
	Check(ctx context.Context) (Checked, error)
	// Close releases the connection, and whatever is open on it.
	Close()
}

// Checked is what Check found. Today Note comes from the kind, AgeUnknown
// from an assertion to *fileSource (extract/connect.go:94) and the Reached
// sentence from a switch over kind (extract/files.go:290). All three are
// the connection's to say (#525, point 7), so extract names no kind and no
// concrete type for them.
type Checked struct {
	// Reached is what doctor's source_connects says was done.
	Reached string
	Note    string
	// AgeUnknown is empty for a source with no data files.
	AgeUnknown string
}

// ReachedByQuery is the sentence of a kind with a login and a query.
const ReachedByQuery = "connected and answered a query"

// Opened is a source query of one kind, its columns known:
// extract/extract.go:184 `opened`, exported.
type Opened interface {
	Columns() []source.Column
	Extract(ctx context.Context, duckTable string) (int64, error)
	Close() (reusable bool)
}

// ---- Optional interfaces of an opened query, found by type assertion ----

// Startable is an opened source query whose SELECT scoot generates: it can
// be told where to start, to read fewer columns, and to read ranges as
// well. It takes the place of startable, narrowable and ranged (#524, point
// 3): no kind offers one without the others. extract.SourceQuery keeps its
// three error sentences.
type Startable interface {
	StartAt(source.Start)
	ReadOnly(names []string) error
	AlsoRead([]source.Range) error
}

// ColumnsLacking: extract/extract.go:220, exported. Only ssas has one.
type ColumnsLacking interface {
	NoRow() bool
	AddColumns([]definition.Column)
}

// Listing, Previewer and FooterReader: the three of an opened query over
// data files (extract/files.go:193, preview.go, parquet.go), exported with
// their methods unchanged. The shared file source alone implements them.
type (
	Listing interface { /* Listed, ReadFiles, MarkFiles, Hash, FilesRead, NameValues, HoldsRow */
	}
	Previewer interface { /* FileRecords, FileSheets, DraftBook */
	}
	FooterReader interface { /* ComparesFiles, CompareFiles, FileFooter */
	}
)

// ---- What crosses the contract ----

// Query, Chunks, Options, Progress and the types they name (Files,
// FileColumn, Fetched, Chunk, Retry, FileRead, Address, Listing's result
// types): extract/extract.go:45-140 and extract/files.go:29-190, moved
// whole. extract keeps an alias for each (type Query = connected.Query), so
// pipelinerun and engine/local go on writing extract.Query.
type (
	Query struct { /* Object, Statement, Files, Startable, Language, Rename, Overrides, Chunks */
	}
	Options struct { /* TimeLimit, Once, Progress */
	}
	Progress struct { /* ChunkFinished, Retried, ValuesStatementRan, FileFinished, FilesFetched */
	}
	Address struct{ Kind, Host, Root string }
)

// ---- The names a failure has in common ----

// extract/extract.go:146. extract keeps the four as its own names
// (var ErrLoginRefused = connected.ErrLoginRefused), so errors.Is holds.
var (
	ErrUnreachable  = errors.New("could not connect to the source")
	ErrLoginRefused = errors.New("the source refused the login")
	ErrNoSuchObject = errors.New("the source has no such object")
	ErrTimeLimit    = errors.New("the read reached its time limit")
)

// Failure puts an error under one of those names: extract's `failure`.
func Failure(name, err error) error { panic("sketch") }

// UnwrappableQueryError and InvalidChunkValuesError move here too.

// ---- The mark of a failure that is already whole sentences ----

// InSentences marks a failure to connect whose message is whole sentences
// and ends in advice of its own, so plan adds none (#524, point 8). Only
// the ssas connection sets it, on exactly the errors plan/decide.go:429
// finds today: those whose text ends in a full stop.
func InSentences(err error) error { panic("sketch") }

// IsInSentences reports the mark. pipelinerun asks it when it fills the
// plan's input, which gains Source.UnreachableInSentences beside
// Source.Unreachable.
func IsInSentences(err error) bool { panic("sketch") }
