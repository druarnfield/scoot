package internal_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// floorStatement runs a command that holds make test-ssas-floor, with the
// repository's Makefile and floor.sh and programs that stand for what floor.sh
// starts, and gives the statement the measurement was asked for. It fails the
// test when a file named ran is there afterwards: a statement's code ran.
func floorStatement(t *testing.T, command string, env ...string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("bash on a Windows PATH may be WSL's own")
	}
	root := t.TempDir()
	for file, text := range map[string]string{
		"Makefile":                           readDoc(t, "Makefile"),
		"scripts/ssas-runner/floor.sh":       readDoc(t, "scripts/ssas-runner/floor.sh"),
		"scripts/ssas-runner/floor-build.sh": "#!/bin/sh\n",
		"bin/pwsh":                           "#!/bin/sh\n",
		// The Makefile asks go for its platform too.
		"bin/go": `#!/bin/sh
[ "$1" = run ] || exit 0
while [ $# -gt 0 ]; do [ "$1" != -only ] || printf %s "$2" >only; shift; done
`,
	} {
		path := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", "-e", "-o", "pipefail", "-c", command)
	cmd.Dir = root
	// Without what a make that runs this test hands on to another make.
	cmd.Env = append(os.Environ(), "PATH="+filepath.Join(root, "bin")+":"+os.Getenv("PATH"), "MAKEFLAGS=", "SCOOT_TEST_SSAS_WSL_HOST=")
	cmd.Env = append(cmd.Env, env...)
	if said, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%s: %v\n%s", command, err, said)
	}
	if _, err := os.Stat(filepath.Join(root, "ran")); err == nil {
		t.Error("the statement was run as code")
	}
	only, err := os.ReadFile(filepath.Join(root, "only"))
	if err != nil {
		t.Errorf("the measurement was not started: %v", err)
	}
	return string(only)
}

// The workflow's statement is free text. It reaches the measurement as it was
// written, and neither make nor a shell reads it as code.
func TestTheFloorsStatementIsNotReadAsCode(t *testing.T) {
	var wf struct {
		Jobs map[string]struct {
			Steps []struct {
				Run string            `yaml:"run"`
				Env map[string]string `yaml:"env"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(readDoc(t, ".github/workflows/ssas-read-floor.yml")), &wf); err != nil {
		t.Fatal(err)
	}
	for what, statement := range map[string]string{
		"none":                        "",
		"a line's name":               "dense at 100 Mbit/s",
		"an apostrophe":               "it's dense",
		"an apostrophe and a command": "dense'; touch ran; echo '",
		"a dollar sign and brackets":  "dense $(shell touch ran) $(touch ran) ${HOME} $HOME $$",
		"double quotes and backticks": "dense\"; touch ran; \"`touch ran`",
	} {
		t.Run(what, func(t *testing.T) {
			filled := strings.NewReplacer("${{ matrix.mode }}", "tabular", "${{ matrix.part }}", "floor", "${{ inputs.statement }}", statement)
			steps := 0
			for _, step := range wf.Jobs["floor"].Steps {
				if !strings.Contains(step.Run, "make test-ssas-floor") {
					continue
				}
				steps++
				var env []string
				for name, value := range step.Env {
					env = append(env, name+"="+filled.Replace(value))
				}
				if got := floorStatement(t, filled.Replace(step.Run), env...); got != statement {
					t.Errorf("the measurement is asked for %q, want %q", got, statement)
				}
			}
			if steps != 1 {
				t.Errorf("%d steps of the workflow run make test-ssas-floor, want 1", steps)
			}
		})
	}
}

// As the Makefile's comment and docs/maintainers/benchmarks.md say it.
func TestTheFloorTakesAStatementOnMakesCommandLine(t *testing.T) {
	for command, want := range map[string]string{
		"make test-ssas-floor MODE=tabular STATEMENT='dense at 100 Mbit/s'": "dense at 100 Mbit/s",
		`make test-ssas-floor MODE=tabular STATEMENT="it's dense"`:          "it's dense",
		"make test-ssas-floor MODE=tabular":                                 "",
	} {
		if got := floorStatement(t, command, "STATEMENT="); got != want {
			t.Errorf("%s: the measurement is asked for %q, want %q", command, got, want)
		}
	}
}
