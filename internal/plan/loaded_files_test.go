package plan_test

// The file set as it is decided from a target's list of loaded files (file
// sources spec #394, sections 14 and 15; issue #405).

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
)

var listedAt = time.Date(2026, 11, 2, 6, 0, 0, 0, time.UTC)

// dailyOrders is what a later run of an append pipeline is decided from. Its
// source lists five matching files, and its target's list holds four files:
//
//	day-1.csv  as it is listed
//	day-2.csv  under another modified time, and the bytes that were loaded
//	day-3.csv  under another size, and other bytes
//	day-4.csv  not loaded
//	day-5.csv  not loaded
//	day-0.csv  loaded, and gone from the source
func dailyOrders() plan.Input {
	in := fileOrders()
	in.Strategy = project.StrategyAppend
	rows := int64(40)
	in.Target = plan.Target{
		Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true, TableExists: true, Managed: true, Strategy: project.StrategyAppend, Rows: &rows,
		Columns: []definition.Column{{Name: "order_no", Type: "nvarchar(20)", Nullable: true}, {Name: "units", Type: "int", Nullable: true}, {Name: "net", Type: "decimal(18,2)"}},
	}
	file := func(day int, size int64, modified time.Time, sha string) plan.File {
		return plan.File{Name: fmt.Sprintf("in/day-%d.csv", day), Size: size, Modified: modified, SHA256: sha}
	}
	loaded := func(size int64, sha string) plan.LoadedFile {
		return plan.LoadedFile{Size: size, Modified: listedAt, SHA256: sha, Rows: 10}
	}
	in.Source.Object = "the data files in/day-*.csv"
	in.Source.Files = &plan.Files{
		Pattern: "in/day-*.csv", Under: "in/day-", Listed: 6, Matched: 5,
		Matching: []plan.File{
			file(1, 100, listedAt, ""),
			file(2, 200, listedAt.Add(time.Hour), "bb"),
			file(3, 333, listedAt, "cc-corrected"),
			file(4, 400, listedAt, ""),
			file(5, 500, listedAt, ""),
		},
		List: map[string]plan.LoadedFile{
			"in/day-0.csv": loaded(50, "00"), "in/day-1.csv": loaded(100, "aa"), "in/day-2.csv": loaded(200, "bb"), "in/day-3.csv": loaded(300, "cc"),
		},
	}
	return in
}

// set is a file set in one line.
func set(s *plan.FileSet) string {
	if s == nil {
		return "none"
	}
	var read, relisted []string
	for _, f := range s.Read {
		read = append(read, fmt.Sprintf("%s %s", strings.TrimPrefix(f.Name, "in/"), f.Reason))
	}
	for _, f := range s.Relisted {
		relisted = append(relisted, strings.TrimPrefix(f.Name, "in/"))
	}
	return fmt.Sprintf("reads [%s]; %d loaded, relisted [%s]; hashed %d (%d bytes); replaces %v",
		strings.Join(read, ", "), s.Loaded, strings.Join(relisted, ", "), s.Hashed, s.HashedBytes, s.Replaces)
}

func TestOnlyALoadedFileWhoseListingMovedIsHashed(t *testing.T) {
	in := dailyOrders()
	for i := range in.Source.Files.Matching {
		in.Source.Files.Matching[i].SHA256 = ""
	}
	if got := fmt.Sprint(in.FilesToHash()); got != "[1 2]" {
		t.Errorf("the files to hash are at %s, want [1 2]: the two whose listing moved", got)
	}
	// A time the list cannot hold more finely has not moved.
	in.Source.Files.Matching[0].Modified = listedAt.Add(99 * time.Nanosecond)
	// An ETag that moved has.
	in.Source.Files.Matching[3].ETag = "\"9b2\""
	in.Source.Files.List["in/day-4.csv"] = plan.LoadedFile{Size: 400, Modified: listedAt, ETag: "\"1a0\"", SHA256: "dd"}
	if got := fmt.Sprint(in.FilesToHash()); got != "[1 2 3]" {
		t.Errorf("the files to hash are at %s, want [1 2 3]", got)
	}
	// Where every matching file is read, none is hashed to decide.
	for name, every := range map[string]func(*plan.Input){
		"full":           func(in *plan.Input) { in.Strategy = project.StrategyFull },
		"a full refresh": func(in *plan.Input) { in.FullRefresh = true },
		"no list":        func(in *plan.Input) { in.Source.Files.List = nil },
	} {
		in := dailyOrders()
		every(&in)
		if got := in.FilesToHash(); got != nil {
			t.Errorf("%s: the files to hash are at %v, want none", name, got)
		}
	}
}

func TestAnAppendLeavesLoadedFilesOutAndAChangedFileBlocksIt(t *testing.T) {
	in := dailyOrders()
	const decided = "reads [day-3.csv changed, day-4.csv new, day-5.csv new]; 2 loaded, relisted [day-2.csv]; hashed 2 (533 bytes); replaces false"
	if got := set(in.FileSet()); got != decided {
		t.Errorf("the file set is\n  %s\nwant\n  %s", got, decided)
	}
	d := plan.Decide(in)
	if d.Block == nil || d.Block.Code != engine.BlockChangedFile {
		t.Fatalf("the decision: %+v; want it blocked by changed_file", d)
	}
	if want := "1 loaded file changed on the source share since scoot loaded dw.stg.orders: in/day-3.csv; its rows are in the target and an append pipeline cannot take them back, so nothing is loaded: put back the bytes that were loaded, or run with --full-refresh to load dw.stg.orders again from the files that match now"; d.Block.Message != want {
		t.Errorf("the block is\n  %s\nwant\n  %s", d.Block.Message, want)
	}
	// The plan's document splits the file set all the same.
	entry := plan.Entry(in, d)
	if entry.Outcome != engine.PlanBlocked || entry.Files == nil || entry.Files.Loaded != 2 || entry.Files.Fetched != (engine.PlanFetched{Files: 2, Bytes: 533, Hashed: 2}) ||
		len(entry.Files.FileSet) != 3 || entry.Files.FileSet[0].Reason != engine.FileChanged || entry.Files.FileSet[1].Reason != engine.FileNew {
		t.Errorf("the entry's files: %+v", entry.Files)
	}

	// Several are counted, and named up to ten.
	many := dailyOrders()
	many.Source.Files.Matching = nil
	for day := 10; day < 22; day++ {
		name := fmt.Sprintf("in/day-%d.csv", day)
		many.Source.Files.Matching = append(many.Source.Files.Matching, plan.File{Name: name, Size: 1, Modified: listedAt, SHA256: "new"})
		many.Source.Files.List[name] = plan.LoadedFile{Size: 2, Modified: listedAt, SHA256: "old", Rows: 10}
	}
	d = plan.Decide(many)
	if d.Block == nil || !strings.Contains(d.Block.Message, "12 loaded files changed") || !strings.Contains(d.Block.Message, "in/day-19.csv and 2 more; their rows are") ||
		strings.Contains(d.Block.Message, "day-20") {
		t.Errorf("the block of twelve changed files: %+v", d.Block)
	}
}

func TestAnAppendReadsTheNewFilesAndRecordsAMovedListing(t *testing.T) {
	in := dailyOrders()
	// The third file has the bytes that were loaded after all.
	in.Source.Files.Matching[2].SHA256 = "cc"
	d := plan.Decide(in)
	if d.Block != nil || d.Action != engine.ActionInsert || d.ReadsNothing {
		t.Fatalf("the decision: %+v, block %+v; want an insert", d, d.Block)
	}
	const decided = "reads [day-4.csv new, day-5.csv new]; 3 loaded, relisted [day-2.csv, day-3.csv]; hashed 2 (533 bytes); replaces false"
	if got := set(d.Files); got != decided {
		t.Errorf("the file set is\n  %s\nwant\n  %s", got, decided)
	}
	if got := strings.Join(d.Files.Names(), " "); got != "in/day-4.csv in/day-5.csv" {
		t.Errorf("the names to read are %s", got)
	}

	// With nothing new the run reads nothing, and still records the listings.
	in.Source.Files.Matching = in.Source.Files.Matching[:3]
	in.Source.Files.Matched = 3
	d = plan.Decide(in)
	if !d.ReadsNothing || d.Action != "" || d.Block != nil {
		t.Fatalf("the decision with nothing new: %+v; want one that reads nothing", d)
	}
	if got, want := set(d.Files), "reads []; 3 loaded, relisted [day-2.csv, day-3.csv]; hashed 2 (533 bytes); replaces false"; got != want {
		t.Errorf("the file set is\n  %s\nwant\n  %s", got, want)
	}
	if entry := plan.Entry(in, d); entry.Outcome != engine.PlanWouldRun || entry.Action != nil || entry.Files.Loaded != 3 || len(entry.Files.FileSet) != 0 {
		t.Errorf("the entry: outcome %s, action %v, files %+v", entry.Outcome, entry.Action, entry.Files)
	}
}

func TestAFullPipelineAndAFullRefreshReadEveryMatchingFileAndReplaceTheList(t *testing.T) {
	const every = "reads [day-1.csv new, day-2.csv new, day-3.csv new, day-4.csv new, day-5.csv new]; 0 loaded, relisted []; hashed 0 (0 bytes); replaces true"
	full := dailyOrders()
	full.Strategy, full.Target.Strategy = project.StrategyFull, project.StrategyFull
	refresh := dailyOrders()
	refresh.FullRefresh = true
	for name, in := range map[string]plan.Input{"full": full, "a full refresh of an append": refresh} {
		for i := range in.Source.Files.Matching {
			in.Source.Files.Matching[i].SHA256 = "" // none was hashed
		}
		d := plan.Decide(in)
		if d.Block != nil {
			t.Errorf("%s is blocked: %s", name, d.Block.Message)
			continue
		}
		if got := set(d.Files); got != every {
			t.Errorf("%s: the file set is\n  %s\nwant\n  %s", name, got, every)
		}
	}
	// A protected pipeline is not refreshed, and its file set is not every
	// file either.
	refresh.Protected = true
	if d := plan.Decide(refresh); d.Skip == nil {
		t.Errorf("a full refresh of a protected pipeline: %+v; want it skipped", d)
	}
}

func TestATargetWithRowsAndNoListStopsAnAppend(t *testing.T) {
	in := dailyOrders()
	in.Source.Files.List = nil
	d := plan.Decide(in)
	if d.Block == nil || d.Block.Code != engine.BlockLoadedFilesMissing {
		t.Fatalf("the decision: %+v; want it blocked by loaded_files_missing", d)
	}
	for _, said := range []string{"dw.stg.orders has 40 rows and no list of loaded files", "--full-refresh"} {
		if !strings.Contains(d.Block.Message, said) {
			t.Errorf("the block is %q, want it to say %q", d.Block.Message, said)
		}
	}
	// A first run has no list and no rows: every file is new, and its files
	// become the list.
	first := dailyOrders()
	first.Source.Files.List, first.Target = nil, plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
	d = plan.Decide(first)
	if d.Block != nil || !d.FirstRun || len(d.Files.Read) != 5 || !d.Files.Replaces {
		t.Errorf("a first run: %+v, block %+v; want it to read the five files and make them the list", d, d.Block)
	}
	// So has a target that holds no row, and a full refresh.
	none := int64(0)
	empty := dailyOrders()
	empty.Source.Files.List, empty.Target.Rows = nil, &none
	refresh := dailyOrders()
	refresh.Source.Files.List, refresh.FullRefresh = nil, true
	for name, in := range map[string]plan.Input{"an empty target": empty, "a full refresh": refresh} {
		if d := plan.Decide(in); d.Block != nil || d.Files == nil || !d.Files.Replaces {
			t.Errorf("%s: %+v, block %+v; want it to run and make its files the list", name, d, d.Block)
		}
	}
}

func TestALoadedFileThatCannotBeHashedBlocksThePipeline(t *testing.T) {
	in := dailyOrders()
	in.Source.Files.Matching[1].SHA256, in.Source.Files.Matching[2].SHA256 = "", ""
	in.Source.Files.Unhashed = "the data file in/day-2.csv is no longer there"
	d := plan.Decide(in)
	if d.Block == nil || d.Block.Code != engine.FailExtractFailed || !strings.Contains(d.Block.Message, "in/day-2.csv is no longer there") {
		t.Errorf("the decision: %+v, block %+v; want it blocked by extract_failed with why", d, d.Block)
	}
}

// What stops every run of the pipeline is said before anything of its files.
func TestAChangedStrategyIsSaidBeforeAChangedFile(t *testing.T) {
	in := dailyOrders()
	in.Target.Strategy = project.StrategyFull
	if d := plan.Decide(in); d.Block == nil || d.Block.Code != engine.BlockStrategyChanged {
		t.Errorf("the decision: %+v, block %+v; want it blocked by strategy_changed", d, d.Block)
	}
}
