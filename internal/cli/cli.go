// Package cli owns the flags, the signals, the log line writer, the text and
// JSON rendering and the exit code. It reaches the engine only through the
// contract in engine and the implementation in engine/local.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
)

// The exit codes (step 1 spec, section 15).
const (
	ExitOK      = 0   // did its job, nothing bad found
	ExitProblem = 1   // did its job and reports a problem
	ExitFailed  = 2   // could not do its job: a usage error or an engine error
	ExitSIGINT  = 130 // ended by SIGINT
	ExitSIGTERM = 143 // ended by SIGTERM
)

const usage = `Usage:
  scoot run [--project-dir DIR] [--environment NAME]
            [--select SELECTOR...] [--exclude SELECTOR...]
                     run the selected pipelines against one environment, one
                     at a time; a failed pipeline run does not stop the rest
  scoot plan [--project-dir DIR] [--environment NAME] [--format text|json]
             [--select SELECTOR...] [--exclude SELECTOR...]
                     show what a run would do to each target, reading
                     metadata only: no source row is read, nothing is written
  scoot validate [--project-dir DIR] [--format text|json]
                     check the project's files without connecting to anything
  scoot --version    print the engine, DuckDB and extension versions
  scoot --help       print this help

  --project-dir DIR  the project directory; the default is the working directory
  --environment NAME, -e NAME
                     the environment to run or plan against; the default is
                     SCOOT_ENVIRONMENT, then the project's default_environment
  --select SELECTOR...
                     the pipelines to run or plan: each selector is a pipeline's
                     exact name or tag:TAG, and several select the union; the
                     default is every pipeline
  --exclude SELECTOR...
                     pipelines to leave out of the selection, written the same
  --format json      print the command's result as one JSON document

run writes log lines to stderr and nothing to stdout. plan and validate
write their result to stdout.

Exit codes: 0 nothing bad found, 1 a problem is reported (a pipeline run
failed, a plan has a blocked pipeline, validate found a problem), 2 scoot
could not do its job.
`

// App is the command line with everything it touches injected.
type App struct {
	// Stdout carries only a command's result; Stderr carries log lines and
	// errors.
	Stdout, Stderr io.Writer
	// LookupEnv looks up an environment variable; nil means none is set.
	LookupEnv func(name string) (string, bool)
	// Versions is the engine's version function.
	Versions func(context.Context, engine.Options) (engine.Versions, error)
	// Engine makes the engine an operation runs on.
	Engine func(engine.Options) engine.Engine
	// Now is the clock for log lines; nil means time.Now.
	Now func() time.Time
}

// Main runs the scoot command against the process and the local engine, and
// returns the exit code.
func Main() int {
	app := App{
		Stdout:    os.Stdout,
		Stderr:    os.Stderr,
		LookupEnv: os.LookupEnv,
		Versions:  local.Versions,
		Engine:    func(opts engine.Options) engine.Engine { return local.New(opts) },
	}
	return app.Run(context.Background(), os.Args[1:])
}

// usageError is a fault in the command line. It never reaches the engine.
type usageError string

func (e usageError) Error() string { return string(e) + "; see scoot --help for usage" }

// Run runs one command line (without the program name) and returns the exit
// code. A panic anywhere below is caught here, logged as one ERROR line and
// exits 2.
func (a App) Run(ctx context.Context, args []string) (code int) {
	defer func() {
		if r := recover(); r != nil {
			a.logError(fmt.Sprintf("internal error: %v", r))
			code = ExitFailed
		}
	}()
	code, err := a.run(ctx, args)
	if err != nil {
		// An invalid project's problems come first, as validate prints
		// them, then the one ERROR line.
		var engErr *engine.Error
		if errors.As(err, &engErr) {
			for _, p := range engErr.Problems {
				fmt.Fprintf(a.Stderr, "%s:%d: %s\n", p.Path, p.Line, oneLine(p.Message))
			}
		}
		a.logError(err.Error())
		return ExitFailed
	}
	return code
}

// run returns the exit code of a command that did its job, or the error of
// one that could not.
func (a App) run(ctx context.Context, args []string) (int, error) {
	if len(args) == 0 {
		return 0, usageError("no command given")
	}
	switch arg := args[0]; {
	case arg == "--help" || arg == "-h":
		_, err := io.WriteString(a.Stdout, usage)
		return ExitOK, err
	case flagName(arg) == "--version":
		if len(args) > 1 || arg != "--version" {
			return 0, usageError("--version takes no arguments")
		}
		return ExitOK, a.version(ctx)
	case arg == "validate":
		return a.validate(ctx, args[1:])
	case arg == "run":
		return a.runCommand(ctx, args[1:])
	case arg == "plan":
		return a.planCommand(ctx, args[1:])
	case strings.HasPrefix(arg, "-"):
		return 0, usageError(fmt.Sprintf("unknown flag %q", flagName(arg)))
	default:
		return 0, usageError(fmt.Sprintf("unknown command %q", arg))
	}
}

func (a App) version(ctx context.Context) error {
	v, err := a.Versions(ctx, a.engineOptions())
	if err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "scoot %s\nduckdb %s\n", v.Engine, v.DuckDB)
	for _, ext := range v.Extensions {
		fmt.Fprintf(&b, "%s %s\n", ext.Name, ext.Version)
	}
	_, err = io.WriteString(a.Stdout, b.String())
	return err
}

func (a App) engineOptions() engine.Options {
	lookup := a.LookupEnv
	if lookup == nil {
		lookup = func(string) (string, bool) { return "", false }
	}
	return engine.Options{LookupEnv: lookup, MinLevel: engine.LevelInfo}
}

// logError writes one text log line at ERROR: the UTC timestamp to the
// second, the level, "-" for no pipeline, and the message on one line.
func (a App) logError(msg string) {
	a.logLine(engine.LevelError, "", msg)
}

// logLine writes one text log line: the UTC timestamp to the second, the
// level, the pipeline's name or "-", and the message on one line.
func (a App) logLine(level engine.Level, pipeline, msg string) {
	now := time.Now
	if a.Now != nil {
		now = a.Now
	}
	if pipeline == "" {
		pipeline = "-"
	}
	fmt.Fprintf(a.Stderr, "%s %s %s %s\n", now().UTC().Format("2006-01-02T15:04:05Z"),
		strings.ToUpper(string(level)), pipeline, oneLine(msg))
}

// flagName is a flag as typed, without any =value.
func flagName(arg string) string {
	name, _, _ := strings.Cut(arg, "=")
	return name
}
