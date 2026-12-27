package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

type statusEngine struct {
	fakeEngine
	result  engine.StatusResult
	err     error
	request *engine.StatusRequest
}

func (f statusEngine) Status(_ context.Context, req engine.StatusRequest) (engine.StatusResult, error) {
	if f.request != nil {
		*f.request = req
	}
	return f.result, f.err
}

func statusCommand(eng statusEngine, vars map[string]string, args ...string) result {
	var stdout, stderr bytes.Buffer
	app := cli.App{
		Stdout: &stdout, Stderr: &stderr,
		Versions: fixedVersions,
		LookupEnv: func(name string) (string, bool) {
			v, ok := vars[name]
			return v, ok
		},
		Engine: func(engine.Options) engine.Engine { return eng },
	}
	code := app.Run(context.Background(), append([]string{"status"}, args...))
	return result{code, stdout.String(), stderr.String()}
}

// history is a status with a pipeline of every kind of row: failed with a
// SQL Server error, interrupted, running, succeeded, skipped and never run.
func history() engine.StatusResult {
	succeeded, failed, interrupted, running, skipped := engine.OutcomeSucceeded, engine.OutcomeFailed, engine.OutcomeInterrupted, engine.OutcomeRunning, engine.OutcomeSkipped
	return engine.StatusResult{
		Project: "sales", Environment: "prod", StateSchemaExists: true,
		Pipelines: []engine.PipelineStatus{
			{
				Pipeline: "dim_customer", Target: "dw.sales.dim_customer", Outcome: &failed, RunID: ptr("0190a2b4-0000-7000-8000-000000000002"),
				StartedAt: ptr("2024-03-05T02:00:01.250Z"), DurationMS: ptr(int64(83_400)),
				Error:         &engine.PipelineError{Code: engine.FailLoadFailed, Message: "a slice of the load failed: [2628] String or binary data would be truncated.", SQLErrorNumber: ptr(2628)},
				LastSuccessAt: ptr("2024-03-04T02:01:30.000Z"),
			},
			{
				Pipeline: "fact_orders", Target: "dw.sales.fact_orders", Outcome: &succeeded, RunID: ptr("0190a2b4-0000-7000-8000-000000000002"),
				StartedAt: ptr("2024-03-05T02:00:01.000Z"), DurationMS: ptr(int64(3_725_000)),
				RowsExtracted: ptr(int64(1_234_567)), RowsInserted: ptr(int64(1_234_567)), RowsDeleted: ptr(int64(0)),
				LastSuccessAt: ptr("2024-03-05T03:02:06.000Z"),
			},
			{Pipeline: "fact_returns", Target: "dw.sales.fact_returns"},
			{
				Pipeline: "fact_stock", Target: "dw.sales.fact_stock", Outcome: &interrupted, RunID: ptr("0190a2b4-0000-7000-8000-000000000001"),
				StartedAt: ptr("2024-03-04T02:00:00.000Z"),
			},
			{
				Pipeline: "fact_visits", Target: "dw.web.fact_visits", Outcome: &running, RunID: ptr("0190a2b4-0000-7000-8000-000000000003"),
				StartedAt: ptr("2024-03-05T09:15:00.000Z"), LastSuccessAt: ptr("2024-03-04T09:20:00.000Z"),
			},
			{
				Pipeline: "ref_regions", Target: "dw.ref.regions", Outcome: &skipped, RunID: ptr("0190a2b4-0000-7000-8000-000000000002"),
				StartedAt: ptr("2024-03-05T02:00:01.000Z"), DurationMS: ptr(int64(0)), LastSuccessAt: ptr("2024-03-01T02:00:03.000Z"),
			},
		},
	}
}

// oneRun is a status of one run, whose pipeline runs recorded all there is to
// record: failed after two stages, succeeded, interrupted by a dead process
// and skipped. The interrupted one was made by an engine too old to record its
// declaration and its source.
func oneRun() engine.StatusResult {
	h := history()
	h.Run = &engine.StatusRun{
		RunID: "0190a2b4-0000-7000-8000-000000000002", Outcome: engine.OutcomeFailed, RunKey: ptr("2024-03-05"),
		Select: []string{"tag:sales", "ref_regions"}, Exclude: []string{"fact_returns"},
		StartedAt: "2024-03-05T02:00:00.500Z", FinishedAt: ptr("2024-03-05T03:02:07.000Z"),
		EngineVersion: "1.4.0", InvokedBy: "etl@loader-1",
	}
	h.Pipelines = []engine.PipelineStatus{h.Pipelines[0], h.Pipelines[1], h.Pipelines[3], h.Pipelines[5]}
	for i := range h.Pipelines {
		h.Pipelines[i].LastSuccessAt = nil
	}
	h.Pipelines[0].RecordedValues = engine.RecordedValues{
		Strategy: ptr("full"), GroupBy: []string{}, ExtractMS: ptr(int64(80_000)), CheckMS: ptr(int64(12)),
		DeclarationFingerprint: ptr("f7746f1c294c1cbcf0f54a6de854fccde3f184dd69a867180c9c28e6f7b81eca"),
		Source:                 ptr("crm"), SourceKind: ptr("oracle"), SourceObject: ptr("CRM.CUSTOMER"), NotRecorded: []string{},
	}
	h.Pipelines[1].RecordedValues = engine.RecordedValues{
		Strategy: ptr("group_replace"), GroupBy: []string{"Order Month", "region"}, Discarded: ptr(false),
		ExtractMS: ptr(int64(3_600_000)), CheckMS: ptr(int64(950)), LoadMS: ptr(int64(122_000)), ApplyMS: ptr(int64(1_500)),
		DefinitionChange:       ptr("added column channel nvarchar(20); added the clustered index on Order Month"),
		DeclarationFingerprint: ptr("c4825d6e3935327574af794ebe8bece8f678bde8f957cd402dd57464307ca0a8"),
		Source:                 ptr("erp"), SourceKind: ptr("sqlserver"), SourceObject: ptr("a query"), TotalRows: ptr(int64(98_765_432)), NotRecorded: []string{},
	}
	h.Pipelines[2].RecordedValues = engine.RecordedValues{
		Strategy: ptr("append"), GroupBy: []string{}, NotRecorded: []string{"declaration_fingerprint", "source", "source_kind", "source_object"},
	}
	h.Pipelines[3].RecordedValues = engine.RecordedValues{
		Strategy: ptr("full"), GroupBy: []string{}, SkipReason: ptr("already succeeded in an earlier run\nunder the run key \"2024-03-05\""),
		DeclarationFingerprint: ptr("15b6b1036cc63842aabe6de056b4807291826f557381ac772ecd98428a52651c"),
		Source:                 ptr("crm"), SourceKind: ptr("oracle"), SourceObject: ptr("REF.REGIONS"), NotRecorded: []string{},
	}
	return h
}

func TestStatusTextShowsOneRowPerPipelineWithTheErrorBeneath(t *testing.T) {
	r := statusCommand(statusEngine{result: history()}, nil)
	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 0 whatever the outcomes and no stderr", r.code, r.stderr)
	}
	goldenText(t, "status_latest.txt", r.stdout)
}

func TestStatusTextWithNoStateSchemaSaysSoInTheHeader(t *testing.T) {
	r := statusCommand(statusEngine{result: engine.StatusResult{
		Project: "sales", Environment: "prod",
		Pipelines: []engine.PipelineStatus{{Pipeline: "dim_customer", Target: "dw.sales.dim_customer"}, {Pipeline: "fact_orders", Target: "dw.sales.fact_orders"}},
	}}, nil)
	if r.code != 0 {
		t.Errorf("exit %d, want 0", r.code)
	}
	goldenText(t, "status_no_state_schema.txt", r.stdout)
}

func TestStatusTextOfOneRunHasTheRunsHeaderAndNoLastSuccess(t *testing.T) {
	h := oneRun()
	var req engine.StatusRequest
	r := statusCommand(statusEngine{result: h, request: &req}, nil, "--run", h.Run.RunID)
	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q", r.code, r.stderr)
	}
	if req.RunID != h.Run.RunID {
		t.Errorf("run_id %q, want %q", req.RunID, h.Run.RunID)
	}
	goldenText(t, "status_run.txt", r.stdout)
}

func TestStatusTextOfARunThatWasAFullRefreshARereadOrASweepSaysSo(t *testing.T) {
	for refresh, change := range map[string]func(*engine.StatusRun){
		"full refresh": func(run *engine.StatusRun) { run.FullRefresh = true },
		"reread":       func(run *engine.StatusRun) { run.Reread = true },
		"sweep":        func(run *engine.StatusRun) { run.Sweep = true },
	} {
		h := oneRun()
		change(h.Run)
		r := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID)
		if want := "\nEngine version 1.4.0   " + refresh + "   invoked by etl@loader-1\n"; !strings.Contains(r.stdout, want) {
			t.Errorf("no line %q in:\n%s", want, r.stdout)
		}
	}
}

// Plain status shows what it always has: what a pipeline run recorded
// besides is in its JSON and under --run.
func TestPlainStatusTextShowsNoneOfTheOtherRecordedValues(t *testing.T) {
	h := sweptRun()
	h.Run = nil
	r := statusCommand(statusEngine{result: h}, nil)
	for _, text := range []string{"strategy", "stages", "discarded", "definition change", "skip reason", "fingerprint", "source", "total rows", "not recorded", "read", "watermark", "late", "sweep", "no longer has"} {
		if strings.Contains(r.stdout, text) {
			t.Errorf("plain status shows %q:\n%s", text, r.stdout)
		}
	}
}

// A value that does not apply has no line; one an older engine never recorded
// says so.
func TestStatusTextOfOneRunTellsNotRecordedFromDoesNotApply(t *testing.T) {
	h := oneRun()
	// A pipeline run that succeeded says its total rows were not recorded.
	h.Pipelines[1].TotalRows, h.Pipelines[1].NotRecorded = nil, []string{"total_rows"}
	r := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID)
	if n := strings.Count(r.stdout, "\n    total rows: "); n != 1 || !strings.Contains(r.stdout, "\n    total rows: not recorded\n") {
		t.Errorf("%d lines of total rows, want one, not recorded:\n%s", n, r.stdout)
	}
	h.Pipelines = h.Pipelines[2:3]
	r = statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID)
	for _, line := range []string{"\n    source: not recorded\n", "\n    fingerprint of the declaration: not recorded\n"} {
		if !strings.Contains(r.stdout, line) {
			t.Errorf("no line %q in:\n%s", line, r.stdout)
		}
	}
	h.Pipelines[0].NotRecorded = []string{}
	r = statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID)
	if strings.Contains(r.stdout, "not recorded") || strings.Contains(r.stdout, "source") {
		t.Errorf("a value that does not apply is shown:\n%s", r.stdout)
	}
}

// What a merge read is where it started, the watermark it recorded and why,
// whatever the reason says.
func TestStatusTextShowsWhereTheReadOfAMergeStartedAndEndedAndWhy(t *testing.T) {
	h := oneRun()
	p := &h.Pipelines[1]
	shows := func(from, to, reason *string, notRecorded []string, want string) {
		t.Helper()
		p.ReadFrom, p.ReadTo, p.ReadReason, p.NotRecorded = from, to, (*engine.ReadReason)(reason), notRecorded
		r := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID)
		if want = "\n" + want + "    total rows: "; !strings.Contains(r.stdout, want) {
			t.Errorf("no lines %q in:\n%s", want, r.stdout)
		}
	}
	shows(ptr("1041"), ptr("1090"), ptr("record"), nil,
		"    rows discarded: no\n    read from: 1041\n    reason for the read: record\n    watermark recorded: 1090\n")
	shows(nil, ptr("1090"), ptr("a_reason_of_a_later_engine"), nil,
		"    read from: every row\n    reason for the read: a_reason_of_a_later_engine\n    watermark recorded: 1090\n")
	shows(nil, nil, ptr("no_watermark"), nil, "    read from: every row\n    reason for the read: no_watermark\n")
	shows(nil, nil, nil, []string{"read_reason"}, "    reason for the read: not recorded\n")
	shows(nil, nil, ptr("record"), []string{"read_from", "read_to"},
		"    read from: not recorded\n    reason for the read: record\n    watermark recorded: not recorded\n")
	shows(nil, nil, nil, nil, "    rows discarded: no\n")
}

// How late the rows of a merge were follows what it read. None is a count of
// zero, and rows that were not counted are not mentioned.
func TestStatusTextShowsHowLateTheRowsOfAMergeWere(t *testing.T) {
	h := oneRun()
	p := &h.Pipelines[1]
	p.ReadReason = (*engine.ReadReason)(ptr("record"))
	for _, c := range []struct {
		from     string
		rows     int64
		furthest *float64
		want     string
	}{
		{"2026-12-20 08:00:00.000000", 1204, ptr(72000.0), "late rows: 1,204, the furthest by 20h0m"},
		{"1041", 2, ptr(72000.5), "late rows: 2, the furthest by 72000.5"},
		{"1041", 0, nil, "late rows: 0"},
		// A rowversion under a sweep has no furthest.
		{"00000000000007D1", 2, nil, "late rows: 2"},
	} {
		p.ReadFrom, p.ReadTo, p.LateRows, p.FurthestLate = &c.from, ptr("1090"), &c.rows, c.furthest
		r := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID)
		if want := "\n    watermark recorded: 1090\n    " + c.want + "\n    total rows: "; !strings.Contains(r.stdout, want) {
			t.Errorf("no lines %q in:\n%s", want, r.stdout)
		}
	}
	p.LateRows = nil
	if r := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID); strings.Contains(r.stdout, "late rows") {
		t.Errorf("late rows that were not counted are shown:\n%s", r.stdout)
	}
}

// sweptRun is oneRun as a sweep: its pipeline run that succeeded is a merge
// that was compared, and the others have nothing of a sweep.
func sweptRun() engine.StatusResult {
	h := oneRun()
	h.Run.Sweep = true
	p := &h.Pipelines[1]
	p.Strategy, p.GroupBy, p.SourceObject, p.DefinitionChange = ptr("merge"), []string{}, ptr("dbo.orders"), nil
	p.ReadFrom, p.ReadTo, p.ReadReason = ptr("2024-03-03 02:00:00.000000"), ptr("2024-03-05 01:58:12.500000"), (*engine.ReadReason)(ptr("record"))
	p.LateRows, p.FurthestLate = ptr(int64(2)), ptr(72000.0)
	p.Sweep = &engine.RunSweep{Compared: 150_000, Missing: 1, Different: 1, NotAtSource: 2, Ranges: 1, MS: 476}
	return h
}

// A run that was a sweep says so, and beneath each pipeline run that was
// compared is what its sweep compared and found, as the closing line of its
// log said it, and the rows the source no longer has. The others have no
// such line.
func TestStatusTextOfASweepShowsWhatItComparedAndFound(t *testing.T) {
	h := sweptRun()
	r := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID)
	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q", r.code, r.stderr)
	}
	goldenText(t, "status_run_sweep.txt", r.stdout)
}

func TestStatusTextSaysWhatASweepFoundAsTheLogDoes(t *testing.T) {
	h := sweptRun()
	p := &h.Pipelines[1]
	for _, c := range []struct {
		sweep engine.RunSweep
		want  string
	}{
		{engine.RunSweep{Compared: 1, MS: 61_000}, "sweep: compared 1 row in 1 m 01 s: nothing is missing or different\n    rows the source no longer has: 0"},
		{engine.RunSweep{Compared: 2_000_000, Missing: 1_200, Different: 0, NotAtSource: 1, Ranges: 200, MS: 1_500},
			"sweep: compared 2,000,000 rows in 1.5 s: 1,200 missing, 0 different, read again in 200 ranges\n    rows the source no longer has: 1"},
		{engine.RunSweep{Compared: 0}, "sweep: compared 0 rows in 0 ms: nothing is missing or different\n    rows the source no longer has: 0"},
	} {
		p.Sweep = &c.sweep
		r := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID)
		if want := "\n    late rows: 2, the furthest by 20h0m\n    " + c.want + "\n    total rows: "; !strings.Contains(r.stdout, want) {
			t.Errorf("no lines %q in:\n%s", want, r.stdout)
		}
	}
	p.Sweep = nil
	if r := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID); strings.Contains(r.stdout, "sweep:") || strings.Contains(r.stdout, "no longer has") {
		t.Errorf("a sweep that compared nothing is shown:\n%s", r.stdout)
	}
}

// The JSON has whether the run was a sweep, and for each pipeline run what
// was compared and found, or null where no comparison was made, which
// not_recorded does not name.
func TestStatusJSONOfASweepHasTypedFieldsAndNullWhereNoComparisonWasMade(t *testing.T) {
	h := sweptRun()
	r := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID, "--format", "json")
	var doc struct {
		Run struct {
			Sweep *bool `json:"sweep"`
		} `json:"run"`
		Pipelines []struct {
			Sweep       json.RawMessage `json:"sweep"`
			NotRecorded []string        `json:"not_recorded"`
		} `json:"pipelines"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Run.Sweep == nil || !*doc.Run.Sweep {
		t.Errorf("the run's sweep is %v, want true: %s", doc.Run.Sweep, r.stdout)
	}
	if got, want := string(doc.Pipelines[1].Sweep), `{"compared":150000,"missing":1,"different":1,"not_at_source":2,"ranges":1,"ms":476}`; got != want {
		t.Errorf("the sweep of the compared pipeline run is %s, want %s", got, want)
	}
	for _, i := range []int{0, 2, 3} {
		if got := string(doc.Pipelines[i].Sweep); got != "null" || slices.Contains(doc.Pipelines[i].NotRecorded, "sweep") {
			t.Errorf("pipeline run %d: sweep %s, not recorded %v; want null and not named", i, got, doc.Pipelines[i].NotRecorded)
		}
	}
}

func TestStatusPassesItsFlagsToTheEngine(t *testing.T) {
	var req engine.StatusRequest
	r := statusCommand(statusEngine{result: history(), request: &req}, map[string]string{cli.EnvEnvironment: "prod"},
		"--project-dir", "/project", "--select", "tag:sales", "fact_stock", "--exclude", "dim_customer")
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	want := engine.StatusRequest{ProjectDir: "/project", Environment: "prod", Select: []string{"tag:sales", "fact_stock"}, Exclude: []string{"dim_customer"}}
	if !reflect.DeepEqual(req, want) {
		t.Errorf("request %+v, want %+v", req, want)
	}
}

func TestStatusJSONIsTheResultMarshalled(t *testing.T) {
	r := statusCommand(statusEngine{result: history()}, nil, "--format", "json")
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"project", "environment", "state_schema_exists", "run", "pipelines"} {
		if _, ok := doc[key]; !ok {
			t.Errorf("no %s in %s", key, r.stdout)
		}
	}
	first := doc["pipelines"].([]any)[0].(map[string]any)
	for _, key := range []string{"pipeline", "target", "outcome", "run_id", "started_at", "duration_ms", "rows_extracted",
		"rows_inserted", "rows_deleted", "groups_replaced", "error", "last_success_at",
		"strategy", "group_by", "discarded", "extract_ms", "check_ms", "load_ms", "apply_ms", "skip_reason", "definition_change",
		"declaration_fingerprint", "source", "source_kind", "source_object", "total_rows",
		"read_from", "read_to", "read_reason", "late_rows", "furthest_late", "sweep", "not_recorded"} {
		if _, ok := first[key]; !ok {
			t.Errorf("no %s in a pipeline: %v", key, first)
		}
	}
	if code := first["error"].(map[string]any)["code"]; code != "load_failed" {
		t.Errorf("error code %v", code)
	}
}

func TestStatusThatCannotReadTheStateExitsTwoWithEmptyStdout(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		r := statusCommand(statusEngine{err: &engine.Error{Code: engine.CodeUnknownRun, Message: "there is no run x", Problems: []engine.Problem{}}}, nil,
			"--run", "x", "--format", format)
		if r.code != 2 || r.stdout != "" {
			t.Errorf("%s: exit %d, stdout %q; want exit 2 and nothing on stdout", format, r.code, r.stdout)
		}
	}
	if r := statusCommand(statusEngine{result: history()}, nil, "--format", "yaml"); r.code != 2 {
		t.Errorf("--format yaml: exit %d, want a usage error", r.code)
	}
	if r := statusCommand(statusEngine{result: history()}, nil, "--run", ""); r.code != 2 {
		t.Errorf("--run with an empty id: exit %d, want a usage error", r.code)
	}
}
