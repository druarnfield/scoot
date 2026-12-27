//go:build scoot_stagepoints

package local_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/testdb"
)

// changesOfFiles are the two operations that write the list of loaded files
// outside a run, on a list that holds in/orders-1.csv beside a new
// in/orders-2.csv, with what each leaves.
var changesOfFiles = []struct {
	name, leaves string
	call         func(context.Context, engine.Engine, string) error
}{
	{"forget", "", func(ctx context.Context, eng engine.Engine, dir string) error {
		_, err := eng.ForgetFiles(ctx, engine.FilesChangeRequest{ProjectDir: dir, Pipeline: "orders", Files: []string{"in/orders-1.csv"}})
		return err
	}},
	{"accept", "in/orders-1.csv in/orders-2.csv (accepted)", func(ctx context.Context, eng engine.Engine, dir string) error {
		_, err := eng.AcceptFiles(ctx, engine.FilesChangeRequest{ProjectDir: dir, Pipeline: "orders", Files: []string{"in/orders-2.csv"}})
		return err
	}},
}

// filesProject is a project whose orders pipeline has loaded in/orders-1.csv
// and finds in/orders-2.csv new, in a database of its own.
func filesProject(t *testing.T) (share, *testdb.OwnDatabase) {
	t.Helper()
	f := testdb.New(t)
	s := share{f: f, root: t.TempDir(), vars: f.Env()}
	s.vars["SHARE_ROOT"] = s.root
	srv, dir := ownDatabase(t, f, map[string]string{
		"orders": "source: share\nfiles: in/orders-*.csv\nformat: csv\ntarget: dbo.orders\nstrategy: append\n" + ordersColumns,
	})
	s.dir = dir
	writeIn(t, s.dir, map[string]string{"sources/share.yaml": "type: local\nroot: {env: SHARE_ROOT}\n"})
	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	return s, srv
}

// changeHeldAt makes the change with a stage point that calls at, once, and
// returns what the operation did.
func (s share) changeHeldAt(t *testing.T, point engine.StagePoint, call func(context.Context, engine.Engine, string) error, at func(session int) error) error {
	t.Helper()
	reached := 0
	eng := local.New(engine.Options{LookupEnv: env(s.vars), StagePoints: engine.StagePoints{
		Reached: func(_ context.Context, r engine.StagePointReached) error {
			if r.Point != point {
				return nil
			}
			reached++
			return at(r.ControlSession)
		},
	}})
	err := call(within(t), eng, s.dir)
	if reached != 1 {
		t.Fatalf("the stage point %s was reached %d times, want once: %v", point, reached, err)
	}
	return err
}

const oneLoaded = "in/orders-1.csv"

func TestCrashAChangeOfTheLoadedFilesThatDiesBeforeItsCommitChangesNothing(t *testing.T) {
	t.Parallel()
	for _, change := range changesOfFiles {
		t.Run(change.name, func(t *testing.T) {
			t.Parallel()
			s, _ := filesProject(t)
			err := s.changeHeldAt(t, engine.StagePointBeforeCommit, change.call, func(session int) error {
				s.f.Exec(fmt.Sprintf("KILL %d", session))
				return nil
			})
			refusedWith(t, err, engine.CodeStateUnwritable)
			if got := namesOf(s.loadedFiles(t).Files); got != oneLoaded {
				t.Errorf("the list holds %q, want it as it was: %q", got, oneLoaded)
			}
			// Its lock went with it: made again, the change is whole.
			if err := change.call(within(t), s.engine(), s.dir); err != nil {
				t.Fatalf("made again: %v", err)
			}
			if got := namesOf(s.loadedFiles(t).Files); got != change.leaves {
				t.Errorf("made again, the list holds %q, want %q", got, change.leaves)
			}
		})
	}
}

func TestCrashAChangeOfTheLoadedFilesWhoseCommitGivesNoAnswerSaysWhereToLook(t *testing.T) {
	t.Parallel()
	for _, change := range changesOfFiles {
		t.Run(change.name, func(t *testing.T) {
			t.Parallel()
			s, _ := filesProject(t)
			err := s.changeHeldAt(t, engine.StagePointAfterCommit, change.call, func(int) error { return errors.New("the answer was lost") })
			if message := refusedWith(t, err, engine.CodeStateUnwritable); !strings.Contains(message, "may have landed or not") || !strings.Contains(message, "scoot files list orders") {
				t.Errorf("the error is %q, want it to say that the commit may have landed and where to look", message)
			}
			if got := namesOf(s.loadedFiles(t).Files); got != change.leaves {
				t.Errorf("the list holds %q, want what was committed: %q", got, change.leaves)
			}
		})
	}
}

// While the list is being changed no run of the target decides from it, and
// no migration changes the records.
func TestCrashARunAndAMigrationMeetAChangeOfTheLoadedFiles(t *testing.T) {
	t.Parallel()
	for _, change := range changesOfFiles {
		t.Run(change.name, func(t *testing.T) {
			t.Parallel()
			s, srv := filesProject(t)
			migrated := make(chan error, 1)
			err := s.changeHeldAt(t, engine.StagePointBeforeCommit, change.call, func(session int) error {
				fileRunFailed(t, first(s.run(t)), engine.FailTargetLockHeld)
				go func() {
					_, err := srv.Exec(context.Background(), newerMigration())
					migrated <- err
				}()
				if waitsBehind(s.f, int64(session)) == 0 {
					t.Error("the migration did not wait for the change")
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := <-migrated; err != nil {
				t.Fatalf("the migration: %v", err)
			}
			// A newer schema is refused by each, and nothing is changed.
			refusedWith(t, change.call(within(t), s.engine(), s.dir), engine.CodeStateSchemaNewer)
			undoMigration(t, srv)
			if got := namesOf(s.loadedFiles(t).Files); got != change.leaves {
				t.Errorf("the list holds %q, want %q", got, change.leaves)
			}
		})
	}
}
