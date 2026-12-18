package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

// logRun runs a command against a run engine with the given variables, with
// stderr a terminal or not, and returns the result and the options the
// engine was made with.
func logRun(eng *runEngine, vars map[string]string, terminal bool, args ...string) (result, engine.Options) {
	var stdout, stderr bytes.Buffer
	var opts engine.Options
	app := cli.App{
		Stdout: &stdout, Stderr: &stderr, Terminal: terminal,
		Versions: fixedVersions,
		LookupEnv: func(name string) (string, bool) {
			v, ok := vars[name]
			return v, ok
		},
		Engine: func(o engine.Options) engine.Engine {
			opts = o
			eng.sink = o.Sink
			return eng
		},
		Now: func() time.Time { return time.Date(2026, 12, 18, 7, 30, 5, 123_456_789, time.UTC) },
	}
	code := app.Run(context.Background(), args)
	return result{code, stdout.String(), stderr.String()}, opts
}

// jsonLines decodes every line of stderr as one JSON object.
func jsonLines(t *testing.T, stderr string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSuffix(stderr, "\n"), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("a line is not one JSON object: %q: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}

func keys(m map[string]any) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func TestJSONLogLinesAreEventsWithTimeAndMsg(t *testing.T) {
	for name, how := range map[string]struct {
		vars map[string]string
		args []string
	}{
		"the flag":                {nil, []string{"run", "--log-format", "json"}},
		"the flag with =":         {nil, []string{"run", "--log-format=json"}},
		"the variable":            {map[string]string{"SCOOT_LOG_FORMAT": "json"}, []string{"run"}},
		"the flag beats the text": {map[string]string{"SCOOT_LOG_FORMAT": "text"}, []string{"run", "--log-format", "json"}},
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := logRun(succeededRun(), how.vars, false, how.args...)
			if r.code != 0 || r.stdout != "" {
				t.Fatalf("exit %d, stdout %q; want 0 and nothing on stdout", r.code, r.stdout)
			}
			lines := jsonLines(t, r.stderr)
			if len(lines) != 5 {
				t.Fatalf("%d lines, want 5:\n%s", len(lines), r.stderr)
			}
			// The time is UTC, RFC 3339 with milliseconds.
			for _, l := range lines {
				if l["time"] != "2026-12-18T07:30:05.123Z" {
					t.Errorf("time = %v", l["time"])
				}
			}
			// A run line: the five fields every line has.
			if got, want := keys(lines[0]), []string{"event", "level", "msg", "run_id", "time"}; !reflect.DeepEqual(got, want) {
				t.Errorf("run_started keys = %v, want %v", got, want)
			}
			if lines[0]["event"] != "run_started" || lines[0]["level"] != "info" || lines[0]["run_id"] != runID ||
				lines[0]["msg"] != "run "+runID+" started: project finance_dw, environment dev, 1 pipeline" {
				t.Errorf("run_started = %v", lines[0])
			}
			// A stage line adds the pipeline and what applies to it.
			if got, want := keys(lines[2]), []string{"duration_ms", "event", "level", "msg", "pipeline", "rows", "run_id", "stage", "time"}; !reflect.DeepEqual(got, want) {
				t.Errorf("stage_finished keys = %v, want %v", got, want)
			}
			if lines[2]["pipeline"] != "orders" || lines[2]["stage"] != "extract" || lines[2]["rows"] != 1234567.0 || lines[2]["duration_ms"] != 2100.0 {
				t.Errorf("stage_finished = %v", lines[2])
			}
			if lines[3]["outcome"] != "succeeded" {
				t.Errorf("pipeline_finished = %v", lines[3])
			}
			// The closing line is last.
			if lines[4]["event"] != "run_finished" {
				t.Errorf("the last line is %v", lines[4])
			}
		})
	}
}

func TestAJSONLineCarriesAPipelinesErrorAsAnObject(t *testing.T) {
	eng := succeededRun()
	num := 2628
	eng.events[3] = engine.Event{
		Event: engine.EventPipelineFinished, Level: engine.LevelError, RunID: ptr(runID), Pipeline: ptr("orders"),
		Outcome: ptr(engine.OutcomeFailed), DurationMS: ptr(int64(40)),
		Error:   &engine.PipelineError{Code: engine.FailLoadFailed, Message: "a slice failed", SQLErrorNumber: &num},
		Message: "failed: load_failed: a slice failed",
	}
	r, _ := logRun(eng, nil, false, "run", "--log-format", "json")
	line := jsonLines(t, r.stderr)[3]
	want := map[string]any{"code": "load_failed", "message": "a slice failed", "sql_error_number": 2628.0}
	if !reflect.DeepEqual(line["error"], want) || line["level"] != "error" || line["outcome"] != "failed" {
		t.Errorf("pipeline_finished = %v", line)
	}
}

func TestTheLogFormatIsTextByDefaultEvenOnATerminal(t *testing.T) {
	r, _ := logRun(succeededRun(), map[string]string{"NO_COLOR": "1"}, true, "run")
	if !strings.HasPrefix(r.stderr, "2026-12-18T07:30:05Z INFO - run ") {
		t.Errorf("stderr is not text lines:\n%s", r.stderr)
	}
}

func TestAnUnknownLogFormatOrLevelIsAUsageError(t *testing.T) {
	for name, how := range map[string]struct {
		vars map[string]string
		args []string
	}{
		"format flag":    {nil, []string{"run", "--log-format", "yaml"}},
		"format var":     {map[string]string{"SCOOT_LOG_FORMAT": "yaml"}, []string{"run"}},
		"level flag":     {nil, []string{"run", "--log-level", "verbose"}},
		"level is lower": {nil, []string{"run", "--log-level", "INFO"}},
	} {
		t.Run(name, func(t *testing.T) {
			var got engine.RunRequest
			eng := succeededRun()
			eng.request = &got
			r, _ := logRun(eng, how.vars, false, how.args...)
			msg := wantOneErrorLine(t, r)
			if !strings.Contains(msg, "--help") {
				t.Errorf("message %q does not point at the usage", msg)
			}
			if got.ProjectDir != "" {
				t.Error("a usage error reached the engine")
			}
		})
	}
}

func TestTheLogLevelIsTheEnginesMinimumLevel(t *testing.T) {
	for args, want := range map[string]engine.Level{
		"run":                        engine.LevelInfo,
		"run --log-level debug":      engine.LevelDebug,
		"run --log-level=warn":       engine.LevelWarn,
		"run --log-level error":      engine.LevelError,
		"validate --log-level debug": engine.LevelDebug,
		"plan --log-level warn":      engine.LevelWarn,
	} {
		eng := succeededRun()
		_, opts := logRun(eng, nil, false, strings.Fields(args)...)
		if opts.MinLevel != want {
			t.Errorf("%s: the engine's minimum level is %q, want %q", args, opts.MinLevel, want)
		}
	}
}

func TestColourOnlyWhenStderrIsATerminalAndNoColorIsUnset(t *testing.T) {
	cases := []struct {
		name     string
		terminal bool
		vars     map[string]string
		args     []string
		colour   bool
	}{
		{"a terminal", true, nil, []string{"run"}, true},
		{"not a terminal", false, nil, []string{"run"}, false},
		{"NO_COLOR set", true, map[string]string{"NO_COLOR": "1"}, []string{"run"}, false},
		{"NO_COLOR set but empty", true, map[string]string{"NO_COLOR": ""}, []string{"run"}, false},
		{"JSON is never coloured", true, nil, []string{"run", "--log-format", "json"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, _ := logRun(succeededRun(), c.vars, c.terminal, c.args...)
			if got := strings.Contains(r.stderr, "\x1b["); got != c.colour {
				t.Errorf("coloured = %v, want %v:\n%q", got, c.colour, r.stderr)
			}
			if c.colour && !strings.Contains(r.stderr, " orders extract finished: 1,234,567 rows in 2.1 s\n") {
				t.Errorf("colour changed more than the level:\n%q", r.stderr)
			}
		})
	}
}

func TestErrorLinesFollowTheLogFormat(t *testing.T) {
	// A usage error, with the format from the variable.
	r, _ := logRun(succeededRun(), map[string]string{"SCOOT_LOG_FORMAT": "json"}, false, "frobnicate")
	lines := jsonLines(t, r.stderr)
	if r.code != 2 || r.stdout != "" || len(lines) != 1 {
		t.Fatalf("exit %d, stdout %q, %d lines", r.code, r.stdout, len(lines))
	}
	if l := lines[0]; l["event"] != "log" || l["level"] != "error" || l["run_id"] != nil || !strings.Contains(l["msg"].(string), "frobnicate") {
		t.Errorf("error line = %v", l)
	}
	if _, has := lines[0]["run_id"]; !has {
		t.Error("the error line has no run_id")
	}

	// An invalid project: each problem, then the one error line.
	eng := &runEngine{err: &engine.Error{
		Code: engine.CodeInvalidProject, Message: "the project is not valid: 2 problems", Problems: invalidResult.Problems,
	}}
	r, _ = logRun(eng, nil, false, "run", "--log-format", "json")
	lines = jsonLines(t, r.stderr)
	if len(lines) != 3 {
		t.Fatalf("%d lines, want 3:\n%s", len(lines), r.stderr)
	}
	if lines[0]["msg"] != "scoot_project.yaml:9: password: a literal password is refused" || lines[0]["level"] != "error" {
		t.Errorf("problem line = %v", lines[0])
	}
	if lines[2]["msg"] != "invalid_project: the project is not valid: 2 problems" {
		t.Errorf("error line = %v", lines[2])
	}
}

func TestADebugEventKeepsItsLinesInJSONAndIsOneLineInText(t *testing.T) {
	eng := succeededRun()
	eng.events = append(eng.events[:4:4], engine.Event{
		Event: engine.EventLog, Level: engine.LevelDebug, RunID: ptr(runID), Pipeline: ptr("orders"),
		Message: "SELECT 1\nFROM x",
	}, eng.events[4])
	r, _ := logRun(eng, nil, false, "run", "--log-format", "json", "--log-level", "debug")
	if l := jsonLines(t, r.stderr)[4]; l["msg"] != "SELECT 1\nFROM x" || l["level"] != "debug" || l["event"] != "log" {
		t.Errorf("debug line = %v", l)
	}
	r, _ = logRun(eng, nil, false, "run", "--log-level", "debug")
	if !strings.Contains(r.stderr, "2026-12-18T07:30:05Z DEBUG orders SELECT 1 FROM x\n") {
		t.Errorf("text:\n%s", r.stderr)
	}
}
