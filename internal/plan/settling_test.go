package plan_test

// The settling time (file sources spec #394, sections 5 and 15; ADR 0023;
// issue #411), decided from the times a listing gives and nothing else.

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
)

// settledBy is the latest time a file of these tests may have been modified
// at and be read: 15 minutes before the run's clock, say.
var settledBy = listedAt.Add(3 * time.Hour)

// young has the files at these places modified just after settledBy, and
// takes away the hash of each, which nobody works out for it.
func young(in *plan.Input, places ...int) {
	in.Source.Files.SettledBy = settledBy
	for _, i := range places {
		in.Source.Files.Matching[i].Modified, in.Source.Files.Matching[i].SHA256 = settledBy.Add(time.Nanosecond), ""
	}
}

// settling is a file set in one line, with the files left as still settling
// and those the list forgets for it.
func settling(s *plan.FileSet) string {
	return fmt.Sprintf("%s; %d settling, forgets [%s]", set(s), s.Settling, strings.Join(s.Forgotten, ", "))
}

func TestAFileStillSettlingIsLeftOutUnderEveryStrategy(t *testing.T) {
	for name, tc := range map[string]struct {
		in    func() plan.Input
		young []int
		hash  string
		want  string
	}{
		"append leaves a new file": {
			dailyOrders, []int{2, 3}, "[1]",
			"reads [day-5.csv new]; 2 loaded, relisted [day-2.csv]; hashed 1 (200 bytes); replaces false; 2 settling, forgets []",
		},
		"merge leaves a changed file": {
			func() plan.Input { in := dailyOrders(); in.Strategy = project.StrategyMerge; return in }, []int{2}, "[1]",
			"reads [day-4.csv new, day-5.csv new]; 2 loaded, relisted [day-2.csv]; hashed 1 (200 bytes); replaces false; 1 settling, forgets []",
		},
		"full leaves a loaded file too": {
			func() plan.Input { in := dailyOrders(); in.Strategy = project.StrategyFull; return in }, []int{0, 1, 2}, "[]",
			"reads [day-4.csv new, day-5.csv new]; 0 loaded, relisted []; hashed 0 (0 bytes); replaces true; 3 settling, forgets []",
		},
		"and so does a full refresh": {
			func() plan.Input { in := dailyOrders(); in.FullRefresh = true; return in }, []int{1, 2, 4}, "[]",
			"reads [day-1.csv new, day-4.csv new]; 0 loaded, relisted []; hashed 0 (0 bytes); replaces true; 3 settling, forgets []",
		},
	} {
		in := tc.in()
		young(&in, tc.young...)
		if got := fmt.Sprint(in.FilesToHash()); got != tc.hash {
			t.Errorf("%s: the files to hash are at %s, want %s", name, got, tc.hash)
		}
		if got := strings.ReplaceAll(settling(in.FileSet()), "in/", ""); got != tc.want {
			t.Errorf("%s: the file set is\n  %s\nwant\n  %s", name, got, tc.want)
		}
	}
}

// The last moment is the settled one, and a file dated ahead of the run's
// clock has not settled.
func TestAFileSettlesOnTheMomentItsTimeIsUp(t *testing.T) {
	in := dailyOrders()
	in.Source.Files.SettledBy = settledBy
	for i, at := range []time.Time{settledBy, settledBy.Add(time.Nanosecond), settledBy.AddDate(1, 0, 0)} {
		in.Source.Files.Matching[i+2].Modified, in.Source.Files.Matching[i+2].SHA256 = at, ""
	}
	in.Source.Files.List = map[string]plan.LoadedFile{}
	const want = "reads [day-1.csv new, day-2.csv new, day-3.csv new]; 0 loaded, relisted []; hashed 1 (200 bytes); replaces false; 2 settling, forgets []"
	if got := settling(in.FileSet()); got != want {
		t.Errorf("the file set is\n  %s\nwant\n  %s", got, want)
	}
}

// A changed file stops an append once it has settled, and not before.
func TestAChangedFileStillSettlingStopsNoAppend(t *testing.T) {
	in := dailyOrders()
	young(&in, 2)
	if d := plan.Decide(in); d.Block != nil || d.Action != engine.ActionInsert {
		t.Errorf("the decision: %+v, block %+v; want it to insert", d, d.Block)
	}
}

func TestAGroupIsReadWithoutAFileStillSettling(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*plan.Input)
		want   string
	}{
		"a new file still settling reads no group again": {
			func(in *plan.Input) { in.Source.Files.Matching[3].Group = "1"; young(in, 3, 4) },
			"reads [day-3.csv changed]; 2 loaded, relisted [day-2.csv]; hashed 2 (533 bytes); replaces false; 2 settling, forgets []",
		},
		"and neither does a changed one": {
			func(in *plan.Input) { in.Source.Files.Matching[2].Group = "1"; young(in, 2) },
			"reads [day-4.csv new, day-5.csv new]; 2 loaded, relisted [day-2.csv]; hashed 1 (200 bytes); replaces false; 1 settling, forgets []",
		},
		"a new file of a group that is read waits": {
			func(in *plan.Input) { young(in, 4) },
			"reads [day-3.csv changed, day-4.csv new]; 2 loaded, relisted [day-2.csv]; hashed 2 (533 bytes); replaces false; 1 settling, forgets []",
		},
		// Its old rows leave with the group. If the bytes that come are the
		// ones that were loaded, only a list without it has them read.
		"a loaded file whose listing moved waits, and the list forgets it": {
			func(in *plan.Input) { in.Source.Files.Matching[3].Group = "1"; young(in, 1) },
			"reads [day-1.csv group_read_again, day-3.csv changed, day-4.csv new, day-5.csv new]; 0 loaded, relisted []; hashed 1 (333 bytes); replaces false; 1 settling, forgets [in/day-2.csv]",
		},
		"so does one that is as it was loaded, where the settling time is new": {
			func(in *plan.Input) {
				in.Source.Files.Matching[3].Group = "1"
				young(in, 0)
				in.Source.Files.List["in/day-1.csv"] = plan.LoadedFile{Size: 100, Modified: in.Source.Files.Matching[0].Modified, SHA256: "aa", Rows: 10}
			},
			"reads [day-2.csv group_read_again, day-3.csv changed, day-4.csv new, day-5.csv new]; 0 loaded, relisted []; hashed 2 (533 bytes); replaces false; 1 settling, forgets [in/day-1.csv]",
		},
		"which is a loaded file as ever where its group is not read": {
			func(in *plan.Input) {
				young(in, 0)
				in.Source.Files.List["in/day-1.csv"] = plan.LoadedFile{Size: 100, Modified: in.Source.Files.Matching[0].Modified, SHA256: "aa", Rows: 10}
			},
			"reads [day-3.csv changed, day-4.csv new, day-5.csv new]; 2 loaded, relisted [day-2.csv]; hashed 2 (533 bytes); replaces false; 0 settling, forgets []",
		},
	} {
		in := weeklyOrders()
		tc.change(&in)
		d := plan.Decide(in)
		if d.Block != nil || d.Action != engine.ActionReplaceGroups {
			t.Errorf("%s: %+v, block %+v; want it to replace groups", name, d, d.Block)
			continue
		}
		if got := settling(d.Files); got != tc.want {
			t.Errorf("%s: the file set is\n  %s\nwant\n  %s", name, got, tc.want)
		}
	}
}

// Files that match and are all too young are not "no matching file": the
// pipeline need not declare no_files.
func TestWhereEveryMatchIsTooYoungARunReadsNothingAndThatIsNoFailure(t *testing.T) {
	for _, strategy := range []string{project.StrategyFull, project.StrategyAppend, project.StrategyMerge, project.StrategyGroupReplace} {
		in := dailyOrders()
		in.Strategy, in.Target.Strategy = strategy, strategy
		switch strategy {
		case project.StrategyMerge:
			in.Key, in.Target.Key = []string{"order_no"}, []string{"order_no"}
		case project.StrategyGroupReplace:
			in.GroupBy, in.Target.GroupBy = []string{"order_no"}, []string{"order_no"}
		}
		young(&in, 0, 1, 2, 3, 4)
		if d := plan.Decide(in); !d.ReadsNothing || d.Block != nil || d.Files.Settling != 5 || len(d.Files.Forgotten) != 0 {
			t.Errorf("%s: the decision is %+v, block %+v; want one that reads nothing with 5 files still settling", strategy, d, d.Block)
		}
		entry := plan.Result(plan.Header{}, []plan.Input{in}).Pipelines[0]
		if entry.Outcome != engine.PlanWouldRun || entry.Action != nil || entry.Files == nil || entry.Files.Settling != 5 || entry.Files.Loaded != 0 || entry.Files.Matched != 5 {
			t.Errorf("%s: the plan's entry is %+v, files %+v; want it to count 5 files still settling", strategy, entry, entry.Files)
		}
	}
	// With none that matches the pipeline still fails.
	in := dailyOrders()
	in.Source.Files.SettledBy, in.Source.Files.Matching, in.Source.Files.Matched = settledBy, nil, 0
	if d := plan.Decide(in); d.Block == nil || d.Block.Code != engine.BlockNoMatchingFile {
		t.Errorf("with no matching file the decision is %+v, want it blocked", d)
	}
}
