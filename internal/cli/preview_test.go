package cli_test

import (
	"context"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

// Every fake engine of these tests previews nothing unless it says so.
func (f fakeEngine) Preview(context.Context, engine.PreviewRequest) (engine.PreviewResult, error) {
	return engine.PreviewResult{}, nil
}

type previewEngine struct {
	fakeEngine
	result  engine.PreviewResult
	err     error
	request *engine.PreviewRequest
}

func (p previewEngine) Preview(_ context.Context, req engine.PreviewRequest) (engine.PreviewResult, error) {
	if p.request != nil {
		*p.request = req
	}
	return p.result, p.err
}

func text(s string) *string { return &s }

var ordersPreview = engine.PreviewResult{
	Pipeline: "orders", Source: "share", Format: "parquet", Matched: 3, File: "in/orders-03.parquet", Sheets: []engine.PreviewSheet{},
	Columns: []engine.PreviewColumn{
		{Column: "id", InFile: text("ID"), FileType: text("INT64"), LandsAs: text("bigint")},
		{Column: "net", Declared: text("decimal(9,2)"), InFile: text("net"), FileType: text("DOUBLE"), LandsAs: text("decimal(9,2)"), Note: "converted from the file's type"},
		{Column: "note", Declared: text("nvarchar(10)"), Optional: true, LandsAs: text("nvarchar(10)"), Note: "not in the file: NULL"},
		{Column: "region", Optional: true, InFile: text("region"), FileType: text("STRING"), LandsAs: text("nvarchar(4000)"), Note: "no length in the file: declare a type to give it its own"},
	},
	NotLoaded: []engine.PreviewFileColumn{{Name: "internal", Type: "INT32"}},
	Problems:  []string{},
}

func TestPreviewShowsAFilesColumnsAgainstTheDeclaration(t *testing.T) {
	var req engine.PreviewRequest
	r := runWith(previewEngine{result: ordersPreview, request: &req}, "preview", "orders", "--project-dir", "proj", "--file", "in/orders-03.parquet")
	if want := (engine.PreviewRequest{ProjectDir: "proj", Pipeline: "orders", File: "in/orders-03.parquet", MaxRecords: 50}); req != want {
		t.Errorf("the engine was asked for %+v, want %+v", req, want)
	}
	want := `Preview of orders: the parquet file in/orders-03.parquet on the source share, one of 3 data files that match.

  COLUMN  IN THE FILE  FILE TYPE  DECLARED                LANDS AS        
  id      ID           INT64      -                       bigint          
  net     net          DOUBLE     decimal(9,2)            decimal(9,2)    converted from the file's type
  note    -            -          nvarchar(10), optional  nvarchar(10)    not in the file: NULL
  region  region       STRING     optional                nvarchar(4000)  no length in the file: declare a type to give it its own

Not loaded, as the pipeline's columns leave it out: internal (INT32).

Only this file was read. --all-files compares the columns of every matching file.
`
	if r.code != cli.ExitOK || r.stdout != want || r.stderr != "" {
		t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", r.code, r.stderr, r.stdout, want)
	}
}

func TestPreviewOfAllFilesSaysWhereTheyDiffer(t *testing.T) {
	result := ordersPreview
	result.Compared = &engine.PreviewCompared{Files: 3, Bytes: 4096}
	var req engine.PreviewRequest
	r := runWith(previewEngine{result: result, request: &req}, "preview", "orders", "--all-files")
	if !req.AllFiles || req.ProjectDir != "." {
		t.Errorf("the engine was asked for %+v, want all files of the working directory's project", req)
	}
	if want := "\nThe footers of 3 matching files (4,096 bytes) were compared: they agree on every column the pipeline loads.\n"; r.code != cli.ExitOK || !strings.HasSuffix(r.stdout, want) {
		t.Errorf("exit %d, stdout:\n%s\nwant it to end:%s", r.code, r.stdout, want)
	}

	// Files that differ, and what a run would fail on, are a problem
	// reported: exit 1.
	result.Compared.Differ = &engine.PreviewDifference{Column: "net", One: "in/orders-01.parquet", OneType: "DOUBLE", Other: "in/orders-02.parquet", OtherType: text("DECIMAL(12,2)")}
	r = runWith(previewEngine{result: result}, "preview", "orders", "--all-files")
	if want := "were compared, and they differ: the column net is DOUBLE in in/orders-01.parquet and DECIMAL(12,2) in in/orders-02.parquet.\n"; r.code != cli.ExitProblem || !strings.HasSuffix(r.stdout, want) {
		t.Errorf("exit %d, stdout:\n%s\nwant exit 1 and it to end: %s", r.code, r.stdout, want)
	}
	result.Compared.Differ = &engine.PreviewDifference{Column: "extra", One: "in/orders-03.parquet", OneType: "STRING", Other: "in/orders-01.parquet"}
	r = runWith(previewEngine{result: result}, "preview", "orders", "--all-files")
	if want := "they differ: in/orders-03.parquet has the column extra, as STRING, and in/orders-01.parquet lacks it.\n"; r.code != cli.ExitProblem || !strings.HasSuffix(r.stdout, want) {
		t.Errorf("exit %d, stdout:\n%s\nwant exit 1 and it to end: %s", r.code, r.stdout, want)
	}
	result.Compared, result.Problems = nil, []string{"the column tags is LIST, a type with no SQL Server type"}
	r = runWith(previewEngine{result: result}, "preview", "orders")
	if want := "\nA run would fail:\n  the column tags is LIST, a type with no SQL Server type\n"; r.code != cli.ExitProblem || !strings.HasSuffix(r.stdout, want) {
		t.Errorf("exit %d, stdout:\n%s\nwant exit 1 and it to end:%s", r.code, r.stdout, want)
	}
}

func TestPreviewAsJSONIsTheEnginesResult(t *testing.T) {
	r := runWith(previewEngine{result: ordersPreview}, "preview", "orders", "--format", "json")
	want := `{"pipeline":"orders","source":"share","format":"parquet","matched":3,"file":"in/orders-03.parquet","columns":[` +
		`{"column":"id","from":null,"declared":null,"optional":false,"in_file":"ID","position":null,"file_type":"INT64","lands_as":"bigint","value":null,"note":""},`
	if r.code != cli.ExitOK || !strings.HasPrefix(r.stdout, want) || !strings.HasSuffix(r.stdout, `"not_loaded":[{"name":"internal","position":0,"type":"INT32"}],"records":null,"sheets":[],"undeclared":false,"compared":null,"problems":[]}`+"\n") {
		t.Errorf("exit %d, stdout:\n%s", r.code, r.stdout)
	}
}

func TestPreviewNeedsOnePipeline(t *testing.T) {
	for _, args := range [][]string{{"preview"}, {"preview", "--all-files"}, {"preview", "orders", "customers"}, {"preview", "orders", "--environment", "prod"}} {
		if r := runWith(previewEngine{}, args...); r.code != cli.ExitFailed || r.stdout != "" {
			t.Errorf("%v: exit %d, stdout %q; want a usage error", args, r.code, r.stdout)
		}
	}
	// What the engine refuses is said, and nothing is printed.
	r := runWith(previewEngine{err: engine.Errorf(engine.CodePreviewRefused, "the pipeline orders reads no data file: preview shows what a pipeline would read from one")}, "preview", "orders")
	if r.code != cli.ExitFailed || r.stdout != "" || !strings.Contains(r.stderr, "the pipeline orders reads no data file") {
		t.Errorf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

// The plan's header says why each data file was read (file sources spec
// #394, section 17).
func TestThePlanSaysWhyItReadEachDataFile(t *testing.T) {
	for want, fetched := range map[string]engine.PlanFetched{
		"3 data files (4,096 bytes) were read: 2 to compare their columns, 1 to see whether it changed. A plan reads no row": {Files: 3, Bytes: 4096, Compared: 2, Hashed: 1},
		"2 data files (4,096 bytes) were read: 2 to compare their columns. A plan reads no row":                              {Files: 2, Bytes: 4096, Compared: 2},
		"1 data file (4,096 bytes) was read to compare its columns: a plan reads no row":                                     {Files: 1, Bytes: 4096, Compared: 1},
		"1 data file (4,096 bytes) was read to compare its columns and to see whether it changed: a plan reads no row":       {Files: 1, Bytes: 4096, Compared: 1, Hashed: 1},
	} {
		result := engine.PlanResult{Pipelines: []engine.PipelinePlan{{Pipeline: "orders", Source: "share", Outcome: engine.PlanWouldRun, Files: &engine.PlanFiles{Fetched: fetched, FileSet: []engine.PlanFile{}}}}}
		if r := runWith(planEngine{result: result}, "plan"); !strings.Contains(r.stdout, want) {
			t.Errorf("the plan says\n%s\nwant it to hold\n  %s", r.stdout, want)
		}
	}
}
