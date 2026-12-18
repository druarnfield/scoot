// Package local is the engine's implementation: everything across pipelines.
// Only cli and tests import it.
package local

import (
	"context"
	"fmt"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
)

// Engine is the local engine. It is stateless between calls and safe to call
// concurrently: each call opens its own in-memory DuckDB and closes it before
// returning, so there is no close operation.
type Engine struct {
	opts engine.Options
	// version is the running engine's version.
	version string
	// progressEvery is how often a running stage reports its progress;
	// zero means every 60 seconds.
	progressEvery time.Duration
}

// New returns an engine. It connects to nothing and loads nothing.
func New(opts engine.Options) *Engine {
	return &Engine{opts: opts, version: engine.Version()}
}

// Versions is the version function behind `scoot --version`. It starts up as
// every operation does (an in-memory DuckDB with mssql loaded and checked
// against the lock), so a broken image fails here too, and reports the
// engine version, the DuckDB version and each locked extension's version.
func Versions(ctx context.Context, opts engine.Options) (engine.Versions, error) {
	db, err := startUp(ctx, opts)
	if err != nil {
		return engine.Versions{}, err
	}
	defer db.Close()

	v := engine.Versions{Engine: engine.Version(), DuckDB: db.Version, Extensions: []engine.ExtensionVersion{}}
	for _, ext := range engine.Extensions() {
		v.Extensions = append(v.Extensions, engine.ExtensionVersion{Name: ext.Name, Version: ext.Version})
	}
	return v, nil
}

// alwaysLoaded is the extension every operation needs: the target is SQL
// Server. A source extension is loaded only when a selected pipeline uses it.
const alwaysLoaded = "mssql"

// startUp opens the in-memory DuckDB of one call with mssql loaded, plus the
// named source extensions.
func startUp(ctx context.Context, opts engine.Options, sourceExtensions ...string) (*duck.DB, error) {
	var exts []engine.Extension
	for _, name := range append([]string{alwaysLoaded}, sourceExtensions...) {
		ext, ok := engine.LockedExtension(name)
		if !ok {
			return nil, &engine.Error{
				Code:     engine.CodeExtensionUnavailable,
				Message:  fmt.Sprintf("extension %s: expected an entry in the lock, found none", name),
				Problems: []engine.Problem{},
			}
		}
		exts = append(exts, ext)
	}
	return duck.Open(ctx, duck.Options{ExtensionDir: extensionDir(opts), Extensions: exts})
}

func extensionDir(opts engine.Options) string {
	if opts.LookupEnv != nil {
		if dir, ok := opts.LookupEnv(engine.EnvExtensionDir); ok && dir != "" {
			return dir
		}
	}
	return engine.DefaultExtensionDir
}
