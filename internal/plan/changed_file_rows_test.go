package plan_test

// What changed_file says of a changed file goes by the rows its record has
// (issue #500): an accepted one with none may never have reached the target,
// and forgetting it is then the way out. One that scoot loaded with no rows
// blocks nothing (append_file_without_rows_test.go).

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
)

// changedFiles is the daily orders with day 3 as it was loaded and the named
// days changed, each with the record given.
func changedFiles(records map[string]plan.LoadedFile) plan.Input {
	in := dailyOrders()
	in.Source.Files.Matching[2].SHA256 = "cc"
	for i, file := range in.Source.Files.Matching {
		if record, changed := records[file.Name]; changed {
			record.Size, record.Modified, record.SHA256 = file.Size, listedAt, "as-loaded"
			in.Source.Files.List[file.Name] = record
			in.Source.Files.Matching[i].Modified = listedAt.Add(time.Hour)
			in.Source.Files.Matching[i].SHA256 = "other-bytes"
		}
	}
	return in
}

func changedFileBlock(t *testing.T, in plan.Input) string {
	t.Helper()
	d := plan.Decide(in)
	if d.Block == nil || d.Block.Code != engine.BlockChangedFile {
		t.Fatalf("the decision: %+v; want it blocked by changed_file", d)
	}
	return d.Block.Message
}

const (
	noRowsRecorded = "1 loaded file changed on the source share since scoot loaded dw.stg.orders: in/day-2.csv; scoot recorded no rows from it when it was accepted, so nothing is loaded: if dw.stg.orders holds no rows of it, run `scoot files forget orders --file NAME` and the next run loads it as new; otherwise put back the bytes that were loaded, or run with --full-refresh to load dw.stg.orders again from the files that match now"
	rowsRecorded   = "1 loaded file changed on the source share since scoot loaded dw.stg.orders: in/day-2.csv; its rows are in the target and an append pipeline cannot take them back, so nothing is loaded: put back the bytes that were loaded, or run with --full-refresh to load dw.stg.orders again from the files that match now"
)

func TestAnAcceptedFileThatChangedWithNoRowsRecordedIsToldHowToForgetIt(t *testing.T) {
	if got := changedFileBlock(t, changedFiles(map[string]plan.LoadedFile{"in/day-2.csv": {Accepted: true}})); got != noRowsRecorded {
		t.Errorf("the block is\n  %s\nwant\n  %s", got, noRowsRecorded)
	}
}

func TestAChangedFileWithRowsRecordedIsToldTheyAreInTheTarget(t *testing.T) {
	for name, record := range map[string]plan.LoadedFile{
		"loaded":               {Rows: 10},
		"changed and accepted": {Rows: 10, Accepted: true},
	} {
		if got := changedFileBlock(t, changedFiles(map[string]plan.LoadedFile{"in/day-2.csv": record})); got != rowsRecorded {
			t.Errorf("%s, with rows recorded: the block is\n  %s\nwant\n  %s", name, got, rowsRecorded)
		}
	}
}

func TestSeveralChangedFilesWithNoRowsRecordedAreToldOfEach(t *testing.T) {
	const want = "2 loaded files changed on the source share since scoot loaded dw.stg.orders: in/day-1.csv, in/day-2.csv; scoot recorded no rows from them when they were accepted, so nothing is loaded: for each that dw.stg.orders holds no rows of, run `scoot files forget orders --file NAME` and a run loads it as new once no changed file blocks; for any other put back the bytes that were loaded, or run with --full-refresh to load dw.stg.orders again from the files that match now"
	in := changedFiles(map[string]plan.LoadedFile{"in/day-1.csv": {Accepted: true}, "in/day-2.csv": {Accepted: true}})
	if got := changedFileBlock(t, in); got != want {
		t.Errorf("the block is\n  %s\nwant\n  %s", got, want)
	}
}

func TestChangedFilesOfBothKindsMakeOneBlockInTwoParts(t *testing.T) {
	const one = "3 loaded files changed on the source share since scoot loaded dw.stg.orders, so nothing is loaded; scoot recorded no rows from 1 of them when it was accepted: in/day-2.csv; if dw.stg.orders holds no rows of it, run `scoot files forget orders --file NAME` and a run loads it as new once no changed file blocks; the rows of the other 2 are in the target and an append pipeline cannot take them back: in/day-1.csv, in/day-4.csv; for them, and for any file not forgotten, put back the bytes that were loaded, or run with --full-refresh to load dw.stg.orders again from the files that match now"
	in := changedFiles(map[string]plan.LoadedFile{"in/day-1.csv": {Rows: 10}, "in/day-2.csv": {Accepted: true}, "in/day-4.csv": {Rows: 3, Accepted: true}})
	if got := changedFileBlock(t, in); got != one {
		t.Errorf("the block is\n  %s\nwant\n  %s", got, one)
	}

	const several = "3 loaded files changed on the source share since scoot loaded dw.stg.orders, so nothing is loaded; scoot recorded no rows from 2 of them when they were accepted: in/day-2.csv, in/day-5.csv; for each that dw.stg.orders holds no rows of, run `scoot files forget orders --file NAME` and a run loads it as new once no changed file blocks; the rows of the other are in the target and an append pipeline cannot take them back: in/day-1.csv; for it, and for any file not forgotten, put back the bytes that were loaded, or run with --full-refresh to load dw.stg.orders again from the files that match now"
	in = changedFiles(map[string]plan.LoadedFile{"in/day-1.csv": {Rows: 10}, "in/day-2.csv": {Accepted: true}, "in/day-5.csv": {Accepted: true}})
	if got := changedFileBlock(t, in); got != several {
		t.Errorf("the block is\n  %s\nwant\n  %s", got, several)
	}
}

// Each part counts its files and names ten of them.
func TestEachPartOfAChangedFileBlockNamesTenFiles(t *testing.T) {
	in := dailyOrders()
	in.Source.Files.Matching, in.Source.Files.List = nil, map[string]plan.LoadedFile{}
	for day := 10; day < 34; day++ {
		name := fmt.Sprintf("in/day-%d.csv", day)
		in.Source.Files.Matching = append(in.Source.Files.Matching, plan.File{Name: name, Size: 1, Modified: listedAt, SHA256: "new"})
		in.Source.Files.List[name] = plan.LoadedFile{Size: 2, Modified: listedAt, SHA256: "old", Rows: int64(day % 2), Accepted: day%2 == 0}
	}
	got := changedFileBlock(t, in)
	for _, said := range []string{
		"24 loaded files changed on the source share since scoot loaded dw.stg.orders, so nothing is loaded; ",
		"scoot recorded no rows from 12 of them when they were accepted: in/day-10.csv, in/day-12.csv, in/day-14.csv, in/day-16.csv, in/day-18.csv, in/day-20.csv, in/day-22.csv, in/day-24.csv, in/day-26.csv, in/day-28.csv and 2 more; ",
		"the rows of the other 12 are in the target and an append pipeline cannot take them back: in/day-11.csv, in/day-13.csv, in/day-15.csv, in/day-17.csv, in/day-19.csv, in/day-21.csv, in/day-23.csv, in/day-25.csv, in/day-27.csv, in/day-29.csv and 2 more; ",
	} {
		if !strings.Contains(got, said) {
			t.Errorf("the block is\n  %s\nwant it to say\n  %s", got, said)
		}
	}
}
