package internal_test

// The starter project in the docs (ticket #518): what the page of scoot init
// shows is what the command writes and prints, and the install guide starts
// a project with it, through the image too.

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
)

const initPage = "docs/reference/scoot-init.md"

// initIn runs scoot init in a directory of its own and gives its stdout.
func initIn(t *testing.T, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := (cli.App{Stdout: &stdout, Stderr: &stderr}).Run(context.Background(), append([]string{"init"}, args...)); code != 0 {
		t.Fatalf("scoot init %q: exit %d: %s", args, code, stderr.String())
	}
	return stdout.String()
}

func TestTheInitPageShowsWhatInitWritesAndPrints(t *testing.T) {
	page := readDoc(t, initPage)
	version := regexp.MustCompile(`(?m)^engine: (\S+)$`).FindStringSubmatch(page)
	if version == nil {
		t.Fatalf("%s shows no project file with an engine", initPage)
	}
	t.Chdir(t.TempDir())
	printed := initIn(t, "adventure_works")
	if !strings.Contains(page, "```text\n"+filepath.ToSlash(printed)+"```\n") {
		t.Errorf("%s does not show what init prints:\n%s", initPage, printed)
	}
	// A test's build has no version: its project file names dev, and the
	// page on main.
	released := strings.NewReplacer("engine: dev\n", "engine: "+version[1]+"\n", "/blob/main/", "/blob/v"+version[1]+"/")
	written := func(dir string) string {
		text, err := os.ReadFile(filepath.Join(dir, "scoot_project.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		return released.Replace(string(text))
	}
	if text := written("adventure_works"); !strings.Contains(page, "```yaml\n# scoot_project.yaml\n"+text+"```\n") {
		t.Errorf("%s does not show the project file init writes:\n%s", initPage, text)
	}
	if err := os.Rename("adventure_works", "with_a_login"); err != nil {
		t.Fatal(err)
	}
	initIn(t, "adventure_works", "--windows-auth")
	_, dev, _ := strings.Cut(written("adventure_works"), "\n  dev:\n    ")
	if dev = strings.ReplaceAll(dev, "\n    ", "\n"); !strings.Contains(page, "```yaml\n# part of an environment\n"+dev+"```\n") {
		t.Errorf("%s does not show the environment init --windows-auth writes:\n%s", initPage, dev)
	}
	for _, file := range []string{".gitignore", "scoot.env"} {
		text, err := os.ReadFile(filepath.Join("with_a_login", file))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Fields(string(text)) {
			if !strings.Contains(page, "`"+line+"`") {
				t.Errorf("%s does not name the line %s of %s", initPage, line, file)
			}
		}
	}
}

func TestTheInstallGuideStartsAProjectWithInit(t *testing.T) {
	pageHas(t, installPage, "## Start a project",
		"scoot init adventure_works", `--user "$(id -u):$(id -g)"`, "init --name adventure_works", "`scoot.env`", "](../reference/scoot-init.md)")
	if !strings.Contains(readDoc(t, "docs/reference/project-layout.md"), "](scoot-init.md)") {
		t.Error("the page of a project's files does not link scoot init")
	}
}
