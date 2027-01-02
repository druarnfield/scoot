package internal_test

// The script that sets a release's version (#535): the release page names it
// where a release maintainer looks for the edit.

import (
	"strings"
	"testing"
)

func TestTheReleasePageNamesTheScriptThatSetsTheVersion(t *testing.T) {
	const page = "docs/maintainers/releasing.md"
	for _, heading := range []string{"## The version", "## Cutting a release"} {
		if section := docSection(t, page, heading); !strings.Contains(section, "`make set-version TO=X.Y.Z`") {
			t.Errorf("%s, %q, does not name `make set-version TO=X.Y.Z`", page, heading)
		}
	}
}

// The next version must be settable in the pages as they stand. The check
// runs in the cheap jobs of every pull request, so the release page sends
// its reader to it.
func TestTheReleasePageNamesTheCheckThatTheNextVersionCanBeSet(t *testing.T) {
	const page = "docs/maintainers/releasing.md"
	for _, says := range []string{"`make test-set-version`", "a copy of the repository's own pages"} {
		if !strings.Contains(docSection(t, page, "## The version"), says) {
			t.Errorf("%s, \"## The version\", does not say %q", page, says)
		}
	}
}
