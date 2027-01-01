package internal_test

import (
	"strings"
	"testing"
)

// What the how-to pages followed again by hand for release 0.3.2 did not hold
// (docs/maintainers/releasing.md, "The pages run again by hand"), and the rows
// of what is tested that record the runs.

const recoverPage = "docs/how-to/recover-from-a-failed-run.md"

// With the network down SQL Server does not learn that scoot closed its
// connection, and held the target's lock for 16 minutes, once. A stop during
// the apply ends before the stop's 7 seconds, on the limits of its steps.
func TestTheRecoverPageSaysWhatASilentServerLeaves(t *testing.T) {
	pageHas(t, recoverPage, "",
		"scoot waits those 7 seconds for the rollback and then closes its connection. SQL Server rolls back by itself when it learns that the connection has gone.",
		"- A run started after a stop can fail with `target_lock_held`, because SQL Server is still rolling the stopped run back, or has not yet found that its connection has gone. Run it again: it succeeds once that is done.\n- After a stop on a server that answered, that is seconds. After a stop while the network was down it was half a minute when measured, and once 16 minutes when the stop came during the apply. Until then readers of the target's table can wait too, and `scoot status` may already show the run as `interrupted`.\n- The wait ends by itself. A database administrator can end it sooner by ending the stopped run's session on the server, which rolls it back.\n",
		"A stop that comes during the apply ends sooner, in about 5 seconds, and its warnings end `context deadline exceeded`.",
		"That run says so in a warning near its start: `marked 1 earlier run and 1 pipeline run as interrupted: their process ended without recording an outcome`.",
		"- There are no stale locks to clear in scoot's records: SQL Server frees them when it drops the stopped run's connection, which after a network failure can be minutes after scoot has exited.\n")
	pageLacks(t, recoverPage, "at which SQL Server rolls back by itself", "A run started straight after a stop", "SQL Server frees them when the connection goes")
}

// The explanation says of the same close what the how-to page says.
func TestTheRunPageSaysWhenSQLServerRollsAStoppedRunBack(t *testing.T) {
	const page = "docs/explanation/how-a-run-works.md"
	pageHas(t, page, "", "SQL Server rolls back by itself when it learns that the connection has gone")
	pageLacks(t, page, "at which SQL Server rolls back by itself")
}

// A server that answers nothing keeps scoot for at most the stop's limit, and
// Airflow ends its own task process 5 seconds after it asks it to stop,
// whatever the container does.
func TestTheAirflowPageSaysWhatAirflowsOwnLimitCanCost(t *testing.T) {
	const page = "docs/how-to/call-scoot-from-airflow.md"
	pageHas(t, page, "### Stop a run, and read the log",
		"- **Stopping.** Airflow stops the container as `docker stop` does: SIGTERM, then SIGKILL after 10 seconds. Scoot's stop takes up to about 5 seconds when the server answers (under a second was seen for a pipeline that waited on a lock), so it records `interrupted` first; the next run marks interrupted any it did not.",
		"- When the server answers nothing, scoot gives up at most 7 seconds after the signal and exits with code 143 and a warning for what it left, so that kill finds it gone. A stop during the apply was gone in about 4 seconds; one during the extract or the load uses the 7. `scoot status` shows the pipeline as `running` until the server is back.",
		"- Airflow 3.1 also ends its own task process 5 seconds after it asks it to stop, whatever the container does. A stop that is not over by then can leave scoot's last lines out of the task log, which then ends `Task killed!`, and leave the container on the Docker host: `docker logs` has the lines, and the container is yours to remove.",
		"- That was seen in one of two stops that took about 4 seconds. A stop that took the whole 7 seconds was not made under Airflow.",
		"- A task marked failed while it runs is stopped that way, and when the stop is over within those 5 seconds its log ends with scoot's own account, which names the target and says it is as it was: `sales_order_header interrupted after 43.5 s`.")
}

// Each page that was followed again for 0.3.2 has the run in its row, after
// those of the releases before.
func TestWhatIsTestedRecordsThePagesFollowedFor032(t *testing.T) {
	const followed = "Followed again on 1 January 2027, with an image built from the commit of 0.3.2 and stamped so, since 0.3.2 was not published, "
	rows := docSection(t, whatIsTestedPage, "## The how-to pages")
	for page, wants := range map[string][]string{
		"recover-from-a-failed-run":              {followed, "seventeen with the server silent", "for 16 minutes after scoot had exited, measured once"},
		"get-past-a-broken-or-changed-data-file": {followed, "each `append` case again", "loaded with a header alone and that came again with rows"},
		"call-scoot-from-airflow":                {followed, "on one of the two Airflow ended its own task process"},
		"read-data-files-from-sftp-ftp-or-s3":    {followed, "whose size the FTP driver now asks for before a fetch"},
		"log-in-to-sql-server-with-windows-authentication": {
			"Not followed for 0.3.2, as before, for want of a Windows machine with an account that has a login on a SQL Server", "the Windows job's tests of issue 519 stand in for its new section"},
	} {
		row := ""
		for _, line := range strings.Split(rows, "\n") {
			if strings.Contains(line, "](../how-to/"+page+".md) |") {
				row = line
			}
		}
		for _, want := range wants {
			if !strings.Contains(row, want) {
				t.Errorf("%s: the row of %s does not have %q", whatIsTestedPage, page, want)
			}
		}
	}
	pageHas(t, whatIsTestedPage, "## Calling scoot from Airflow", "a stop that takes scoot's whole 7 seconds under Airflow")
}
