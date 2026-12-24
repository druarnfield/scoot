package local_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// events records what the engine emits.
type events struct {
	mu   sync.Mutex
	list []engine.Event
}

func (e *events) Event(ev engine.Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.list = append(e.list, ev)
}

// kinds is the events as "event" or "event:stage", in order.
func (e *events) kinds() []string {
	var out []string
	for _, ev := range e.list {
		kind := string(ev.Event)
		if ev.Stage != nil {
			kind += ":" + string(*ev.Stage)
		}
		out = append(out, kind)
	}
	return out
}

// runIn runs the project in dir with the fixture's variables.
func runIn(t *testing.T, f *testdb.Fixture, dir string) (engine.RunResult, *events, error) {
	t.Helper()
	sink := &events{}
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(f.Env()), Sink: sink, MinLevel: engine.LevelInfo})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	result, err := eng.Run(ctx, engine.RunRequest{ProjectDir: dir})
	return result, sink, err
}

// project writes the fixture's project: its project file, one source `src`
// on the test database, and the given pipelines.
func projectOf(t *testing.T, f *testdb.Fixture, pipelines map[string]string, environment ...string) string {
	t.Helper()
	files := map[string]string{
		"scoot_project.yaml": f.ProjectFile(environment...),
		"sources/src.yaml":   f.SourceFile(),
	}
	for name, text := range pipelines {
		files["pipelines/"+name+".yaml"] = text
	}
	return writeProject(t, files)
}

func fullPipeline(f *testdb.Fixture, table, target string) string {
	return fmt.Sprintf("source: src\ntable: %s\ntarget: %s\nstrategy: full\n", f.Table(table), f.Table(target))
}

// one is the single value of a one-row, one-column query.
func one(t *testing.T, f *testdb.Fixture, tsql string) any {
	t.Helper()
	rows := f.Query(tsql)
	if len(rows) != 1 || len(rows[0]) != 1 {
		t.Fatalf("%s returned %v, want one value", tsql, rows)
	}
	return rows[0][0]
}

func exists(t *testing.T, f *testdb.Fixture, table string) bool {
	t.Helper()
	return !mssql.Null(one(t, f, "SELECT OBJECT_ID(N'"+f.Table(table)+"')"))
}

const ordersTable = `(
	id int NOT NULL,
	tiny tinyint NULL,
	small smallint NULL,
	big bigint NULL,
	[Customer Name] nvarchar(40) NULL,
	notes nvarchar(max) NULL,
	amount decimal(18,4) NOT NULL,
	placed_at datetime2(3) NULL,
	exact_at datetime2(6) NULL,
	paid bit NOT NULL
)`

const ordersRows = `VALUES
	(1, 255, -32768, 9223372036854775807, N'Zoë Ångström', N'first', 12.5000, '2024-02-29 13:45:10.123', '0001-01-01 00:00:00.000001', 1),
	(2, 0, 32767, -9223372036854775808, N'李雷', NULL, -0.0001, '1999-12-31 23:59:59.999', '9999-12-31 23:59:59.999999', 0),
	(3, NULL, NULL, NULL, NULL, N'', 99999999999999.9999, NULL, NULL, 1)`

// The tracer: one full pipeline reading a SQL Server table creates the
// target, loads the extract and records the run.
func TestTheFirstRunOfAFullPipelineCreatesAndLoadsItsTarget(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("orders_src") + " " + ordersTable)
	f.Exec("INSERT INTO " + f.Table("orders_src") + " " + ordersRows)
	dir := projectOf(t, f, map[string]string{"orders": fullPipeline(f, "orders_src", "orders")})

	result, sink, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	target := testdb.Database() + "." + f.Table("orders")

	t.Run("the result", func(t *testing.T) {
		if result.Outcome != engine.OutcomeSucceeded {
			t.Fatalf("outcome %s: %+v", result.Outcome, result.Pipelines[0].Error)
		}
		if result.Project != f.Project || result.Environment != "test" || result.RunKey != nil || result.FullRefresh {
			t.Errorf("header: %+v", result)
		}
		if want := (engine.RunCounts{Succeeded: 1}); result.Counts != want {
			t.Errorf("counts = %+v, want %+v", result.Counts, want)
		}
		// A version 7 UUID.
		if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(result.RunID) {
			t.Errorf("run id %q is not a version 7 UUID", result.RunID)
		}
		started, err1 := time.Parse(time.RFC3339, result.StartedAt)
		finished, err2 := time.Parse(time.RFC3339, result.FinishedAt)
		if err1 != nil || err2 != nil || finished.Before(started) || !strings.HasSuffix(result.StartedAt, "Z") {
			t.Errorf("times %q to %q", result.StartedAt, result.FinishedAt)
		}
		if result.DurationMS != finished.Sub(started).Milliseconds() {
			t.Errorf("duration_ms = %d, from %s to %s", result.DurationMS, result.StartedAt, result.FinishedAt)
		}
		if len(result.Pipelines) != 1 {
			t.Fatalf("%d pipelines", len(result.Pipelines))
		}
		p := result.Pipelines[0]
		if p.Pipeline != "orders" || p.Target != target || p.Strategy != "full" || p.Skip != nil || p.Error != nil {
			t.Errorf("pipeline: %+v", p)
		}
		if p.Outcome == nil || *p.Outcome != engine.OutcomeSucceeded {
			t.Errorf("pipeline outcome: %v", p.Outcome)
		}
		for name, got := range map[string]*int64{"rows_extracted": p.RowsExtracted, "rows_inserted": p.RowsInserted} {
			if got == nil || *got != 3 {
				t.Errorf("%s = %v, want 3", name, got)
			}
		}
		if p.RowsDeleted == nil || *p.RowsDeleted != 0 || p.GroupsReplaced != nil {
			t.Errorf("rows_deleted %v, groups_replaced %v; want 0 and null", p.RowsDeleted, p.GroupsReplaced)
		}
		for name, got := range map[string]*int64{"extract_ms": p.ExtractMS, "check_ms": p.CheckMS, "load_ms": p.LoadMS, "apply_ms": p.ApplyMS} {
			if got == nil || *got < 0 {
				t.Errorf("%s = %v, want a duration", name, got)
			}
		}
		// Every field is present in the document, null when it does not
		// apply.
		doc, _ := json.Marshal(result)
		for _, field := range []string{`"run_key":null`, `"skip":null`, `"error":null`, `"groups_replaced":null`, `"counts":{"succeeded":1,"failed":0,"skipped":0,"interrupted":0,"not_started":0}`} {
			if !strings.Contains(string(doc), field) {
				t.Errorf("the result document lacks %s: %s", field, doc)
			}
		}
	})

	t.Run("the target holds the extract", func(t *testing.T) {
		src, dst := f.Table("orders_src"), f.Table("orders")
		if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+dst)); n != 3 {
			t.Errorf("%d rows in the target, want 3", n)
		}
		// Compared on the server, both ways, so no row differs in any
		// column.
		diff := mssql.Int(one(t, f, fmt.Sprintf(
			"SELECT (SELECT COUNT(*) FROM (SELECT * FROM %[1]s EXCEPT SELECT * FROM %[2]s) a) + (SELECT COUNT(*) FROM (SELECT * FROM %[2]s EXCEPT SELECT * FROM %[1]s) b)", src, dst)))
		if diff != 0 {
			t.Errorf("%d rows differ between the source and the target", diff)
		}
	})

	t.Run("the target definition is the extract's, every column nullable", func(t *testing.T) {
		rows := f.Query(`SELECT c.name, t.name + CASE
				WHEN t.name = 'nvarchar' AND c.max_length = -1 THEN '(max)'
				WHEN t.name = 'nvarchar' THEN '(' + CAST(c.max_length / 2 AS varchar(10)) + ')'
				WHEN t.name = 'decimal' THEN '(' + CAST(c.precision AS varchar(10)) + ',' + CAST(c.scale AS varchar(10)) + ')'
				WHEN t.name = 'datetime2' THEN '(' + CAST(c.scale AS varchar(10)) + ')'
				ELSE '' END AS type, c.is_nullable
			FROM sys.columns c JOIN sys.types t ON t.user_type_id = c.user_type_id
			WHERE c.object_id = OBJECT_ID(N'` + f.Table("orders") + `') ORDER BY c.column_id`)
		var got []string
		for _, row := range rows {
			got = append(got, fmt.Sprintf("%s %s nullable=%v", mssql.String(row[0]), mssql.String(row[1]), mssql.Bool(row[2])))
		}
		want := []string{
			"id int nullable=true", "tiny tinyint nullable=true", "small smallint nullable=true", "big bigint nullable=true",
			"Customer Name nvarchar(40) nullable=true", "notes nvarchar(max) nullable=true", "amount decimal(18,4) nullable=true",
			"placed_at datetime2(3) nullable=true", "exact_at datetime2(6) nullable=true", "paid bit nullable=true",
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("columns:\n got %q\nwant %q", got, want)
		}
		// A bare heap: no index of any kind.
		if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM sys.indexes WHERE object_id = OBJECT_ID(N'"+f.Table("orders")+"') AND type <> 0")); n != 0 {
			t.Errorf("the target has %d indexes, want a heap", n)
		}
	})

	t.Run("the load table is gone", func(t *testing.T) {
		if exists(t, f, "scoot_load_orders") {
			t.Error("the load table is still there")
		}
	})

	t.Run("the state rows", func(t *testing.T) {
		rows := f.Query(`SELECT project, environment, engine_version, selectors, excludes, full_refresh, run_key, invoked_by,
				started_at, finished_at, outcome FROM _scoot.runs WHERE run_id = N'` + result.RunID + `'`)
		if len(rows) != 1 {
			t.Fatalf("%d runs rows", len(rows))
		}
		r := rows[0]
		if mssql.String(r[0]) != f.Project || mssql.String(r[1]) != "test" || mssql.String(r[2]) != engine.Version() ||
			mssql.String(r[3]) != "[]" || mssql.String(r[4]) != "[]" || mssql.Bool(r[5]) || !mssql.Null(r[6]) {
			t.Errorf("runs row: %v", r)
		}
		if invoked := mssql.String(r[7]); !strings.HasPrefix(invoked, f.Env()[testdb.EnvMSSQLUser]+"@") || strings.HasSuffix(invoked, "@") {
			t.Errorf("invoked_by = %q, want the login and the client host name", invoked)
		}
		if mssql.String(r[10]) != "succeeded" || mssql.Null(r[9]) {
			t.Errorf("runs row outcome %v, finished_at %v", r[10], r[9])
		}
		// The result's times are SQL Server's.
		if got := mssql.Time(r[8]).Format("2006-01-02T15:04:05.000Z"); got != result.StartedAt {
			t.Errorf("started_at is %s in the row and %s in the result", got, result.StartedAt)
		}
		if got := mssql.Time(r[9]).Format("2006-01-02T15:04:05.000Z"); got != result.FinishedAt {
			t.Errorf("finished_at is %s in the row and %s in the result", got, result.FinishedAt)
		}

		rows = f.Query(`SELECT run_id, target, strategy, group_by, discarded, started_at, finished_at, outcome, skip_reason,
				extract_ms, check_ms, load_ms, apply_ms, rows_extracted, rows_inserted, rows_deleted, groups_replaced,
				definition_change, error_code, error_number, error_message
			FROM _scoot.pipeline_runs WHERE run_id = N'` + result.RunID + `' AND pipeline = N'orders'`)
		if len(rows) != 1 {
			t.Fatalf("%d pipeline_runs rows", len(rows))
		}
		p := rows[0]
		if mssql.String(p[0]) != result.RunID || mssql.String(p[1]) != target || mssql.String(p[2]) != "full" || !mssql.Null(p[3]) ||
			mssql.Bool(p[4]) || mssql.Null(p[5]) || mssql.Null(p[6]) || mssql.String(p[7]) != "succeeded" || !mssql.Null(p[8]) {
			t.Errorf("pipeline_runs row: %v", p)
		}
		pr := result.Pipelines[0]
		for i, want := range []*int64{pr.ExtractMS, pr.CheckMS, pr.LoadMS, pr.ApplyMS} {
			if mssql.Null(p[9+i]) || mssql.Int(p[9+i]) != *want {
				t.Errorf("stage duration %d is %v in the row and %d in the result", i, p[9+i], *want)
			}
		}
		if mssql.Int(p[13]) != 3 || mssql.Int(p[14]) != 3 || mssql.Null(p[15]) || mssql.Int(p[15]) != 0 || !mssql.Null(p[16]) {
			t.Errorf("change summary: %v", p[13:17])
		}
		if !mssql.Null(p[17]) || !mssql.Null(p[18]) || !mssql.Null(p[19]) || !mssql.Null(p[20]) {
			t.Errorf("definition_change and error: %v", p[17:])
		}

		rows = f.Query(`SELECT target, pipeline, strategy, group_by, created_run_id, last_success_run_id, created_at, last_success_at
			FROM _scoot.targets WHERE project = N'` + f.Project + `'`)
		if len(rows) != 1 {
			t.Fatalf("%d targets rows", len(rows))
		}
		g := rows[0]
		if mssql.String(g[0]) != strings.ToLower(target) || mssql.String(g[1]) != "orders" || mssql.String(g[2]) != "full" || !mssql.Null(g[3]) ||
			mssql.String(g[4]) != result.RunID || mssql.String(g[5]) != result.RunID || mssql.Null(g[6]) || mssql.Null(g[7]) {
			t.Errorf("targets row: %v", g)
		}
		// One commit: the pipeline run finished when the target was
		// recorded.
		if !mssql.Time(p[6]).Equal(mssql.Time(g[7])) && mssql.Time(g[7]).Sub(mssql.Time(p[6])).Abs() > time.Second {
			t.Errorf("pipeline finished_at %v and target last_success_at %v are apart", p[6], g[7])
		}
	})

	t.Run("the events", func(t *testing.T) {
		want := []string{
			"run_started", "pipeline_started",
			"stage_finished:extract", "stage_finished:check", "stage_finished:load", "stage_finished:apply",
			"pipeline_finished", "run_finished",
		}
		if got := sink.kinds(); !reflect.DeepEqual(got, want) {
			t.Fatalf("events:\n got %v\nwant %v", got, want)
		}
		for _, ev := range sink.list {
			if ev.RunID == nil || *ev.RunID != result.RunID {
				t.Errorf("%s has run id %v", ev.Event, ev.RunID)
			}
			if ev.Message == "" {
				t.Errorf("%s has no message", ev.Event)
			}
			about := ev.Event != engine.EventRunStarted && ev.Event != engine.EventRunFinished
			if about != (ev.Pipeline != nil && *ev.Pipeline == "orders") {
				t.Errorf("%s has pipeline %v", ev.Event, ev.Pipeline)
			}
			if ev.Event == engine.EventStageFinished && (ev.Rows == nil || *ev.Rows != 3 || ev.DurationMS == nil) {
				t.Errorf("%s:%s has rows %v, duration %v", ev.Event, *ev.Stage, ev.Rows, ev.DurationMS)
			}
		}
		last := sink.list[len(sink.list)-1]
		if last.Outcome == nil || *last.Outcome != engine.OutcomeSucceeded || last.Counts == nil || *last.Counts != result.Counts ||
			last.DurationMS == nil || *last.DurationMS != result.DurationMS {
			t.Errorf("run_finished: %+v", last)
		}
		finished := sink.list[len(sink.list)-2]
		if finished.Outcome == nil || *finished.Outcome != engine.OutcomeSucceeded || finished.Error != nil {
			t.Errorf("pipeline_finished: %+v", finished)
		}
	})
}

func engineError(t *testing.T, err error, code engine.ErrorCode) *engine.Error {
	t.Helper()
	var engErr *engine.Error
	if !errors.As(err, &engErr) || engErr.Code != code {
		t.Fatalf("error = %v, want %s", err, code)
	}
	return engErr
}

// failedPipeline is the one pipeline of a run that failed with the code.
func failedPipeline(t *testing.T, result engine.RunResult, err error, code engine.PipelineErrorCode) engine.PipelineResult {
	t.Helper()
	if err != nil {
		t.Fatalf("a failed pipeline run is in the result, not an error: %v", err)
	}
	if result.Outcome != engine.OutcomeFailed || result.Counts != (engine.RunCounts{Failed: 1}) || len(result.Pipelines) != 1 {
		t.Fatalf("outcome %s, counts %+v, %d pipelines; want one failed", result.Outcome, result.Counts, len(result.Pipelines))
	}
	p := result.Pipelines[0]
	if p.Outcome == nil || *p.Outcome != engine.OutcomeFailed || p.Error == nil || p.Error.Code != code {
		t.Fatalf("pipeline outcome %v, error %+v; want failed with %s", p.Outcome, p.Error, code)
	}
	return p
}

// recorded is the pipeline run's row: its outcome, error number and error
// message, which is the error's text and nothing else. A failed row's
// error_code must be the code of the result's error; recorded checks a
// failed row has one.
func recorded(t *testing.T, f *testdb.Fixture, runID, pipeline string) (string, any, string) {
	t.Helper()
	rows := f.Query("SELECT outcome, error_number, error_message, finished_at, error_code FROM _scoot.pipeline_runs WHERE run_id = N'" + runID + "' AND pipeline = N'" + pipeline + "'")
	if len(rows) != 1 {
		t.Fatalf("%d pipeline_runs rows for %s", len(rows), pipeline)
	}
	if mssql.Null(rows[0][3]) {
		t.Errorf("the failed pipeline run has no finished_at")
	}
	if failed := mssql.String(rows[0][0]) == "failed"; failed == mssql.Null(rows[0][4]) {
		t.Errorf("error_code is %v on a row whose outcome is %s", rows[0][4], mssql.String(rows[0][0]))
	}
	return mssql.String(rows[0][0]), rows[0][1], mssql.String(rows[0][2])
}

func TestAFailedSliceFailsThePipelineRunAndLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	// A view whose metadata has gone stale: it still says name is
	// varchar(5), which is what the target definition is derived from, but
	// the table under it now holds a value of five characters and ten bytes.
	// The check before writing counts a carried varchar in characters, so
	// the load table is what refuses it.
	f.Exec("CREATE TABLE " + f.Table("base") + " (id int NOT NULL, name varchar(5) COLLATE Japanese_CI_AS NULL)")
	f.Exec("CREATE VIEW " + f.Table("src") + " AS SELECT id, name FROM " + f.Table("base"))
	f.Exec("ALTER TABLE " + f.Table("base") + " ALTER COLUMN name varchar(50) COLLATE Japanese_CI_AS NULL")
	f.Exec("INSERT INTO " + f.Table("base") + " VALUES (1, N'a'), (2, N'b'), (3, N'日本語日本')")
	dir := projectOf(t, f, map[string]string{"dst": fullPipeline(f, "src", "dst")})

	result, sink, err := runIn(t, f, dir)
	p := failedPipeline(t, result, err, engine.FailLoadFailed)

	// A bulk copy's error carries the server's text and its number.
	if !strings.Contains(p.Error.Message, "String or binary data would be truncated") || p.Error.SQLErrorNumber == nil || *p.Error.SQLErrorNumber != 2628 {
		t.Errorf("the error is %q with sql_error_number %v; want the server's truncation text and 2628", p.Error.Message, p.Error.SQLErrorNumber)
	}
	if !strings.HasPrefix(p.Error.Message, "the load into "+f.Table("scoot_load_dst")+" failed: ") && !strings.HasPrefix(p.Error.Message, "the load into "+testdb.Database()+"."+f.Table("scoot_load_dst")+" failed: ") {
		t.Errorf("the error is %q; want it to start by naming the load table", p.Error.Message)
	}
	if p.ExtractMS == nil || p.CheckMS == nil || p.LoadMS != nil || p.ApplyMS != nil {
		t.Errorf("stage durations: extract %v, check %v, load %v, apply %v; want only the finished stages", p.ExtractMS, p.CheckMS, p.LoadMS, p.ApplyMS)
	}
	if exists(t, f, "dst") {
		t.Error("the target was created")
	}
	if exists(t, f, "scoot_load_dst") {
		t.Error("the load table was left behind")
	}
	outcome, number, message := recorded(t, f, result.RunID, "dst")
	if outcome != "failed" || number == nil || mssql.Int(number) != 2628 || message != p.Error.Message {
		t.Errorf("pipeline_runs: outcome %s, error_number %v, error_message %q", outcome, number, message)
	}
	// The code has a column of its own; the message is the error's text.
	if code := mssql.String(one(t, f, "SELECT error_code FROM _scoot.pipeline_runs WHERE run_id = N'"+result.RunID+"'")); code != "load_failed" {
		t.Errorf("pipeline_runs.error_code = %q, want load_failed", code)
	}
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM _scoot.targets WHERE project = N'"+f.Project+"'")); n != 0 {
		t.Errorf("%d targets rows after a failed first run", n)
	}
	if got := mssql.String(one(t, f, "SELECT outcome FROM _scoot.runs WHERE run_id = N'"+result.RunID+"'")); got != "failed" {
		t.Errorf("the run is recorded as %s", got)
	}
	// The log event is the failed pipeline's recap before the closing line.
	want := []string{"run_started", "pipeline_started", "stage_finished:extract", "stage_finished:check", "pipeline_finished", "log", "run_finished"}
	if got := sink.kinds(); !reflect.DeepEqual(got, want) {
		t.Fatalf("events:\n got %v\nwant %v", got, want)
	}
	finished := sink.list[len(sink.list)-3]
	if finished.Level != engine.LevelError || finished.Error == nil || finished.Error.Code != engine.FailLoadFailed {
		t.Errorf("pipeline_finished: %+v", finished)
	}
}

func TestAMissingSourceTableFailsThePipelineRun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := projectOf(t, f, map[string]string{"dst": fullPipeline(f, "no_such_table", "dst")})

	result, _, err := runIn(t, f, dir)
	p := failedPipeline(t, result, err, engine.BlockSourceMetadataFailed)
	if !strings.Contains(p.Error.Message, "no_such_table") {
		t.Errorf("the message does not name the table: %s", p.Error.Message)
	}
	if p.ExtractMS != nil || p.RowsExtracted != nil {
		t.Errorf("a blocked pipeline read rows: %+v", p)
	}
	if exists(t, f, "dst") {
		t.Error("the target was created")
	}
	if outcome, number, message := recorded(t, f, result.RunID, "dst"); outcome != "failed" || !mssql.Null(number) || message != p.Error.Message {
		t.Errorf("pipeline_runs: outcome %s, error_number %v, error_message %q", outcome, number, message)
	}
}

func TestATableScootDidNotCreateIsNeverWrittenTo(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1), (2)")
	f.Exec("CREATE TABLE " + f.Table("theirs") + " (kept nvarchar(10))")
	f.Exec("INSERT INTO " + f.Table("theirs") + " VALUES (N'mine')")
	dir := projectOf(t, f, map[string]string{"theirs": fullPipeline(f, "src", "theirs")})

	result, _, err := runIn(t, f, dir)
	failedPipeline(t, result, err, engine.BlockTargetNotManaged)
	if got := mssql.String(one(t, f, "SELECT kept FROM "+f.Table("theirs"))); got != "mine" {
		t.Errorf("the table was changed: %q", got)
	}
	if exists(t, f, "scoot_load_theirs") {
		t.Error("a load table was made for a blocked pipeline")
	}
}

func TestATypeOutsideTheCarriedOnesIsRefused(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int, moment datetimeoffset(3))")
	dir := projectOf(t, f, map[string]string{"dst": fullPipeline(f, "src", "dst")})

	result, _, err := runIn(t, f, dir)
	p := failedPipeline(t, result, err, engine.BlockRefusedType)
	if !strings.Contains(p.Error.Message, "moment") || !strings.Contains(p.Error.Message, "datetimeoffset") {
		t.Errorf("the message does not name the column and its type: %s", p.Error.Message)
	}
	if exists(t, f, "dst") {
		t.Error("the target was created")
	}
}

func TestAnEmptyExtractFailsAFullPipelineUnlessItAllowsIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(10) NULL)")
	dir := projectOf(t, f, map[string]string{"dst": fullPipeline(f, "src", "dst")})

	result, _, err := runIn(t, f, dir)
	failedPipeline(t, result, err, engine.FailEmptyExtract)
	if exists(t, f, "dst") || exists(t, f, "scoot_load_dst") {
		t.Error("an empty extract created a table")
	}

	dir = projectOf(t, f, map[string]string{"dst": fullPipeline(f, "src", "dst") + "allow_empty: true\n"})
	result, sink, err := runIn(t, f, dir)
	if err != nil || result.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("with allow_empty: outcome %s, %v, %+v", result.Outcome, err, result.Pipelines)
	}
	if !exists(t, f, "dst") || mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("dst"))) != 0 {
		t.Error("the empty target was not created")
	}
	if msg := sink.list[len(sink.list)-2].Message; !strings.Contains(msg, "empty") {
		t.Errorf("the outcome line does not say the target was created empty: %s", msg)
	}
}

func TestAMissingSchemaIsCreatedWhenTheEnvironmentAllowsIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (7)")
	other := f.Schema + "_made"
	// The schema stays until the binary's database goes, as a fixture's does.
	t.Cleanup(func() { f.Exec("DROP TABLE IF EXISTS " + other + ".dst") })
	pipeline := fmt.Sprintf("source: src\ntable: %s\ntarget: %s.dst\nstrategy: append\n", f.Table("src"), other)

	// Not when create_schemas is false.
	result, _, err := runIn(t, f, projectOf(t, f, map[string]string{"dst": pipeline}, "create_schemas: false"))
	failedPipeline(t, result, err, engine.BlockMissingSchema)
	if !mssql.Null(one(t, f, "SELECT SCHEMA_ID(N'"+other+"')")) {
		t.Fatal("the schema was created with create_schemas false")
	}

	result, _, err = runIn(t, f, projectOf(t, f, map[string]string{"dst": pipeline}))
	if err != nil || result.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("outcome %s, %v, %+v", result.Outcome, err, result.Pipelines)
	}
	if got := mssql.Int(one(t, f, "SELECT id FROM "+other+".dst")); got != 7 {
		t.Errorf("the target in the new schema holds %d", got)
	}
}

// The slice boundary: more than 100,000 rows are loaded over several
// connections, and every row arrives once.
func TestAnExtractOverTheSliceBoundaryLoadsEveryRowOnce(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	// Generated rows, deterministic: ids 1 to 250,000.
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, label nvarchar(20) NOT NULL, amount decimal(12,2) NOT NULL)")
	f.Exec(`WITH n AS (
			SELECT TOP (250000) ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) AS i
			FROM sys.all_columns a CROSS JOIN sys.all_columns b
		)
		INSERT INTO ` + f.Table("src") + ` WITH (TABLOCK) SELECT i, CONCAT(N'row ', i), i * 0.01 FROM n`)
	dir := projectOf(t, f, map[string]string{"dst": fullPipeline(f, "src", "dst")}, "load_connections: 3")

	result, _, err := runIn(t, f, dir)
	if err != nil || result.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("outcome %s, %v, %+v", result.Outcome, err, result.Pipelines)
	}
	if got := result.Pipelines[0].RowsInserted; got == nil || *got != 250000 {
		t.Errorf("rows_inserted = %v, want 250000", got)
	}
	rows := f.Query("SELECT COUNT(*), COUNT(DISTINCT id), MIN(id), MAX(id), CASE WHEN SUM(amount) = 312501250.00 THEN 1 ELSE 0 END FROM " + f.Table("dst"))
	r := rows[0]
	if mssql.Int(r[0]) != 250000 || mssql.Int(r[1]) != 250000 || mssql.Int(r[2]) != 1 || mssql.Int(r[3]) != 250000 {
		t.Errorf("target: count %v, distinct %v, min %v, max %v", r[0], r[1], r[2], r[3])
	}
	// 0.01 × (1 + … + 250,000)
	if mssql.Int(r[4]) != 1 {
		t.Errorf("sum(amount) is not 312501250.00")
	}
	diff := mssql.Int(one(t, f, fmt.Sprintf("SELECT COUNT(*) FROM (SELECT * FROM %s EXCEPT SELECT * FROM %s) d", f.Table("src"), f.Table("dst"))))
	if diff != 0 {
		t.Errorf("%d source rows are not in the target as they were", diff)
	}
}

func TestRunValidatesTheProjectFirst(t *testing.T) {
	// No variable is set: nothing is connected to.
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":    projectFile,
		"sources/erp.yaml":      "type: sqlserver\nhost: erp01\ndatabase: erp\nuser: reader\npassword: hunter2\n",
		"pipelines/orders.yaml": "source: erp\ntable: dbo.orders\ntarget: orders\nstrategy: full\n",
	})
	_, err := local.New(engine.Options{}).Run(context.Background(), engine.RunRequest{ProjectDir: dir})
	engErr := engineError(t, err, engine.CodeInvalidProject)
	if len(engErr.Problems) != 2 {
		t.Fatalf("problems: %+v", engErr.Problems)
	}
	if p := engErr.Problems[0]; p.Path != "sources/erp.yaml" || p.Line != 5 || !strings.Contains(p.Message, "password") {
		t.Errorf("first problem: %+v", p)
	}
	if p := engErr.Problems[1]; p.Path != "pipelines/orders.yaml" || p.Line != 3 || !strings.Contains(p.Message, "target") {
		t.Errorf("second problem: %+v", p)
	}

	_, err = local.New(engine.Options{}).Run(context.Background(), engine.RunRequest{ProjectDir: t.TempDir()})
	_ = engineError(t, err, engine.CodeNoProject)
}

const runProject = `name: finance_dw
engine: 9.9.9
default_environment: dev
environments:
  dev:
    host: {env: DEV_HOST}
    database: analytics_dev
    user: {env: DEV_USER}
    password: {env: DEV_PASSWORD}
  prod:
    host: {env: PROD_HOST}
    database: analytics
    user: loader
    password: {env: PROD_PASSWORD}
`

func runFiles() map[string]string {
	return map[string]string{
		"scoot_project.yaml":      runProject,
		"sources/erp.yaml":        "type: sqlserver\nhost: {env: ERP_HOST}\ndatabase: erp\nuser: reader\npassword: {env: ERP_PASSWORD}\n",
		"sources/unused.yaml":     "type: sqlserver\nhost: {env: UNUSED_HOST}\ndatabase: x\nuser: reader\npassword: {env: UNUSED_PASSWORD}\n",
		"pipelines/orders.yaml":   "source: erp\ntable: dbo.orders\ntarget: stg.orders\nstrategy: full\n",
		"pipelines/payments.yaml": "source: erp\ntable: dbo.payments\ntarget: stg.payments\nstrategy: full\n",
	}
}

func TestAnUnknownEnvironmentIsAnError(t *testing.T) {
	_, err := local.New(engine.Options{}).Run(context.Background(), engine.RunRequest{ProjectDir: writeProject(t, runFiles()), Environment: "staging"})
	if engErr := engineError(t, err, engine.CodeUnknownEnvironment); !strings.Contains(engErr.Message, "staging") {
		t.Errorf("the message does not name the environment: %s", engErr.Message)
	}
}

func TestOneErrorNamesEveryUnsetVariableBeforeAnythingConnects(t *testing.T) {
	dir := writeProject(t, runFiles())
	// Nothing listens where the variables point: were anything connected
	// to, the error would be environment_unreachable.
	vars := map[string]string{"DEV_HOST": "db", "DEV_USER": "", "ERP_HOST": "erp01", "PROD_HOST": "sql01"}
	_, err := local.New(engine.Options{LookupEnv: env(vars)}).Run(context.Background(), engine.RunRequest{ProjectDir: dir})
	engErr := engineError(t, err, engine.CodeMissingEnvVar)
	// The chosen environment's and the used source's, with the set-but-empty
	// DEV_USER; not the other environment's nor the unused source's.
	for _, want := range []string{"DEV_PASSWORD", "DEV_USER", "ERP_PASSWORD"} {
		if !strings.Contains(engErr.Message, want) {
			t.Errorf("the message does not name %s: %s", want, engErr.Message)
		}
	}
	for _, not := range []string{"DEV_HOST", "ERP_HOST", "PROD_", "UNUSED_"} {
		if strings.Contains(engErr.Message, not) {
			t.Errorf("the message names %s: %s", not, engErr.Message)
		}
	}

	// The environment named in the request decides which are needed.
	_, err = local.New(engine.Options{LookupEnv: env(vars)}).Run(context.Background(), engine.RunRequest{ProjectDir: dir, Environment: "prod"})
	engErr = engineError(t, err, engine.CodeMissingEnvVar)
	if !strings.Contains(engErr.Message, "PROD_PASSWORD") || strings.Contains(engErr.Message, "DEV_") {
		t.Errorf("for prod: %s", engErr.Message)
	}
}

func TestAnEngineVersionMismatchRefusesToRunNamingBothVersions(t *testing.T) {
	dir := writeProject(t, runFiles())
	_, err := local.NewVersion(engine.Options{}, "1.2.3").Run(context.Background(), engine.RunRequest{ProjectDir: dir})
	engErr := engineError(t, err, engine.CodeEngineVersionMismatch)
	if !strings.Contains(engErr.Message, "9.9.9") || !strings.Contains(engErr.Message, "1.2.3") {
		t.Errorf("the message does not name both versions: %s", engErr.Message)
	}
	if want := "https://github.com/druarnfield/scoot/releases/tag/v9.9.9"; !strings.Contains(engErr.Message, want) {
		t.Errorf("the message does not say the project's release is at %s: %s", want, engErr.Message)
	}

	// The same version goes on to the next thing it needs.
	_, err = local.NewVersion(engine.Options{}, "9.9.9").Run(context.Background(), engine.RunRequest{ProjectDir: dir})
	_ = engineError(t, err, engine.CodeMissingEnvVar)
}

func TestAnUnreachableEnvironmentIsAnError(t *testing.T) {
	t.Parallel()
	vars := map[string]string{
		// Nothing listens on port 1.
		"DEV_HOST": "127.0.0.1", "DEV_PORT": "1", "DEV_USER": "nobody", "DEV_PASSWORD": "not-a-real-password",
		"ERP_HOST": "127.0.0.1", "ERP_PASSWORD": "not-a-real-password",
	}
	files := runFiles()
	files["scoot_project.yaml"] = strings.Replace(runProject, "    host: {env: DEV_HOST}\n", "    host: {env: DEV_HOST}\n    port: {env: DEV_PORT}\n", 1)
	_, err := local.New(engine.Options{LookupEnv: env(vars)}).Run(context.Background(), engine.RunRequest{ProjectDir: writeProject(t, files)})
	engErr := engineError(t, err, engine.CodeEnvironmentUnreachable)
	if !strings.Contains(engErr.Message, "dev") || strings.Contains(engErr.Message, "not-a-real-password") {
		t.Errorf("message: %s", engErr.Message)
	}
}

// The environment's server presents a self-signed certificate: scoot
// encrypts and verifies unless the environment says to trust it.
func TestTheServersCertificateIsVerifiedUnlessTheEnvironmentTrustsIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	untrusting := strings.Replace(f.ProjectFile(), "    trust_server_certificate: true\n", "", 1)
	if untrusting == f.ProjectFile() {
		t.Fatal("the fixture's project file no longer trusts the certificate")
	}
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml": untrusting,
		"sources/src.yaml":   f.SourceFile(),
		"pipelines/dst.yaml": fullPipeline(f, "src", "dst"),
	})
	_, _, err := runIn(t, f, dir)
	engErr := engineError(t, err, engine.CodeEnvironmentUnreachable)
	if !strings.Contains(engErr.Message, "certificate") {
		t.Errorf("the message does not say the certificate was refused: %s", engErr.Message)
	}
}

func TestATargetAnotherRunHoldsFailsThePipelineRunAtOnce(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1)")
	dir := projectOf(t, f, map[string]string{"dst": fullPipeline(f, "src", "dst")})

	// Another run's control transaction holds the target's lock. The name
	// is spelled differently: the lock is on the lower-cased name.
	ctx := context.Background()
	holder, err := f.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	name := strings.ToUpper(testdb.Database() + "." + f.Table("dst"))
	if granted, err := holder.Lock(ctx, state.TargetLock(name), 0); err != nil || !granted {
		t.Fatalf("holding the lock: granted %v, %v", granted, err)
	}

	on, took := clocked("dst")
	result, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, on)
	p := failedPipeline(t, result, err, engine.FailTargetLockHeld)
	if took() > 30*time.Second {
		t.Errorf("the pipeline run waited %s for the lock", took())
	}
	if p.ExtractMS != nil || exists(t, f, "dst") || exists(t, f, "scoot_load_dst") {
		t.Errorf("a pipeline that could not take its lock went on: %+v", p)
	}
	if outcome, _, _ := recorded(t, f, result.RunID, "dst"); outcome != "failed" {
		t.Errorf("recorded as %s, want failed (not skipped)", outcome)
	}

	// With the lock free the same run succeeds.
	holder.Rollback()
	if result, _, err := runIn(t, f, dir); err != nil || result.Outcome != engine.OutcomeSucceeded {
		t.Errorf("after the lock was freed: outcome %s, %v, %+v", result.Outcome, err, result.Pipelines)
	}
}

// No two pipelines may share a target once the default database is filled
// in. When the environment's database is a variable, validate cannot know
// it, so plan and run refuse the project as soon as the variable is read.
func TestTwoPipelinesThatShareATargetOnceTheDatabaseIsResolvedAreRefused(t *testing.T) {
	files := runFiles()
	files["scoot_project.yaml"] = strings.Replace(runProject, "database: analytics_dev", "database: {env: DEV_DATABASE}", 1)
	files["pipelines/orders_again.yaml"] = "source: erp\ntable: dbo.orders\ntarget: Warehouse.STG.Orders\nstrategy: append\n"
	dir := writeProject(t, files)
	// No host has this name: were anything connected to, the error would be
	// environment_unreachable.
	vars := map[string]string{"DEV_HOST": "db.invalid", "DEV_USER": "u", "DEV_PASSWORD": "p", "ERP_HOST": "erp01", "ERP_PASSWORD": "p", "DEV_DATABASE": "warehouse"}
	e := local.New(engine.Options{LookupEnv: env(vars)})

	_, err := e.Run(context.Background(), engine.RunRequest{ProjectDir: dir})
	engErr := engineError(t, err, engine.CodeInvalidProject)
	if len(engErr.Problems) != 1 {
		t.Fatalf("problems: %+v", engErr.Problems)
	}
	p := engErr.Problems[0]
	if p.Path != "pipelines/orders_again.yaml" || p.Line != 3 {
		t.Errorf("the problem is at %s line %d, want the second pipeline's target", p.Path, p.Line)
	}
	for _, want := range []string{"warehouse.stg.orders", `"orders"`, "pipelines/orders.yaml", "DEV_DATABASE", "no two pipelines may share a target"} {
		if !strings.Contains(p.Message, want) {
			t.Errorf("the problem does not say %s: %s", want, p.Message)
		}
	}
	// Plan refuses it too, and a selection that leaves one of the two out
	// changes nothing: the project is not valid.
	_, err = e.Plan(context.Background(), engine.PlanRequest{ProjectDir: dir, Select: []string{"orders"}})
	_ = engineError(t, err, engine.CodeInvalidProject)

	// Another database, and the two targets are two tables.
	vars["DEV_DATABASE"] = "elsewhere"
	_, err = e.Run(context.Background(), engine.RunRequest{ProjectDir: dir})
	_ = engineError(t, err, engine.CodeEnvironmentUnreachable)
}

// A source's connection values are read with the environment's, before
// anything connects: one that does not hold its field's type, or trust in
// the certificate with a host name for it, is a problem of the project, as
// it is for an environment, and every such problem is listed.
func TestASourceValueThatCannotBeReadIsAProblemOfTheProjectNotAnUnreachableSource(t *testing.T) {
	files := runFiles()
	files["sources/erp.yaml"] = "type: sqlserver\nhost: {env: ERP_HOST}\nport: {env: ERP_PORT}\ndatabase: erp\nuser: reader\npassword: {env: ERP_PASSWORD}\n" +
		"trust_server_certificate: {env: ERP_TRUST}\nhost_name_in_certificate: erp.example.internal\n"
	dir := writeProject(t, files)
	vars := map[string]string{"DEV_HOST": "db", "DEV_USER": "u", "DEV_PASSWORD": "p", "ERP_HOST": "erp01", "ERP_PASSWORD": "p",
		"ERP_PORT": "fourteen", "ERP_TRUST": "true"}
	e := local.New(engine.Options{LookupEnv: env(vars)})

	_, err := e.Run(context.Background(), engine.RunRequest{ProjectDir: dir})
	engErr := engineError(t, err, engine.CodeInvalidProject)
	if len(engErr.Problems) != 2 {
		t.Fatalf("problems: %+v", engErr.Problems)
	}
	if p := engErr.Problems[0]; p.Path != "sources/erp.yaml" || p.Line != 3 || !strings.Contains(p.Message, "ERP_PORT") || strings.Contains(p.Message, "fourteen") {
		t.Errorf("first problem: %+v", p)
	}
	if p := engErr.Problems[1]; p.Path != "sources/erp.yaml" || p.Line != 8 || !strings.Contains(p.Message, "host_name_in_certificate") {
		t.Errorf("second problem: %+v", p)
	}
	_, err = e.Plan(context.Background(), engine.PlanRequest{ProjectDir: dir})
	_ = engineError(t, err, engine.CodeInvalidProject)
}

// A SQL Server source that refuses the login is asked once in a run: the
// pipelines that read it afterwards fail with the same error and do not
// connect, so a wrong password is one bad login and does not lock the
// account. The server's own log of failed logins says how many there were.
func TestASQLServerSourceThatRefusesTheLoginIsAskedOnceInARun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	// A login nobody else fails with: the server's log is every test's.
	nobody := "scoot_nobody_" + f.Schema
	vars := f.Env()
	vars["NOBODY"], vars["NOBODY_PASSWORD"] = nobody, "not-the-password-9431"
	source := strings.NewReplacer(
		"user: {env: "+testdb.EnvMSSQLUser+"}", "user: {env: NOBODY}",
		"password: {env: "+testdb.EnvMSSQLPassword+"}", "password: {env: NOBODY_PASSWORD}").Replace(f.SourceFile())
	if !strings.Contains(source, "NOBODY_PASSWORD") {
		t.Fatal("the fixture's source file no longer names its login as the test expects")
	}
	files := map[string]string{"scoot_project.yaml": f.ProjectFile(), "sources/src.yaml": source}
	for _, name := range []string{"a", "b", "c"} {
		files["pipelines/"+name+".yaml"] = fullPipeline(f, "src", name)
	}
	result, err := local.New(engine.Options{LookupEnv: env(vars)}).Run(context.Background(), engine.RunRequest{ProjectDir: writeProject(t, files)})
	if err != nil {
		t.Fatal(err)
	}
	if result.Counts != (engine.RunCounts{Failed: 3}) {
		t.Fatalf("counts %+v, want three failed", result.Counts)
	}
	var first string
	for _, p := range result.Pipelines {
		if p.Error == nil || p.Error.Code != engine.BlockSourceUnreachable {
			t.Fatalf("%s: error %+v, want %s", p.Pipeline, p.Error, engine.BlockSourceUnreachable)
		}
		if !strings.Contains(p.Error.Message, "refused the login") || !strings.Contains(p.Error.Message, "(SQL Server error 18456, state ") {
			t.Errorf("%s: the message does not say the server refused the login, with its number: %s", p.Pipeline, p.Error.Message)
		}
		if strings.Contains(p.Error.Message, "not-the-password-9431") {
			t.Errorf("%s: the message holds the password: %s", p.Pipeline, p.Error.Message)
		}
		if first == "" {
			first = p.Error.Message
		}
		if p.Error.Message != first {
			t.Errorf("%s failed with %q, and the pipeline before it with %q", p.Pipeline, p.Error.Message, first)
		}
	}
	if logins := f.Query("EXEC sys.xp_readerrorlog 0, 1, N'Login failed', N'" + nobody + "'"); len(logins) != 1 {
		t.Errorf("the server logged %d failed logins of %s, want 1", len(logins), nobody)
	}
}
