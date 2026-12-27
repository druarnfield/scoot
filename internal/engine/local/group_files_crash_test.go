//go:build scoot_stagepoints

package local_test

import (
	"context"
	"errors"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A group read again without a file that is gone changes the target and the
// list in one commit: the gone file's rows and its record leave together, and
// the group's other files are recorded with their rows, or nothing is.
func TestCrashAGroupReadAgainLeavesTheTargetAndTheListAsOne(t *testing.T) {
	t.Parallel()
	const (
		heldBefore, heldAfter = "A-1:1 A-2:2 B-1:3 C-1:4", "B-1:3 C-1:4 D-1:5"
		listBefore, listAfter = "sales-2026-01_a.csv=2 sales-2026-01_b.csv=1 sales-2026-02_a.csv=1", "sales-2026-01_b.csv=1 sales-2026-01_c.csv=1 sales-2026-02_a.csv=1"
	)
	for name, tc := range map[string]struct {
		point engine.StagePoint
		// kill says the server ends the control connection there; without it
		// the point answers with an error.
		kill      bool
		committed bool
	}{
		"killed after the load":      {engine.StagePointAfterLoad, true, false},
		"killed before the commit":   {engine.StagePointBeforeCommit, true, false},
		"an error before the commit": {engine.StagePointBeforeCommit, false, false},
		"a commit with no answer":    {engine.StagePointAfterCommit, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			s := newGroups(t, f, "sales-{month}_*.csv", "[month]", byMonthDate)
			s.put(t, "sales-2026-01_a.csv", sold("A-1,1", "A-2,2"))
			s.put(t, "sales-2026-01_b.csv", sold("B-1,3"))
			s.put(t, "sales-2026-02_a.csv", sold("C-1,4"))
			loaded(t, first(s.run(t)))
			s.remove(t, "sales-2026-01_a.csv")
			s.put(t, "sales-2026-01_c.csv", sold("D-1,5"))

			killer, reached := &sessionKiller{f: f}, 0
			result, err := local.New(engine.Options{LookupEnv: env(s.vars), StagePoints: engine.StagePoints{
				Reached: func(_ context.Context, at engine.StagePointReached) error {
					killer.note(at)
					if at.Point != tc.point {
						return nil
					}
					reached++
					if !tc.kill {
						return errors.New("injected")
					}
					if !killer.kill() {
						t.Error("the control connection was not killed: the test proves nothing")
					}
					return nil
				},
			}}).Run(within(t), engine.RunRequest{ProjectDir: s.dir})
			if err != nil {
				t.Fatal(err)
			}
			if reached != 1 {
				t.Fatalf("the stage point was reached %d times, want once: %s", reached, reasons(result))
			}
			if tc.committed {
				loaded(t, result)
				theyAre(t, "the target holds", s.salesHeld(), heldAfter)
				theyAre(t, "the list is", s.recorded(""), listAfter)
				s.wouldRead(t, "; 3 loaded")
				return
			}
			fileRunFailed(t, result, engine.FailApplyFailed)
			theyAre(t, "the target holds", s.salesHeld(), heldBefore)
			theyAre(t, "the list is", s.recorded(""), listBefore)
			// Run again, the change is made whole and once.
			loaded(t, first(s.run(t)))
			theyAre(t, "after the next run the target holds", s.salesHeld(), heldAfter)
			theyAre(t, "after the next run the list is", s.recorded(""), listAfter)
		})
	}
}
