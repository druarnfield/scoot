package cli_test

import (
	"strings"
	"testing"
)

// --reread-from takes one value, a negative number too, and reaches the engine
// as it was written from run and from plan alike. It is not a --reread.
func TestRereadFromReachesTheEngineFromRunAndPlan(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-e", "dev"}, ""}, {[]string{"--reread-from", "2026-12-13 10:00", "--select", "orders"}, "2026-12-13 10:00"},
		{[]string{"--reread-from=2026-12-13"}, "2026-12-13"}, {[]string{"--reread-from", "-5"}, "-5"},
	} {
		ran, planned := requested(t, c.args)
		if ran.RereadFrom != c.want || planned.RereadFrom != c.want || ran.Reread || planned.Reread {
			t.Errorf("%v: run got %+v, plan got %+v, want a reread from %q", c.args, ran, planned, c.want)
		}
	}
	for _, args := range [][]string{{"--reread-from"}, {"--reread-from="}, {"--reread-from", ""}} {
		for _, r := range []result{runCommand(succeededRun(), nil, append([]string{"run"}, args...)...), planCommand(planEngine{result: firstRun()}, nil, args...)} {
			if r.code != 2 || !strings.Contains(r.stderr, "--reread-from needs a value") {
				t.Errorf("%q: exit %d, stderr %q", args, r.code, r.stderr)
			}
		}
	}
	if r := run(nil, "--help"); strings.Count(r.stdout, "[--full-refresh | --reread | --reread-from VALUE | --sweep]") != 2 || !strings.Contains(r.stdout, "\n  --reread-from VALUE") {
		t.Errorf("the help does not list --reread-from for run and plan:\n%s", r.stdout)
	}
}

// A plan of a reread from a value says where it starts and not that an overlap
// was taken off; one that is refused is blocked, with exit code 1.
func TestPlanTextOfARereadFromAValue(t *testing.T) {
	for _, c := range []struct {
		golden string
		code   int
		says   []string
	}{
		{"reread_from", 0, []string{"1 pipeline selected   --reread-from 2026-12-13\n",
			"reads Changed_At from 2026-12-13 00:00 on (a reread; the watermark is 2026-12-20 10:00)"}},
		{"reread_from_refused", 1, []string{"1 pipeline selected   --reread-from 2026-12-21\n", "x orders   reread_refused: --reread-from 2026-12-21 was refused"}},
	} {
		r := planCommand(planEngine{result: planned(t, c.golden)}, nil)
		if r.code != c.code || r.stderr != "" {
			t.Errorf("%s: exit %d, stderr %q", c.golden, r.code, r.stderr)
		}
		goldenText(t, "plan_"+c.golden+".txt", r.stdout)
		for _, want := range c.says {
			if !strings.Contains(r.stdout, want) {
				t.Errorf("%s: the text lacks %q:\n%s", c.golden, want, r.stdout)
			}
		}
	}
}
