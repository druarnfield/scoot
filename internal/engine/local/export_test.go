package local

import (
	"time"

	"github.com/druarnfield/scoot/internal/engine"
)

// NewVersion is an engine that reports the given version: the test binary
// is a dev build, which compares no version.
func NewVersion(opts engine.Options, version string) *Engine {
	e := New(opts)
	e.version = version
	return e
}

// NewProgress is an engine that logs a running stage's progress at the given
// interval instead of every 60 seconds.
func NewProgress(opts engine.Options, every time.Duration) *Engine {
	e := New(opts)
	e.progressEvery = every
	return e
}

// NewPruneFor is an engine whose runs prune for at most the given time
// instead of 60 seconds.
func NewPruneFor(opts engine.Options, limit time.Duration) *Engine {
	e := New(opts)
	e.pruneFor = limit
	return e
}

// NewClock is an engine that takes the time a settling time is counted back
// from off the clock given instead of the machine's.
func NewClock(opts engine.Options, now func() time.Time) *Engine {
	e := New(opts)
	e.now = now
	return e
}
