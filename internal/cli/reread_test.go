package cli_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// requested is what run and plan ask of the engine for the same arguments.
func requested(t *testing.T, args []string) (ran engine.RunRequest, planned engine.PlanRequest) {
	t.Helper()
	eng := succeededRun()
	eng.request = &ran
	if r := runCommand(eng, nil, append([]string{"run"}, args...)...); r.code != 0 {
		t.Fatalf("run %v: exit %d: %s", args, r.code, r.stderr)
	}
	if r := planCommand(planEngine{result: firstRun(), request: &planned}, nil, args...); r.code != 0 {
		t.Fatalf("plan %v: exit %d: %s", args, r.code, r.stderr)
	}
	return ran, planned
}

// --reread takes no value and reaches the engine from run and from plan alike,
// so a plan previews the matching run.
func TestRereadReachesTheEngineFromRunAndPlan(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{{[]string{"-e", "dev"}, false}, {[]string{"--reread"}, true}, {[]string{"--select", "a", "b", "--reread", "--run-key", "k"}, true}} {
		ran, planned := requested(t, c.args)
		if ran.Reread != c.want || planned.Reread != c.want || ran.FullRefresh || planned.FullRefresh {
			t.Errorf("%v: run got %+v, plan got %+v, want reread %t", c.args, ran, planned, c.want)
		}
	}
	for _, r := range []result{runCommand(succeededRun(), nil, "run", "--reread=yes"), planCommand(planEngine{result: firstRun()}, nil, "--reread=yes")} {
		if r.code != 2 || !strings.Contains(r.stderr, "--reread takes no value") {
			t.Errorf("--reread=yes: exit %d, stderr %q", r.code, r.stderr)
		}
	}
	if r := run(nil, "--help"); strings.Count(r.stdout, "[--full-refresh | --reread | --reread-from VALUE | --sweep]") != 2 || !strings.Contains(r.stdout, "\n  --reread ") {
		t.Errorf("the help does not list --reread for run and plan:\n%s", r.stdout)
	}
}

// A refused reread exits 2 with its reason and no result.
func TestARefusedRereadExitsTwo(t *testing.T) {
	refused := engine.Errorf(engine.CodeRereadRefused, "log_events is an append pipeline")
	for _, r := range []result{runCommand(&runEngine{err: refused}, nil, "run", "--reread"), planCommand(planEngine{err: refused}, nil, "--reread")} {
		if r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, "reread_refused: log_events is an append pipeline") {
			t.Errorf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
		}
	}
}

// A plan of a reread says so, and that every row is read.
func TestPlanTextOfAReread(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "reread")}, nil)
	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q", r.code, r.stderr)
	}
	goldenText(t, "plan_reread.txt", r.stdout)
	for _, want := range []string{
		"4 pipelines selected   --reread\n",
		"dw.stg.orders      merge                unchanged   one row for each id; reads every row, then keeps a watermark on Changed_At",
		"4 would run, 0 blocked, 0 skipped, 0 warnings",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("the text lacks %q:\n%s", want, r.stdout)
		}
	}
}
