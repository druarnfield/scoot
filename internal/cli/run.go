package cli

import (
	"context"
	"fmt"
	"unicode/utf16"

	"github.com/druarnfield/scoot/internal/engine"
)

// EnvEnvironment names the variable that chooses the environment when
// --environment is not given.
const EnvEnvironment = "SCOOT_ENVIRONMENT"

// runCommand is `scoot run`. It has no result document: everything it prints
// is a log line on stderr, the closing line last.
func (a App) runCommand(ctx context.Context, args []string) (int, error) {
	projectDir, environment, rereadFrom := ".", "", ""
	selectors, excludes := []string{}, []string{}
	var key runKey
	var fullRefresh, reread, sweep bool
	var env envFile
	var log logOptions
	err := a.parse(log.add(env.add(key.add(flags{
		"--project-dir": &projectDir, "--environment": &environment, "-e": &environment,
		"--select": &selectors, "--exclude": &excludes, "--full-refresh": &fullRefresh, "--reread": &reread, "--reread-from": &rereadFrom,
		"--sweep": &sweep,
	}))), "run", args)
	if err == nil {
		err = key.check()
	}
	if err == nil {
		err = a.applyLog(log)
	}
	if err != nil {
		return 0, err
	}
	if err := a.useEnvFile(env, projectDir, log); err != nil {
		return 0, err
	}
	opts := a.engineOptions()
	// The environment is chosen by the flag, else the variable, else the
	// project's default, which an empty name asks the engine for.
	if environment == "" {
		environment, _ = opts.LookupEnv(EnvEnvironment)
	}
	opts.Sink = a.log

	result, err := a.Engine(opts).Run(ctx, engine.RunRequest{
		ProjectDir: projectDir, Environment: environment, Select: selectors, Exclude: excludes,
		FullRefresh: fullRefresh, Reread: reread, RereadFrom: rereadFrom, Sweep: sweep, RunKey: string(key),
	})
	if err != nil {
		// A run that was stopped early has already logged why, before its
		// closing line, which stays the last line.
		if result.RunID != "" {
			return ExitFailed, nil
		}
		return 0, err
	}
	if result.Outcome != engine.OutcomeSucceeded {
		return ExitProblem, nil
	}
	return ExitOK, nil
}

// RunKeyLimit is the most characters a run key has: what the state schema's
// runs table holds, counted as SQL Server counts them, in UTF-16 code units.
const RunKeyLimit = 200

// runKey is the value of --run-key on run and plan: free text, passed to
// the engine as written. Empty when the flag was not given.
type runKey string

func (k *runKey) add(f flags) flags {
	f["--run-key"] = (*string)(k)
	return f
}

// check refuses a key the runs table cannot hold. The message does not
// repeat the key.
func (k runKey) check() error {
	if n := len(utf16.Encode([]rune(string(k)))); n > RunKeyLimit {
		return usageError(fmt.Sprintf("--run-key takes up to %d characters, found %d", RunKeyLimit, n))
	}
	return nil
}
