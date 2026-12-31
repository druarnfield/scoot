package local_test

import (
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// stopLimit is the limit of a stop as a whole (#511): what a stopped run has
// not tidied up or recorded 7 seconds after its cancel, it gives up.
const stopLimit = 7 * time.Second

// stopLimitSlack is what Run may take past the limit to return: the limit is
// on what it waits for, and the test's machine is busy.
const stopLimitSlack = 1500 * time.Millisecond

// behindARelay makes a project of one append pipeline, `dst` from `big`,
// whose environment can be reached through a relay and whose source is
// always read straight from the server. It gives the project's directory and
// the variables of both ways to the environment.
func behindARelay(t *testing.T, f *testdb.Fixture, name string) (dir string, direct, relayed map[string]string, relay *testdb.Relay) {
	t.Helper()
	host, port := "SCOOT_TEST_"+name+"_HOST", "SCOOT_TEST_"+name+"_PORT"
	projectFile := f.ProjectFile()
	for from, to := range map[string]string{"host: {env: " + testdb.EnvMSSQLHost + "}": "host: {env: " + host + "}", "port: {env: " + testdb.EnvMSSQLPort + "}": "port: {env: " + port + "}"} {
		if !strings.Contains(projectFile, from) {
			t.Fatalf("the project file has no %q", from)
		}
		projectFile = strings.Replace(projectFile, from, to, 1)
	}
	dir = writeProject(t, map[string]string{
		"scoot_project.yaml": projectFile,
		"sources/src.yaml":   f.SourceFile(),
		"pipelines/dst.yaml": appendPipeline(f, "big", "dst"),
	})
	direct, relayed = f.Env(), f.Env()
	direct[host], direct[port] = direct[testdb.EnvMSSQLHost], direct[testdb.EnvMSSQLPort]
	relay = testdb.NewRelay(t, net.JoinHostPort(direct[host], direct[port]))
	relayed[host], relayed[port] = "127.0.0.1", strconv.Itoa(relay.Port())
	return dir, direct, relayed, relay
}

// A run is stopped while its control transaction is idle, in the extract or
// the load, on a server that says nothing from then on. No statement of the
// transaction is in flight, so nothing closes its connection, and its
// rollback is never answered. A stop has one limit as a whole (#511): at 7
// seconds the run closes the connection under the rollback and gives up what
// it has not recorded, saying so for each row.
//
// What is left is what a run that died leaves: the target as it was, the
// rows of the run left running, and the next run marks them and loads once.
func TestARunStoppedOnAServerThatSaysNothingReturnsAtTheStopsLimit(t *testing.T) {
	// Not parallel: this measures how long a cancelled run takes to return.
	for _, stage := range []engine.Stage{engine.StageExtract, engine.StageLoad} {
		t.Run("stopped in its "+string(stage), func(t *testing.T) {
			f := testdb.New(t)
			manyRows(f, "big", 400_000)
			dir, direct, relayed, relay := behindARelay(t, f, "STOP_LIMIT_"+strings.ToUpper(string(stage)))
			straight := func() (engine.RunResult, *events, error) {
				return runWith(t, env(direct), engine.RunRequest{ProjectDir: dir}, nil)
			}
			first, _, err := straight()
			succeeded(t, first, err)
			before := objectID(t, f, "dst")

			run := runCancelling(t, env(relayed), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event, cancel func()) {
				if during(ev, stage, "dst") {
					relay.Hold()
					cancel()
				}
			})
			if run.err != nil {
				t.Fatalf("a cancelled run returned an error: %v", run.err)
			}
			if run.took > stopLimit+stopLimitSlack {
				t.Errorf("Run returned %s after it was cancelled, want within the stop's limit of %s; after the cancellation:\n%s", run.took, stopLimit, strings.Join(run.after, "\n"))
			}
			if got := outcomes(run.result); got != "dst:interrupted" || run.result.Outcome != engine.OutcomeInterrupted {
				t.Errorf("outcome %s, pipelines %s; want interrupted", run.result.Outcome, reasons(run.result))
			}
			// The server finds the connections gone, and rolls back.
			relay.Close()

			if n := rowsIn(t, f, "dst"); n != 400_000 {
				t.Errorf("the target holds %d rows, want the 400000 it held", n)
			}
			if now := objectID(t, f, "dst"); now != before {
				t.Errorf("the target was replaced: object id %d, was %d", now, before)
			}
			// Each row the run could not record, it said so of, and why.
			if left := stoppedRows(t, f, run); left != 2 {
				t.Errorf("%d rows of the stopped run were left running, want 2: the server said nothing; after the cancellation:\n%s", left, strings.Join(run.after, "\n"))
			}
			for _, row := range []string{"could not record dst as interrupted in _scoot.pipeline_runs", "could not close the run's record in _scoot.runs"} {
				want := "state_unwritable: " + row + ": the run was stopped 7 seconds ago, and a stopped run gives up then what it has left to do; the row stays running until the next run marks it interrupted"
				said := false
				for _, ev := range run.sink.list {
					said = said || ev.Level == engine.LevelWarn && ev.Message == want
				}
				if !said {
					t.Errorf("the run never warned %q; after the cancellation:\n%s", want, strings.Join(run.after, "\n"))
				}
			}

			// The load table is made in the load, and its drop is given up too.
			if stage == engine.StageLoad {
				want := "the load table " + testdb.Database() + "." + f.Table("scoot_load_dst") + " was not dropped, because the run was stopped 7 seconds ago, and a stopped run gives up then what it has left to do; the next run of the pipeline drops it"
				if said := notDropped(run.sink); len(said) != 1 || said[0] != want {
					t.Errorf("of its load table the run warned:\n  %s\nwant:\n  %s", strings.Join(said, "\n  "), want)
				}
			}

			marked := runsUntilTheLockIsFree(t, straight)
			want := "marked 1 earlier run and 1 pipeline run as interrupted: their process ended without recording an outcome"
			if strings.Join(marked, "\n") != want {
				t.Errorf("the runs after it said %q, want %q", marked, want)
			}
			where := "run_id = N'" + run.result.RunID + "'"
			for _, table := range []string{"pipeline_runs", "runs"} {
				if outcome, finished := stateOutcome(t, f, table, where); outcome != "interrupted" || !finished {
					t.Errorf("after the next run the row of the stopped run in %s is recorded as %q (finished_at set: %t), want interrupted", table, outcome, finished)
				}
			}
			if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM _scoot.runs WHERE project = N'"+f.Project+"' AND outcome = N'running'")); n != 0 {
				t.Errorf("%d runs of the project are left running", n)
			}
			if n := rowsIn(t, f, "dst"); n != 800_000 {
				t.Errorf("after the next run the target holds %d rows, want 800000: the 400000 it held and the source's once", n)
			}
			if exists(t, f, "scoot_load_dst") {
				t.Error("the load table is still there after the next run")
			}
		})
	}
}
