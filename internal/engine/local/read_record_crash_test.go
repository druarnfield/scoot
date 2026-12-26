//go:build scoot_stagepoints

package local_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A pipeline run that fails or is interrupted keeps where its read started and
// why, in whichever stage, and has no end.
func TestCrashAPipelineRunThatDoesNotSucceedKeepsTheStartOfItsRead(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'a', '2026-01-02')")
	dir := projectOf(t, f, map[string]string{"p": watermarkPipeline(f, "src", "dst", "changed_at")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	const want = "from 2026-01-02 00:00:00.000000 to null: record"
	check := func(stage, runID string) {
		t.Helper()
		if got := readShown(t, f, dir, runID, "p"); got != want {
			t.Errorf("failed in %s: recorded %q, want %q", stage, got, want)
		}
	}
	for point, code := range map[engine.StagePoint]engine.PipelineErrorCode{
		engine.StagePointAfterStaging: engine.FailExtractFailed,
		engine.StagePointAfterLoad:    engine.FailLoadFailed,
		engine.StagePointBeforeCommit: engine.FailApplyFailed,
	} {
		result, _, err := runAt(t, f, dir, func(_ context.Context, at engine.StagePointReached) error {
			if at.Point == point {
				return fmt.Errorf("injected at %s", at.Point)
			}
			return nil
		})
		failedPipeline(t, result, err, code)
		check(string(point), result.RunID)
	}

	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (NULL, N'a', '2026-01-03')")
	result, _, err := runIn(t, f, dir)
	failedPipeline(t, result, err, engine.FailCheckFailed)
	check("check", result.RunID)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sink := &events{}
	var eng engine.Engine = local.New(engine.Options{
		LookupEnv: env(f.Env()), Sink: sink, MinLevel: engine.LevelInfo,
		StagePoints: engine.StagePoints{Reached: func(context.Context, engine.StagePointReached) error {
			cancel()
			return context.Canceled
		}},
	})
	result, err = eng.Run(ctx, engine.RunRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomes(result); got != "p:interrupted" {
		t.Fatalf("the cancelled run: %s", got)
	}
	check("an interrupted run", result.RunID)
}
