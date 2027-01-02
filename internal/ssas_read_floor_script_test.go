package internal_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// floorScript runs floor.sh for the reported part of a mode, with programs
// that stand for everything it starts, and gives what was started, in order.
// What wsl is asked that holds fails ends with an error of two lines. The line
// of the measurement ends with what it was told of WSL.
func floorScript(t *testing.T, fails string) (started []string, err error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("bash on a Windows PATH may be WSL's own")
	}
	root := t.TempDir()
	log := filepath.Join(root, "started")
	write := func(file, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, file)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, file), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("scripts/ssas-runner/floor.sh", readDoc(t, "scripts/ssas-runner/floor.sh"))
	write("scripts/ssas-runner/floor-build.sh", "#!/bin/sh\necho build >>"+log+"\n")
	write("bin/pwsh", "#!/bin/sh\necho driver >>"+log+"\n")
	write("bin/go", "#!/bin/sh\necho \"measure host=$SCOOT_TEST_SSAS_WSL_HOST failed=$SCOOT_TEST_SSAS_WSL_FAILED\" >>"+log+"\n")
	write("bin/wsl", "#!/bin/sh\necho \"wsl $*\" >>"+log+`
case "$*" in *"$WSL_FAILS"*) printf 'The virtual machine\nwas not started.\n' >&2; exit 1 ;; esac
`)
	if fails == "" {
		fails = "nothing"
	}
	cmd := exec.Command("bash", filepath.Join(root, "scripts/ssas-runner/floor.sh"), "tabular", "reported")
	cmd.Env = append(os.Environ(), "PATH="+filepath.Join(root, "bin")+":"+os.Getenv("PATH"), "WSL_FAILS="+fails,
		"SCOOT_TEST_SSAS_WSL_HOST=172.24.48.1", "SCOOT_TEST_SSAS_WSL_FAILED=")
	said, err := cmd.CombinedOutput()
	t.Logf("floor.sh said:\n%s", said)
	text, _ := os.ReadFile(log)
	return strings.Split(strings.TrimSpace(string(text)), "\n"), err
}

// A virtual machine that starts for wsl.ps1 and not for the copy costs the
// line from Linux alone: the measurement is started all the same, and told why
// that line is not measured, in one line of text, as a table's cell takes it.
func TestACopyIntoWSLThatFailsCostsTheLineFromLinuxAlone(t *testing.T) {
	started, err := floorScript(t, " cp ")
	if err != nil {
		t.Errorf("the job fails: %v", err)
	}
	last := started[len(started)-1]
	if !strings.HasPrefix(last, "measure host= failed=") || !strings.HasSuffix(last, "The virtual machine was not started.") {
		t.Errorf("the last thing started is %q, want the measurement, with no host and the reason", last)
	}
}

// The copy starts WSL's virtual machine. It is stopped again before the first
// line, so that it runs beside no line but its own, which starts it.
func TestWSLIsShutDownBeforeTheFirstLineIsRead(t *testing.T) {
	for what, c := range map[string]struct{ fails, host string }{
		"a copy that was made":     {"", "172.24.48.1"},
		"a copy that failed":       {" cp ", ""},
		"a copy that was not kept": {" sync", ""},
		"a shutdown that failed":   {"--shutdown", "172.24.48.1"},
	} {
		started, err := floorScript(t, c.fails)
		if err != nil {
			t.Errorf("%s: the job fails: %v", what, err)
		}
		n := len(started)
		if n < 2 || started[n-2] != "wsl --shutdown" || !strings.HasPrefix(started[n-1], "measure host="+c.host+" ") {
			t.Errorf("%s: it started\n%s\nwant WSL shut down just before the measurement, which is told the host %q", what, strings.Join(started, "\n"), c.host)
		}
	}
}
