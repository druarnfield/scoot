package local_test

// scoot files list, forget and accept (file sources spec #394, section 21;
// issue #409), tested at the engine interface: what each returns, the list
// of loaded files in _scoot, and what the next run and the next plan do.
// Every file is generated here, under made-up names.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// within is a context for one call of the engine.
func within(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func (s share) engine() engine.Engine {
	return local.New(engine.Options{LookupEnv: env(s.vars)})
}

// loadedFiles is the orders pipeline's list of loaded files, or the part of
// it that the names and patterns pick.
func (s share) loadedFiles(t *testing.T, files ...string) engine.FilesListResult {
	t.Helper()
	result, err := s.engine().ListFiles(within(t), engine.FilesListRequest{ProjectDir: s.dir, Pipeline: "orders", Files: files})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// namesOf are the names of loaded files, an accepted one marked.
func namesOf(files []engine.LoadedFile) string {
	var out []string
	for _, f := range files {
		name := f.FileName
		if f.Accepted {
			name += " (accepted)"
		}
		out = append(out, name)
	}
	return strings.Join(out, " ")
}

// refusedWith is the message of the engine error of the code given.
func refusedWith(t *testing.T, err error, code engine.ErrorCode) string {
	t.Helper()
	var engErr *engine.Error
	if !errors.As(err, &engErr) || engErr.Code != code {
		t.Fatalf("the error is %v; want the engine error %s", err, code)
	}
	return engErr.Message
}

func TestFilesListGivesTheRowsOfTheListAsItsColumns(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/**/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/late/orders-2.csv", tuesdayOrders)
	at := s.touch(t, "in/orders-1.csv")
	run := first(s.run(t))
	loaded(t, run)

	// The source is not needed: its variable is not even set.
	delete(s.vars, "SHARE_ROOT")
	result := s.loadedFiles(t)
	if result.Project != f.Project || result.Environment != "test" || result.Pipeline != "orders" || !strings.HasSuffix(result.Target, ".orders") ||
		!result.StateSchemaExists || !result.ListExists || result.Damaged != nil {
		t.Errorf("the list is of %+v", result)
	}
	if got, want := namesOf(result.Files), "in/late/orders-2.csv in/orders-1.csv"; got != want {
		t.Fatalf("the list holds %s, want %s", got, want)
	}
	file := result.Files[1]
	if when, err := time.Parse(time.RFC3339, file.LoadedAt); err != nil || time.Since(when).Abs() > time.Hour {
		t.Errorf("it was loaded at %q, want just now", file.LoadedAt)
	}
	file.LoadedAt = ""
	doc, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf(`{"project":%q,"target":%q,"file_name":"in/orders-1.csv","size_bytes":%d,"modified_at":%q,"etag":null,"sha256":%q,"rows_loaded":2,`+
		`"loaded_at":"","run_id":%q,"pipeline":"orders","accepted":false,"accepted_by":null}`,
		f.Project, strings.ToLower(result.Target), len(mondayOrders), at.Format("2006-01-02T15:04:05.0000000Z"), fileSHA(mondayOrders), run.RunID); string(doc) != want {
		t.Errorf("a loaded file is\n  %s\nwant\n  %s", doc, want)
	}

	// Exact names and patterns narrow it, and one that picks none is no error.
	for asked, want := range map[string]string{
		"in/orders-1.csv":                 "in/orders-1.csv",
		"**/orders-2.csv":                 "in/late/orders-2.csv",
		"in/orders-1.csv in/late/*.csv":   "in/late/orders-2.csv in/orders-1.csv",
		"in/Orders-1.csv in/orders-9.csv": "",
	} {
		if got := namesOf(s.loadedFiles(t, strings.Fields(asked)...).Files); got != want {
			t.Errorf("--file %s lists %q, want %q", asked, got, want)
		}
	}
}

func TestFilesListOfATargetWithNoListSaysSo(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	if result := s.loadedFiles(t); result.ListExists || result.Files == nil || len(result.Files) != 0 {
		t.Errorf("the list of a pipeline that never ran: %+v; want none, and files []", result)
	}
}

func TestFilesOfAPipelineThatIsNotThereOrReadsNoDataFilesAreRefused(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	writeIn(t, s.dir, map[string]string{
		"pipelines/returns.yaml": "source: src\ntable: " + f.Table("returns") + "\ntarget: " + f.Table("dst") + "\nstrategy: append\n",
	})
	calls := map[string]func(pipeline string) error{
		"list": func(pipeline string) error {
			_, err := s.engine().ListFiles(within(t), engine.FilesListRequest{ProjectDir: s.dir, Pipeline: pipeline})
			return err
		},
		"forget": func(pipeline string) error {
			_, err := s.engine().ForgetFiles(within(t), engine.FilesChangeRequest{ProjectDir: s.dir, Pipeline: pipeline, Files: []string{"a.csv"}})
			return err
		},
		"accept": func(pipeline string) error {
			_, err := s.engine().AcceptFiles(within(t), engine.FilesChangeRequest{ProjectDir: s.dir, Pipeline: pipeline, Files: []string{"a.csv"}})
			return err
		},
	}
	for name, call := range calls {
		if message := refusedWith(t, call("order"), engine.CodeUnknownPipeline); !strings.Contains(message, `"order"`) {
			t.Errorf("%s of a pipeline that is not there: %s", name, message)
		}
		if message := refusedWith(t, call("returns"), engine.CodeFilesRefused); !strings.Contains(message, "returns reads no data files") {
			t.Errorf("%s of a pipeline that reads a table: %s", name, message)
		}
	}
}

func (s share) forget(t *testing.T, dryRun bool, files ...string) (engine.FilesForgetResult, error) {
	t.Helper()
	return s.engine().ForgetFiles(within(t), engine.FilesChangeRequest{ProjectDir: s.dir, Pipeline: "orders", Files: files, DryRun: dryRun})
}

func TestAForgottenFileIsNewToTheNextRun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	s.put(t, "in/orders-3.csv", wednesdayOrders)
	loaded(t, first(s.run(t)))
	const every = "in/orders-1.csv in/orders-2.csv in/orders-3.csv"

	// A dry run says what would go, and writes nothing.
	result, err := s.forget(t, true, "in/orders-1.csv", "in/*-2.csv")
	if err != nil {
		t.Fatal(err)
	}
	if !result.DryRun || namesOf(result.Files) != "in/orders-1.csv in/orders-2.csv" || result.Strategy != "append" || result.Files[0].RowsLoaded != 2 {
		t.Errorf("the dry run gives %+v", result)
	}
	if got := namesOf(s.loadedFiles(t).Files); got != every {
		t.Errorf("after the dry run the list holds %s, want %s", got, every)
	}

	result, err = s.forget(t, false, "in/orders-2.csv")
	if err != nil {
		t.Fatal(err)
	}
	if result.DryRun || namesOf(result.Files) != "in/orders-2.csv" {
		t.Errorf("forgetting gives %+v", result)
	}
	if got, want := namesOf(s.loadedFiles(t).Files), "in/orders-1.csv in/orders-3.csv"; got != want {
		t.Errorf("the list holds %s, want %s", got, want)
	}
	// The target is as it was, and the next run loads the file as a new one.
	if got, want := s.orderNumbers(t), "A-0001 A-0002 A-0003 A-0004 A-0005 A-0006"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
	if entry := s.ordersPlan(t); len(entry.Files.FileSet) != 1 || entry.Files.FileSet[0].Name != "in/orders-2.csv" || entry.Files.FileSet[0].Reason != engine.FileNew {
		t.Errorf("the plan's files are %s, want in/orders-2.csv alone, new", filesOf(t, entry))
	}
	if p := loaded(t, first(s.run(t))); *p.RowsInserted != 1 {
		t.Errorf("the next run inserted %d rows, want the 1 of the forgotten file", *p.RowsInserted)
	}
	if got := namesOf(s.loadedFiles(t).Files); got != every {
		t.Errorf("after the next run the list holds %s, want %s", got, every)
	}
}

// One name that is not in the list refuses the whole request, so that a
// mistyped name is noticed.
func TestForgettingRefusesWhatIsNotInTheListAndChangesNothing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)

	// With no list there is nothing to forget, with a state schema or without.
	_, err := s.forget(t, false, "in/orders-1.csv")
	if message := refusedWith(t, err, engine.CodeFilesRefused); !strings.Contains(message, "has no list of loaded files") {
		t.Errorf("with no list: %s", message)
	}
	loaded(t, first(s.run(t)))

	for name, c := range map[string]struct {
		files []string
		says  string
	}{
		"no --file":              {nil, "--file"},
		"a name not in the list": {[]string{"in/orders-1.csv", "in/Orders-1.csv"}, "in/Orders-1.csv"},
		"a pattern for nothing":  {[]string{"out/*.csv"}, "out/*.csv"},
		"no name and no pattern": {[]string{"/in/orders-1.csv"}, "starts with /"},
	} {
		_, err := s.forget(t, false, c.files...)
		if message := refusedWith(t, err, engine.CodeFilesRefused); !strings.Contains(message, c.says) {
			t.Errorf("%s: %q, want it to say %q", name, message, c.says)
		}
	}
	if got := namesOf(s.loadedFiles(t).Files); got != "in/orders-1.csv" {
		t.Errorf("the list holds %q, want in/orders-1.csv still", got)
	}

	// Every file forgotten leaves a list with no file in it, which is not a
	// list that is missing: the next run is not stopped.
	if _, err := s.forget(t, false, "in/orders-1.csv"); err != nil {
		t.Fatal(err)
	}
	if list := s.loadedFiles(t); !list.ListExists || len(list.Files) != 0 {
		t.Errorf("the list after its last file is forgotten: %+v; want one with no file", list)
	}
	loaded(t, first(s.run(t)))
	if got, want := s.orderNumbers(t), "A-0001 A-0001 A-0002 A-0002"; got != want {
		t.Errorf("the target holds %s, want the rows loaded again beside those it held: %s", got, want)
	}
}

func (s share) accept(t *testing.T, dryRun bool, files ...string) (engine.FilesAcceptResult, error) {
	t.Helper()
	return s.engine().AcceptFiles(within(t), engine.FilesChangeRequest{ProjectDir: s.dir, Pipeline: "orders", Files: files, DryRun: dryRun})
}

// brokenOrders has a row with too few fields, which fails the run that reads
// it.
const brokenOrders = ordersHeader + "A-0009,1\n"

// forgetAsPrinted runs the `scoot files forget` command that the block of a
// changed file with no rows recorded prints, with the file's name for NAME.
// The plan's block says the same as the run's failure.
func (s share) forgetAsPrinted(t *testing.T, message, file string) {
	t.Helper()
	if !strings.Contains(message, file+"; scoot recorded no rows from it") || strings.Contains(message, "rows are in the target") {
		t.Errorf("the run failed with %q; want it to say that no rows were recorded from %s, and not that its rows are in the target", message, file)
	}
	if said := s.ordersPlan(t).Block; said == nil || said.Message != message {
		t.Errorf("the plan's block is %+v, and the run failed with %q", said, message)
	}
	_, command, found := strings.Cut(message, "run `")
	command, _, closed := strings.Cut(command, "`")
	words := strings.Fields(command)
	if !found || !closed || len(words) != 6 || strings.Join(words[:3], " ") != "scoot files forget" || words[3] != "orders" || words[4] != "--file" || words[5] != "NAME" {
		t.Fatalf("the run failed with %q; want it to give `scoot files forget orders --file NAME`", message)
	}
	if _, err := s.engine().ForgetFiles(within(t), engine.FilesChangeRequest{ProjectDir: s.dir, Pipeline: words[3], Files: []string{file}}); err != nil {
		t.Fatal(err)
	}
}

func TestAnAcceptedFileIsLeftOutAndALaterChangeToItIsNoticed(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))
	s.put(t, "in/orders-2.csv", brokenOrders)
	s.put(t, "in/orders-3.csv", wednesdayOrders)
	fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed)

	// A dry run says what would be recorded, and records nothing.
	dry, err := s.accept(t, true, "in/orders-2.csv")
	if err != nil {
		t.Fatal(err)
	}
	accepted := engine.AcceptedFile{FileName: "in/orders-2.csv", SizeBytes: int64(len(brokenOrders)), SHA256: fileSHA(brokenOrders)}
	if !dry.DryRun || len(dry.Files) != 1 || dry.Files[0] != accepted || dry.Strategy != "append" || len(dry.AlreadyLoaded) != 0 {
		t.Errorf("the dry run gives %+v, want %+v", dry, accepted)
	}
	if got := namesOf(s.loadedFiles(t).Files); got != "in/orders-1.csv" {
		t.Errorf("after the dry run the list holds %s, want in/orders-1.csv alone", got)
	}

	result, err := s.accept(t, false, "in/orders-2.csv")
	if err != nil {
		t.Fatal(err)
	}
	if result.DryRun || len(result.Files) != 1 || result.Files[0] != accepted {
		t.Errorf("accepting gives %+v, want %+v", result, accepted)
	}
	list := s.loadedFiles(t).Files
	if got, want := namesOf(list), "in/orders-1.csv in/orders-2.csv (accepted)"; got != want {
		t.Fatalf("the list holds %s, want %s", got, want)
	}
	row := list[1]
	if row.RunID != nil || row.RowsLoaded != 0 || row.Pipeline != "orders" || row.SHA256 != accepted.SHA256 || row.SizeBytes != accepted.SizeBytes {
		t.Errorf("the accepted file's row is %+v; want no run, no rows, and its bytes' hash", row)
	}
	who := mssql.String(one(t, f, "SELECT SUSER_SNAME() + N'@'"))
	if row.AcceptedBy == nil || !strings.HasPrefix(*row.AcceptedBy, who) || len(*row.AcceptedBy) == len(who) {
		t.Errorf("it was accepted by %v, want the login and the client's host name: %s…", row.AcceptedBy, who)
	}
	if when, err := time.Parse(time.RFC3339, row.LoadedAt); err != nil || time.Since(when).Abs() > time.Hour {
		t.Errorf("it was accepted at %q, want just now", row.LoadedAt)
	}

	// The next run leaves it out, and loads what the broken file held up.
	run := first(s.run(t))
	if p := loaded(t, run); *p.RowsInserted != 3 {
		t.Errorf("the next run inserted %d rows, want the 3 of in/orders-3.csv", *p.RowsInserted)
	}
	if got, want := s.fileCounts(t, run.RunID), "3 matched, 1 read, 2 left out, 3 rows"; got != want {
		t.Errorf("the run record counts %s, want %s", got, want)
	}

	// Its supplier sends it again whole: that is a changed file.
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	// The message gives the command that forgets it, with the pipeline's
	// name, and does not say that its rows are in the target.
	s.forgetAsPrinted(t, fileRunFailed(t, first(s.run(t)), engine.BlockChangedFile), "in/orders-2.csv")
	if p := loaded(t, first(s.run(t))); *p.RowsInserted != 1 {
		t.Errorf("the run after the forget inserted %d rows, want the 1 of in/orders-2.csv", *p.RowsInserted)
	}
	if got, want := s.orderNumbers(t), "A-0001 A-0002 A-0003 A-0004 A-0005 A-0006"; got != want {
		t.Errorf("the target holds %s, want each row once: %s", got, want)
	}
}

// The first run of a pipeline is stopped by a broken file as any other is.
func TestAFileIsAcceptedBeforeThePipelineHasLoadedAnything(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", brokenOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed)
	if _, err := s.accept(t, false, "in/orders-1.csv"); err != nil {
		t.Fatal(err)
	}
	if exists(t, f, "orders") {
		t.Error("accepting a file created the target")
	}
	if entry := s.ordersPlan(t); !entry.FirstRun || len(entry.Files.FileSet) != 1 || entry.Files.FileSet[0].Name != "in/orders-2.csv" {
		t.Errorf("the plan's files are %s, want in/orders-2.csv alone on a first run", filesOf(t, entry))
	}
	loaded(t, first(s.run(t)))
	if got, want := namesOf(s.loadedFiles(t).Files), "in/orders-1.csv (accepted) in/orders-2.csv"; got != want {
		t.Errorf("after the first run the list holds %s, want %s", got, want)
	}
}

// A target with rows and no list stops an append: accepting what it holds
// already makes the list, and leaves an older list's rows out of it.
func TestAcceptingWhatATargetHoldsMakesTheListThatWasMissing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	loaded(t, first(s.run(t)))
	document := mssql.String(one(t, f, "SELECT document FROM _scoot.load_state WHERE project = N'"+f.Project+"'"))
	f.Exec("DELETE FROM _scoot.load_state WHERE project = N'" + f.Project + "'")
	f.Exec("UPDATE _scoot.loaded_files SET file_name = N'in/older.csv' WHERE project = N'" + f.Project + "' AND file_name = N'in/orders-1.csv'")
	s.put(t, "in/orders-3.csv", wednesdayOrders)
	message := fileRunFailed(t, first(s.run(t)), engine.BlockLoadedFilesMissing)
	if !strings.Contains(message, "scoot files accept") {
		t.Errorf("the failure is %q, want it to name scoot files accept", message)
	}

	if _, err := s.accept(t, false, "in/orders-1.csv", "in/orders-2.csv"); err != nil {
		t.Fatal(err)
	}
	if got, want := namesOf(s.loadedFiles(t).Files), "in/orders-1.csv (accepted) in/orders-2.csv (accepted)"; got != want {
		t.Errorf("the list holds %s, want %s", got, want)
	}
	// The record beside it says what a run's does.
	if got := mssql.String(one(t, f, "SELECT document FROM _scoot.load_state WHERE kind = N'loaded_files' AND run_id IS NULL AND project = N'"+f.Project+"'")); got != document {
		t.Errorf("the record beside the list is %s, want as a run wrote it: %s", got, document)
	}
	if p := loaded(t, first(s.run(t))); *p.RowsInserted != 3 {
		t.Errorf("the next run inserted %d rows, want the 3 of the new file", *p.RowsInserted)
	}
}

func TestAcceptingLeavesALoadedFileAsItIsAndTakesAChangedOneAsItIsNow(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	run := first(s.run(t))
	loaded(t, run)
	// The first is only touched; the second is other bytes under its name.
	s.touch(t, "in/orders-1.csv")
	s.put(t, "in/orders-2.csv", brokenOrders)

	result, err := s.accept(t, false, "in/*.csv")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Files) != 1 || result.Files[0].FileName != "in/orders-2.csv" || !result.Files[0].Changed || strings.Join(result.AlreadyLoaded, " ") != "in/orders-1.csv" {
		t.Errorf("accepting gives %+v; want in/orders-2.csv accepted as a changed file, and in/orders-1.csv loaded already", result)
	}
	list := s.loadedFiles(t).Files
	if got, want := namesOf(list), "in/orders-1.csv in/orders-2.csv (accepted)"; got != want {
		t.Fatalf("the list holds %s, want %s", got, want)
	}
	if list[0].RunID == nil || *list[0].RunID != run.RunID {
		t.Errorf("the loaded file's row is %+v, want it as the run wrote it", list[0])
	}
	// The row scoot loaded from the name is still in the target.
	if list[1].RowsLoaded != 1 || list[1].SHA256 != fileSHA(brokenOrders) {
		t.Errorf("the accepted file's row is %+v; want the hash of the bytes it has now, and the 1 row loaded under its name", list[1])
	}
	if p := loaded(t, first(s.run(t))); *p.RowsInserted != 0 {
		t.Errorf("the next run inserted %d rows, want none", *p.RowsInserted)
	}
	// Again, it finds nothing to record.
	if result, err = s.accept(t, false, "in/*.csv"); err != nil || len(result.Files) != 0 || len(result.AlreadyLoaded) != 2 {
		t.Errorf("accepting again gives %+v, %v; want both loaded already", result, err)
	}
}

func TestAcceptingRefusesANameThatDoesNotMatchNow(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv\nexcept: ['in/orders-0*.csv']", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	s.put(t, "in/orders-01.csv", wednesdayOrders)
	s.put(t, "in/returns.csv", brokenOrders)
	loaded(t, first(s.run(t)))
	if err := os.Remove(filepath.Join(s.root, "in", "orders-1.csv")); err != nil {
		t.Fatal(err)
	}
	s.put(t, "in/orders-3.csv", brokenOrders)
	for name, c := range map[string]struct {
		files []string
		says  string
	}{
		"no --file":                        {nil, "--file"},
		"a name that is not there":         {[]string{"in/orders-3.csv", "in/orders-9.csv"}, "in/orders-9.csv"},
		"a loaded file gone since":         {[]string{"in/orders-1.csv"}, "in/orders-1.csv"},
		"a file the pattern does not pick": {[]string{"in/returns.csv"}, "in/returns.csv"},
		"a file except leaves out":         {[]string{"in/orders-01.csv"}, "in/orders-01.csv"},
		"a pattern that picks nothing":     {[]string{"out/*.csv"}, "out/*.csv"},
	} {
		_, err := s.accept(t, false, c.files...)
		if message := refusedWith(t, err, engine.CodeFilesRefused); !strings.Contains(message, c.says) {
			t.Errorf("%s: %q, want it to say %q", name, message, c.says)
		}
	}
	if got, want := namesOf(s.loadedFiles(t).Files), "in/orders-1.csv in/orders-2.csv"; got != want {
		t.Errorf("the list holds %s, want it as it was: %s", got, want)
	}

	// A source that cannot be reached is said to be just that.
	s.vars["SHARE_ROOT"] = filepath.Join(s.root, "gone")
	_, err := s.accept(t, false, "in/orders-3.csv")
	refusedWith(t, err, engine.CodeSourceUnreachable)
}

// Acceptances do not survive a full refresh, which reads every matching file:
// plan counts the accepted ones first.
func TestAFullRefreshReadsAnAcceptedFileAndThePlanCountsIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	if _, err := s.accept(t, false, "in/orders-2.csv"); err != nil {
		t.Fatal(err)
	}
	if entry := s.ordersPlan(t); len(entry.Warnings) != 0 {
		t.Errorf("the plan of an ordinary run warns %+v", entry.Warnings)
	}
	planned, err := s.engine().Plan(within(t), engine.PlanRequest{ProjectDir: s.dir, FullRefresh: true})
	if err != nil {
		t.Fatal(err)
	}
	entry := planned.Pipelines[0]
	if len(entry.Warnings) != 1 || entry.Warnings[0].Code != engine.WarnAcceptedFilesRead || !strings.Contains(entry.Warnings[0].Message, "1 accepted file") {
		t.Errorf("the plan of a full refresh warns %+v, want accepted_files_read, of 1 accepted file", entry.Warnings)
	}
	if set := entry.Files.FileSet; len(set) != 2 || set[0].Reason != engine.FileNew || set[1].Reason != engine.FileAccepted {
		t.Errorf("the plan's files are %s, want the second read as an accepted file", filesOf(t, entry))
	}
	result, evs, err := runWith(t, env(s.vars), engine.RunRequest{ProjectDir: s.dir, FullRefresh: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	loaded(t, result)
	warned := 0
	for _, ev := range evs.list {
		if ev.Code != nil && *ev.Code == engine.WarnAcceptedFilesRead {
			warned++
		}
	}
	if warned != 1 {
		t.Errorf("the run warned %q; want accepted_files_read once, with its code", warningLines(evs))
	}
	if got, want := s.orderNumbers(t), "A-0001 A-0002 A-0003"; got != want {
		t.Errorf("the target holds %s, want the accepted file's rows too: %s", got, want)
	}
	if got, want := namesOf(s.loadedFiles(t).Files), "in/orders-1.csv in/orders-2.csv"; got != want {
		t.Errorf("the list holds %s, want no acceptance left: %s", got, want)
	}
}

// A run holds its target's lock from its start to its commit: the list is
// not changed under it, and is read all the same.
func TestTheLoadedFilesAreNotChangedWhileARunHoldsTheTarget(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))
	s.put(t, "in/orders-2.csv", tuesdayOrders)

	holder, err := f.Begin(within(t))
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	name := strings.ToUpper(testdb.Database() + "." + f.Table("orders"))
	if granted, err := holder.Lock(within(t), state.TargetLock(name), 0); err != nil || !granted {
		t.Fatalf("holding the lock: granted %v, %v", granted, err)
	}
	_, err = s.forget(t, false, "in/orders-1.csv")
	refusedWith(t, err, engine.CodeTargetLockHeld)
	_, err = s.accept(t, false, "in/orders-2.csv")
	refusedWith(t, err, engine.CodeTargetLockHeld)
	if _, err := s.forget(t, true, "in/orders-1.csv"); err != nil {
		t.Errorf("a dry run, which takes no lock: %v", err)
	}
	if got := namesOf(s.loadedFiles(t).Files); got != "in/orders-1.csv" {
		t.Errorf("the list holds %q, want in/orders-1.csv alone", got)
	}
}

// A record scoot cannot read is a full refresh's to replace, not theirs.
func TestADamagedListIsShownAsDamagedAndNotChanged(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	f.Exec("UPDATE _scoot.load_state SET document = N'{}' WHERE project = N'" + f.Project + "'")

	if list := s.loadedFiles(t); list.Damaged == nil || namesOf(list.Files) != "in/orders-1.csv" {
		t.Errorf("the damaged list: %+v; want why, and the files it holds", list)
	}
	for name, change := range map[string]func() error{
		"forget": func() error { _, err := s.forget(t, false, "in/orders-1.csv"); return err },
		"accept": func() error { _, err := s.accept(t, false, "in/orders-2.csv"); return err },
	} {
		if message := refusedWith(t, change(), engine.CodeFilesRefused); !strings.Contains(message, "--full-refresh") {
			t.Errorf("%s: %q, want it to name --full-refresh", name, message)
		}
	}
	if got := namesOf(s.loadedFiles(t).Files); got != "in/orders-1.csv" {
		t.Errorf("the list holds %q, want it as it was", got)
	}
}

// None of the three creates or migrates the state schema: a run does.
func TestTheLoadedFilesOfAnEnvironmentWithNoStateSchema(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := share{f: f, root: t.TempDir(), vars: f.Env()}
	s.vars["SHARE_ROOT"] = s.root
	srv, dir := ownDatabase(t, f, map[string]string{
		"orders": "source: share\nfiles: in/orders-*.csv\nformat: csv\ntarget: dbo.orders\nstrategy: append\n" + ordersColumns,
	})
	s.dir = dir
	writeIn(t, s.dir, map[string]string{"sources/share.yaml": "type: local\nroot: {env: SHARE_ROOT}\n"})
	s.put(t, "in/orders-1.csv", mondayOrders)

	if list := s.loadedFiles(t); list.StateSchemaExists || list.ListExists || len(list.Files) != 0 {
		t.Errorf("the list: %+v; want no state schema, no list and no file", list)
	}
	_, err := s.forget(t, false, "in/orders-1.csv")
	refusedWith(t, err, engine.CodeFilesRefused)
	_, err = s.accept(t, false, "in/orders-1.csv")
	refusedWith(t, err, engine.CodeStateSchemaOlder)
	rows, err := srv.Query(within(t), "SELECT COUNT(*) FROM sys.schemas WHERE name = N'_scoot'")
	if err != nil || len(rows) != 1 || mssql.Int(rows[0][0]) != 0 {
		t.Errorf("the state schema after them: %v, %v; want none", rows, err)
	}
}
