package plan_test

// A pipeline that reads data files when its declaration is not the one its
// loaded files were read under (file sources spec #394, sections 14 and 15;
// issue #408).

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// readFrom has the record beside the list say where the loaded files were
// and how they were read, and the pipeline read them there and so still.
func readFrom(in plan.Input) plan.Input {
	was := plan.FilesSource{Kind: project.SourceLocal, Root: "/mnt/old", Reading: "read-so"}
	in.Source.Files.Recorded, in.Source.Files.Now = &was, was
	return in
}

// moved is readFrom with the files under another root.
func moved(in plan.Input) plan.Input {
	in = readFrom(in)
	in.Source.Files.Now.Root = "/mnt/new"
	return in
}

// hash gives matching files, by their place, the hashes a moved root has
// them hashed to.
func hash(in plan.Input, hashes ...string) plan.Input {
	for i, sha := range hashes {
		in.Source.Files.Matching[i].SHA256 = sha
	}
	return in
}

func TestAMovedRootHashesEveryMatchingFileAndWarns(t *testing.T) {
	in := moved(unhashed(mergedOrders()))
	if got := fmt.Sprint(in.FilesToHash()); got != "[0 1 2 3 4]" {
		t.Errorf("the files to hash are at %s, want every one", got)
	}
	// The first is as it is listed, and its bytes are others.
	in = hash(in, "aa-other", "bb", "cc", "dd", "ee")
	d := decides(t, "a merge", in)
	const want = "reads [day-1.csv changed, day-4.csv new, day-5.csv new]; 2 loaded, relisted [day-2.csv, day-3.csv]; hashed 5 (1533 bytes); replaces false"
	if got := set(d.Files); got != want {
		t.Errorf("the file set is\n  %s\nwant\n  %s", got, want)
	}
	const says = "the source share is at /mnt/new (local) now, and the loaded files of dw.stg.orders were read from /mnt/old (local): " +
		"every matching file was hashed, whatever its size and time, and one with the name and the bytes of a loaded file is still a loaded file"
	if got := warned(t, d, engine.WarnRootMoved); got != says {
		t.Errorf("the warning is\n  %s\nwant\n  %s", got, says)
	}
	if !in.Source.Files.RecordsAnew() {
		t.Error("the record beside the list is not written anew, and the root moved")
	}

	// A kind and a host are the address too.
	for name, change := range map[string]func(*plan.FilesSource){
		"the kind": func(s *plan.FilesSource) { s.Kind = "sftp" },
		"the host": func(s *plan.FilesSource) { s.Host = "drop.example.com:22" },
	} {
		in := readFrom(unhashed(mergedOrders()))
		change(&in.Source.Files.Now)
		if got := fmt.Sprint(in.FilesToHash()); got != "[0 1 2 3 4]" {
			t.Errorf("%s changed: the files to hash are at %s, want every one", name, got)
		}
	}
}

func TestAnUnmovedRootAndAnEmptyListWarnOfNothing(t *testing.T) {
	none := moved(mergedOrders())
	none.Source.Files.List = map[string]plan.LoadedFile{}
	missing := unhashed(mergedOrders())
	missing.Source.Files.List, missing.Source.Files.Now = nil, plan.FilesSource{Kind: project.SourceLocal, Root: "/mnt/new"}
	full := moved(unhashed(dailyOrders()))
	full.Strategy, full.Target.Strategy = project.StrategyFull, project.StrategyFull
	refresh := moved(unhashed(dailyOrders()))
	refresh.FullRefresh = true
	for name, in := range map[string]plan.Input{
		"nothing changed": readFrom(mergedOrders()), "a list with no file": none, "no list": missing,
		"a full pipeline": full, "a full refresh": refresh,
	} {
		d := decides(t, name, in)
		if got := warned(t, d, engine.WarnRootMoved) + warned(t, d, engine.WarnReadingChanged); got != "" {
			t.Errorf("%s: it warns %q", name, got)
		}
	}
	if readFrom(mergedOrders()).Source.Files.RecordsAnew() || missing.Source.Files.RecordsAnew() {
		t.Error("the record beside the list is written anew where nothing of it changed, or where there is none")
	}
}

// Under a moved root a run with nothing to load still warns, and hashes.
func TestAMovedRootIsWarnedOfWhereNothingIsRead(t *testing.T) {
	in := hash(moved(unhashed(dailyOrders())), "aa", "bb", "cc")
	in.Source.Files.Matching, in.Source.Files.Matched = in.Source.Files.Matching[:3], 3
	d := decides(t, "an append", in)
	if !d.ReadsNothing || warned(t, d, engine.WarnRootMoved) == "" {
		t.Errorf("the decision is %+v, want one that reads nothing and warns of the moved root", d)
	}
}

func TestAfterAMoveLoadedContentUnderANewNameStopsAnAppend(t *testing.T) {
	in := hash(moved(unhashed(dailyOrders())), "aa", "bb", "cc", "00", "ee")
	d := plan.Decide(in)
	const want = "1 matching file on the source share has the content of a loaded file under another name, after the source moved from /mnt/old (local) to /mnt/new (local): " +
		"in/day-4.csv (loaded as in/day-0.csv); an append would load its rows into dw.stg.orders a second time, so nothing is loaded: " +
		"give it back the name it was loaded under, or record it with `scoot files accept orders --file NAME`; " +
		"where its rows are to be loaded as well, leave it out with except for one run, which records where the source is now"
	if d.Block == nil || d.Block.Code != engine.BlockLoadedFileRenamed || d.Block.Message != want {
		t.Fatalf("the block is %+v, want loaded_file_renamed:\n  %s", d.Block, want)
	}

	many := hash(moved(unhashed(dailyOrders())), "aa", "bb", "cc", "00", "cc")
	if d := plan.Decide(many); d.Block == nil || !strings.HasPrefix(d.Block.Message, "2 matching files on the source share have the content of loaded files under other names") ||
		!strings.Contains(d.Block.Message, "in/day-4.csv (loaded as in/day-0.csv), in/day-5.csv (loaded as in/day-3.csv); an append would load their rows") {
		t.Errorf("the block of two is %+v", d.Block)
	}

	rows := func(n int64, accepted bool) plan.Input {
		of := hash(moved(unhashed(dailyOrders())), "aa", "bb", "cc", "00", "ee")
		of.Source.Files.List["in/day-0.csv"] = plan.LoadedFile{SHA256: "00", Rows: n, Accepted: accepted}
		return of
	}
	merge := hash(moved(unhashed(mergedOrders())), "aa", "bb", "cc", "00", "ee")
	stays := readFrom(unhashed(dailyOrders()))
	stays.Source.Files.Matching = stays.Source.Files.Matching[3:]
	stays = hash(stays, "00")
	refresh := in
	refresh.FullRefresh = true
	for name, in := range map[string]plan.Input{
		"a file with no rows": rows(0, false), "a merge": merge, "a root that did not move": stays, "a full refresh": refresh,
	} {
		decides(t, name, in)
	}
	// An accepted file may stand for rows the target holds, whatever scoot
	// loaded of it.
	if d := plan.Decide(rows(0, true)); d.Block == nil || d.Block.Code != engine.BlockLoadedFileRenamed {
		t.Errorf("the content of an accepted file: %+v, want loaded_file_renamed", d.Block)
	}
}

// After a move a file still settling is hashed as well: one whose listing is
// the recorded one could not be told again once the move is recorded.
func TestAfterAMoveAFileStillSettlingIsHashedAndWaits(t *testing.T) {
	in := moved(unhashed(dailyOrders()))
	young(&in, 1, 3)
	if got := fmt.Sprint(in.FilesToHash()); got != "[0 1 2 3 4]" {
		t.Errorf("the files to hash are at %s, want every one", got)
	}
	in = hash(in, "aa", "bb", "cc", "dd", "ee")
	const want = "reads [day-5.csv new]; 2 loaded, relisted [day-3.csv]; hashed 5 (1533 bytes); replaces false; 2 settling, forgets []"
	if got := settling(decides(t, "an append", in).Files); got != want {
		t.Errorf("the file set is\n  %s\nwant\n  %s", got, want)
	}
	// Its bytes are a loaded file's already: it waits for nothing.
	in = hash(in, "aa", "bb", "cc", "00", "ee")
	if d := plan.Decide(in); d.Block == nil || d.Block.Code != engine.BlockLoadedFileRenamed {
		t.Errorf("a renamed file still settling: %+v, want loaded_file_renamed", d.Block)
	}
}

func TestAnotherWayOfReadingIsWarnedOfWithTheFilesThatKeepTheirRows(t *testing.T) {
	const starts = "how orders reads its data files changed after files were loaded into dw.stg.orders: its format, the format's block or columns; "
	for name, tc := range map[string]struct {
		in   plan.Input
		want string
	}{
		"merge": {mergedOrders(), starts + "3 loaded files this run does not read keep the rows they were read with: run with --reread to read every matching file the new way"},
		"append": {
			func() plan.Input { in := dailyOrders(); in.Source.Files.Matching[2].SHA256 = "cc"; return in }(),
			starts + "4 loaded files this run does not read keep the rows they were read with: " +
				"--reread would load an append pipeline's rows twice, so run with --full-refresh to read every matching file the new way",
		},
		"group replace, with one group left": {
			func() plan.Input {
				in := weeklyOrders()
				in.Source.Files.Matching[3].Group = "1"
				in.Source.Files.List["in/other.csv"] = plan.LoadedFile{Rows: 7}
				return in
			}(),
			starts + "1 loaded file this run does not read keeps the rows it was read with: run with --reread to read every matching file the new way",
		},
	} {
		in := readFrom(tc.in)
		in.Source.Files.Now.Reading = "read-otherwise"
		if got := warned(t, decides(t, name, in), engine.WarnReadingChanged); got != tc.want {
			t.Errorf("%s: the warning is\n  %s\nwant\n  %s", name, got, tc.want)
		}
		if !in.Source.Files.RecordsAnew() {
			t.Errorf("%s: the record beside the list is not written anew", name)
		}
	}
	// A reread reads them the new way, and so does a run that reads each.
	reread := readFrom(unhashed(mergedOrders()))
	reread.Source.Files.Now.Reading, reread.Reread = "read-otherwise", true
	all := readFrom(weeklyOrders())
	all.Source.Files.Matching[3].Group = "1"
	all.Source.Files.Now.Reading = "read-otherwise"
	for name, in := range map[string]plan.Input{"a reread": reread, "every group read again": all} {
		if got := warned(t, decides(t, name, in), engine.WarnReadingChanged); got != "" {
			t.Errorf("%s: it warns %q", name, got)
		}
	}
}

// wider has the pipeline declare one more column than the target has.
func wider(in plan.Input) plan.Input {
	in.Source.Columns = append(in.Source.Columns[:3:3], source.Column{Name: "discount", Type: "decimal(9,2)", Nullable: true})
	return in
}

func TestANewColumnIsWarnedOfWhereLoadedFilesAreNotReadAgain(t *testing.T) {
	for name, tc := range map[string]struct {
		in   plan.Input
		want string
	}{
		"merge": {mergedOrders(), "column discount is new in dw.stg.orders, and the rows of 3 loaded files this run does not read stay NULL there: run with --reread to fill them from every matching file"},
		"append": {
			func() plan.Input { in := dailyOrders(); in.Source.Files.Matching[2].SHA256 = "cc"; return in }(),
			"column discount is new in dw.stg.orders, and the rows of 4 loaded files this run does not read stay NULL there: " +
				"--reread would load an append pipeline's rows twice, so run with --full-refresh to fill them from every matching file",
		},
	} {
		d := decides(t, name, wider(tc.in))
		if len(d.Changes) != 1 || d.Changes[0].Change != engine.ChangeColumnAdded {
			t.Errorf("%s: the changes are %+v, want the column added", name, d.Changes)
		}
		if got := warned(t, d, engine.WarnLoadedFilesLackColumn); got != tc.want {
			t.Errorf("%s: the warning is\n  %s\nwant\n  %s", name, got, tc.want)
		}
	}
	two := wider(mergedOrders())
	two.Source.Columns = append(two.Source.Columns, source.Column{Name: "region", Type: "int", Nullable: true})
	if got := warned(t, decides(t, "two columns", two), engine.WarnLoadedFilesLackColumn); !strings.HasPrefix(got, "columns discount, region are new in dw.stg.orders, ") {
		t.Errorf("the warning of two columns is %q", got)
	}

	reread := wider(unhashed(mergedOrders()))
	reread.Reread = true
	index := mergedOrders()
	index.ClusteredIndex, index.Target.ClusteredIndex = []string{"units"}, &definition.Index{Name: "ix", Columns: []string{"order_no"}}
	// Nothing is added until a run reads a file.
	nothing := wider(mergedOrders())
	nothing.Source.Files.Matching = nothing.Source.Files.Matching[:2]
	for name, in := range map[string]plan.Input{"a reread": reread, "an index alone": index, "nothing to read": nothing} {
		if got := warned(t, decides(t, name, in), engine.WarnLoadedFilesLackColumn); got != "" {
			t.Errorf("%s: it warns %q", name, got)
		}
	}
}
