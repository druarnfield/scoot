package local_test

// status --run of a pipeline that reads data files counts the changed files
// it read, and those read again with their group, apart from the new ones
// (issue #410), tested at the engine interface. Every file is generated here,
// under made-up names.

import (
	"fmt"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// readCounts is what status gives of the files the run of a pipeline read.
func (s share) readCounts(t *testing.T, pipeline, runID string) string {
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
	return fmt.Sprintf("%s read, %s changed, %s with their group, not recorded %v",
		count(p.FilesRead), count(p.FilesChanged), count(p.FilesGroupReadAgain), p.NotRecorded)
}

func TestStatusCountsTheChangedFilesAndThoseReadWithTheirGroup(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "sales-{month}_*.csv", "[month]", byMonthDate)
	s.put(t, "sales-2026-01_a.csv", sold("A-1,1"))
	s.put(t, "sales-2026-02_a.csv", sold("C-1,4"))
	result := first(s.run(t))
	loaded(t, result)
	theyAre(t, "the first run", s.readCounts(t, "sales", result.RunID), "2 read, 0 changed, 0 with their group, not recorded []")

	// January gains a file and February's is corrected.
	s.put(t, "sales-2026-01_b.csv", sold("B-1,3"))
	s.put(t, "sales-2026-02_a.csv", sold("C-1,40"))
	result = first(s.run(t))
	loaded(t, result)
	theyAre(t, "the second run", s.readCounts(t, "sales", result.RunID), "3 read, 1 changed, 1 with their group, not recorded []")

	// Nothing is new.
	result = first(s.run(t))
	loaded(t, result)
	theyAre(t, "a run that reads nothing", s.readCounts(t, "sales", result.RunID), "0 read, 0 changed, 0 with their group, not recorded []")

	// An accepted file read with its group is no new file, as the closing
	// line has it: it is counted with those read again with their group.
	s.put(t, "sales-2026-02_b.csv", sold("D-1,5"))
	if _, err := s.engine().AcceptFiles(within(t), engine.FilesChangeRequest{
		ProjectDir: s.dir, Pipeline: "sales", Files: []string{"sales-2026-02_b.csv"},
	}); err != nil {
		t.Fatal(err)
	}
	s.put(t, "sales-2026-02_c.csv", sold("E-1,6"))
	result = first(s.run(t))
	loaded(t, result)
	theyAre(t, "a run that reads an accepted file", s.readCounts(t, "sales", result.RunID), "3 read, 0 changed, 2 with their group, not recorded []")
}

// A record written before the columns existed says neither.
func TestStatusOfAFileRunRecordedWithoutTheCountsSaysSo(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	result := first(s.run(t))
	loaded(t, result)
	f.Exec("UPDATE _scoot.pipeline_runs SET files_changed = NULL, files_group_read_again = NULL WHERE run_id = N'" + result.RunID + "'")
	theyAre(t, "the run", s.readCounts(t, "orders", result.RunID), "1 read, nil changed, nil with their group, not recorded [files_changed files_group_read_again]")
}
