package state_test

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// growRunRecord fills version 1's run record with made-up runs, evenly spread
// over the last three years: %[1]d of them, and about five pipeline runs for
// each.
//
// Five projects, the largest with two runs in five, each in two environments.
// One run in 24 is of all the project's 60 pipelines, under a run key, and
// one in 30 of those is a second try under the key of the one before. The
// others are of one to four pipelines, with no key. Of the pipeline runs 94 in
// 100 succeeded, 4 failed and 2 were skipped. The ten first pipeline names are
// in every project. Two runs of another project are still running.
const growRunRecord = `SET NOCOUNT ON;
DECLARE @runs int = %[1]d;
WITH ten AS (SELECT n FROM (VALUES (0),(1),(2),(3),(4),(5),(6),(7),(8),(9)) AS v (n)),
numbers AS (
	SELECT TOP (@runs) ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) AS n
	FROM ten a, ten b, ten c, ten d, ten e, ten f, ten g
), placed AS (
	SELECT n, CASE WHEN n %% 10 < 4 THEN 1 WHEN n %% 10 < 6 THEN 2 WHEN n %% 10 < 8 THEN 3 WHEN n %% 10 = 8 THEN 4 ELSE 5 END AS project,
		CASE WHEN (n / 10) %% 4 = 3 THEN N'test' ELSE N'prod' END AS environment,
		CASE WHEN (n / 40) %% 24 = 0 THEN 1 ELSE 0 END AS nightly,
		DATEADD(second, -CAST((@runs - n) * (94608000.0 / @runs) AS int), SYSUTCDATETIME()) AS started_at
	FROM numbers
)
SELECT n, project, environment, nightly, CAST(started_at AS datetime2(3)) AS started_at,
	CAST(STUFF(LOWER(CONVERT(char(12), CAST(DATEDIFF_BIG(ms, '1970-01-01', started_at) AS binary(6)), 2)), 9, 0, '-')
		+ '-7' + SUBSTRING(LOWER(CONVERT(char(36), NEWID())), 16, 21) AS nchar(36)) AS run_id,
	CASE WHEN nightly = 1 THEN CONCAT(N'scheduled__', CONVERT(nvarchar(10), started_at, 23), N'T02:00:00+00:00__', CASE WHEN n %% 30 = 0 THEN n - 10 ELSE n END) END AS run_key
INTO #grown FROM placed;
INSERT INTO _scoot.runs WITH (TABLOCK) (run_id, project, environment, engine_version, selectors, excludes, full_refresh, run_key, invoked_by, started_at, finished_at, outcome)
SELECT run_id, CONCAT(N'finance_reporting_', project), environment, N'0.1.0', CASE nightly WHEN 1 THEN N'[]' ELSE N'["tag:hourly"]' END, N'[]', 0, run_key,
	N'svc_scoot_load@worker-host-01', started_at, DATEADD(second, 60 + n %% 600, started_at), CASE WHEN n %% 25 = 0 THEN N'failed' ELSE N'succeeded' END
FROM #grown ORDER BY run_id;
SELECT TOP (60) CAST(ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) - 1 AS int) AS p INTO #pipelines FROM sys.all_columns;
WITH started AS (
	SELECT g.run_id, g.project, DATEADD(second, p.p, g.started_at) AS started_at,
		CASE WHEN p.p < 10 THEN p.p ELSE g.project * 100 + p.p END AS number, ABS(CHECKSUM(g.run_id, p.p)) %% 100 AS dice
	FROM #grown AS g JOIN #pipelines AS p ON g.nightly = 1 OR p.p %% 15 = g.n / 40 %% 15 AND p.p / 15 <= g.n %% 4
)
INSERT INTO _scoot.pipeline_runs WITH (TABLOCK) (run_id, pipeline, project, target, strategy, group_by, discarded, started_at, finished_at, outcome, skip_reason,
	extract_ms, check_ms, load_ms, apply_ms, rows_extracted, rows_inserted, rows_deleted, groups_replaced, error_code, error_message)
SELECT run_id, CONCAT(N'load_customer_orders_', RIGHT(1000 + number, 3)), CONCAT(N'finance_reporting_', project), CONCAT(N'warehouse.reporting.customer_orders_', number),
	CASE number %% 3 WHEN 0 THEN N'group_replace' WHEN 1 THEN N'full' ELSE N'append' END, CASE number %% 3 WHEN 0 THEN N'["month_start","region"]' END, CASE number %% 3 WHEN 1 THEN 1 ELSE 0 END,
	started_at, DATEADD(second, 1 + dice, started_at), CASE WHEN dice < 94 THEN N'succeeded' WHEN dice < 98 THEN N'failed' ELSE N'skipped' END,
	CASE WHEN dice >= 98 THEN N'already succeeded under the run key in an earlier run' END,
	1200 + dice, 40, 900, 60, 150000 + dice, 150000 + dice, 0, NULL,
	CASE WHEN dice BETWEEN 94 AND 97 THEN N'extract_failed' END,
	CASE WHEN dice BETWEEN 94 AND 97 THEN N'the source closed the connection while it was sending rows: ' + REPLICATE(N'more of the message ', 8) END
FROM started ORDER BY run_id, 2;
UPDATE _scoot.runs SET outcome = N'running', finished_at = NULL WHERE run_id IN (SELECT TOP (2) run_id FROM #grown WHERE project = 2 ORDER BY n DESC);
UPDATE pr SET outcome = N'running', finished_at = NULL FROM _scoot.pipeline_runs AS pr JOIN _scoot.runs AS r ON r.run_id = pr.run_id WHERE r.outcome = N'running';`

// The largest project of a grown run record, and a pipeline of its own.
const (
	grownProject     = "finance_reporting_1"
	grownEnvironment = "prod"
	grownPipeline    = "load_customer_orders_130"
)

// grownRunRecord makes a database whose state schema is at version 1 and
// whose run record has the given number of runs. It is not migrated.
func grownRunRecord(t *testing.T, runs int) *testdb.OwnDatabase {
	t.Helper()
	d := testdb.NewDatabase(t)
	for _, statement := range append(slices.Clone(state.Migrations[0]),
		"INSERT INTO _scoot.schema_version (version) VALUES (1)", fmt.Sprintf(growRunRecord, runs)) {
		if _, err := d.Exec(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

// An index costs every run's writes, so each has a query it serves, and
// docs/maintainers/run-record-indexes.md names both. SQL Server counts the
// reads of each index: a query that stops using its index fails here, and so
// does an index with no query. The data is made up; the times are measured by
// hand (measure_test.go).
func TestEachIndexOfTheRunRecordServesAQuery(t *testing.T) {
	t.Parallel()
	d := grownRunRecord(t, 4000)
	ctx := context.Background()
	if err := migrate(t, d); err != nil {
		t.Fatal(err)
	}
	rows, err := d.Query(ctx, "SELECT MAX(run_key) FROM _scoot.runs WHERE project = N'"+grownProject+"' AND environment = N'"+grownEnvironment+"'")
	if err != nil {
		t.Fatal(err)
	}
	runKey := mssql.String(rows[0][0])

	read := func() map[string]int64 {
		t.Helper()
		rows, err := d.Query(ctx, `SELECT i.name, COALESCE(u.user_seeks + u.user_scans, 0)
FROM sys.indexes AS i LEFT JOIN sys.dm_db_index_usage_stats AS u ON u.database_id = DB_ID() AND u.object_id = i.object_id AND u.index_id = i.index_id
WHERE i.object_id IN (OBJECT_ID(N'_scoot.runs'), OBJECT_ID(N'_scoot.pipeline_runs')) AND i.is_primary_key = 0`)
		if err != nil {
			t.Fatal(err)
		}
		reads := map[string]int64{}
		for _, row := range rows {
			reads[mssql.String(row[0])] = mssql.Int(row[1])
		}
		return reads
	}
	unserved := read()
	scoot := d.Server()
	for _, q := range []struct {
		query   string
		indexes []string
		send    func() error
	}{
		{"marking dead runs", []string{"ix_scoot_pipeline_runs_running", "ix_scoot_runs_running"}, func() error {
			_, err := state.MarkDeadRunsInterrupted(ctx, scoot, grownProject, grownEnvironment)
			return err
		}},
		{"the run key's check", []string{"ix_scoot_runs_run_key"}, func() error {
			_, err := state.SucceededUnder(ctx, scoot, grownProject, grownEnvironment, runKey)
			return err
		}},
		{"status", []string{"ix_scoot_pipeline_runs_pipeline"}, func() error {
			_, err := state.Latest(ctx, scoot, grownProject, grownEnvironment)
			return err
		}},
		{"status --runs", []string{"ix_scoot_runs_started_at"}, func() error {
			_, err := state.RecentRuns(ctx, scoot, grownProject, grownEnvironment, 20)
			return err
		}},
		{"status --history", []string{"ix_scoot_pipeline_runs_pipeline"}, func() error {
			_, err := state.ReadPipelineRuns(ctx, scoot, grownProject, grownEnvironment, grownPipeline, 20)
			return err
		}},
		{"finding what to prune", []string{"ix_scoot_pipeline_runs_pipeline"}, func() error {
			_, _, err := state.FindPrunable(ctx, scoot, grownProject, grownEnvironment, 365)
			return err
		}},
	} {
		before := read()
		if err := q.send(); err != nil {
			t.Fatalf("%s: %v", q.query, err)
		}
		after := read()
		for _, index := range q.indexes {
			if after[index] == before[index] {
				t.Errorf("%s does not read %s", q.query, index)
			}
			delete(unserved, index)
		}
	}
	if len(unserved) > 0 {
		t.Errorf("no query is named for %s: say which it serves, or leave it out", strings.Join(slices.Sorted(maps.Keys(unserved)), ", "))
	}
}

// A pipeline run records its outcome inside its control transaction: it takes
// its row of the table and then those of the indexes. What reads the run
// record meanwhile goes from an index to the table. Were it to hold the one
// while it waits for the other, the two would deadlock.
func TestReadingTheRunRecordNeverDeadlocksWithAPipelineRunThatRecordsItsOutcome(t *testing.T) {
	t.Parallel()
	// Large enough that the queries go through the indexes.
	d := grownRunRecord(t, 4000)
	if err := migrate(t, d); err != nil {
		t.Fatal(err)
	}
	scoot := d.Server()
	for i, c := range []struct {
		name string
		read func(context.Context) error
	}{
		{"status", func(ctx context.Context) error {
			latest, err := state.Latest(ctx, scoot, grownProject, grownEnvironment)
			if got := latest[grownPipeline].Outcome; err == nil && got != string(engine.OutcomeSucceeded) {
				err = fmt.Errorf("the latest pipeline run is %q, want it as the control transaction left it", got)
			}
			return err
		}},
		{"status --history", func(ctx context.Context) error {
			_, err := state.ReadPipelineRuns(ctx, scoot, grownProject, grownEnvironment, grownPipeline, 20)
			return err
		}},
		{"the run key's check", func(ctx context.Context) error {
			_, err := state.SucceededUnder(ctx, scoot, grownProject, grownEnvironment, "k")
			return err
		}},
		{"finding what to prune", func(ctx context.Context) error {
			_, _, err := state.FindPrunable(ctx, scoot, grownProject, grownEnvironment, 7)
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			runID := fmt.Sprintf("ffffffff-ffff-7fff-8fff-%012d", i)
			if _, err := state.StartRun(ctx, scoot, state.Run{ID: runID, Project: grownProject, Environment: grownEnvironment, EngineVersion: "dev", RunKey: "k"}); err != nil {
				t.Fatal(err)
			}
			if err := state.StartPipelineRun(ctx, scoot, state.PipelineRun{RunID: runID, Pipeline: grownPipeline, Target: "db.s.a", Strategy: "full"}); err != nil {
				t.Fatal(err)
			}
			control, err := scoot.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer control.Rollback()
			// The moment between the two: a change to a column no index has.
			if _, err := control.Exec(ctx, "UPDATE _scoot.pipeline_runs SET extract_ms = 1 WHERE run_id = N'"+runID+"'"); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- c.read(ctx) }()
			// Long enough for it to have come to the row and to wait there,
			// if it waits at all.
			time.Sleep(time.Second)
			if err := state.Succeed(ctx, control, runID, grownPipeline, state.Success{}); err != nil {
				t.Fatalf("the pipeline run could not record its outcome: %v", err)
			}
			if err := control.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Errorf("it failed beside the pipeline run: %v", err)
			}
		})
	}
}
