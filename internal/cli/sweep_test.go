package cli_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// --sweep takes no value and reaches the engine from run and from plan alike,
// so a plan previews the matching run. It is an option of the command line
// only (#321, section 2).
func TestSweepReachesTheEngineFromRunAndPlan(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{{[]string{"-e", "dev"}, false}, {[]string{"--sweep"}, true}, {[]string{"--select", "a", "b", "--sweep", "--run-key", "k"}, true}} {
		ran, planned := requested(t, c.args)
		if ran.Sweep != c.want || planned.Sweep != c.want || ran.Reread || planned.Reread || ran.FullRefresh || planned.FullRefresh {
			t.Errorf("%v: run got %+v, plan got %+v, want sweep %t", c.args, ran, planned, c.want)
		}
	}
	for _, r := range []result{runCommand(succeededRun(), nil, "run", "--sweep=yes"), planCommand(planEngine{result: firstRun()}, nil, "--sweep=yes")} {
		if r.code != 2 || !strings.Contains(r.stderr, "--sweep takes no value") {
			t.Errorf("--sweep=yes: exit %d, stderr %q", r.code, r.stderr)
		}
	}
	help := run(nil, "--help").stdout
	if strings.Count(help, "[--full-refresh | --reread | --reread-from VALUE | --sweep]") != 2 {
		t.Errorf("the help does not list --sweep for run and plan:\n%s", help)
	}
	for _, says := range []string{"\n  --sweep ", "compare the key and the watermark column of every source row", "plan --sweep previews it",
		"a change that does not move the watermark", "It has no effect",
		"Refused, with nothing run, beside --full-refresh,"} {
		if !strings.Contains(help, says) {
			t.Errorf("the help of --sweep does not say %q:\n%s", says, help)
		}
	}
}

// A refused sweep exits 2 with its reason and no result.
func TestARefusedSweepExitsTwo(t *testing.T) {
	refused := engine.Errorf(engine.CodeSweepRefused, "--sweep and --reread do not go together")
	for _, r := range []result{
		runCommand(&runEngine{err: refused}, nil, "run", "--sweep", "--reread"),
		planCommand(planEngine{err: refused}, nil, "--sweep", "--reread"),
	} {
		if r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, "sweep_refused: --sweep and --reread do not go together") {
			t.Errorf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
		}
	}
}

// A plan of a sweep says which pipelines the run compares, and of each other
// one that the sweep has no effect on it, and why.
func TestPlanTextOfASweep(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "sweep")}, nil)
	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q", r.code, r.stderr)
	}
	goldenText(t, "plan_sweep.txt", r.stdout)
	for _, want := range []string{
		"9 pipelines selected   --sweep\n",
		"reads Changed_At from 2026-12-19 10:00 on (the watermark 2026-12-20 10:00 less 1 day); sweeps: compares the key and Changed_At of every row, and reads those below that are missing or differ",
		"reads Changed_At from 2026-12-20 10:00 on; sweeps: compares the key and Changed_At of every row, and reads those below that are missing or differ",
		"\n--sweep has no effect on 7 pipelines, which run as on any run\n",
		"  customers   customers is a full pipeline, and each of its runs reads every row\n",
		"  first       this is the first run into dw.stg.first, which reads every row\n",
		"  versions    versions declares duplicate_keys: newest, and a sweep does not compare such a pipeline",
		"9 would run, 0 blocked, 0 skipped",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("the text lacks %q:\n%s", want, r.stdout)
		}
	}
	// A plan with no sweep says nothing of one.
	if plain := planCommand(planEngine{result: planned(t, "merge_watermark")}, nil); strings.Contains(plain.stdout, "sweep") {
		t.Errorf("a plan with no sweep speaks of one:\n%s", plain.stdout)
	}
}
