// Package cli owns the flags, the signals, the log line writer, the text and
// JSON rendering and the exit code. It reaches the engine only through the
// contract in engine and the implementation in engine/local.
package cli

import (
	"context"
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
  scoot --version    print the engine, DuckDB and extension versions
  scoot --help       print this help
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
	if err := a.run(ctx, args); err != nil {
		a.logError(err.Error())
		return ExitFailed
	}
	return ExitOK
}

func (a App) run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return usageError("no command given")
	}
	switch arg := args[0]; {
	case arg == "--help" || arg == "-h":
		_, err := io.WriteString(a.Stdout, usage)
		return err
	case flagName(arg) == "--version":
		if len(args) > 1 || arg != "--version" {
			return usageError("--version takes no arguments")
		}
		return a.version(ctx)
	case strings.HasPrefix(arg, "-"):
		return usageError(fmt.Sprintf("unknown flag %q", flagName(arg)))
	default:
		return usageError(fmt.Sprintf("unknown command %q", arg))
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
	now := time.Now
	if a.Now != nil {
		now = a.Now
	}
	msg = strings.Join(strings.Fields(msg), " ")
	fmt.Fprintf(a.Stderr, "%s ERROR - %s\n", now().UTC().Format("2006-01-02T15:04:05Z"), msg)
}

// flagName is a flag as typed, without any =value.
func flagName(arg string) string {
	name, _, _ := strings.Cut(arg, "=")
	return name
}
