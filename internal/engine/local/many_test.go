package local_test

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/testdb"
)

// watched records what the engine emits and first hands each event to the
// test. The engine calls the sink synchronously, so the run stands still
// while the test acts.
type watched struct {
	events
	on func(engine.Event)
}

func (w *watched) Event(ev engine.Event) {
	if w.on != nil {
		w.on(ev)
	}
	w.events.Event(ev)
}

// is reports whether an event is of a kind and about a pipeline.
func is(ev engine.Event, kind engine.EventKind, pipeline string) bool {
	return ev.Event == kind && ev.Pipeline != nil && *ev.Pipeline == pipeline
}

// runWith runs a request with the given variables, handing every event to on
// as it happens.
func runWith(t *testing.T, vars func(string) (string, bool), req engine.RunRequest, on func(engine.Event)) (engine.RunResult, *events, error) {
	t.Helper()
	sink := &watched{on: on}
	var eng engine.Engine = local.New(engine.Options{LookupEnv: vars, Sink: sink, MinLevel: engine.LevelInfo})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	result, err := eng.Run(ctx, req)
	return result, &sink.events, err
}

// clocked gives a hook for runWith and, once the run is over, how long one
// pipeline's run took from its pipeline_started to its pipeline_finished.
// That is the time a wait for a lock would show in: the whole run's time
// also holds its start-up and close, which queue behind the other tests of
// the process.
func clocked(pipeline string) (on func(engine.Event), took func() time.Duration) {
	var started, finished time.Time
	on = func(ev engine.Event) {
		switch {
		case is(ev, engine.EventPipelineStarted, pipeline):
			started = time.Now()
		case is(ev, engine.EventPipelineFinished, pipeline):
			finished = time.Now()
		}
	}
	return on, func() time.Duration { return finished.Sub(started) }
}

// source makes a one-row source table.
func source(f *testdb.Fixture, name string) {
	f.Exec("CREATE TABLE " + f.Table(name) + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table(name) + " VALUES (1)")
}

// outcomes is each pipeline of a result with its outcome, or its error code
// when it failed, in the result's order: "a:succeeded b:load_failed c:null".
func outcomes(result engine.RunResult) string {
	var out []string
	for _, p := range result.Pipelines {
		switch {
		case p.Outcome == nil:
			out = append(out, p.Pipeline+":null")
		case p.Error != nil:
			out = append(out, p.Pipeline+":"+string(p.Error.Code))
		default:
			out = append(out, p.Pipeline+":"+string(*p.Outcome))
		}
	}
	return strings.Join(out, " ")
}

// reasons is outcomes with the message of each pipeline that failed, for a
// test that did not expect one to.
func reasons(result engine.RunResult) string {
	out := outcomes(result)
	for _, p := range result.Pipelines {
		if p.Error != nil {
			out += fmt.Sprintf("\n%s failed: %s: %s", p.Pipeline, p.Error.Code, p.Error.Message)
		}
	}
	return out
}

func TestPlanAndRunMakeTheSameSelection(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	tagged := func(target string, tags string) string {
		return fullPipeline(f, "src", target) + "tags: [" + tags + "]\n"
	}
	dir := projectOf(t, f, map[string]string{
		"customers":    tagged("customers", "nightly"),
		"orders":       tagged("orders", "nightly, finance"),
		"ledger":       tagged("ledger", "finance"),
		"audit/events": tagged("events", "hourly"),
		"zones":        fullPipeline(f, "src", "zones"),
	})

	cases := []struct {
		name             string
		selects, exclude []string
		want             []string
	}{
		{"no --select is every pipeline", nil, nil, []string{"customers", "events", "ledger", "orders", "zones"}},
		{"an exact name", []string{"orders"}, nil, []string{"orders"}},
		{"a tag", []string{"tag:nightly"}, nil, []string{"customers", "orders"}},
		{"several are a union", []string{"tag:finance", "zones", "tag:nightly"}, nil, []string{"customers", "ledger", "orders", "zones"}},
		{"--exclude is subtracted after", []string{"tag:nightly", "tag:finance"}, []string{"orders"}, []string{"customers", "ledger"}},
		{"--exclude alone subtracts from every pipeline", nil, []string{"tag:finance", "events"}, []string{"customers", "zones"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var eng engine.Engine = local.New(engine.Options{LookupEnv: env(f.Env())})
			plan, err := eng.Plan(context.Background(), engine.PlanRequest{ProjectDir: dir, Select: c.selects, Exclude: c.exclude})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, p := range plan.Pipelines {
				got = append(got, p.Pipeline)
			}
			if !reflect.DeepEqual(got, c.want) || plan.Summary.Selected != len(c.want) {
				t.Errorf("plan selected %v (summary %d), want %v", got, plan.Summary.Selected, c.want)
			}
		})
	}

	// The run of the last-but-one case runs exactly what its plan listed.
	result, _, err := runWith(t, env(f.Env()), engine.RunRequest{
		ProjectDir: dir, Select: []string{"tag:nightly", "tag:finance"}, Exclude: []string{"orders"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomes(result); got != "customers:succeeded ledger:succeeded" {
		t.Errorf("the run ran %s", got)
	}
	if exists(t, f, "orders") || exists(t, f, "zones") || !exists(t, f, "ledger") {
		t.Error("the run touched a target outside its selection, or missed one inside it")
	}
}

func TestASelectionThatCannotBeMadeIsAnErrorOfPlanAndOfRun(t *testing.T) {
	t.Parallel()
	nowhere := map[string]string{"H": "127.0.0.1", "P": "1", "U": "u", "PW": "a-password"}
	projectFile := `name: finance_dw
engine: 0.0.0
default_environment: dev
environments:
  dev:
    host: {env: H}
    port: {env: P}
    database: dw
    user: {env: U}
    password: {env: PW}
`
	sourceFile := "type: sqlserver\nhost: {env: H}\nport: {env: P}\ndatabase: erp\nuser: {env: U}\npassword: {env: PW}\n"
	pipeline := func(tag string) string {
		return "source: erp\ntable: dbo.t\ntarget: stg.t_" + tag + "\nstrategy: full\ntags: [" + tag + "]\n"
	}
	full := writeProject(t, map[string]string{
		"scoot_project.yaml": projectFile, "sources/erp.yaml": sourceFile,
		"pipelines/orders.yaml": pipeline("nightly"), "pipelines/ledger.yaml": pipeline("finance"),
	})
	empty := writeProject(t, map[string]string{"scoot_project.yaml": projectFile, "sources/erp.yaml": sourceFile})

	cases := []struct {
		name             string
		dir              string
		selects, exclude []string
		code             engine.ErrorCode
		says             string
	}{
		{"a name that matches nothing", full, []string{"orders", "order"}, nil, engine.CodeSelectorMatchesNothing, `"order"`},
		{"a tag that matches nothing", full, []string{"tag:hourly"}, nil, engine.CodeSelectorMatchesNothing, `"tag:hourly"`},
		{"an exclude that matches nothing", full, nil, []string{"Orders"}, engine.CodeSelectorMatchesNothing, `"Orders"`},
		{"a project with no pipelines", empty, nil, nil, engine.CodeEmptySelection, "no pipelines"},
		{"an exclude that removes everything", full, []string{"tag:nightly"}, []string{"orders"}, engine.CodeEmptySelection, "--exclude"},
		{"an exclude that removes every pipeline", full, nil, []string{"tag:nightly", "tag:finance"}, engine.CodeEmptySelection, "--exclude"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// Nothing is connected to: the instance these files name does
			// not exist.
			var eng engine.Engine = local.New(engine.Options{LookupEnv: env(nowhere)})
			_, planErr := eng.Plan(context.Background(), engine.PlanRequest{ProjectDir: c.dir, Select: c.selects, Exclude: c.exclude})
			_, runErr := eng.Run(context.Background(), engine.RunRequest{ProjectDir: c.dir, Select: c.selects, Exclude: c.exclude})
			for op, err := range map[string]error{"plan": planErr, "run": runErr} {
				if engErr := engineError(t, err, c.code); !strings.Contains(engErr.Message, c.says) {
					t.Errorf("%s: the message does not say %s: %s", op, c.says, engErr.Message)
				}
			}
		})
	}
}

// The nightly set: pipelines run one at a time in name order, a failure in
// the middle stops nothing, nothing is tried twice, and the failures are
// recapped just before the closing line.
func TestAFailedPipelineRunDoesNotStopTheOthers(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	f.Exec("CREATE TABLE " + f.Table("taken") + " (id int)")
	dir := projectOf(t, f, map[string]string{
		"d_last":    fullPipeline(f, "src", "d_last"),
		"b_missing": fullPipeline(f, "no_such_table", "b_missing"),
		"a_first":   fullPipeline(f, "src", "a_first"),
		"c_taken":   fullPipeline(f, "src", "taken"),
	})

	// No two pipeline runs overlap: each starts after the one before it
	// finished.
	running := ""
	result, sink, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event) {
		switch ev.Event {
		case engine.EventPipelineStarted:
			if running != "" {
				t.Errorf("%s started while %s was running", *ev.Pipeline, running)
			}
			running = *ev.Pipeline
		case engine.EventPipelineFinished:
			running = ""
		}
	})
	if err != nil {
		t.Fatalf("failed pipeline runs are in the result, not an error: %v", err)
	}
	if got, want := outcomes(result), "a_first:succeeded b_missing:source_metadata_failed c_taken:target_not_managed d_last:succeeded"; got != want {
		t.Errorf("pipelines:\n got %s\nwant %s", got, want)
	}
	if result.Outcome != engine.OutcomeFailed || result.Counts != (engine.RunCounts{Succeeded: 2, Failed: 2}) {
		t.Errorf("outcome %s, counts %+v; want failed with 2 succeeded and 2 failed", result.Outcome, result.Counts)
	}
	if !exists(t, f, "a_first") || !exists(t, f, "d_last") {
		t.Error("a pipeline around the failures did not load its target")
	}

	// One pipeline run each, in name order: nothing is retried.
	var started []string
	for _, ev := range sink.list {
		if ev.Event == engine.EventPipelineStarted {
			started = append(started, *ev.Pipeline)
		}
	}
	if want := []string{"a_first", "b_missing", "c_taken", "d_last"}; !reflect.DeepEqual(started, want) {
		t.Errorf("started %v, want %v", started, want)
	}
	rows := f.Query("SELECT pipeline, outcome FROM _scoot.pipeline_runs WHERE run_id = N'" + result.RunID + "' ORDER BY started_at, pipeline")
	var recordedRuns []string
	for _, row := range rows {
		recordedRuns = append(recordedRuns, mssql.String(row[0])+":"+mssql.String(row[1]))
	}
	if want := []string{"a_first:succeeded", "b_missing:failed", "c_taken:failed", "d_last:succeeded"}; !reflect.DeepEqual(recordedRuns, want) {
		t.Errorf("pipeline_runs: %v, want %v", recordedRuns, want)
	}
	if got := mssql.String(one(t, f, "SELECT outcome FROM _scoot.runs WHERE run_id = N'"+result.RunID+"'")); got != "failed" {
		t.Errorf("the run is recorded as %s", got)
	}

	// The end of the log: each failed pipeline on one line with its error,
	// worded so that it does not read as its outcome line said twice, then
	// the closing line.
	if len(sink.list) < 3 {
		t.Fatalf("%d events", len(sink.list))
	}
	tail := sink.list[len(sink.list)-3:]
	for i, name := range []string{"b_missing", "c_taken"} {
		ev := tail[i]
		p := result.Pipelines[i+1]
		if !is(ev, engine.EventLog, name) || ev.Level != engine.LevelError || ev.Error == nil || *ev.Error != *p.Error ||
			ev.Message != fmt.Sprintf("failed in this run: %s: %s", p.Error.Code, p.Error.Message) {
			t.Errorf("recap %d: %+v, want an error-level log event about %s with its error %+v", i, ev, name, p.Error)
		}
	}
	closing := tail[2]
	want := fmt.Sprintf("run %s failed in ", result.RunID)
	if closing.Event != engine.EventRunFinished || !strings.HasPrefix(closing.Message, want) || !strings.HasSuffix(closing.Message, ": 2 succeeded, 2 failed") {
		t.Errorf("closing line: %+v", closing)
	}
	if closing.Counts == nil || *closing.Counts != result.Counts {
		t.Errorf("run_finished counts %+v, result counts %+v", closing.Counts, result.Counts)
	}
}

func TestARunWithNoFailureRecapsNothing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	dir := projectOf(t, f, map[string]string{"a": fullPipeline(f, "src", "a"), "b": fullPipeline(f, "src", "b")})
	result, sink, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, nil)
	if err != nil || result.Outcome != engine.OutcomeSucceeded || result.Counts != (engine.RunCounts{Succeeded: 2}) {
		t.Fatalf("outcome %s, counts %+v, %v", result.Outcome, result.Counts, err)
	}
	for _, ev := range sink.list {
		if ev.Event == engine.EventLog {
			t.Errorf("a log event in a run with no failure: %+v", ev)
		}
	}
	if last := sink.list[len(sink.list)-1]; !strings.HasSuffix(last.Message, ": 2 succeeded") {
		t.Errorf("closing line %q names a zero count", last.Message)
	}
}

// portSource is a source file for an instance whose port comes from the
// variable DOWN_PORT: nothing listens on port 1.
func portSource(f *testdb.Fixture) string {
	return strings.Replace(f.SourceFile(), "port: {env: "+testdb.EnvMSSQLPort+"}", "port: {env: DOWN_PORT}", 1)
}

func TestASourceThatIsDownFailsOnlyItsPipelines(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	pipeline := func(src, target string) string {
		return strings.Replace(fullPipeline(f, "src", target), "source: src\n", "source: "+src+"\n", 1)
	}
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":    f.ProjectFile(),
		"sources/src.yaml":      f.SourceFile(),
		"sources/down.yaml":     portSource(f),
		"pipelines/a_up.yaml":   pipeline("src", "a_up"),
		"pipelines/b_down.yaml": pipeline("down", "b_down"),
		"pipelines/c_down.yaml": pipeline("down", "c_down"),
		"pipelines/d_up.yaml":   pipeline("src", "d_up"),
	})
	vars := f.Env()
	vars["DOWN_PORT"] = "1"

	result, _, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: dir}, nil)
	if err != nil {
		t.Fatalf("a source that is down is not an engine error: %v", err)
	}
	if got, want := outcomes(result), "a_up:succeeded b_down:source_unreachable c_down:source_unreachable d_up:succeeded"; got != want {
		t.Errorf("pipelines:\n got %s\nwant %s", got, want)
	}
	if result.Outcome != engine.OutcomeFailed || result.Counts != (engine.RunCounts{Succeeded: 2, Failed: 2}) {
		t.Errorf("outcome %s, counts %+v", result.Outcome, result.Counts)
	}
	if exists(t, f, "b_down") || exists(t, f, "scoot_load_b_down") {
		t.Error("a pipeline whose source is down left something behind")
	}
}

// Each pipeline run connects to its source afresh, so a source that came
// back during a run is used by the pipelines after it.
func TestEachPipelineRunConnectsToItsSourceAfresh(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	pipeline := func(target string) string {
		return strings.Replace(fullPipeline(f, "src", target), "source: src\n", "source: flaky\n", 1)
	}
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":      f.ProjectFile(),
		"sources/flaky.yaml":      portSource(f),
		"pipelines/a_before.yaml": pipeline("a_before"),
		"pipelines/b_after.yaml":  pipeline("b_after"),
		"pipelines/c_after.yaml":  pipeline("c_after"),
	})
	vars := f.Env()
	vars["DOWN_PORT"] = "1"
	var mu sync.Mutex
	lookup := func(name string) (string, bool) {
		mu.Lock()
		defer mu.Unlock()
		v, ok := vars[name]
		return v, ok
	}

	// The source comes back once the first pipeline has failed on it.
	result, _, err := runWith(t, lookup, engine.RunRequest{ProjectDir: dir}, func(ev engine.Event) {
		if is(ev, engine.EventPipelineFinished, "a_before") {
			mu.Lock()
			vars["DOWN_PORT"] = vars[testdb.EnvMSSQLPort]
			mu.Unlock()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := outcomes(result), "a_before:source_unreachable b_after:succeeded c_after:succeeded"; got != want {
		t.Errorf("pipelines:\n got %s\nwant %s", got, want)
	}
}

// Two runs at once: the second finds the target's lock held by the first's
// control transaction, fails that pipeline at once and carries on.
func TestATargetLockedByAConcurrentRunFailsThatPipelineAndTheRunCarriesOn(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	dir := projectOf(t, f, map[string]string{
		"a_contested": fullPipeline(f, "src", "a_contested"),
		"b_free":      fullPipeline(f, "src", "b_free"),
	})

	// The first run stands still after its extract, its control transaction
	// holding the lock, until the second run is over.
	holding, release := make(chan struct{}), make(chan struct{})
	type finished struct {
		result engine.RunResult
		err    error
	}
	first := make(chan finished, 1)
	go func() {
		result, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Select: []string{"a_contested"}}, func(ev engine.Event) {
			if ev.Event == engine.EventStageFinished && *ev.Stage == engine.StageExtract {
				close(holding)
				<-release
			}
		})
		first <- finished{result, err}
	}()
	select {
	case <-holding:
	case done := <-first:
		t.Fatalf("the first run ended before its extract: %s, %v", outcomes(done.result), done.err)
	}

	on, contested := clocked("a_contested")
	second, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, on)
	took := contested()
	close(release)
	if err != nil {
		t.Fatalf("a held target lock is not an engine error: %v", err)
	}
	if got, want := outcomes(second), "a_contested:target_lock_held b_free:succeeded"; got != want {
		t.Errorf("the second run:\n got %s\nwant %s", got, want)
	}
	if second.Outcome != engine.OutcomeFailed || second.Counts != (engine.RunCounts{Succeeded: 1, Failed: 1}) {
		t.Errorf("the second run: outcome %s, counts %+v", second.Outcome, second.Counts)
	}
	if took > 30*time.Second {
		t.Errorf("the contested pipeline run took %s: it waited for the lock", took)
	}
	if p := second.Pipelines[0]; p.ExtractMS != nil || !strings.Contains(p.Error.Message, "a_contested") {
		t.Errorf("the pipeline that could not take its lock: %+v, %+v", p, p.Error)
	}

	// The first run is untouched by the second.
	done := <-first
	if done.err != nil || outcomes(done.result) != "a_contested:succeeded" {
		t.Errorf("the first run: %s, %v, %+v", outcomes(done.result), done.err, done.result.Pipelines[0].Error)
	}
	if got := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("a_contested"))); got != 1 {
		t.Errorf("a_contested has %d rows, want the first run's 1", got)
	}
}

// A reader is never killed: the control transaction waits lock_wait_seconds
// for it and then the pipeline run fails with lock_timeout, SQL Server's
// error 1222.
func TestABlockedSwapFailsWithLockTimeoutAndKillsNoReader(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	dir := projectOf(t, f, map[string]string{
		"a_blocked": fullPipeline(f, "src", "a_blocked"),
		"b_free":    fullPipeline(f, "src", "b_free"),
	}, "lock_wait_seconds: 2")

	// When the load is done and the swap is next, a reader takes a lock the
	// swap needs and keeps it well past the lock wait.
	ctx := context.Background()
	const hold = 8 * time.Second
	var blockedAt time.Time
	readerAfter := make(chan error, 1)
	result, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event) {
		if !is(ev, engine.EventStageFinished, "a_blocked") || *ev.Stage != engine.StageLoad {
			return
		}
		reader, err := f.Begin(ctx)
		if err != nil {
			t.Error(err)
			return
		}
		if _, err := reader.Query(ctx, "SELECT COUNT(*) AS n FROM "+f.Table("scoot_load_a_blocked")+" WITH (TABLOCK, HOLDLOCK)"); err != nil {
			t.Error(err)
		}
		blockedAt = time.Now()
		go func() {
			time.Sleep(hold)
			// The reader's transaction is still there, its lock with it.
			_, err := reader.Query(ctx, "SELECT COUNT(*) AS n FROM "+f.Table("scoot_load_a_blocked"))
			reader.Rollback()
			readerAfter <- err
		}()
	})
	if err != nil {
		t.Fatalf("a lock timeout is not an engine error: %v", err)
	}
	if got, want := outcomes(result), "a_blocked:lock_timeout b_free:succeeded"; got != want {
		t.Fatalf("pipelines:\n got %s\nwant %s", got, want)
	}
	p := result.Pipelines[0]
	if p.Error.SQLErrorNumber == nil || *p.Error.SQLErrorNumber != 1222 {
		t.Errorf("sql_error_number = %v, want 1222: %s", p.Error.SQLErrorNumber, p.Error.Message)
	}
	if !strings.Contains(p.Error.Message, "2 seconds") || !strings.Contains(p.Error.Message, "lock_wait_seconds") {
		t.Errorf("the message does not say how long scoot waited, or the setting: %s", p.Error.Message)
	}
	if !strings.Contains(p.Error.Message, "could not create ") || strings.Contains(p.Error.Message, "reader") {
		t.Errorf("a first run has no reader of its target to blame: %s", p.Error.Message)
	}
	if p.LoadMS == nil || p.ApplyMS != nil || p.RowsInserted != nil {
		t.Errorf("a pipeline whose swap timed out: %+v", p)
	}
	if err := <-readerAfter; err != nil {
		t.Errorf("the reader was killed: %v", err)
	}
	if waited := time.Since(blockedAt); waited < 2*time.Second {
		t.Errorf("the run was over %s after the reader took its lock: it did not wait lock_wait_seconds", waited)
	}
	if exists(t, f, "a_blocked") {
		t.Error("the target was created")
	}
	if outcome, number, _ := recorded(t, f, result.RunID, "a_blocked"); outcome != "failed" || mssql.Null(number) || mssql.Int(number) != 1222 {
		t.Errorf("pipeline_runs: outcome %s, error_number %v", outcome, number)
	}
}

// threePipelines is a project on a database of the test's own with the
// pipelines a, b and c.
func threePipelines(t *testing.T, f *testdb.Fixture) (*testdb.OwnDatabase, string) {
	t.Helper()
	source(f, "src")
	pipeline := func(name string) string {
		return fmt.Sprintf("source: src\ntable: %s\ntarget: dbo.%s\nstrategy: full\n", f.Table("src"), name)
	}
	return ownDatabase(t, f, map[string]string{"a": pipeline("a"), "b": pipeline("b"), "c": pipeline("c")})
}

func TestAStateSchemaThatCannotBeWrittenStopsTheRunWithTheResultSoFar(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	srv, dir := threePipelines(t, f)
	ctx := context.Background()

	// After the first pipeline the state schema loses a table: no
	// reconnect can bring it back.
	result, sink, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event) {
		if is(ev, engine.EventPipelineFinished, "a") {
			if _, err := srv.Exec(ctx, "EXEC sp_rename N'_scoot.pipeline_runs', N'pipeline_runs_gone'"); err != nil {
				t.Error(err)
			}
		}
	})
	engErr := engineError(t, err, engine.CodeStateUnwritable)
	if !strings.Contains(engErr.Message, "the pipeline run of b in _scoot.pipeline_runs") {
		t.Errorf("the message does not say what could not be written: %s", engErr.Message)
	}

	// The result so far comes back with the error.
	if got, want := outcomes(result), "a:succeeded b:null c:null"; got != want {
		t.Errorf("pipelines:\n got %s\nwant %s", got, want)
	}
	if result.RunID == "" || result.Outcome != engine.OutcomeFailed || result.Counts != (engine.RunCounts{Succeeded: 1, NotStarted: 2}) {
		t.Errorf("run %q: outcome %s, counts %+v; want failed with 1 succeeded and 2 not started", result.RunID, result.Outcome, result.Counts)
	}
	for _, p := range result.Pipelines[1:] {
		if p.Target == "" || p.Strategy != "full" || p.Error != nil || p.ExtractMS != nil {
			t.Errorf("a pipeline never started: %+v", p)
		}
	}
	if !mssql.Null(value(t, srv, "SELECT OBJECT_ID(N'dbo.b')")) || !mssql.Null(value(t, srv, "SELECT OBJECT_ID(N'dbo.c')")) {
		t.Error("a pipeline ran after the state schema became unwritable")
	}
	for _, ev := range sink.list {
		if ev.Event == engine.EventPipelineStarted && *ev.Pipeline != "a" {
			t.Errorf("%s was started", *ev.Pipeline)
		}
	}
	// The log says why the run stopped, and the closing line is still last.
	why, last := sink.list[len(sink.list)-2], sink.list[len(sink.list)-1]
	if why.Event != engine.EventLog || why.Level != engine.LevelError || why.Pipeline != nil || why.Message != engErr.Error() {
		t.Errorf("the event before the closing line: %+v, want an error-level log event saying %q", why, engErr.Error())
	}
	if last.Event != engine.EventRunFinished || !strings.HasSuffix(last.Message, ": 1 succeeded, 2 not started") {
		t.Errorf("closing line: %+v", last)
	}
}

// killSessions makes the server kill the sessions that match a condition on
// sys.dm_exec_sessions, and returns how many it killed. SQL Server gives the
// id of a session that has just ended to the next connection, whoever makes
// it, so a list of ids read by one statement and killed by later ones can hit
// a session of another test. Here the server finds the sessions, and right
// before killing each one checks, in the same batch, that the id is still
// the same session (same login time) and still matches the condition.
func killSessions(f *testdb.Fixture, where string) int {
	rows := f.Query(`SET NOCOUNT ON;
DECLARE @found TABLE (session_id int PRIMARY KEY, login_time datetime NOT NULL);
INSERT INTO @found SELECT session_id, login_time FROM sys.dm_exec_sessions
WHERE session_id <> @@SPID AND is_user_process = 1 AND ` + where + `;
DECLARE @id int, @at datetime, @kill nvarchar(30), @killed int = 0;
WHILE 1 = 1
BEGIN
	SELECT TOP (1) @id = session_id, @at = login_time FROM @found ORDER BY session_id;
	IF @@ROWCOUNT = 0 BREAK;
	DELETE FROM @found WHERE session_id = @id;
	IF EXISTS (SELECT 1 FROM sys.dm_exec_sessions WHERE session_id = @id AND login_time = @at AND ` + where + `)
	BEGIN
		SET @kill = N'KILL ' + CONVERT(nvarchar(10), @id);
		BEGIN TRY
			EXEC (@kill);
			SET @killed += 1;
		END TRY
		BEGIN CATCH
		END CATCH
	END
END;
SELECT @killed AS killed`)
	return int(mssql.Int(rows[0][0]))
}

// One lost connection is not an unwritable state schema: scoot reconnects
// once and the run goes on.
func TestARunReconnectsOnceWhenAStateWriteFails(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	srv, dir := threePipelines(t, f)

	// After the first pipeline the server kills every connection the run
	// opened to its database except the one holding the run lock. The
	// database is the test's own, and only sessions that logged in after the
	// run began are the run's: the harness's own connection to the database
	// is older, and killing it would prove nothing.
	began := mssql.Time(f.Query("SELECT SYSDATETIME()")[0][0]).Format("2006-01-02T15:04:05.000")
	killed := 0
	result, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event) {
		if !is(ev, engine.EventPipelineFinished, "a") {
			return
		}
		killed += killSessions(f, `database_id = DB_ID(N'`+srv.Database()+`') AND login_time > '`+began+`'
  AND session_id NOT IN (SELECT request_session_id FROM sys.dm_tran_locks WHERE resource_type = 'APPLICATION')`)
	})
	if killed == 0 {
		t.Fatal("no connection was killed: the test proves nothing")
	}
	if err != nil {
		t.Fatalf("the run stopped: %v", err)
	}
	if got, want := outcomes(result), "a:succeeded b:succeeded c:succeeded"; got != want {
		t.Errorf("pipelines:\n got %s\nwant %s", got, want)
	}
	if result.Outcome != engine.OutcomeSucceeded {
		t.Errorf("outcome %s", result.Outcome)
	}
	rows := f.Query("SELECT COUNT(*) FROM " + sqltext.Bracket(srv.Database()) + "._scoot.pipeline_runs WHERE run_id = N'" + result.RunID + "' AND outcome = N'succeeded'")
	if got := mssql.Int(rows[0][0]); got != 3 {
		t.Errorf("%d pipeline runs recorded as succeeded, want 3", got)
	}
}
