package local_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// listed is the run ids of a status's list of runs, in its order.
func listed(result engine.StatusResult) []string {
	out := []string{}
	for _, r := range result.Runs {
		out = append(out, r.RunID)
	}
	return out
}

// startedAt sets when a recorded run started, in minutes before now.
func startedAt(f *testdb.Fixture, runID string, minutesAgo int) {
	f.Exec(fmt.Sprintf("UPDATE _scoot.runs SET started_at = DATEADD(minute, -%d, SYSUTCDATETIME()) WHERE run_id = N'%s'", minutesAgo, runID))
}

func TestStatusRunsListsARunWithItsOutcomeKeyStartAndDuration(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	dir := projectOf(t, f, map[string]string{"a": fullPipeline(f, "src", "a"), "b": fullPipeline(f, "missing", "b")})
	keyed, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Select: []string{"a"}, RunKey: "nightly 2024-03-05"}, nil)
	if err != nil || outcomes(keyed) != "a:succeeded" {
		t.Fatalf("the first run: %s, %v", outcomes(keyed), err)
	}
	failed, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Select: []string{"b"}}, nil)
	if err != nil || failed.Outcome != engine.OutcomeFailed {
		t.Fatalf("the second run: %s, %v", outcomes(failed), err)
	}

	result, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, Runs: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := listed(result); !slices.Equal(got, []string{failed.RunID, keyed.RunID}) {
		t.Fatalf("runs %v, want the later %s, then %s", got, failed.RunID, keyed.RunID)
	}
	for i, want := range []engine.RunResult{failed, keyed} {
		got := result.Runs[i]
		took := parsed(t, &want.FinishedAt).Sub(parsed(t, &want.StartedAt)).Milliseconds()
		if got.Outcome != want.Outcome || got.StartedAt != want.StartedAt || got.DurationMS == nil || *got.DurationMS != took {
			t.Errorf("run %+v, want the run's %s, %s and %d ms", got, want.Outcome, want.StartedAt, took)
		}
	}
	if result.Runs[0].RunKey != nil || result.Runs[1].RunKey == nil || *result.Runs[1].RunKey != "nightly 2024-03-05" {
		t.Errorf("run keys %v and %v, want none and the one given", result.Runs[0].RunKey, result.Runs[1].RunKey)
	}
	if !result.StateSchemaExists || result.Project != f.Project || result.Environment != "test" || result.Run != nil {
		t.Errorf("header: %+v", result)
	}
	if result.Pipelines == nil || len(result.Pipelines) != 0 {
		t.Errorf("pipelines %#v, want an empty list: this view shows none", result.Pipelines)
	}

	// Not asked for, the list is empty and not null.
	plain, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir})
	if err != nil || plain.Runs == nil || len(plain.Runs) != 0 {
		t.Errorf("plain status: runs %#v, %v; want an empty list", plain.Runs, err)
	}
	byRun, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: keyed.RunID})
	if err != nil || byRun.Runs == nil || len(byRun.Runs) != 0 {
		t.Errorf("status --run: runs %#v, %v; want an empty list", byRun.Runs, err)
	}
}

func TestStatusRunsListsTheNewestUpToTheLimitOfThisProjectAndEnvironment(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := projectOf(t, f, map[string]string{"a": fullPipeline(f, "src", "a")})
	// Recorded oldest first and out of the order of their random ids, so
	// only the start can order them.
	var newestFirst []string
	for i := range 22 {
		id := recordedRun(t, f, f.Project, "test", "succeeded")
		startedAt(f, id, 100-i)
		newestFirst = slices.Insert(newestFirst, 0, id)
	}
	// Newer runs of another environment and of another project, in the same
	// state schema.
	startedAt(f, recordedRun(t, f, f.Project, "other", "succeeded"), 1)
	elsewhere := testdb.New(t)
	startedAt(f, recordedRun(t, elsewhere, elsewhere.Project, "test", "succeeded"), 1)

	for _, c := range []struct{ limit, want int }{{0, 20}, {1, 1}, {21, 21}, {500, 22}} {
		result, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, Runs: true, Limit: c.limit})
		if err != nil {
			t.Fatal(err)
		}
		if got := listed(result); !slices.Equal(got, newestFirst[:c.want]) {
			t.Errorf("limit %d: %d runs %v, want the newest %d of %v", c.limit, len(got), got, c.want, newestFirst)
		}
	}
}

func TestStatusRunsShowsADeadRunAsInterruptedALiveOneAsRunningAndWritesNothing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := projectOf(t, f, map[string]string{"a": fullPipeline(f, "src", "a")})
	ctx := context.Background()
	// A run whose process died, and one whose process still holds its lock.
	dead := recordedRun(t, f, f.Project, "test", "running", "running")
	startedAt(f, dead, 2)
	alive := recordedRun(t, f, f.Project, "test", "running", "running")
	startedAt(f, alive, 1)
	holder, err := f.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if granted, err := holder.Lock(ctx, state.RunLock(alive), 0); err != nil || !granted {
		t.Fatalf("take the live run's lock: %t, %v", granted, err)
	}

	result, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, Runs: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := listed(result); !slices.Equal(got, []string{alive, dead}) {
		t.Fatalf("runs %v, want %s and %s", got, alive, dead)
	}
	if r := result.Runs[0]; r.Outcome != engine.OutcomeRunning || r.DurationMS != nil {
		t.Errorf("the live run: %+v, want running with no duration", r)
	}
	if r := result.Runs[1]; r.Outcome != engine.OutcomeInterrupted || r.DurationMS != nil {
		t.Errorf("the dead run: %+v, want interrupted with no duration", r)
	}
	for _, id := range []string{dead, alive} {
		if got := rowsOf(t, f, id); got != "running: running" {
			t.Errorf("run %s is now recorded as %s", id, got)
		}
	}
}

func TestStatusRunsIsAnEmptyListWithNoRunsOrNoStateSchema(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	pipelines := map[string]string{"one": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.one\nstrategy: full\n"}
	missing, missingDir := ownDatabase(t, f, pipelines)
	empty, emptyDir := ownDatabase(t, f, pipelines)
	migrated(t, empty, int(state.Version))

	for dir, exists := range map[string]bool{missingDir: false, emptyDir: true} {
		result, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, Runs: true})
		if err != nil {
			t.Fatal(err)
		}
		if result.StateSchemaExists != exists || result.Runs == nil || len(result.Runs) != 0 {
			t.Errorf("state schema %t: %+v, want an empty list of runs", exists, result)
		}
	}
	if !mssql.Null(value(t, missing, "SELECT SCHEMA_ID(N'_scoot')")) {
		t.Error("status --runs created the state schema")
	}

	migrated(t, empty, 999)
	_, err := statusOf(t, f, engine.StatusRequest{ProjectDir: emptyDir, Runs: true})
	if engErr := engineError(t, err, engine.CodeStateSchemaNewer); !strings.Contains(engErr.Message, "999") {
		t.Errorf("the message does not name the schema's version: %s", engErr.Message)
	}
}
