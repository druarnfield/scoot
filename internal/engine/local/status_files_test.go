package local_test

// status for a pipeline that reads data files (file sources spec #394,
// section 20; issue #410), tested at the engine interface: what the history
// says of the target's loaded files.

import (
	"context"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// history is the history status gives of the orders pipeline.
func (s share) history(t *testing.T) engine.PipelineHistory {
	t.Helper()
	result, err := local.New(engine.Options{LookupEnv: env(s.vars)}).Status(t.Context(), engine.StatusRequest{ProjectDir: s.dir, History: "orders"})
	if err != nil {
		t.Fatal(err)
	}
	return *result.History
}

// showsLoadedFiles checks what the history says of the loaded files, as
// JSON, but for the moment the newest was loaded, which is checked to be of
// this hour.
func (s share) showsLoadedFiles(t *testing.T, when, want string) {
	t.Helper()
	l := s.history(t).LoadedFiles
	if l != nil && l.Newest != nil {
		at, err := time.Parse(time.RFC3339, l.Newest.LoadedAt)
		if err != nil || time.Since(at).Abs() > time.Hour {
			t.Errorf("%s: loaded at %q, %v", when, l.Newest.LoadedAt, err)
		}
		l.Newest.LoadedAt = "T"
	}
	if got := asJSON(t, l); got != want {
		t.Errorf("%s: loaded files %s, want %s", when, got, want)
	}
}

func TestStatusHistoryShowsHowManyLoadedFilesATargetHasAndTheNewest(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.showsLoadedFiles(t, "before the first run", "null")

	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	first, _ := s.run(t)
	s.showsLoadedFiles(t, "after the first run", `{"files":2,"accepted":0,"newest":{"file_name":"in/orders-2.csv","loaded_at":"T","run_id":"`+first.RunID+`"}}`)

	// The newest is the last loaded, wherever its name sorts.
	s.put(t, "in/orders-0.csv", wednesdayOrders)
	second, _ := s.run(t)
	newest := `"newest":{"file_name":"in/orders-0.csv","loaded_at":"T","run_id":"` + second.RunID + `"}}`
	s.showsLoadedFiles(t, "after the second run", `{"files":3,"accepted":0,`+newest)

	// An accepted file is a loaded file that scoot did not load.
	s.put(t, "in/orders-3.csv", ordersHeader+"A-0007,1,1.00,yes,2026-11-05,\n")
	e := local.New(engine.Options{LookupEnv: env(s.vars)})
	change := engine.FilesChangeRequest{ProjectDir: s.dir, Pipeline: "orders", Files: []string{"in/orders-3.csv"}}
	if _, err := e.AcceptFiles(t.Context(), change); err != nil {
		t.Fatal(err)
	}
	s.showsLoadedFiles(t, "with a file accepted", `{"files":4,"accepted":1,`+newest)

	change.Files = []string{"in/orders-0.csv", "in/orders-1.csv", "in/orders-2.csv"}
	if _, err := e.ForgetFiles(t.Context(), change); err != nil {
		t.Fatal(err)
	}
	s.showsLoadedFiles(t, "with the accepted file alone", `{"files":1,"accepted":1,"newest":null}`)
	change.Files = []string{"in/orders-3.csv"}
	if _, err := e.ForgetFiles(t.Context(), change); err != nil {
		t.Fatal(err)
	}
	s.showsLoadedFiles(t, "with every file forgotten", `{"files":0,"accepted":0,"newest":null}`)
}

// A list can be written while the record beside it is not: by scoot files,
// or a run that only finds a listing moved. status waits for neither.
func TestStatusHistoryDoesNotWaitForTheListOfLoadedFiles(t *testing.T) {
	t.Parallel()
	eachSnapshotSetting(t, func(t *testing.T, setting string) {
		f := testdb.New(t)
		srv, dir := ownDatabase(t, f, map[string]string{
			"orders": "source: share\nfiles: in/orders-*.csv\nformat: csv\ntarget: dbo.orders\nstrategy: append\n" + ordersColumns,
		})
		writeIn(t, dir, map[string]string{"sources/share.yaml": "type: local\nroot: {env: SHARE_ROOT}\n"})
		s := share{f: f, dir: dir, root: t.TempDir(), vars: f.Env()}
		s.vars["SHARE_ROOT"] = s.root
		setSnapshot(t, srv, setting)
		s.put(t, "in/orders-1.csv", mondayOrders)
		s.run(t)

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		tx, err := srv.Server().Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		h := s.history(t)
		if err := state.RecordLoadedFiles(ctx, tx, f.Project, h.Target, "orders", "", state.FilesLoaded{Replace: true}); err != nil {
			t.Fatal(err)
		}

		started := time.Now()
		h = s.history(t)
		if waited := time.Since(started); waited > 30*time.Second {
			t.Errorf("status took %s", waited)
		}
		if setting == "OFF" {
			if h.LoadedFiles != nil || h.LoadState == nil || !h.LoadState.BeingWritten {
				t.Errorf("loaded files %s, load state %s; want the record being written", asJSON(t, h.LoadedFiles), asJSON(t, h.LoadState))
			}
		} else if h.LoadedFiles == nil || h.LoadedFiles.Files != 1 {
			t.Errorf("loaded files %s, want the 1 recorded before", asJSON(t, h.LoadedFiles))
		}
	})
}
