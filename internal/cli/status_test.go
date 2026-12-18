package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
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
	h := history()
	h.Run = &engine.StatusRun{
		RunID: "0190a2b4-0000-7000-8000-000000000002", Outcome: engine.OutcomeFailed, RunKey: ptr("2024-03-05"),
		Select: []string{"tag:sales", "ref_regions"}, Exclude: []string{"fact_returns"},
		StartedAt: "2024-03-05T02:00:00.500Z", FinishedAt: ptr("2024-03-05T03:02:07.000Z"),
	}
	h.Pipelines = []engine.PipelineStatus{h.Pipelines[0], h.Pipelines[1], h.Pipelines[5]}
	for i := range h.Pipelines {
		h.Pipelines[i].LastSuccessAt = nil
	}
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
		"rows_inserted", "rows_deleted", "groups_replaced", "error", "last_success_at"} {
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
