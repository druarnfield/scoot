package plan_test

// A changed file that scoot loaded with no rows is new to an append (issue
// #514). An accepted file is not, and neither is one under another strategy.

import (
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
)

// emptyDay2 is the daily orders with day 2 changed since scoot loaded it with
// no rows.
func emptyDay2() plan.Input {
	return changedFiles(map[string]plan.LoadedFile{"in/day-2.csv": {}})
}

func TestAChangedFileThatWasLoadedWithNoRowsIsNewToAnAppend(t *testing.T) {
	in := emptyDay2()
	d := plan.Decide(in)
	if d.Block != nil || d.Action != engine.ActionInsert {
		t.Fatalf("the decision: %+v, block %+v; want an insert", d, d.Block)
	}
	const decided = "reads [day-2.csv new, day-4.csv new, day-5.csv new]; 2 loaded, relisted [day-3.csv]; hashed 2 (533 bytes); replaces false"
	if got := set(d.Files); got != decided {
		t.Errorf("the file set is\n  %s\nwant\n  %s", got, decided)
	}

	// Under a new time and the bytes that were loaded it is a loaded file.
	in.Source.Files.Matching[1].SHA256 = "as-loaded"
	const touched = "reads [day-4.csv new, day-5.csv new]; 3 loaded, relisted [day-2.csv, day-3.csv]; hashed 2 (533 bytes); replaces false"
	if got := set(plan.Decide(in).Files); got != touched {
		t.Errorf("with the bytes that were loaded the file set is\n  %s\nwant\n  %s", got, touched)
	}
}

func TestAChangedFileThatWasLoadedWithNoRowsIsNotNamedInTheBlockOfTheOthers(t *testing.T) {
	in := changedFiles(map[string]plan.LoadedFile{"in/day-1.csv": {}, "in/day-2.csv": {Rows: 10}})
	if got := changedFileBlock(t, in); got != rowsRecorded {
		t.Errorf("the block is\n  %s\nwant\n  %s", got, rowsRecorded)
	}
}

func TestAChangedFileThatWasLoadedWithNoRowsWaitsUntilItHasSettled(t *testing.T) {
	in := emptyDay2()
	in.Source.Files.SettledBy = listedAt.Add(time.Minute)
	in.Source.Files.Matching[1].SHA256 = ""
	set := in.FileSet()
	if set.Settling != 1 || strings.Contains(strings.Join(set.Names(), " "), "day-2") {
		t.Errorf("the file set reads %v and leaves %d still settling; want day-2.csv left", set.Names(), set.Settling)
	}
}

// After the source moved, a file under another name with the content of a
// loaded one stops an append, and a file that is new again is no exception:
// its rows would load a second time.
func TestAfterAMoveAFileNewAgainWithAnotherFilesContentStopsAnAppend(t *testing.T) {
	in := emptyDay2()
	files := in.Source.Files
	files.Recorded = &plan.FilesSource{Kind: "local", Root: "/old"}
	files.Now = plan.FilesSource{Kind: "local", Root: "/new"}
	files.Matching[1].SHA256 = files.List["in/day-3.csv"].SHA256
	d := plan.Decide(in)
	if d.Block == nil || d.Block.Code != engine.BlockLoadedFileRenamed || !strings.Contains(d.Block.Message, "in/day-2.csv (loaded as in/day-3.csv)") {
		t.Errorf("the decision: %+v, block %+v; want it blocked by loaded_file_renamed, with both names", d, d.Block)
	}
}

func TestUnderMergeAndGroupReplaceAFileLoadedWithNoRowsIsStillAChangedFile(t *testing.T) {
	for _, strategy := range []string{project.StrategyMerge, project.StrategyGroupReplace} {
		in := emptyDay2()
		in.Strategy = strategy
		read := map[string]engine.FileReason{}
		for _, file := range in.FileSet().Read {
			read[file.Name] = file.Reason
		}
		if read["in/day-2.csv"] != engine.FileChanged {
			t.Errorf("%s reads day-2.csv as %q, want changed", strategy, read["in/day-2.csv"])
		}
	}
}
