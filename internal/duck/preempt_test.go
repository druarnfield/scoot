//go:build !windows

package duck

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestWithoutAsyncPreemption(t *testing.T) {
	cases := []struct {
		name    string
		environ []string
		want    []string
		restart bool
	}{
		{"no GODEBUG", []string{"A=1"}, []string{"A=1", "GODEBUG=asyncpreemptoff=1"}, true},
		{"empty GODEBUG", []string{"GODEBUG=", "A=1"}, []string{"GODEBUG=asyncpreemptoff=1", "A=1"}, true},
		{"other settings kept", []string{"GODEBUG=gctrace=1"}, []string{"GODEBUG=gctrace=1,asyncpreemptoff=1"}, true},
		{"already off", []string{"GODEBUG=asyncpreemptoff=1"}, []string{"GODEBUG=asyncpreemptoff=1"}, false},
		{"among others", []string{"GODEBUG=gctrace=1,asyncpreemptoff=1"}, []string{"GODEBUG=gctrace=1,asyncpreemptoff=1"}, false},
		{"turned back on", []string{"GODEBUG=asyncpreemptoff=0"}, []string{"GODEBUG=asyncpreemptoff=0"}, false},
		{"duplicate dropped", []string{"GODEBUG=x=1", "GODEBUG=asyncpreemptoff=0"}, []string{"GODEBUG=x=1,asyncpreemptoff=1"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, restart := withoutAsyncPreemption(c.environ)
			if restart != c.restart || !slices.Equal(got, c.want) {
				t.Errorf("got %q, %v; want %q, %v", got, restart, c.want, c.restart)
			}
		})
	}
}

// helperEnv makes the test binary, started again by the tests below, run
// TestRestartHelper and nothing else.
const helperEnv = "SCOOT_TEST_RESTART_HELPER"

// TestRestartHelper is not a test: it is what the test binary runs when the
// tests below start it. It reports what the restarted process sees and exits
// with a code of its own.
func TestRestartHelper(t *testing.T) {
	if os.Getenv(helperEnv) != "1" {
		t.Skip("run by the restart tests")
	}
	fmt.Printf("pid=%d\nGODEBUG=%s\nargs=%s\n", os.Getpid(), os.Getenv("GODEBUG"), strings.Join(os.Args[1:], " "))
	os.Exit(7)
}

func runHelper(t *testing.T, godebug *string) (stdout, stderr string, pid, code int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestRestartHelper$", "-test.count=1")
	env := []string{helperEnv + "=1"}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GODEBUG=") && !strings.HasPrefix(kv, helperEnv+"=") {
			env = append(env, kv)
		}
	}
	if godebug != nil {
		env = append(env, "GODEBUG="+*godebug)
	}
	cmd.Env = env
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("the helper did not exit with a code: %v; stderr: %s", err, errOut.String())
	}
	return out.String(), errOut.String(), cmd.Process.Pid, exit.ExitCode()
}

// The process starts again in place: same pid (so signals sent to it reach
// it), same arguments, same stdout and stderr, and its exit code is the
// caller's.
func TestAProcessStartedWithoutTheSettingRestartsInPlaceWithIt(t *testing.T) {
	stdout, stderr, pid, code := runHelper(t, nil)
	if code != 7 {
		t.Errorf("exit code %d, want 7; stdout: %s; stderr: %s", code, stdout, stderr)
	}
	for _, want := range []string{
		fmt.Sprintf("pid=%d\n", pid),
		"GODEBUG=asyncpreemptoff=1\n",
		"args=-test.run=^TestRestartHelper$ -test.count=1\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stderr, "could not restart") {
		t.Errorf("stderr: %s", stderr)
	}
}

func TestAnExplicitSettingIsKept(t *testing.T) {
	on := "asyncpreemptoff=0"
	stdout, _, _, code := runHelper(t, &on)
	if code != 7 || !strings.Contains(stdout, "GODEBUG=asyncpreemptoff=0\n") {
		t.Errorf("exit code %d, stdout:\n%s", code, stdout)
	}
}
