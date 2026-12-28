package local_test

// What a merge over data files records as the reason for its read (the
// owner's ruling on the calls of file sources spec #394, entry 11, and the
// fix pass): a reason of its own, new_files, in place of no_watermark, and a
// reason also when no file was there to read.

import (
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
}
