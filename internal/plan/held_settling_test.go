package plan_test

// A group, or the whole target of a pipeline that replaces every row, is not
// read again while one of its loaded files is still settling (the owner's
// ruling on the calls of file sources spec #394, entry 1; the fix pass): a
// run that read it would replace it without that file's rows.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
)

// held is a file set in one line, with the loaded files that hold a group or
// the target and how many other files wait with them.
func held(s *plan.FileSet) string {
	return fmt.Sprintf("%s; %d settling; held by [%s], %d waiting with them", set(s), s.Settling, strings.Join(s.Held, ", "), s.HeldBack)
}

// heldWarning is the one warning of a held group or target, and how many of
// any other code there are.
func heldWarning(t *testing.T, d plan.Decision) string {
	t.Helper()
	var said []string
	for _, w := range d.Warnings {
		if w.Code == engine.WarnHeldWhileSettling {
			said = append(said, w.Message)
		}
	}
	if len(said) != 1 {
		t.Fatalf("the warnings are %+v, want one of %s", d.Warnings, engine.WarnHeldWhileSettling)
	}
	return said[0]
}

func TestAGroupIsHeldWhileALoadedFileOfItIsStillSettling(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*plan.Input)
		want   string
		warns  string
	}{
		// Group 1 is day-1, day-2 and the new day-4; day-0, which no longer
		// matches, stays on the list with it.
		"a loaded file that is being written again holds its group, and the group's new file waits": {
			func(in *plan.Input) { in.Source.Files.Matching[3].Group = "1"; young(in, 1) },
			"reads [day-3.csv changed, day-5.csv new]; 1 loaded, relisted []; hashed 1 (333 bytes); replaces false; 2 settling; held by [in/day-2.csv], 1 waiting with them",
			"1 loaded file of orders is still settling: in/day-2.csv; a run that read its group now would replace the group in dw.stg.orders without the rows the file gave, " +
				"so the group is held and no file of it is read: 1 other file waits with it, and a run reads the group once the file has gone unmodified for the settling time",
		},
		"so does one that is as it was loaded, where the settling time is new": {
			func(in *plan.Input) {
				in.Source.Files.Matching[3].Group = "1"
				young(in, 0)
				in.Source.Files.List["in/day-1.csv"] = plan.LoadedFile{Size: 100, Modified: in.Source.Files.Matching[0].Modified, SHA256: "aa", Rows: 10}
			},
			"reads [day-3.csv changed, day-5.csv new]; 1 loaded, relisted [day-2.csv]; hashed 2 (533 bytes); replaces false; 2 settling; held by [in/day-1.csv], 1 waiting with them",
			"1 loaded file of orders is still settling: in/day-1.csv; ",
		},
	} {
		in := weeklyOrders()
		tc.change(&in)
		d := plan.Decide(in)
		if d.Block != nil || d.Action != engine.ActionReplaceGroups {
			t.Errorf("%s: %+v, block %+v; want it to replace the groups that are not held", name, d, d.Block)
			continue
		}
		if got := held(d.Files); got != tc.want {
			t.Errorf("%s: the file set is\n  %s\nwant\n  %s", name, got, tc.want)
		}
		if len(d.Files.Gone) != 0 {
			t.Errorf("%s: the loaded files %v, which no longer match, leave the list with a group that is held", name, d.Files.Gone)
		}
		if got := heldWarning(t, d); !strings.HasPrefix(got, tc.warns) {
			t.Errorf("%s: the warning is\n  %s\nwant it to start\n  %s", name, got, tc.warns)
		}
	}
}

// A group none of whose loaded files is settling is read as ever, without a
// new file of it that is.
func TestAGroupWhoseOnlySettlingFileIsNewIsNotHeld(t *testing.T) {
	in := weeklyOrders()
	young(&in, 4)
	d := plan.Decide(in)
	const want = "reads [day-3.csv changed, day-4.csv new]; 2 loaded, relisted [day-2.csv]; hashed 2 (533 bytes); replaces false; 1 settling; held by [], 0 waiting with them"
	if got := held(d.Files); got != want {
		t.Errorf("the file set is\n  %s\nwant\n  %s", got, want)
	}
	for _, w := range d.Warnings {
		if w.Code == engine.WarnHeldWhileSettling {
			t.Errorf("it warns of a held group: %s", w.Message)
		}
	}
}

func TestTheWholeTargetIsHeldWhileALoadedFileIsStillSettlingWhereARunReplacesEveryRow(t *testing.T) {
	for name, tc := range map[string]struct {
		in    func() plan.Input
		young []int
		want  string
	}{
		"a full pipeline": {
			func() plan.Input {
				in := dailyOrders()
				in.Strategy, in.Target.Strategy = project.StrategyFull, project.StrategyFull
				return in
			}, []int{1},
			"reads []; 1 loaded, relisted []; hashed 1 (333 bytes); replaces false; 4 settling; held by [in/day-2.csv], 3 waiting with them",
		},
		"a full refresh": {
			func() plan.Input { in := dailyOrders(); in.FullRefresh = true; return in }, []int{1, 2, 4},
			"reads []; 1 loaded, relisted []; hashed 0 (0 bytes); replaces false; 4 settling; held by [in/day-2.csv, in/day-3.csv], 2 waiting with them",
		},
	} {
		in := tc.in()
		young(&in, tc.young...)
		d := plan.Decide(in)
		if !d.ReadsNothing || d.Block != nil {
			t.Errorf("%s: the decision is %+v, block %+v; want one that reads nothing", name, d, d.Block)
			continue
		}
		if got := held(d.Files); got != tc.want {
			t.Errorf("%s: the file set is\n  %s\nwant\n  %s", name, got, tc.want)
		}
		const says = "a run now would replace every row of dw.stg.orders without the rows the file"
		if got := heldWarning(t, d); !strings.Contains(got, "still settling: in/day-2.csv") || !strings.Contains(got, says) || !strings.Contains(got, "so nothing is read") {
			t.Errorf("%s: the warning is\n  %s\nwant it to name the file and say %q and that nothing is read", name, got, says)
		}
	}
	// A new file still settling holds nothing: the target is loaded without
	// it, and with it once it has settled.
	in := dailyOrders()
	in.Strategy, in.Target.Strategy = project.StrategyFull, project.StrategyFull
	young(&in, 3)
	if d := plan.Decide(in); d.Block != nil || d.ReadsNothing || len(d.Files.Held) != 0 || len(d.Files.Read) != 4 {
		t.Errorf("with only a new file still settling the decision is %+v, files %+v; want it to read the other 4", d, d.Files)
	}
	// A target that was dropped has no row to lose, and is loaded again from
	// what has settled.
	in = dailyOrders()
	in.Target.TableExists = false
	young(&in, 1)
	if d := plan.Decide(in); d.Block != nil || d.ReadsNothing || len(d.Files.Held) != 0 {
		t.Errorf("with the target dropped the decision is %+v, block %+v, files %+v; want it to read what has settled", d, d.Block, d.Files)
	}
}
