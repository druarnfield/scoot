//go:build scoot_stagepoints

package local_test

// A merge over data files that keeps the newest row of each key deletes from
// its load table the rows of which the target holds a newer one (issue #406).
// That is on the write path, so it is held to what a dead run leaves: failed
// at any stage point before the commit, the target and the list of loaded
// files are as they were and no table of the run is left, and the next run
// ends as a run that never failed would have.

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestCrashAFileMergeThatLeavesOutOlderRowsFailsCleanAtEveryStagePoint(t *testing.T) {
	const (
		newestFile = ordersHeader + "A-0001,5,1.00,yes,2026-11-02,\nA-0002,1,1.00,yes,2026-11-02,\n"
		lateFile   = ordersHeader + "A-0001,99,1.00,yes,2026-11-02,\nA-0009,4,1.00,yes,2026-11-02,\n"
		laterFile  = ordersHeader + "A-0002,3,1.00,yes,2026-11-02,\n"
	)
	for _, point := range engine.StagePointList {
		t.Run(string(point), func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			s := newDatedDrop(t, f, "watermark: day\nduplicate_keys: newest\n")
			s.put(t, "in/orders-2026-11-03.csv", newestFile)
			firstRun := first(s.run(t))
			loaded(t, firstRun)
			// An old file arrives late, beside a newer one.
			s.put(t, "in/orders-2026-11-01.csv", lateFile)
			s.put(t, "in/orders-2026-11-04.csv", laterFile)

			reached := 0
			eng := local.New(engine.Options{LookupEnv: env(s.vars), StagePoints: engine.StagePoints{
				Reached: func(_ context.Context, at engine.StagePointReached) error {
					if at.Point != point {
						return nil
					}
					reached++
					return fmt.Errorf("injected at %s", at.Point)
				},
			}})
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			result, err := eng.Run(ctx, engine.RunRequest{ProjectDir: s.dir})
			if reached != 1 {
				t.Fatalf("the stage point was reached %d times, want once (%v)", reached, err)
			}
			const merged = "A-0001=5 A-0002=3 A-0009=4"
			after := []string{
				loadedLine("in/orders-2026-11-01.csv", lateFile, 2, "this run"),
				loadedLine("in/orders-2026-11-03.csv", newestFile, 2, "an earlier run"),
				loadedLine("in/orders-2026-11-04.csv", laterFile, 1, "this run"),
			}
			if point == engine.StagePointAfterCommit {
				// The commit landed, and its row says so.
				loaded(t, result)
				if got := s.units(t); got != merged {
					t.Errorf("the target holds %s, want %s", got, merged)
				}
				sameLines(t, "the list is", s.list(t, result.RunID), after)
				return
			}
			if len(result.Pipelines) != 1 || result.Pipelines[0].Error == nil || !strings.Contains(result.Pipelines[0].Error.Message, "injected at "+string(point)) {
				t.Fatalf("the run: %s; want it failed by the injected error", reasons(result))
			}
			if got, want := s.units(t), "A-0001=5 A-0002=1"; got != want {
				t.Errorf("the failed run left the target with %s, want it as it was: %s", got, want)
			}
			sameLines(t, "after the failed run the list is", s.list(t, firstRun.RunID), []string{loadedLine("in/orders-2026-11-03.csv", newestFile, 2, "this run")})
			if left := f.Query("SELECT name FROM sys.tables WHERE name LIKE N'scoot[_]load[_]%' AND schema_id = SCHEMA_ID(N'" + f.Schema + "')"); len(left) != 0 {
				t.Errorf("the failed run left %d of its tables behind", len(left))
			}

			// The next run reads both files again, and leaves the old value out.
			again, evs := s.run(t)
			p := loaded(t, again)
			if *p.RowsExtracted != 3 || *p.RowsInserted != 2 {
				t.Errorf("the next run extracted %d rows and inserted %d, want 3 and 2", *p.RowsExtracted, *p.RowsInserted)
			}
			if got := s.units(t); got != merged {
				t.Errorf("the target holds %s, want %s", got, merged)
			}
			if got, want := closingLine(t, evs), "; left out 1 row whose key has a newer row in "; !strings.Contains(got, want) {
				t.Errorf("the closing line is %q, want it to say %q", got, want)
			}
			sameLines(t, "the list is", s.list(t, again.RunID), after)
		})
	}
}
