package plan_test

// A pipeline that reads data files when it is asked to read them again (file
// sources spec #394, sections 14 and 15; issue #408).

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
)

// unhashed takes the hashes off the matching files, as where none was asked.
func unhashed(in plan.Input) plan.Input {
	for i := range in.Source.Files.Matching {
		in.Source.Files.Matching[i].SHA256 = ""
	}
	return in
}

// warned is the one warning of a code a decision gives, or "" where it gives
// none.
func warned(t *testing.T, d plan.Decision, code engine.WarningCode) string {
	t.Helper()
	var said []string
	for _, w := range d.Warnings {
		if w.Code == code {
			said = append(said, w.Message)
		}
	}
	if len(said) > 1 {
		t.Errorf("the decision warns %d times of %s: %q", len(said), code, said)
	}
	return strings.Join(said, "\n")
}

// decides checks that a pipeline is not blocked, and gives its decision.
func decides(t *testing.T, name string, in plan.Input) plan.Decision {
	t.Helper()
	d := plan.Decide(in)
	if d.Block != nil {
		t.Fatalf("%s is blocked: %s: %s", name, d.Block.Code, d.Block.Message)
	}
	return d
}

func TestARereadOfAFileMergeReadsEveryMatchingFileAndKeepsTheList(t *testing.T) {
	in := unhashed(mergedOrders())
	in.Reread = true
	accepted := in.Source.Files.List["in/day-2.csv"]
	accepted.Accepted = true
	in.Source.Files.List["in/day-2.csv"] = accepted

	if got := in.FilesToHash(); got != nil {
		t.Errorf("the files to hash are at %v, want none: every one is read", got)
	}
	d := decides(t, "a reread of a merge", in)
	// The file gone from the source keeps its rows, so it keeps its record.
	const want = "reads [day-1.csv reread, day-2.csv accepted, day-3.csv reread, day-4.csv new, day-5.csv new]; 0 loaded, relisted []; hashed 0 (0 bytes); replaces false"
	if got := set(d.Files); got != want {
		t.Errorf("the file set is\n  %s\nwant\n  %s", got, want)
	}
	if d.Action != engine.ActionMerge || len(d.Files.Gone) != 0 {
		t.Errorf("the action is %s and the files gone are %v, want a merge that takes none off the list", d.Action, d.Files.Gone)
	}
	if want := "this run reads each of the 5 matching files, those already loaded too; a row it reads again replaces the row of its key"; d.Reread != want {
		t.Errorf("the run says of the reread\n  %s\nwant\n  %s", d.Reread, want)
	}
}

func TestARereadOfAGroupReplaceReadsEveryGroupAndLeavesOutTheFilesGone(t *testing.T) {
	in := unhashed(weeklyOrders())
	in.Reread = true
	in.Source.Files.List["in/other.csv"] = plan.LoadedFile{Rows: 7}
	in.Source.Files.Gone = append(in.Source.Files.Gone, plan.File{Name: "in/other.csv", Group: "9"})
	if !in.GroupsFiles() {
		t.Error("the groups are not asked for, and every group is read")
	}
	d := decides(t, "a reread of a group replace", in)
	const want = "reads [day-1.csv reread, day-2.csv reread, day-3.csv reread, day-4.csv new, day-5.csv new]; 0 loaded, relisted []; hashed 0 (0 bytes); replaces false"
	if got := set(d.Files); got != want {
		t.Errorf("the file set is\n  %s\nwant\n  %s", got, want)
	}
	// One gone file was in a group that is read, the other in none.
	if got := strings.Join(d.Files.Gone, " "); got != "in/day-0.csv" {
		t.Errorf("the files gone are %q, want in/day-0.csv", got)
	}
	if got := warned(t, d, engine.WarnLoadedFilesGone); !strings.HasPrefix(got, "1 loaded file no longer matches in/day-*.csv, and its group is read again without it: in/day-0.csv; of the 10 rows it gave") {
		t.Errorf("the warning of the file gone is %q", got)
	}
	if want := "this run reads each of the 5 matching files, those already loaded too, and replaces each group they hold whole"; d.Reread != want {
		t.Errorf("the run says of the reread\n  %s\nwant\n  %s", d.Reread, want)
	}
}

func TestARereadLeavesAFileStillSettling(t *testing.T) {
	merge := unhashed(mergedOrders())
	young(&merge, 0, 4)
	merge.Reread = true
	// Its rows stay in a merge's target, and so does its record.
	const merged = "reads [day-2.csv reread, day-3.csv reread, day-4.csv new]; 0 loaded, relisted []; hashed 0 (0 bytes); replaces false; 2 settling, forgets []"
	if got := settling(decides(t, "a merge", merge).Files); got != merged {
		t.Errorf("the file set of a merge is\n  %s\nwant\n  %s", got, merged)
	}
	groups := unhashed(weeklyOrders())
	young(&groups, 0)
	groups.Reread = true
	const replaced = "reads [day-2.csv reread, day-3.csv reread, day-4.csv new, day-5.csv new]; 0 loaded, relisted []; hashed 0 (0 bytes); replaces false; 1 settling, forgets [in/day-1.csv]"
	if got := settling(decides(t, "a group replace", groups).Files); got != replaced {
		t.Errorf("the file set of a group replace is\n  %s\nwant\n  %s", got, replaced)
	}
}

func TestARereadThatHasNothingToAddSaysSo(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*plan.Input)
		want   string
	}{
		"a full pipeline": {
			func(in *plan.Input) { in.Strategy, in.Target.Strategy = project.StrategyFull, project.StrategyFull },
			"--reread has no effect on what orders reads: orders is a full pipeline, and each of its runs reads every row",
		},
		"no matching file": {
			func(in *plan.Input) {
				in.Source.Files.NoFilesOK, in.Source.Files.Matched, in.Source.Files.Matching = true, 0, nil
			},
			"--reread has no effect on what orders reads: there is no data file to read",
		},
		"none that has settled, and a damaged record": {
			func(in *plan.Input) { young(in, 0, 1, 2, 3, 4); in.Target.LoadStateDamage = "it is broken" },
			"--reread has no effect on what orders reads: there is no data file to read; the load state recorded for dw.stg.orders is damaged: it is broken, and stays so until a run reads one",
		},
	} {
		in := mergedOrders()
		in.Reread = true
		tc.change(&in)
		if got := decides(t, name, in).Reread; got != tc.want {
			t.Errorf("%s: the run says\n  %s\nwant\n  %s", name, got, tc.want)
		}
	}
}

// The watermark of a file merge is only the age of a row, so no read starts
// at a value of it.
func TestARereadFromAValueIsRefusedForAFileMerge(t *testing.T) {
	p := &project.Pipeline{Name: "orders", File: project.PipelineFile{
		Files: "in/day-*.csv", Strategy: project.StrategyMerge, Key: []string{"order_no"}, Watermark: "changed_on",
	}}
	err := plan.RefuseRereadFrom(false, false, []*project.Pipeline{p})
	if err == nil || !strings.Contains(err.Error(), "its watermark is only the age of a row") || !strings.Contains(err.Error(), "--reread, which reads every matching file") {
		t.Errorf("the refusal is %v, want it to say why and to name --reread", err)
	}
}

func TestASweepHasNoEffectOnAFilePipelineAndNamesTheReread(t *testing.T) {
	const starts = "orders reads data files, and finds a changed one by its content; "
	for name, tc := range map[string]struct {
		in   plan.Input
		want string
	}{
		"merge":                                {mergedOrders(), starts + "to read every matching file again use --reread"},
		"merge that declares how old a row is": {agedOrders("date"), starts + "to read every matching file again use --reread"},
		"group replace":                        {weeklyOrders(), starts + "to read every matching file again use --reread"},
		"append": {
			func() plan.Input {
				in := dailyOrders()
				in.Source.Files.Matching = in.Source.Files.Matching[:2]
				return in
			}(),
			starts + "--reread would load an append pipeline's rows twice, so to load every matching file again use --full-refresh",
		},
		"full": {fileOrders(), starts + "each run of a full pipeline reads every matching file, as --reread has others do"},
	} {
		in := tc.in
		in.Sweep = true
		d := decides(t, name, in)
		if d.Sweep == nil || d.Sweep.Compares || d.Sweep.NoEffect != tc.want {
			t.Errorf("%s: the sweep is %+v, want no effect because\n  %s", name, d.Sweep, tc.want)
		}
	}
}

func TestAFullRefreshWarnsOfTheLoadedFilesThatNoLongerMatch(t *testing.T) {
	const one = "1 loaded file no longer matches in/day-*.csv: in/day-0.csv; a full refresh discards every row of dw.stg.orders and loads the files that match now, " +
		"so the 10 rows it gave will not come back, and its record leaves the list of loaded files"
	in := unhashed(dailyOrders())
	in.FullRefresh = true
	if got := warned(t, decides(t, "one gone", in), engine.WarnLoadedFilesGone); got != one {
		t.Errorf("the warning is\n  %s\nwant\n  %s", got, one)
	}
	in.Source.Files.List["in/day-00.csv"] = plan.LoadedFile{Rows: 1_190}
	const two = "2 loaded files no longer match in/day-*.csv: in/day-0.csv, in/day-00.csv; a full refresh discards every row of dw.stg.orders and loads the files that match now, " +
		"so the 1,200 rows they gave will not come back, and their records leave the list of loaded files"
	if got := warned(t, decides(t, "two gone", in), engine.WarnLoadedFilesGone); got != two {
		t.Errorf("the warning is\n  %s\nwant\n  %s", got, two)
	}

	for name, change := range map[string]func(*plan.Input){
		"none is gone": func(in *plan.Input) { delete(in.Source.Files.List, "in/day-0.csv") },
		"no full refresh": func(in *plan.Input) {
			in.FullRefresh, in.Source.Files.Matching = false, in.Source.Files.Matching[:2]
		},
		// Nothing is discarded where nothing is read.
		"no file is read": func(in *plan.Input) {
			in.Source.Files.NoFilesOK, in.Source.Files.Matched, in.Source.Files.Matching = true, 0, nil
		},
		// Each of its runs does the same, and the option adds nothing.
		"a full pipeline": func(in *plan.Input) { in.Strategy, in.Target.Strategy = project.StrategyFull, project.StrategyFull },
	} {
		in := dailyOrders()
		in.FullRefresh = true
		change(&in)
		if got := warned(t, decides(t, name, in), engine.WarnLoadedFilesGone); got != "" {
			t.Errorf("%s: it warns %q", name, got)
		}
	}
}

func TestAMissingListHasAMergeReadEveryMatchingFileAndWarn(t *testing.T) {
	const starts = "dw.stg.orders has 40 rows and no list of loaded files, so scoot cannot tell which data files they came from: this run reads each of the 5 matching files, "
	for name, tc := range map[string]struct {
		in   plan.Input
		want string
	}{
		"merge":         {mergedOrders(), starts + "each row replaces the row of its key, and the files become the list"},
		"group replace": {weeklyOrders(), starts + "each group they hold is replaced whole, and the files become the list"},
	} {
		in := unhashed(tc.in)
		in.Source.Files.List, in.Source.Files.Gone = nil, nil
		d := decides(t, name, in)
		if got := set(d.Files); got != "reads [day-1.csv new, day-2.csv new, day-3.csv new, day-4.csv new, day-5.csv new]; 0 loaded, relisted []; hashed 0 (0 bytes); replaces true" {
			t.Errorf("%s: the file set is %s, want every matching file", name, got)
		}
		if got := warned(t, d, engine.WarnLoadedFilesMissing); got != tc.want {
			t.Errorf("%s: the warning is\n  %s\nwant\n  %s", name, got, tc.want)
		}
		// Not where every matching file is read whatever the list says, and
		// not where there is no row whose file is unknown.
		reread, refresh, empty := in, in, in
		reread.Reread, refresh.FullRefresh = true, true
		empty.Target.Rows = new(int64)
		for what, in := range map[string]plan.Input{"a reread": reread, "a full refresh": refresh, "an empty target": empty} {
			if got := warned(t, decides(t, name+", "+what, in), engine.WarnLoadedFilesMissing); got != "" {
				t.Errorf("%s, %s: it warns %q", name, what, got)
			}
		}
		if got := decides(t, name, reread).Files.Read[0].Reason; got != engine.FileReread {
			t.Errorf("%s: under a reread with no list a file is read as %s, want reread", name, got)
		}
	}
}

func TestADamagedListStopsAFilePipelineNamingTheWayOut(t *testing.T) {
	for name, tc := range map[string]struct {
		in   plan.Input
		want string
	}{
		"append":        {dailyOrders(), "; run with --full-refresh to replace the table, which discards the 40 rows it holds and loads the current extract"},
		"merge":         {mergedOrders(), "; run with --reread, which passes over that record, reads every matching file again, discards nothing and records what the next run needs"},
		"group replace": {weeklyOrders(), "; run with --reread, which passes over that record, reads every matching file again, discards nothing and records what the next run needs"},
	} {
		in := unhashed(tc.in)
		in.Source.Files.List, in.Source.Files.Gone, in.Target.LoadStateDamage = nil, nil, "the record of its loaded files cannot be read: it is broken"
		d := plan.Decide(in)
		if want := "the load state recorded for dw.stg.orders is damaged: the record of its loaded files cannot be read: it is broken" + tc.want; d.Block == nil || d.Block.Code != engine.BlockLoadStateDamaged || d.Block.Message != want {
			t.Errorf("%s: the block is %+v, want load_state_damaged:\n  %s", name, d.Block, want)
		}
		if in.Strategy == project.StrategyAppend {
			in.FullRefresh = true
		} else {
			in.Reread = true
		}
		d = decides(t, name+" the way out", in)
		if len(d.Files.Read) != 5 || !d.Files.Replaces {
			t.Errorf("%s: the way out reads %s, want every matching file, which become the list", name, set(d.Files))
		}
		if want := "the load state recorded for dw.stg.orders is damaged: the record of its loaded files cannot be read: it is broken; this run reads each of the 5 matching files"; in.Reread && !strings.HasPrefix(d.Reread, want) {
			t.Errorf("%s: the run says of the reread %q, want it to start %q", name, d.Reread, want)
		}
	}
}
