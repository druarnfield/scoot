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
