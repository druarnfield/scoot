package cli_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// oneHistory is a status with the history of a pipeline that has failed
// twice since its last success, the second time after a dead run. The oldest
// pipeline run is of an engine too old to record its declaration, and loaded
// another target.
func oneHistory() engine.StatusResult {
	const changed, before = "c4825d6e3935327574af794ebe8bece8f678bde8f957cd402dd57464307ca0a8", "15b6b1036cc63842aabe6de056b4807291826f557381ac772ecd98428a52651c"
	of := func(run, at, target string, outcome engine.Outcome, fingerprint *string) engine.PipelineStatus {
		p := engine.PipelineStatus{Pipeline: "fact_orders", Target: target, Outcome: &outcome, RunID: ptr("0190a2b4-0000-7000-8000-00000000000" + run), StartedAt: ptr(at)}
		p.RecordedValues = engine.RecordedValues{Strategy: ptr("append"), GroupBy: []string{}, NotRecorded: []string{"declaration_fingerprint", "source", "source_kind", "source_object"}}
		if fingerprint != nil {
			p.DeclarationFingerprint, p.NotRecorded = fingerprint, []string{}
			p.Source, p.SourceKind, p.SourceObject = ptr("erp"), ptr("oracle"), ptr("ERP.ORDERS")
		}
		return p
	}
	refused := &engine.PipelineError{Code: engine.FailExtractFailed, Message: "the source refused the query:\nORA-00904: \"CHANNEL_CD\": invalid identifier"}
	latest := of("5", "2024-03-06T02:00:01.000Z", "dw.sales.fact_orders", engine.OutcomeFailed, ptr(changed))
	latest.DurationMS, latest.Error = ptr(int64(4_900)), refused
	dead := of("4", "2024-03-05T14:00:01.000Z", "dw.sales.fact_orders", engine.OutcomeInterrupted, ptr(changed))
	first := of("3", "2024-03-05T02:00:01.000Z", "dw.sales.fact_orders", engine.OutcomeFailed, ptr(changed))
	first.DurationMS, first.Error = ptr(int64(5_500)), refused
	success := of("2", "2024-03-04T02:00:01.000Z", "dw.sales.fact_orders", engine.OutcomeSucceeded, ptr(before))
	success.DurationMS, success.RowsInserted, success.Discarded = ptr(int64(198_000)), ptr(int64(32_181)), ptr(false)
	success.ExtractMS, success.CheckMS, success.LoadMS, success.ApplyMS = ptr(int64(180_000)), ptr(int64(12)), ptr(int64(17_000)), ptr(int64(900))
	old := of("1", "2024-03-03T02:00:01.000Z", "dw.sales.orders", engine.OutcomeSucceeded, nil)
	old.DurationMS, old.RowsInserted, old.Discarded = ptr(int64(188_000)), ptr(int64(31_923)), ptr(false)
	return engine.StatusResult{
		Project: "sales", Environment: "prod", StateSchemaExists: true, Pipelines: []engine.PipelineStatus{}, Runs: []engine.ListedRun{},
		History: &engine.PipelineHistory{
			Pipeline: "fact_orders", Target: "dw.sales.fact_orders", InProject: true,
			Failure: &engine.FailingSince{
				LastSuccess:        &engine.PipelineRunRef{RunID: *success.RunID, StartedAt: *success.StartedAt},
				FirstFailure:       engine.PipelineRunRef{RunID: *first.RunID, StartedAt: *first.StartedAt},
				DeclarationChanged: ptr(true), NotRecorded: []string{},
			},
			DefinitionHistory: definitionEntries(),
			LoadState:         recordedLoad(),
			PipelineRuns:      []engine.PipelineStatus{latest, dead, first, success, old},
		},
	}
}

// recordedLoad is the load state of a merge with a watermark.
func recordedLoad() *engine.LoadState {
	return &engine.LoadState{Key: []string{"order_id", "line_no"}, Watermark: &engine.RecordedWatermark{
		Column: "changed_at", Value: ptr("2024-03-03 23:58:12.500000"),
		RunID: "0190a2b4-0000-7000-8000-000000000002", WrittenAt: "2024-03-04T02:03:19.000Z"}}
}

func TestStatusHistoryTextShowsEachStateOfTheLoadRecord(t *testing.T) {
	for _, c := range []struct {
		golden string
		change func(*engine.LoadState)
	}{
		{"status_history_load_no_watermark.txt", func(s *engine.LoadState) { s.Watermark = nil }},
		{"status_history_load_no_value.txt", func(s *engine.LoadState) { s.Watermark.Value = nil }},
		{"status_history_load_damaged.txt", func(s *engine.LoadState) {
			s.Watermark, s.Damaged = nil, ptr("its watermark cannot be read: it is in format 9")
		}},
		{"status_history_load_damaged_no_key.txt", func(s *engine.LoadState) {
			s.Key, s.Watermark, s.Damaged = []string{}, nil, ptr(`it has a record of the kind "another", which this engine does not know`)
		}},
		{"status_history_load_being_written.txt", func(s *engine.LoadState) { *s = engine.LoadState{Key: []string{}, BeingWritten: true} }},
	} {
		h := oneHistory()
		h.History.PipelineRuns, h.History.DefinitionHistory, h.History.Failure = h.History.PipelineRuns[:1], []engine.DefinitionEntry{}, nil
		c.change(h.History.LoadState)
		r := statusCommand(statusEngine{result: h}, nil, "--history", "fact_orders")
		if r.code != 0 || r.stderr != "" {
			t.Errorf("%s: exit %d, stderr %q", c.golden, r.code, r.stderr)
		}
		goldenText(t, c.golden, r.stdout)
	}
}

func TestStatusHistoryJSONHasTheLoadStateAsTypedFields(t *testing.T) {
	r := statusCommand(statusEngine{result: oneHistory()}, nil, "--history", "fact_orders", "--format", "json")
	var doc struct {
		History struct {
			LoadState map[string]any `json:"load_state"`
		}
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"key": []any{"order_id", "line_no"}, "damaged": nil, "being_written": false,
		"watermark": map[string]any{"column": "changed_at", "value": "2024-03-03 23:58:12.500000",
			"run_id": "0190a2b4-0000-7000-8000-000000000002", "written_at": "2024-03-04T02:03:19.000Z"},
	}
	if !reflect.DeepEqual(doc.History.LoadState, want) {
		t.Errorf("the load state is %v, want %v", doc.History.LoadState, want)
	}
}

// definitionEntries is a definition history with every kind of change, and an
// entry that cannot be read between two that can.
func definitionEntries() []engine.DefinitionEntry {
	side := func(typ string, nullable bool, sourceType *string) *engine.DefinitionEntrySide {
		return &engine.DefinitionEntrySide{Type: &typ, Nullable: &nullable, SourceType: sourceType}
	}
	index := func(key ...string) *engine.DefinitionEntrySide {
		return &engine.DefinitionEntrySide{ClusteredIndex: key}
	}
	of := func(entry int64, at string, compared bool, index []string, changes ...engine.DefinitionEntryChange) engine.DefinitionEntry {
		e := engine.DefinitionEntry{
			Entry: entry, RunID: fmt.Sprintf("0190a2b4-0000-7000-8000-0000000001%02d", entry), RecordedAt: at, ClusteredIndex: index,
			Columns: []engine.DefinitionEntryColumn{
				{Column: "id", Type: "bigint", SourceType: ptr("NUMBER(10,0)")},
				{Column: "code", Type: "varchar(20) COLLATE Latin1_General_CI_AS", Nullable: true, SourceType: ptr("VARCHAR2(20)")},
				{Column: "margin", Type: "float", Nullable: true},
			},
			Changes: append([]engine.DefinitionEntryChange{}, changes...),
		}
		if compared {
			e.ComparedWith = ptr(entry - 1)
		}
		return e
	}
	unreadable := of(3, "2024-02-03T02:00:09.000Z", false, nil)
	unreadable.Columns, unreadable.Unreadable = []engine.DefinitionEntryColumn{}, ptr("its document has no columns")
	return []engine.DefinitionEntry{
		of(7, "2024-02-07T02:00:09.000Z", true, nil),
		of(6, "2024-02-06T02:00:09.000Z", true, nil,
			engine.DefinitionEntryChange{Change: engine.ChangeSourceTypeChanged, Column: ptr("code"), From: side("nvarchar(20)", true, ptr("VARCHAR2(20)")), To: side("nvarchar(20)", true, ptr("NVARCHAR2(20)"))},
			engine.DefinitionEntryChange{Change: engine.ChangeSourceTypeChanged, Column: ptr("margin"), From: side("float", true, nil), To: side("float", true, ptr("xsd:double"))},
			engine.DefinitionEntryChange{Change: engine.ChangeClusteredIndexChanged, From: index("code", "id")},
		),
		of(5, "2024-02-05T02:00:09.000Z", true, []string{"code", "id"},
			engine.DefinitionEntryChange{Change: engine.ChangeTypeChanged, Column: ptr("id"), From: side("int", false, ptr("NUMBER(9,0)")), To: side("bigint", false, ptr("NUMBER(10,0)"))},
			engine.DefinitionEntryChange{Change: engine.ChangeNullabilityChanged, Column: ptr("code"), From: side("nvarchar(20)", false, ptr("VARCHAR2(20)")), To: side("nvarchar(20)", true, ptr("VARCHAR2(20)"))},
			engine.DefinitionEntryChange{Change: engine.ChangeColumnAdded, Column: ptr("margin"), To: side("float", true, nil)},
			engine.DefinitionEntryChange{Change: engine.ChangeColumnRemoved, Column: ptr("note"), From: side("nvarchar(max)", true, ptr("CLOB"))},
			engine.DefinitionEntryChange{Change: engine.ChangeClusteredIndexChanged, From: index("id"), To: index("code", "id")},
		),
		of(4, "2024-02-04T02:00:09.000Z", false, []string{"id"}),
		unreadable,
		of(2, "2024-02-02T02:00:09.000Z", true, []string{"id"}, engine.DefinitionEntryChange{Change: engine.ChangeClusteredIndexChanged, To: index("id")}),
		of(1, "2024-02-01T02:00:09.000Z", false, nil),
	}
}

func TestStatusHistoryTextShowsWhereItBeganToFailAndEachPipelineRun(t *testing.T) {
	var req engine.StatusRequest
	r := statusCommand(statusEngine{result: oneHistory(), request: &req}, nil, "--history", "fact_orders")
	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 0 whatever the outcomes and no stderr", r.code, r.stderr)
	}
	if want := (engine.StatusRequest{ProjectDir: ".", Select: []string{}, Exclude: []string{}, History: "fact_orders"}); !reflect.DeepEqual(req, want) {
		t.Errorf("request %+v, want %+v", req, want)
	}
	goldenText(t, "status_history.txt", r.stdout)
}

// Each pipeline run has beneath it what status --run shows of it.
func TestStatusHistoryTextShowsTheRecordedValuesAsStatusOfARunDoes(t *testing.T) {
	run := oneRun()
	shown := statusCommand(statusEngine{result: run}, nil, "--run", run.Run.RunID).stdout
	h := oneHistory()
	h.History.PipelineRuns, h.History.Failure, h.History.DefinitionHistory, h.History.LoadState = run.Pipelines, nil, nil, nil
	for i := range run.Pipelines {
		run.Pipelines[i].Target = h.History.Target
	}
	history := statusCommand(statusEngine{result: h}, nil, "--history", "fact_orders").stdout
	beneath := func(text string) []string {
		return slices.DeleteFunc(strings.Split(text, "\n"), func(line string) bool { return !strings.HasPrefix(line, "    ") })
	}
	if got, want := beneath(history), beneath(shown); len(want) < 10 || !slices.Equal(got, want) {
		t.Errorf("beneath its pipeline runs the history has\n%s\nand status --run\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A history shows beneath a pipeline run that was compared what its sweep
// compared and found, as status --run does.
func TestStatusHistoryTextShowsWhatASweepComparedAndFound(t *testing.T) {
	h := oneHistory()
	swept := sweptRun().Pipelines[1]
	p := &h.History.PipelineRuns[3]
	p.Strategy, p.SourceObject = swept.Strategy, swept.SourceObject
	p.ReadFrom, p.ReadTo, p.ReadReason, p.Sweep = swept.ReadFrom, swept.ReadTo, swept.ReadReason, swept.Sweep
	r := statusCommand(statusEngine{result: h}, nil, "--history", "fact_orders")
	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q", r.code, r.stderr)
	}
	goldenText(t, "status_history_sweep.txt", r.stdout)
}

func TestStatusHistoryTextSaysWhatIsKnownOfTheDeclaration(t *testing.T) {
	for _, c := range []struct {
		golden string
		change func(*engine.PipelineHistory)
	}{
		{"status_history_unchanged.txt", func(h *engine.PipelineHistory) { h.Failure.DeclarationChanged = ptr(false) }},
		{"status_history_not_recorded.txt", func(h *engine.PipelineHistory) {
			h.Failure.DeclarationChanged, h.Failure.NotRecorded = nil, []string{"declaration_changed"}
		}},
		{"status_history_never_succeeded.txt", func(h *engine.PipelineHistory) {
			h.Failure.DeclarationChanged, h.Failure.LastSuccess = nil, nil
		}},
		{"status_history_not_in_project.txt", func(h *engine.PipelineHistory) { h.InProject, h.Failure = false, nil }},
	} {
		h := oneHistory()
		h.History.PipelineRuns, h.History.DefinitionHistory = h.History.PipelineRuns[:1], []engine.DefinitionEntry{}
		h.History.LoadState = nil
		c.change(h.History)
		r := statusCommand(statusEngine{result: h}, nil, "--history", "fact_orders")
		if r.code != 0 || r.stderr != "" {
			t.Errorf("%s: exit %d, stderr %q", c.golden, r.code, r.stderr)
		}
		goldenText(t, c.golden, r.stdout)
	}
}

func TestStatusHistoryTextOfAPipelineThatHasNeverRunSaysSo(t *testing.T) {
	h := oneHistory()
	entries := h.History.DefinitionHistory
	h.History.PipelineRuns, h.History.Failure, h.History.DefinitionHistory = []engine.PipelineStatus{}, nil, []engine.DefinitionEntry{}
	h.History.LoadState = nil
	goldenText(t, "status_history_never_run.txt", statusCommand(statusEngine{result: h}, nil, "--history", "fact_orders").stdout)
	// Renamed, it finds what its target had under the old name.
	h.History.DefinitionHistory, h.History.LoadState = entries[len(entries)-1:], recordedLoad()
	goldenText(t, "status_history_renamed.txt", statusCommand(statusEngine{result: h}, nil, "--history", "fact_orders").stdout)
	h.StateSchemaExists, h.History.DefinitionHistory, h.History.LoadState = false, []engine.DefinitionEntry{}, nil
	goldenText(t, "status_history_no_state_schema.txt", statusCommand(statusEngine{result: h}, nil, "--history", "fact_orders").stdout)
}

func TestStatusHistoryJSONIsTheStatusDocumentWithTheHistory(t *testing.T) {
	r := statusCommand(statusEngine{result: oneHistory()}, nil, "--history", "fact_orders", "--format", "json")
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	var doc struct {
		Pipelines []any
		History   struct {
			Pipeline     string
			Failure      map[string]any
			PipelineRuns []map[string]any `json:"pipeline_runs"`
			Definitions  []map[string]any `json:"definition_history"`
		}
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Pipelines == nil || doc.History.Pipeline != "fact_orders" || len(doc.History.PipelineRuns) != 5 {
		t.Fatalf("want an empty list of pipelines and the history's 5 pipeline runs: %s", r.stdout)
	}
	want := map[string]any{
		"last_success":        map[string]any{"run_id": "0190a2b4-0000-7000-8000-000000000002", "started_at": "2024-03-04T02:00:01.000Z"},
		"first_failure":       map[string]any{"run_id": "0190a2b4-0000-7000-8000-000000000003", "started_at": "2024-03-05T02:00:01.000Z"},
		"declaration_changed": true, "not_recorded": []any{},
	}
	if !reflect.DeepEqual(doc.History.Failure, want) {
		t.Errorf("the failure is %v, want %v", doc.History.Failure, want)
	}
	if p := doc.History.PipelineRuns[4]; p["declaration_fingerprint"] != nil || len(p["not_recorded"].([]any)) != 4 || p["strategy"] != "append" {
		t.Errorf("the oldest pipeline run is %v, want its recorded values", p)
	}
	entry := map[string]any{
		"entry": 2.0, "run_id": "0190a2b4-0000-7000-8000-000000000102", "recorded_at": "2024-02-02T02:00:09.000Z", "unreadable": nil,
		"columns": []any{
			map[string]any{"column": "id", "type": "bigint", "nullable": false, "source_type": "NUMBER(10,0)"},
			map[string]any{"column": "code", "type": "varchar(20) COLLATE Latin1_General_CI_AS", "nullable": true, "source_type": "VARCHAR2(20)"},
			map[string]any{"column": "margin", "type": "float", "nullable": true, "source_type": nil},
		},
		"clustered_index": []any{"id"}, "compared_with": 1.0,
		"changes": []any{map[string]any{"change": "clustered_index_changed", "column": nil, "from": nil,
			"to": map[string]any{"type": nil, "nullable": nil, "source_type": nil, "clustered_index": []any{"id"}}}},
	}
	if len(doc.History.Definitions) != 7 || !reflect.DeepEqual(doc.History.Definitions[5], entry) {
		t.Errorf("the definition history is %v, want its second entry to be %v", doc.History.Definitions, entry)
	}

	// Not asked for, it is null.
	r = statusCommand(statusEngine{result: history()}, nil, "--format", "json")
	if !strings.Contains(r.stdout, `"history":null`) {
		t.Errorf("plain status has no null history: %s", r.stdout)
	}
}

func TestStatusHistoryTakesALimit(t *testing.T) {
	for _, args := range [][]string{{"--history", "fact_orders", "--limit", "50"}, {"--limit=50", "--history=fact_orders"}} {
		var req engine.StatusRequest
		if r := statusCommand(statusEngine{result: oneHistory(), request: &req}, nil, args...); r.code != 0 {
			t.Fatalf("%v: exit %d: %s", args, r.code, r.stderr)
		}
		if req.History != "fact_orders" || req.Limit != 50 {
			t.Errorf("%v: request %+v, want the history up to 50", args, req)
		}
	}
}

func TestStatusRefusesWhatDoesNotGoWithAHistory(t *testing.T) {
	for _, c := range []struct {
		args []string
		// says is what the message must name.
		says string
	}{
		{[]string{"--history", "a", "--select", "a"}, "--select does not go with --history"},
		{[]string{"--exclude", "a", "--history", "a"}, "--exclude does not go with --history"},
		{[]string{"--history", "a", "--run", "0190a2b4-0000-7000-8000-000000000001"}, "--run does not go with --history"},
		{[]string{"--history", "a", "--runs"}, "--runs does not go with --history"},
		{[]string{"--runs", "--history", "a", "--limit", "5"}, "--runs does not go with --history"},
		{[]string{"--history", "a", "--limit", "0"}, `"0"`},
		{[]string{"--history", "a", "--limit", "ten"}, `"ten"`},
		{[]string{"--history"}, "--history"},
		{[]string{"--history="}, "--history"},
		{[]string{"--history", "a", "b"}, `"b"`},
		{[]string{"--limit", "5"}, "--limit goes only with --runs or --history"},
	} {
		for _, format := range []string{"text", "json"} {
			var req engine.StatusRequest
			r := statusCommand(statusEngine{result: oneHistory(), request: &req}, nil, slices.Concat([]string{"--format", format}, c.args)...)
			if r.code != 2 || r.stdout != "" || !reflect.DeepEqual(req, engine.StatusRequest{}) {
				t.Errorf("%v: exit %d, stdout %q, request %+v; want exit 2, nothing on stdout and no request", c.args, r.code, r.stdout, req)
			}
			if !strings.Contains(r.stderr, c.says) || !strings.Contains(r.stderr, "scoot --help") {
				t.Errorf("%v: stderr %q does not say %s as a usage error does", c.args, r.stderr, c.says)
			}
		}
	}
}
