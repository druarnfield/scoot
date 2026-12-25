package local_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// refresh runs the project in dir as a full refresh.
func refresh(t *testing.T, f *testdb.Fixture, dir string) (engine.RunResult, *events, error) {
	t.Helper()
	return runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, FullRefresh: true}, nil)
}

// planRefresh plans the project in dir as a full refresh.
func planRefresh(t *testing.T, f *testdb.Fixture, dir string) engine.PlanResult {
	t.Helper()
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(f.Env())})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	result, err := eng.Plan(ctx, engine.PlanRequest{ProjectDir: dir, FullRefresh: true})
	if err != nil {
		t.Fatal(err)
	}
	if !result.FullRefresh {
		t.Error("the plan does not say it is of a full refresh")
	}
	return result
}

// recordedTarget is the target's row: its strategy and grouping columns.
func recordedTarget(t *testing.T, f *testdb.Fixture) (string, string) {
	t.Helper()
	rows := f.Query("SELECT strategy, ISNULL(group_by, N'null') FROM _scoot.targets WHERE project = N'" + f.Project + "'")
	if len(rows) != 1 {
		t.Fatalf("%d targets rows", len(rows))
	}
	return mssql.String(rows[0][0]), mssql.String(rows[0][1])
}

// A full refresh of an append pipeline whose definition has not changed
// takes the swap a full pipeline takes: the table is the same table
// afterwards and holds exactly the current extract.
func TestAFullRefreshOfAnAppendPipelineDiscardsItsRowsAndKeepsTheTable(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10), (2, N'north', 20)")
	dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})
	for range 2 {
		result, _, err := runIn(t, f, dir)
		succeeded(t, result, err)
	}
	restate(f, "(3, N'south', 30)")
	before := objectID(t, f, "dst")

	p := planned(t, planRefresh(t, f, dir), "dst")
	if p.Outcome != engine.PlanWouldRun || p.Action == nil || *p.Action != engine.ActionDiscardAndReload || p.GrantsLost ||
		p.TargetRows == nil || *p.TargetRows != 4 || len(p.DefinitionChanges) != 0 {
		t.Errorf("the plan: %+v", p)
	}
	if got := held(f, "dst"); len(got) != 4 {
		t.Fatalf("the plan changed the target: %q", got)
	}

	result, sink, err := refresh(t, f, dir)
	if !result.FullRefresh {
		t.Error("the result does not say the run was a full refresh")
	}
	if got := summary(succeeded(t, result, err)); got != "1 1 4 null" {
		t.Errorf("change summary = %s, want 1 extracted, 1 inserted, 4 deleted", got)
	}
	got, wasDiscarded, change := changeRecord(t, f, result.RunID, "dst")
	if got != "1 1 4 null" || !wasDiscarded || !mssql.Null(change) {
		t.Errorf("recorded: summary %s, discarded %v, definition_change %v", got, wasDiscarded, change)
	}
	if !mssql.Bool(one(t, f, "SELECT full_refresh FROM _scoot.runs WHERE run_id = N'"+result.RunID+"'")) {
		t.Error("the run is not recorded as a full refresh")
	}
	if got := held(f, "dst"); !reflect.DeepEqual(got, []string{"3 south 30"}) {
		t.Errorf("the target holds %q, want exactly the extract", got)
	}
	if now := objectID(t, f, "dst"); now != before {
		t.Errorf("the target was replaced: object id %d, was %d", now, before)
	}
	if exists(t, f, "scoot_load_dst") {
		t.Error("the load table is still there")
	}
	if msg := closing(t, sink); !strings.Contains(msg, "discarded the 4 rows") || !strings.Contains(msg, "1 row") {
		t.Errorf("the closing line: %s", msg)
	}
	// The next run is an append again.
	next, _, err := runIn(t, f, dir)
	if got := summary(succeeded(t, next, err)); got != "1 1 0 null" {
		t.Errorf("the run after: %s", got)
	}
	if discarded(t, f, next.RunID, "dst") {
		t.Error("the append after the full refresh is recorded as discarding")
	}
}

// A definition change that stops a group replace pipeline is cleared by a
// full refresh, which replaces the table.
func TestAFullRefreshClearsADefinitionChangeByReplacingTheTable(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10), (2, N'north', 20), (2, N'south', 21)")
	dir := projectOf(t, f, map[string]string{"dst": groupReplacePipeline(f, "src", "dst", "period")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	f.Exec("ALTER TABLE " + f.Table("src") + " ALTER COLUMN amount bigint NOT NULL")
	restate(f, "(2, N'north', 5000000000)")
	before := objectID(t, f, "dst")

	// Without the flag the run is stopped, and says what the flag discards.
	blocked, _, err := runIn(t, f, dir)
	stopped := failedPipeline(t, blocked, err, engine.BlockDefinitionChangeNeedsFullRefresh)
	if !strings.Contains(stopped.Error.Message, "--full-refresh") || !strings.Contains(stopped.Error.Message, "3 rows") {
		t.Errorf("the block does not say how many rows a full refresh discards: %s", stopped.Error.Message)
	}

	p := planned(t, planRefresh(t, f, dir), "dst")
	if p.Outcome != engine.PlanWouldRun || p.Action == nil || *p.Action != engine.ActionDiscardAndReload || !p.GrantsLost ||
		p.TargetRows == nil || *p.TargetRows != 3 || len(p.DefinitionChanges) != 1 {
		t.Errorf("the plan: %+v (block %+v)", p, p.Block)
	}

	result, _, err := refresh(t, f, dir)
	if got := summary(succeeded(t, result, err)); got != "1 1 3 1" {
		t.Errorf("change summary = %s, want 1 extracted, 1 inserted, 3 deleted, 1 group", got)
	}
	got, wasDiscarded, change := changeRecord(t, f, result.RunID, "dst")
	if got != "1 1 3 1" || !wasDiscarded || mssql.Null(change) || !strings.Contains(mssql.String(change), "amount") {
		t.Errorf("recorded: summary %s, discarded %v, definition_change %v", got, wasDiscarded, change)
	}
	if now := objectID(t, f, "dst"); now == before {
		t.Error("the table was not replaced")
	}
	if got := mssql.String(one(t, f, "SELECT ISNULL(CAST(period AS nvarchar(10)), N'NULL') + N' ' + region + N' ' + CAST(amount AS nvarchar(20)) FROM "+f.Table("dst"))); got != "2 north 5000000000" {
		t.Errorf("the target holds %q", got)
	}
	// The block is gone: the next run replaces groups.
	restate(f, "(2, N'north', 7), (4, N'east', 8)")
	next, _, err := runIn(t, f, dir)
	if got := summary(succeeded(t, next, err)); got != "2 2 1 2" {
		t.Errorf("the run after: %s", got)
	}
}

// A changed strategy, changed grouping columns or a changed key stop every run but a full
// refresh, which records the new ones.
func TestAFullRefreshClearsAChangedStrategyAndChangedGroupingColumns(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, before, after string
		code                engine.PipelineErrorCode
		strategy, groupBy   string
		summary             string
		action              engine.Action
	}{
		{"append to group replace", "strategy: append\n", "strategy: group_replace\ngroup_by: [period]\n",
			engine.BlockStrategyChanged, "group_replace", `["period"]`, "1 1 3 1", engine.ActionDiscardAndReload},
		{"group replace to append", "strategy: group_replace\ngroup_by: [period]\n", "strategy: append\n",
			engine.BlockStrategyChanged, "append", "null", "1 1 3 null", engine.ActionDiscardAndReload},
		{"append to full", "strategy: append\n", "strategy: full\n",
			engine.BlockStrategyChanged, "full", "null", "1 1 3 null", engine.ActionTruncateAndSwitch},
		{"append to merge", "strategy: append\n", "strategy: merge\nkey: [period]\n",
			engine.BlockStrategyChanged, "merge", "null", "1 1 3 null", engine.ActionDiscardAndReload},
		{"another key", "strategy: merge\nkey: [amount]\n", "strategy: merge\nkey: [REGION, period]\n",
			engine.BlockKeyChanged, "merge", "null", "1 1 3 null", engine.ActionDiscardAndReload},
		{"another grouping column", "strategy: group_replace\ngroup_by: [period]\n", "strategy: group_replace\ngroup_by: [REGION, period]\n",
			engine.BlockGroupByChanged, "group_replace", `["region","period"]`, "1 1 3 1", engine.ActionDiscardAndReload},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			sales(f, "(1, N'north', 10), (2, N'north', 20), (2, N'south', 21)")
			head := "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("dst") + "\n"
			first, _, err := runIn(t, f, projectOf(t, f, map[string]string{"dst": head + c.before}))
			succeeded(t, first, err)
			restate(f, "(9, N'west', 90)")

			dir := projectOf(t, f, map[string]string{"dst": head + c.after})
			blocked, _, err := runIn(t, f, dir)
			failedPipeline(t, blocked, err, c.code)

			if p := planned(t, planRefresh(t, f, dir), "dst"); p.Action == nil || *p.Action != c.action || *p.TargetRows != 3 {
				t.Errorf("the plan: %+v (block %+v)", p, p.Block)
			}
			result, _, err := refresh(t, f, dir)
			if got := summary(succeeded(t, result, err)); got != c.summary {
				t.Errorf("change summary = %s, want %s", got, c.summary)
			}
			if !discarded(t, f, result.RunID, "dst") {
				t.Error("the pipeline run is not recorded as discarding the target's rows")
			}
			if got := held(f, "dst"); !reflect.DeepEqual(got, []string{"9 west 90"}) {
				t.Errorf("the target holds %q, want exactly the extract", got)
			}
			if strategy, groupBy := recordedTarget(t, f); strategy != c.strategy || groupBy != c.groupBy {
				t.Errorf("the target is recorded with strategy %s and grouping columns %s, want %s and %s", strategy, groupBy, c.strategy, c.groupBy)
			}
			// A run without the flag is no longer stopped.
			next, _, err := runIn(t, f, dir)
			succeeded(t, next, err)
		})
	}
}

// On a full pipeline the flag changes nothing, and it has no effect on a
// first run: there is nothing to discard.
func TestAFullRefreshChangesNothingOnAFullPipelineOrAFirstRun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10), (2, N'north', 20)")
	dir := projectOf(t, f, map[string]string{
		"a": appendPipeline(f, "src", "a"), "g": groupReplacePipeline(f, "src", "g", "period"), "w": fullPipeline(f, "src", "w"),
	})

	plan := planRefresh(t, f, dir)
	for _, name := range []string{"a", "g", "w"} {
		if p := planned(t, plan, name); p.Action == nil || *p.Action != engine.ActionCreateTable || !p.FirstRun {
			t.Errorf("the plan of %s: %+v", name, p)
		}
	}
	first, _, err := refresh(t, f, dir)
	if err != nil || outcomes(first) != "a:succeeded g:succeeded w:succeeded" {
		t.Fatalf("the first run: %s, %v", outcomes(first), err)
	}
	for _, name := range []string{"a", "g", "w"} {
		if discarded(t, f, first.RunID, name) {
			t.Errorf("the first run of %s is recorded as discarding", name)
		}
		if got := held(f, name); len(got) != 2 {
			t.Errorf("%s holds %q", name, got)
		}
	}

	// The full pipeline's later run is the one it takes without the flag.
	before := objectID(t, f, "w")
	if p := planned(t, planRefresh(t, f, dir), "w"); p.Action == nil || *p.Action != engine.ActionTruncateAndSwitch {
		t.Errorf("the plan of w: %+v", p)
	}
	second, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, FullRefresh: true, Select: []string{"w"}}, nil)
	if got := summary(succeeded(t, second, err)); got != "2 2 2 null" {
		t.Errorf("change summary = %s", got)
	}
	if objectID(t, f, "w") != before {
		t.Error("the full pipeline's table was replaced")
	}
}

// An empty extract under a full refresh fails as it does under full, with
// the target untouched; a first run is not a full refresh of anything.
func TestAnEmptyExtractUnderAFullRefreshFailsAndLeavesTheTarget(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10), (2, N'north', 20)")
	dir := projectOf(t, f, map[string]string{
		"a": appendPipeline(f, "src", "a"), "g": groupReplacePipeline(f, "src", "g", "period"),
		"w":     fullPipeline(f, "src", "w"),
		"empty": fullPipeline(f, "src", "empty") + "allow_empty: true\n",
	})
	first, _, err := runIn(t, f, dir)
	if err != nil || first.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("the first run: %s, %v", outcomes(first), err)
	}
	restate(f, "")

	result, _, err := refresh(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := outcomes(result), "a:empty_extract empty:succeeded g:empty_extract w:empty_extract"; got != want {
		t.Fatalf("outcomes %s, want %s", got, want)
	}
	for _, name := range []string{"a", "g", "w"} {
		if got := held(f, name); len(got) != 2 {
			t.Errorf("%s holds %q, want it untouched", name, got)
		}
		if exists(t, f, "scoot_load_"+name) {
			t.Errorf("the load table of %s is still there", name)
		}
	}
	if got := held(f, "empty"); len(got) != 0 {
		t.Errorf("the full pipeline that allows an empty extract holds %q", got)
	}
	for _, p := range result.Pipelines {
		if p.Pipeline == "a" && (!strings.Contains(p.Error.Message, "full refresh") || !strings.Contains(p.Error.Message, "2 rows")) {
			t.Errorf("the message does not say the full refresh would have left nothing of the 2 rows: %s", p.Error.Message)
		}
	}

	// A first run under the flag with an empty extract creates the empty
	// target, as any first run of an append pipeline does.
	fresh := projectOf(t, f, map[string]string{"new": appendPipeline(f, "src", "new")})
	created, _, err := refresh(t, f, fresh)
	if got := summary(succeeded(t, created, err)); got != "0 0 0 null" {
		t.Errorf("the first run: %s", got)
	}
}

// A protected pipeline is skipped by a full refresh: its target keeps its
// rows, the skip is recorded, and a run that skipped everything succeeded.
func TestAFullRefreshSkipsAProtectedPipeline(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10), (2, N'north', 20)")
	dir := projectOf(t, f, map[string]string{
		"hist": appendPipeline(f, "src", "hist") + "protected: true\n",
		"kept": fullPipeline(f, "src", "kept") + "protected: true\n",
	})

	// Its first run is not affected, flag or no flag.
	if p := planned(t, planRefresh(t, f, dir), "hist"); p.Action == nil || *p.Action != engine.ActionCreateTable || p.Skip != nil {
		t.Errorf("the plan of the first run: %+v", p)
	}
	first, _, err := refresh(t, f, dir)
	if err != nil || outcomes(first) != "hist:succeeded kept:succeeded" {
		t.Fatalf("the first run: %s, %v", outcomes(first), err)
	}
	restate(f, "(3, N'south', 30)")

	plan := planRefresh(t, f, dir)
	if plan.Summary.Skipped != 2 || plan.Summary.Blocked != 0 || plan.Summary.WouldRun != 0 {
		t.Errorf("the plan's summary: %+v", plan.Summary)
	}
	planEntry := planned(t, plan, "hist")
	if planEntry.Outcome != engine.PlanSkipped || planEntry.Skip == nil || planEntry.Skip.Code != engine.SkipProtected ||
		planEntry.Action != nil || planEntry.TargetRows == nil || *planEntry.TargetRows != 2 {
		t.Errorf("the plan: %+v (skip %+v)", planEntry, planEntry.Skip)
	}

	result, sink, err := refresh(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != engine.OutcomeSucceeded || result.Counts != (engine.RunCounts{Skipped: 2}) {
		t.Errorf("outcome %s, counts %+v; want a succeeded run of two skipped pipelines", result.Outcome, result.Counts)
	}
	for _, p := range result.Pipelines {
		if p.Outcome == nil || *p.Outcome != engine.OutcomeSkipped || p.Skip == nil || p.Skip.Code != engine.SkipProtected || p.Error != nil || p.RowsExtracted != nil {
			t.Errorf("%s: outcome %v, skip %+v, error %+v, extracted %v", p.Pipeline, p.Outcome, p.Skip, p.Error, p.RowsExtracted)
			continue
		}
		rows := f.Query("SELECT outcome, skip_reason, finished_at, discarded FROM _scoot.pipeline_runs WHERE run_id = N'" + result.RunID + "' AND pipeline = N'" + p.Pipeline + "'")
		if len(rows) != 1 || mssql.String(rows[0][0]) != "skipped" || mssql.String(rows[0][1]) != p.Skip.Message || mssql.Null(rows[0][2]) || !mssql.Null(rows[0][3]) {
			t.Errorf("the pipeline_runs row of %s: %v", p.Pipeline, rows)
		}
		if got := held(f, p.Pipeline); !reflect.DeepEqual(got, []string{"1 north 10", "2 north 20"}) {
			t.Errorf("%s holds %q, want the rows it held", p.Pipeline, got)
		}
		if exists(t, f, "scoot_load_"+p.Pipeline) {
			t.Errorf("a load table was made for %s", p.Pipeline)
		}
	}
	if hist := result.Pipelines[0]; hist.Skip != nil && hist.Skip.Message != planEntry.Skip.Message {
		t.Errorf("run and plan say different things:\n run: %s\nplan: %s", hist.Skip.Message, planEntry.Skip.Message)
	}
	if got := mssql.String(one(t, f, "SELECT outcome FROM _scoot.runs WHERE run_id = N'"+result.RunID+"'")); got != "succeeded" {
		t.Errorf("the run is recorded as %s", got)
	}
	for _, ev := range sink.list {
		if ev.Event == engine.EventPipelineFinished && (ev.Level != engine.LevelInfo || !strings.HasPrefix(ev.Message, "skipped: ") || !strings.Contains(ev.Message, "protected")) {
			t.Errorf("the closing line of a skipped pipeline: %s %s", ev.Level, ev.Message)
		}
		if ev.Stage != nil {
			t.Errorf("a skipped pipeline ran a stage: %s", *ev.Stage)
		}
	}
	// The target's record still names the run that last loaded it.
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM _scoot.targets WHERE project = N'"+f.Project+"' AND last_success_run_id = N'"+first.RunID+"'")); n != 2 {
		t.Errorf("%d targets still name the first run, want 2", n)
	}

	// Without the flag it runs as any other.
	plain, _, err := runIn(t, f, dir)
	if err != nil || outcomes(plain) != "hist:succeeded kept:succeeded" {
		t.Errorf("without the flag: %s, %v", outcomes(plain), err)
	}
}

// A protected pipeline that a changed strategy, changed grouping columns, a
// changed key or a definition change stops stays failed under a full refresh: only taking
// the protection off lets one clear it.
func TestAProtectedPipelineBlockedByAChangeStaysFailedUnderAFullRefresh(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, before, after string
		alter               string
		code                engine.PipelineErrorCode
	}{
		{"a changed strategy", "strategy: full\n", "strategy: append\n", "", engine.BlockStrategyChanged},
		{"changed grouping columns", "strategy: group_replace\ngroup_by: [period]\n", "strategy: group_replace\ngroup_by: [region]\n", "", engine.BlockGroupByChanged},
		{"a changed key", "strategy: merge\nkey: [period]\n", "strategy: merge\nkey: [period, region]\n", "", engine.BlockKeyChanged},
		{"a definition change", "strategy: append\n", "strategy: append\n", "ALTER COLUMN amount bigint NOT NULL", engine.BlockDefinitionChangeNeedsFullRefresh},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			sales(f, "(1, N'north', 10), (2, N'north', 20)")
			head := "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("dst") + "\nprotected: true\n"
			first, _, err := runIn(t, f, projectOf(t, f, map[string]string{"dst": head + c.before}))
			succeeded(t, first, err)
			if c.alter != "" {
				f.Exec("ALTER TABLE " + f.Table("src") + " " + c.alter)
			}

			dir := projectOf(t, f, map[string]string{"dst": head + c.after})
			blocked := blockedBy(t, planRefresh(t, f, dir), "dst", c.code)
			result, _, err := refresh(t, f, dir)
			p := failedPipeline(t, result, err, c.code)
			if p.Error.Message != blocked.Block.Message {
				t.Errorf("run and plan say different things:\n run: %s\nplan: %s", p.Error.Message, blocked.Block.Message)
			}
			for _, text := range []string{"protected", "--full-refresh", "2 rows"} {
				if !strings.Contains(p.Error.Message, text) {
					t.Errorf("the message does not say %q: %s", text, p.Error.Message)
				}
			}
			if outcome, _, _ := recorded(t, f, result.RunID, "dst"); outcome != "failed" {
				t.Errorf("the pipeline run is recorded as %s", outcome)
			}
			if got := held(f, "dst"); len(got) != 2 {
				t.Errorf("the target changed: %q", got)
			}

			// With the protection off, the full refresh clears it.
			open := strings.Replace(head, "protected: true\n", "", 1)
			cleared, _, err := refresh(t, f, projectOf(t, f, map[string]string{"dst": open + c.after}))
			succeeded(t, cleared, err)
		})
	}
}
