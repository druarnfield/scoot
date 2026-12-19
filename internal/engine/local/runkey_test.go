package local_test

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// keyed runs the project in dir under a run key; an empty key is none.
func keyed(t *testing.T, f *testdb.Fixture, dir, key string, more ...func(*engine.RunRequest)) (engine.RunResult, *events, error) {
	t.Helper()
	req := engine.RunRequest{ProjectDir: dir, RunKey: key}
	for _, change := range more {
		change(&req)
	}
	return runWith(t, env(f.Env()), req, nil)
}

// threeAppends is a project of the append pipelines a, b and c, each reading
// a two-row table of its own. The table b reads does not exist yet.
func threeAppends(t *testing.T, f *testdb.Fixture) string {
	t.Helper()
	for _, name := range []string{"a", "c"} {
		f.Exec("CREATE TABLE " + f.Table("src_"+name) + " (id int NOT NULL)")
		f.Exec("INSERT INTO " + f.Table("src_"+name) + " VALUES (1), (2)")
	}
	return projectOf(t, f, map[string]string{
		"a": appendPipeline(f, "src_a", "a"), "b": appendPipeline(f, "src_b", "b"), "c": appendPipeline(f, "src_c", "c"),
	})
}

func rowsIn(t *testing.T, f *testdb.Fixture, table string) int64 {
	t.Helper()
	return mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table(table)))
}

// The retry an Airflow task makes: one of three append pipelines fails, the
// same command runs again under the same run key, and every row is loaded
// exactly once.
func TestARetryUnderTheSameRunKeyLoadsEveryRowExactlyOnce(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := threeAppends(t, f)
	const key = "scheduled__2026-12-18T02:00:00+00:00"

	first, _, err := keyed(t, f, dir, key)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := outcomes(first), "a:succeeded b:source_metadata_failed c:succeeded"; got != want {
		t.Fatalf("the first attempt: %s, want %s", got, want)
	}
	if first.RunKey == nil || *first.RunKey != key {
		t.Errorf("the result's run_key = %v", first.RunKey)
	}
	if got := mssql.String(one(t, f, "SELECT run_key FROM _scoot.runs WHERE run_id = N'"+first.RunID+"'")); got != key {
		t.Errorf("runs.run_key = %q, want %q", got, key)
	}

	// What failed is put right, and the task is retried.
	f.Exec("CREATE TABLE " + f.Table("src_b") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src_b") + " VALUES (1), (2)")
	retry, sink, err := keyed(t, f, dir, key)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := outcomes(retry), "a:skipped b:succeeded c:skipped"; got != want {
		t.Fatalf("the retry: %s, want %s", got, want)
	}
	if retry.Outcome != engine.OutcomeSucceeded || retry.Counts != (engine.RunCounts{Succeeded: 1, Skipped: 2}) {
		t.Errorf("the retry: outcome %s, counts %+v", retry.Outcome, retry.Counts)
	}
	for _, table := range []string{"a", "b", "c"} {
		if n := rowsIn(t, f, table); n != 2 {
			t.Errorf("%s holds %d rows, want the 2 of its source loaded once", table, n)
		}
	}

	// Each skip says which earlier run succeeded and when, in the result,
	// in the pipeline run's row and in the pipeline's outcome line.
	when := regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ`)
	for _, i := range []int{0, 2} {
		p := retry.Pipelines[i]
		if p.Skip == nil || p.Skip.Code != engine.SkipRunKey || p.Error != nil || p.RowsInserted != nil || p.ExtractMS != nil {
			t.Fatalf("%s: %+v, want it skipped with the code run_key and nothing else", p.Pipeline, p)
		}
		if !strings.Contains(p.Skip.Message, first.RunID) || !when.MatchString(p.Skip.Message) {
			t.Errorf("%s: the reason %q does not name the earlier run %s and when it succeeded", p.Pipeline, p.Skip.Message, first.RunID)
		}
		rows := f.Query("SELECT outcome, skip_reason, started_at, finished_at, target, strategy FROM _scoot.pipeline_runs WHERE run_id = N'" +
			retry.RunID + "' AND pipeline = N'" + p.Pipeline + "'")
		if len(rows) != 1 {
			t.Fatalf("%d pipeline_runs rows for the skipped %s", len(rows), p.Pipeline)
		}
		r := rows[0]
		if mssql.String(r[0]) != "skipped" || mssql.String(r[1]) != p.Skip.Message || mssql.Null(r[2]) || mssql.Null(r[3]) ||
			mssql.String(r[4]) != p.Target || mssql.String(r[5]) != "append" {
			t.Errorf("the row of the skipped %s: %v", p.Pipeline, r)
		}
		// The time in the reason is when the earlier pipeline run finished.
		finished := mssql.Time(one(t, f, "SELECT finished_at FROM _scoot.pipeline_runs WHERE run_id = N'"+first.RunID+"' AND pipeline = N'"+p.Pipeline+"'"))
		if want := finished.UTC().Format("2006-01-02T15:04:05Z"); !strings.Contains(p.Skip.Message, want) {
			t.Errorf("%s: the reason %q does not say %s", p.Pipeline, p.Skip.Message, want)
		}
		var line *engine.Event
		for j, ev := range sink.list {
			if is(ev, engine.EventPipelineFinished, p.Pipeline) {
				line = &sink.list[j]
			}
			if is(ev, engine.EventStageFinished, p.Pipeline) {
				t.Errorf("the skipped %s ran a stage: %+v", p.Pipeline, ev)
			}
		}
		if line == nil || line.Level != engine.LevelInfo || line.Outcome == nil || *line.Outcome != engine.OutcomeSkipped ||
			!strings.HasPrefix(line.Message, "skipped") || !strings.Contains(line.Message, p.Skip.Message) {
			t.Errorf("the outcome line of the skipped %s: %+v", p.Pipeline, line)
		}
	}
	if got := mssql.String(one(t, f, "SELECT outcome FROM _scoot.runs WHERE run_id = N'"+retry.RunID+"'")); got != "succeeded" {
		t.Errorf("the retry is recorded as %s", got)
	}
	last := sink.list[len(sink.list)-1]
	if last.Event != engine.EventRunFinished || !strings.HasSuffix(last.Message, ": 1 succeeded, 2 skipped") {
		t.Errorf("the closing line: %q", last.Message)
	}

	// A third attempt has nothing left to do, and that is a success.
	third, _, err := keyed(t, f, dir, key)
	if err != nil {
		t.Fatal(err)
	}
	if third.Outcome != engine.OutcomeSucceeded || third.Counts != (engine.RunCounts{Skipped: 3}) {
		t.Errorf("a run with every pipeline skipped: outcome %s, counts %+v", third.Outcome, third.Counts)
	}
	// The earlier run a skip names is the one that succeeded, not a run
	// that skipped.
	if msg := third.Pipelines[0].Skip.Message; !strings.Contains(msg, first.RunID) {
		t.Errorf("a's reason on the third attempt: %q, want the first run", msg)
	}
	if msg := third.Pipelines[1].Skip.Message; !strings.Contains(msg, retry.RunID) {
		t.Errorf("b's reason on the third attempt: %q, want the retry", msg)
	}
	if n := rowsIn(t, f, "a") + rowsIn(t, f, "b") + rowsIn(t, f, "c"); n != 6 {
		t.Errorf("%d rows after the third attempt, want 6", n)
	}
}

// Without a run key every selected pipeline runs every time.
func TestWithoutARunKeyEveryPipelineRunsEveryTime(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1), (2)")
	dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})

	// A success under a key does not stop a run with no key, or with
	// another.
	for i, key := range []string{"monday", "", "", "tuesday"} {
		result, _, err := keyed(t, f, dir, key)
		succeeded(t, result, err)
		if n := rowsIn(t, f, "dst"); n != int64(2*(i+1)) {
			t.Fatalf("after run %d (key %q) the target holds %d rows", i+1, key, n)
		}
	}
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM _scoot.runs WHERE project = N'"+f.Project+"' AND run_key IS NULL")); n != 2 {
		t.Errorf("%d runs recorded with no run key, want 2", n)
	}
}

// The match is on project, environment, run key and pipeline name only: the
// key is compared exactly, and flags and selectors are ignored.
func TestARunKeyIsComparedExactlyAndFlagsAndSelectorsAreIgnored(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1)")
	dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst"), "other": appendPipeline(f, "src", "other")})

	long := strings.Repeat("k", 199) + "é"
	result, _, err := keyed(t, f, dir, long, func(r *engine.RunRequest) { r.Select = []string{"dst"} })
	succeeded(t, result, err)
	if got := mssql.String(one(t, f, "SELECT run_key FROM _scoot.runs WHERE run_id = N'"+result.RunID+"'")); got != long {
		t.Errorf("a 200-character key was recorded as %q", got)
	}

	// Keys the database's collation would call equal are different keys.
	for _, near := range []string{strings.ToUpper(long), strings.Repeat("k", 199) + "e", strings.Repeat("k", 199)} {
		again, _, err := keyed(t, f, dir, near, func(r *engine.RunRequest) { r.Select = []string{"dst"} })
		succeeded(t, again, err)
	}
	result, _, err = keyed(t, f, dir, "Nightly ", func(r *engine.RunRequest) { r.Select = []string{"dst"} })
	succeeded(t, result, err)
	for _, near := range []string{"Nightly", "nightly ", "Nightly  "} {
		again, _, err := keyed(t, f, dir, near, func(r *engine.RunRequest) { r.Select = []string{"dst"} })
		succeeded(t, again, err)
	}
	if n := rowsIn(t, f, "dst"); n != 8 {
		t.Fatalf("the target holds %d rows, want one from each of 8 different keys", n)
	}

	// The same key with another selection and --full-refresh: dst is still
	// skipped, and the pipeline that never ran under the key runs.
	wider, _, err := keyed(t, f, dir, long, func(r *engine.RunRequest) { r.FullRefresh = true })
	if err != nil {
		t.Fatal(err)
	}
	if got, want := outcomes(wider), "dst:skipped other:succeeded"; got != want {
		t.Errorf("the wider run: %s, want %s", got, want)
	}
	if n := rowsIn(t, f, "dst"); n != 8 {
		t.Errorf("the target holds %d rows after the skipped run", n)
	}
}

// A key is the project's and the environment's own: the same key under
// another environment of the project skips nothing.
func TestARunKeyBelongsToOneEnvironment(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1)")
	dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})

	result, _, err := keyed(t, f, dir, "k")
	succeeded(t, result, err)
	// The same rows, as another environment's run would have left them.
	f.Exec("UPDATE _scoot.runs SET environment = N'elsewhere' WHERE run_id = N'" + result.RunID + "'")
	result, _, err = keyed(t, f, dir, "k")
	succeeded(t, result, err)
	if n := rowsIn(t, f, "dst"); n != 2 {
		t.Errorf("the target holds %d rows, want 2", n)
	}
}

// planKeyed plans the project in dir under a run key.
func planKeyed(t *testing.T, f *testdb.Fixture, dir, key string) (engine.PlanResult, error) {
	t.Helper()
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(f.Env())})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return eng.Plan(ctx, engine.PlanRequest{ProjectDir: dir, RunKey: key})
}

// plan --run-key previews the skips of the matching run, and writes nothing.
func TestPlanUnderARunKeyPreviewsTheSkips(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := threeAppends(t, f)
	first, _, err := keyed(t, f, dir, "k1")
	if err != nil {
		t.Fatal(err)
	}
	before := stateRows(t, f)

	result, err := planKeyed(t, f, dir, "k1")
	if err != nil {
		t.Fatal(err)
	}
	if result.RunKey == nil || *result.RunKey != "k1" || result.Summary != (engine.PlanSummary{Selected: 3, Skipped: 2, Blocked: 1}) {
		t.Errorf("run_key %v, summary %+v", result.RunKey, result.Summary)
	}
	for _, name := range []string{"a", "c"} {
		p := planned(t, result, name)
		if p.Outcome != engine.PlanSkipped || p.Action != nil || p.Block != nil || p.Skip == nil || p.Skip.Code != engine.SkipRunKey ||
			!strings.Contains(p.Skip.Message, first.RunID) {
			t.Errorf("%s: %+v (skip %+v), want it skipped by the run key, naming run %s", name, p, p.Skip, first.RunID)
		}
		if p.Source != "src" || p.Strategy != "append" || !strings.HasSuffix(p.Target, "."+f.Table(name)) {
			t.Errorf("%s: source %q, strategy %q, target %q", name, p.Source, p.Strategy, p.Target)
		}
	}
	// What did not succeed under the key is planned as ever.
	blockedBy(t, result, "b", engine.BlockSourceMetadataFailed)

	// Another key, and no key, skip nothing.
	for _, key := range []string{"k2", ""} {
		result, err := planKeyed(t, f, dir, key)
		if err != nil {
			t.Fatal(err)
		}
		if result.Summary.Skipped != 0 || result.Summary.WouldRun != 2 {
			t.Errorf("under the key %q: summary %+v", key, result.Summary)
		}
	}
	if after := stateRows(t, f); after != before {
		t.Errorf("plan wrote to the state schema: %d rows before, %d after", before, after)
	}
}

// With no state schema there is no earlier run: plan --run-key skips
// nothing.
func TestPlanUnderARunKeySkipsNothingWithNoStateSchema(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	_, dir := ownDatabase(t, f, map[string]string{
		"fresh": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.fresh\nstrategy: append\n",
	})
	result, err := planKeyed(t, f, dir, "k1")
	if err != nil {
		t.Fatal(err)
	}
	if result.StateSchemaExists || result.Summary != (engine.PlanSummary{Selected: 1, WouldRun: 1}) {
		t.Errorf("state_schema_exists %v, summary %+v", result.StateSchemaExists, result.Summary)
	}
	if p := planned(t, result, "fresh"); p.Skip != nil || !p.FirstRun {
		t.Errorf("fresh: %+v", p)
	}
}

// Two runs under one key can overlap: the second reads what has succeeded
// when it starts, and the first may load a pipeline after that and before
// the second reaches it. The second therefore reads the key again once it
// holds the target's lock, so an append never loads twice under one key.
func TestAPipelineThatSucceedsUnderTheKeyAfterALaterRunStartedIsStillSkipped(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src_b") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src_b") + " VALUES (1), (2)")
	dir := threeAppends(t, f)
	const key = "manual__overlap"

	var other engine.RunResult
	var otherErr error
	// The second run has started, and read what succeeded under the key:
	// nothing. Now the first run does all its work.
	result, sink, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, RunKey: key}, func(ev engine.Event) {
		if ev.Event == engine.EventRunStarted {
			other, _, otherErr = keyed(t, f, dir, key)
		}
	})
	if otherErr != nil || err != nil {
		t.Fatal(otherErr, err)
	}
	if got, want := outcomes(other), "a:succeeded b:succeeded c:succeeded"; got != want {
		t.Fatalf("the run that overtook: %s, want %s", got, want)
	}
	if got, want := outcomes(result), "a:skipped b:skipped c:skipped"; got != want {
		t.Fatalf("the overtaken run: %s, want %s", got, want)
	}
	for _, table := range []string{"a", "b", "c"} {
		if n := rowsIn(t, f, table); n != 2 {
			t.Errorf("%s holds %d rows, want the 2 of its source loaded once", table, n)
		}
	}
	p := result.Pipelines[0]
	if p.Skip == nil || p.Skip.Code != engine.SkipRunKey || !strings.Contains(p.Skip.Message, other.RunID) || p.ExtractMS != nil {
		t.Errorf("a: %+v, want it skipped under the run key, naming run %s, with no stage run", p, other.RunID)
	}
	if got := mssql.String(one(t, f, "SELECT outcome FROM _scoot.pipeline_runs WHERE run_id = N'"+result.RunID+"' AND pipeline = N'a'")); got != "skipped" {
		t.Errorf("the overtaken run's row for a says %s, want skipped", got)
	}
	// Skipped once the pipeline run had started: no stage event between.
	var kinds []string
	for _, ev := range sink.list {
		if ev.Pipeline != nil && *ev.Pipeline == "a" {
			kinds = append(kinds, string(ev.Event))
		}
	}
	if want := "pipeline_started pipeline_finished"; strings.Join(kinds, " ") != want {
		t.Errorf("a's events: %v, want %s", kinds, want)
	}
}
