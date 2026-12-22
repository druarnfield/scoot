package internal_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.yaml.in/yaml/v4"
)

// TestNothingIsReleasedUntilAllThreeArePassed reads the release workflow: one
// job may write to the repository or the registry, it runs only for a pushed
// tag, and it waits for the image and both binaries, built and tested (Go
// drivers spec #209, change R).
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
	for _, need := range []string{"linux", "windows", "archives"} {
		if !slices.Contains(publish.Needs, need) {
			t.Errorf("publish does not wait for %s", need)
		}
		if _, there := workflow.Jobs[need]; !there {
			t.Errorf("there is no job %s", need)
		}
	}
}
