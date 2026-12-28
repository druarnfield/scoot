package cli_test

// scoot preview of a CSV file at the command line (file sources spec #394,
// section 22; #403). The text is no contract; these tests hold what it says.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

func place(n int64) *int64 { return &n }

func csvPreview() engine.PreviewResult {
	return engine.PreviewResult{
		Pipeline: "orders", Source: "share", Format: "csv", Matched: 2, File: "in/north/orders-2026-11.csv",
		Columns: []engine.PreviewColumn{
			{Column: "order_no", Declared: text("nvarchar(20)"), InFile: text("Order\nNo"), Position: place(1), LandsAs: text("nvarchar(20)")},
			{Column: "net", Declared: text("decimal(9,2)"), InFile: text("Net"), Position: place(3), LandsAs: text("decimal(9,2)")},
			{Column: "day", Declared: text("date"), Optional: true, LandsAs: text("date"), Note: "not in the file: NULL"},
			{Column: "region", From: text("name_part"), LandsAs: text("nvarchar(450)"), Value: text("north")},
			{Column: "month", From: text("name_part"), Declared: text("date"), LandsAs: text("date"), Note: `"2026-13" is no date`},
			{Column: "source_file", From: text("file_name"), LandsAs: text("nvarchar(450)"), Value: text("in/north/orders-2026-11.csv")},
			{Column: "source_row", From: text("row_number"), LandsAs: text("int")},
		},
		NotLoaded: []engine.PreviewFileColumn{{Name: "Internal Note", Position: 2}, {Position: 4}},
		Records: &engine.PreviewRecords{Count: 1204, Shown: []engine.PreviewRecord{
			{Number: 1, Values: []engine.PreviewValue{
				{Column: "order_no", InFile: text(" A-1"), Became: text(" A-1")},
				{Column: "net", InFile: text("1.005"), Became: text("1.01"), Rounded: true},
				{Column: "day", InFile: text("2026-11-03 14:05"), Became: text("2026-11-03"), TimeDropped: true},
			}},
			{Number: 2, Values: []engine.PreviewValue{
				{Column: "order_no", InFile: text(""), Became: text("")},
				{Column: "net", InFile: text("1,204"), Misfit: `"1,204" is not a number; declare thousands_mark: ","`},
				{Column: "day"},
			}},
		}},
		Problems: []string{"1 value of the data file in/north/orders-2026-11.csv does not fit"},
	}
}

func TestPreviewShowsEachRecordBesideWhatItBecame(t *testing.T) {
	var req engine.PreviewRequest
	r := runWith(previewEngine{result: csvPreview(), request: &req}, "preview", "orders", "--records", "2")
	if want := (engine.PreviewRequest{ProjectDir: ".", Pipeline: "orders", MaxRecords: 2}); req != want {
		t.Errorf("the engine was asked for %+v, want %+v", req, want)
	}
	want := `Preview of orders: the csv file in/north/orders-2026-11.csv on the source share, one of 2 data files that match.

  COLUMN       IN THE FILE      POSITION  DECLARED        LANDS AS
  order_no     "Order\nNo"      1         nvarchar(20)    nvarchar(20)
  net          Net              3         decimal(9,2)    decimal(9,2)
  day          -                -         date, optional  date           not in the file: NULL
  region       (from the file)  -         -               nvarchar(450)  its name gives north
  month        (from the file)  -         date            date           its name: "2026-13" is no date
  source_file  (from the file)  -         -               nvarchar(450)  its name: in/north/orders-2026-11.csv
  source_row   (from the file)  -         -               int            the record's number

Not loaded, as the pipeline's columns leave them out: Internal Note (the 2nd), a column with no name (the 4th).

The first 2 of its 1,204 records, each value as the file has it and as it becomes:

  record 1
    order_no  " A-1"              " A-1"
    net       "1.005"             1.01        rounded
    day       "2026-11-03 14:05"  2026-11-03  its time was dropped

  record 2
    order_no  ""       ""
    net       "1,204"  does not fit  "1,204" is not a number; declare thousands_mark: ","
    day       -        NULL

--records N shows the first N records, and --all-records every one.

Only this file was read. --file names another.

A run would fail:
  1 value of the data file in/north/orders-2026-11.csv does not fit
`
	if got := withoutTrailingSpace(r.stdout); r.code != cli.ExitProblem || got != want || r.stderr != "" {
		t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", r.code, r.stderr, got, want)
	}
}

func withoutTrailingSpace(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

func TestPreviewCountsTheRecordsItShows(t *testing.T) {
	for want, change := range map[string]func(*engine.PreviewResult){
		"\nIts 2 records, each value as the file has it and as it becomes:\n": func(r *engine.PreviewResult) { r.Records.Count = 2 },
		"\nIts 1 record, each value as the file has it and as it becomes:\n": func(r *engine.PreviewResult) {
			r.Records.Count, r.Records.Shown = 1, r.Records.Shown[:1]
		},
		"\nIt holds no record.\n": func(r *engine.PreviewResult) { r.Records = &engine.PreviewRecords{} },
	} {
		result := csvPreview()
		change(&result)
		if r := runWith(previewEngine{result: result}, "preview", "orders"); !strings.Contains(r.stdout, want) {
			t.Errorf("the preview says\n%s\nwant it to hold %s", r.stdout, want)
		}
	}
}

// A long value is cut in the text, and whole in the document.
func TestPreviewCutsALongValueInItsText(t *testing.T) {
	result, long := csvPreview(), strings.Repeat("é", 100)
	result.Records.Shown[0].Values[0] = engine.PreviewValue{Column: "order_no", InFile: &long, Became: &long}
	cut := strings.Repeat("é", 60) + "..."
	if r := runWith(previewEngine{result: result}, "preview", "orders"); !strings.Contains(r.stdout, `"`+cut+`"  `+cut) || strings.Contains(r.stdout, long) {
		t.Errorf("the text is\n%s", r.stdout)
	}
	if r := runWith(previewEngine{result: result}, "preview", "orders", "--format", "json"); !strings.Contains(r.stdout, `{"column":"order_no","in_file":"`+long+`","became":"`+long+`","rounded":false,"time_dropped":false,"misfit":""}`) {
		t.Errorf("the document is\n%s", r.stdout)
	}
}

func TestPreviewTakesACountOfRecords(t *testing.T) {
	for _, count := range []string{"0", "-1", "many", "1.5"} {
		if r := runWith(previewEngine{}, "preview", "orders", "--records", count); r.code != cli.ExitFailed || !strings.Contains(r.stderr, "--records is a number of records or of rows of data, 1 or more") {
			t.Errorf("--records %s: exit %d, %s", count, r.code, r.stderr)
		}
	}
}

func TestPlanNamesPreviewForWhatItCannotShow(t *testing.T) {
	result := engine.PlanResult{Pipelines: []engine.PipelinePlan{{Pipeline: "orders", Source: "share", Outcome: engine.PlanWouldRun, Files: &engine.PlanFiles{FileSet: []engine.PlanFile{}}}}}
	if r := runWith(planEngine{result: result}, "plan"); !strings.Contains(r.stdout, "it cannot show a header that lacks a column or a value that does not fit: scoot preview PIPELINE does.\n") {
		t.Errorf("the plan says\n%s", r.stdout)
	}
}
