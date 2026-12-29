//go:build scoot_stagepoints

package local_test

// A scoot process killed while its pipeline run reads data files (the fix
// pass of file sources spec #394): the target and the list of loaded files
// change together or not at all, so the run after it neither passes a file
// over nor loads one twice. Every file is generated here, under made-up
// names.

import (
	"strings"
	"syscall"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestCrashAFileRunKilledAboutItsCommitNeitherPassesAFileOverNorLoadsItTwice(t *testing.T) {
	if _, have := testdb.MSSQL(""); !have {
		t.Skip("needs the test databases")
	}
	bin := scootBinary(t)
	for name, strategy := range map[string]string{"append": "append", "merge": "merge\nkey: [order_no]"} {
		for _, point := range engine.StagePointList {
			t.Run(name+"/"+string(point), func(t *testing.T) {
				t.Parallel()
				f := testdb.New(t)
				s := newDrop(t, f, "in/orders-*.csv", strategy)
				s.put(t, "in/orders-1.csv", mondayOrders)
				firstRun := first(s.run(t))
				loaded(t, firstRun)
				s.put(t, "in/orders-2.csv", tuesdayOrders)

				r := signalWith(t, bin, f, s.vars, s.dir, point, syscall.SIGKILL)
				if ws, ok := r.state.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != syscall.SIGKILL {
					t.Fatalf("the process ended as %s, want killed:\n%s", r.state, r.stderr)
				}
				// Until the commit the dead run left the target and the list
				// as they were; after it both hold the new file.
				target, list := "A-0001 A-0002", []string{loadedLine("in/orders-1.csv", mondayOrders, 2, "this run")}
				if point == engine.StagePointAfterCommit {
					target = "A-0001 A-0002 A-0003"
					list = append(list, loadedLine("in/orders-2.csv", tuesdayOrders, 1, "an earlier run"))
				}
				if got := s.orderNumbers(t); got != target {
					t.Errorf("the killed run left the target holding %s, want %s", got, target)
				}
				sameLines(t, "the killed run left the list as", s.list(t, firstRun.RunID), list)

				// The next run loads what is not loaded, once.
				next := first(s.run(t))
				loaded(t, next)
				if got, want := s.orderNumbers(t), "A-0001 A-0002 A-0003"; got != want {
					t.Errorf("after the next run the target holds %s, want %s: each file's rows once", got, want)
				}
				second := "an earlier run"
				if point != engine.StagePointAfterCommit {
					second = "this run"
				}
				sameLines(t, "after the next run the list is", s.list(t, next.RunID), []string{
					loadedLine("in/orders-1.csv", mondayOrders, 2, "an earlier run"),
					loadedLine("in/orders-2.csv", tuesdayOrders, 1, second),
				})
				// And the one after that has nothing to do.
				if p := loaded(t, first(s.run(t))); p.RowsInserted != nil && *p.RowsInserted != 0 {
					t.Errorf("a third run inserted %d rows, want none", *p.RowsInserted)
				}
			})
		}
	}
}

// Killed when its file set is fetched and no row is read, a run leaves its
// copies on disk and nothing else. The next run fetches the files again,
// loads each once, and removes the copies the dead process left.
func TestCrashAFileRunKilledOnceItsFilesAreFetchedLeavesOnlyCopiesThatTheNextRunRemoves(t *testing.T) {
	if _, have := testdb.MSSQL(""); !have {
		t.Skip("needs the test databases")
	}
	bin := scootBinary(t)
	for name, strategy := range map[string]string{"append": "append", "merge": "merge\nkey: [order_no]"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRemote(t, "in/orders-*.csv", strategy)
			r.put(t, "in/orders-1.csv", mondayOrders, monday)
			firstRun := first(r.run(t))
			loaded(t, firstRun)
			r.put(t, "in/orders-2.csv", tuesdayOrders, tuesday)

			killed := signalWith(t, bin, r.f, r.vars, r.dir, engine.StagePointFilesFetched, syscall.SIGKILL)
			if ws, ok := killed.state.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != syscall.SIGKILL {
				t.Fatalf("the process ended as %s, want killed:\n%s", killed.state, killed.stderr)
			}
			left := r.copies(t)
			if len(left) != 2 || !strings.HasSuffix(left[1], fileSHA(tuesdayOrders)) {
				t.Errorf("the killed run left the copies %v, want its folder and the one new file it fetched", left)
			}
			if got, want := r.orderNumbers(t), "A-0001 A-0002"; got != want {
				t.Errorf("the killed run left the target holding %s, want %s", got, want)
			}
			sameLines(t, "the killed run left the list as", r.list(t, firstRun.RunID), []string{loadedLine("in/orders-1.csv", mondayOrders, 2, "this run")})

			next := first(r.run(t))
			loaded(t, next)
			if got, want := r.orderNumbers(t), "A-0001 A-0002 A-0003"; got != want {
				t.Errorf("after the next run the target holds %s, want %s: each file's rows once", got, want)
			}
			sameLines(t, "after the next run the list is", r.list(t, next.RunID), []string{
				loadedLine("in/orders-1.csv", mondayOrders, 2, "an earlier run"),
				loadedLine("in/orders-2.csv", tuesdayOrders, 1, "this run"),
			})
			if left := r.copies(t); len(left) != 0 {
				t.Errorf("after the next run these fetched copies are left: %v", left)
			}
		})
	}
}
