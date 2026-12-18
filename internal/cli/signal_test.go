package cli_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

// signalledEngine is a run that is sent signals while it runs. It starts,
// has each signal delivered to the command line, and then stops as the real
// engine does when its context is cancelled: with the closing line and an
// interrupted result. With deaf set it never stops by itself.
type signalledEngine struct {
	fakeEngine
	sink    engine.Sink
	signals chan os.Signal
	send    []os.Signal
	deaf    bool
	// stopWithin is how long the command line waits for a cancelled run.
	stopWithin time.Duration
	// release ends a deaf run.
	release chan struct{}
	// result and err are returned in place of the interrupted result when
	// set.
	result *engine.RunResult
	err    error
}

func (f *signalledEngine) Run(ctx context.Context, _ engine.RunRequest) (engine.RunResult, error) {
	f.sink.Event(engine.Event{Event: engine.EventRunStarted, Level: engine.LevelInfo, RunID: ptr(runID),
		Message: "run " + runID + " started: project finance_dw, environment dev, 1 pipeline"})
	for _, s := range f.send {
		f.signals <- s
	}
	if f.deaf {
		<-f.release
		return engine.RunResult{}, errors.New("the run was left behind")
	}
	select {
	case <-ctx.Done():
	case <-time.After(10 * time.Second):
		return engine.RunResult{}, errors.New("the run's context was never cancelled")
	}
	if f.err != nil || f.result != nil {
		var result engine.RunResult
		if f.result != nil {
			result = *f.result
		}
		return result, f.err
	}
	f.sink.Event(engine.Event{Event: engine.EventRunFinished, Level: engine.LevelWarn, RunID: ptr(runID),
		Outcome: ptr(engine.OutcomeInterrupted), Message: "run " + runID + " interrupted in 1.2 s: 0 succeeded, 1 interrupted"})
	return engine.RunResult{RunID: runID, Outcome: engine.OutcomeInterrupted, Counts: engine.RunCounts{Interrupted: 1}}, nil
}

// signalled runs `scoot run` on the engine and returns what it printed, its
// exit code and the codes it tried to exit the process with meanwhile.
func signalled(eng *signalledEngine, args ...string) (result, []int) {
	var stdout, stderr bytes.Buffer
	eng.signals = make(chan os.Signal)
	eng.release = make(chan struct{})
	var exits []int
	app := cli.App{
		Stdout: &stdout, Stderr: &stderr,
		Engine: func(opts engine.Options) engine.Engine {
			eng.sink = opts.Sink
			return eng
		},
		Now:     func() time.Time { return time.Date(2026, 12, 18, 7, 30, 5, 999, time.UTC) },
		Signals: eng.signals, StopWithin: eng.stopWithin,
		// The process would be gone: here the run is let go instead.
		Exit: func(code int) {
			exits = append(exits, code)
			close(eng.release)
		},
	}
	code := app.Run(context.Background(), append([]string{"run"}, args...))
	return result{code, stdout.String(), stderr.String()}, exits
}

func TestASignalCancelsTheRunAndChoosesTheExitCode(t *testing.T) {
	for _, c := range []struct {
		signal os.Signal
		name   string
		code   int
	}{
		{syscall.SIGTERM, "SIGTERM", 143},
		{syscall.SIGINT, "SIGINT", 130},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, exits := signalled(&signalledEngine{send: []os.Signal{c.signal}})
			if r.code != c.code {
				t.Errorf("exit code %d, want %d", r.code, c.code)
			}
			if len(exits) != 0 {
				t.Errorf("one signal ended the process at once: %v", exits)
			}
			lines := strings.Split(strings.TrimSuffix(r.stderr, "\n"), "\n")
			want := []string{
				"2026-12-18T07:30:05Z INFO - run " + runID + " started: project finance_dw, environment dev, 1 pipeline",
				"2026-12-18T07:30:05Z WARN - received " + c.name + ": stopping",
				"2026-12-18T07:30:05Z WARN - run " + runID + " interrupted in 1.2 s: 0 succeeded, 1 interrupted",
			}
			if strings.Join(lines, "\n") != strings.Join(want, "\n") {
				t.Errorf("stderr:\n%s\nwant:\n%s", r.stderr, strings.Join(want, "\n"))
			}
			if r.stdout != "" {
				t.Errorf("stdout = %q", r.stdout)
			}
		})
	}
}

func TestTheSignalLineIsTheEventSignalReceived(t *testing.T) {
	r, _ := signalled(&signalledEngine{send: []os.Signal{syscall.SIGTERM}}, "--log-format", "json")
	lines := jsonLines(t, r.stderr)
	if len(lines) != 3 {
		t.Fatalf("%d lines:\n%s", len(lines), r.stderr)
	}
	line := lines[1]
	if line["event"] != "signal_received" || line["level"] != "warn" || line["run_id"] != runID || !strings.Contains(line["msg"].(string), "SIGTERM") {
		t.Errorf("the signal's line: %v", line)
	}
	if lines[2]["event"] != "run_finished" || lines[2]["outcome"] != "interrupted" {
		t.Errorf("the last line: %v", lines[2])
	}
}

func TestASecondSignalExitsAtOnceWithTheFirstSignalsCode(t *testing.T) {
	// The run does not stop when it is cancelled, and a second signal comes.
	_, exits := signalled(&signalledEngine{deaf: true, send: []os.Signal{syscall.SIGTERM, syscall.SIGINT}})
	if len(exits) != 1 || exits[0] != 143 {
		t.Errorf("the process was ended with %v, want once with 143", exits)
	}
	_, exits = signalled(&signalledEngine{deaf: true, send: []os.Signal{syscall.SIGINT, syscall.SIGINT}})
	if len(exits) != 1 || exits[0] != 130 {
		t.Errorf("the process was ended with %v, want once with 130", exits)
	}
}

// A run stops within seconds of a signal. One that does not, because the
// server is silent on something scoot cannot leave, is ended as a second
// signal would end it, and the log says so.
func TestARunThatDoesNotStopAfterASignalIsEndedWithTheSignalsCode(t *testing.T) {
	r, exits := signalled(&signalledEngine{deaf: true, stopWithin: 20 * time.Millisecond, send: []os.Signal{syscall.SIGTERM}})
	if len(exits) != 1 || exits[0] != 143 {
		t.Errorf("the process was ended with %v, want once with 143", exits)
	}
	if want := "WARN - the run did not stop within 20ms of the signal: ending it now; the next run marks what it left as interrupted"; !strings.Contains(r.stderr, want) {
		t.Errorf("stderr does not say %q:\n%s", want, r.stderr)
	}
}

func TestTheHighestExitCodeWins(t *testing.T) {
	// A signal over 2: the engine could not do its job, and was signalled.
	r, _ := signalled(&signalledEngine{send: []os.Signal{syscall.SIGTERM},
		err: &engine.Error{Code: engine.CodeStateUnwritable, Message: "could not record the run", Problems: []engine.Problem{}}})
	if r.code != 143 {
		t.Errorf("a signal and an engine error exit %d, want 143", r.code)
	}
	if !strings.Contains(r.stderr, "ERROR - state_unwritable: could not record the run") {
		t.Errorf("the engine error is not logged:\n%s", r.stderr)
	}
	// A signal over 1: a pipeline run had failed, and the run was signalled.
	r, _ = signalled(&signalledEngine{send: []os.Signal{syscall.SIGINT},
		result: &engine.RunResult{RunID: runID, Outcome: engine.OutcomeFailed, Counts: engine.RunCounts{Failed: 1}}})
	if r.code != 130 {
		t.Errorf("a signal and a failed pipeline run exit %d, want 130", r.code)
	}
	// 2 over 1 without a signal is the engine error's own exit.
	r = runCommand(&runEngine{result: engine.RunResult{RunID: runID, Outcome: engine.OutcomeFailed},
		err: &engine.Error{Code: engine.CodeStateUnwritable, Message: "m", Problems: []engine.Problem{}}}, nil, "run")
	if r.code != 2 {
		t.Errorf("an engine error with a failed run exits %d, want 2", r.code)
	}
}

func TestAnInterruptedRunWithoutASignalExitsOne(t *testing.T) {
	// The engine's caller cancelled the run and no signal came: the run did
	// not do all of its job, which is a problem reported.
	r := runCommand(&runEngine{result: engine.RunResult{RunID: runID, Outcome: engine.OutcomeInterrupted}}, nil, "run")
	if r.code != 1 {
		t.Errorf("exit code %d, want 1", r.code)
	}
}
