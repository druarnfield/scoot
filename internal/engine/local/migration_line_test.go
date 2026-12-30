package local_test

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The line of a run that migrated the state schema of an earlier release
// (ticket #495).

// aboutTheStateSchema is every event that speaks of the state schema.
func aboutTheStateSchema(sink *events) []engine.Event {
	var out []engine.Event
	for _, ev := range sink.list {
		if strings.Contains(ev.Message, "state schema") {
			out = append(out, ev)
		}
	}
	return out
}

// saysItMigrated checks that a run's second event, straight after
// run_started, says that it migrated the state schema and between which
// versions, and is a plain log event. It gives how long the line says that
// took.
func saysItMigrated(t *testing.T, sink *events, runID string, from, to int64) time.Duration {
	t.Helper()
	if len(sink.list) < 2 || sink.list[0].Event != engine.EventRunStarted {
		t.Fatalf("the run's events: %v, want run_started first", sink.kinds())
	}
	line := sink.list[1]
	m := regexp.MustCompile(fmt.Sprintf(`^migrated the state schema from version %d to version %d in (\d+(?:\.\d)?) (ms|s)$`, from, to)).FindStringSubmatch(line.Message)
	if m == nil {
		t.Fatalf("the line after run_started is %q, want that the state schema was migrated from version %d to version %d", line.Message, from, to)
	}
	if want := (engine.Event{Event: engine.EventLog, Level: engine.LevelInfo, RunID: &runID, Message: line.Message}); !reflect.DeepEqual(line, want) {
		t.Errorf("the line is %+v, want a log event at info with a message alone: %+v", line, want)
	}
	took, err := time.ParseDuration(m[1] + m[2])
	if err != nil {
		t.Fatal(err)
	}
	return took
}

// A first run in an environment creates the state schema, which is no
// migration of anything: its log is that of any run.
func TestARunThatCreatesTheStateSchemaSaysNothingOfIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1)")
	_, dir := ownDatabase(t, f, map[string]string{"fresh": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.fresh\nstrategy: full\n"})
	for _, run := range []string{"the run that creates it", "the run after"} {
		result, sink, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, nil)
		if err != nil || result.Outcome != engine.OutcomeSucceeded {
			t.Fatalf("%s: %s, %v", run, outcomes(result), err)
		}
		if said := aboutTheStateSchema(sink); len(said) != 0 {
			t.Errorf("%s speaks of the state schema: %+v", run, said)
		}
	}
}

// The time on the line is what the migration kept the run for, so a wait for
// another run's migration lock is in it.
func TestTheTimeOfAMigrationHoldsTheWaitForItsLock(t *testing.T) {
	t.Parallel()
	f, r := testdb.New(t), testdb.RestoreRecords(t, "0.1.0")
	other, id := session(t, r.OwnDatabase)
	in(t, other, "EXEC sp_getapplock @Resource = N'scoot:migrate', @LockMode = 'Exclusive', @LockOwner = 'Transaction', @LockTimeout = 0")
	type ended struct {
		result engine.RunResult
		sink   *events
		err    error
	}
	done := make(chan ended, 1)
	go func() {
		result, sink, err := runWith(t, env(r.Env()), engine.RunRequest{ProjectDir: r.ProjectDir, Select: []string{"payments"}}, nil)
		done <- ended{result, sink, err}
	}()
	if waitsBehind(f, id) == 0 {
		t.Fatal("the run did not wait for the migration lock")
	}
	const held = 1500 * time.Millisecond
	time.Sleep(held)
	in(t, other, "COMMIT")
	run := <-done
	if run.err != nil {
		t.Fatal(run.err)
	}
	if took := saysItMigrated(t, run.sink, run.result.RunID, 1, state.Version); took < held {
		t.Errorf("the line says %s, and the run waited %s for the lock alone", took, held)
	}
}
