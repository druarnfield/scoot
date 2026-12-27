//go:build scoot_stagepoints

package local_test

import (
	"context"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/testdb"
)

// heldBeforeCommit runs the selected pipeline of a project and calls held
// while it stands inside its control transaction, its target changed and its
// records written, with the session id of that transaction.
func heldBeforeCommit(t *testing.T, f *testdb.Fixture, dir, pipeline string, held func(session int), more ...func(*engine.RunRequest)) (engine.RunResult, error) {
	t.Helper()
	reached := 0
	eng := local.New(engine.Options{LookupEnv: env(f.Env()), StagePoints: engine.StagePoints{
		Reached: func(_ context.Context, at engine.StagePointReached) error {
			if at.Point == engine.StagePointBeforeCommit {
				reached++
				held(at.ControlSession)
			}
			return nil
		},
	}})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	req := engine.RunRequest{ProjectDir: dir, Select: []string{pipeline}}
	for _, change := range more {
		change(&req)
	}
	result, err := eng.Run(ctx, req)
	if reached != 1 {
		for _, p := range result.Pipelines {
			if p.Error != nil {
				t.Logf("%s: %s", p.Pipeline, p.Error.Message)
			}
		}
		t.Fatalf("the stage point was reached %d times, want once: %s, %v", reached, outcomes(result), err)
	}
	return result, err
}

// A migration that comes while a pipeline run is in its control transaction
// waits for it, and both succeed: the records are written in the schema the
// engine knows, and the migration changes them after.
func TestCrashAMigrationWaitsForAPipelineRunInsideItsControlTransaction(t *testing.T) {
	t.Parallel()
	eachSnapshotSetting(t, func(t *testing.T, setting string) {
		f := testdb.New(t)
		f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, grp nvarchar(8) NOT NULL)")
		f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'a'), (2, N'b')")
		srv, dir := ownDatabase(t, f, strategyPipelines(f))
		setSnapshot(t, srv, setting)
		if first, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, nil); err != nil || first.Counts.Succeeded != len(strategies) {
			t.Fatalf("the first run: %s, %v", outcomes(first), err)
		}
		for _, extract := range []struct{ name, change string }{
			{"rows", "DELETE FROM " + f.Table("src") + "; INSERT INTO " + f.Table("src") + " VALUES (3, N'b'), (4, N'c')"},
			{"empty", "DELETE FROM " + f.Table("src")},
		} {
			f.Exec(extract.change)
			for _, run := range strategyRuns {
				strategy := pipelineOfRun(run)
				if extract.name == "empty" && strategy == "full" {
					continue // It fails as an empty extract first.
				}
				t.Run(extract.name+"/"+run, func(t *testing.T) {
					migrated := make(chan error, 1)
					result, err := heldBeforeCommit(t, f, dir, strategy, func(session int) {
						go func() {
							_, err := srv.Exec(context.Background(), newerMigration())
							migrated <- err
						}()
						if waitsBehind(f, int64(session)) == 0 {
							t.Error("the migration did not wait for the pipeline run")
						}
					}, sweeping(run))
					succeeded(t, result, err)
					if err := <-migrated; err != nil {
						t.Fatalf("the migration: %v", err)
					}
					undoMigration(t, srv)
					if got := targetRows(t, srv, strategy); got != changed[strategy] {
						t.Errorf("the target holds %q, want %q", got, changed[strategy])
					}
				})
			}
		}
	})
}

// A run that finds the state schema current takes nothing of the version that
// a live apply does not share: here one starts, loads and commits while
// another stands before its commit, and would time out if it waited for it.
//
// Both are first runs. A later run reads its target's row count, and that
// waits for a truncate and switch of any table in the database.
func TestCrashARunThatFindsTheSchemaCurrentStartsWhileAnotherRunIsApplying(t *testing.T) {
	t.Parallel()
	eachSnapshotSetting(t, func(t *testing.T, setting string) {
		f := testdb.New(t)
		srv, dir := threePipelines(t, f)
		setSnapshot(t, srv, setting)
		result, err := heldBeforeCommit(t, f, dir, "a", func(int) {
			second, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Select: []string{"b"}}, nil)
			if got := outcomes(second); err != nil || got != "b:succeeded" {
				t.Errorf("the second run: %s, %v", got, err)
			}
		})
		succeeded(t, result, err)
	})
}
