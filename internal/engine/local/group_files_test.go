package local_test

// Group replace reads whole groups of data files (file sources spec #394,
// section 15; ADR 0022; issue #407), tested at the engine interface: the rows
// in the target, the list of loaded files in _scoot, the plan document and
// what a run says. Every file is generated here, under made-up names.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// newGroups is a share whose pipeline, sales, reads what the pattern picks
// under group replace. columns are the entries of its file columns.
func newGroups(t *testing.T, f *testdb.Fixture, pattern, groupBy, columns string) share {
	t.Helper()
	s := newSales(t, f, pattern, columns)
	s.groupBy(t, pattern, groupBy, columns)
	return s
}

// groupBy writes the pipeline file again.
func (s share) groupBy(t *testing.T, pattern, groupBy, columns string) {
	t.Helper()
	writeIn(t, s.dir, map[string]string{
		"pipelines/sales.yaml": "source: share\nfiles: '" + pattern + "'\nformat: csv\ntarget: " + s.f.Table("sales") +
			"\nstrategy: group_replace\ngroup_by: " + groupBy + "\n" + salesColumns + columns,
	})
}

// sold is a data file of the sales columns with a row for each order.
func sold(orders ...string) string {
	return "order_no,units\n" + strings.Join(orders, "\n") + "\n"
}

func (s share) remove(t *testing.T, name string) {
	t.Helper()
	if err := os.Remove(filepath.Join(s.root, filepath.FromSlash(name))); err != nil {
		t.Fatal(err)
	}
}

// salesHeld is each row of the target as its order and units, in order.
func (s share) salesHeld() string {
	return strings.Join(s.lines("SELECT CONCAT(order_no, N':', units) FROM "+s.f.Table("sales")+" ORDER BY order_no, units"), " ")
}

// recorded is the list of loaded files: each name with its rows, and a mark
// where the run given is the one that loaded it.
func (s share) recorded(runID string) string {
	return strings.Join(s.lines(`SELECT CONCAT(file_name COLLATE DATABASE_DEFAULT, N'=', rows_loaded, CASE WHEN run_id = N'`+runID+`' THEN N'*' END, CASE WHEN accepted = 1 THEN N'(accepted)' END)
FROM _scoot.loaded_files WHERE project = N'`+s.f.Project+`' ORDER BY file_name`), " ")
}

// fileSetOf is a plan entry's file set in one line, and how many matching
// files it leaves out as loaded.
func fileSetOf(entry engine.PipelinePlan) string {
	var out []string
	for _, file := range entry.Files.FileSet {
		out = append(out, file.Name+" "+string(file.Reason))
	}
	return fmt.Sprintf("%s; %d loaded", strings.Join(out, ", "), entry.Files.Loaded)
}

// theyAre checks one line of what a run or a plan left.
func theyAre(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n  %s\nwant\n  %s", what, got, want)
	}
}

func (s share) wouldRead(t *testing.T, want string) engine.PipelinePlan {
	t.Helper()
	entry := s.plan(t)
	if entry.Block != nil {
		t.Fatalf("the plan is blocked: %s: %s", entry.Block.Code, entry.Block.Message)
	}
	theyAre(t, "the plan's file set is", fileSetOf(entry), want)
	return entry
}

const byMonthDate = "  month: {type: date, format: yyyy-MM}\n"

func TestAMonthInTwoFilesEndsAsBothFilesRowsWhenTheSecondComesADayLater(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "sales-{month}_*.csv", "[month]", byMonthDate)
	s.put(t, "sales-2026-01_a.csv", sold("A-1,1", "A-2,2"))
	s.put(t, "sales-2025-12_a.csv", sold("D-1,9"))
	loaded(t, first(s.run(t)))
	theyAre(t, "after the first day the target holds", s.salesHeld(), "A-1:1 A-2:2 D-1:9")

	s.put(t, "sales-2026-01_b.csv", sold("B-1,3"))
	s.wouldRead(t, "sales-2026-01_a.csv group_read_again, sales-2026-01_b.csv new; 1 loaded")
	result, evs := s.run(t)
	p := loaded(t, result)
	theyAre(t, "after the second day the target holds", s.salesHeld(), "A-1:1 A-2:2 B-1:3 D-1:9")
	if *p.RowsExtracted != 3 || *p.RowsDeleted != 2 || *p.RowsInserted != 3 || p.GroupsReplaced == nil || *p.GroupsReplaced != 1 {
		t.Errorf("the change summary is %s, want 3 rows extracted and inserted, 2 deleted, in 1 group", summary(p))
	}
	theyAre(t, "the list is", s.recorded(result.RunID), "sales-2025-12_a.csv=1 sales-2026-01_a.csv=2* sales-2026-01_b.csv=1*")
	if got, want := closingLine(t, evs), "; 1 new data file, 1 read again with its group, 1 left out as loaded"; !strings.HasSuffix(got, want) {
		t.Errorf("the closing line is %q, want it to end %q", got, want)
	}
	if said := warningLines(evs); len(said) > 0 {
		t.Errorf("the run warned: %q", said)
	}

	// Nothing has moved: no group is read.
	s.wouldRead(t, "; 3 loaded")
	result, evs = s.run(t)
	if p := loaded(t, result); *p.RowsExtracted != 0 || *p.RowsDeleted != 0 {
		t.Errorf("the change summary of a run with nothing new is %s, want no row", summary(p))
	}
	if got := closingLine(t, evs); !strings.Contains(got, "the 3 matching files are loaded already") {
		t.Errorf("the closing line is %q, want it to say that nothing is new", got)
	}
	theyAre(t, "after a run with nothing new the target holds", s.salesHeld(), "A-1:1 A-2:2 B-1:3 D-1:9")
}

func TestGroupingByTheFilesNameReplacesExactlyACorrectedFilesOwnRows(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "sales-*.csv", "[SOURCE_FILE]", "  source_file: {from: file_name}\n")
	s.put(t, "sales-1.csv", sold("A-1,1", "A-2,2", "A-3,3"))
	s.put(t, "sales-2.csv", sold("A-1,7", "B-1,8"))
	loaded(t, first(s.run(t)))

	// The first file is corrected: a row goes, one changes and one comes.
	s.put(t, "sales-1.csv", sold("A-1,1", "A-2,20", "A-4,4", "A-5,5"))
	s.wouldRead(t, "sales-1.csv changed; 1 loaded")
	result, evs := s.run(t)
	p := loaded(t, result)
	if *p.RowsDeleted != 3 || *p.RowsInserted != 4 {
		t.Errorf("the change summary is %s, want 3 rows deleted and 4 inserted", summary(p))
	}
	theyAre(t, "the target holds", s.salesHeld(), "A-1:1 A-1:7 A-2:20 A-4:4 A-5:5 B-1:8")
	theyAre(t, "the list is", s.recorded(result.RunID), "sales-1.csv=4* sales-2.csv=2")
	if got, want := closingLine(t, evs), "; 0 new data files, 1 changed, 1 left out as loaded"; !strings.HasSuffix(got, want) {
		t.Errorf("the closing line is %q, want it to end %q", got, want)
	}
}

// Without a grouping column from the file's name nothing says which groups a
// file holds before it is read: a row number is no such column.
func TestWithNoGroupingColumnFromTheNameEveryMatchingFileIsOneGroup(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "sales-{month}.csv", "[order_no]", byMonthDate+"  source_file: {from: file_name}\n  source_row: {from: row_number}\n")
	s.put(t, "sales-2026-01.csv", sold("A-1,1", "A-2,2"))
	s.put(t, "sales-2026-02.csv", sold("A-1,10"))
	loaded(t, first(s.run(t)))

	// A touched file is no reason to read a group.
	s.touch(t, "sales-2026-01.csv")
	s.wouldRead(t, "; 2 loaded")
	result := first(s.run(t))
	if p := loaded(t, result); *p.RowsExtracted != 0 {
		t.Errorf("a run after a touch extracted %d rows, want none", *p.RowsExtracted)
	}

	// It is read as any other once its group is.
	s.touch(t, "sales-2026-02.csv")
	s.put(t, "sales-2026-03.csv", sold("A-2,20", "C-1,30"))
	s.wouldRead(t, "sales-2026-01.csv group_read_again, sales-2026-02.csv group_read_again, sales-2026-03.csv new; 0 loaded")
	result, evs := s.run(t)
	loaded(t, result)
	theyAre(t, "the target holds", s.salesHeld(), "A-1:1 A-1:10 A-2:2 A-2:20 C-1:30")
	theyAre(t, "the list is", s.recorded(result.RunID), "sales-2026-01.csv=2* sales-2026-02.csv=1* sales-2026-03.csv=2*")
	if got, want := closingLine(t, evs), "; 1 new data file, 2 read again with their group, 0 left out as loaded"; !strings.HasSuffix(got, want) {
		t.Errorf("the closing line is %q, want it to end %q", got, want)
	}

	// A changed file reads them all again too.
	s.put(t, "sales-2026-01.csv", sold("A-1,1"))
	s.wouldRead(t, "sales-2026-01.csv changed, sales-2026-02.csv group_read_again, sales-2026-03.csv group_read_again; 0 loaded")
}

// warnedOnce is the one warning a run logged under a code.
func warnedOnce(t *testing.T, evs *events, code engine.WarningCode) string {
	t.Helper()
	var said []string
	for _, ev := range evs.list {
		if ev.Level == engine.LevelWarn && ev.Code != nil && *ev.Code == code {
			said = append(said, ev.Message)
		}
	}
	if len(said) != 1 || len(warningLines(evs)) != 1 {
		t.Fatalf("the run warned %q; want one warning, %s, with its code", warningLines(evs), code)
	}
	return said[0]
}

func TestALoadedFileGoneFromTheSourceLeavesItsGroupWhenTheGroupIsReadAgain(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "sales-{month}_*.csv", "[month]", byMonthDate)
	s.put(t, "sales-2026-01_a.csv", sold("A-1,1", "A-2,2"))
	s.put(t, "sales-2026-01_b.csv", sold("B-1,3"))
	s.put(t, "sales-2026-02_a.csv", sold("C-1,4"))
	s.put(t, "sales-2026-02_b.csv", sold("D-1,5"))
	loaded(t, first(s.run(t)))

	// Two files go, of two months. Nothing arrives, so nothing changes.
	s.remove(t, "sales-2026-01_a.csv")
	s.remove(t, "sales-2026-02_a.csv")
	if entry := s.wouldRead(t, "; 2 loaded"); len(entry.Warnings) != 0 {
		t.Errorf("the plan warns %+v of files gone from groups that are not read", entry.Warnings)
	}
	result, evs := s.run(t)
	loaded(t, result)
	theyAre(t, "with two files gone the target holds", s.salesHeld(), "A-1:1 A-2:2 B-1:3 C-1:4 D-1:5")
	if said := warningLines(evs); len(said) > 0 {
		t.Errorf("the run warned: %q", said)
	}

	// Then a file of January does, and January becomes the files that match.
	s.put(t, "sales-2026-01_c.csv", sold("E-1,6"))
	entry := s.wouldRead(t, "sales-2026-01_b.csv group_read_again, sales-2026-01_c.csv new; 1 loaded")
	if len(entry.Warnings) != 1 || entry.Warnings[0].Code != engine.WarnLoadedFilesGone {
		t.Fatalf("the plan warns %+v, want loaded_files_gone alone", entry.Warnings)
	}
	for _, said := range []string{"1 loaded file", "sales-2026-01_a.csv", "2 rows", "will not come back"} {
		if !strings.Contains(entry.Warnings[0].Message, said) {
			t.Errorf("the warning is %q, want it to say %q", entry.Warnings[0].Message, said)
		}
	}
	result, evs = s.run(t)
	loaded(t, result)
	theyAre(t, "the run warned", warnedOnce(t, evs, engine.WarnLoadedFilesGone), entry.Warnings[0].Message)
	theyAre(t, "after the group was read again the target holds", s.salesHeld(), "B-1:3 C-1:4 D-1:5 E-1:6")
	theyAre(t, "the list is", s.recorded(result.RunID), "sales-2026-01_b.csv=1* sales-2026-01_c.csv=1* sales-2026-02_a.csv=1 sales-2026-02_b.csv=1")

	// Put back, the file is new again, and its rows return with its group.
	s.put(t, "sales-2026-01_a.csv", sold("A-1,1", "A-2,2"))
	s.wouldRead(t, "sales-2026-01_a.csv new, sales-2026-01_b.csv group_read_again, sales-2026-01_c.csv group_read_again; 1 loaded")
	loaded(t, first(s.run(t)))
	theyAre(t, "with the file put back the target holds", s.salesHeld(), "A-1:1 A-2:2 B-1:3 C-1:4 D-1:5 E-1:6")
}

func TestAnAcceptedFileIsReadWhenItsGroupIsReadAgain(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "sales-{month}_*.csv", "[month]", byMonthDate)
	s.put(t, "sales-2026-01_a.csv", sold("A-1,1"))
	s.put(t, "sales-2026-02_a.csv", sold("C-1,4"))
	loaded(t, first(s.run(t)))
	broken := sold("B-1,three")
	s.put(t, "sales-2026-01_b.csv", broken)
	s.put(t, "sales-2026-02_b.csv", sold("D-1,5"))
	if _, err := s.engine().AcceptFiles(within(t), engine.FilesChangeRequest{
		ProjectDir: s.dir, Pipeline: "sales", Files: []string{"sales-2026-01_b.csv", "sales-2026-02_b.csv"},
	}); err != nil {
		t.Fatal(err)
	}
	s.wouldRead(t, "; 4 loaded")

	// February is read again, and its accepted file with it.
	s.put(t, "sales-2026-02_c.csv", sold("E-1,6"))
	entry := s.wouldRead(t, "sales-2026-02_a.csv group_read_again, sales-2026-02_b.csv accepted, sales-2026-02_c.csv new; 2 loaded")
	if len(entry.Warnings) != 1 || entry.Warnings[0].Code != engine.WarnAcceptedFilesRead || !strings.Contains(entry.Warnings[0].Message, "1 accepted file") ||
		!strings.Contains(entry.Warnings[0].Message, "sales-2026-02_b.csv") || strings.Contains(entry.Warnings[0].Message, "every matching file") {
		t.Errorf("the plan warns %+v, want accepted_files_read, of the one read with its group", entry.Warnings)
	}
	result, evs := s.run(t)
	loaded(t, result)
	warnedOnce(t, evs, engine.WarnAcceptedFilesRead)
	theyAre(t, "the target holds", s.salesHeld(), "A-1:1 C-1:4 D-1:5 E-1:6")
	theyAre(t, "the list is", s.recorded(result.RunID), "sales-2026-01_a.csv=1 sales-2026-01_b.csv=0(accepted) sales-2026-02_a.csv=1* sales-2026-02_b.csv=1* sales-2026-02_c.csv=1*")
	if got, want := closingLine(t, evs), "; 1 new data file, 1 read again with its group, 1 accepted, 2 left out as loaded"; !strings.HasSuffix(got, want) {
		t.Errorf("the closing line is %q, want it to end %q", got, want)
	}

	// January's accepted file is broken still: the run that reads it fails,
	// and nothing of the target or the list moves.
	before := s.recorded("")
	s.put(t, "sales-2026-01_c.csv", sold("F-1,7"))
	if message := fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed); !strings.Contains(message, "sales-2026-01_b.csv") {
		t.Errorf("the run failed with %q, want it to name the broken file", message)
	}
	theyAre(t, "after the failure the target holds", s.salesHeld(), "A-1:1 C-1:4 D-1:5 E-1:6")
	theyAre(t, "after the failure the list is", s.recorded(""), before)
}

// The groups scoot reads are the groups SQL Server replaces: it takes texts
// that differ in case alone as one value where the collation does, and 007
// and 7 are one number. A group that was told apart would lose the rows of
// the file that was left out.
func TestFilesWhoseValuesSQLServerTakesAsEqualAreOneGroup(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "{region}/{shop}/*.csv", "[shop, region]", "  shop: int\n")
	s.put(t, "North/7/a.csv", sold("A-1,1"))
	s.put(t, "South/7/a.csv", sold("B-1,2"))
	s.put(t, "North/8/a.csv", sold("C-1,3"))
	loaded(t, first(s.run(t)))
	s.put(t, "north/007/b.csv", sold("D-1,4"))
	s.wouldRead(t, "North/7/a.csv group_read_again, north/007/b.csv new; 2 loaded")
	loaded(t, first(s.run(t)))
	theyAre(t, "the target holds", s.salesHeld(), "A-1:1 B-1:2 C-1:3 D-1:4")
}

// A renamed file whose names are one value to SQL Server replaces its own
// rows, and the old name leaves the list.
func TestAFileRenamedInCaseAloneReplacesItsRowsUnderItsNewName(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "*.csv", "[source_file]", "  source_file: {from: file_name}\n")
	s.put(t, "Sales-1.csv", sold("A-1,1"))
	s.put(t, "sales-2.csv", sold("B-1,2"))
	loaded(t, first(s.run(t)))
	s.remove(t, "Sales-1.csv")
	s.put(t, "sales-1.csv", sold("A-1,1"))
	result, evs := s.run(t)
	loaded(t, result)
	warnedOnce(t, evs, engine.WarnLoadedFilesGone)
	theyAre(t, "the target holds", s.salesHeld(), "A-1:1 B-1:2")
	theyAre(t, "the list is", s.recorded(result.RunID), "sales-1.csv=1* sales-2.csv=1")
}

// A loaded file whose name the pattern no longer reads is in no group scoot
// can tell, so its record stays.
func TestAChangedPatternLeavesTheRecordsOfTheFilesItNoLongerReads(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "old/{month}.csv", "[month]", byMonthDate)
	s.put(t, "old/2026-01.csv", sold("A-1,1"))
	loaded(t, first(s.run(t)))
	s.groupBy(t, "new/{month}.csv", "[month]", byMonthDate)
	s.put(t, "new/2026-02.csv", sold("B-1,2"))
	result, evs := s.run(t)
	loaded(t, result)
	if said := warningLines(evs); len(said) > 0 {
		t.Errorf("the run warned: %q", said)
	}
	theyAre(t, "the target holds", s.salesHeld(), "A-1:1 B-1:2")
	theyAre(t, "the list is", s.recorded(result.RunID), "new/2026-02.csv=1* old/2026-01.csv=1")
}

// Forgotten, a file is new to the next run, which reads its group again: what
// puts right a target whose rows were changed by hand.
func TestAForgottenFileHasItsGroupReadAgain(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "sales-{month}_*.csv", "[month]", byMonthDate)
	s.put(t, "sales-2026-01_a.csv", sold("A-1,1"))
	s.put(t, "sales-2026-01_b.csv", sold("B-1,2"))
	loaded(t, first(s.run(t)))
	f.Exec("DELETE FROM " + f.Table("sales"))
	if _, err := s.engine().ForgetFiles(within(t), engine.FilesChangeRequest{ProjectDir: s.dir, Pipeline: "sales", Files: []string{"sales-2026-01_b.csv"}}); err != nil {
		t.Fatal(err)
	}
	s.wouldRead(t, "sales-2026-01_a.csv group_read_again, sales-2026-01_b.csv new; 0 loaded")
	loaded(t, first(s.run(t)))
	theyAre(t, "the target holds", s.salesHeld(), "A-1:1 B-1:2")
}

// Beside a column of the data, a grouping column from the name still decides
// which files are read, and the rows replaced are those of the groups the
// files hold now.
func TestAColumnOfTheDataBesideTheMonthNarrowsWhatIsReplacedAndNotWhatIsRead(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "sales-{month}_*.csv", "[month, order_no]", byMonthDate)
	s.put(t, "sales-2026-01_a.csv", sold("A-1,1", "A-2,2"))
	s.put(t, "sales-2026-01_b.csv", sold("A-1,3"))
	s.put(t, "sales-2026-02_a.csv", sold("A-1,4"))
	loaded(t, first(s.run(t)))
	s.remove(t, "sales-2026-01_a.csv")
	s.put(t, "sales-2026-01_b.csv", sold("A-1,30"))
	s.wouldRead(t, "sales-2026-01_b.csv changed; 1 loaded")
	result, evs := s.run(t)
	loaded(t, result)
	warnedOnce(t, evs, engine.WarnLoadedFilesGone)
	theyAre(t, "the target holds", s.salesHeld(), "A-1:4 A-1:30 A-2:2")
	theyAre(t, "the list is", s.recorded(result.RunID), "sales-2026-01_b.csv=1* sales-2026-02_a.csv=1")
}

// A target last loaded from a database has rows and no list: every matching
// file is new, so every group the files hold is replaced whole.
func TestAGroupReplaceWithNoListReadsEveryMatchingFile(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "sales-{month}.csv", "[month]", byMonthDate)
	s.put(t, "sales-2026-01.csv", sold("A-1,1"))
	s.put(t, "sales-2026-02.csv", sold("B-1,2"))
	loaded(t, first(s.run(t)))
	f.Exec("DELETE FROM _scoot.load_state WHERE project = N'" + f.Project + "'")
	s.wouldRead(t, "sales-2026-01.csv new, sales-2026-02.csv new; 0 loaded")
	result := first(s.run(t))
	loaded(t, result)
	theyAre(t, "the target holds", s.salesHeld(), "A-1:1 B-1:2")
	theyAre(t, "the list is", s.recorded(result.RunID), "sales-2026-01.csv=1* sales-2026-02.csv=1*")
}
