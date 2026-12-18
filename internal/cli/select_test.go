package cli_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// selection is the selectors and excludes a command line gave the engine,
// through run and through plan: the two must agree, so a plan previews
// exactly the matching run.
func selection(t *testing.T, args ...string) (selectors, excludes []string) {
	t.Helper()
	var ran engine.RunRequest
	eng := succeededRun()
	eng.request = &ran
	if r := runCommand(eng, nil, append([]string{"run"}, args...)...); r.code != 0 {
		t.Fatalf("run %v: exit %d: %s", args, r.code, r.stderr)
	}
	var planned engine.PlanRequest
	if r := planCommand(planEngine{result: firstRun(), request: &planned}, nil, args...); r.code != 0 {
		t.Fatalf("plan %v: exit %d: %s", args, r.code, r.stderr)
	}
	if !reflect.DeepEqual(ran.Select, planned.Select) || !reflect.DeepEqual(ran.Exclude, planned.Exclude) {
		t.Fatalf("%v: run got select %v exclude %v, plan got select %v exclude %v",
			args, ran.Select, ran.Exclude, planned.Select, planned.Exclude)
	}
	return ran.Select, ran.Exclude
}

func TestSelectAndExcludeReachTheEngineTheSameFromPlanAndRun(t *testing.T) {
	cases := []struct {
		name             string
		args             []string
		selects, exclude []string
	}{
		{"neither", nil, []string{}, []string{}},
		{"one selector", []string{"--select", "orders"}, []string{"orders"}, []string{}},
		{"several after one flag", []string{"--select", "orders", "tag:nightly", "customers"}, []string{"orders", "tag:nightly", "customers"}, []string{}},
		{"the flag repeated", []string{"--select", "orders", "--select", "tag:nightly"}, []string{"orders", "tag:nightly"}, []string{}},
		{"with =", []string{"--select=orders", "--exclude=tag:slow"}, []string{"orders"}, []string{"tag:slow"}},
		{"both, then another flag", []string{"--select", "tag:nightly", "--exclude", "orders", "customers", "-e", "dev"}, []string{"tag:nightly"}, []string{"orders", "customers"}},
		{"only an exclude", []string{"--exclude", "orders"}, []string{}, []string{"orders"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			selectors, excludes := selection(t, c.args...)
			if !reflect.DeepEqual(selectors, c.selects) || !reflect.DeepEqual(excludes, c.exclude) {
				t.Errorf("select %#v exclude %#v, want %#v and %#v", selectors, excludes, c.selects, c.exclude)
			}
		})
	}
}

func TestASelectWithNoSelectorIsAUsageError(t *testing.T) {
	for _, args := range [][]string{{"--select"}, {"--select", "--exclude", "orders"}, {"--exclude="}, {"--select", "-e", "dev"}} {
		eng := succeededRun()
		var got engine.RunRequest
		eng.request = &got
		msg := wantOneErrorLine(t, runCommand(eng, nil, append([]string{"run"}, args...)...))
		if !strings.Contains(msg, "needs") || got.ProjectDir != "" {
			t.Errorf("run %v: message %q, request %+v", args, msg, got)
		}
		if r := planCommand(planEngine{result: firstRun()}, nil, args...); r.code != 2 || r.stdout != "" {
			t.Errorf("plan %v: exit %d, stdout %q", args, r.code, r.stdout)
		}
	}
}

// Selection errors are engine errors: exit 2, one ERROR line, and on plan
// nothing on stdout.
func TestASelectionThatCannotBeMadeExitsTwo(t *testing.T) {
	for _, code := range []engine.ErrorCode{engine.CodeSelectorMatchesNothing, engine.CodeEmptySelection} {
		engErr := &engine.Error{Code: code, Message: "why", Problems: []engine.Problem{}}
		msg := wantOneErrorLine(t, runCommand(&runEngine{err: engErr}, nil, "run", "--select", "nope"))
		if want := string(code) + ": why"; msg != want {
			t.Errorf("run: message = %q, want %q", msg, want)
		}
		if r := planCommand(planEngine{err: engErr}, nil, "--select", "nope", "--format", "json"); r.code != 2 || r.stdout != "" {
			t.Errorf("plan: exit %d, stdout %q", r.code, r.stdout)
		}
	}
}

func TestHelpListsSelectAndExclude(t *testing.T) {
	r := runWith(fakeEngine{}, "--help")
	for _, want := range []string{"--select", "--exclude", "tag:"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("usage does not mention %s:\n%s", want, r.stdout)
		}
	}
}
