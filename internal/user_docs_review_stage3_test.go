package internal_test

// What the code review of stage 3 found on two pages (spec #458): each a
// sentence that said more than scoot or Airflow does.

import (
	"strings"
	"testing"
)

// Both listings of a remote source are tried again after a lost connection:
// the one made once the files are fetched (internal/extract/fetch.go,
// unchanged) and, since #451, the one that finds a pipeline run's files
// (internal/extract/files.go, open), as
// docs/reference/operating-file-sources.md says.
func TestTheRunPageSaysWhichListingIsTriedAgain(t *testing.T) {
	const page = "docs/explanation/how-a-run-works.md"
	text := readDoc(t, page)
	for _, gone := range []string{"and the listing of a remote source.", "is made once."} {
		if strings.Contains(text, gone) {
			t.Errorf("%s says %q, and a run lists twice, and tries both again", page, gone)
		}
	}
	for _, stands := range []string{
		"the second listing of a remote source, which checks that no file changed while it was fetched",
		"attempts at four things",
		"the first listing of a remote source, which finds the files to read",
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

// A reader pastes a block whole. One that unpauses a DAG and triggers it
// starts two runs on a day when unpausing started one, so the two commands
// stand in blocks of their own, and the trigger's has its condition above it.
func TestTheAirflowPageShowsUnpauseAndTriggerApart(t *testing.T) {
	const page = "docs/how-to/call-scoot-from-airflow.md"
	text := readDoc(t, page)
	parts := strings.Split(text, "```")
	for i := 1; i < len(parts); i += 2 {
		if block := parts[i]; strings.Contains(block, "dags unpause") && strings.Contains(block, "dags trigger") {
			t.Errorf("%s has one block that unpauses a DAG and triggers it:\n%s", page, block)
		}
	}
	if stands := "Trigger a run only if `airflow dags list-runs adventure_works` shows that unpausing started none.\n\n   ```sh\n   airflow dags trigger adventure_works\n   ```"; !strings.Contains(text, stands) {
		t.Errorf("%s does not say, above a block of its own:\n%s", page, stands)
	}
}
