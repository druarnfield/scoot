package testdb

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The variables that turn this test binary into the child of the tests here:
// what it does once it has a temporary folder, and the file it then writes
// the folder's path to.
const (
	envTempChild    = "SCOOT_TESTDB_TEMP_CHILD"
	envTempChildOut = "SCOOT_TESTDB_TEMP_CHILD_OUT"
)

// TestTempChild is the body of the child process, and does nothing in any
// other.
func TestTempChild(t *testing.T) {
	mode := os.Getenv(envTempChild)
	if mode == "" {
		t.Skip("only runs as the child of the tests of the temporary directory")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "scoot"), []byte("a build"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Under another name first, so that the parent never reads half a path.
	out := os.Getenv(envTempChildOut)
	if err := os.WriteFile(out+".part", []byte(dir), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(out+".part", out); err != nil {
		t.Fatal(err)
	}
	switch mode {
	case "fail":
		t.Fatal("failing, as the parent asked")
	case "signal", "kill":
		time.Sleep(time.Minute)
	}
}

// tempChild runs a child whose temporary directory is temp, ends it as mode
// says and gives the folder its test worked in. It has no test database.
func tempChild(t *testing.T, temp, mode string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "folder")
	cmd := exec.Command(os.Args[0], "-test.run=^TestTempChild$", "-test.count=1")
	cmd.Env = append(os.Environ(), envTempChild+"="+mode, envTempChildOut+"="+out,
		"TMPDIR="+temp, "TMP="+temp, "TEMP="+temp,
		EnvRequire+"=", EnvMSSQLPassword+"=", EnvMSSQL2017Password+"=", EnvOraclePassword+"=")
	output := &strings.Builder{}
	cmd.Stdout, cmd.Stderr = output, output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if mode == "signal" || mode == "kill" {
		deadline := time.Now().Add(time.Minute)
		for {
			if _, err := os.Stat(out); err == nil {
				break
			}
			if time.Now().After(deadline) {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				t.Fatalf("the child never made its folder\n%s", output)
			}
			time.Sleep(20 * time.Millisecond)
		}
		end := cmd.Process.Kill
		if mode == "signal" {
			end = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
		}
		if err := end(); err != nil {
			t.Fatal(err)
		}
	}
	if err := cmd.Wait(); (err == nil) != (mode == "pass") {
		t.Fatalf("the child ended with %v\n%s", err, output)
	}
	folder, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("the child did not say what its folder was: %v\n%s", err, output)
	}
	if !strings.HasPrefix(string(folder), temp+string(filepath.Separator)) {
		t.Fatalf("the child worked in %s, outside %s", folder, temp)
	}
	return string(folder)
}

// names are what a directory holds.
func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, e := range entries {
		found = append(found, e.Name())
	}
	return found
}

// testing removes a test's folders when the test ends, which a signal does
// not let it: a crash-safety test left 124 MB of built scoot each time.
func TestABinaryLeavesNothingInTheTemporaryDirectory(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"pass", "fail", "signal"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			if mode == "signal" && runtime.GOOS == "windows" {
				t.Skip("Windows has no SIGTERM to send")
			}
			temp := t.TempDir()
			tempChild(t, temp, mode)
			if left := names(t, temp); len(left) > 0 {
				t.Errorf("the binary left %q", left)
			}
		})
	}
}

// A killed binary can remove nothing, so the next one does, once what it left
// is old enough that no running binary can have it.
func TestTheNextBinaryRemovesWhatAKilledOneLeft(t *testing.T) {
	t.Parallel()
	temp := t.TempDir()
	folder := tempChild(t, temp, "kill")
	left := names(t, temp)
	if len(left) != 1 || !strings.HasPrefix(left[0], "scoot-testrun-") {
		t.Fatalf("the killed binary left %q, want its one directory, whose name starts scoot-testrun-", left)
	}
	if _, err := os.Stat(folder); err != nil {
		t.Fatalf("the killed binary's folder: %v", err)
	}

	tempChild(t, temp, "pass")
	if got := names(t, temp); !slices.Equal(got, left) {
		t.Fatalf("after another binary the temporary directory holds %q, want %q: a young directory may be a running binary's", got, left)
	}

	old := time.Now().Add(-leftoverAge - time.Minute)
	other := filepath.Join(temp, "go-build123")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{other, filepath.Join(temp, left[0])} {
		if err := os.Chtimes(dir, old, old); err != nil {
			t.Fatal(err)
		}
	}
	tempChild(t, temp, "pass")
	if got := names(t, temp); !slices.Equal(got, []string{"go-build123"}) {
		t.Errorf("after another binary the temporary directory holds %q, want only what is not the harness's, go-build123", got)
	}
}
