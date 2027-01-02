package internal_test

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// The line from Linux (the SSAS reader spec #581, section 11; ticket #586):
// its binaries are built on Linux, WSL 2 is set up by a script that another
// job can call, and a runner where it cannot be had fails nothing.
func TestTheSSASReadFloorReadsFromLinuxWhereWSLComesUp(t *testing.T) {
	type step struct {
		If              string `yaml:"if"`
		Run             string `yaml:"run"`
		ContinueOnError bool   `yaml:"continue-on-error"`
		TimeoutMinutes  int    `yaml:"timeout-minutes"`
	}
	var wf struct {
		Jobs map[string]struct {
			RunsOn string `yaml:"runs-on"`
			Needs  string `yaml:"needs"`
			Steps  []step `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(readDoc(t, ".github/workflows/ssas-read-floor.yml")), &wf); err != nil {
		t.Fatal(err)
	}
	find := func(job, run string) step {
		t.Helper()
		for _, s := range wf.Jobs[job].Steps {
			if strings.Contains(s.Run, run) {
				return s
			}
		}
		t.Fatalf("the job %s does not run %s", job, run)
		return step{}
	}
	if on := wf.Jobs["linux"].RunsOn; on != "ubuntu-24.04" {
		t.Errorf("the Linux binaries are built on %q, want ubuntu-24.04, whose C library wsl.ps1's distribution has", on)
	}
	find("linux", "scripts/ssas-runner/floor-build.sh")
	if needs := wf.Jobs["floor"].Needs; needs != "linux" {
		t.Errorf("the floor's job needs %q", needs)
	}
	setup := find("floor", "./scripts/ssas-runner/wsl.ps1")
	if !setup.ContinueOnError || setup.TimeoutMinutes == 0 {
		t.Errorf("a setup of WSL that fails, or hangs, fails the job: %+v", setup)
	}
	if setup.If != "matrix.part == 'reported'" {
		t.Errorf("WSL is set up if %q", setup.If)
	}

	for file, words := range map[string][]string{
		"scripts/ssas-runner/wsl.ps1":    {"Get-FileHash", "--import scoot", "SCOOT_TEST_SSAS_WSL_HOST=", "SCOOT_TEST_SSAS_WSL_FAILED="},
		"scripts/ssas-runner/floor.sh":   {"SCOOT_TEST_SSAS_WSL_HOST", "/opt/ssas-read-floor"},
		"docs/maintainers/benchmarks.md": {"`dense from Linux`", "WSL 2", "`scripts/ssas-runner/wsl.ps1`", "not measured", "does not fail", "or the binaries cannot be copied into it"},
	} {
		text := readDoc(t, file)
		for _, w := range words {
			if !strings.Contains(text, w) {
				t.Errorf("%s: does not contain %q", file, w)
			}
		}
	}
}
