package internal_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// TestNothingIsReleasedUntilAllThreeArePassed reads the release workflow: one
// job may write to the repository or the registry, it runs only for a pushed
// tag, and it waits for the image and both binaries, built and tested (Go
// drivers spec #209, change R). Before anything is built the changed drivers
// are rebuilt from the Go proxy and their patches (change 6), and what is
// published is checked against the commit the tag names.
func TestNothingIsReleasedUntilAllThreeArePassed(t *testing.T) {
	text, err := os.ReadFile(filepath.Join("..", ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	type permissions map[string]string
	var workflow struct {
		Permissions permissions
		Env         map[string]string
		Defaults    struct{ Run struct{ Shell string } }
		Jobs        map[string]struct {
			If          string
			Needs       []string
			Permissions permissions
			Steps       []struct{ Run string }
		}
	}
	if err := yaml.Unmarshal(text, &workflow); err != nil {
		t.Fatal(err)
	}
	// make takes these from the environment, and would name the image by them.
	for _, name := range []string{"IMAGE", "TAG", "VERSION"} {
		if value, set := workflow.Env[name]; set {
			t.Errorf("the workflow sets %s (%s), which the Makefile reads", name, value)
		}
	}
	// Named, bash runs with pipefail; the default does not.
	if shell := workflow.Defaults.Run.Shell; shell != "bash" {
		t.Errorf("the default shell is %q, want bash: a command that fails in a pipe must fail its step", shell)
	}
	writes := func(p permissions) bool {
		for _, level := range p {
			if level == "write" {
				return true
			}
		}
		return false
	}
	if len(workflow.Permissions) == 0 || writes(workflow.Permissions) {
		t.Errorf("the workflow's own permissions are %v; want them read-only", workflow.Permissions)
	}
	for name, job := range workflow.Jobs {
		if name != "publish" && writes(job.Permissions) {
			t.Errorf("the job %s may write", name)
		}
	}
	publish := workflow.Jobs["publish"]
	if !writes(publish.Permissions) {
		t.Error("the job publish may not write: which job publishes?")
	}
	if want := "github.event_name == 'push' && github.ref_type == 'tag'"; publish.If != want {
		t.Errorf("publish runs if %q, want %q", publish.If, want)
	}
	// The first command the Linux job runs, before the checks and the build.
	for _, step := range workflow.Jobs["linux"].Steps {
		if step.Run != "" {
			if step.Run != "make third-party" {
				t.Errorf("the Linux job runs %q first, want make third-party, the rebuild check", step.Run)
			}
			break
		}
	}
	for _, script := range []string{"scripts/release.sh ", "scripts/release-github.sh "} {
		found := false
		for _, step := range publish.Steps {
			if strings.Contains(step.Run, script) {
				found = true
				if !strings.Contains(step.Run, `"$GITHUB_SHA"`) {
					t.Errorf("publish runs %s without the commit released: %q", script, step.Run)
				}
			}
		}
		if !found {
			t.Errorf("publish does not run %s", script)
		}
	}
	for _, need := range []string{"linux", "windows", "archives"} {
		if !slices.Contains(publish.Needs, need) {
			t.Errorf("publish does not wait for %s", need)
		}
		if _, there := workflow.Jobs[need]; !there {
			t.Errorf("there is no job %s", need)
		}
	}
}

// TestAFailedUpgradeTestStopsTheRelease reads what a release does with the
// upgrade test (spec #265, Testing Decisions, the fourth check): the Linux
// job runs it once the image is built and before anything keeps the image,
// no failure of it is passed over, and both jobs after it wait for that job
// under no condition of their own that would let them run without it.
func TestAFailedUpgradeTestStopsTheRelease(t *testing.T) {
	text, err := os.ReadFile(filepath.Join("..", ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs map[string]struct {
			If              string
			Needs           []string
			ContinueOnError any `yaml:"continue-on-error"`
			Steps           []struct {
				Run, If         string
				ContinueOnError any `yaml:"continue-on-error"`
				Env             map[string]string
			}
		}
	}
	if err := yaml.Unmarshal(text, &workflow); err != nil {
		t.Fatal(err)
	}
	linux := workflow.Jobs["linux"]
	at := func(command string) int {
		for i, step := range linux.Steps {
			if strings.HasPrefix(step.Run, command) {
				return i
			}
		}
		t.Fatalf("the Linux job does not run %q", command)
		return -1
	}
	upgrade := at("make test-upgrade ")
	if built, kept := at("make test-image "), at("docker save "); upgrade < built || upgrade > kept {
		t.Errorf("the Linux job runs the upgrade test as step %d, the build as %d and keeps the image as %d; want it between them", upgrade, built, kept)
	}
	step := linux.Steps[upgrade]
	if step.If != "" || step.ContinueOnError != nil || linux.If != "" || linux.ContinueOnError != nil {
		t.Errorf("the upgrade test may be skipped or its failure passed over: step %+v", step)
	}
	if want := `make test-upgrade VERSION="${RELEASE_TAG#v}"`; step.Run != want {
		t.Errorf("the upgrade test is %q, want %q alone", step.Run, want)
	}
	if step.Env["GH_TOKEN"] == "" {
		t.Error("the upgrade test is given no GH_TOKEN, by which it finds the last release")
	}
	for _, later := range []string{"archives", "publish"} {
		job := workflow.Jobs[later]
		if !slices.Contains(job.Needs, "linux") {
			t.Errorf("%s does not wait for the job of the upgrade test", later)
		}
		// GitHub skips a job whose need failed, unless its condition calls
		// one of these.
		if regexp.MustCompile(`(always|failure|cancelled)\s*\(`).MatchString(job.If) {
			t.Errorf("%s runs if %q, also after a failure", later, job.If)
		}
	}

	// `go test` passes when its pattern names no test.
	makefile, err := os.ReadFile(filepath.Join("..", "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	named := regexp.MustCompile(`(?m)^test-upgrade:.*\n\t.* -run '\^(\w+)\$\$' \./cmd/scoot/$`).FindSubmatch(makefile)
	if named == nil {
		t.Fatal("make test-upgrade names no one test of cmd/scoot")
	}
	tests, err := os.ReadFile(filepath.Join("..", "cmd", "scoot", "upgrade_image_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tests), "func "+string(named[1])+"(t *testing.T)") {
		t.Errorf("make test-upgrade runs %s, which is no test", named[1])
	}
}
