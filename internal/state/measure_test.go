package state_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The two measurements behind the run record's indexes. They are run by hand,
// through `make measure-run-record`, and skip themselves otherwise. How to
// read them, and the figures the indexes were chosen by, are in
// docs/maintainers/run-record-indexes.md.

// measuredRuns is how many runs the measured run record holds.
func measuredRuns(t *testing.T) int {
	t.Helper()
	runs, _ := strconv.Atoi(os.Getenv("SCOOT_MEASURE_RUNS"))
	if runs <= 0 {
		t.Skip("a measurement: set SCOOT_MEASURE_RUNS to how many runs the run record holds, 100000 for the figures in the docs")
	}
	return runs
}

// TestMeasureTheMigrationOfARunRecord measures how long migrating a large run
// record of version 1 takes: the statements of Migrate, three times over.
func TestMeasureTheMigrationOfARunRecord(t *testing.T) {
	runs := measuredRuns(t)
	ctx := context.Background()
	d := grownRunRecord(t, runs)
	name := sqltext.Bracket(d.Database())
	exec := func(tsql string) {
		t.Helper()
		if _, err := d.Exec(ctx, tsql); err != nil {
			t.Fatal(err)
		}
	}
	// A new database logs as little as one in SIMPLE recovery until its first
	// backup.
	exec("ALTER DATABASE " + name + " SET RECOVERY FULL; BACKUP DATABASE " + name + " TO DISK = N'NUL'")
	t.Logf("before: %s", recordSize(t, d))
	const rounds = 3
	var took []time.Duration
	for round := range rounds {
		// Each round finds a small log, and none of the database in memory:
		// taking it offline empties that.
		exec("BACKUP LOG " + name + " TO DISK = N'NUL'; CHECKPOINT; DBCC SHRINKFILE (2, 8) WITH NO_INFOMSGS")
		exec("USE master; ALTER DATABASE " + name + " SET OFFLINE WITH ROLLBACK IMMEDIATE; ALTER DATABASE " + name + " SET ONLINE; USE " + name)
		cfg, _ := testdb.MSSQL(d.Database())
		scoot, err := mssql.Connect(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		tx, err := scoot.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		began := time.Now()
		if _, err = state.Migrate(ctx, tx, time.Minute); err == nil && round == rounds-1 {
			err = tx.Commit(ctx)
		}
		took = append(took, time.Since(began))
		tx.Rollback()
		scoot.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("after: %s", recordSize(t, d))
	t.Logf("migrating %d runs: %s", runs, spread(took))
}

// TestMeasureTheRunRecordsQueries measures each query of the run record, and
// what a run and pruning write, with the indexes and then without them.
func TestMeasureTheRunRecordsQueries(t *testing.T) {
	runs := measuredRuns(t)
	ctx := context.Background()
	d := grownRunRecord(t, runs)
	if err := migrate(t, d); err != nil {
		t.Fatal(err)
	}
	query := func(tsql string) [][]any {
		t.Helper()
		rows, err := d.Query(ctx, tsql)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	newest := query("SELECT TOP (1) run_id, run_key FROM _scoot.runs WHERE run_key IS NOT NULL AND project = " +
		sqltext.NString(grownProject) + " AND environment = " + sqltext.NString(grownEnvironment) + " ORDER BY started_at DESC")[0]
	runID, runKey := mssql.String(newest[0]), mssql.String(newest[1])
	scoot := d.Server()
	records := state.WithLockWait(scoot, time.Minute)

	written := 0
	type measured struct {
		name string
		turn func() error
		// ready is what a turn needs and is not timed.
		ready func() error
	}
	var batches []state.PruneBatch
	all := []measured{
		{name: "marking dead runs", turn: func() error {
			_, err := state.MarkDeadRunsInterrupted(ctx, records, grownProject, grownEnvironment)
			return err
		}},
		{name: "the run key's check", turn: func() error {
			found, err := state.SucceededUnder(ctx, records, grownProject, grownEnvironment, runKey)
			if err == nil && len(found) == 0 {
				err = fmt.Errorf("no pipeline succeeded under %s", runKey)
			}
			return err
		}},
		{name: "status", turn: func() error {
			_, err := state.Latest(ctx, scoot, grownProject, grownEnvironment)
			return err
		}},
		{name: "status --run", turn: func() error {
			_, _, err := state.ReadRun(ctx, scoot, grownProject, grownEnvironment, runID)
			return err
		}},
		{name: "status --runs", turn: func() error {
			_, err := state.RecentRuns(ctx, scoot, grownProject, grownEnvironment, engine.DefaultStatusLimit)
			return err
		}},
		{name: "status --history", turn: func() error {
			_, err := state.ReadPipelineRuns(ctx, scoot, grownProject, grownEnvironment, grownPipeline, engine.DefaultStatusLimit)
			return err
		}},
		{name: "finding what to prune", turn: func() error {
			_, _, err := state.FindPrunable(ctx, scoot, grownProject, grownEnvironment, 365)
			return err
		}},
		{name: "pruning one batch", ready: func() (err error) {
			batches, _, err = state.FindPrunable(ctx, scoot, grownProject, grownEnvironment, 365)
			if err == nil && len(batches) == 0 {
				err = errors.New("nothing is left to prune: measure at least 30000 runs")
			}
			return err
		}, turn: func() error {
			tx, err := scoot.Begin(ctx)
			if err != nil {
				return err
			}
			defer tx.Rollback()
			if _, err := state.Prune(ctx, tx, batches[0]); err != nil {
				return err
			}
			return tx.Commit(ctx)
		}},
		{name: "what a run of 20 pipelines writes", turn: func() error {
			written++
			return writeARun(ctx, records, fmt.Sprintf("ffffffff-ffff-7fff-8fff-%012d", written))
		}},
	}

	const turns = 11
	table := map[bool][]string{}
	for _, indexed := range []bool{true, false} {
		if !indexed {
			for _, index := range query(`SELECT name, OBJECT_NAME(object_id) FROM sys.indexes
WHERE object_id IN (OBJECT_ID(N'_scoot.runs'), OBJECT_ID(N'_scoot.pipeline_runs')) AND is_primary_key = 0`) {
				if _, err := d.Exec(ctx, "DROP INDEX "+sqltext.Bracket(mssql.String(index[0]))+" ON _scoot."+mssql.String(index[1])); err != nil {
					t.Fatal(err)
				}
			}
		}
		t.Log(recordSize(t, d))
		for _, m := range all {
			var took []time.Duration
			var pages int64
			// The first turn fills memory and makes the statistics, and is
			// not counted.
			for turn := range turns + 1 {
				if m.ready != nil {
					if err := m.ready(); err != nil {
						t.Fatalf("%s: %v", m.name, err)
					}
				}
				// Scoot sends most of these once a command: each turn
				// compiles its statements anew.
				if _, err := d.Exec(ctx, "ALTER DATABASE SCOPED CONFIGURATION CLEAR PROCEDURE_CACHE"); err != nil {
					t.Fatal(err)
				}
				began := time.Now()
				if err := m.turn(); err != nil {
					t.Fatalf("%s: %v", m.name, err)
				}
				if turn > 0 {
					took = append(took, time.Since(began))
				}
			}
			pages = mssql.Int(query(`SELECT COALESCE(SUM(s.total_logical_reads), 0)
FROM sys.dm_exec_query_stats AS s CROSS APPLY sys.dm_exec_plan_attributes(s.plan_handle) AS a CROSS APPLY sys.dm_exec_sql_text(s.sql_handle) AS x
WHERE a.attribute = N'dbid' AND a.value = DB_ID() AND x.text LIKE N'%[_]scoot.%' AND x.text NOT LIKE N'%dm_exec%'`)[0][0])
			table[indexed] = append(table[indexed], fmt.Sprintf("%s | %d", spread(took), pages))
		}
	}
	report := "| | With the indexes | Pages | Without | Pages |\n|---|---|---|---|---|\n"
	for i, m := range all {
		report += fmt.Sprintf("| %s | %s | %s |\n", m.name, table[true][i], table[false][i])
	}
	t.Logf("%d runs, %d turns of each:\n%s", runs, turns, report)
}

// writeARun writes what a run of 20 pipelines that succeed records, but for
// the target record.
func writeARun(ctx context.Context, r mssql.Executor, runID string) error {
	if _, err := state.StartRun(ctx, r, state.Run{ID: runID, Project: grownProject, Environment: grownEnvironment, EngineVersion: "dev", RunKey: runID}); err != nil {
		return err
	}
	for i := range 20 {
		p := state.PipelineRun{
			RunID: runID, Pipeline: fmt.Sprintf("load_customer_orders_1%d", i+10), Target: "warehouse.reporting.customer_orders", Strategy: "full",
			Declaration: state.Declaration{Fingerprint: strings.Repeat("a", 64), Source: "sales", SourceKind: "oracle", SourceObject: "SALES.ORDERS"},
		}
		if err := state.StartPipelineRun(ctx, r, p); err != nil {
			return err
		}
		if err := state.Succeed(ctx, r, runID, p.Pipeline, state.Success{RowsExtracted: 1000, RowsInserted: 1000}); err != nil {
			return err
		}
	}
	_, err := state.FinishRun(ctx, r, runID, engine.OutcomeSucceeded)
	return err
}

// recordSize is the rows and the size of each index of the run record, the
// tables themselves being their primary keys.
func recordSize(t *testing.T, d *testdb.OwnDatabase) string {
	t.Helper()
	rows, err := d.Query(context.Background(), `SELECT CONCAT(i.name, N': ', SUM(p.row_count), N' rows, ', SUM(p.used_page_count) / 128, N' MiB')
FROM sys.dm_db_partition_stats AS p JOIN sys.indexes AS i ON i.object_id = p.object_id AND i.index_id = p.index_id
WHERE p.object_id IN (OBJECT_ID(N'_scoot.runs'), OBJECT_ID(N'_scoot.pipeline_runs')) GROUP BY p.object_id, i.index_id, i.name ORDER BY p.object_id, i.index_id`)
	if err != nil {
		t.Fatal(err)
	}
	var sizes []string
	for _, row := range rows {
		sizes = append(sizes, mssql.String(row[0]))
	}
	return strings.Join(sizes, "; ")
}

// spread is the middle one of the times, and the least and the most.
func spread(took []time.Duration) string {
	slices.Sort(took)
	ms := func(d time.Duration) int64 { return d.Round(time.Millisecond).Milliseconds() }
	return fmt.Sprintf("%d ms (%d to %d)", ms(took[len(took)/2]), ms(took[0]), ms(took[len(took)-1]))
}
