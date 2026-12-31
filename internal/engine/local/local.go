// Package local is the engine's implementation: everything across pipelines.
// Only cli and tests import it.
package local

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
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
	// pruneFor is how long a run may prune.
	pruneFor time.Duration
	// now is the machine's clock. A run or a plan takes it once, to tell
	// which data files are still within their settling time.
	now func() time.Time
}

// New returns an engine. It connects to nothing and loads nothing.
func New(opts engine.Options) *Engine {
	return &Engine{opts: opts, version: engine.Version(), pruneFor: pruneLimit, now: time.Now}
}

// Versions is the version function behind `scoot --version`. It starts up as
// every operation does, opening an in-memory DuckDB, and reports the engine
// version and the DuckDB version.
func Versions(ctx context.Context, opts engine.Options) (engine.Versions, error) {
	db, err := startUp(ctx, opts)
	if err != nil {
		return engine.Versions{}, err
	}
	defer db.Close()

	return engine.Versions{Engine: engine.Version(), DuckDB: db.Version}, nil
}

// startUp opens the in-memory DuckDB of one call. It loads no extension.
func startUp(ctx context.Context, opts engine.Options) (*duck.DB, error) {
	limit := memoryLimit(opts)
	db, err := duck.Open(ctx, duck.Options{TempDir: tempDir(opts), MemoryLimit: limit})
	if err != nil && limit != "" {
		var engErr *engine.Error
		if !errors.As(err, &engErr) {
			return nil, fmt.Errorf("%s: %w", engine.EnvMemoryLimit, err)
		}
	}
	return db, err
}

// startUpInMemory opens a DuckDB that writes nothing to disk, for the pipeline
// run, the preview or the draft of an encrypted workbook: its rows are held
// in memory alone, and what does not fit fails where it would have spilled
// (ADR 0027).
func startUpInMemory(ctx context.Context, opts engine.Options) (*duck.DB, error) {
	limit := memoryLimit(opts)
	// The temp directory is still where a fetched copy goes, which is the
	// workbook as its source has it: encrypted.
	db, err := duck.Open(ctx, duck.Options{NoTempDir: true, TempDir: tempDir(opts), MemoryLimit: limit})
	if err != nil && limit != "" {
		return nil, fmt.Errorf("%s: %w", engine.EnvMemoryLimit, err)
	}
	return db, err
}

// startUpFor opens the DuckDB a pipeline's data is read into by a command
// that reads one pipeline: one that writes nothing to disk where the pipeline
// declares a workbook's password.
func startUpFor(ctx context.Context, opts engine.Options, pipeline *project.Pipeline) (*duck.DB, error) {
	if pipeline.WorkbookPasswordVar() != "" {
		return startUpInMemory(ctx, opts)
	}
	return startUp(ctx, opts)
}

// inMemoryOnly is what a pipeline run says before it reads an encrypted
// workbook.
func inMemoryOnly(ctx context.Context, db *duck.DB, pipeline string) string {
	limit, err := db.MemoryLimit(ctx)
	if err != nil {
		limit = "DuckDB's"
	}
	return fmt.Sprintf("%s declares excel.password, so its rows are held in memory and never written to disk: the pipeline run fails if they do not fit in the memory limit of %s (%s)",
		pipeline, limit, engine.EnvMemoryLimit)
}

// outOfMemory is the failure of a pipeline run that held an encrypted
// workbook's rows in memory alone and ran out of it, in scoot's words, with
// DuckDB's after them; nil for any other failure.
func outOfMemory(failure *engine.PipelineError, pipeline, limit string) *engine.PipelineError {
	if failure == nil || !failure.OutOfMemory {
		return failure
	}
	said := *failure
	said.Message = fmt.Sprintf("the rows of %s did not fit in the memory limit of %s, and they are never written to disk, because the pipeline declares excel.password: raise %s, or run it where there is more memory; the target is untouched. DuckDB said: %s",
		pipeline, limit, engine.EnvMemoryLimit, failure.Message)
	if said.Recorded != "" {
		said.Recorded = said.Message
	}
	return &said
}

// tempDir is where DuckDB spills: SCOOT_TEMP_DIR, or the platform's default.
func tempDir(opts engine.Options) string {
	if dir := variable(opts, engine.EnvTempDir); dir != "" {
		return dir
	}
	return engine.DefaultTempDir()
}

// memoryLimit is SCOOT_MEMORY_LIMIT; empty leaves DuckDB's default, 80% of
// the machine's memory, or of the limit of its container or cgroup.
func memoryLimit(opts engine.Options) string { return variable(opts, engine.EnvMemoryLimit) }

// variable is a variable's value, empty when it is unset.
func variable(opts engine.Options, name string) string {
	if opts.LookupEnv == nil {
		return ""
	}
	v, _ := opts.LookupEnv(name)
	return v
}

// missingVariables is the error that names every variable of the names that
// is unset or empty, nil where none is. Where an env file was read, it says
// that the file does not set them either.
func missingVariables(opts engine.Options, names []string) error {
	missing := project.MissingEnvVars(func(name string) (string, bool) { return variable(opts, name), true }, names)
	if len(missing) == 0 {
		return nil
	}
	noun, verb := "the environment variable", "it is"
	if len(missing) > 1 {
		noun, verb = "the environment variables", "they are"
	}
	msg := fmt.Sprintf("%s %s must be set and not empty", noun, strings.Join(missing, ", "))
	if opts.EnvFile != "" {
		msg += fmt.Sprintf(": %s set in neither the shell nor the env file %s", verb, opts.EnvFile)
	}
	return engine.Errorf(engine.CodeMissingEnvVar, "%s", msg)
}

// cancelled makes a cancelled operation return the context's error and no
// result, whatever the statement or connection it was cancelled in said.
// Run does not use it: a cancelled run has pipeline runs to report.
func cancelled[R any](ctx context.Context, result *R, err *error) {
	if ctxErr := ctx.Err(); ctxErr != nil {
		var none R
		*result, *err = none, ctxErr
	}
}
