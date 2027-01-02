package internal_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// A floor job that drew a slow processor ends at once, and says so to whoever
// started it: which one it was, that there is no figure, and how to start the
// job again. A processor whose name cannot be read is not passed by either.
func TestAFloorJobEndsAtOnceOnASlowProcessor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("bash on a Windows PATH may be WSL's own")
	}
	const slow = "AMD EPYC 7763 64-Core Processor"
	for what, c := range map[string]struct {
		processor, any string
		fails          bool
		says           []string
	}{
		"a slow one":                  {slow, "false", true, []string{"::error", slow, "nothing was measured", "gh run rerun 4711 --failed"}},
		"a slow one, started by push": {slow, "", true, []string{slow}},
		"a slow one, and any will do": {slow, "true", false, []string{slow}},
		"another":                     {"AMD EPYC 9V74 80-Core Processor", "false", false, []string{"AMD EPYC 9V74"}},
		"one whose name is not given": {"", "false", true, []string{"::error", "name"}},
		"a PowerShell that fails":     {"'; exit 1; '", "false", true, []string{"::error", "name"}},
	} {
		bin := t.TempDir()
		// PowerShell ends its lines as Windows does.
		stub := "#!/bin/sh\nprintf '%s\\r\\n' '" + c.processor + "'\n"
		if err := os.WriteFile(filepath.Join(bin, "powershell"), []byte(stub), 0o755); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("bash", "../scripts/ssas-runner/floor-processor.sh")
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "ANY_PROCESSOR="+c.any, "GITHUB_RUN_ID=4711")
		out, err := cmd.CombinedOutput()
		if (err != nil) != c.fails {
			t.Errorf("%s: it ended with %v:\n%s", what, err, out)
		}
		for _, w := range c.says {
			if !strings.Contains(string(out), w) {
				t.Errorf("%s: it does not say %q:\n%s", what, w, out)
			}
		}
		if !c.fails && strings.Contains(string(out), "::error") {
			t.Errorf("%s: it passes, and reports an error:\n%s", what, out)
		}
	}
}

// The processor is looked at before anything is installed, in every job that
// measures. One run can be started that takes any processor, and has the time
// for a slow one.
func TestTheSSASReadFloorLooksAtItsProcessorFirst(t *testing.T) {
	var wf struct {
		On struct {
			Dispatch struct {
				Inputs map[string]struct {
					Type    string `yaml:"type"`
					Default any    `yaml:"default"`
				} `yaml:"inputs"`
			} `yaml:"workflow_dispatch"`
		} `yaml:"on"`
		Jobs map[string]struct {
			TimeoutMinutes int `yaml:"timeout-minutes"`
			Steps          []struct {
				Uses            string            `yaml:"uses"`
				If              string            `yaml:"if"`
				Shell           string            `yaml:"shell"`
				Run             string            `yaml:"run"`
				Env             map[string]string `yaml:"env"`
				ContinueOnError bool              `yaml:"continue-on-error"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(readDoc(t, ".github/workflows/ssas-read-floor.yml")), &wf); err != nil {
		t.Fatal(err)
	}
	if in, ok := wf.On.Dispatch.Inputs["any_processor"]; !ok || in.Type != "boolean" || in.Default != false {
		t.Errorf("the input any_processor is %+v, want a boolean that is false by default", in)
	}
	job := wf.Jobs["floor"]
	if job.TimeoutMinutes != 60 {
		t.Errorf("a job is stopped after %d minutes, want 60", job.TimeoutMinutes)
	}
	// The measuring ends before the job is stopped, with room for what comes
	// before it: a job that is stopped can leave no log.
	holds(t, "internal/tools/ssasfloor/main.go", readDoc(t, "internal/tools/ssasfloor/main.go"), "const limit = 45 * time.Minute")
	// The script, and its list, come with the checkout.
	if len(job.Steps) < 2 || !strings.HasPrefix(job.Steps[0].Uses, "actions/checkout@") {
		t.Fatalf("the job's first step is not the checkout: %+v", job.Steps)
	}
	look := job.Steps[1]
	if look.Run != "scripts/ssas-runner/floor-processor.sh" || look.Shell != "bash" || look.If != "" || look.ContinueOnError {
		t.Errorf("the step after the checkout is %+v, want the processor looked at, always", look)
	}
	if got := look.Env["ANY_PROCESSOR"]; got != "${{ inputs.any_processor }}" {
		t.Errorf("ANY_PROCESSOR is %q", got)
	}

	// The list is in one place.
	var named []string
	for _, file := range []string{".github/workflows/ssas-read-floor.yml", "scripts/ssas-runner/floor.sh", "scripts/ssas-runner/floor-processor.sh", "internal/tools/ssasfloor/main.go", "internal/tools/ssasfloor/lines.go"} {
		if strings.Contains(readDoc(t, file), "EPYC 7763") {
			named = append(named, file)
		}
	}
	if !slices.Equal(named, []string{"scripts/ssas-runner/floor-processor.sh"}) {
		t.Errorf("the slow processor is named in %v", named)
	}
	holds(t, "docs/maintainers/benchmarks.md", readDoc(t, "docs/maintainers/benchmarks.md"),
		"`scripts/ssas-runner/floor-processor.sh`", "gh run rerun <id> --failed", "-f any_processor=true", "AMD EPYC 7763")
}
