package internal_test

// What the code review of stage 3 found on two pages (spec #458): each a
// sentence that said more than scoot or Airflow does.

import (
	"strings"
	"testing"
)

// Of the two listings of a remote source, only the one made again once the
// files are fetched is tried again after a lost connection
// (internal/extract/fetch.go, unchanged). The one that finds a pipeline
// run's files is made once (internal/extract/files.go), as
// docs/reference/operating-file-sources.md says.
func TestTheRunPageSaysWhichListingIsTriedAgain(t *testing.T) {
	const page = "docs/explanation/how-a-run-works.md"
	text := readDoc(t, page)
	for _, gone := range []string{"and the listing of a remote source."} {
		if strings.Contains(text, gone) {
			t.Errorf("%s says %q, and the listing that finds the files is made once", page, gone)
		}
	}
	for _, stands := range []string{
		"the second listing of a remote source, which checks that no file changed while it was fetched",
		"The first listing, which finds the files to read, is made once.",
	} {
		if !strings.Contains(text, stands) {
			t.Errorf("%s does not say %q", page, stands)
		}
	}
}

// Unpausing a DAG can start a run, so a trigger after it is for the case
// where it started none: both together make two runs.
func TestTheAirflowPageTriggersOnlyWhereUnpausingStartedNoRun(t *testing.T) {
	const page = "docs/how-to/call-scoot-from-airflow.md"
	text := readDoc(t, page)
	if gone := "unpause each, and trigger it to run it now"; strings.Contains(text, gone) {
		t.Errorf("%s says %q, which starts a second run where unpausing started one", page, gone)
	}
	if stands := "unpause each, and trigger it only where unpausing started no run."; !strings.Contains(text, stands) {
		t.Errorf("%s does not say %q", page, stands)
	}
}
