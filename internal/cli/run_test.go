package cli_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

// runEngine answers Run with a canned result after sending canned events to
// the sink the command gave it.
type runEngine struct {
	fakeEngine
	events  []engine.Event
	result  engine.RunResult
	err     error
	request *engine.RunRequest
	sink    engine.Sink
}

func (f *runEngine) Run(_ context.Context, req engine.RunRequest) (engine.RunResult, error) {
	if f.request != nil {
		*f.request = req
	}
	for _, ev := range f.events {
		f.sink.Event(ev)
	}
	return f.result, f.err
}

func runCommand(eng *runEngine, vars map[string]string, args ...string) result {
	var stdout, stderr bytes.Buffer
	app := cli.App{
		Stdout: &stdout, Stderr: &stderr,
		Versions: fixedVersions,
		LookupEnv: func(name string) (string, bool) {
			v, ok := vars[name]
			return v, ok
		},
		Engine: func(opts engine.Options) engine.Engine {
			eng.sink = opts.Sink
			return eng
		},
		Now: func() time.Time { return time.Date(2026, 12, 18, 7, 30, 5, 999, time.UTC) },
	}
	code := app.Run(context.Background(), args)
	return result{code, stdout.String(), stderr.String()}
}

func ptr[T any](v T) *T { return &v }

const runID = "0193d2a4-7c1e-7b2a-9f3e-5a6b7c8d9e0f"

func succeededRun() *runEngine {
	return &runEngine{
		events: []engine.Event{
			{Event: engine.EventRunStarted, Level: engine.LevelInfo, RunID: ptr(runID),
				Message: "run " + runID + " started: project finance_dw, environment dev, 1 pipeline"},
			{Event: engine.EventPipelineStarted, Level: engine.LevelInfo, RunID: ptr(runID), Pipeline: ptr("orders"),
				Message: "started: full into dw.stg.orders"},
			{Event: engine.EventStageFinished, Level: engine.LevelInfo, RunID: ptr(runID), Pipeline: ptr("orders"),
				Stage: ptr(engine.StageExtract), Rows: ptr(int64(1234567)), DurationMS: ptr(int64(2100)),
				Message: "extract finished: 1,234,567 rows in 2.1 s"},
			{Event: engine.EventPipelineFinished, Level: engine.LevelInfo, RunID: ptr(runID), Pipeline: ptr("orders"),
				Outcome: ptr(engine.OutcomeSucceeded), Message: "succeeded: created dw.stg.orders with 1,234,567 rows in 4.0 s"},
			{Event: engine.EventRunFinished, Level: engine.LevelInfo, RunID: ptr(runID), Outcome: ptr(engine.OutcomeSucceeded),
				Message: "run " + runID + " succeeded in 4.2 s: 1 succeeded"},
		},
		result: engine.RunResult{RunID: runID, Outcome: engine.OutcomeSucceeded, Counts: engine.RunCounts{Succeeded: 1}},
	}
}

func TestRunPrintsOnlyLogLinesOnStderrWithTheClosingLineLast(t *testing.T) {
	r := runCommand(succeededRun(), nil, "run")
	if r.code != 0 {
		t.Errorf("exit %d, want 0", r.code)
	}
	if r.stdout != "" {
		t.Errorf("stdout = %q; run has no result document", r.stdout)
	}
	// UTC timestamp to the second, level, pipeline or "-", message.
	want := "2026-12-18T07:30:05Z INFO - run " + runID + " started: project finance_dw, environment dev, 1 pipeline\n" +
		"2026-12-18T07:30:05Z INFO orders started: full into dw.stg.orders\n" +
		"2026-12-18T07:30:05Z INFO orders extract finished: 1,234,567 rows in 2.1 s\n" +
		"2026-12-18T07:30:05Z INFO orders succeeded: created dw.stg.orders with 1,234,567 rows in 4.0 s\n" +
		"2026-12-18T07:30:05Z INFO - run " + runID + " succeeded in 4.2 s: 1 succeeded\n"
	if r.stderr != want {
		t.Errorf("stderr:\n%s\nwant:\n%s", r.stderr, want)
	}
}

func TestRunExitsOneWhenAPipelineRunFailed(t *testing.T) {
	eng := succeededRun()
	eng.events[3] = engine.Event{
		Event: engine.EventPipelineFinished, Level: engine.LevelError, RunID: ptr(runID), Pipeline: ptr("orders"),
		Outcome: ptr(engine.OutcomeFailed), Error: &engine.PipelineError{Code: engine.FailLoadFailed, Message: "a slice failed"},
		Message: "failed: load_failed: a slice\n of the load failed",
	}
	eng.events[4] = engine.Event{
		Event: engine.EventRunFinished, Level: engine.LevelError, RunID: ptr(runID), Outcome: ptr(engine.OutcomeFailed),
		Message: "run " + runID + " failed in 4.2 s: 0 succeeded, 1 failed",
	}
	eng.result = engine.RunResult{RunID: runID, Outcome: engine.OutcomeFailed, Counts: engine.RunCounts{Failed: 1}}

	r := runCommand(eng, nil, "run")
	if r.code != 1 || r.stdout != "" {
		t.Errorf("exit %d, stdout %q; want exit 1 and nothing on stdout", r.code, r.stdout)
	}
	lines := strings.Split(strings.TrimSuffix(r.stderr, "\n"), "\n")
	if len(lines) != 5 {
		t.Fatalf("%d lines, want 5 (a message stays on one line):\n%s", len(lines), r.stderr)
	}
	if want := "2026-12-18T07:30:05Z ERROR orders failed: load_failed: a slice of the load failed"; lines[3] != want {
		t.Errorf("outcome line:\n%s\nwant:\n%s", lines[3], want)
	}
	if want := "2026-12-18T07:30:05Z ERROR - run " + runID + " failed in 4.2 s: 0 succeeded, 1 failed"; lines[4] != want {
		t.Errorf("closing line:\n%s\nwant:\n%s", lines[4], want)
	}
}

func TestRunChoosesTheEnvironmentByFlagThenVariableThenTheProjectsDefault(t *testing.T) {
	cases := []struct {
		name string
		vars map[string]string
		args []string
		want string
	}{
		{"neither: the engine uses the project's default", nil, []string{"run"}, ""},
		{"the variable", map[string]string{"SCOOT_ENVIRONMENT": "prod"}, []string{"run"}, "prod"},
		{"the flag beats the variable", map[string]string{"SCOOT_ENVIRONMENT": "prod"}, []string{"run", "--environment", "dev"}, "dev"},
		{"the short flag", nil, []string{"run", "-e", "qa"}, "qa"},
		{"the flag with =", nil, []string{"run", "--environment=qa"}, "qa"},
		{"an empty variable is unset", map[string]string{"SCOOT_ENVIRONMENT": ""}, []string{"run"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got engine.RunRequest
			eng := succeededRun()
			eng.request = &got
			if r := runCommand(eng, c.vars, c.args...); r.code != 0 {
				t.Fatalf("exit %d: %s", r.code, r.stderr)
			}
			if got.Environment != c.want || got.ProjectDir != "." {
				t.Errorf("request = %+v, want environment %q in the working directory", got, c.want)
			}
		})
	}

	var got engine.RunRequest
	eng := succeededRun()
	eng.request = &got
	runCommand(eng, nil, "run", "--project-dir", "/project")
	if got.ProjectDir != "/project" {
		t.Errorf("project_dir = %q", got.ProjectDir)
	}
}

func TestRunPrintsAnInvalidProjectsProblemsThenOneErrorLineAndExitsTwo(t *testing.T) {
	eng := &runEngine{err: &engine.Error{
		Code: engine.CodeInvalidProject, Message: "the project is not valid: 2 problems",
		Problems: invalidResult.Problems,
	}}
	r := runCommand(eng, nil, "run")
	if r.code != 2 || r.stdout != "" {
		t.Errorf("exit %d, stdout %q; want exit 2 and nothing on stdout", r.code, r.stdout)
	}
	want := "scoot_project.yaml:9: password: a literal password is refused\n" +
		"pipelines/orders.yaml:3: target: \"orders\" is not schema.table or database.schema.table\n" +
		"2026-12-18T07:30:05Z ERROR - invalid_project: the project is not valid: 2 problems\n"
	if r.stderr != want {
		t.Errorf("stderr:\n%s\nwant:\n%s", r.stderr, want)
	}
}

func TestRunWithAnEngineErrorExitsTwo(t *testing.T) {
	for _, code := range []engine.ErrorCode{
		engine.CodeUnknownEnvironment, engine.CodeMissingEnvVar, engine.CodeEngineVersionMismatch, engine.CodeEnvironmentUnreachable,
	} {
		eng := &runEngine{err: &engine.Error{Code: code, Message: "why", Problems: []engine.Problem{}}}
		msg := wantOneErrorLine(t, runCommand(eng, nil, "run"))
		if want := string(code) + ": why"; msg != want {
			t.Errorf("message = %q, want %q", msg, want)
		}
	}
}

func TestRunUsageErrorsExitTwo(t *testing.T) {
	for name, args := range map[string][]string{
		"an unknown flag":          {"run", "--fail-fast"},
		"a format":                 {"run", "--format", "json"},
		"an argument":              {"run", "orders"},
		"an environment with none": {"run", "-e"},
	} {
		t.Run(name, func(t *testing.T) {
			var got engine.RunRequest
			eng := succeededRun()
			eng.request = &got
			msg := wantOneErrorLine(t, runCommand(eng, nil, args...))
			if !strings.Contains(msg, "--help") {
				t.Errorf("message %q does not point at the usage", msg)
			}
			if got.ProjectDir != "" {
				t.Errorf("a usage error reached the engine: %+v", got)
			}
		})
	}
}

func TestHelpListsRun(t *testing.T) {
	r := runWith(fakeEngine{}, "--help")
	for _, want := range []string{"scoot run", "--environment", "SCOOT_ENVIRONMENT", "--log-format", "SCOOT_LOG_FORMAT", "--log-level", "NO_COLOR"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("usage does not mention %s:\n%s", want, r.stdout)
		}
	}
}

// A run the engine stopped early returns its result so far and an error.
// The engine has already said why in its events, so the closing line stays
// the very last line and the exit code is 2.
func TestARunStoppedByAnUnwritableStateSchemaExitsTwoWithTheClosingLineLast(t *testing.T) {
	eng := succeededRun()
	eng.events = append(eng.events[:4],
		engine.Event{Event: engine.EventLog, Level: engine.LevelError, RunID: ptr(runID),
			Message: "state_unwritable: could not record the pipeline run of payments"},
		engine.Event{Event: engine.EventLog, Level: engine.LevelError, RunID: ptr(runID), Pipeline: ptr("ledger"),
			Error:   &engine.PipelineError{Code: engine.FailLockTimeout, Message: "waited 60 seconds"},
			Message: "failed in this run: lock_timeout: waited 60 seconds"},
		engine.Event{Event: engine.EventRunFinished, Level: engine.LevelError, RunID: ptr(runID), Outcome: ptr(engine.OutcomeFailed),
			Message: "run " + runID + " failed in 4.2 s: 1 succeeded, 1 failed, 2 not started"},
	)
	eng.result = engine.RunResult{RunID: runID, Outcome: engine.OutcomeFailed, Counts: engine.RunCounts{Succeeded: 1, Failed: 1, NotStarted: 2}}
	eng.err = &engine.Error{Code: engine.CodeStateUnwritable, Message: "could not record the pipeline run of payments", Problems: []engine.Problem{}}

	r := runCommand(eng, nil, "run")
	if r.code != 2 || r.stdout != "" {
		t.Errorf("exit %d, stdout %q; want exit 2 and nothing on stdout", r.code, r.stdout)
	}
	lines := strings.Split(strings.TrimSuffix(r.stderr, "\n"), "\n")
	want := []string{
		"2026-12-18T07:30:05Z ERROR - state_unwritable: could not record the pipeline run of payments",
		"2026-12-18T07:30:05Z ERROR ledger failed in this run: lock_timeout: waited 60 seconds",
		"2026-12-18T07:30:05Z ERROR - run " + runID + " failed in 4.2 s: 1 succeeded, 1 failed, 2 not started",
	}
	if len(lines) != 7 || strings.Join(lines[4:], "\n") != strings.Join(want, "\n") {
		t.Errorf("stderr:\n%s\nwant it to end:\n%s", r.stderr, strings.Join(want, "\n"))
	}
}
