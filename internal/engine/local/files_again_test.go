package local_test

// A file pipeline that is asked to read again, and one whose declaration or
// whose list of loaded files is not what the last run left (file sources spec
// #394, sections 14, 15 and 17; issue #408), tested at the engine interface:
// the rows in the target, the list in _scoot, the plan document and what a
// run says. Every file is generated here, under made-up names.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// planWith is the plan's one entry under the options given.
func (s share) planWith(t *testing.T, req engine.PlanRequest) engine.PipelinePlan {
	t.Helper()
	req.ProjectDir = s.dir
	result, err := local.New(engine.Options{LookupEnv: env(s.vars)}).Plan(within(t), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Pipelines) != 1 {
		t.Fatalf("the plan has %d pipelines, want 1", len(result.Pipelines))
	}
	return result.Pipelines[0]
}

// runsWith runs the project under the options given, and fails the test
// unless the pipeline succeeded.
func (s share) runsWith(t *testing.T, req engine.RunRequest) (engine.RunResult, *events) {
	t.Helper()
	req.ProjectDir = s.dir
	result, evs, err := runWith(t, env(s.vars), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	loaded(t, result)
	return result, evs
}

// codes are the codes of what a run warned of, in its order.
func codes(evs *events) string {
	var out []string
	for _, ev := range evs.list {
		if ev.Level == engine.LevelWarn {
			if ev.Code == nil {
				out = append(out, "none: "+ev.Message)
				continue
			}
			out = append(out, string(*ev.Code))
		}
	}
	return strings.Join(out, " ")
}

// planCodes are the codes of what a plan warns of, in its order.
func planCodes(entry engine.PipelinePlan) string {
	var out []string
	for _, w := range entry.Warnings {
		out = append(out, string(w.Code))
	}
	return strings.Join(out, " ")
}

// said is whether a run logged a line that holds the text.
func said(evs *events, text string) bool {
	for _, ev := range evs.list {
		if strings.Contains(ev.Message, text) {
			return true
		}
	}
	return false
}

// anew writes the orders pipeline's file again, with other columns.
func (s share) anew(t *testing.T, files, strategy, columns string) {
	t.Helper()
	writeIn(t, s.dir, map[string]string{
		"pipelines/orders.yaml": "source: share\nfiles: " + files + "\nformat: csv\ntarget: " + s.f.Table("orders") + "\nstrategy: " + strategy + "\n" + columns,
	})
}

// elsewhere has the source's root be another folder, and gives the share
// there.
func (s share) elsewhere(t *testing.T) share {
	t.Helper()
	s.root = t.TempDir()
	s.vars["SHARE_ROOT"] = s.root
	return s
}

const mergedByOrder = "merge\nkey: [order_no]"

func TestARereadOfAMergeReadsEveryFileAgainAndKeepsWhatIsGone(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", mergedByOrder)
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	s.put(t, "in/orders-3.csv", wednesdayOrders)
	loaded(t, first(s.run(t)))
	// Someone spoils the target, and one file is gone.
	f.Exec("UPDATE " + f.Table("orders") + " SET units = 0")
	s.remove(t, "in/orders-3.csv")
	s.put(t, "in/orders-4.csv", ordersHeader+order("A-0009", 4))

	entry := s.planWith(t, engine.PlanRequest{Reread: true})
	theyAre(t, "the plan's file set is", fileSetOf(entry), "in/orders-1.csv reread, in/orders-2.csv reread, in/orders-4.csv new; 0 loaded")
	result, evs := s.runsWith(t, engine.RunRequest{Reread: true})
	theyAre(t, "the target holds", s.units(t), "A-0001=5 A-0002=1 A-0003=2 A-0004=0 A-0005=0 A-0006=0 A-0009=4")
	theyAre(t, "the list is", s.recorded(result.RunID), "in/orders-1.csv=2* in/orders-2.csv=1* in/orders-3.csv=3 in/orders-4.csv=1*")
	if got, want := closingLine(t, evs), "; 1 new data file, 2 reread, 0 left out as loaded"; !strings.HasSuffix(got, want) {
		t.Errorf("the closing line is %q, want it to end %q", got, want)
	}
	theyAre(t, "the reason recorded for the read is", strings.Join(s.lines("SELECT read_reason FROM _scoot.pipeline_runs WHERE run_id = N'"+result.RunID+"'"), " "), "reread")
	if !said(evs, "this run reads each of the 3 matching files, those already loaded too") || codes(evs) != "" {
		t.Errorf("the run warned %q, want no warning and a line that says what the reread reads", codes(evs))
	}
}

func TestARereadOfAGroupReplaceReplacesEveryGroup(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "sales-{month}_*.csv", "[month]", byMonthDate)
	s.put(t, "sales-2026-01_a.csv", sold("A-1,1"))
	s.put(t, "sales-2026-01_b.csv", sold("B-1,2"))
	s.put(t, "sales-2026-02_a.csv", sold("C-1,3"))
	s.put(t, "sales-2026-03_a.csv", sold("D-1,4"))
	loaded(t, first(s.run(t)))
	f.Exec("UPDATE " + f.Table("sales") + " SET units = 0")
	// One file goes from a month that still has one, and a month's only file.
	s.remove(t, "sales-2026-01_b.csv")
	s.remove(t, "sales-2026-03_a.csv")

	entry := s.planWith(t, engine.PlanRequest{Reread: true})
	theyAre(t, "the plan's file set is", fileSetOf(entry), "sales-2026-01_a.csv reread, sales-2026-02_a.csv reread; 0 loaded")
	theyAre(t, "the plan warns of", planCodes(entry), "loaded_files_gone")
	result, evs := s.runsWith(t, engine.RunRequest{Reread: true})
	theyAre(t, "the run warned", warnedOnce(t, evs, engine.WarnLoadedFilesGone), entry.Warnings[0].Message)
	theyAre(t, "the target holds", s.salesHeld(), "A-1:1 C-1:3 D-1:0")
	theyAre(t, "the list is", s.recorded(result.RunID), "sales-2026-01_a.csv=1* sales-2026-02_a.csv=1* sales-2026-03_a.csv=1")
}

func TestAFullRefreshWarnsFirstAndTheListBecomesTheFilesThatMatchNow(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	loaded(t, first(s.run(t)))
	s.remove(t, "in/orders-1.csv")

	entry := s.planWith(t, engine.PlanRequest{FullRefresh: true})
	if planCodes(entry) != "loaded_files_gone" || !strings.Contains(entry.Warnings[0].Message, "in/orders-1.csv") || !strings.Contains(entry.Warnings[0].Message, "the 2 rows it gave will not come back") {
		t.Fatalf("the plan warns %+v, want loaded_files_gone with the file and its 2 rows", entry.Warnings)
	}
	result, evs := s.runsWith(t, engine.RunRequest{FullRefresh: true})
	theyAre(t, "the run warned", warnedOnce(t, evs, engine.WarnLoadedFilesGone), entry.Warnings[0].Message)
	theyAre(t, "the target holds", s.orderNumbers(t), "A-0003")
	theyAre(t, "the list is", s.recorded(result.RunID), "in/orders-2.csv=1*")
}

func TestANewColumnLeavesTheRowsOfLoadedFilesNullUntilAReread(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", mergedByOrder)
	const narrow = "columns:\n  order_no: nvarchar(20)\n  units: int\n"
	s.anew(t, "in/orders-*.csv", mergedByOrder, narrow)
	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))
	s.anew(t, "in/orders-*.csv", mergedByOrder, narrow+"  net: decimal(9,2)\n")
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	nets := func() string {
		return strings.Join(s.lines("SELECT CONCAT(order_no, N'=', ISNULL(CONVERT(nvarchar(20), net), N'NULL')) FROM "+f.Table("orders")+" ORDER BY order_no"), " ")
	}

	entry := s.ordersPlan(t)
	theyAre(t, "the plan's file set is", fileSetOf(entry), "in/orders-2.csv new; 1 loaded")
	theyAre(t, "the plan warns of", planCodes(entry), "reading_changed loaded_files_lack_column")
	result, evs := s.run(t)
	loaded(t, result)
	theyAre(t, "the run warned of", codes(evs), planCodes(entry))
	if message := entry.Warnings[1].Message; !strings.Contains(message, "--reread") || !said(evs, message) {
		t.Errorf("the plan warns %q, want it to name --reread and the run to say the same", message)
	}
	theyAre(t, "the target holds", nets(), "A-0001=NULL A-0002=NULL A-0003=7.00")

	_, evs = s.runsWith(t, engine.RunRequest{Reread: true})
	theyAre(t, "the reread warned of", codes(evs), "")
	theyAre(t, "after the reread the target holds", nets(), "A-0001=10.00 A-0002=2.50 A-0003=7.00")
}

func TestASweepOfAFilePipelineSaysItHasNoEffect(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", mergedByOrder)
	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))
	// Nothing is new, and it is said all the same.
	for _, when := range []string{"with nothing new", "with a new file"} {
		entry := s.planWith(t, engine.PlanRequest{Sweep: true})
		if entry.Sweep == nil || entry.Sweep.Compares || entry.Sweep.NoEffect == nil || !strings.Contains(*entry.Sweep.NoEffect, "--reread") {
			t.Fatalf("%s the plan's sweep is %+v, want no effect with --reread named", when, entry.Sweep)
		}
		_, evs := s.runsWith(t, engine.RunRequest{Sweep: true})
		if want := "--sweep has no effect on orders: " + *entry.Sweep.NoEffect; !said(evs, want) {
			t.Errorf("%s the run did not say %q", when, want)
		}
		s.put(t, "in/orders-2.csv", tuesdayOrders)
	}
	theyAre(t, "the target holds", s.units(t), "A-0001=5 A-0002=1 A-0003=2")
}

func TestAMovedRootIsWarnedOfOnceAndEveryFileIsToldByItsBytes(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	s.touch(t, "in/orders-1.csv")
	loaded(t, first(s.run(t)))
	was := s.root

	// The files are elsewhere now, under their names. Nothing is new.
	s = s.elsewhere(t)
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.touch(t, "in/orders-1.csv")
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	entry := s.ordersPlan(t)
	theyAre(t, "the plan's file set is", fileSetOf(entry), "; 2 loaded")
	if entry.Files.Fetched.Hashed != 2 {
		t.Errorf("the plan hashed %d files, want both", entry.Files.Fetched.Hashed)
	}
	if planCodes(entry) != "root_moved" || !strings.Contains(entry.Warnings[0].Message, was) || !strings.Contains(entry.Warnings[0].Message, s.root) {
		t.Fatalf("the plan warns %+v, want root_moved with both roots", entry.Warnings)
	}
	result, evs := s.run(t)
	loaded(t, result)
	theyAre(t, "the run warned", warnedOnce(t, evs, engine.WarnRootMoved), entry.Warnings[0].Message)
	theyAre(t, "the target holds", s.orderNumbers(t), "A-0001 A-0002 A-0003")

	// Once: the run recorded where the files are, though it read none.
	entry = s.ordersPlan(t)
	if planCodes(entry) != "" || entry.Files.Fetched.Hashed != 0 {
		t.Errorf("the next plan warns of %q and hashed %d files, want neither", planCodes(entry), entry.Files.Fetched.Hashed)
	}
	if held := mssql.String(one(t, f, "SELECT CONCAT(kind, N' ', run_id) FROM _scoot.load_state WHERE project = N'"+f.Project+"'")); held != "loaded_files "+result.RunID {
		t.Errorf("the record beside the list is %q, want it to be of the run that warned", held)
	}

	// The root moves again, and a file has the listing it was loaded with and
	// other bytes: only the move has it looked at.
	s = s.elsewhere(t)
	s.put(t, "in/orders-1.csv", strings.Replace(mondayOrders, "A-0002,1,", "A-0002,7,", 1))
	s.touch(t, "in/orders-1.csv")
	entry = s.ordersPlan(t)
	if entry.Block == nil || entry.Block.Code != engine.BlockChangedFile {
		t.Fatalf("the plan's block is %+v, want changed_file", entry.Block)
	}
	if message := fileRunFailed(t, first(s.run(t)), engine.BlockChangedFile); message != entry.Block.Message {
		t.Errorf("the run failed with %q, and the plan with %q", message, entry.Block.Message)
	}
	// A run that failed recorded nothing, so the next one hashes again.
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.touch(t, "in/orders-1.csv")
	s.put(t, "in/orders-3.csv", wednesdayOrders)
	_, evs = s.runsWith(t, engine.RunRequest{})
	theyAre(t, "the run after the failed one warned of", codes(evs), "root_moved")
	theyAre(t, "the target holds", s.orderNumbers(t), "A-0001 A-0002 A-0003 A-0004 A-0005 A-0006")
}

func TestAfterAMoveARenamedLoadedFileStopsAnAppendUntilItIsAccepted(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/**/*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))
	s = s.elsewhere(t)
	s.put(t, "in/2026/orders-1.csv", mondayOrders)
	s.put(t, "in/2026/orders-2.csv", tuesdayOrders)

	entry := s.ordersPlan(t)
	if entry.Block == nil || entry.Block.Code != engine.BlockLoadedFileRenamed || !strings.Contains(entry.Block.Message, "in/2026/orders-1.csv (loaded as in/orders-1.csv)") {
		t.Fatalf("the plan's block is %+v, want loaded_file_renamed with both names", entry.Block)
	}
	if message := fileRunFailed(t, first(s.run(t)), engine.BlockLoadedFileRenamed); message != entry.Block.Message {
		t.Errorf("the run failed with %q, and the plan with %q", message, entry.Block.Message)
	}
	theyAre(t, "the target holds", s.orderNumbers(t), "A-0001 A-0002")

	if _, err := s.accept(t, false, "in/2026/orders-1.csv"); err != nil {
		t.Fatal(err)
	}
	_, evs := s.runsWith(t, engine.RunRequest{})
	theyAre(t, "the run after the file was accepted warned of", codes(evs), "root_moved")
	theyAre(t, "the target holds", s.orderNumbers(t), "A-0001 A-0002 A-0003")
}

func TestAnotherWayOfReadingIsWarnedOfOnceAndAnotherPatternOrNameIsNot(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", mergedByOrder)
	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))

	// Another pattern and another name of the source are nothing.
	writeIn(t, s.dir, map[string]string{"sources/depot.yaml": "type: local\nroot: {env: SHARE_ROOT}\n"})
	writeIn(t, s.dir, map[string]string{
		"pipelines/orders.yaml": "source: depot\nfiles: in/*.csv\nformat: csv\ntarget: " + f.Table("orders") + "\nstrategy: " + mergedByOrder + "\n" + ordersColumns,
	})
	entry := s.ordersPlan(t)
	theyAre(t, "the plan under another pattern and source name warns of", planCodes(entry), "")
	theyAre(t, "and its file set is", fileSetOf(entry), "; 1 loaded")
	if entry.Files.Fetched.Files != 0 {
		t.Errorf("it read %d files, want none", entry.Files.Fetched.Files)
	}

	s.anew(t, "in/*.csv", mergedByOrder+"\ncsv:\n  null_words: [none]", ordersColumns)
	entry = s.ordersPlan(t)
	theyAre(t, "the plan under another csv block warns of", planCodes(entry), "reading_changed")
	theyAre(t, "and its file set is", fileSetOf(entry), "; 1 loaded")
	_, evs := s.runsWith(t, engine.RunRequest{})
	theyAre(t, "the run warned", warnedOnce(t, evs, engine.WarnReadingChanged), entry.Warnings[0].Message)
	_, evs = s.runsWith(t, engine.RunRequest{})
	theyAre(t, "the next run warned of", codes(evs), "")
}

func TestAMissingListIsWarnedOfUnderMergeAndTheListIsMadeAnew(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", mergedByOrder)
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	loaded(t, first(s.run(t)))
	f.Exec("DELETE FROM _scoot.load_state WHERE project = N'" + f.Project + "'")

	entry := s.ordersPlan(t)
	theyAre(t, "the plan's file set is", fileSetOf(entry), "in/orders-1.csv new, in/orders-2.csv new; 0 loaded")
	theyAre(t, "the plan warns of", planCodes(entry), "loaded_files_missing")
	result, evs := s.run(t)
	loaded(t, result)
	theyAre(t, "the run warned", warnedOnce(t, evs, engine.WarnLoadedFilesMissing), entry.Warnings[0].Message)
	theyAre(t, "the list is", s.recorded(result.RunID), "in/orders-1.csv=2* in/orders-2.csv=1*")
	theyAre(t, "the target holds", s.units(t), "A-0001=5 A-0002=1 A-0003=2")
	_, evs = s.runsWith(t, engine.RunRequest{})
	theyAre(t, "the next run warned of", codes(evs), "")
}

func TestADamagedListStopsAMergeUntilARereadAndAnAppendUntilAFullRefresh(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", mergedByOrder)
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	loaded(t, first(s.run(t)))
	damage := func() {
		f.Exec("UPDATE _scoot.load_state SET document = N'{}' WHERE project = N'" + f.Project + "'")
	}
	stopped := func(option string) {
		t.Helper()
		entry := s.ordersPlan(t)
		if entry.Block == nil || entry.Block.Code != engine.BlockLoadStateDamaged || !strings.Contains(entry.Block.Message, "run with "+option) {
			t.Fatalf("the plan's block is %+v, want load_state_damaged with %s named", entry.Block, option)
		}
		if message := fileRunFailed(t, first(s.run(t)), engine.BlockLoadStateDamaged); message != entry.Block.Message {
			t.Errorf("the run failed with %q, and the plan with %q", message, entry.Block.Message)
		}
	}
	damage()
	stopped("--reread")
	theyAre(t, "the file set of a reread is", fileSetOf(s.planWith(t, engine.PlanRequest{Reread: true})), "in/orders-1.csv reread, in/orders-2.csv reread; 0 loaded")
	result, _ := s.runsWith(t, engine.RunRequest{Reread: true})
	theyAre(t, "after the reread the list is", s.recorded(result.RunID), "in/orders-1.csv=2* in/orders-2.csv=1*")
	theyAre(t, "and the plan's file set", fileSetOf(s.ordersPlan(t)), "; 2 loaded")

	s.anew(t, "in/orders-*.csv", "append", ordersColumns)
	s.runsWith(t, engine.RunRequest{FullRefresh: true})
	damage()
	stopped("--full-refresh")
	result, _ = s.runsWith(t, engine.RunRequest{FullRefresh: true})
	theyAre(t, "after the full refresh the list is", s.recorded(result.RunID), "in/orders-1.csv=2* in/orders-2.csv=1*")
	theyAre(t, "the target holds", s.orderNumbers(t), "A-0001 A-0002 A-0003")
}

func TestARereadOfAnAppendOverDataFilesIsRefused(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))
	_, _, err := runWith(t, env(s.vars), engine.RunRequest{ProjectDir: s.dir, Reread: true}, nil)
	refusedWith(t, err, engine.CodeRereadRefused)
	theyAre(t, "the target holds", s.orderNumbers(t), "A-0001 A-0002")
}

// After a move every file is hashed, and one that is still being written may
// not be readable yet: it waits, and fails no run.
func TestAfterAMoveAFileStillSettlingThatCannotBeReadWaits(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newSettling(t, f, "sales-*.csv", "append")
	long := noon.Add(-24 * time.Hour)
	s.putAt(t, "sales-1.csv", sold("A-1,1"), long)
	loaded(t, first(s.runAt(t, noon, nil)))
	s = s.elsewhere(t)
	s.putAt(t, "sales-1.csv", sold("A-1,1"), long)
	s.putAt(t, "sales-2.csv", sold("B-1,2"), noon)
	path := filepath.Join(s.root, "sales-2.csv")
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	if file, err := os.Open(path); err == nil {
		file.Close()
		t.Skip("whoever runs the tests may read any file")
	}

	entry := s.planAt(t, noon)
	theyAre(t, "the plan's file set is", fileSetOf(entry), "; 1 loaded")
	theyAre(t, "the plan warns of", planCodes(entry), "root_moved")
	result, evs := s.runAt(t, noon, nil)
	loaded(t, result)
	theyAre(t, "the run warned of", codes(evs), "root_moved")

	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	result, evs = s.runAt(t, noon.Add(time.Hour), nil)
	loaded(t, result)
	theyAre(t, "the run once it settled warned of", codes(evs), "")
	theyAre(t, "the target holds", s.salesHeld(), "A-1:1 B-1:2")
}

// status works out the new files of a run as those read less the changed
// ones, those read with their group and those read for a reread. Under a
// reread neither of the first two says what the loaded files read were:
// both are 0, and the files are counted as read for the reread (the owner's
// ruling on entry 10 of the calls; status_settling_reread_counts_test.go).
func TestStatusCallsNoFileOfARereadNewOrReadWithItsGroup(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", mergedByOrder)
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	// The first run of a target reads what is new, a reread or not.
	result, _ := s.runsWith(t, engine.RunRequest{Reread: true})
	theyAre(t, "a first run under --reread", s.readCounts(t, "orders", result.RunID), "2 read, 0 changed, 0 with their group, not recorded []")

	result, _ = s.runsWith(t, engine.RunRequest{Reread: true})
	theyAre(t, "a reread", s.readCounts(t, "orders", result.RunID), "2 read, 0 changed, 0 with their group, not recorded []")

	// Nor is an accepted file, which the closing line counts as such.
	s.put(t, "in/orders-3.csv", wednesdayOrders)
	if _, err := s.accept(t, false, "in/orders-3.csv"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.forget(t, false, "in/orders-1.csv", "in/orders-2.csv"); err != nil {
		t.Fatal(err)
	}
	result, evs := s.runsWith(t, engine.RunRequest{Reread: true})
	theyAre(t, "a reread of new files and an accepted one", s.readCounts(t, "orders", result.RunID), "3 read, 0 changed, 0 with their group, not recorded []")
	if got, want := closingLine(t, evs), "; 2 new data files, 1 accepted, 0 left out as loaded"; !strings.HasSuffix(got, want) {
		t.Errorf("the closing line is %q, want it to end %q", got, want)
	}
}
