package local_test

// A data file corrected to hold no row, under group replace (a follow-up to
// issue #407; file sources spec #394, section 15), tested at the engine
// interface: the rows in the target, the list of loaded files, the plan
// document and what a run says. Every file is generated here, under made-up
// names.

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/fileread/parquettest"
	"github.com/druarnfield/scoot/internal/testdb"
)

// Where every grouping column comes from the file's name, the name says which
// group the file's old bytes gave rows to.
func TestACorrectedFileThatHoldsNoRowTakesItsOldRowsOut(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "sales-{month}_*.csv", "[month]", byMonthDate)
	s.put(t, "sales-2026-01_a.csv", sold("A-1,1", "A-2,2"))
	s.put(t, "sales-2026-02_a.csv", sold("B-1,3"))
	loaded(t, first(s.run(t)))

	s.put(t, "sales-2026-01_a.csv", sold())
	if entry := s.wouldRead(t, "sales-2026-01_a.csv changed; 1 loaded"); len(entry.Warnings) != 0 {
		t.Errorf("the plan warns %+v", entry.Warnings)
	}
	result, evs := s.run(t)
	p := loaded(t, result)
	theyAre(t, "the target holds", s.salesHeld(), "B-1:3")
	theyAre(t, "the list is", s.recorded(result.RunID), "sales-2026-01_a.csv=0* sales-2026-02_a.csv=1")
	if *p.RowsExtracted != 0 || *p.RowsDeleted != 2 || *p.RowsInserted != 0 || *p.GroupsReplaced != 0 {
		t.Errorf("the change summary is %s, want 2 rows deleted and nothing else", summary(p))
	}
	if said := warningLines(evs); len(said) > 0 {
		t.Errorf("the run warned: %q", said)
	}
	got := closingLine(t, evs)
	if !strings.Contains(got, "deleted 2 rows, inserted 0 rows") || !strings.HasSuffix(got, "; 0 new data files, 1 changed, 1 left out as loaded") {
		t.Errorf("the closing line is %q, want it to count the 2 rows deleted and the changed file", got)
	}

	// Filled again, its rows come back.
	s.put(t, "sales-2026-01_a.csv", sold("A-1,10"))
	loaded(t, first(s.run(t)))
	theyAre(t, "with the file filled again the target holds", s.salesHeld(), "A-1:10 B-1:3")
}

// The groups that are replaced and those of the files that hold no row now
// change in one run, and a group that still has a row in another of its files
// becomes what its files hold.
func TestAFileThatHoldsNoRowLeavesItsGroupToTheGroupsOtherFiles(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "sales-{month}_*.csv", "[month]", byMonthDate)
	s.put(t, "sales-2026-01_a.csv", sold("A-1,1", "A-2,2"))
	s.put(t, "sales-2026-01_b.csv", sold("B-1,3"))
	s.put(t, "sales-2026-02_a.csv", sold("C-1,4"))
	s.put(t, "sales-2026-02_b.csv", sold("C-2,5", "C-3,6"))
	s.put(t, "sales-2026-03_a.csv", sold("D-1,7"))
	loaded(t, first(s.run(t)))

	// January keeps its second file's row. February's one file is emptied and
	// its other is gone.
	s.put(t, "sales-2026-01_a.csv", sold())
	s.put(t, "sales-2026-02_a.csv", sold())
	s.remove(t, "sales-2026-02_b.csv")
	result, evs := s.run(t)
	p := loaded(t, result)
	warnedOnce(t, evs, engine.WarnLoadedFilesGone)
	theyAre(t, "the target holds", s.salesHeld(), "B-1:3 D-1:7")
	theyAre(t, "the list is", s.recorded(result.RunID), "sales-2026-01_a.csv=0* sales-2026-01_b.csv=1* sales-2026-02_a.csv=0* sales-2026-03_a.csv=1")
	if *p.RowsDeleted != 6 || *p.RowsInserted != 1 || *p.GroupsReplaced != 1 {
		t.Errorf("the change summary is %s, want 6 rows deleted, 1 inserted and 1 group", summary(p))
	}
}

// The server says which rows are of the group a name gives, as it does for a
// group that is replaced: 007 is 7, and case does not count where the target
// takes it so.
func TestTheGroupsOfAFileThatHoldsNoRowAreComparedByTheServer(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "{region}/{shop}/*.csv", "[shop, region]", "  region: varchar(20)\n  shop: int\n")
	s.put(t, "O'Neil/7/a.csv", sold("A-1,1"))
	s.put(t, "South/7/a.csv", sold("B-1,2"))
	s.put(t, "O'Neil/8/a.csv", sold("C-1,3"))
	loaded(t, first(s.run(t)))
	s.remove(t, "O'Neil/7/a.csv")
	s.put(t, "o'neil/007/b.csv", sold())
	loaded(t, first(s.run(t)))
	theyAre(t, "the target holds", s.salesHeld(), "B-1:2 C-1:3")
}

// A name too long for its column names no group. Cut to the column's length it
// would name another file's.
func TestANameItsColumnCannotHoldTakesNoRowsOut(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "*.csv", "[source_file]", "  source_file: {from: file_name, type: varchar(11)}\n")
	s.put(t, "sales-1.csv", sold("A-1,1"))
	loaded(t, first(s.run(t)))
	s.remove(t, "sales-1.csv")
	s.put(t, "sales-1.csv.csv", sold())
	loaded(t, first(s.run(t)))
	theyAre(t, "the target holds", s.salesHeld(), "A-1:1")
}

// With a column of the data in group_by nothing says which groups the file's
// old bytes gave rows to: the rows stay, and plan and the run say so once.
func TestWithAColumnOfTheDataInGroupByAFileThatHoldsNoRowIsWarnedOf(t *testing.T) {
	t.Parallel()
	for name, groupBy := range map[string]string{"beside the month": "[month, order_no]", "alone": "[order_no]"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			s := newGroups(t, f, "sales-{month}_*.csv", groupBy, byMonthDate)
			s.put(t, "sales-2026-01_a.csv", sold("A-1,1", "A-2,2"))
			s.put(t, "sales-2026-01_b.csv", sold("B-1,3"))
			s.put(t, "sales-2026-01_c.csv", sold()) // never held a row
			loaded(t, first(s.run(t)))

			// A changed file that holds a row is no reason to warn.
			s.put(t, "sales-2026-01_b.csv", sold("B-1,30"))
			theyAre(t, "with a file corrected to hold another row the plan warns of", planCodes(s.plan(t)), "")

			s.put(t, "sales-2026-01_a.csv", sold())
			entry := s.plan(t)
			theyAre(t, "the plan warns of", planCodes(entry), "loaded_files_empty")
			if t.Failed() {
				t.FailNow()
			}
			message := entry.Warnings[0].Message
			for _, says := range []string{"sales-2026-01_a.csv", "rows", "may remain", "--full-refresh", "order_no"} {
				if !strings.Contains(message, says) {
					t.Errorf("the warning is %q, want it to say %q", message, says)
				}
			}
			for _, other := range []string{"_b.csv", "_c.csv"} {
				if strings.Contains(message, other) {
					t.Errorf("the warning is %q, which names %s: that file's old bytes left nothing", message, other)
				}
			}
			result, evs := s.run(t)
			loaded(t, result)
			theyAre(t, "the run warned", warnedOnce(t, evs, engine.WarnLoadedFilesEmpty), message)
			theyAre(t, "the target holds", s.salesHeld(), "A-1:1 A-2:2 B-1:30")
			theyAre(t, "the list is", s.recorded(result.RunID), "sales-2026-01_a.csv=0* sales-2026-01_b.csv=1* sales-2026-01_c.csv=0*")

			result, evs = s.runsWith(t, engine.RunRequest{FullRefresh: true})
			theyAre(t, "the full refresh warned of", codes(evs), "")
			theyAre(t, "after a full refresh the target holds", s.salesHeld(), "B-1:30")
			theyAre(t, "after a full refresh the list is", s.recorded(result.RunID), "sales-2026-01_a.csv=0* sales-2026-01_b.csv=1* sales-2026-01_c.csv=0*")
		})
	}
}

// A reread reads every group, and an emptied one goes with it. Its plan
// hashes no file and so looks into none, and the run alone warns.
func TestARereadOfAFileThatHoldsNoRow(t *testing.T) {
	t.Parallel()
	for groupBy, want := range map[string]struct{ held, warns string }{
		"[month]":           {"B-1:3", ""},
		"[month, order_no]": {"A-1:1 B-1:3", "loaded_files_empty"},
	} {
		t.Run(groupBy, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			s := newGroups(t, f, "sales-{month}.csv", groupBy, byMonthDate)
			s.put(t, "sales-2026-01.csv", sold("A-1,1"))
			s.put(t, "sales-2026-02.csv", sold("B-1,3"))
			loaded(t, first(s.run(t)))
			s.put(t, "sales-2026-01.csv", sold())
			theyAre(t, "the plan of a reread warns of", planCodes(s.planWith(t, engine.PlanRequest{Reread: true})), "")
			_, evs := s.runsWith(t, engine.RunRequest{Reread: true})
			theyAre(t, "the reread warned of", codes(evs), want.warns)
			theyAre(t, "the target holds", s.salesHeld(), want.held)
		})
	}
}

// The columns of a Parquet file set may be known from its files alone, and a
// plan finds the one with no row by its footer.
func TestAParquetFileThatHoldsNoRowIsFoundByAPlan(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "sales-{month}.parquet", "[month, order_no]", byMonthDate)
	writeIn(t, s.dir, map[string]string{
		"pipelines/sales.yaml": "source: share\nfiles: 'sales-{month}.parquet'\nformat: parquet\ntarget: " + f.Table("sales") +
			"\nstrategy: group_replace\ngroup_by: [month, units]\ncolumns:\n" + byMonthDate + "  order_no: {}\n  units: {}\n",
	})
	at := filepath.Join(s.root, "sales-2026-01.parquet")
	parquettest.Write(t, at, "SELECT 'A-1' AS order_no, 1 AS units")
	loaded(t, first(s.run(t)))
	parquettest.Write(t, at, "SELECT 'A-1' AS order_no, 1 AS units WHERE false")
	entry := s.plan(t)
	if !strings.Contains(planCodes(entry), "loaded_files_empty") {
		t.Fatalf("the plan warns of %q, block %+v; want loaded_files_empty among them", planCodes(entry), entry.Block)
	}
	_, evs := s.runsWith(t, engine.RunRequest{})
	if !strings.Contains(codes(evs), "loaded_files_empty") {
		t.Errorf("the run warned of %q, want loaded_files_empty among them", codes(evs))
	}
	theyAre(t, "the target holds", s.salesHeld(), "A-1:1")
}
