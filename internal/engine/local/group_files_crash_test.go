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
	groupsCrash{
		change: func(t *testing.T, s share) {
			s.remove(t, "sales-2026-01_a.csv")
			s.put(t, "sales-2026-01_c.csv", sold("D-1,5"))
		},
		loads:     true,
		heldAfter: "B-1:3 C-1:4 D-1:5",
		listAfter: "sales-2026-01_b.csv=1 sales-2026-01_c.csv=1 sales-2026-02_a.csv=1",
	}.run(t)
}

// A file that holds no row now takes its old rows out in the commit that
// records it with none, beside a group that is replaced and where the extract
// is empty and nothing is loaded.
func TestCrashAFileThatHoldsNoRowLeavesTheTargetAndTheListAsOne(t *testing.T) {
	t.Parallel()
	t.Run("beside a group that is replaced", func(t *testing.T) {
		t.Parallel()
		groupsCrash{
			change: func(t *testing.T, s share) {
				s.put(t, "sales-2026-01_a.csv", sold("A-1,10"))
				s.put(t, "sales-2026-02_a.csv", sold())
			},
			loads:     true,
			heldAfter: "A-1:10 B-1:3",
			listAfter: "sales-2026-01_a.csv=1 sales-2026-01_b.csv=1 sales-2026-02_a.csv=0",
		}.run(t)
	})
	t.Run("alone", func(t *testing.T) {
		t.Parallel()
		groupsCrash{
			change:    func(t *testing.T, s share) { s.put(t, "sales-2026-02_a.csv", sold()) },
			heldAfter: "A-1:1 A-2:2 B-1:3",
			listAfter: "sales-2026-01_a.csv=2 sales-2026-01_b.csv=1 sales-2026-02_a.csv=0",
		}.run(t)
	})
}

// groupsCrash is one change of the files of a group replace pipeline, whose
// run is ended at each point: what the target holds and what the list is once
// the run has committed.
type groupsCrash struct {
	change func(*testing.T, share)
	// loads says the extract has a row, so that there is a load to end after.
	loads                bool
	heldAfter, listAfter string
}

func (c groupsCrash) run(t *testing.T) {
	const (
		heldBefore = "A-1:1 A-2:2 B-1:3 C-1:4"
		listBefore = "sales-2026-01_a.csv=2 sales-2026-01_b.csv=1 sales-2026-02_a.csv=1"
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
		if tc.point == engine.StagePointAfterLoad && !c.loads {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			s := newGroups(t, f, "sales-{month}_*.csv", "[month]", byMonthDate)
			s.put(t, "sales-2026-01_a.csv", sold("A-1,1", "A-2,2"))
			s.put(t, "sales-2026-01_b.csv", sold("B-1,3"))
			s.put(t, "sales-2026-02_a.csv", sold("C-1,4"))
			loaded(t, first(s.run(t)))
			c.change(t, s)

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
				theyAre(t, "the target holds", s.salesHeld(), c.heldAfter)
				theyAre(t, "the list is", s.recorded(""), c.listAfter)
				s.wouldRead(t, "; 3 loaded")
				return
			}
			fileRunFailed(t, result, engine.FailApplyFailed)
			theyAre(t, "the target holds", s.salesHeld(), heldBefore)
			theyAre(t, "the list is", s.recorded(""), listBefore)
			// Run again, the change is made whole and once.
			loaded(t, first(s.run(t)))
			theyAre(t, "after the next run the target holds", s.salesHeld(), c.heldAfter)
			theyAre(t, "after the next run the list is", s.recorded(""), c.listAfter)
		})
	}
}
