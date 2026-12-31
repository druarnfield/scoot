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
	"os/signal"
	"strings"
	"syscall"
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
  scoot init [DIR] [--name NAME] [--windows-auth] [--format text|json]
             [LOG FLAGS]
                     start a project in DIR, or in the working directory: a
                     project file with one environment, dev, which validate
                     accepts as written; the directories sources, pipelines
                     and queries; a scoot.env to fill in with the login; and a
                     .gitignore that keeps it out of the repository. A file that is there already is left as it
                     is, but for the lines a .gitignore lacks. Refused, with
                     nothing written, where there is a project already
  scoot run [--project-dir DIR] [--environment NAME] [--env-file PATH]
            [--select SELECTOR...] [--exclude SELECTOR...] [--run-key KEY]
            [--full-refresh | --reread | --reread-from VALUE | --sweep]
            [LOG FLAGS]
                     run the selected pipelines against one environment, one
                     at a time; a failed pipeline run does not stop the rest
  scoot plan [--project-dir DIR] [--environment NAME] [--env-file PATH]
             [--format text|json]
             [--select SELECTOR...] [--exclude SELECTOR...] [--run-key KEY]
             [--full-refresh | --reread | --reread-from VALUE | --sweep]
             [LOG FLAGS]
                     show what a run would do to each target, reading
                     metadata only: it reads no source row but a values
                     statement's, and nothing is written
  scoot status [--project-dir DIR] [--environment NAME] [--env-file PATH]
               [--format text|json]
               [--select SELECTOR...] [--exclude SELECTOR...] [--run RUN_ID]
               [LOG FLAGS]
  scoot status --runs [--limit N] [--project-dir DIR] [--environment NAME]
               [--env-file PATH] [--format text|json] [LOG FLAGS]
  scoot status --history PIPELINE [--limit N] [--project-dir DIR]
               [--environment NAME] [--env-file PATH] [--format text|json]
               [LOG FLAGS]
                     show each pipeline's latest outcome, error and last
                     success from the state schema, or with --run that run's
                     pipelines, or with --runs the recent runs, or with
                     --history one pipeline's pipeline runs and its target's
                     definition history. Nothing is written
  scoot files list PIPELINE [--file NAME...] [--project-dir DIR]
             [--environment NAME] [--env-file PATH] [--format text|json]
             [LOG FLAGS]
                     show the data files recorded as loaded into the
                     pipeline's target, from scoot's records alone
  scoot files forget PIPELINE --file NAME... [--dry-run] [--project-dir DIR]
             [--environment NAME] [--env-file PATH] [LOG FLAGS]
                     take data files out of that list, so that the next run
                     loads them again. The rows they gave stay in the target
  scoot files accept PIPELINE --file NAME... [--dry-run] [--project-dir DIR]
             [--environment NAME] [--env-file PATH] [LOG FLAGS]
                     record matching data files as loaded without loading
                     them, such as a broken one that stops its pipeline. Each
                     is read once, to hash it, so that a later change to it
                     is noticed. A full refresh reads them all the same
  scoot preview PIPELINE [--file NAME] [--records N|--all-records] [--table]
                [--all-files] [--project-dir DIR] [--env-file PATH]
                [--format text|json] [LOG FLAGS]
                     show what a pipeline would read from one of its data
                     files, against what it declares: the newest file that
                     matches, or the one --file names as scoot lists it. For
                     CSV, its header and its first 20 records, each beside
                     what it becomes: --records shows the first N of them
                     and --all-records every one. For a workbook, each sheet
                     row by row with what became of each row, and the values
                     of its first 20 rows of data, or as --records and
                     --all-records say; --table shows the table instead, and
                     the rows not read by reason. A workbook whose pipeline
                     lists no columns yet is shown as its stored cells, and
                     scoot suggest drafts them. For
                     Parquet, the file's columns and types, and with
                     --all-files the columns of every matching file compared.
                     It needs the pipeline's source and no environment, and
                     writes nothing
  scoot suggest PIPELINE|FILE [--sheet NAME] [--range CELLS]
                [--header ROW|FIRST:LAST] [--password-env NAME]
                [--records N|--all-records] [--table] [--project-dir DIR]
                [--env-file PATH] [--format text|json] [LOG FLAGS]
                     draft the declaration of a workbook's sheet table, for
                     you to check, and then preview what the draft reads.
                     PIPELINE is a pipeline with a source, files and format:
                     excel, whose newest matching workbook is drafted from,
                     with the password its excel block declares; FILE is the
                     path of an .xlsx or .xlsm file, and needs no project:
                     where it is encrypted, --password-env names the
                     environment variable that holds its password.
                     --sheet names the sheet, --range the cells to look in,
                     as B:J, and --header the header's row, as 3, or its
                     first and last rows, as 3:4. The draft is a guess, the
                     only one scoot makes: its source, target and strategy
                     are blank, so validate refuses it as it stands. The
                     preview shows the values of the first 10 rows of data
                     and of the last 5 of each sheet, or of the first
                     --records N, or with --all-records of every row, and
                     with --table the table. It writes no file
  scoot validate [--project-dir DIR] [--format text|json] [LOG FLAGS]
                     check the project's files without connecting to anything
  scoot doctor [--project-dir DIR] [--environment NAME] [--env-file PATH]
               [--format text|json] [LOG FLAGS]
                     check that this machine or container can run the
                     project: versions, the CA bundle, the temp directory, every
                     variable, the environment and every source. Every check
                     runs even after another fails, and nothing is written to
                     a database. With no --project-dir and no project in the
                     working directory, only the checks that need no project
                     run
  scoot --version    print the engine and DuckDB versions
  scoot --help       print this help

  --name NAME        the new project's name, and its dev environment's
                     database; the default is made of the directory's name:
                     in lower case, with _ for every character but a to z, 0
                     to 9 and _
  --windows-auth     have the new project's dev environment log in as the
                     Windows account scoot runs as, with no user, password or
                     scoot.env
  --project-dir DIR  the project directory; the default is the working directory
  --environment NAME, -e NAME
                     the environment to run or plan against; the default is
                     SCOOT_ENVIRONMENT, then the project's default_environment
  --env-file PATH    a file of NAME=value lines, as Docker's --env-file takes,
                     that gives scoot the variables the shell has not set:
                     the shell's value wins. The default is scoot.env in the
                     project directory, when it is there. One log line names
                     the file that was read. validate and init read none
  --select SELECTOR...
                     the pipelines to run, plan or show: each selector is a pipeline's
                     exact name or tag:TAG, and several select the union; the
                     default is every pipeline
  --exclude SELECTOR...
                     pipelines to leave out of the selection, written the same
  --full-refresh     discard each selected target's rows and load the current
                     extract, whatever the pipeline's strategy; a protected
                     pipeline is skipped. plan --full-refresh shows the rows
                     that would be discarded
  --reread           read every row again and discard none: a merge passes
                     over its recorded watermark, or a damaged one, replaces
                     each row by its key and records a new watermark. It has
                     no effect where every run reads every row, which the log
                     says. Refused, with nothing run, when an append pipeline
                     is selected. plan --reread previews it
  --reread-from VALUE
                     read again from VALUE of the watermark column on, itself
                     included, with no overlap taken off, and discard no row.
                     It takes one selected pipeline, a merge with a watermark.
                     Write VALUE as plan shows a watermark, such as
                     "2026-12-20 10:00", 2026-12-20 or 1200. It is refused
                     where rows would be skipped: a value past where the run
                     starts without it, or a run that would read every row.
                     plan --reread-from previews it
  --sweep            compare the key and the watermark column of every source row
                     with the target before the read, for each selected merge
                     that reads a table or a query from its recorded watermark
                     on, and
                     read again the rows below that read that are missing or
                     differ: what arrived later than the overlap reaches. It
                     does not see a change that does not move the watermark
                     column. Rows the source no longer has are counted in a
                     warning, and stay. It has no effect on any other pipeline,
                     nor on a run that reads every row anyway, which plan and
                     the log say. Refused, with nothing run, beside --full-refresh,
                     --reread or --reread-from. plan --sweep previews it
  --run-key KEY      skip every pipeline that already succeeded in an earlier
                     run of this project and environment under the same key,
                     so that a retry redoes only what did not succeed. Free
                     text up to 200 characters, compared exactly; a key lasts
                     as long as its run is recorded, which is for ever unless
                     the environment sets retention_days. Give a retry the key
                     of the attempt before it and each schedule its own, such
                     as Airflow's run id
  --run RUN_ID       show one run: its outcome, run key and selectors, its
                     engine version, whether it was a full refresh or a
                     reread, who invoked it, and what each of its pipeline
                     runs recorded
  --runs             list the project's recent runs in the environment, newest
                     first: id, outcome, run key, start and duration. It does
                     not go with --run, --select or --exclude
  --history PIPELINE show one pipeline's pipeline runs, newest first, each as
                     --run shows it, and after a failure whether the
                     declaration changed between the last success and the
                     first failure after it. Before them, how its target's
                     definition changed. A pipeline deleted from the project
                     is shown from its records. It does not go with
                     --runs, --run, --select or --exclude
  --limit N          how many runs --runs lists, or pipeline runs --history
                     shows; the default is 20
  --file NAME...     the data files files list, forget or accept is about: each
                     is a file's exact name under its source's root, or a
                     file pattern, in quotes so that the shell leaves it
                     alone. forget and accept need it, and refuse the whole
                     request when one of them picks no file
  --dry-run          print what files forget or files accept would change,
                     and write nothing
  --format json      print the command's result as one JSON document
  --log-format text|json
                     the form of the log lines on stderr; the default is
                     SCOOT_LOG_FORMAT, then text. JSON lines are the contract
                     to parse; text lines are not
  --log-level debug|info|warn|error
                     the lowest level logged; the default is info. SQL
                     statements are logged at debug

Log lines are coloured only when stderr is a terminal and NO_COLOR is unset.

run writes log lines to stderr and nothing to stdout. plan, status, files,
validate, doctor, preview and init write their result to stdout.

Exit codes: 0 nothing bad found, 1 a problem is reported (a pipeline run
failed, a plan has a blocked pipeline, validate found a problem,
a doctor check failed, a preview shows what a run would fail on), 2 scoot could not do its job (status: the state
could not be read; status exits 0 whatever outcomes it shows), 130 ended by SIGINT,
143 ended by SIGTERM. When more than one applies the highest wins. A warning
never changes the exit code.

SIGINT and SIGTERM stop a run cleanly within about 5 seconds: the pipeline
run in flight changes nothing and is recorded as interrupted. A second
signal exits at once.
`

// App is the command line with everything it touches injected.
type App struct {
	// Stdout carries only a command's result; Stderr carries log lines and
	// errors.
	Stdout, Stderr io.Writer
	// LookupEnv looks up an environment variable; nil means none is set.
	LookupEnv func(name string) (string, bool)
	// Setenv puts a variable taken from an env file into the process's own
	// environment, for what reads it there and not through LookupEnv: Go's
	// TLS reads SSL_CERT_FILE and SSL_CERT_DIR so. nil means nothing does.
	Setenv func(name, value string) error
	// Versions is the engine's version function.
	Versions func(context.Context, engine.Options) (engine.Versions, error)
	// Engine makes the engine an operation runs on.
	Engine func(engine.Options) engine.Engine
	// Now is the clock for log lines; nil means time.Now.
	Now func() time.Time
	// Terminal says stderr is a terminal: log lines are then coloured,
	// unless NO_COLOR is set. It never chooses the log format.
	Terminal bool
	// Signals delivers SIGINT and SIGTERM; nil means none ever comes. The
	// first cancels the command, which then stops by itself.
	Signals <-chan os.Signal
	// Exit ends the process at once with a code: what a second signal does.
	Exit func(code int)
	// StopWithin is how long a command cancelled by a signal is given to
	// stop by itself before the process is ended as a second signal ends
	// it; zero means DefaultStopWithin.
	StopWithin time.Duration

	// log writes the log lines of the command being run.
	log *logger
	// envFileRead is the env file the command read, empty where it read none.
	envFileRead string
	// flagsAsked, where set, is given the flags the command takes in place
	// of running it: how Flags asks.
	flagsAsked *[]string
}

// Main runs the scoot command against the process and the local engine, and
// returns the exit code.
func Main() int {
	// Room for the second signal while the first is being handled.
	received := make(chan os.Signal, 2)
	signal.Notify(received, syscall.SIGINT, syscall.SIGTERM)
	app := App{
		Signals:   received,
		Exit:      os.Exit,
		Stdout:    os.Stdout,
		Stderr:    os.Stderr,
		LookupEnv: os.LookupEnv,
		Setenv:    os.Setenv,
		Versions:  local.Versions,
		Engine:    func(opts engine.Options) engine.Engine { return local.New(opts) },
		Terminal:  isTerminal(os.Stderr),
	}
	return app.Run(context.Background(), os.Args[1:])
}

// usageError is a fault in the command line. It never reaches the engine.
type usageError string

func (e usageError) Error() string { return string(e) + "; see scoot --help for usage" }

// Run runs one command line (without the program name) and returns the exit
// code. A panic anywhere below is caught here, logged as one ERROR line and
// exits 2.
//
// SIGINT and SIGTERM cancel the command: one WARN line says which signal was
// received, and the exit code is then the signal's, whatever else the command
// would have exited with, because the highest code wins.
func (a App) Run(ctx context.Context, args []string) (code int) {
	a.log = a.newLogger()
	ctx, signals := a.watch(ctx)
	defer func() {
		if received := signals.done(); received != nil {
			code = signalExit(received)
		}
	}()
	defer func() {
		if r := recover(); r != nil {
			a.logError(fmt.Sprintf("internal error: %v", r))
			code = ExitFailed
		}
	}()
	code, err := a.run(ctx, args)
	if err != nil && signals.received() != nil && errors.Is(err, context.Canceled) {
		// The command was cancelled by the signal, which has its own line.
		return ExitFailed
	}
	if err != nil {
		// An invalid project's problems come first, as validate prints
		// them, then the one ERROR line.
		var engErr *engine.Error
		if errors.As(err, &engErr) && len(engErr.Problems) > 0 {
			for _, p := range engErr.Problems {
				a.log.problem(fmt.Sprintf("%s:%d: %s", p.Path, p.Line, p.Message))
			}
			// Each is said above, and not again in the line that closes.
			a.logError(engErr.Summary())
			return ExitFailed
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
	case arg == "init":
		return a.initCommand(ctx, args[1:])
	case arg == "validate":
		return a.validate(ctx, args[1:])
	case arg == "run":
		return a.runCommand(ctx, args[1:])
	case arg == "plan":
		return a.planCommand(ctx, args[1:])
	case arg == "doctor":
		return a.doctorCommand(ctx, args[1:])
	case arg == "status":
		return a.statusCommand(ctx, args[1:])
	case arg == "files":
		return a.filesCommand(ctx, args[1:])
	case arg == "preview":
		return a.previewCommand(ctx, args[1:])
	case arg == "suggest":
		return a.suggestCommand(ctx, args[1:])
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
	_, err = io.WriteString(a.Stdout, b.String())
	return err
}

func (a App) engineOptions() engine.Options {
	return engine.Options{LookupEnv: a.lookupEnv, EnvFile: a.envFileRead, MinLevel: a.log.minLevel(), StagePoints: a.stagePoints()}
}

// lookupEnv looks up a variable through the app's lookup; none is set when
// there is none.
func (a App) lookupEnv(name string) (string, bool) {
	if a.LookupEnv == nil {
		return "", false
	}
	return a.LookupEnv(name)
}

// logError writes one log line at ERROR, about no run.
func (a App) logError(msg string) {
	a.log.line(engine.LevelError, msg)
}

// isTerminal says a file is a terminal (a character device).
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// flagName is a flag as typed, without any =value.
func flagName(arg string) string {
	name, _, _ := strings.Cut(arg, "=")
	return name
}
