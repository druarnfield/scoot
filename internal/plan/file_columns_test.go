package plan_test

// A name part whose text does not fit its type (file sources spec #394,
// sections 5, 6 and 24; issue #401), decided from the listing alone.

import (
	"fmt"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
)

func TestANamePartThatDoesNotFitItsTypeBlocksNamingTheFileAndTheText(t *testing.T) {
	misfit := func(n int) plan.NameMisfit {
		return plan.NameMisfit{File: fmt.Sprintf("2026/sales-%d-north.csv", n), Part: "month", Text: fmt.Sprint(n), Type: "date", Reason: "is no date of the calendar, read as MM"}
	}
	in := salesFiles()
	in.Source.Files.Misnamed, in.Source.Files.NameMisfits = 1, []plan.NameMisfit{misfit(13)}
	const one = `the name of 1 matching file on the source share does not fit the types declared for the name parts of 2026/sales-{month}-{region}.csv, so nothing is read: ` +
		`2026/sales-13-north.csv, month "13" is no date of the calendar, read as MM; ` +
		`correct the name or the entry of the name part under columns, or leave the file out with except`
	d := plan.Decide(in)
	if d.Block == nil || d.Block.Code != engine.BlockInvalidNamePart || d.Block.Message != one {
		t.Fatalf("got %+v\nwant invalid_name_part: %s", d.Block, one)
	}
	// The plan still lists what matches.
	if entry := plan.Entry(in, d); entry.Files == nil || entry.Files.Matched != 2 || entry.Outcome != engine.PlanBlocked {
		t.Errorf("the entry is %+v, want one that is blocked and has its files", entry)
	}

	// Those past the ones kept are counted, and a loaded file's name counts as
	// any other's.
	in = existing(salesFiles())
	in.Strategy, in.Target.Strategy = project.StrategyAppend, project.StrategyAppend
	in.Source.Files.List = map[string]plan.LoadedFile{"2026/sales-10-north.csv": {}, "2026/sales-11-north.csv": {}}
	in.Source.Files.Misnamed, in.Source.Files.NameMisfits = 4, []plan.NameMisfit{misfit(13), misfit(14)}
	const more = `the names of 4 matching files on the source share do not fit the types declared for the name parts of 2026/sales-{month}-{region}.csv, so nothing is read: ` +
		`2026/sales-13-north.csv, month "13" is no date of the calendar, read as MM; 2026/sales-14-north.csv, month "14" is no date of the calendar, read as MM; and 2 more; ` +
		`correct the names or the entry of the name part under columns, or leave the files out with except`
	if d := plan.Decide(in); d.Block == nil || d.Block.Message != more {
		t.Errorf("got %+v\nwant %s", d.Block, more)
	}
}
