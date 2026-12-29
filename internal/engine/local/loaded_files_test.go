package local_test

// Each data file loads once under append (file sources spec #394, sections
// 13 to 15; issue #405), tested at the engine interface: the rows in the
// target, the list of loaded files in _scoot, the plan document and the
// closing line. Every file is generated here, under made-up names.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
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

// newDrop is a project whose one pipeline, orders, reads the CSV files that
// match the pattern from a local source, under the strategy given.
func newDrop(t *testing.T, f *testdb.Fixture, files, strategy string) share {
	t.Helper()
	s := share{f: f, root: t.TempDir(), vars: f.Env()}
	s.vars["SHARE_ROOT"] = s.root
	s.dir = projectOf(t, f, map[string]string{
		"orders": "source: share\nfiles: " + files + "\nformat: csv\ntarget: " + f.Table("orders") + "\nstrategy: " + strategy + "\n" + ordersColumns,
	})
	writeIn(t, s.dir, map[string]string{"sources/share.yaml": "type: local\nroot: {env: SHARE_ROOT}\n"})
	return s
}

const ordersHeader = "Order No,Units,Net,Paid,Ordered On,Packed At\n"

// The data files of three days. No two have the same bytes.
const (
	mondayOrders    = ordersHeader + "A-0001,5,10.00,yes,2026-11-02,\nA-0002,1,2.50,no,2026-11-02,\n"
	tuesdayOrders   = ordersHeader + "A-0003,2,7.00,yes,2026-11-03,\n"
	wednesdayOrders = ordersHeader + "A-0004,9,1.25,no,2026-11-04,\nA-0005,3,4.00,yes,2026-11-04,\nA-0006,1,1.00,yes,2026-11-04,\n"
)

// fileSHA is the SHA-256 of a data file's bytes, as scoot records it.
func fileSHA(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// orderNumbers are the order numbers the target holds, in order, one for
// each row.
func (s share) orderNumbers(t *testing.T) string {
	t.Helper()
	var out []string
	for _, r := range s.f.Query("SELECT order_no FROM " + s.f.Table("orders") + " ORDER BY order_no") {
		out = append(out, mssql.String(r[0]))
	}
	return strings.Join(out, " ")
}

// list is the target's list of loaded files as _scoot holds it: for each, in
// name order, its name, size, hash, rows and whether the run given loaded it.
func (s share) list(t *testing.T, runID string) []string {
	t.Helper()
	rows := s.f.Query(`SELECT CONCAT_WS(N' | ', file_name COLLATE DATABASE_DEFAULT, size_bytes, sha256, rows_loaded, pipeline, CASE WHEN run_id = N'` + runID + `' THEN N'this run' ELSE N'an earlier run' END,
	CASE WHEN accepted = 0 AND accepted_by IS NULL AND etag IS NULL THEN N'loaded' ELSE N'accepted or with an etag' END)
FROM _scoot.loaded_files WHERE project = N'` + s.f.Project + `' ORDER BY file_name`)
	var out []string
	for _, r := range rows {
		out = append(out, mssql.String(r[0]))
	}
	return out
}

// loadedLine is one line of list.
func loadedLine(name, content string, rows int, run string) string {
	return fmt.Sprintf("%s | %d | %s | %d | orders | %s | loaded", name, len(content), fileSHA(content), rows, run)
}

// fileCounts are the counts a pipeline run recorded of its data files.
func (s share) fileCounts(t *testing.T, runID string) string {
	t.Helper()
	return mssql.String(one(t, s.f, `SELECT CONCAT(files_matched, N' matched, ', files_read, N' read, ', files_left_out, N' left out, ', rows_extracted, N' rows')
FROM _scoot.pipeline_runs WHERE run_id = N'`+runID+`'`))
}

// closingLine is the message of the pipeline's closing line.
func closingLine(t *testing.T, evs *events) string {
	t.Helper()
	for _, ev := range evs.list {
		if ev.Event == engine.EventPipelineFinished {
			return ev.Message
		}
	}
	t.Fatalf("no closing line among %v", evs.kinds())
	return ""
}

// warningLines are the messages of a run's warning lines.
func warningLines(evs *events) []string {
	var out []string
	for _, ev := range evs.list {
		if ev.Level == engine.LevelWarn {
			out = append(out, ev.Message)
		}
	}
	return out
}

func TestASecondRunUnderAppendLoadsOnlyTheNewFile(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)

	result, _ := s.run(t)
	if p := loaded(t, result); *p.RowsInserted != 2 {
		t.Errorf("the first run inserted %d rows, want 2", *p.RowsInserted)
	}
	sameLines(t, "after the first run the list is", s.list(t, result.RunID), []string{loadedLine("in/orders-1.csv", mondayOrders, 2, "this run")})
	document := mssql.String(one(t, f, `SELECT CONCAT(kind, N' ', format, N' ', pipeline, N' ', document) FROM _scoot.load_state WHERE project = N'`+f.Project+`'`))
	var held struct{ Kind, Host, Root, Reading string }
	at := strings.Index(document, "{")
	if at < 0 || json.Unmarshal([]byte(document[at:]), &held) != nil || document[:at] != "loaded_files 1 orders " ||
		held.Kind != "local" || held.Host != "" || held.Root != s.root || len(held.Reading) != 64 {
		t.Errorf("the load state beside the list is %s\nwant kind loaded_files, format 1, of the local root %s with a hash of how the files are read", document, s.root)
	}

	s.put(t, "in/orders-2.csv", tuesdayOrders)
	result, evs := s.run(t)
	p := loaded(t, result)
	if *p.RowsExtracted != 1 || *p.RowsInserted != 1 {
		t.Errorf("the second run extracted %d rows and inserted %d, want 1 and 1: only the new file's", *p.RowsExtracted, *p.RowsInserted)
	}
	if got, want := s.orderNumbers(t), "A-0001 A-0002 A-0003"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
	sameLines(t, "after the second run the list is", s.list(t, result.RunID), []string{
		loadedLine("in/orders-1.csv", mondayOrders, 2, "an earlier run"),
		loadedLine("in/orders-2.csv", tuesdayOrders, 1, "this run"),
	})
	if got, want := s.fileCounts(t, result.RunID), "2 matched, 1 read, 1 left out, 1 rows"; got != want {
		t.Errorf("the run record counts %s, want %s", got, want)
	}
	if got := closingLine(t, evs); !strings.Contains(got, "1 new data file") || !strings.Contains(got, "1 left out as loaded") {
		t.Errorf("the closing line is %q, want it to count 1 new data file and 1 left out as loaded", got)
	}
}

// ordersPlan is the plan's entry of the orders pipeline.
func (s share) ordersPlan(t *testing.T) engine.PipelinePlan {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	result, err := local.New(engine.Options{LookupEnv: env(s.vars)}).Plan(ctx, engine.PlanRequest{ProjectDir: s.dir})
	if err != nil {
		t.Fatal(err)
	}
	return planned(t, result, "orders")
}

// filesOf is the files object of the orders pipeline's plan entry, as JSON.
func filesOf(t *testing.T, entry engine.PipelinePlan) string {
	t.Helper()
	doc, err := json.Marshal(entry.Files)
	if err != nil {
		t.Fatal(err)
	}
	return string(doc)
}

// touch gives a data file another modified time and leaves its bytes.
func (s share) touch(t *testing.T, name string) time.Time {
	t.Helper()
	at := time.Date(2026, 11, 20, 8, 30, 0, 123456700, time.UTC)
	if err := os.Chtimes(filepath.Join(s.root, filepath.FromSlash(name)), at, at); err != nil {
		t.Fatal(err)
	}
	return at
}

// modified is the modified time the list holds for a data file.
func (s share) modified(t *testing.T, name string) string {
	t.Helper()
	return mssql.String(one(t, s.f, `SELECT CONVERT(nvarchar(30), modified_at, 126) FROM _scoot.loaded_files
WHERE project = N'`+s.f.Project+`' AND file_name = N'`+name+`'`))
}

func TestATouchedFileLoadsNothingAndItsRecordedListingIsUpdated(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	firstRun := first(s.run(t))
	loaded(t, firstRun)

	at := s.touch(t, "in/orders-1.csv")

	// A plan reads the touched file to see whether it changed, and says so.
	entry := s.ordersPlan(t)
	if want := fmt.Sprintf(`{"listed":2,"matched":2,"hidden":0,"settling":0,"loaded":2,"fetched":{"files":1,"bytes":%d,"compared":0,"hashed":1},"file_set":[]}`, len(mondayOrders)); filesOf(t, entry) != want {
		t.Errorf("the plan's files after the touch are\n  %s\nwant\n  %s", filesOf(t, entry), want)
	}
	if entry.Outcome != engine.PlanWouldRun || entry.Action != nil {
		t.Errorf("the plan: outcome %s, action %v; want a run that reads nothing", entry.Outcome, entry.Action)
	}

	result, evs := s.run(t)
	p := loaded(t, result)
	if *p.RowsExtracted != 0 || *p.RowsInserted != 0 {
		t.Errorf("the run after the touch extracted %d rows and inserted %d, want none", *p.RowsExtracted, *p.RowsInserted)
	}
	if got, want := s.orderNumbers(t), "A-0001 A-0002 A-0003"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
	if got, want := closingLine(t, evs), "no new data file: the 2 matching files are loaded already"; !strings.Contains(got, want) {
		t.Errorf("the closing line is %q, want it to say %q", got, want)
	}
	// The list is as the first run wrote it, but for the listing.
	sameLines(t, "the list is", s.list(t, firstRun.RunID), []string{
		loadedLine("in/orders-1.csv", mondayOrders, 2, "this run"),
		loadedLine("in/orders-2.csv", tuesdayOrders, 1, "this run"),
	})
	if got, want := s.modified(t, "in/orders-1.csv"), at.Format("2006-01-02T15:04:05.0000000"); got != want {
		t.Errorf("the list holds the modified time %s for the touched file, want %s", got, want)
	}
	if got, want := s.fileCounts(t, result.RunID), "2 matched, 0 read, 2 left out, 0 rows"; got != want {
		t.Errorf("the run record counts %s, want %s", got, want)
	}

	// With the listing recorded, nothing is read to decide the next run.
	entry = s.ordersPlan(t)
	if want := `{"listed":2,"matched":2,"hidden":0,"settling":0,"loaded":2,"fetched":{"files":0,"bytes":0,"compared":0,"hashed":0},"file_set":[]}`; filesOf(t, entry) != want {
		t.Errorf("the plan's files after that run are\n  %s\nwant\n  %s", filesOf(t, entry), want)
	}
}

func TestAChangedFileStopsAnAppendWithTheTargetAsItWas(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	firstRun := first(s.run(t))
	loaded(t, firstRun)

	// The first file is corrected under its name, and a new file arrives.
	corrected := strings.Replace(mondayOrders, "A-0002,1,2.50", "A-0002,7,9.99", 1)
	s.put(t, "in/orders-1.csv", corrected)
	s.touch(t, "in/orders-1.csv")
	s.put(t, "in/orders-3.csv", wednesdayOrders)

	entry := s.ordersPlan(t)
	if entry.Outcome != engine.PlanBlocked || entry.Block == nil || entry.Block.Code != engine.BlockChangedFile {
		t.Fatalf("the plan: outcome %s, block %+v; want it blocked by changed_file", entry.Outcome, entry.Block)
	}
	if want := fmt.Sprintf(`{"listed":3,"matched":3,"hidden":0,"settling":0,"loaded":1,"fetched":{"files":1,"bytes":%d,"compared":0,"hashed":1},`+
		`"file_set":[{"name":"in/orders-1.csv","reason":"changed","name_parts":{}},{"name":"in/orders-3.csv","reason":"new","name_parts":{}}]}`, len(corrected)); filesOf(t, entry) != want {
		t.Errorf("the plan's files are\n  %s\nwant\n  %s", filesOf(t, entry), want)
	}
	for _, said := range []string{"1 loaded file changed", "in/orders-1.csv", "--full-refresh"} {
		if !strings.Contains(entry.Block.Message, said) {
			t.Errorf("the block is %q, want it to say %q", entry.Block.Message, said)
		}
	}
	if strings.Contains(entry.Block.Message, "orders-3.csv") {
		t.Errorf("the block names a file that did not change: %q", entry.Block.Message)
	}

	result, evs := s.run(t)
	if message := fileRunFailed(t, result, engine.BlockChangedFile); message != entry.Block.Message {
		t.Errorf("the run failed with %q, and the plan was blocked with %q", message, entry.Block.Message)
	}
	// Nothing of the set loaded, the new file included.
	if got, want := s.orderNumbers(t), "A-0001 A-0002 A-0003"; got != want {
		t.Errorf("the target holds %s, want it as it was: %s", got, want)
	}
	if units := mssql.Int(one(t, f, "SELECT units FROM "+f.Table("orders")+" WHERE order_no = N'A-0002'")); units != 1 {
		t.Errorf("A-0002 has %d units in the target, want the 1 it was loaded with", units)
	}
	sameLines(t, "the list is", s.list(t, firstRun.RunID), []string{
		loadedLine("in/orders-1.csv", mondayOrders, 2, "this run"),
		loadedLine("in/orders-2.csv", tuesdayOrders, 1, "this run"),
	})
	for _, ev := range evs.list {
		if ev.Event == engine.EventFileFinished {
			t.Errorf("the run read the data file %s", *ev.File)
		}
	}

	// A full refresh loads from the files that match now, and rewrites the list.
	refreshed, _, err := runWith(t, env(s.vars), engine.RunRequest{ProjectDir: s.dir, FullRefresh: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	loaded(t, refreshed)
	if units := mssql.Int(one(t, f, "SELECT units FROM "+f.Table("orders")+" WHERE order_no = N'A-0002'")); units != 7 {
		t.Errorf("after the full refresh A-0002 has %d units, want the corrected 7", units)
	}
	sameLines(t, "after the full refresh the list is", s.list(t, refreshed.RunID), []string{
		loadedLine("in/orders-1.csv", corrected, 2, "this run"),
		loadedLine("in/orders-2.csv", tuesdayOrders, 1, "this run"),
		loadedLine("in/orders-3.csv", wednesdayOrders, 3, "this run"),
	})
}

func TestANewNameWithLoadedContentIsLoadedAndAnAppendWarnsWithBothNames(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/empty-1.csv", ordersHeader)
	loaded(t, first(s.run(t)))

	// The same bytes under new names: one with rows, one with none.
	s.put(t, "in/orders-1-again.csv", mondayOrders)
	s.put(t, "in/empty-2.csv", ordersHeader)
	result, evs := s.run(t)
	if p := loaded(t, result); *p.RowsInserted != 2 {
		t.Errorf("the run inserted %d rows, want the 2 of the file under its new name", *p.RowsInserted)
	}
	if got, want := s.orderNumbers(t), "A-0001 A-0001 A-0002 A-0002"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
	var coded []engine.Event
	for _, ev := range evs.list {
		if ev.Level == engine.LevelWarn {
			coded = append(coded, ev)
		}
	}
	if len(coded) != 1 || coded[0].Code == nil || *coded[0].Code != engine.WarnSameContentLoaded ||
		!strings.Contains(coded[0].Message, "in/orders-1-again.csv") || !strings.Contains(coded[0].Message, "in/orders-1.csv") {
		t.Errorf("the run warned %q; want one warning, same_content_loaded, with both names of the file that has rows", warningLines(evs))
	}
	if got := len(s.list(t, result.RunID)); got != 4 {
		t.Errorf("the list holds %d files, want all 4", got)
	}
}

func TestALoadedFileGoneFromTheSourceChangesNothing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))

	if err := os.Remove(filepath.Join(s.root, "in", "orders-1.csv")); err != nil {
		t.Fatal(err)
	}
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	result, evs := s.run(t)
	loaded(t, result)
	if got, want := s.orderNumbers(t), "A-0001 A-0002 A-0003"; got != want {
		t.Errorf("the target holds %s, want the rows of the file that is gone and of the new one: %s", got, want)
	}
	sameLines(t, "the list is", s.list(t, result.RunID), []string{
		loadedLine("in/orders-1.csv", mondayOrders, 2, "an earlier run"),
		loadedLine("in/orders-2.csv", tuesdayOrders, 1, "this run"),
	})
	if said := warningLines(evs); len(said) > 0 {
		t.Errorf("the run warned: %q", said)
	}

	// Put back, it does not load twice.
	s.put(t, "in/orders-1.csv", mondayOrders)
	back := first(s.run(t))
	if p := loaded(t, back); *p.RowsInserted != 0 {
		t.Errorf("the file put back loaded %d rows, want none", *p.RowsInserted)
	}
}

func TestAFullPipelineReadsEveryMatchingFileAndReplacesTheList(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "full")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	loaded(t, first(s.run(t)))

	if err := os.Remove(filepath.Join(s.root, "in", "orders-1.csv")); err != nil {
		t.Fatal(err)
	}
	s.put(t, "in/orders-3.csv", wednesdayOrders)
	entry := s.ordersPlan(t)
	if want := `{"listed":2,"matched":2,"hidden":0,"settling":0,"loaded":0,"fetched":{"files":0,"bytes":0,"compared":0,"hashed":0},` +
		`"file_set":[{"name":"in/orders-2.csv","reason":"new","name_parts":{}},{"name":"in/orders-3.csv","reason":"new","name_parts":{}}]}`; filesOf(t, entry) != want {
		t.Errorf("the plan's files are\n  %s\nwant\n  %s", filesOf(t, entry), want)
	}
	result, evs := s.run(t)
	if p := loaded(t, result); *p.RowsInserted != 4 {
		t.Errorf("the second run inserted %d rows, want the 4 of the two files that match", *p.RowsInserted)
	}
	if got, want := s.orderNumbers(t), "A-0003 A-0004 A-0005 A-0006"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
	sameLines(t, "the list is", s.list(t, result.RunID), []string{
		loadedLine("in/orders-2.csv", tuesdayOrders, 1, "this run"),
		loadedLine("in/orders-3.csv", wednesdayOrders, 3, "this run"),
	})
	if got, want := s.fileCounts(t, result.RunID), "2 matched, 2 read, 0 left out, 4 rows"; got != want {
		t.Errorf("the run record counts %s, want %s", got, want)
	}
	if got := closingLine(t, evs); !strings.Contains(got, "from 2 data files") {
		t.Errorf("the closing line is %q, want it to count the 2 data files", got)
	}
}

func TestAnAppendWithNoMatchingFileCreatesNoTargetAndNoList(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	writeIn(t, s.dir, map[string]string{"pipelines/orders.yaml": "source: share\nfiles: in/orders-*.csv\nformat: csv\nno_files: ok\ntarget: " + f.Table("orders") + "\nstrategy: append\n" + ordersColumns})
	s.put(t, "in/notes.txt", "no data file\n")
	result, evs := s.run(t)
	loaded(t, result)
	if exists(t, f, "orders") {
		t.Error("the run created the target")
	}
	if got := closingLine(t, evs); !strings.Contains(got, "no data file matches") {
		t.Errorf("the closing line is %q, want it to say that no data file matches", got)
	}
	if n := mssql.Int(one(t, f, `SELECT (SELECT COUNT(*) FROM _scoot.loaded_files WHERE project = N'`+f.Project+`') + (SELECT COUNT(*) FROM _scoot.load_state WHERE project = N'`+f.Project+`')`)); n != 0 {
		t.Errorf("the run left %d rows of load state, want none", n)
	}
}

func TestADataFileThatChangesWhileItIsReadFailsTheRunNamingIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	// The file grows once its rows are read, before the reader is done.
	grow := func(ev engine.Event) {
		if ev.Event == engine.EventFileFinished {
			s.put(t, "in/orders-1.csv", mondayOrders+"A-0009,1,1.00,yes,2026-11-02,\n")
		}
	}
	result, _, err := runWith(t, env(s.vars), engine.RunRequest{ProjectDir: s.dir}, grow)
	if err != nil {
		t.Fatal(err)
	}
	message := fileRunFailed(t, result, engine.FailExtractFailed)
	if !strings.Contains(message, "the data file in/orders-1.csv changed while it was read") {
		t.Errorf("the run failed with %q, want it to name the file that changed while it was read", message)
	}
	if exists(t, f, "orders") {
		t.Error("the run created the target")
	}
	if n := mssql.Int(one(t, f, `SELECT COUNT(*) FROM _scoot.loaded_files WHERE project = N'`+f.Project+`'`)); n != 0 {
		t.Errorf("the list holds %d files, want none", n)
	}
}

// The list of loaded files is load state: the retention period does not
// touch it, though the run that loaded a file is pruned from the run record.
func TestPruningLeavesTheListOfLoadedFilesAlone(t *testing.T) {
	t.Parallel()
	o := newOwnRecords(t)
	goes, stays := o.old()
	o.exec(fmt.Sprintf(`INSERT INTO _scoot.loaded_files (project, target, file_name, size_bytes, modified_at, sha256, rows_loaded, loaded_at, run_id, pipeline)
VALUES (N'%s', N'db.s.gone', N'in/day-1.csv', 120, DATEADD(day, -90, SYSUTCDATETIME()), '%s', 4, DATEADD(day, -90, SYSUTCDATETIME()), N'%s', N'gone')`,
		o.f.Project, strings.Repeat("a", 64), goes))
	o.exec(fmt.Sprintf(`INSERT INTO _scoot.load_state (project, target, kind, format, document, pipeline, run_id, written_at)
VALUES (N'%s', N'db.s.gone', N'loaded_files', 1, N'{"kind":"local","host":"","root":"/srv/drop","reading":"%s"}', N'gone', N'%s', DATEADD(day, -90, SYSUTCDATETIME()))`,
		o.f.Project, strings.Repeat("0", 64), goes))

	pruning(t, o.f, o.dir)
	if got := kept(o.query, goes, stays); len(got) != 1 || !strings.HasPrefix(got[0], stays) {
		t.Fatalf("the runs kept are %q, want the later one alone: the run that loaded the file is to be pruned", got)
	}
	left := o.query(`SELECT CONCAT(f.file_name COLLATE DATABASE_DEFAULT, N' ', f.rows_loaded, N' ', f.run_id, N' ', s.kind)
FROM _scoot.loaded_files AS f JOIN _scoot.load_state AS s ON s.project = f.project AND s.target = f.target`)
	if len(left) != 1 || mssql.String(left[0][0]) != "in/day-1.csv 4 "+goes+" loaded_files" {
		t.Errorf("the list after pruning is %v, want the file as it was, under the run that is gone", left)
	}
}
