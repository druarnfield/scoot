package internal_test

import (
	"strings"
	"testing"
)

// Scoot writes no value of a row that fails a check to its records, and the
// documents say so with no exception for the keys of a merge
// (TestTheKeysAMergeFailsOverAreNotWrittenToScootsRecords and
// TestTheValuesThatFailTheCheckAreNotWrittenToScootsRecords hold it).
func TestTheDocumentsSayThatTheRecordsKeepNoValueARunFailedOver(t *testing.T) {
	const operations, engine = "docs/operations.md", "docs/specs/step-1-engine-cli.md"
	for _, doc := range []struct{ path, heading, says string }{
		{operations, "### What one run recorded", "none of the values it shows"},
		{engine, "### 8. The check before writing (ADR 0002, \"Scoot checks the extract before writing\")", "none of the values"},
	} {
		section := docSection(t, doc.path, doc.heading)
		holds(t, doc.path+", "+doc.heading, section, doc.says)
		says(t, doc.path+", "+doc.heading, section, "Not yet so for a merge's keys", "does record the values", "records its message whole, with the values")
	}
	holds(t, engine, readDoc(t, engine), "the first error's text, less the values of rows that scoot shows in it")
}

// docSection is the part of a document from a heading to the next heading of
// the same depth or a higher one. A # in a block of code is no heading.
func docSection(t *testing.T, path, heading string) string {
	t.Helper()
	depth := strings.Index(heading, " ")
	var out []string
	inside, code := false, false
	for _, line := range strings.Split(readDoc(t, path), "\n") {
		if strings.HasPrefix(line, "```") {
			code = !code
		}
		if marks := len(line) - len(strings.TrimLeft(line, "#")); !code && marks > 0 && strings.HasPrefix(line[marks:], " ") {
			if inside && marks <= depth {
				break
			}
			inside = inside || line == heading
		}
		if inside {
			out = append(out, line)
		}
	}
	if !inside {
		t.Fatalf("%s has no heading %q", path, heading)
	}
	return strings.Join(out, "\n")
}

func holds(t *testing.T, where, text string, words ...string) {
	t.Helper()
	for _, w := range words {
		if !strings.Contains(strings.ToLower(text), strings.ToLower(w)) {
			t.Errorf("%s: does not contain %q", where, w)
		}
	}
}

func says(t *testing.T, where, text string, stale ...string) {
	t.Helper()
	for _, s := range stale {
		if strings.Contains(strings.ToLower(text), strings.ToLower(s)) {
			t.Errorf("%s: still says %q", where, s)
		}
	}
}
