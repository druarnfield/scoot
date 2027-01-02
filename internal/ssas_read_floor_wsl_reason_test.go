package internal_test

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf16"
)

// wsl.ps1 says why there is no line from Linux in wsl's own words, and says
// them whole (ticket #613). The wsl.exe that Windows brings, which is the one
// asked to update WSL, writes UTF-16 whatever WSL_UTF8 says: every second byte
// is NUL, and a variable of a job's step ends at the first.
func TestTheReasonFromWSLIsWhole(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the wsl that stands in is a shell script")
	}
	if _, err := exec.LookPath("pwsh"); err != nil {
		// GitHub's Linux runners have it, so there the test is never skipped.
		if os.Getenv("GITHUB_ACTIONS") != "" {
			t.Fatal(err)
		}
		t.Skip("no pwsh to run wsl.ps1 with")
	}
	script, err := filepath.Abs("../scripts/ssas-runner/wsl.ps1")
	if err != nil {
		t.Fatal(err)
	}
	inUTF16 := func(text string) []byte {
		var b []byte
		for _, u := range utf16.Encode([]rune(text)) {
			b = binary.LittleEndian.AppendUint16(b, u)
		}
		return b
	}
	for what, c := range map[string]struct {
		said []byte
		want string
	}{
		"in UTF-16": {inUTF16("Forbidden (403).\r\n"), "Forbidden (403)."},
		"in UTF-8":  {[]byte("The update failed.\r\nForbidden (403).\r\n"), "The update failed. Forbidden (403)."},
	} {
		t.Run(what, func(t *testing.T) {
			dir := t.TempDir()
			said, env := filepath.Join(dir, "said"), filepath.Join(dir, "env")
			if err := os.WriteFile(said, c.said, 0o644); err != nil {
				t.Fatal(err)
			}
			// It refuses the update, which is the first thing the script asks
			// for, and takes the shutdown that follows.
			wsl := "#!/bin/sh\n[ \"$1\" = --update ] || exit 0\ncat \"" + said + "\"\nexit 1\n"
			if err := os.WriteFile(filepath.Join(dir, "wsl"), []byte(wsl), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("pwsh", "-NoProfile", "-NonInteractive", "-File", script)
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "GITHUB_ENV="+env)
			out, err := cmd.CombinedOutput()
			t.Logf("wsl.ps1 said:\n%s", out)
			if err == nil {
				t.Error("the step does not fail")
			}
			got, err := os.ReadFile(env)
			if err != nil {
				t.Fatal(err)
			}
			want := "SCOOT_TEST_SSAS_WSL_FAILED=wsl --update ended with exit code 1: " + c.want
			if line := strings.TrimRight(string(got), " \r\n"); line != want {
				t.Errorf("the job is told %q, want %q", line, want)
			}
		})
	}
}
