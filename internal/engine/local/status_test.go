package local_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// statusOf reads the status of the project in dir with the fixture's
// variables.
func statusOf(t *testing.T, f *testdb.Fixture, req engine.StatusRequest) (engine.StatusResult, error) {
	t.Helper()
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(f.Env())})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return eng.Status(ctx, req)
}

// shown is a status's entry for a pipeline.
func shown(t *testing.T, result engine.StatusResult, pipeline string) engine.PipelineStatus {
	t.Helper()
	for _, p := range result.Pipelines {
		if p.Pipeline == pipeline {
			return p
		}
	}
	t.Fatalf("the status has no pipeline %s: %+v", pipeline, result.Pipelines)
	return engine.PipelineStatus{}
}

// names is the pipelines a status shows, in its order.
func names(result engine.StatusResult) []string {
	out := []string{}
	for _, p := range result.Pipelines {
		out = append(out, p.Pipeline)
	}
	return out
}

func parsed(t *testing.T, at *string) time.Time {
	t.Helper()
	if at == nil {
		t.Fatal("no time")
	}
	v, err := time.Parse(time.RFC3339, *at)
	if err != nil {
		t.Fatal(err)
	}
	if _, offset := v.Zone(); offset != 0 {
		t.Errorf("%s is not UTC", *at)
	}
	return v
}

func TestStatusShowsEachPipelinesLatestOutcomeErrorAndLastSuccess(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	dir := projectOf(t, f, map[string]string{
		"c_never":  fullPipeline(f, "src", "never"),
		"a_broken": fullPipeline(f, "src", "broken"),
		"b_fine":   fullPipeline(f, "src", "fine"),
	})

	// The first run: both succeed. The second: a_broken's source has gone.
	first, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Select: []string{"a_broken", "b_fine"}}, nil)
	if err != nil || outcomes(first) != "a_broken:succeeded b_fine:succeeded" {
		t.Fatalf("first run: %s, %v", outcomes(first), err)
	}
	f.Exec("DROP TABLE " + f.Table("src"))
	second, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Select: []string{"a_broken"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	failed := failedPipeline(t, second, err, engine.BlockSourceMetadataFailed)

	result, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if !result.StateSchemaExists || result.Run != nil || result.Project != f.Project || result.Environment != "test" {
		t.Errorf("header: %+v", result)
	}
	if got := names(result); len(got) != 3 || got[0] != "a_broken" || got[1] != "b_fine" || got[2] != "c_never" {
		t.Fatalf("pipelines %v, want every pipeline in name order", got)
	}

	broken := shown(t, result, "a_broken")
	if broken.Outcome == nil || *broken.Outcome != engine.OutcomeFailed || broken.RunID == nil || *broken.RunID != second.RunID {
		t.Errorf("a_broken: %+v", broken)
	}
	if broken.Error == nil || broken.Error.Code != engine.BlockSourceMetadataFailed || broken.Error.Message != failed.Error.Message {
		t.Errorf("a_broken's error: %+v, want %+v", broken.Error, failed.Error)
	}
	if broken.Target != f.Table("broken") && broken.Target != testdb.Database()+"."+f.Table("broken") {
		t.Errorf("a_broken's target: %s", broken.Target)
	}
	// Its last success is the first run's.
	if last := parsed(t, broken.LastSuccessAt); last.Before(parsed(t, &first.StartedAt)) || last.After(parsed(t, &first.FinishedAt)) {
		t.Errorf("a_broken last succeeded at %s, want within the first run (%s to %s)", last, first.StartedAt, first.FinishedAt)
	}
	parsed(t, broken.StartedAt)

	fine := shown(t, result, "b_fine")
	if fine.Outcome == nil || *fine.Outcome != engine.OutcomeSucceeded || fine.Error != nil || fine.RunID == nil || *fine.RunID != first.RunID {
		t.Errorf("b_fine: %+v", fine)
	}
	if fine.RowsExtracted == nil || *fine.RowsExtracted != 1 || fine.RowsInserted == nil || *fine.RowsInserted != 1 || fine.DurationMS == nil {
		t.Errorf("b_fine's change summary and duration: %+v", fine)
	}
	if parsed(t, fine.LastSuccessAt).Before(parsed(t, fine.StartedAt)) {
		t.Errorf("b_fine last succeeded at %s, before it started at %s", *fine.LastSuccessAt, *fine.StartedAt)
	}

	never := shown(t, result, "c_never")
	if never.Outcome != nil || never.RunID != nil || never.StartedAt != nil || never.LastSuccessAt != nil || never.Error != nil || never.Target == "" {
		t.Errorf("c_never has never run: %+v", never)
	}

	// --select and --exclude filter what is shown.
	result, err = statusOf(t, f, engine.StatusRequest{ProjectDir: dir, Select: []string{"a_broken", "c_never"}, Exclude: []string{"c_never"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(result); len(got) != 1 || got[0] != "a_broken" {
		t.Errorf("selected a_broken and c_never, excluded c_never: shows %v", got)
	}
}

// pipelineRun writes a pipeline run's row of a recorded run, started an hour
// ago, with no stage finished.
func pipelineRun(f *testdb.Fixture, runID, pipeline, outcome string) {
	f.Exec(fmt.Sprintf(`INSERT INTO _scoot.pipeline_runs (run_id, pipeline, target, strategy, started_at, outcome)
VALUES (N'%s', N'%s', N'db.s.%s', N'full', DATEADD(hour, -1, SYSUTCDATETIME()), N'%s')`, runID, pipeline, pipeline, outcome))
}

func TestStatusShowsARunningRowWhoseRunLockIsFreeAsInterruptedAndWritesNothing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := projectOf(t, f, map[string]string{
		"gone":  fullPipeline(f, "src", "gone"),
		"alive": fullPipeline(f, "src", "alive"),
	})
	ctx := context.Background()
	// A run whose process died, and one whose process still holds its lock.
	dead := recordedRun(t, f, f.Project, "test", "running")
	pipelineRun(f, dead, "gone", "running")
	alive := recordedRun(t, f, f.Project, "test", "running")
	pipelineRun(f, alive, "alive", "running")
	holder, err := f.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if granted, err := holder.Lock(ctx, state.RunLock(alive), 0); err != nil || !granted {
		t.Fatalf("take the live run's lock: %t, %v", granted, err)
	}

	result, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if p := shown(t, result, "gone"); p.Outcome == nil || *p.Outcome != engine.OutcomeInterrupted || p.DurationMS != nil || p.Error != nil {
		t.Errorf("gone: %+v, want interrupted", p)
	}
	if p := shown(t, result, "alive"); p.Outcome == nil || *p.Outcome != engine.OutcomeRunning {
		t.Errorf("alive: %+v, want running", p)
	}
	// Under --run the dead run's header says interrupted too.
	byRun, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: dead})
	if err != nil {
		t.Fatal(err)
	}
	if byRun.Run == nil || byRun.Run.Outcome != engine.OutcomeInterrupted || len(byRun.Pipelines) != 1 || *byRun.Pipelines[0].Outcome != engine.OutcomeInterrupted {
		t.Errorf("status --run of the dead run: %+v", byRun)
	}
	// What its row does hold is shown, and nothing is made up for the rest.
	if got := recordedOf(byRun.Pipelines[0]); got != `full [] discarded null, finished:` {
		t.Errorf("the dead run's pipeline run recorded %s", got)
	}

	// status never writes: both runs are still recorded as running.
	for _, id := range []string{dead, alive} {
		if got := rowsOf(t, f, id); got != "running: running" {
			t.Errorf("run %s is now recorded as %s", id, got)
		}
	}
}

func TestStatusOfOneRunShowsItsPipelinesUnderItsHeader(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	dir := projectOf(t, f, map[string]string{
		"a": fullPipeline(f, "src", "a"),
		"b": fullPipeline(f, "src", "b"),
		"c": fullPipeline(f, "src", "c"),
	})
	run, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Select: []string{"a", "b"}, Exclude: []string{"c"}, RunKey: "2024-03-05"}, nil)
	if err != nil || outcomes(run) != "a:succeeded b:succeeded" {
		t.Fatalf("the run: %s, %v", outcomes(run), err)
	}
	// A later run of a alone makes it a's latest, not the one asked for.
	if later, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Select: []string{"a"}}, nil); err != nil || outcomes(later) != "a:succeeded" {
		t.Fatalf("the later run: %s, %v", outcomes(later), err)
	}

	result, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: run.RunID})
	if err != nil {
		t.Fatal(err)
	}
	h := result.Run
	if h == nil || h.RunID != run.RunID || h.Outcome != engine.OutcomeSucceeded || h.RunKey == nil || *h.RunKey != "2024-03-05" ||
		len(h.Select) != 2 || h.Select[0] != "a" || h.Select[1] != "b" || len(h.Exclude) != 1 || h.Exclude[0] != "c" {
		t.Fatalf("header: %+v", h)
	}
	if h.StartedAt != run.StartedAt || h.FinishedAt == nil || *h.FinishedAt != run.FinishedAt {
		t.Errorf("header times %s to %v, want the run's %s to %s", h.StartedAt, h.FinishedAt, run.StartedAt, run.FinishedAt)
	}
	if got := names(result); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("pipelines %v, want the run's a and b", got)
	}
	for _, p := range result.Pipelines {
		if p.RunID == nil || *p.RunID != run.RunID || p.Outcome == nil || *p.Outcome != engine.OutcomeSucceeded || p.LastSuccessAt != nil || p.RowsInserted == nil {
			t.Errorf("%s: %+v", p.Pipeline, p)
		}
	}
	// --select filters the run's pipelines.
	if result, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: run.RunID, Select: []string{"b"}}); err != nil || len(names(result)) != 1 || names(result)[0] != "b" {
		t.Errorf("status --run --select b: %v, %v", names(result), err)
	}

	// An id no run of this project and environment has is unknown_run.
	_, err = statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: someRunID(t)})
	_ = engineError(t, err, engine.CodeUnknownRun)
	// So is the run's id asked of another environment on the same database.
	projectFile := f.ProjectFile()
	settings := projectFile[strings.Index(projectFile, "  test:\n")+len("  test:\n"):]
	other := writeProject(t, map[string]string{
		"scoot_project.yaml": projectFile + "  other:\n" + settings,
		"sources/src.yaml":   f.SourceFile(),
		"pipelines/a.yaml":   fullPipeline(f, "src", "a"),
	})
	_, err = statusOf(t, f, engine.StatusRequest{ProjectDir: other, Environment: "other", RunID: run.RunID})
	_ = engineError(t, err, engine.CodeUnknownRun)
}

// text is an optional text as a test compares it: null when there is none.
func text(s *string) string {
	if s == nil {
		return "null"
	}
	return *s
}

// recordedOf is what a pipeline run recorded besides its outcome, on one
// line: the strategy and its grouping, whether rows were discarded, and the
// stages that finished.
func recordedOf(p engine.PipelineStatus) string {
	discarded := "null"
	if p.Discarded != nil {
		discarded = fmt.Sprint(*p.Discarded)
	}
	out := fmt.Sprintf("%s %q discarded %s, finished:", text(p.Strategy), p.GroupBy, discarded)
	for _, stage := range []struct {
		name string
		ms   *int64
	}{{"extract", p.ExtractMS}, {"check", p.CheckMS}, {"load", p.LoadMS}, {"apply", p.ApplyMS}} {
		if stage.ms != nil {
			out += " " + stage.name
		}
	}
	return out
}

// status --run shows what the run and each pipeline run recorded, and plain
// status carries the same values of each pipeline's latest pipeline run.
func TestStatusCarriesEveryValueARunRecorded(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	src := f.Table("src")
	f.Exec("CREATE TABLE " + src + " (id int NOT NULL, region nvarchar(8) NULL)")
	f.Exec("INSERT INTO " + src + " VALUES (1, N'north'), (2, N'south')")
	dir := projectOf(t, f, map[string]string{
		"a_full":    fullPipeline(f, "src", "a_full"),
		"b_grouped": groupReplacePipeline(f, "src", "b_grouped", "REGION"),
		"c_narrow":  fullPipeline(f, "src", "c_narrow") + "columns:\n  region: {type: nvarchar(2)}\n",
		"d_history": appendPipeline(f, "src", "d_history") + "protected: true\n",
		"e_never":   fullPipeline(f, "src", "e_never"),
	})
	ran := func(req engine.RunRequest) engine.RunResult {
		t.Helper()
		req.ProjectDir, req.Exclude = dir, []string{"e_never"}
		run, _, err := runWith(t, env(f.Env()), req, nil)
		if err != nil {
			t.Fatal(err)
		}
		return run
	}
	status := func(runID string) engine.StatusResult {
		t.Helper()
		result, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: runID})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	want := func(result engine.StatusResult, want map[string]string) {
		t.Helper()
		for pipeline, values := range want {
			if got := recordedOf(shown(t, result, pipeline)); got != values {
				t.Errorf("%s recorded %s, want %s", pipeline, got, values)
			}
		}
	}

	first := ran(engine.RunRequest{})
	if got := outcomes(first); got != "a_full:succeeded b_grouped:succeeded c_narrow:check_failed d_history:succeeded" {
		t.Fatalf("the first run: %s", got)
	}
	byRun := status(first.RunID)
	invokedBy := mssql.String(one(t, f, "SELECT invoked_by FROM _scoot.runs WHERE run_id = N'"+first.RunID+"'"))
	if run := byRun.Run; run.EngineVersion != engine.Version() || run.FullRefresh || run.InvokedBy != invokedBy || !strings.Contains(invokedBy, "@") {
		t.Errorf("the first run's header: %+v, want engine %s, no full refresh, invoked by %s", run, engine.Version(), invokedBy)
	}
	want(byRun, map[string]string{
		"a_full":    `full [] discarded false, finished: extract check load apply`,
		"b_grouped": `group_replace ["region"] discarded false, finished: extract check load apply`,
		"c_narrow":  `full [] discarded null, finished: extract`,
		"d_history": `append [] discarded false, finished: extract check load apply`,
	})
	for i, p := range byRun.Pipelines {
		if p.DefinitionChange != nil || p.SkipReason != nil {
			t.Errorf("%s: definition change %s, skip reason %s; want neither", p.Pipeline, text(p.DefinitionChange), text(p.SkipReason))
		}
		// The durations are the run's own.
		r := first.Pipelines[i]
		if got, ran := []*int64{p.ExtractMS, p.CheckMS, p.LoadMS, p.ApplyMS}, []*int64{r.ExtractMS, r.CheckMS, r.LoadMS, r.ApplyMS}; !reflect.DeepEqual(got, ran) {
			t.Errorf("%s: the stage times are not those the run returned", p.Pipeline)
		}
	}

	// The source gains a column, and the next run is a full refresh, which
	// skips the protected pipeline.
	f.Exec("ALTER TABLE " + src + " ADD note nvarchar(20) NULL")
	second := ran(engine.RunRequest{FullRefresh: true})
	if got := outcomes(second); got != "a_full:succeeded b_grouped:succeeded c_narrow:check_failed d_history:skipped" {
		t.Fatalf("the second run: %s", got)
	}
	byRun = status(second.RunID)
	if !byRun.Run.FullRefresh {
		t.Error("the second run's header does not say it was a full refresh")
	}
	latest := status("")
	for _, result := range []engine.StatusResult{byRun, latest} {
		want(result, map[string]string{
			"a_full":    `full [] discarded true, finished: extract check load apply`,
			"b_grouped": `group_replace ["region"] discarded true, finished: extract check load apply`,
			"c_narrow":  `full [] discarded null, finished: extract`,
			"d_history": `append [] discarded null, finished:`,
		})
		if got := text(shown(t, result, "b_grouped").DefinitionChange); got != "added column note nvarchar(20)" {
			t.Errorf("b_grouped's definition change: %s", got)
		}
		if got := text(shown(t, result, "d_history").SkipReason); got != second.Pipelines[3].Skip.Message {
			t.Errorf("d_history's skip reason: %s, want %s", got, second.Pipelines[3].Skip.Message)
		}
	}

	// A pipeline that has never run recorded nothing, and its list is empty
	// and not null.
	want(latest, map[string]string{"e_never": `null [] discarded null, finished:`})
	doc, err := json.Marshal(latest)
	if err != nil {
		t.Fatal(err)
	}
	for _, list := range []string{"group_by", "not_recorded"} {
		if strings.Contains(string(doc), `"`+list+`":null`) || !strings.Contains(string(doc), `"`+list+`":[]`) {
			t.Errorf("a %s is null: %s", list, doc)
		}
	}
	// It still says when each pipeline last succeeded.
	if last := parsed(t, shown(t, latest, "d_history").LastSuccessAt); last.After(parsed(t, &first.FinishedAt)) {
		t.Errorf("d_history last succeeded at %s, after the first run", last)
	}
}

func TestStatusListsEveryPipelineAsNeverRunWithNoStateSchema(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	srv, dir := ownDatabase(t, f, map[string]string{
		"one": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.one\nstrategy: full\n",
		"two": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.two\nstrategy: full\n",
	})

	result, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if result.StateSchemaExists || result.Run != nil || len(result.Pipelines) != 2 {
		t.Fatalf("%+v", result)
	}
	for _, p := range result.Pipelines {
		if p.Outcome != nil || p.RunID != nil || p.Target != srv.Database()+".dbo."+p.Pipeline {
			t.Errorf("%s: %+v, want never run", p.Pipeline, p)
		}
	}

	_, err = statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: someRunID(t)})
	if engErr := engineError(t, err, engine.CodeUnknownRun); !strings.Contains(engErr.Message, "no state schema") {
		t.Errorf("the message does not say there is no state schema: %s", engErr.Message)
	}
	if !mssql.Null(value(t, srv, "SELECT SCHEMA_ID(N'_scoot')")) {
		t.Error("status created the state schema")
	}
}

func TestStatusRefusesANewerOrOlderStateSchemaAsPlanDoes(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	pipelines := map[string]string{"one": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.one\nstrategy: full\n"}
	newer, newerDir := ownDatabase(t, f, pipelines)
	migrated(t, newer, 999)
	older, olderDir := ownDatabase(t, f, pipelines)
	migrated(t, older, 0)

	_, err := statusOf(t, f, engine.StatusRequest{ProjectDir: newerDir})
	if engErr := engineError(t, err, engine.CodeStateSchemaNewer); !strings.Contains(engErr.Message, "999") {
		t.Errorf("the message does not name the schema's version: %s", engErr.Message)
	}
	_, err = statusOf(t, f, engine.StatusRequest{ProjectDir: olderDir})
	if engErr := engineError(t, err, engine.CodeStateSchemaOlder); !strings.Contains(engErr.Message, "next run") {
		t.Errorf("the message does not say the next run migrates it: %s", engErr.Message)
	}
	if got := mssql.Int(value(t, older, "SELECT version FROM _scoot.schema_version")); got != 0 {
		t.Errorf("status migrated the state schema to version %d", got)
	}
}

// Status reads the state schema and nothing else: it needs the
// environment's variables, and no variable of a source.
func TestStatusNeedsNoSourceVariables(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml": f.ProjectFile(),
		"sources/erp.yaml":   "type: sqlserver\nhost: {env: ERP_HOST}\nport: {env: ERP_PORT}\ndatabase: erp\nuser: reader\npassword: {env: ERP_PASSWORD}\n",
		"sources/ora.yaml":   "type: oracle\nhost: {env: ORA_HOST}\nservice_name: FIN\nuser: reader\npassword: {env: ORA_PASSWORD}\n",
		"pipelines/a.yaml":   "source: erp\ntable: dbo.a\ntarget: " + f.Table("a") + "\nstrategy: full\n",
		"pipelines/b.yaml":   "source: ora\ntable: FIN.B\ntarget: " + f.Table("b") + "\nstrategy: full\n",
	})
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(f.Env())})

	result, err := eng.Status(context.Background(), engine.StatusRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(result); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("status shows %v, want a and b, neither run", got)
	}
	// Plan reads the sources, so it does need what status does not.
	_, err = eng.Plan(context.Background(), engine.PlanRequest{ProjectDir: dir})
	_ = engineError(t, err, engine.CodeMissingEnvVar)
}

// Cancelling plan, status or doctor returns the context's error, whatever
// the cancelled connection said: here the environment's host accepts the
// connection and never answers, and the operation is cancelled as it does.
func TestACancelledPlanStatusOrDoctorReturnsTheContextsError(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml": f.ProjectFile(),
		"sources/erp.yaml":   f.SourceFile(),
		"pipelines/a.yaml":   "source: erp\ntable: dbo.a\ntarget: " + f.Table("a") + "\nstrategy: full\n",
	})
	operations := map[string]func(context.Context, engine.Engine) error{
		"plan": func(ctx context.Context, eng engine.Engine) error {
			_, err := eng.Plan(ctx, engine.PlanRequest{ProjectDir: dir})
			return err
		},
		"status": func(ctx context.Context, eng engine.Engine) error {
			_, err := eng.Status(ctx, engine.StatusRequest{ProjectDir: dir})
			return err
		},
		"doctor": func(ctx context.Context, eng engine.Engine) error {
			_, err := eng.Doctor(ctx, engine.DoctorRequest{ProjectDir: dir})
			return err
		},
	}
	for name, operation := range operations {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			silent, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer silent.Close()
			go func() {
				for {
					conn, err := silent.Accept()
					if err != nil {
						return
					}
					defer conn.Close()
					cancel()
				}
			}()
			vars := f.Env()
			vars[testdb.EnvMSSQLHost] = "127.0.0.1"
			vars[testdb.EnvMSSQLPort] = strconv.Itoa(silent.Addr().(*net.TCPAddr).Port)
			var eng engine.Engine = local.New(engine.Options{LookupEnv: env(vars)})
			if err := operation(ctx, eng); !errors.Is(err, context.Canceled) {
				t.Errorf("%s returned %v, want the context's error", name, err)
			}
		})
	}
}
