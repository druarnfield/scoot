package cli_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// --full-refresh takes no value and reaches the engine from run and from
// plan alike, so a plan previews the matching run.
func TestFullRefreshReachesTheEngineFromRunAndPlan(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want bool
	}{
		{"not given", []string{"-e", "dev"}, false},
		{"given", []string{"--full-refresh"}, true},
		{"before another flag", []string{"--full-refresh", "-e", "dev"}, true},
		{"after a list flag", []string{"--select", "a", "b", "--full-refresh"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var ran engine.RunRequest
			eng := succeededRun()
			eng.request = &ran
			if r := runCommand(eng, nil, append([]string{"run"}, c.args...)...); r.code != 0 {
				t.Fatalf("run %v: exit %d: %s", c.args, r.code, r.stderr)
			}
			var planned engine.PlanRequest
			if r := planCommand(planEngine{result: firstRun(), request: &planned}, nil, c.args...); r.code != 0 {
				t.Fatalf("plan %v: exit %d: %s", c.args, r.code, r.stderr)
			}
			if ran.FullRefresh != c.want || planned.FullRefresh != c.want {
				t.Errorf("run got full_refresh %v, plan got %v, want %v", ran.FullRefresh, planned.FullRefresh, c.want)
			}
		})
	}
}

func TestFullRefreshTakesNoValue(t *testing.T) {
	for _, command := range []string{"run", "plan"} {
		var r result
		if command == "run" {
			r = runCommand(succeededRun(), nil, "run", "--full-refresh=yes")
		} else {
			r = planCommand(planEngine{result: firstRun()}, nil, "--full-refresh=yes")
		}
		if r.code != 2 || !strings.Contains(r.stderr, "--full-refresh takes no value") {
			t.Errorf("%s: exit %d, stderr %q", command, r.code, r.stderr)
		}
	}
}

func TestHelpListsFullRefresh(t *testing.T) {
	r := run(nil, "--help")
	if !strings.Contains(r.stdout, "--full-refresh") {
		t.Errorf("the help does not list --full-refresh:\n%s", r.stdout)
	}
}

// A plan of a full refresh marks and details every pipeline the flag would
// discard or skip, with the rows at stake, and a skipped pipeline is no
// reason to exit 1.
func TestPlanTextOfAFullRefresh(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "full_refresh")}, nil)
	if r.code != 1 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 1 for the blocked pipeline", r.code, r.stderr)
	}
	goldenText(t, "plan_full_refresh.txt", r.stdout)
	for _, want := range []string{
		"--full-refresh",
		"  dim_account     full           dw.dim.account     truncate and switch  unchanged",
		"! fact_activity   group replace  dw.fact.activity   DISCARD AND RELOAD   2 changes   48,211,973 rows discarded; grants lost",
		"! fact_ledger     append         dw.fact.ledger     DISCARD AND RELOAD   unchanged   1 row discarded",
		"! hist_account    append         dw.hist.account    SKIPPED              -           protected",
		"x hist_customers  append         dw.hist.customers  BLOCKED              -           strategy changed",
		"! fact_activity   discards and reloads dw.fact.activity, replacing the table: its definition changed; its 48,211,973 rows are discarded and grants made directly on it are lost",
		"! fact_ledger   discards and reloads dw.fact.ledger: its 1 row is discarded",
		"! hist_account   skipped (protected): hist_account is protected, and a full refresh would discard the 96,771,405 rows of dw.hist.account",
		"which discards the 310 rows it holds",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("the text lacks %q:\n%s", want, r.stdout)
		}
	}
}

// A run in which every pipeline was skipped succeeded: exit 0.
func TestARunThatSkippedEveryPipelineExitsZero(t *testing.T) {
	eng := succeededRun()
	eng.result = engine.RunResult{RunID: runID, FullRefresh: true, Outcome: engine.OutcomeSucceeded, Counts: engine.RunCounts{Skipped: 2}}
	if r := runCommand(eng, nil, "run", "--full-refresh"); r.code != 0 {
		t.Errorf("exit %d, want 0: %s", r.code, r.stderr)
	}
}
