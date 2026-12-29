package internal_test

// The tutorial (spec #458, section 3; issue #479): its project is real files
// in the repo beside the page, and the YAML on the page is those files. The
// test that runs the project against a SQL Server, and holds the output the
// page shows, is internal/engine/local/tutorial_test.go.

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	// tutorialPage is the tutorial, and tutorialProject the folder of its
	// project.
	tutorialPage    = "docs/tutorials/load-your-first-csv-file.md"
	tutorialProject = "docs/tutorials/first-csv-file"
)

// pageFileProblems are the differences between the whole files a page shows
// and the files of a project: a file the page shows that the project lacks or
// has otherwise, and a file of the project the page does not show.
func pageFileProblems(page string, project map[string]string) []string {
	var problems []string
	shown := map[string]bool{}
	for _, block := range docBlocks(page) {
		if len(block.lines) == 0 {
			continue
		}
		m := wholeFileMark.FindStringSubmatch(block.lines[0])
		if m == nil {
			continue
		}
		shown[m[1]] = true
		switch file, held := project[m[1]]; {
		case !held:
			problems = append(problems, "the page shows "+m[1]+", which the project does not hold")
		case file != block.text():
			problems = append(problems, m[1]+" on the page is not the project's file")
		}
	}
	names := make([]string, 0, len(project))
	for name := range project {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if !shown[name] {
			problems = append(problems, "the page does not show "+name+", which the project holds")
		}
	}
	return problems
}

func TestTutorialFileRuleFindsAPageThatIsNotItsProject(t *testing.T) {
	source := "# sources/share.yaml\ntype: local\nroot: /project/data\n"
	pipeline := "# pipelines/orders.yaml\nsource: share\nfiles: orders.csv\n"
	project := map[string]string{"sources/share.yaml": source, "pipelines/orders.yaml": pipeline}
	block := func(text string) string { return "```yaml\n" + text + "```\n" }
	for _, c := range []struct {
		name, page string
		problems   int
	}{
		{"the project's files", "# A page\n\n" + block(source) + "\nThen:\n\n" + block(pipeline), 0},
		{"a line changed on the page", block(source) + block(strings.Replace(pipeline, "orders.csv", "sales.csv", 1)), 1},
		{"a comment added on the page", block(source) + block(pipeline+"# as it is\n"), 1},
		{"a file the page does not show", block(source), 1},
		{"a file the project does not hold", block(source) + block(pipeline) + block("# pipelines/more.yaml\nsource: share\n"), 1},
		{"a fragment and a command", block(source) + block(pipeline) + block("# part of a pipeline file\nstrategy: full\n") + "```sh\nscoot run\n```\n", 0},
	} {
		if got := pageFileProblems(c.page, project); len(got) != c.problems {
			t.Errorf("%s: %d problems, want %d: %v", c.name, len(got), c.problems, got)
		}
	}
}

// The YAML on the tutorial's page equals the files of its project.
func TestTutorialPageShowsTheFilesOfItsProject(t *testing.T) {
	project := map[string]string{}
	root := filepath.Join("..", tutorialProject)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		project[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// A project file, a source and a pipeline: a walk that found none would
	// hold the page to nothing.
	if len(project) != 3 {
		t.Fatalf("%s holds %d YAML files, want its project file, one source and one pipeline", tutorialProject, len(project))
	}
	for _, problem := range pageFileProblems(readDoc(t, tutorialPage), project) {
		t.Errorf("%s: %s", tutorialPage, problem)
	}
}

// The data file is beside the project, with the licence it is published
// under, and no page of Markdown stands in the project's folder: the docs
// tests would take one for a page of the tutorials.
func TestTutorialProjectHoldsItsDataFileAndItsLicence(t *testing.T) {
	data := readDoc(t, tutorialProject+"/data/sales-orders.csv")
	if records := strings.Count(data, "\n") - 1; records != 500 {
		t.Errorf("the data file has %d records, want the first 500 orders", records)
	}
	if licence := readDoc(t, tutorialProject+"/ADVENTURE-WORKS-LICENSE.txt"); !strings.Contains(licence, "Copyright (c) Microsoft Corporation") || !strings.Contains(licence, "MIT License") {
		t.Error("the licence beside the data file is not Microsoft's MIT licence")
	}
	entries, err := os.ReadDir(filepath.Join("..", tutorialProject, "data"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("the folder the source lists holds %d files, want the data file alone: a plan counts the names it lists", len(entries))
	}
}

var (
	tutorialImageTag     = regexp.MustCompile(`ghcr\.io/druarnfield/scoot:([^\s"'` + "`" + `]+)`)
	tutorialEngineKey    = regexp.MustCompile(`(?m)^engine: (\S+)$`)
	tutorialVersionShown = regexp.MustCompile(`(?m)^scoot (\d\S*)$`)
)

// tutorialVersionProblems are the ways the versions of a tutorial differ:
// the tag of the image its page runs scoot from, the engine key of its
// project file, and the line the page shows below scoot --version. A reader
// whose image is another version than the project's engine key meets
// engine_version_mismatch at every command after validate.
func tutorialVersionProblems(page, projectFile string) []string {
	var problems []string
	one := func(what string, found [][]string) string {
		versions := map[string]bool{}
		for _, m := range found {
			versions[m[1]] = true
		}
		if len(versions) != 1 {
			problems = append(problems, fmt.Sprintf("%s: %d versions, want one", what, len(versions)))
			return ""
		}
		return found[0][1]
	}
	image := one("the image tag on the page", tutorialImageTag.FindAllStringSubmatch(page, -1))
	engine := one("the engine key of the project file", tutorialEngineKey.FindAllStringSubmatch(projectFile, -1))
	shown := one("the scoot X line the page shows", tutorialVersionShown.FindAllStringSubmatch(page, -1))
	if len(problems) > 0 {
		return problems
	}
	if engine != image {
		problems = append(problems, fmt.Sprintf("the project's engine key is %s and the page's image tag is %s", engine, image))
	}
	if shown != image {
		problems = append(problems, fmt.Sprintf("the page shows scoot %s and its image tag is %s", shown, image))
	}
	return problems
}

func TestTutorialVersionRuleFindsAVersionThatIsNotTheOthers(t *testing.T) {
	page := func(image, shown string) string {
		return "```sh\nscoot() { docker run --rm ghcr.io/druarnfield/scoot:" + image + " \"$@\"; }\n```\n\n" +
			"```sh\nscoot --version\n```\n\n```text\nscoot " + shown + "\n```\n\n```sh\nscoot validate\n```\n"
	}
	project := func(engine string) string { return "# scoot_project.yaml\nname: a\nengine: " + engine + "\n" }
	for _, c := range []struct {
		name, page, project string
		problems            int
	}{
		{"one version", page("1.2.3", "1.2.3"), project("1.2.3"), 0},
		{"another image tag", page("1.3.0", "1.2.3"), project("1.2.3"), 2},
		{"another engine key", page("1.2.3", "1.2.3"), project("1.3.0"), 1},
		{"another line shown", page("1.2.3", "1.3.0"), project("1.2.3"), 1},
		{"no image on the page", strings.Replace(page("1.2.3", "1.2.3"), "ghcr.io", "example.test", 1), project("1.2.3"), 1},
		{"no line shown", strings.Replace(page("1.2.3", "1.2.3"), "scoot 1.2.3\n", "", 1), project("1.2.3"), 1},
		{"no engine key", page("1.2.3", "1.2.3"), "# scoot_project.yaml\nname: a\n", 1},
		{"two image tags", page("1.2.3", "1.2.3") + "\nghcr.io/druarnfield/scoot:1.3.0\n", project("1.2.3"), 1},
	} {
		if got := tutorialVersionProblems(c.page, c.project); len(got) != c.problems {
			t.Errorf("%s: %d problems, want %d: %v", c.name, len(got), c.problems, got)
		}
	}
}

// The image the page runs scoot from, the engine key of the project and the
// version the page shows are one version (the audit of claims, finding 6).
func TestTutorialPageProjectAndImageAreOneVersion(t *testing.T) {
	for _, problem := range tutorialVersionProblems(readDoc(t, tutorialPage), readDoc(t, tutorialProject+"/scoot_project.yaml")) {
		t.Errorf("%s: %s", tutorialPage, problem)
	}
}
