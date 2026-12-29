package local_test

// The tracer of the file sources (spec #394, issue #398): a CSV file under a
// local root loads under full, tested at the engine interface: the rows in
// the target, the rows in _scoot, the plan document and the event's fields.
// Every file is generated here, under made-up names.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// share is a project with one local file source, share, and one pipeline,
// orders, that reads a CSV file of it into the fixture's schema.
type share struct {
	f    *testdb.Fixture
	dir  string
	root string
	vars map[string]string
}

// ordersColumns are the columns the pipeline declares.
const ordersColumns = `columns:
  order_no: nvarchar(20)
  units: int
  net: {type: "decimal(18,2)", nullable: false}
  paid: bit
  ordered_on: date
  packed_at: datetime2(3)
`

func newShare(t *testing.T, f *testdb.Fixture, files string) share {
	t.Helper()
	s := share{f: f, root: t.TempDir(), vars: f.Env()}
	s.vars["SHARE_ROOT"] = s.root
	s.dir = projectOf(t, f, map[string]string{
		"orders": "source: share\nfiles: " + files + "\nformat: csv\ntarget: " + f.Table("orders") + "\nstrategy: full\n" + ordersColumns,
	})
	writeIn(t, s.dir, map[string]string{"sources/share.yaml": "type: local\nroot: {env: SHARE_ROOT}\n"})
	return s
}

// put writes a data file under the root.
func (s share) put(t *testing.T, name, content string) {
	t.Helper()
	writeIn(t, s.root, map[string]string{name: content})
}

func (s share) run(t *testing.T) (engine.RunResult, *events) {
	t.Helper()
	result, evs, err := runWith(t, env(s.vars), engine.RunRequest{ProjectDir: s.dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return result, evs
}

// target is the target's rows in the order of their order numbers, each
// column as SQL Server prints it and a NULL as NULL.
func (s share) target(t *testing.T) []string {
	t.Helper()
	rows := s.f.Query(`SELECT CONCAT_WS(N' | ', ISNULL(order_no, N'NULL'), ISNULL(CONVERT(nvarchar(20), units), N'NULL'), CONVERT(nvarchar(30), net),
	ISNULL(CONVERT(nvarchar(5), paid), N'NULL'), ISNULL(CONVERT(nvarchar(10), ordered_on, 23), N'NULL'), ISNULL(CONVERT(nvarchar(30), packed_at, 121), N'NULL'))
FROM ` + s.f.Table("orders") + ` ORDER BY order_no`)
	var out []string
	for _, r := range rows {
		out = append(out, mssql.String(r[0]))
	}
	return out
}

func sameLines(t *testing.T, what string, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s:\n  %s\nwant\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// loaded is the result of the one pipeline, which succeeded.
func loaded(t *testing.T, result engine.RunResult) engine.PipelineResult {
	t.Helper()
	if len(result.Pipelines) != 1 || result.Pipelines[0].Outcome == nil || *result.Pipelines[0].Outcome != engine.OutcomeSucceeded {
		t.Fatalf("the run: %s", reasons(result))
	}
	return result.Pipelines[0]
}

// fileRunFailed is the error of the one pipeline, of the code given.
func fileRunFailed(t *testing.T, result engine.RunResult, code engine.PipelineErrorCode) string {
	t.Helper()
	if len(result.Pipelines) != 1 || result.Pipelines[0].Error == nil || result.Pipelines[0].Error.Code != code {
		t.Fatalf("the run: %s; want %s", reasons(result), code)
	}
	return result.Pipelines[0].Error.Message
}

const novemberOrders = "Order No,Units,Net,Paid,Ordered On,Packed At,Internal Note\n" +
	"A-0001,5,1204.50,yes,2026-11-02,2026-11-03 14:05:00,first\n" +
	"A-0002,,0.005,N,2026-11-04,2026-11-05T09:00:00.125Z,\n" +
	"A-0003, 12 ,7,,,,\"left, with the neighbour\"\n"

func TestALocalCSVFileLoadsUnderFull(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newShare(t, f, "2026/orders.csv")
	s.put(t, "2026/orders.csv", novemberOrders)
	s.put(t, "2026/returns.csv", "Order No\nA-0001\n")

	result, evs := s.run(t)
	p := loaded(t, result)
	if p.RowsExtracted == nil || *p.RowsExtracted != 3 || p.RowsInserted == nil || *p.RowsInserted != 3 {
		t.Errorf("the change summary: extracted %v, inserted %v; want 3 and 3", p.RowsExtracted, p.RowsInserted)
	}

	// The rows in the target, each value converted to its column's type. A
	// column of the file that is not listed is not loaded.
	sameLines(t, "the target holds", s.target(t), []string{
		"A-0001 | 5 | 1204.50 | 1 | 2026-11-02 | 2026-11-03 14:05:00.000",
		"A-0002 | NULL | 0.01 | 0 | 2026-11-04 | 2026-11-05 09:00:00.125",
		"A-0003 | 12 | 7.00 | NULL | NULL | NULL",
	})
	// The target definition is the declaration: every column nullable unless
	// it says otherwise.
	var columns []string
	for _, r := range f.Query(`SELECT CONCAT(c.name, N' ', t.name, N' ', CASE WHEN t.name = N'nvarchar' THEN CONVERT(nvarchar(10), c.max_length / 2)
	WHEN t.name = N'decimal' THEN CONCAT(c.precision, N',', c.scale) WHEN t.name = N'datetime2' THEN CONVERT(nvarchar(10), c.scale) ELSE N'-' END,
	CASE WHEN c.is_nullable = 1 THEN N' NULL' ELSE N' NOT NULL' END)
FROM sys.columns AS c JOIN sys.types AS t ON t.user_type_id = c.user_type_id WHERE c.object_id = OBJECT_ID(N'` + f.Table("orders") + `') ORDER BY c.column_id`) {
		columns = append(columns, mssql.String(r[0]))
	}
	sameLines(t, "the target's columns are", columns, []string{
		"order_no nvarchar 20 NULL", "units int - NULL", "net decimal 18,2 NOT NULL", "paid bit - NULL", "ordered_on date - NULL", "packed_at datetime2 3 NULL",
	})

	fileEvent(t, evs, result.RunID)
	fileRecord(t, s, result.RunID)

	// Full reads the file again whole: what it holds now is the target.
	// Its columns have moved, which changes nothing: each is found by name.
	s.put(t, "2026/orders.csv", "Packed At,Net,ordered_on,PAID,units,Order No\n,3.10,2026-12-01,true,2,B-0001\n")
	loaded(t, first(s.run(t)))
	sameLines(t, "after the file was replaced the target holds", s.target(t), []string{"B-0001 | 2 | 3.10 | 1 | 2026-12-01 | NULL"})
}

// fileEvent checks the event of the one data file the run read.
func fileEvent(t *testing.T, evs *events, runID string) {
	t.Helper()
	var finished []engine.Event
	for _, ev := range evs.list {
		if ev.Event == engine.EventFileFinished {
			finished = append(finished, ev)
		}
	}
	if len(finished) != 1 {
		t.Fatalf("%d file_finished events, want 1: %v", len(finished), evs.kinds())
	}
	ev := finished[0]
	if ev.File == nil || *ev.File != "2026/orders.csv" || ev.Rows == nil || *ev.Rows != 3 || ev.Bytes == nil || *ev.Bytes != int64(len(novemberOrders)) ||
		ev.DurationMS == nil || *ev.DurationMS < 0 || ev.Level != engine.LevelInfo || ev.Pipeline == nil || *ev.Pipeline != "orders" || ev.RunID == nil || *ev.RunID != runID {
		doc, _ := json.Marshal(ev)
		t.Errorf("the file_finished event is %s\nwant the file 2026/orders.csv, 3 rows, %d bytes and a duration, at info, of this pipeline run", doc, len(novemberOrders))
	}
	if !strings.Contains(ev.Message, "2026/orders.csv") || !strings.Contains(ev.Message, "3 rows") {
		t.Errorf("the event's message is %q, want it to name the file and its rows", ev.Message)
	}
}

// fileRecord checks what the run recorded of the pipeline in _scoot, as the
// table holds it and as status reads it.
func fileRecord(t *testing.T, s share, runID string) {
	t.Helper()
	record := s.f.Query(`SELECT CONCAT_WS(N' | ', source, source_kind, CONCAT(N'[', source_object, N']'), file_pattern, files_listed, files_matched, files_read, files_left_out, rows_dropped, rows_extracted),
	CASE WHEN source_object IS NULL THEN 1 ELSE 0 END FROM _scoot.pipeline_runs WHERE run_id = N'` + runID + `'`)
	if len(record) != 1 {
		t.Fatalf("%d rows in _scoot.pipeline_runs for the run, want 1", len(record))
	}
	if got, want := mssql.String(record[0][0]), "share | local | [] | 2026/orders.csv | 2 | 1 | 1 | 0 | 0 | 3"; got != want || mssql.Int(record[0][1]) != 0 {
		t.Errorf("the run record holds\n  %s (source_object is NULL: %d)\nwant\n  %s, with an empty source_object that is not NULL", got, mssql.Int(record[0][1]), want)
	}
	// And as status reads them.
	status, err := local.New(engine.Options{LookupEnv: env(s.vars)}).Status(t.Context(), engine.StatusRequest{ProjectDir: s.dir, RunID: runID})
	if err != nil {
		t.Fatal(err)
	}
	shownRun := shown(t, status, "orders")
	if got, want := fmt.Sprintf("%s (%s) [%s] files %s, not recorded %v", text(shownRun.Source), text(shownRun.SourceKind), text(shownRun.SourceObject), text(shownRun.FilePattern), shownRun.NotRecorded),
		"share (local) [] files 2026/orders.csv, not recorded []"; got != want {
		t.Errorf("status shows %s\nwant %s", got, want)
	}
	if shownRun.FilesListed == nil || *shownRun.FilesListed != 2 || shownRun.FilesMatched == nil || *shownRun.FilesMatched != 1 ||
		shownRun.FilesRead == nil || *shownRun.FilesRead != 1 || shownRun.FilesLeftOut == nil || *shownRun.FilesLeftOut != 0 || shownRun.RowsDropped == nil || *shownRun.RowsDropped != 0 {
		doc, _ := json.Marshal(shownRun.RecordedValues)
		t.Errorf("status shows the counts %s; want 2 listed, 1 matched, 1 read, none left out and no row dropped", doc)
	}
}

// first is a run's result without its events.
func first(result engine.RunResult, _ *events) engine.RunResult { return result }

func TestAValueThatDoesNotFitFailsTheRunWithTheTargetUntouched(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newShare(t, f, "orders.csv")
	s.put(t, "orders.csv", novemberOrders)
	loaded(t, first(s.run(t)))
	before := s.target(t)

	s.put(t, "orders.csv", "Order No,Units,Net,Paid,Ordered On,Packed At\n"+
		"C-0001,5,10.00,yes,2026-12-01,2026-12-01 08:00:00\n"+
		"C-0002,five,\"1,204.50\",yes,2026-12-02,2026-12-02 08:00:00\n"+
		"C-0003,6,11.00,perhaps,02/12/2026,2026-12-02 08:00:00\n")
	result, evs := s.run(t)
	message := fileRunFailed(t, result, engine.FailExtractFailed)
	// Every column was converted before the run failed, and each value is
	// named by its data file, its record, itself and the type declared.
	for _, want := range []string{
		"4 values of the data file orders.csv do not fit the types its columns declare",
		`units: 1 value does not fit int. orders.csv, record 2: "five" is not a number`,
		`net: 1 value does not fit decimal(18,2). orders.csv, record 2: "1,204.50" is not a number`,
		`paid: 1 value does not fit bit. orders.csv, record 3: "perhaps" is not a yes or a no`,
		`ordered_on: 1 value does not fit date. orders.csv, record 3: "02/12/2026" is not ISO text`,
	} {
		if !strings.Contains(message, want) {
			t.Errorf("the failure lacks\n  %s\nit is\n  %s", want, message)
		}
	}
	sameLines(t, "the target, which the failed run must not touch, holds", s.target(t), before)
	// The file was read to its end, so its event is there.
	for _, ev := range evs.list {
		if ev.Event == engine.EventFileFinished && (ev.Rows == nil || *ev.Rows != 3) {
			t.Errorf("the file_finished event has the rows %v, want 3", ev.Rows)
		}
	}
	// The failed run recorded what it listed, and read no file to a success.
	record := f.Query(`SELECT CONCAT_WS(N' | ', outcome, error_code, source_kind, file_pattern, files_listed, files_matched, ISNULL(CONVERT(nvarchar(10), files_read), N'NULL'))
FROM _scoot.pipeline_runs WHERE run_id = N'` + result.RunID + `'`)
	if got, want := mssql.String(record[0][0]), "failed | extract_failed | local | orders.csv | 1 | 1 | NULL"; got != want {
		t.Errorf("the failed run's record holds\n  %s\nwant\n  %s", got, want)
	}
}

func TestAListedColumnTheDataFileLacksFailsTheRunNamingTheFile(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newShare(t, f, "orders.csv")
	s.put(t, "orders.csv", "Order No,Net,Paid,Ordered On\nA-0001,1.00,yes,2026-11-02\n")
	message := fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed)
	if want := "the data file orders.csv has no column units or packed_at: its header names Order No, Net, Paid and Ordered On"; !strings.Contains(message, want) {
		t.Errorf("the failure is\n  %s\nwant it to say\n  %s", message, want)
	}
	if exists(t, f, "orders") {
		t.Error("the target was created")
	}
}

// A NULL in a column declared nullable: false is the conversion's to find,
// in the extract stage: the check before writing cannot name a record (spec
// #394, section 25; ADR 0026).
func TestAnEmptyValueInAColumnThatIsNotNullableFailsTheExtractNamingItsRecord(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newShare(t, f, "orders.csv")
	s.put(t, "orders.csv", "Order No,Units,Net,Paid,Ordered On,Packed At\nA-0001,5,,yes,2026-11-02,2026-11-03 14:05:00\n")
	message := fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed)
	if want := "net: 1 value does not fit decimal(18,2). orders.csv, record 1: there is no value, and the column is declared nullable: false."; !strings.Contains(message, want) {
		t.Errorf("the failure is\n  %s\nwant it to say\n  %s", message, want)
	}
	if exists(t, f, "orders") {
		t.Error("the target was created")
	}
}

func TestAPlanOfAFilePipelineListsItsFilesAndReadsNoRow(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newShare(t, f, "2026/orders.csv")
	// A file whose rows would fail a run: a plan opens no data file.
	s.put(t, "2026/orders.csv", "these,are,not,the,columns\n")
	s.put(t, "2026/other.csv", "a\n")
	s.put(t, "2026/third.csv", "a\n")
	eng := local.New(engine.Options{LookupEnv: env(s.vars)})
	result, err := eng.Plan(context.Background(), engine.PlanRequest{ProjectDir: s.dir})
	if err != nil {
		t.Fatal(err)
	}
	entry := planned(t, result, "orders")
	if entry.Outcome != engine.PlanWouldRun || entry.Action == nil || *entry.Action != engine.ActionCreateTable || entry.SourceType != "local" || entry.Source != "share" {
		doc, _ := json.Marshal(entry)
		t.Fatalf("the entry is %s\nwant one that would create the table from the local source share", doc)
	}
	files, _ := json.Marshal(entry.Files)
	if want := `{"listed":3,"matched":1,"hidden":0,"settling":0,"loaded":0,"fetched":{"files":0,"bytes":0,"compared":0,"hashed":0},` +
		`"file_set":[{"name":"2026/orders.csv","reason":"new","name_parts":{}}]}`; string(files) != want {
		t.Errorf("files is\n  %s\nwant\n  %s", files, want)
	}
	var definition []string
	for _, c := range entry.Definition {
		definition = append(definition, fmt.Sprintf("%s %s %v", c.Column, c.Type, c.Nullable))
	}
	sameLines(t, "the definition the plan shows is", definition, []string{
		"order_no nvarchar(20) true", "units int true", "net decimal(18,2) false", "paid bit true", "ordered_on date true", "packed_at datetime2(3) true",
	})
	if exists(t, f, "orders") {
		t.Error("the plan created the target")
	}

	// The other sources' pipelines have the key, and nothing in it.
	doc, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), `"files":{"listed":3`) {
		t.Errorf("the plan document lacks the files object: %s", doc)
	}
}

func TestNoMatchingFileBlocksThePlanAndFailsTheRun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newShare(t, f, "2026/orders.csv")
	// Case counts, whatever the file system makes of it.
	s.put(t, "2026/Orders.CSV", novemberOrders)
	want := "no data file matches 2026/orders.csv on the source share: 1 name was listed under 2026/, and it does not match; 1 name fits only when case is ignored: 2026/Orders.CSV"

	result, err := local.New(engine.Options{LookupEnv: env(s.vars)}).Plan(context.Background(), engine.PlanRequest{ProjectDir: s.dir})
	if err != nil {
		t.Fatal(err)
	}
	entry := blockedBy(t, result, "orders", engine.BlockNoMatchingFile)
	if entry.Block.Message != want {
		t.Errorf("the plan is blocked with\n  %s\nwant\n  %s", entry.Block.Message, want)
	}
	if entry.Files == nil || entry.Files.Listed != 1 || entry.Files.Matched != 0 {
		t.Errorf("the blocked entry's files are %+v, want 1 listed and none matched", entry.Files)
	}
	run := first(s.run(t))
	if message := fileRunFailed(t, run, engine.BlockNoMatchingFile); message != want {
		t.Errorf("the run failed with\n  %s\nwant\n  %s", message, want)
	}
	if exists(t, f, "orders") {
		t.Error("the target was created")
	}
	record := f.Query(`SELECT CONCAT_WS(N' | ', outcome, error_code, file_pattern, files_listed, files_matched) FROM _scoot.pipeline_runs WHERE run_id = N'` + run.RunID + `'`)
	if got, want := mssql.String(record[0][0]), "failed | no_matching_file | 2026/orders.csv | 1 | 0"; got != want {
		t.Errorf("the run's record holds\n  %s\nwant\n  %s", got, want)
	}
}

func TestDoctorChecksThatALocalRootExistsIsAFolderAndCanBeListed(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newShare(t, f, "orders.csv")
	result, err := doctor(t, s.vars, engine.DoctorRequest{ProjectDir: s.dir})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, result, engine.CheckSourceConnects, "share"); !c.OK || c.Message != "the root exists, is a folder and can be listed" {
		t.Errorf("source_connects of a root that is a folder: %+v", c)
	}

	// It says nothing of any data file: the root holds none.
	file := filepath.Join(s.root, "orders.csv")
	if err := os.WriteFile(file, []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, root, want string }{
		{"a root that is not there", filepath.Join(s.root, "gone"), "the root " + filepath.Join(s.root, "gone") + " does not exist"},
		{"a root that is a file", file, "the root " + file + " is not a folder"},
	} {
		vars := s.f.Env()
		vars["SHARE_ROOT"] = c.root
		result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: s.dir})
		if err != nil {
			t.Fatal(err)
		}
		if got := check(t, result, engine.CheckSourceConnects, "share"); got.OK || !strings.Contains(got.Message, c.want) {
			t.Errorf("%s: source_connects is %+v, want it to fail saying %s", c.name, got, c.want)
		}
	}
}

// A root that is gone when a run starts is a source that cannot be reached.
func TestARootThatIsNotThereIsASourceThatCannotBeReached(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newShare(t, f, "orders.csv")
	s.vars["SHARE_ROOT"] = filepath.Join(s.root, "gone")
	message := fileRunFailed(t, first(s.run(t)), engine.BlockSourceUnreachable)
	if !strings.Contains(message, "the source share could not be connected to") || !strings.Contains(message, "does not exist") {
		t.Errorf("the failure is %s\nwant it to say the source share could not be connected to, because its root does not exist", message)
	}
}
