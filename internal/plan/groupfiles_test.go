package plan_test

// The file set of a group replace pipeline (file sources spec #394, section
// 15; ADR 0022; issue #407), decided from the group each file's name gives.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
)

// weeklyOrders is dailyOrders under group replace, with its files in groups:
//
//	week 1   day-1.csv loaded, day-2.csv touched, day-0.csv loaded and gone
//	week 2   day-3.csv changed
//	week 3   day-4.csv and day-5.csv not loaded
func weeklyOrders() plan.Input {
	in := dailyOrders()
	in.Strategy, in.GroupBy = project.StrategyGroupReplace, []string{"order_no"}
	in.Target.Strategy, in.Target.GroupBy = in.Strategy, in.GroupBy
	files := in.Source.Files
	for i, week := range []string{"1", "1", "2", "3", "3"} {
		files.Matching[i].Group = week
	}
	files.Gone = []plan.File{{Name: "in/day-0.csv", Group: "1"}}
	return in
}

func TestAGroupReplaceReadsTheGroupsOfItsNewAndChangedFilesWhole(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*plan.Input)
		want   string
		gone   string
		warns  engine.WarningCode
	}{
		"a group with nothing new is left out": {
			func(*plan.Input) {},
			"reads [day-3.csv changed, day-4.csv new, day-5.csv new]; 2 loaded, relisted [day-2.csv]; hashed 2 (533 bytes); replaces false", "", "",
		},
		"a new file reads its group again, and a touched file is not only listed anew": {
			func(in *plan.Input) { in.Source.Files.Matching[3].Group = "1" },
			"reads [day-1.csv group_read_again, day-2.csv group_read_again, day-3.csv changed, day-4.csv new, day-5.csv new]; 0 loaded, relisted []; hashed 2 (533 bytes); replaces false",
			"in/day-0.csv", engine.WarnLoadedFilesGone,
		},
		"so does a changed file": {
			func(in *plan.Input) { in.Source.Files.Matching[2].Group = "1" },
			"reads [day-1.csv group_read_again, day-2.csv group_read_again, day-3.csv changed, day-4.csv new, day-5.csv new]; 0 loaded, relisted []; hashed 2 (533 bytes); replaces false",
			"in/day-0.csv", engine.WarnLoadedFilesGone,
		},
		"with no list every file is new": {
			func(in *plan.Input) { in.Source.Files.List, in.Source.Files.Gone = nil, nil },
			"reads [day-1.csv new, day-2.csv new, day-3.csv new, day-4.csv new, day-5.csv new]; 0 loaded, relisted []; hashed 2 (533 bytes); replaces true", "", engine.WarnLoadedFilesMissing,
		},
	} {
		in := weeklyOrders()
		tc.change(&in)
		d := plan.Decide(in)
		if d.Block != nil || d.Action != engine.ActionReplaceGroups {
			t.Errorf("%s: %+v, block %+v; want it to replace groups", name, d, d.Block)
			continue
		}
		if got := set(d.Files); got != tc.want {
			t.Errorf("%s: the file set is\n  %s\nwant\n  %s", name, got, tc.want)
		}
		if got := strings.Join(d.Files.Gone, " "); got != tc.gone {
			t.Errorf("%s: the files gone are %q, want %q", name, got, tc.gone)
		}
		switch {
		case tc.warns == "" && len(d.Warnings) != 0:
			t.Errorf("%s: it warns %+v", name, d.Warnings)
		case tc.warns != "" && (len(d.Warnings) != 1 || d.Warnings[0].Code != tc.warns):
			t.Errorf("%s: it warns %+v, want %s", name, d.Warnings, tc.warns)
		}
	}
}

// Nothing new and nothing changed reads nothing, whatever is gone.
func TestAGroupReplaceWithNothingNewReadsNothing(t *testing.T) {
	in := weeklyOrders()
	in.Source.Files.Matching = in.Source.Files.Matching[:2]
	in.Source.Files.Matched = 2
	if in.GroupsFiles() {
		t.Error("the groups are asked for, and no group is read")
	}
	d := plan.Decide(in)
	if !d.ReadsNothing || len(d.Files.Gone) != 0 || len(d.Warnings) != 0 {
		t.Errorf("the decision: %+v; want one that reads nothing, takes no file off the list and warns of nothing", d)
	}
}

func TestTheWarningOfFilesGoneCountsFilesAndRows(t *testing.T) {
	in := weeklyOrders()
	in.Source.Files.Matching[3].Group = "1"
	const one = "1 loaded file no longer matches in/day-*.csv, and its group is read again without it: in/day-0.csv; of the 10 rows it gave, " +
		"those in a group this run replaces are deleted from dw.stg.orders and will not come back, and its record leaves the list of loaded files"
	if d := plan.Decide(in); len(d.Warnings) != 1 || d.Warnings[0].Message != one {
		t.Errorf("the warning is\n  %+v\nwant\n  %s", d.Warnings, one)
	}
	files := in.Source.Files
	files.List["in/day-00.csv"] = plan.LoadedFile{Rows: 1_190}
	files.Gone = append(files.Gone, plan.File{Name: "in/day-00.csv", Group: "1"}, plan.File{Name: "in/day-000.csv", Group: "9"})
	const two = "2 loaded files no longer match in/day-*.csv, and their groups are read again without them: in/day-0.csv, in/day-00.csv; of the 1,200 rows they gave, " +
		"those in a group this run replaces are deleted from dw.stg.orders and will not come back, and their records leave the list of loaded files"
	if d := plan.Decide(in); len(d.Warnings) != 1 || d.Warnings[0].Message != two {
		t.Errorf("the warning is\n  %+v\nwant\n  %s", d.Warnings, two)
	}
}

// A full refresh reads every matching file whatever its group.
func TestAFullRefreshOfAGroupReplaceReadsEveryMatchingFile(t *testing.T) {
	in := weeklyOrders()
	in.FullRefresh = true
	d := plan.Decide(in)
	if d.Block != nil || d.Action != engine.ActionDiscardAndReload || len(d.Files.Read) != 5 || !d.Files.Replaces || len(d.Files.Gone) != 0 || in.GroupsFiles() {
		t.Errorf("the decision: %+v, files %+v; want every file read and the list replaced", d, d.Files)
	}
}
