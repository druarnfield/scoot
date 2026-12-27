package project

import (
	"fmt"
	"slices"
)

// SourceKinds are all the source kinds, each written as a source file's
// `type`, in the order a message lists them. A test walks them through every
// switch over source kind (internal/source_kinds_test.go).
var SourceKinds = []string{SourceOracle, SourceSQLServer, SourceSSAS, SourceLocal, SourceSFTP, SourceFTP}

// FileSourceKinds are the kinds of file source: a source of one holds data
// files and no source object, and a pipeline reads it with `files`.
var FileSourceKinds = []string{SourceLocal, SourceSFTP, SourceFTP}

// unbuiltKinds are the kinds of file source the spec has and this engine
// does not yet read. A source file of one is refused by name, so that a
// half-built engine never reads a project it cannot run (file sources spec
// #394, section 2). A kind moves from here to SourceKinds and FileSourceKinds
// when it is built.
var unbuiltKinds = []string{"s3"}

// IsFileSource reports whether a source kind is a kind of file source.
func IsFileSource(kind string) bool { return slices.Contains(FileSourceKinds, kind) }

// UnnamedKindError is what a switch over source kinds fails with on a kind it
// does not name. It is a fault of scoot's own, a kind that was added and
// missed there, so a switch that returns no error panics with it.
type UnnamedKindError struct {
	// Switch is what was asked of the kind.
	Switch string
	Kind   string
}

func (e *UnnamedKindError) Error() string {
	return fmt.Sprintf("%s: the source kind %q is not named there", e.Switch, e.Kind)
}
