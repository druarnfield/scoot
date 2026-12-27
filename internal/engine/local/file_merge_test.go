package local_test

// merge over a file set (file sources spec #394, sections 6, 14 and 15; ADR
// 0022; issue #406), tested at the engine interface: the rows in the target,
// the list of loaded files in _scoot, the plan document and the closing
// line. Every file is generated here, under made-up names.

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// units are the units of each order the target holds, in the order of the
// order numbers.
func (s share) units(t *testing.T) string {
	t.Helper()
	var out []string
	for _, r := range s.f.Query("SELECT CONCAT(order_no, N'=', units) FROM " + s.f.Table("orders") + " ORDER BY order_no") {
		out = append(out, mssql.String(r[0]))
	}
	return strings.Join(out, " ")
}

func TestAMergeReadsNewFilesAndACorrectedFileCorrectsItsRows(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "merge\nkey: [order_no]")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	firstRun := first(s.run(t))
	if p := loaded(t, firstRun); *p.RowsInserted != 3 {
		t.Errorf("the first run inserted %d rows, want 3", *p.RowsInserted)
	}

	// The first file is corrected under its name, and a new file arrives.
	corrected := strings.Replace(mondayOrders, "A-0002,1,2.50", "A-0002,7,9.99", 1)
	s.put(t, "in/orders-1.csv", corrected)
	s.touch(t, "in/orders-1.csv")
	s.put(t, "in/orders-3.csv", wednesdayOrders)

	entry := s.ordersPlan(t)
	if entry.Outcome != engine.PlanWouldRun {
		t.Fatalf("the plan: outcome %s, block %+v; want it to run", entry.Outcome, entry.Block)
	}
	if got := filesOf(t, entry); !strings.Contains(got, `"loaded":1,`) ||
		!strings.Contains(got, `"file_set":[{"name":"in/orders-1.csv","reason":"changed","name_parts":{}},{"name":"in/orders-3.csv","reason":"new","name_parts":{}}]`) {
		t.Errorf("the plan's files are %s, want the changed file and the new one in the file set and 1 loaded", got)
	}

	result, evs := s.run(t)
	p := loaded(t, result)
	// The changed file is read again whole: its 2 rows, and the new file's 3.
	if *p.RowsExtracted != 5 || *p.RowsInserted != 5 || *p.RowsDeleted != 2 {
		t.Errorf("the second run extracted %d rows, inserted %d and deleted %d, want 5, 5 and 2", *p.RowsExtracted, *p.RowsInserted, *p.RowsDeleted)
	}
	if got, want := s.units(t), "A-0001=5 A-0002=7 A-0003=2 A-0004=9 A-0005=3 A-0006=1"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
	sameLines(t, "the list is", s.list(t, result.RunID), []string{
		loadedLine("in/orders-1.csv", corrected, 2, "this run"),
		loadedLine("in/orders-2.csv", tuesdayOrders, 1, "an earlier run"),
		loadedLine("in/orders-3.csv", wednesdayOrders, 3, "this run"),
	})
	if got, want := s.fileCounts(t, result.RunID), "3 matched, 2 read, 1 left out, 5 rows"; got != want {
		t.Errorf("the run recorded %s, want %s", got, want)
	}
	// Changed files are counted apart from new ones.
	if got := closingLine(t, evs); !strings.Contains(got, "; 1 new data file, 1 changed, 1 left out as loaded") {
		t.Errorf("the closing line is %q, want it to count 1 new data file, 1 changed and 1 left out as loaded", got)
	}

	// The later read won, and nothing says the corrected file is the newer:
	// the run warns before it reads, and its closing line again.
	var warned []string
	for _, ev := range evs.list {
		if ev.Code != nil && *ev.Code == engine.WarnChangedFileReadAgain {
			warned = append(warned, ev.Message)
		}
	}
	if len(warned) != 1 || !strings.Contains(warned[0], "1 changed file is read again whole: in/orders-1.csv; the later read wins") || len(entry.Warnings) != 1 || entry.Warnings[0].Message != warned[0] {
		t.Errorf("the run warned of a changed file read again with %q, and the plan with %+v; want one warning, the same in both", warned, entry.Warnings)
	}
	if got, want := closingLine(t, evs), "1 left out as loaded; warning: a changed file was read again and the later read won"; !strings.Contains(got, want) {
		t.Errorf("the closing line is %q, want it to say %q", got, want)
	}

	// Nothing has moved: the next run reads nothing.
	result, evs = s.run(t)
	if p := loaded(t, result); *p.RowsExtracted != 0 {
		t.Errorf("a run with nothing new extracted %d rows, want 0", *p.RowsExtracted)
	}
	if got := closingLine(t, evs); !strings.Contains(got, "the 3 matching files are loaded already") {
		t.Errorf("the closing line of a run with nothing new is %q", got)
	}
}

// newDatedDrop is a project whose one pipeline merges the CSV files
// in/orders-DAY.csv by the order's number, with the day in the file's name
// as a date column, day, and whatever more its file says.
func newDatedDrop(t *testing.T, f *testdb.Fixture, more string) share {
	t.Helper()
	s := share{f: f, root: t.TempDir(), vars: f.Env()}
	s.vars["SHARE_ROOT"] = s.root
	s.dir = projectOf(t, f, map[string]string{
		"orders": "source: share\nfiles: 'in/orders-{day}.csv'\nformat: csv\ntarget: " + f.Table("orders") + "\nstrategy: merge\nkey: [order_no]\n" + more +
			ordersColumns + "  day: {type: date, format: yyyy-MM-dd}\n",
	})
	writeIn(t, s.dir, map[string]string{"sources/share.yaml": "type: local\nroot: {env: SHARE_ROOT}\n"})
	return s
}

// order is one record of a data file of orders, of some units.
func order(number string, units int) string {
	return fmt.Sprintf("%s,%d,1.00,yes,2026-11-02,\n", number, units)
}

func TestAnOldFileArrivingLateDoesNotPutOldValuesBackUnderNewest(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDatedDrop(t, f, "watermark: day\nduplicate_keys: newest\n")
	s.put(t, "in/orders-2026-11-03.csv", ordersHeader+order("A-0001", 5)+order("A-0002", 1))
	firstRun, evs := s.run(t)
	p := loaded(t, firstRun)
	if got, want := s.units(t), "A-0001=5 A-0002=1"; got != want {
		t.Fatalf("the target holds %s, want %s", got, want)
	}
	// The watermark is only the age of a row: none is shown or recorded.
	if p.Watermark != nil || strings.Contains(closingLine(t, evs), "watermark") {
		t.Errorf("the run shows the watermark %+v and closes with %q, want no watermark", p.Watermark, closingLine(t, evs))
	}
	if kinds := mssql.String(one(t, f, `SELECT STRING_AGG(kind, N' ') FROM _scoot.load_state WHERE project = N'`+f.Project+`'`)); kinds != "loaded_files" {
		t.Errorf("the load state holds %s, want the list of loaded files alone: no value of the watermark is recorded", kinds)
	}

	// A file of two days before arrives late, with an old value of one order
	// and an order the target lacks.
	s.put(t, "in/orders-2026-11-01.csv", ordersHeader+order("A-0001", 99)+order("A-0009", 4))
	result, evs := s.run(t)
	p = loaded(t, result)
	if *p.RowsExtracted != 2 || *p.RowsInserted != 1 || *p.RowsDeleted != 0 {
		t.Errorf("the late file: extracted %d rows, inserted %d and deleted %d, want 2, 1 and 0", *p.RowsExtracted, *p.RowsInserted, *p.RowsDeleted)
	}
	if got, want := s.units(t), "A-0001=5 A-0002=1 A-0009=4"; got != want {
		t.Errorf("the target holds %s, want %s: the old value of A-0001 left out", got, want)
	}
	if got, want := closingLine(t, evs), "; left out 1 row whose key has a newer row in "+p.Target+";"; !strings.Contains(got, want) {
		t.Errorf("the closing line is %q, want it to say %q", got, want)
	}
	// The file is a loaded file all the same: it is not read again.
	sameLines(t, "the list is", s.list(t, result.RunID), []string{
		loadedLine("in/orders-2026-11-01.csv", ordersHeader+order("A-0001", 99)+order("A-0009", 4), 2, "this run"),
		loadedLine("in/orders-2026-11-03.csv", ordersHeader+order("A-0001", 5)+order("A-0002", 1), 2, "an earlier run"),
	})

	// The newest file is corrected: a row of an equal value replaces the
	// target's, and no warning says old values may be back.
	s.put(t, "in/orders-2026-11-03.csv", ordersHeader+order("A-0001", 6)+order("A-0002", 1))
	s.touch(t, "in/orders-2026-11-03.csv")
	result, evs = s.run(t)
	p = loaded(t, result)
	if *p.RowsInserted != 2 || *p.RowsDeleted != 2 {
		t.Errorf("the corrected file: inserted %d rows and deleted %d, want 2 and 2", *p.RowsInserted, *p.RowsDeleted)
	}
	if got, want := s.units(t), "A-0001=6 A-0002=1 A-0009=4"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
	if got := closingLine(t, evs); strings.Contains(got, "; left out") || !strings.Contains(got, "; 0 new data files, 1 changed, 1 left out as loaded") {
		t.Errorf("the closing line is %q, want no row left out, and 1 changed file", got)
	}
	if warned := warningLines(evs); len(warned) != 0 {
		t.Errorf("the run warned: %s", warned)
	}

	// Two files of one set hold one key: the greatest day wins. A third is
	// newer than the file the target's row of its key came from.
	s.put(t, "in/orders-2026-11-04.csv", ordersHeader+order("A-0002", 2)+order("A-0001", 7))
	s.put(t, "in/orders-2026-11-05.csv", ordersHeader+order("A-0002", 3))
	s.put(t, "in/orders-2026-11-02.csv", ordersHeader+order("A-0009", 0))
	result, evs = s.run(t)
	p = loaded(t, result)
	if *p.RowsExtracted != 4 || *p.RowsInserted != 3 {
		t.Errorf("three files: extracted %d rows and inserted %d, want 4 and 3", *p.RowsExtracted, *p.RowsInserted)
	}
	if got, want := s.units(t), "A-0001=7 A-0002=3 A-0009=0"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
	if got, want := closingLine(t, evs), "; left out 1 row of a key that has a newer one"; !strings.Contains(got, want) || strings.Contains(got, "newer row in") {
		t.Errorf("the closing line is %q, want it to say %q and no more of rows left out", got, want)
	}
}

func TestBothKindsOfRowLeftOutAreCountedApart(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDatedDrop(t, f, "watermark: day\nduplicate_keys: newest\n")
	s.put(t, "in/orders-2026-11-05.csv", ordersHeader+order("A-0001", 5))
	loaded(t, first(s.run(t)))
	s.put(t, "in/orders-2026-11-01.csv", ordersHeader+order("A-0001", 1)+order("A-0002", 1))
	s.put(t, "in/orders-2026-11-02.csv", ordersHeader+order("A-0001", 2)+order("A-0002", 2))
	result, evs := s.run(t)
	p := loaded(t, result)
	if *p.RowsExtracted != 4 || *p.RowsInserted != 1 {
		t.Errorf("extracted %d rows and inserted %d, want 4 and 1", *p.RowsExtracted, *p.RowsInserted)
	}
	if got, want := s.units(t), "A-0001=5 A-0002=2"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
	if got, want := closingLine(t, evs), "; left out 2 rows of a key that has a newer one, and 1 row whose key has a newer row in "+p.Target+";"; !strings.Contains(got, want) {
		t.Errorf("the closing line is %q, want it to say %q", got, want)
	}
}

func TestATieForTheNewestRowOfAFileMergeFails(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	// The age of a row is a column of the data here.
	s := newDatedDrop(t, f, "watermark: ordered_on\nduplicate_keys: newest\n")
	s.put(t, "in/orders-2026-11-03.csv", ordersHeader+order("A-0001", 5))
	loaded(t, first(s.run(t)))
	s.put(t, "in/orders-2026-11-04.csv", ordersHeader+order("A-0002", 1))
	s.put(t, "in/orders-2026-11-05.csv", ordersHeader+order("A-0002", 2))
	message := fileRunFailed(t, first(s.run(t)), engine.FailCheckFailed)
	for _, said := range []string{"a tie for the newest row", "A-0002", "ordered_on"} {
		if !strings.Contains(message, said) {
			t.Errorf("the failure is %q, want it to say %q", message, said)
		}
	}
	if got, want := s.units(t), "A-0001=5"; got != want {
		t.Errorf("the target holds %s, want it as it was: %s", got, want)
	}
}

func TestOneKeyInTwoFilesOfOneSetFailsNamingTheFiles(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "merge\nkey: [order_no]")
	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))

	// Three new files: one order is in the first and the third, and another
	// is twice in the second.
	s.put(t, "in/orders-2.csv", tuesdayOrders+order("B-0001", 1))
	s.put(t, "in/orders-3.csv", ordersHeader+order("B-0002", 1)+order("B-0002", 2))
	s.put(t, "in/orders-4.csv", wednesdayOrders+order("B-0001", 2))
	message := fileRunFailed(t, first(s.run(t)), engine.FailCheckFailed)
	for _, said := range []string{
		"the data files have 2 keys on more than one row",
		"order_no 'B-0001' (2 rows, in in/orders-2.csv and in/orders-4.csv)",
		"order_no 'B-0002' (2 rows, both in in/orders-3.csv)",
		"duplicate_keys: newest",
	} {
		if !strings.Contains(message, said) {
			t.Errorf("the failure is %q, want it to say %q", message, said)
		}
	}
	if got, want := s.units(t), "A-0001=5 A-0002=1"; got != want {
		t.Errorf("the target holds %s, want it as it was: %s", got, want)
	}
	if left := s.f.Query("SELECT name FROM sys.tables WHERE name LIKE N'scoot[_]load[_]%' AND schema_id = SCHEMA_ID(N'" + s.f.Schema + "')"); len(left) != 0 {
		t.Errorf("the failed run left %d of its tables behind", len(left))
	}

	// One file read alone needs no telling apart.
	lone := newDrop(t, f, "lone/orders-*.csv", "merge\nkey: [order_no]")
	lone.put(t, "lone/orders-1.csv", ordersHeader+order("C-0001", 1)+order("C-0001", 2))
	message = fileRunFailed(t, first(lone.run(t)), engine.FailCheckFailed)
	if want := "order_no 'C-0001' (2 rows, both in lone/orders-1.csv)"; !strings.Contains(message, want) {
		t.Errorf("the failure of one file is %q, want it to say %q", message, want)
	}
}

func TestAKeyOfTheFilesNameAndTheRowsNumberReplacesAChangedFilesRowsByPosition(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := share{f: f, root: t.TempDir(), vars: f.Env()}
	s.vars["SHARE_ROOT"] = s.root
	s.dir = projectOf(t, f, map[string]string{
		"orders": "source: share\nfiles: in/orders-*.csv\nformat: csv\ntarget: " + f.Table("orders") + "\nstrategy: merge\nkey: [source_file, source_row]\n" +
			ordersColumns + "  source_file: {from: file_name}\n  source_row: {from: row_number}\n",
	})
	writeIn(t, s.dir, map[string]string{"sources/share.yaml": "type: local\nroot: {env: SHARE_ROOT}\n"})
	// The files have no key of their own: one order is in both.
	s.put(t, "in/orders-1.csv", ordersHeader+order("A-0001", 1)+order("A-0002", 2)+order("A-0003", 3))
	s.put(t, "in/orders-2.csv", ordersHeader+order("A-0001", 4))
	loaded(t, first(s.run(t)))
	placed := func() string {
		var out []string
		for _, r := range f.Query("SELECT CONCAT(source_file, N':', source_row, N' ', order_no, N'=', units) FROM " + f.Table("orders") + " ORDER BY source_file, source_row") {
			out = append(out, strings.TrimPrefix(mssql.String(r[0]), "in/orders-"))
		}
		return strings.Join(out, ", ")
	}
	if got, want := placed(), "1.csv:1 A-0001=1, 1.csv:2 A-0002=2, 1.csv:3 A-0003=3, 2.csv:1 A-0001=4"; got != want {
		t.Fatalf("the target holds %s, want %s", got, want)
	}

	// The first file comes again with its first row gone: each row replaces
	// the one at its position, and the row it no longer has stays.
	s.put(t, "in/orders-1.csv", ordersHeader+order("A-0002", 20)+order("A-0003", 30))
	s.touch(t, "in/orders-1.csv")
	p := loaded(t, first(s.run(t)))
	if *p.RowsInserted != 2 || *p.RowsDeleted != 2 {
		t.Errorf("the changed file: inserted %d rows and deleted %d, want 2 and 2", *p.RowsInserted, *p.RowsDeleted)
	}
	if got, want := placed(), "1.csv:1 A-0002=20, 1.csv:2 A-0003=30, 1.csv:3 A-0003=3, 2.csv:1 A-0001=4"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
}

func TestStatusShowsNoWatermarkOfAFileMerge(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDatedDrop(t, f, "watermark: day\nduplicate_keys: newest\n")
	s.put(t, "in/orders-2026-11-03.csv", ordersHeader+order("A-0001", 5))
	loaded(t, first(s.run(t)))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	result, err := local.New(engine.Options{LookupEnv: env(s.vars)}).Status(ctx, engine.StatusRequest{ProjectDir: s.dir, History: "orders", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	h := result.History
	if h == nil || h.LoadState == nil || strings.Join(h.LoadState.Key, ",") != "order_no" || h.LoadState.Watermark != nil || h.LoadState.Damaged != nil {
		t.Fatalf("the history's load state is %+v, want the key order_no, no watermark and no damage", h.LoadState)
	}
}

// A merge over Parquet files is the merge over CSV files: the age of a row
// is a column the file states the type of, with nothing declared for it.
func TestAMergeOverParquetFilesKeepsTheNewestRow(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newParquetDrop(t, f, "in/orders-*.parquet", "merge\nkey: [order_no]\nwatermark: changed_on\nduplicate_keys: newest", "")
	rows := func(values string) string {
		return "SELECT order_no, units::INTEGER AS units, changed_on::DATE AS changed_on FROM (VALUES " + values + ") AS t(order_no, units, changed_on)"
	}
	s.putParquet(t, "in/orders-3.parquet", rows("('A-0001', 5, '2026-11-03'), ('A-0002', 1, '2026-11-03')"))
	loaded(t, first(s.run(t)))

	// An old file arrives late, beside two newer ones that share a key.
	s.putParquet(t, "in/orders-1.parquet", rows("('A-0001', 99, '2026-11-01'), ('A-0009', 4, '2026-11-01')"))
	s.putParquet(t, "in/orders-4.parquet", rows("('A-0002', 2, '2026-11-04')"))
	s.putParquet(t, "in/orders-5.parquet", rows("('A-0002', 3, '2026-11-05')"))
	result, evs := s.run(t)
	p := loaded(t, result)
	if *p.RowsExtracted != 4 || *p.RowsInserted != 2 || p.Watermark != nil {
		t.Errorf("extracted %d rows and inserted %d, with the watermark %+v; want 4 and 2, and no watermark", *p.RowsExtracted, *p.RowsInserted, p.Watermark)
	}
	if got, want := s.units(t), "A-0001=5 A-0002=3 A-0009=4"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
	if got, want := closingLine(t, evs), "; left out 1 row of a key that has a newer one, and 1 row whose key has a newer row in "+p.Target+"; 3 new data files, 1 left out as loaded"; !strings.Contains(got, want) {
		t.Errorf("the closing line is %q, want it to say %q", got, want)
	}
}

func TestOneKeyInTwoParquetFilesFailsNamingTheFiles(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newParquetDrop(t, f, "in/orders-*.parquet", "merge\nkey: [order_no]", "")
	s.putParquet(t, "in/orders-1.parquet", "SELECT 'A-0001' AS order_no, 1 AS units")
	s.putParquet(t, "in/orders-2.parquet", "SELECT 'A-0001' AS order_no, 2 AS units")
	message := fileRunFailed(t, first(s.run(t)), engine.FailCheckFailed)
	if want := "order_no 'A-0001' (2 rows, in in/orders-1.parquet and in/orders-2.parquet)"; !strings.Contains(message, want) {
		t.Errorf("the failure is %q, want it to say %q", message, want)
	}
}
