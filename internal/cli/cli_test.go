package cli_test

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

type result struct {
	code           int
	stdout, stderr string
}

func run(versions func(context.Context, engine.Options) (engine.Versions, error), args ...string) result {
	var stdout, stderr bytes.Buffer
	app := cli.App{Stdout: &stdout, Stderr: &stderr, Versions: versions}
	code := app.Run(context.Background(), args)
	return result{code, stdout.String(), stderr.String()}
}

func fixedVersions(context.Context, engine.Options) (engine.Versions, error) {
	return engine.Versions{
		Engine: "1.2.3",
		DuckDB: "v2.0.1",
	}, nil
}

// A text log line: UTC timestamp to the second, level, pipeline or "-", message.
var errorLine = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ ERROR - (.+)\n$`)

func wantOneErrorLine(t *testing.T, r result) string {
	t.Helper()
	if r.code != 2 {
		t.Errorf("exit code = %d, want 2", r.code)
	}
	if r.stdout != "" {
		t.Errorf("stdout = %q, want it empty", r.stdout)
	}
	m := errorLine.FindStringSubmatch(r.stderr)
	if m == nil {
		t.Fatalf("stderr = %q, want exactly one ERROR line", r.stderr)
	}
	return m[1]
}

func TestVersionPrintsTheEngineAndDuckDBAndNothingElse(t *testing.T) {
	r := run(fixedVersions, "--version")
	want := "scoot 1.2.3\nduckdb v2.0.1\n"
	if r.code != 0 || r.stdout != want || r.stderr != "" {
		t.Fatalf("got exit %d, stdout %q, stderr %q; want exit 0, stdout %q, no stderr", r.code, r.stdout, r.stderr, want)
	}
}

func TestAUsageErrorExitsTwo(t *testing.T) {
	for name, args := range map[string][]string{
		"no arguments":          {},
		"an unknown flag":       {"--nonsense"},
		"an unknown command":    {"frobnicate"},
		"an argument too many":  {"--version", "extra"},
		"a flag given a value":  {"--version=yes"},
		"a command not built":   {"deploy"},
		"an empty argument":     {""},
		"a single dash":         {"-"},
		"version as a command":  {"version"},
		"a flag after the flag": {"--version", "--nonsense"},
	} {
		t.Run(name, func(t *testing.T) {
			msg := wantOneErrorLine(t, run(fixedVersions, args...))
			if !strings.Contains(msg, "usage") && !strings.Contains(msg, "--help") {
				t.Errorf("message %q does not point at the usage", msg)
			}
		})
	}
}

func TestHelpPrintsTheUsageAndExitsZero(t *testing.T) {
	for _, flag := range []string{"--help", "-h"} {
		r := run(fixedVersions, flag)
		if r.code != 0 || !strings.Contains(r.stdout, "scoot --version") || r.stderr != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", flag, r.code, r.stdout, r.stderr)
		}
	}
}

func TestAnEngineErrorExitsTwoWithItsCode(t *testing.T) {
	r := run(func(context.Context, engine.Options) (engine.Versions, error) {
		return engine.Versions{}, &engine.Error{
			Code:    engine.CodeEngineVersionMismatch,
			Message: "the project is written for engine 1.2.3 and this is engine 1.2.4; they must be equal exactly",
		}
	}, "--version")
	msg := wantOneErrorLine(t, r)
	if want := "engine_version_mismatch: the project is written for engine 1.2.3 and this is engine 1.2.4; they must be equal exactly"; msg != want {
		t.Errorf("message = %q, want %q", msg, want)
	}
}

func TestAPanicIsCaughtLoggedAsOneErrorLineAndExitsTwo(t *testing.T) {
	r := run(func(context.Context, engine.Options) (engine.Versions, error) {
		panic("something\nbroke")
	}, "--version")
	msg := wantOneErrorLine(t, r)
	if !strings.HasPrefix(msg, "internal error") {
		t.Errorf("message = %q, want it to say \"internal error\"", msg)
	}
}

func TestTheEngineIsGivenTheAppsEnvironmentLookup(t *testing.T) {
	var got string
	var stdout, stderr bytes.Buffer
	app := cli.App{
		Stdout: &stdout, Stderr: &stderr,
		LookupEnv: func(name string) (string, bool) { return "value of " + name, true },
		Versions: func(_ context.Context, opts engine.Options) (engine.Versions, error) {
			got, _ = opts.LookupEnv("X")
			return engine.Versions{}, nil
		},
	}
	if code := app.Run(context.Background(), []string{"--version"}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	if got != "value of X" {
		t.Errorf("the engine looked up %q, want the app's lookup", got)
	}
}
