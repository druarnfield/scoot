package local_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// historyOf is the history a status --history of the pipeline gives.
func historyOf(t *testing.T, f *testdb.Fixture, dir, pipeline string, limit int) engine.PipelineHistory {
	t.Helper()
	result, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, History: pipeline, Limit: limit})
	if err != nil {
		t.Fatal(err)
	}
	if result.History == nil {
		t.Fatalf("no history of %s: %+v", pipeline, result)
	}
	return *result.History
}

// inHistory is the run ids of a history's pipeline runs, in its order.
func inHistory(h engine.PipelineHistory) []string {
	out := []string{}
	for _, p := range h.PipelineRuns {
		out = append(out, text(p.RunID))
	}
	return out
}

// pastRun records a run of the pipeline p0 alone, which started the given
// minutes ago and was made from the declaration with the given fingerprint;
// an empty one is what an engine too old to record it left.
func pastRun(t *testing.T, f *testdb.Fixture, environment, outcome string, minutesAgo int, fingerprint string) string {
	t.Helper()
	run := "succeeded"
	if outcome == "running" {
		run = outcome
	}
	id := recordedRun(t, f, f.Project, environment, run, outcome)
	startedAt(f, id, minutesAgo)
	recorded := "NULL"
	if fingerprint != "" {
		recorded = "N'" + strings.Repeat(fingerprint, 64) + "'"
	}
	f.Exec(fmt.Sprintf("UPDATE _scoot.pipeline_runs SET started_at = DATEADD(minute, -%d, SYSUTCDATETIME()), declaration_fingerprint = %s WHERE run_id = N'%s'", minutesAgo, recorded, id))
	return id
}

// showsWhatStatusOfItsRunDoes checks each pipeline run of a history against
// status --run of its run.
func showsWhatStatusOfItsRunDoes(t *testing.T, f *testdb.Fixture, dir string, h engine.PipelineHistory) {
	t.Helper()
	for _, p := range h.PipelineRuns {
		byRun, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: *p.RunID})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := asJSON(t, p), asJSON(t, shown(t, byRun, h.Pipeline)); got != want {
			t.Errorf("the history shows %s, and status --run %s", got, want)
		}
	}
}

func TestStatusHistoryShowsEachPipelineRunAsStatusOfItsRunDoes(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	dir := projectOf(t, f, map[string]string{"a": fullPipeline(f, "src", "a"), "b": fullPipeline(f, "src", "b")})
	var runs []engine.RunResult
	ran := func(want string) {
		t.Helper()
		run, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, nil)
		if err != nil || outcomes(run) != want {
			t.Fatalf("the run: %s, %v; want %s", outcomes(run), err, want)
		}
		runs = append(runs, run)
	}
	ran("a:succeeded b:succeeded")
	ran("a:succeeded b:succeeded")
	// The declaration of a now names a table that does not exist.
	if err := os.WriteFile(filepath.Join(dir, "pipelines", "a.yaml"), []byte(fullPipeline(f, "missing", "a")), 0o600); err != nil {
		t.Fatal(err)
	}
	ran("a:source_metadata_failed b:succeeded")

	result, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, History: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.StateSchemaExists || result.Project != f.Project || result.Environment != "test" || result.Run != nil {
		t.Errorf("header: %+v", result)
	}
	if result.Pipelines == nil || len(result.Pipelines) != 0 || result.Runs == nil || len(result.Runs) != 0 {
		t.Errorf("pipelines %#v and runs %#v, want empty lists: this view shows neither", result.Pipelines, result.Runs)
	}
	h := *result.History
	if got := inHistory(h); !slices.Equal(got, []string{runs[2].RunID, runs[1].RunID, runs[0].RunID}) {
		t.Fatalf("pipeline runs %v, want the three runs' newest first", got)
	}
	if h.Pipeline != "a" || !strings.HasSuffix(h.Target, f.Table("a")) || !h.InProject {
		t.Errorf("history: %+v", h)
	}
	showsWhatStatusOfItsRunDoes(t, f, dir, h)
	if s := h.Failure; s == nil || s.LastSuccess == nil || s.LastSuccess.RunID != runs[1].RunID || s.FirstFailure.RunID != runs[2].RunID ||
		s.DeclarationChanged == nil || !*s.DeclarationChanged || s.NotRecorded == nil || len(s.NotRecorded) != 0 {
		t.Errorf("failure %s, want the last run's declaration changed", asJSON(t, s))
	}

	// b has not failed, and no other view has a history.
	if h := historyOf(t, f, dir, "b", 0); h.Failure != nil || len(h.PipelineRuns) != 3 {
		t.Errorf("the history of b: %+v, want three pipeline runs and no failure", h)
	}
	for _, req := range []engine.StatusRequest{{}, {Runs: true}, {RunID: runs[0].RunID}} {
		req.ProjectDir = dir
		if other, err := statusOf(t, f, req); err != nil || other.History != nil {
			t.Errorf("%+v: history %+v, %v; want none", req, other.History, err)
		}
	}
}

// asJSON is a value as the JSON document has it.
func asJSON(t *testing.T, v any) string {
	t.Helper()
	doc, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(doc)
}

func TestStatusHistoryIsTheNewestUpToTheLimitOfThisProjectAndEnvironment(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := projectOf(t, f, map[string]string{"p0": fullPipeline(f, "src", "a")})
	// Recorded oldest first and out of the order of their random ids, so
	// only the start can order them.
	var newestFirst []string
	for i := range 22 {
		newestFirst = slices.Insert(newestFirst, 0, pastRun(t, f, "test", "succeeded", 100-i, "a"))
	}
	// Newer failures in another environment, in another project and of
	// another pipeline, in the same state schema.
	pastRun(t, f, "other", "failed", 1, "a")
	elsewhere := testdb.New(t)
	pastRun(t, elsewhere, "test", "failed", 1, "a")
	f.Exec("UPDATE _scoot.pipeline_runs SET pipeline = N'p1' WHERE run_id = N'" + pastRun(t, f, "test", "failed", 1, "a") + "'")

	for _, c := range []struct{ limit, want int }{{0, 20}, {1, 1}, {21, 21}, {500, 22}} {
		h := historyOf(t, f, dir, "p0", c.limit)
		if got := inHistory(h); !slices.Equal(got, newestFirst[:c.want]) {
			t.Errorf("limit %d: %d pipeline runs %v, want the newest %d of %v", c.limit, len(got), got, c.want, newestFirst)
		}
		if h.Failure != nil {
			t.Errorf("limit %d: %s, want no failure: none is this pipeline's here", c.limit, asJSON(t, h.Failure))
		}
	}
}

// Whatever the limit hides, a history says whether the declaration changed
// between the last success and the first failure after it.
func TestStatusHistorySaysWhetherTheDeclarationChangedBeforeItBeganToFail(t *testing.T) {
	t.Parallel()
	// A pipeline run is its outcome and its declaration's fingerprint, one
	// letter for each; a run without one is an older engine's.
	for _, c := range []struct {
		name string
		// runs are oldest first.
		runs string
		// success and failure are places in runs, from 0; -1 is none.
		success, failure int
		// declaration is what the history says of it.
		declaration string
	}{
		{"changed", "succeeded:a failed:b", 0, 1, "changed"},
		{"unchanged", "succeeded:a failed:a", 0, 1, "unchanged"},
		{"changed only after the first failure", "succeeded:a failed:a failed:b", 0, 1, "unchanged"},
		{"changed and put back since", "succeeded:a failed:b failed:a", 0, 1, "changed"},
		{"an earlier failure that was put right", "succeeded:a failed:b succeeded:b failed:b", 2, 3, "unchanged"},
		{"neither an interrupted nor a skipped one is the failure", "succeeded:a interrupted:b skipped:b failed:a", 0, 3, "unchanged"},
		{"not over yet", "succeeded:a failed:b interrupted:b", 0, 1, "changed"},
		{"an older engine made the success", "succeeded: failed:b", 0, 1, "not recorded"},
		{"an older engine made the failure", "succeeded:a failed:", 0, 1, "not recorded"},
		{"an older engine made both", "succeeded: failed: failed:b", 0, 1, "not recorded"},
		{"never succeeded", "interrupted:a failed:a failed:b", -1, 1, "no last success"},
		{"put right", "succeeded:a failed:b succeeded:b", -1, -1, ""},
		{"interrupted only", "succeeded:a interrupted:b", -1, -1, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			dir := projectOf(t, f, map[string]string{"p0": fullPipeline(f, "src", "a")})
			var ids []string
			for i, run := range strings.Fields(c.runs) {
				outcome, fingerprint, _ := strings.Cut(run, ":")
				ids = append(ids, pastRun(t, f, "test", outcome, 100-i, fingerprint))
			}
			for _, limit := range []int{1, 20} {
				h := historyOf(t, f, dir, "p0", limit)
				if want := min(limit, len(ids)); len(h.PipelineRuns) != want || h.PipelineRuns[0].LastSuccessAt != nil {
					t.Errorf("limit %d: %d pipeline runs, want %d", limit, len(h.PipelineRuns), want)
				}
				if c.failure < 0 {
					if h.Failure != nil {
						t.Errorf("limit %d: %s, want no failure", limit, asJSON(t, h.Failure))
					}
					continue
				}
				if h.Failure == nil || h.Failure.FirstFailure.RunID != ids[c.failure] {
					t.Fatalf("limit %d: %s, want the first failure to be %s", limit, asJSON(t, h.Failure), ids[c.failure])
				}
				success, wantSuccess := "", ""
				if h.Failure.LastSuccess != nil {
					success = h.Failure.LastSuccess.RunID
				}
				if c.success >= 0 {
					wantSuccess = ids[c.success]
				}
				if success != wantSuccess {
					t.Errorf("limit %d: the last success is %q, want %q", limit, success, wantSuccess)
				}
				want := map[string]string{
					"changed":         `"declaration_changed":true,"not_recorded":[]}`,
					"unchanged":       `"declaration_changed":false,"not_recorded":[]}`,
					"not recorded":    `"declaration_changed":null,"not_recorded":["declaration_changed"]}`,
					"no last success": `"declaration_changed":null,"not_recorded":[]}`,
				}[c.declaration]
				if got := asJSON(t, h.Failure); !strings.HasSuffix(got, want) {
					t.Errorf("limit %d: %s, want %s", limit, got, want)
				}
			}
		})
	}
}

func TestStatusHistoryShowsADeadRunsPipelineRunAsInterruptedAndWritesNothing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := projectOf(t, f, map[string]string{"p0": fullPipeline(f, "src", "a")})
	ctx := context.Background()
	// A run whose process died, and one whose process still holds its lock.
	dead, alive := pastRun(t, f, "test", "running", 2, "a"), pastRun(t, f, "test", "running", 1, "a")
	holder, err := f.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if granted, err := holder.Lock(ctx, state.RunLock(alive), 0); err != nil || !granted {
		t.Fatalf("take the live run's lock: %t, %v", granted, err)
	}

	h := historyOf(t, f, dir, "p0", 0)
	if got := inHistory(h); !slices.Equal(got, []string{alive, dead}) {
		t.Fatalf("pipeline runs %v, want %s and %s", got, alive, dead)
	}
	for i, want := range []engine.Outcome{engine.OutcomeRunning, engine.OutcomeInterrupted} {
		if p := h.PipelineRuns[i]; *p.Outcome != want || p.DurationMS != nil {
			t.Errorf("pipeline run %d: %s, want %s with no duration", i, asJSON(t, p), want)
		}
	}
	for _, id := range []string{dead, alive} {
		if got := rowsOf(t, f, id); got != "running: running" {
			t.Errorf("run %s is now recorded as %s", id, got)
		}
	}
}

func TestStatusHistoryShowsAPipelineDeletedFromTheProjectFromItsRecords(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	id := pastRun(t, f, "test", "failed", 1, "a")
	for name, dir := range map[string]string{
		"with another left": projectOf(t, f, map[string]string{"other": fullPipeline(f, "src", "a")}),
		"with none left":    projectOf(t, f, nil),
	} {
		h := historyOf(t, f, dir, "p0", 0)
		if h.InProject || h.Target != "db.s.t0" || !slices.Equal(inHistory(h), []string{id}) || h.Failure == nil {
			t.Errorf("%s: %s, want its one failed pipeline run and that it is not in the project", name, asJSON(t, h))
		}
	}

	// A name with neither a file nor records here is an error that says so.
	// SQL Server would take the last two for p0.
	dir := projectOf(t, f, map[string]string{"other": fullPipeline(f, "src", "a")})
	pastRun(t, f, "elsewhere", "succeeded", 1, "a")
	f.Exec("UPDATE pr SET pipeline = N'gone' FROM _scoot.pipeline_runs pr JOIN _scoot.runs r ON r.run_id = pr.run_id WHERE r.environment = N'elsewhere' AND r.project = N'" + f.Project + "'")
	for _, name := range []string{"gone", "tag:sales", "P0", "p0 "} {
		_, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, History: name})
		engErr := engineError(t, err, engine.CodeUnknownPipeline)
		for _, says := range []string{fmt.Sprintf("%q", name), "has no file", "no record"} {
			if !strings.Contains(engErr.Message, says) {
				t.Errorf("the message does not say %s: %s", says, engErr.Message)
			}
		}
	}
}

func TestStatusHistoryOfAPipelineThatHasNeverRunIsEmpty(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	pipelines := map[string]string{"one": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.one\nstrategy: full\n"}
	missing, missingDir := ownDatabase(t, f, pipelines)
	empty, emptyDir := ownDatabase(t, f, pipelines)
	migrated(t, empty, int(state.Version))

	for srv, dir := range map[*testdb.OwnDatabase]string{missing: missingDir, empty: emptyDir} {
		h := historyOf(t, f, dir, "one", 0)
		if want := `{"pipeline":"one","target":"` + srv.Database() + `.dbo.one","in_project":true,"failure":null,"definition_history":[],"load_state":null,"loaded_files":null,"pipeline_runs":[]}`; asJSON(t, h) != want {
			t.Errorf("the history is %s, want %s", asJSON(t, h), want)
		}
	}
	_, err := statusOf(t, f, engine.StatusRequest{ProjectDir: missingDir, History: "gone"})
	if engErr := engineError(t, err, engine.CodeUnknownPipeline); !strings.Contains(engErr.Message, "no state schema") {
		t.Errorf("the message does not say there is no state schema: %s", engErr.Message)
	}
	if !mssql.Null(value(t, missing, "SELECT SCHEMA_ID(N'_scoot')")) {
		t.Error("status --history created the state schema")
	}
}
