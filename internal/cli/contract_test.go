package cli_test

import (
	"slices"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

// The contract tests of the command line (step 1 spec, section 15
// "Contracts"): the exit codes and the JSON log line's field names. Fields
// may be added; none may be renamed or removed.

func TestTheExitCodesAreTheContractsNumbers(t *testing.T) {
	for name, c := range map[string]struct{ got, want int }{
		"nothing bad found":    {cli.ExitOK, 0},
		"a problem reported":   {cli.ExitProblem, 1},
		"could not do its job": {cli.ExitFailed, 2},
		"ended by SIGINT":      {cli.ExitSIGINT, 130},
		"ended by SIGTERM":     {cli.ExitSIGTERM, 143},
	} {
		if c.got != c.want {
			t.Errorf("%s exits %d, the contract says %d", name, c.got, c.want)
		}
	}
}

func TestAJSONLogLineKeepsEveryFieldName(t *testing.T) {
	num := 2627
	eng := succeededRun()
	eng.events = []engine.Event{{
		Event: engine.EventPipelineFinished, Level: engine.LevelError, RunID: ptr(runID), Pipeline: ptr("orders"),
		Stage: ptr(engine.StageApply), Rows: ptr(int64(0)), DurationMS: ptr(int64(0)), Outcome: ptr(engine.OutcomeFailed),
		Error:   &engine.PipelineError{Code: engine.FailApplyFailed, Message: "m", SQLErrorNumber: &num},
		Message: "failed",
	}}
	r, _ := logRun(eng, nil, false, "run", "--log-format", "json")
	have := keys(jsonLines(t, r.stderr)[0])
	for _, f := range []string{"time", "level", "msg", "run_id", "event", "pipeline", "stage", "rows", "duration_ms", "outcome", "error"} {
		if !slices.Contains(have, f) {
			t.Errorf("a JSON log line has no field %q: a field was renamed or removed (has %v)", f, have)
		}
	}
}

func TestTheSignalEventKeepsItsName(t *testing.T) {
	if cli.EventSignalReceived != "signal_received" {
		t.Errorf("the command line's own event is %q, the contract says signal_received", cli.EventSignalReceived)
	}
}
