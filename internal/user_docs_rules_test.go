package internal_test

// The fix pass of stage 1 of the user documentation (spec #458): what the
// audits of the stage found that a test can hold.

import (
	"strings"
	"testing"
)

// noPageSays fails when a page of the four folders, the index or the README
// still holds a sentence that is no longer true. A sentence that left one
// guide could come back on any of the pages made from it, so each is held
// over every page there is, and a new page is held the day it is added.
func noPageSays(t *testing.T, stale ...string) {
	t.Helper()
	pages := append(modePages(t), docsIndex, "README.md")
	if len(pages) < 50 {
		t.Errorf("the walk found %d pages: it has not found the folders", len(pages))
	}
	for _, page := range pages {
		says(t, page, readDoc(t, page), stale...)
	}
}

// The lines of the index stand in the order of their files' names, within
// each of its sections.
func TestTheIndexIsInFileNameOrder(t *testing.T) {
	last, lines := "", 0
	for _, line := range strings.Split(readDoc(t, docsIndex), "\n") {
		if strings.HasPrefix(line, "## ") {
			last = ""
			continue
		}
		m := docLink.FindStringSubmatch(line)
		if !strings.HasPrefix(line, "- [") || m == nil || !strings.HasSuffix(m[1], ".md") {
			continue
		}
		lines++
		if m[1] < last {
			t.Errorf("%s: %s stands after %s", docsIndex, m[1], last)
		}
		last = m[1]
	}
	if lines < 50 {
		t.Errorf("%s: %d lines link a page: the index was not read", docsIndex, lines)
	}
}
