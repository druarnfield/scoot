package internal_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// The live SSAS suite started by hand takes a release of SSAS (ticket #617).
// The weekly run and the pull request's call carry none, and are on 2022.
func TestTheLiveSSASSuiteTakesARelease(t *testing.T) {
	var wf struct {
		On struct {
			Call struct {
				Inputs map[string]any `yaml:"inputs"`
			} `yaml:"workflow_call"`
			Dispatch struct {
				Inputs map[string]struct {
					Type    string   `yaml:"type"`
					Options []string `yaml:"options"`
					Default string   `yaml:"default"`
				} `yaml:"inputs"`
			} `yaml:"workflow_dispatch"`
			Schedule []any `yaml:"schedule"`
		} `yaml:"on"`
		Jobs map[string]struct {
			Steps []struct {
				Run string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(readDoc(t, ".github/workflows/ssas.yml")), &wf); err != nil {
		t.Fatal(err)
	}
	release := wf.On.Dispatch.Inputs["release"]
	if release.Type != "choice" || release.Default != "2022" || !slices.Equal(release.Options, []string{"2022", "2019"}) {
		t.Errorf("the input release is %+v, want a choice of 2022 and 2019 that is 2022 by default", release)
	}
	if len(wf.On.Schedule) != 1 || len(wf.On.Call.Inputs) != 0 {
		t.Errorf("the schedules are %v and the call's inputs %v, want one and none", wf.On.Schedule, wf.On.Call.Inputs)
	}
	const setup = "./scripts/ssas-runner/setup.ps1 -Mode ${{ matrix.mode }} -Release ${{ inputs.release || '2022' }}"
	found := false
	for _, step := range wf.Jobs["live"].Steps {
		found = found || step.Run == setup
	}
	if !found {
		t.Errorf("no step runs %s", setup)
	}

	// The release goes from setup.ps1 to the installer and to databases.ps1,
	// which takes the model's compatibility level down for 2019.
	for file, words := range map[string][]string{
		"scripts/ssas-runner/setup.ps1": {
			"[ValidateSet('2022', '2019')][string]$Release = '2022'", "choco install sql-server-$Release ", "'-Release', $Release",
		},
		"scripts/ssas-runner/databases.ps1": {
			"[Parameter(Mandatory)][ValidateSet('2022', '2019')][string]$Release",
			`if ($Release -eq '2019') { $model = $model -replace '"compatibilityLevel": 1600', '"compatibilityLevel": 1500' }`,
		},
		"scripts/ssas-runner/model.tmsl.json": {`"compatibilityLevel": 1600`},
		"docs/maintainers/testing.md":         {"gh workflow run ssas.yml --ref <branch> -f release=2019", "without a cumulative update"},
	} {
		text := readDoc(t, file)
		for _, w := range words {
			if !strings.Contains(text, w) {
				t.Errorf("%s: does not contain %q", file, w)
			}
		}
	}
	if fixed := regexp.MustCompile(`sql-server-20\d\d`).FindString(readDoc(t, "scripts/ssas-runner/setup.ps1")); fixed != "" {
		t.Errorf("setup.ps1 installs %s whatever the release", fixed)
	}
}
