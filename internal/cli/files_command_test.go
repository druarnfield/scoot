package cli_test

// scoot files list, forget and accept at the command line (file sources spec
// #394, section 21; issue #409). Their text is not a contract; the JSON of
// the list is.

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// filesEngine answers the three operations with canned results and records
// the requests.
type filesEngine struct {
	fakeEngine
	list     engine.FilesListResult
	forgot   engine.FilesForgetResult
	accepted engine.FilesAcceptResult
	err      error
	asked    *[]any
}

func (f filesEngine) ask(req any) {
	if f.asked != nil {
		*f.asked = append(*f.asked, req)
	}
}

func (f filesEngine) ListFiles(_ context.Context, req engine.FilesListRequest) (engine.FilesListResult, error) {
	f.ask(req)
	return f.list, f.err
}

func (f filesEngine) ForgetFiles(_ context.Context, req engine.FilesChangeRequest) (engine.FilesForgetResult, error) {
	f.ask(req)
	return f.forgot, f.err
}

func (f filesEngine) AcceptFiles(_ context.Context, req engine.FilesChangeRequest) (engine.FilesAcceptResult, error) {
	f.ask(req)
	return f.accepted, f.err
}

const filesHash = "c4207316a37dc39240cf8e9ad9189bfaf1cdfdb476f5e2225482c99855fa14d8"

// twoLoaded are a file a run loaded and one an operator accepted.
func twoLoaded() []engine.LoadedFile {
	return []engine.LoadedFile{
		{
			Project: "demo", Target: "dw.stg.orders", FileName: "in/orders-1.csv", SizeBytes: 1204, ModifiedAt: "2026-11-20T08:30:00.1234567Z", SHA256: filesHash,
			RowsLoaded: 2300, LoadedAt: "2026-11-21T02:00:05.120Z", RunID: ptr(runID), Pipeline: "orders",
		},
		{
			Project: "demo", Target: "dw.stg.orders", FileName: "in/orders-2.csv", SizeBytes: 90, ModifiedAt: "2026-11-21T08:30:00.0000000Z", SHA256: filesHash,
			LoadedAt: "2026-11-22T09:15:00.000Z", Pipeline: "orders", Accepted: true, AcceptedBy: ptr("etl@ops01"),
		},
	}
}

func listResult() engine.FilesListResult {
	return engine.FilesListResult{
		Project: "demo", Environment: "dev", Pipeline: "orders", Target: "DW.stg.orders", StateSchemaExists: true, ListExists: true, Files: twoLoaded(),
	}
}

func TestFilesPassesItsArgumentsToTheEngine(t *testing.T) {
	var asked []any
	eng := filesEngine{asked: &asked}
	for _, args := range [][]string{
		{"files", "list", "orders"},
		{"files", "list", "orders", "-e", "prod", "--project-dir", "p", "--file", "a.csv", "in/*.csv", "--file=b.csv"},
		{"files", "forget", "orders", "--file", "a.csv", "--dry-run"},
		{"files", "accept", "orders", "--environment", "prod", "--file", "a.csv", "b.csv"},
	} {
		if r := runWith(eng, args...); r.code != 0 || r.stderr != "" {
			t.Errorf("%v: exit %d, stderr %q", args, r.code, r.stderr)
		}
	}
	want := []any{
		engine.FilesListRequest{ProjectDir: ".", Pipeline: "orders", Files: []string{}},
		engine.FilesListRequest{ProjectDir: "p", Environment: "prod", Pipeline: "orders", Files: []string{"a.csv", "in/*.csv", "b.csv"}},
		engine.FilesChangeRequest{ProjectDir: ".", Pipeline: "orders", Files: []string{"a.csv"}, DryRun: true},
		engine.FilesChangeRequest{ProjectDir: ".", Environment: "prod", Pipeline: "orders", Files: []string{"a.csv", "b.csv"}},
	}
	if !reflect.DeepEqual(asked, want) {
		t.Errorf("the engine was asked\n  %+v\nwant\n  %+v", asked, want)
	}
}

func TestFilesUsageErrorsExitTwoAndAskTheEngineNothing(t *testing.T) {
	for _, c := range []struct{ args, says string }{
		{"files", "list, forget or accept"},
		{"files drop orders", `found "drop"`},
		{"files list", "needs a pipeline"},
		{"files forget --file a.csv orders", "needs a pipeline right after it"},
		{"files forget orders", "needs --file"},
		{"files accept orders --dry-run", "needs --file"},
		{"files accept orders --file", "--file needs at least one value"},
		{"files list orders returns", "takes no argument"},
		{"files list orders --dry-run", `no flag "--dry-run"`},
		{"files forget orders --file a.csv --format json", `no flag "--format"`},
		{"files list orders --format yaml", "--format is text or json"},
	} {
		var asked []any
		r := runWith(filesEngine{asked: &asked}, strings.Fields(c.args)...)
		if r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, c.says) || len(asked) != 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, asked %v; want a usage error that says %q", c.args, r.code, r.stdout, r.stderr, asked, c.says)
		}
	}
}

func TestFilesListTextShowsEachFileAndWhatRecordedIt(t *testing.T) {
	r := runWith(filesEngine{list: listResult()}, "files", "list", "orders")
	want := "scoot files list   project demo   environment dev   pipeline orders\n" +
		"Target DW.stg.orders: 2 loaded files, 1 accepted\n\n" +
		"FILE             ROWS   BYTES  MODIFIED (UTC)       LOADED (UTC)         BY\n" +
		"in/orders-1.csv  2,300  1,204  2026-11-20 08:30:00  2026-11-21 02:00:05  run " + runID + "\n" +
		"in/orders-2.csv  0      90     2026-11-21 08:30:00  2026-11-22 09:15:00  accepted by etl@ops01\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("exit %d, stdout:\n%s\nwant:\n%s", r.code, r.stdout, want)
	}

	for says, change := range map[string]func(*engine.FilesListResult){
		"The state schema _scoot does not exist": func(l *engine.FilesListResult) { l.StateSchemaExists, l.ListExists = false, false },
		"The target has no list of loaded files": func(l *engine.FilesListResult) { l.ListExists = false },
		"No loaded file has that name":           func(*engine.FilesListResult) {},
		"cannot be read":                         func(l *engine.FilesListResult) { l.Damaged = ptr("its document has no kind") },
	} {
		list := listResult()
		list.Files = []engine.LoadedFile{}
		change(&list)
		if r := runWith(filesEngine{list: list}, "files", "list", "orders", "--file", "x.csv"); r.code != 0 || !strings.Contains(r.stdout, says) {
			t.Errorf("exit %d, and the list does not say %q:\n%s", r.code, says, r.stdout)
		}
	}
}

func TestFilesListJSONIsTheResultMarshalled(t *testing.T) {
	r := runWith(filesEngine{list: listResult()}, "files", "list", "orders", "--format", "json")
	var got engine.FilesListResult
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
		t.Fatalf("%v in %s", err, r.stdout)
	}
	if !reflect.DeepEqual(got, listResult()) || r.code != 0 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q, document %s", r.code, r.stderr, r.stdout)
	}
	// The fields of a file are the columns of the table, and one that is
	// empty there is null.
	if !strings.Contains(r.stdout, `"etag":null`) || !strings.Contains(r.stdout, `"run_id":null,"pipeline":"orders","accepted":true,"accepted_by":"etl@ops01"`) {
		t.Errorf("the document is %s", r.stdout)
	}
}

func TestFilesForgetPrintsEachFileAndWhatTheNextRunDoes(t *testing.T) {
	forgot := engine.FilesForgetResult{Target: "DW.stg.orders", Strategy: "append", Files: twoLoaded()}
	r := runWith(filesEngine{forgot: forgot}, "files", "forget", "orders", "--file", "in/*.csv")
	want := "forgot in/orders-1.csv (2,300 rows, run " + runID + ")\n" +
		"forgot in/orders-2.csv (0 rows, accepted by etl@ops01)\n" +
		"2 loaded files of DW.stg.orders forgotten: the next run takes what matches of them as new.\n" +
		"The 2,300 rows they gave stay in the target, and an append pipeline loads the files beside them.\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("exit %d, stdout:\n%s\nwant:\n%s", r.code, r.stdout, want)
	}
	forgot.DryRun, forgot.Strategy = true, "full"
	r = runWith(filesEngine{forgot: forgot}, "files", "forget", "orders", "--file", "in/*.csv", "--dry-run")
	if !strings.HasPrefix(r.stdout, "would forget in/orders-1.csv") || !strings.HasSuffix(r.stdout, "A dry run: nothing was written.\n") || strings.Contains(r.stdout, "append") {
		t.Errorf("the dry run of a full pipeline prints:\n%s", r.stdout)
	}
}

func TestFilesAcceptPrintsEachFileAndThoseLoadedAlready(t *testing.T) {
	accepted := engine.FilesAcceptResult{
		Target: "DW.stg.orders", Strategy: "append", AlreadyLoaded: []string{"in/orders-1.csv"},
		Files: []engine.AcceptedFile{{FileName: "in/orders-2.csv", SizeBytes: 90, SHA256: filesHash}, {FileName: "in/orders-3.csv", SizeBytes: 1, SHA256: filesHash, Changed: true}},
	}
	r := runWith(filesEngine{accepted: accepted}, "files", "accept", "orders", "--file", "in/*.csv")
	want := "accepted in/orders-2.csv (90 bytes)\n" +
		"accepted in/orders-3.csv (1 byte, in place of the bytes that were recorded)\n" +
		"in/orders-1.csv is loaded already, with the bytes it has now: nothing to record\n" +
		"2 files recorded as loaded into DW.stg.orders, and no row of any was loaded.\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("exit %d, stdout:\n%s\nwant:\n%s", r.code, r.stdout, want)
	}
	accepted.DryRun, accepted.Strategy = true, "full"
	r = runWith(filesEngine{accepted: accepted}, "files", "accept", "orders", "--file", "in/*.csv", "--dry-run")
	for _, says := range []string{"would accept in/orders-2.csv", "2 files would be recorded", "the next one reads these too", "A dry run: nothing was written.\n"} {
		if !strings.Contains(r.stdout, says) {
			t.Errorf("the dry run of a full pipeline does not say %q:\n%s", says, r.stdout)
		}
	}
}

func TestFilesThatAreRefusedExitTwoWithEmptyStdout(t *testing.T) {
	eng := filesEngine{err: engine.Errorf(engine.CodeFilesRefused, "nothing was accepted: in/x.csv picks none")}
	for _, sub := range []string{"list", "forget", "accept"} {
		r := runWith(eng, "files", sub, "orders", "--file", "in/x.csv")
		if r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, "files_refused: nothing was accepted: in/x.csv picks none") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", sub, r.code, r.stdout, r.stderr)
		}
	}
}
