package cli_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// recentRuns is a status with a run of every outcome in its list.
func recentRuns() engine.StatusResult {
	return engine.StatusResult{
		Project: "sales", Environment: "prod", StateSchemaExists: true, Pipelines: []engine.PipelineStatus{},
		Runs: []engine.ListedRun{
			{RunID: "0190a2b4-0000-7000-8000-000000000004", Outcome: engine.OutcomeRunning, RunKey: ptr("scheduled__2024-03-05T09:00:00+00:00"), StartedAt: "2024-03-05T09:15:00.000Z"},
			{RunID: "0190a2b4-0000-7000-8000-000000000003", Outcome: engine.OutcomeFailed, RunKey: ptr("2024-03-05"), StartedAt: "2024-03-05T02:00:00.500Z", DurationMS: ptr(int64(3_726_500))},
			{RunID: "0190a2b4-0000-7000-8000-000000000002", Outcome: engine.OutcomeInterrupted, StartedAt: "2024-03-04T02:00:00.000Z"},
			{RunID: "0190a2b4-0000-7000-8000-000000000001", Outcome: engine.OutcomeSucceeded, RunKey: ptr("a key\nof two lines"), StartedAt: "2024-03-03T02:00:00.000Z", DurationMS: ptr(int64(83_400))},
		},
	}
}

func TestStatusRunsTextShowsOneRowPerRun(t *testing.T) {
	var req engine.StatusRequest
	r := statusCommand(statusEngine{result: recentRuns(), request: &req}, nil, "--runs")
	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 0 whatever the outcomes and no stderr", r.code, r.stderr)
	}
	if want := (engine.StatusRequest{ProjectDir: ".", Select: []string{}, Exclude: []string{}, Runs: true}); !reflect.DeepEqual(req, want) {
		t.Errorf("request %+v, want %+v", req, want)
	}
	goldenText(t, "status_runs.txt", r.stdout)
}

func TestStatusRunsTextSaysThatThereAreNoRunsOrNoStateSchema(t *testing.T) {
	none := recentRuns()
	none.Runs = []engine.ListedRun{}
	r := statusCommand(statusEngine{result: none}, nil, "--runs")
	if r.code != 0 || r.stderr != "" {
		t.Errorf("no runs: exit %d, stderr %q", r.code, r.stderr)
	}
	goldenText(t, "status_runs_none.txt", r.stdout)

	none.StateSchemaExists = false
	r = statusCommand(statusEngine{result: none}, nil, "--runs")
	if r.code != 0 || r.stderr != "" {
		t.Errorf("no state schema: exit %d, stderr %q", r.code, r.stderr)
	}
	goldenText(t, "status_runs_no_state_schema.txt", r.stdout)
}

func TestStatusRunsJSONIsTheStatusDocumentWithTheListOfRuns(t *testing.T) {
	r := statusCommand(statusEngine{result: recentRuns()}, nil, "--runs", "--format", "json")
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	var doc struct {
		Pipelines []any
		Runs      []map[string]any
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Pipelines == nil || len(doc.Runs) != 4 {
		t.Fatalf("want an empty list of pipelines and 4 runs: %s", r.stdout)
	}
	want := map[string]any{
		"run_id": "0190a2b4-0000-7000-8000-000000000003", "outcome": "failed", "run_key": "2024-03-05",
		"started_at": "2024-03-05T02:00:00.500Z", "duration_ms": 3_726_500.0,
	}
	if !reflect.DeepEqual(doc.Runs[1], want) {
		t.Errorf("a run is %v, want %v", doc.Runs[1], want)
	}
}

func TestStatusLimitIsPassedToTheEngine(t *testing.T) {
	for _, args := range [][]string{{"--runs", "--limit", "50"}, {"--limit=50", "--runs"}} {
		var req engine.StatusRequest
		if r := statusCommand(statusEngine{result: recentRuns(), request: &req}, nil, args...); r.code != 0 {
			t.Fatalf("%v: exit %d: %s", args, r.code, r.stderr)
		}
		if !req.Runs || req.Limit != 50 {
			t.Errorf("%v: request %+v, want the runs up to 50", args, req)
		}
	}
}

func TestStatusRefusesWhatDoesNotGoWithItsListOfRuns(t *testing.T) {
	for _, c := range []struct {
		args []string
		// says is what the message must name.
		says string
	}{
		{[]string{"--runs", "--select", "a"}, "--select"},
		{[]string{"--exclude", "a", "--runs"}, "--exclude"},
		{[]string{"--runs", "--run", "0190a2b4-0000-7000-8000-000000000001"}, "--run"},
		{[]string{"--runs", "--limit", "0"}, `"0"`},
		{[]string{"--runs", "--limit", "-5"}, `"-5"`},
		{[]string{"--runs", "--limit=ten"}, `"ten"`},
		{[]string{"--runs", "--limit", "2.5"}, `"2.5"`},
		{[]string{"--runs", "--limit", "99999999999999999999"}, `"99999999999999999999"`},
		{[]string{"--runs", "--limit"}, "--limit"},
		{[]string{"--limit", "5"}, "--runs"},
		{[]string{"--limit", "5", "--run", "0190a2b4-0000-7000-8000-000000000001"}, "--runs"},
		{[]string{"--runs=5"}, "--runs"},
	} {
		var req engine.StatusRequest
		r := statusCommand(statusEngine{result: recentRuns(), request: &req}, nil, slices.Concat([]string{"--format", "json"}, c.args)...)
		if r.code != 2 || r.stdout != "" || !reflect.DeepEqual(req, engine.StatusRequest{}) {
			t.Errorf("%v: exit %d, stdout %q, request %+v; want exit 2, nothing on stdout and no request", c.args, r.code, r.stdout, req)
		}
		if !strings.Contains(r.stderr, c.says) || !strings.Contains(r.stderr, "scoot --help") {
			t.Errorf("%v: stderr %q does not name %s as a usage error does", c.args, r.stderr, c.says)
		}
	}
}
