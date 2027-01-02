package internal_test

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// The SSAS read floor (the SSAS reader spec #581, section 11; ticket #584) is
// run as the other floors are, and the maintainers' document says how and
// when. That its workflow starts by hand or on ssas-floor/** alone is held
// with theirs.
func TestTheSSASReadFloorIsMeasuredAndRecorded(t *testing.T) {
	for file, words := range map[string][]string{
		".github/workflows/ssas-read-floor.yml": {
			"name: SSAS read floor", "./scripts/ssas-runner/setup.ps1 -Mode", "./scripts/ssas-runner/floor-databases.ps1 -Mode", "make test-ssas-floor MODE=${{ matrix.mode }} PART=${{ matrix.part }}",
		},
		"Makefile":                     {"\ntest-ssas-floor:\n\tscripts/ssas-runner/floor.sh '$(MODE)' '$(PART)' '$(STATEMENT)'\n"},
		"scripts/ssas-runner/floor.sh": {"scripts/ssas-runner/floor-build.sh", "scripts/ssas-runner/floor-driver-build.ps1", "go run ./internal/tools/ssasfloor -mode"},
		"scripts/ssas-runner/floor-build.sh": {
			"release=v0.3.2\n", "program=internal/tools/ssasfloor/read\n",
		},
		"docs/maintainers/benchmarks.md": {
			"## The SSAS read floor", `gh workflow run "SSAS read floor"`, "make test-ssas-floor", "`ssas-floor/<name>`",
			"`v0.3.2`", "holds nothing", "the same digest", "is a reason to measure it again",
			"1,000,000", "2,000,000", "`bench`", "`benchmd`",
			// What is reported beside the four, each line by its name in the
			// summary (internal/tools/ssasfloor/lines.go).
			"### What is reported beside them", "held to nothing", "three counted rounds",
			"`dense at 100 Mbit/s`", "`dense beside the .NET driver`", "`mostly empty beside the .NET driver`",
			"`DAX fact table`", "`DAX customers table`", "`sample cube sales`", "`sample cube mostly empty`",
			"drops its rows while scoot lands them", "peak memory", "`msmdsrv`", "stops the timing",
			// What the digest does not hold, and what it cannot bear.
			"No statement of the floor may return a 4-byte real", "only the number of rows and columns is compared", "holds the two Linux builds to each other",
		},
		"scripts/ssas-runner/floor-driver-build.ps1": {`internal\tools\ssasfloor\adomdread`, "RestoreLockedMode=true"},
		// The floor's job makes its databases as the administrator, in both modes.
		"docs/maintainers/testing.md": {"| `SCOOT_TEST_SSAS_ADMIN_USER`, `_ADMIN_PASSWORD` | An SSAS administrator. The live suite uses it for the lock conflict on Tabular alone, which is skipped without it. The SSAS read floor's job makes its databases with it, in both modes |"},
	} {
		text := readDoc(t, file)
		for _, w := range words {
			if !strings.Contains(text, w) {
				t.Errorf("%s: does not contain %q", file, w)
			}
		}
	}
}

// SSAS 2022 is tried on Windows Server 2022 only, and each server mode needs
// an installation of its own.
func TestTheSSASReadFloorHasAJobForEachServerMode(t *testing.T) {
	var wf struct {
		Jobs map[string]struct {
			RunsOn   string `yaml:"runs-on"`
			Strategy struct {
				FailFast bool `yaml:"fail-fast"`
				Matrix   struct {
					Mode []string `yaml:"mode"`
					Part []string `yaml:"part"`
				} `yaml:"matrix"`
			} `yaml:"strategy"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(readDoc(t, ".github/workflows/ssas-read-floor.yml")), &wf); err != nil {
		t.Fatal(err)
	}
	job := wf.Jobs["floor"]
	if job.RunsOn != "windows-2022" {
		t.Errorf("it runs on %q, want windows-2022", job.RunsOn)
	}
	if got := strings.Join(job.Strategy.Matrix.Mode, " "); got != "tabular multidimensional" {
		t.Errorf("its modes are %q", got)
	}
	// The floor's statements in one job and what is reported in another, so
	// that no job takes over 30 minutes.
	if got := strings.Join(job.Strategy.Matrix.Part, " "); got != "floor reported" {
		t.Errorf("its parts are %q", got)
	}
	if job.Strategy.FailFast {
		t.Error("one mode's failure stops the other's job")
	}
}
