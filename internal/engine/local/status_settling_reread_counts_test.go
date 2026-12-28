package local_test

// status --run of a pipeline that reads data files counts the matching files
// left as still settling apart from the loaded files it left out, and the
// loaded files read for a reread apart from the new and the changed (the
// owner's ruling on the calls of file sources spec #394, entry 10; the fix
// pass), tested at the engine interface. Every file is generated here, under
// made-up names.

import (
	"fmt"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// everyCount is what status gives of the files of a pipeline's run.
func (s share) everyCount(t *testing.T, pipeline, runID string) string {
	t.Helper()
	status, err := s.engine().Status(within(t), engine.StatusRequest{ProjectDir: s.dir, RunID: runID})
	if err != nil {
		t.Fatal(err)
	}
	p := shown(t, status, pipeline)
	count := func(n *int64) string {
		if n == nil {
			return "nil"
		}
		return fmt.Sprint(*n)
	}
	return fmt.Sprintf("%s read: %s changed, %s with their group, %s for a reread; %s left out, %s of them still settling; not recorded %v",
		count(p.FilesRead), count(p.FilesChanged), count(p.FilesGroupReadAgain), count(p.FilesReread), count(p.FilesLeftOut), count(p.FilesSettling), p.NotRecorded)
}

func TestStatusCountsTheFilesStillSettlingApartFromTheLoadedFilesLeftOut(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newSettling(t, f, "sales-*.csv", "append")
	s.putAt(t, "sales-1.csv", sold("A-1,1"), noon.Add(-time.Hour))
	s.putAt(t, "sales-2.csv", sold("B-1,2"), noon.Add(-time.Minute))
	result, _ := s.runAt(t, noon, nil)
	loaded(t, result)
	theyAre(t, "a run with one file still settling", s.everyCount(t, "sales", result.RunID),
		"1 read: 0 changed, 0 with their group, 0 for a reread; 1 left out, 1 of them still settling; not recorded []")
	s.putAt(t, "sales-3.csv", sold("C-1,3"), noon)
	result, _ = s.runAt(t, noon.Add(14*time.Minute), nil)
	loaded(t, result)
	theyAre(t, "a run with a loaded file and one still settling", s.everyCount(t, "sales", result.RunID),
		"1 read: 0 changed, 0 with their group, 0 for a reread; 2 left out, 1 of them still settling; not recorded []")
}

func TestStatusCountsTheLoadedFilesReadForAReread(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "merge\nkey: [order_no]")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	loaded(t, first(s.run(t)))
	s.put(t, "in/orders-3.csv", wednesdayOrders)
	result, _, err := runWith(t, env(s.vars), engine.RunRequest{ProjectDir: s.dir, Reread: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	loaded(t, result)
	theyAre(t, "a reread", s.everyCount(t, "orders", result.RunID),
		"3 read: 0 changed, 0 with their group, 2 for a reread; 0 left out, 0 of them still settling; not recorded []")
}
