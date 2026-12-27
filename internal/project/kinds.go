package project

import "fmt"

// SourceKinds are all the source kinds, each written as a source file's
// `type`, in the order a message lists them. A test walks them through every
// switch over source kind (internal/source_kinds_test.go).
var SourceKinds = []string{SourceOracle, SourceSQLServer, SourceSSAS}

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
