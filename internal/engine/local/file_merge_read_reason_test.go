package local_test

// What a merge over data files records as the reason for its read (the
// owner's ruling on the calls of file sources spec #394, entry 11, and the
// fix pass): a reason of its own, new_files, in place of no_watermark, and a
// reason also when no file was there to read; and loaded_files_missing where
// there is no list of loaded files (#463).

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestAMergeOverDataFilesRecordsWhyItReadTheFilesItRead(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "merge\nkey: [order_no]")
	recorded := func(what string, req engine.RunRequest, want string) {
		t.Helper()
		req.ProjectDir = s.dir
		result, _, err := runWith(t, env(s.vars), req, nil)
		if err != nil {
			t.Fatal(err)
		}
		loaded(t, result)
		if got := readShown(t, f, s.dir, result.RunID, "orders"); got != want {
			t.Errorf("%s recorded %q, want %q", what, got, want)
		}
	}
	s.put(t, "in/orders-1.csv", mondayOrders)
	recorded("the run that made the target", engine.RunRequest{}, "from null to null: first_run")
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	recorded("a run with a new file", engine.RunRequest{}, "from null to null: new_files")
	recorded("a run with no file to read", engine.RunRequest{}, "from null to null: new_files")
	recorded("a reread", engine.RunRequest{Reread: true}, "from null to null: reread")
	recorded("a full refresh", engine.RunRequest{FullRefresh: true}, "from null to null: full_refresh")

	// With no list every matching file is read, whatever the target holds.
	noList := func() { f.Exec("DELETE FROM _scoot.load_state WHERE project = N'" + f.Project + "'") }
	noList()
	recorded("a run into a target with rows and no list", engine.RunRequest{}, "from null to null: loaded_files_missing")
	recorded("the run after it, which has a list again", engine.RunRequest{}, "from null to null: new_files")
	noList()
	f.Exec("DELETE FROM " + f.Table("orders"))
	recorded("a run into a target with no rows and no list", engine.RunRequest{}, "from null to null: loaded_files_missing")
	noList()
	recorded("a reread with no list", engine.RunRequest{Reread: true}, "from null to null: reread")
	noList()
	recorded("a full refresh with no list", engine.RunRequest{FullRefresh: true}, "from null to null: full_refresh")

	// A list with no file in it is a list.
	if _, err := s.forget(t, false, "in/orders-1.csv", "in/orders-2.csv"); err != nil {
		t.Fatal(err)
	}
	recorded("a run whose list is there and empty", engine.RunRequest{}, "from null to null: new_files")
}

// Before the first load there is no list either. A run that finds no file
// then makes no target, so it is no first run.
func TestAMergeWithNoListAndNoFileToReadRecordsThatTheListIsMissing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "merge\nkey: [order_no]\nno_files: ok")
	if err := os.Mkdir(filepath.Join(s.root, "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	result, _ := s.run(t)
	loaded(t, result)
	if got, want := readShown(t, f, s.dir, result.RunID, "orders"), "from null to null: loaded_files_missing"; got != want {
		t.Errorf("the run recorded %q, want %q", got, want)
	}
}
