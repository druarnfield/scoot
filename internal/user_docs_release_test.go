package internal_test

// The tutorial's version and the release (the code review of stage 1 of spec
// #458, the owner's ruling 29). TestTutorialPageProjectAndImageAreOneVersion
// holds the tutorial's three versions to each other and nothing holds them to
// the release, so the release page names them as a step.

import (
	"strings"
	"testing"
)

// The release page says, under "The version", where a release sets the
// tutorial's version, which test holds the three places to each other, and
// that the line saying the version is not released goes.
func TestTheReleasePageNamesTheTutorialsThreeVersions(t *testing.T) {
	const page = "docs/maintainers/releasing.md"
	section := docSection(t, page, "## The version")
	for _, want := range []string{
		"](../tutorials/load-your-first-csv-file.md)", "`ghcr.io/druarnfield/scoot:", "`scoot X.Y.Z`",
		"`engine:`", "`docs/tutorials/first-csv-file/scoot_project.yaml`",
		"`TestTutorialPageProjectAndImageAreOneVersion`", "isn't released yet",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("%s, \"The version\", does not have %q", page, want)
		}
	}
}

// Until its version is released the tutorial says so before its first step,
// where a reader learns it before starting a SQL Server.
func TestTheTutorialSaysItsVersionIsNotReleasedBeforeItsFirstStep(t *testing.T) {
	text := readDoc(t, tutorialPage)
	engine := ""
	for _, line := range strings.Split(readDoc(t, tutorialProject+"/scoot_project.yaml"), "\n") {
		if v, ok := strings.CutPrefix(line, "engine: "); ok {
			engine = strings.TrimSpace(v)
		}
	}
	if engine == "" {
		t.Fatalf("%s/scoot_project.yaml has no engine key", tutorialProject)
	}
	const line = "isn't released yet"
	if !strings.Contains(text, line) {
		t.Skipf("%s does not say its version is not released: a release took the line out", tutorialPage)
	}
	top, _, _ := strings.Cut(text, "\n## 1. ")
	if !strings.Contains(top, "scoot "+engine+", which "+line) {
		t.Errorf("%s says %q, and not before its first step as \"scoot %s, which %s\"", tutorialPage, line, engine, line)
	}
}
