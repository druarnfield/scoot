package cli

import (
	"context"

	"github.com/druarnfield/scoot/internal/engine"
)

// EnvEnvironment names the variable that chooses the environment when
// --environment is not given.
const EnvEnvironment = "SCOOT_ENVIRONMENT"

// runCommand is `scoot run`. It has no result document: everything it prints
// is a log line on stderr, the closing line last.
func (a App) runCommand(ctx context.Context, args []string) (int, error) {
	projectDir, environment := ".", ""
	selectors, excludes := []string{}, []string{}
	err := flags{
		"--project-dir": &projectDir, "--environment": &environment, "-e": &environment,
		"--select": &selectors, "--exclude": &excludes,
	}.parse("run", args)
	if err != nil {
		return 0, err
	}
	opts := a.engineOptions()
	// The environment is chosen by the flag, else the variable, else the
	// project's default, which an empty name asks the engine for.
	if environment == "" {
		environment, _ = opts.LookupEnv(EnvEnvironment)
	}
	opts.Sink = textLog{a}

	result, err := a.Engine(opts).Run(ctx, engine.RunRequest{
		ProjectDir: projectDir, Environment: environment, Select: selectors, Exclude: excludes,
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

// textLog writes each event of a run as one text log line. The run's last
// event is its closing line.
type textLog struct {
	app App
}

func (l textLog) Event(ev engine.Event) {
	pipeline := ""
	if ev.Pipeline != nil {
		pipeline = *ev.Pipeline
	}
	l.app.logLine(ev.Level, pipeline, ev.Message)
}
