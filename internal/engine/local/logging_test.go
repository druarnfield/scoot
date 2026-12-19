package local_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/testdb"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
)

// A panic inside the engine is the engine error internal; at debug its
// stack trace goes out as one debug-level event.
func TestAPanicInsideTheEngineReturnsInternalWithTheStackAtDebug(t *testing.T) {
	broken := func(string) (string, bool) { panic("the lookup broke") }
	dir := writeProject(t, runFiles())

	for _, level := range []engine.Level{engine.LevelDebug, engine.LevelInfo} {
		t.Run(string(level), func(t *testing.T) {
			sink := &events{}
			eng := local.NewVersion(engine.Options{LookupEnv: broken, Sink: sink, MinLevel: level}, "9.9.9")
			_, err := eng.Run(context.Background(), engine.RunRequest{ProjectDir: dir})
			engErr := engineError(t, err, engine.CodeInternal)
			if !strings.Contains(engErr.Message, "the lookup broke") || engErr.Problems == nil {
				t.Errorf("error: %+v", engErr)
			}
			if level != engine.LevelDebug {
				if len(sink.list) != 0 {
					t.Errorf("events below the minimum level were sent: %+v", sink.list)
				}
				return
			}
			if len(sink.list) != 1 {
				t.Fatalf("%d events, want the one stack trace", len(sink.list))
			}
			ev := sink.list[0]
			if ev.Event != engine.EventLog || ev.Level != engine.LevelDebug ||
				!strings.Contains(ev.Message, "the lookup broke") || !strings.Contains(ev.Message, "goroutine") ||
				!strings.Contains(ev.Message, "local.(*Engine).Run") {
				t.Errorf("stack event: %+v", ev)
			}
		})
	}
}

// leaks fails the test for each place the value shows: the error, the
// result and every event.
func leaks(t *testing.T, secret string, result engine.RunResult, sink *events, err error) {
	t.Helper()
	if err != nil && strings.Contains(err.Error(), secret) {
		t.Errorf("the error shows the password: %v", err)
	}
	doc, _ := json.Marshal(result)
	if strings.Contains(string(doc), secret) {
		t.Errorf("the result shows the password: %s", doc)
	}
	for _, ev := range sink.list {
		line, _ := json.Marshal(ev)
		if strings.Contains(string(line), secret) {
			t.Errorf("an event shows the password: %s", line)
		}
	}
}

// The extension's own error text names the user it logged in as. Here the
// user is the password's value, so the real text carries the password.
func TestAPasswordInTheExtensionsErrorTextIsRedacted(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	const secret = "Wr0ng-but-long-enough"
	vars := f.Env()
	vars[testdb.EnvMSSQLUser] = secret
	vars[testdb.EnvMSSQLPassword] = secret
	dir := projectOf(t, f, map[string]string{"dst": fullPipeline(f, "src", "dst")})

	sink := &events{}
	eng := local.New(engine.Options{LookupEnv: env(vars), Sink: sink, MinLevel: engine.LevelDebug})
	result, err := eng.Run(context.Background(), engine.RunRequest{ProjectDir: dir})
	engErr := engineError(t, err, engine.CodeEnvironmentUnreachable)
	if !strings.Contains(engErr.Message, "18456") || !strings.Contains(engErr.Message, "'***'") {
		t.Errorf("want the extension's login failure with the user redacted: %s", engErr.Message)
	}
	leaks(t, secret, result, sink, err)
}

// A source that refuses the login fails its pipeline run: the message is
// redacted in the result, the events and the pipeline run's state row.
func TestAPasswordIsRedactedFromAFailedPipelineRunEverywhere(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	const secret = "s0urce-secret-value"
	vars := f.Env()
	vars["SRC_USER"] = secret
	vars["SRC_PASSWORD"] = secret
	source := strings.NewReplacer(
		"user: {env: "+testdb.EnvMSSQLUser+"}", "user: {env: SRC_USER}",
		"password: {env: "+testdb.EnvMSSQLPassword+"}", "password: {env: SRC_PASSWORD}",
	).Replace(f.SourceFile())
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml": f.ProjectFile(),
		"sources/src.yaml":   source,
		"pipelines/dst.yaml": fullPipeline(f, "src", "dst"),
	})

	sink := &events{}
	eng := local.New(engine.Options{LookupEnv: env(vars), Sink: sink, MinLevel: engine.LevelDebug})
	result, err := eng.Run(context.Background(), engine.RunRequest{ProjectDir: dir})
	p := failedPipeline(t, result, err, engine.BlockSourceUnreachable)
	if !strings.Contains(p.Error.Message, "'***'") {
		t.Errorf("want the login failure with the user redacted: %s", p.Error.Message)
	}
	leaks(t, secret, result, sink, err)
	_, _, message := recorded(t, f, result.RunID, "dst")
	if strings.Contains(message, secret) || message != p.Error.Message {
		t.Errorf("pipeline_runs.error_message = %q, want the redacted %q", message, p.Error.Message)
	}
}

// SQL statements go out as debug-level log events, and only at debug.
func TestSQLStatementsAppearOnlyAtDebug(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1), (2)")
	vars := f.Env()
	secret := vars[testdb.EnvMSSQLPassword]

	run := func(level engine.Level, target string) (engine.RunResult, *events) {
		dir := projectOf(t, f, map[string]string{target: fullPipeline(f, "src", target)})
		sink := &events{}
		eng := local.New(engine.Options{LookupEnv: env(vars), Sink: sink, MinLevel: level})
		result, err := eng.Run(context.Background(), engine.RunRequest{ProjectDir: dir})
		if err != nil || result.Outcome != engine.OutcomeSucceeded {
			t.Fatalf("%s: %v %+v", level, err, result)
		}
		return result, sink
	}

	result, sink := run(engine.LevelInfo, "at_info")
	for i, ev := range sink.list {
		if ev.Level == engine.LevelDebug || ev.Event == engine.EventLog {
			t.Errorf("at info: %+v", ev)
		}
		// The full run id is in the first and the closing line only.
		first, closing := i == 0, i == len(sink.list)-1
		if strings.Contains(ev.Message, result.RunID) != (first || closing) {
			t.Errorf("line %d of %d, %s: %q", i+1, len(sink.list), ev.Event, ev.Message)
		}
	}

	result, sink = run(engine.LevelDebug, "at_debug")
	var statements []string
	for _, ev := range sink.list {
		if ev.Event != engine.EventLog || ev.Level != engine.LevelDebug {
			continue
		}
		statements = append(statements, ev.Message)
		if ev.RunID != nil && *ev.RunID != result.RunID {
			t.Errorf("a statement of another run: %+v", ev)
		}
	}
	all := strings.Join(statements, "\n")
	for _, want := range []string{"sp_getapplock", "CREATE TABLE", "INSERT INTO", "sp_rename"} {
		if !strings.Contains(all, want) {
			t.Errorf("no debug statement has %s", want)
		}
	}
	// A statement of a pipeline run says which.
	var ofPipeline bool
	for _, ev := range sink.list {
		if ev.Event == engine.EventLog && ev.Pipeline != nil && *ev.Pipeline == "at_debug" && strings.Contains(ev.Message, "CREATE TABLE") {
			ofPipeline = true
		}
	}
	if !ofPipeline {
		t.Error("the load table's CREATE TABLE does not name its pipeline")
	}
	leaks(t, secret, result, sink, nil)
}

// A stage that runs longer than the progress interval logs a progress line
// each interval with the rows so far. The interval is 60 seconds; the test
// shortens it.
func TestALongStageLogsProgressWithTheRowsSoFar(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, filler nvarchar(200) NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " SELECT TOP 200000 ROW_NUMBER() OVER (ORDER BY (SELECT NULL)), REPLICATE(N'x', 200) FROM sys.all_objects a CROSS JOIN sys.all_objects b")
	dir := projectOf(t, f, map[string]string{"dst": fullPipeline(f, "src", "dst")})

	sink := &events{}
	eng := local.NewProgress(engine.Options{LookupEnv: env(f.Env()), Sink: sink, MinLevel: engine.LevelInfo}, 20*time.Millisecond)
	result, err := eng.Run(context.Background(), engine.RunRequest{ProjectDir: dir})
	if err != nil || result.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("%v %+v", err, result)
	}

	seen := map[engine.Stage]int{}
	most := map[engine.Stage]int64{}
	finished := map[engine.Stage]bool{}
	var last int64 = -1
	for _, ev := range sink.list {
		if ev.Stage == nil {
			continue
		}
		stage := *ev.Stage
		switch ev.Event {
		case engine.EventStageFinished:
			finished[stage] = true
			last = -1
		case engine.EventStageProgress:
			seen[stage]++
			if finished[stage] {
				t.Errorf("progress of %s after it finished", stage)
			}
			if ev.Level != engine.LevelInfo || ev.RunID == nil || *ev.RunID != result.RunID || ev.Pipeline == nil || *ev.Pipeline != "dst" || ev.DurationMS == nil {
				t.Errorf("progress event: %+v", ev)
			}
			if stage == engine.StageApply {
				continue
			}
			if ev.Rows == nil || *ev.Rows < last || *ev.Rows > 200000 {
				t.Errorf("%s progress rows %v after %d", stage, ev.Rows, last)
				continue
			}
			last = *ev.Rows
			most[stage] = max(most[stage], last)
			if !strings.Contains(ev.Message, "so far") {
				t.Errorf("message: %q", ev.Message)
			}
		}
	}
	for _, stage := range []engine.Stage{engine.StageExtract, engine.StageLoad} {
		if seen[stage] == 0 || most[stage] == 0 {
			t.Errorf("%s: %d progress lines, most rows so far %d; want some counting rows", stage, seen[stage], most[stage])
		}
	}
}

// A source that refuses the login blocks its pipeline in the plan; the
// block's message, from the extension's text, is redacted.
func TestAPasswordIsRedactedFromAPlan(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	const secret = "pl4n-secret-value"
	vars := f.Env()
	vars["SRC_USER"] = secret
	vars["SRC_PASSWORD"] = secret
	source := strings.NewReplacer(
		"user: {env: "+testdb.EnvMSSQLUser+"}", "user: {env: SRC_USER}",
		"password: {env: "+testdb.EnvMSSQLPassword+"}", "password: {env: SRC_PASSWORD}",
	).Replace(f.SourceFile())
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml": f.ProjectFile(),
		"sources/src.yaml":   source,
		"pipelines/dst.yaml": fullPipeline(f, "src", "dst"),
	})

	result, err := local.New(engine.Options{LookupEnv: env(vars)}).Plan(context.Background(), engine.PlanRequest{ProjectDir: dir})
	if err != nil || len(result.Pipelines) != 1 || result.Pipelines[0].Block == nil {
		t.Fatalf("want one blocked pipeline: %v %+v", err, result)
	}
	block := result.Pipelines[0].Block
	if block.Code != engine.BlockSourceUnreachable || !strings.Contains(block.Message, "'***'") {
		t.Errorf("block: %+v", block)
	}
	doc, _ := json.Marshal(result)
	if strings.Contains(string(doc), secret) {
		t.Errorf("the plan shows the password: %s", doc)
	}
}

// A panic once the run has its id and its result is still the engine error
// internal, and the result that comes back with it is empty: a result with
// a run id would tell the caller the run had already logged why it stopped,
// and nothing would say "internal error".
func TestAPanicOnceARunHasStartedReturnsInternalAndNoResult(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	dir := projectOf(t, f, map[string]string{"dst": fullPipeline(f, "src", "dst")})
	result, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event) {
		if ev.Event == engine.EventRunStarted {
			panic("the sink broke")
		}
	})
	engErr := engineError(t, err, engine.CodeInternal)
	if !strings.Contains(engErr.Message, "the sink broke") {
		t.Errorf("error: %+v", engErr)
	}
	if result.RunID != "" || result.Pipelines != nil {
		t.Errorf("the result of a run that panicked: %+v, want none", result)
	}
}
