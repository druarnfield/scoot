package cli_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// runKey is the run key a command line gave the engine, through run and
// through plan: the two must agree, so a plan previews the matching run.
func runKey(t *testing.T, args ...string) string {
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
	if ran.RunKey != planned.RunKey {
		t.Fatalf("%v: run got the key %q, plan got %q", args, ran.RunKey, planned.RunKey)
	}
	return ran.RunKey
}

func TestRunKeyReachesTheEngineAsWrittenFromRunAndPlan(t *testing.T) {
	// 200 characters, the last of them outside ASCII.
	longest := strings.Repeat("k", 199) + "\u00e9"
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"none", nil, ""},
		{"an Airflow run id", []string{"--run-key", "scheduled__2026-12-18T02:00:00+00:00"}, "scheduled__2026-12-18T02:00:00+00:00"},
		{"with =", []string{"--run-key=manual 2026-12-18 = again", "-e", "dev"}, "manual 2026-12-18 = again"},
		{"free text is not trimmed", []string{"--run-key", " Nightly  "}, " Nightly  "},
		{"200 characters", []string{"--run-key", longest}, longest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := runKey(t, c.args...); got != c.want {
				t.Errorf("the engine got the run key %q, want %q", got, c.want)
			}
		})
	}
}

// A run key the runs table cannot hold, or none after the flag, is a usage
// error: the engine is never called.
func TestARunKeyOver200CharactersOrEmptyIsAUsageError(t *testing.T) {
	cases := []struct {
		args []string
		says string
	}{
		{[]string{"--run-key", strings.Repeat("k", 201)}, "200 characters"},
		// Two UTF-16 code units each: 101 of them are 202.
		{[]string{"--run-key", strings.Repeat("\U0001F6F4", 101)}, "200 characters"},
		{[]string{"--run-key", ""}, "needs a value"},
		{[]string{"--run-key="}, "needs a value"},
		{[]string{"--run-key"}, "needs a value"},
	}
	for _, c := range cases {
		eng := succeededRun()
		var got engine.RunRequest
		eng.request = &got
		msg := wantOneErrorLine(t, runCommand(eng, nil, append([]string{"run"}, c.args...)...))
		if !strings.Contains(msg, c.says) || !strings.Contains(msg, "--run-key") || got.ProjectDir != "" {
			t.Errorf("run %.40q: message %q, request %+v", c.args, msg, got)
		}
		// The message does not repeat a key that long.
		if len(msg) > 200 {
			t.Errorf("run %.40q: a message of %d bytes", c.args, len(msg))
		}
		if r := planCommand(planEngine{result: firstRun()}, nil, c.args...); r.code != 2 || r.stdout != "" {
			t.Errorf("plan %.40q: exit %d, stdout %q", c.args, r.code, r.stdout)
		}
	}
}

func TestHelpListsRunKey(t *testing.T) {
	r := runWith(fakeEngine{}, "--help")
	for _, want := range []string{"--run-key KEY", "already succeeded", "200 characters"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("usage does not mention %q:\n%s", want, r.stdout)
		}
	}
}
