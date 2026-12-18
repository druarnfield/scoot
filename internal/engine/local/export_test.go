package local

import "github.com/druarnfield/scoot/internal/engine"

// NewVersion is an engine that reports the given version: the test binary
// is a dev build, which compares no version.
func NewVersion(opts engine.Options, version string) *Engine {
	e := New(opts)
	e.version = version
	return e
}
