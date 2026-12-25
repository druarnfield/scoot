package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// planEngine answers Plan with a canned result and records the request.
type planEngine struct {
	fakeEngine
	result  engine.PlanResult
	err     error
	request *engine.PlanRequest
}

func (f planEngine) Plan(_ context.Context, req engine.PlanRequest) (engine.PlanResult, error) {
	if f.request != nil {
		*f.request = req
	}
	return f.result, f.err
}

func planCommand(eng planEngine, vars map[string]string, args ...string) result {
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
	code := app.Run(context.Background(), append([]string{"plan"}, args...))
	return result{code, stdout.String(), stderr.String()}
}

// planned is a plan result the planning module produced from its fake
// catalog: the JSON document is the contract, so the text is rendered from
// exactly what a caller would be given.
func planned(t *testing.T, name string) engine.PlanResult {
	t.Helper()
	doc, err := os.ReadFile(filepath.Join("..", "plan", "testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var result engine.PlanResult
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result
}

func goldenText(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run the test with -update to write it)", err)
	}
	if got != string(want) {
		t.Errorf("%s differs:\n--- got\n%s\n--- want\n%s", name, got, want)
	}
}

func TestPlanTextOfFirstRunsAndBlocks(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "first_runs_and_blocks")}, nil)
	if r.code != 1 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 1 for a blocked pipeline and no stderr", r.code, r.stderr)
	}
	goldenText(t, "plan_first_runs_and_blocks.txt", r.stdout)
}

// A later full run: nothing to review when the table is kept; a replaced
// table shows each change with its old and new type, the rows discarded and
// the grants lost.
func TestPlanTextOfLaterFullRuns(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "later_full_runs")}, nil)
	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 0", r.code, r.stderr)
	}
	goldenText(t, "plan_later_full_runs.txt", r.stdout)
	for _, want := range []string{
		"  dim_account      full      dw.dim.account    truncate and switch  unchanged",
		"! fact_activity    full      dw.fact.activity  REPLACE TABLE        5 changes   grants lost",
		"its 48,211,973 rows are discarded and grants made directly on it are lost",
		"~ Account Id  bigint -> int",
		"+ note        nvarchar(max)",
		"- posted_by   varchar(30) COLLATE Latin1_General_CI_AS",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("the text lacks %q:\n%s", want, r.stdout)
		}
	}
}

func TestPlanTextSaysTheFirstRunCreatesAMissingStateSchema(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "no_state_schema")}, nil)
	goldenText(t, "plan_no_state_schema.txt", r.stdout)
	if !strings.Contains(r.stdout, "_scoot does not exist") || !strings.Contains(r.stdout, "first run creates it") {
		t.Errorf("the header does not say the state schema is missing and the first run creates it:\n%s", r.stdout)
	}
}

// A warning shows on its column's line, and in the notes and the summary.
func TestPlanTextOfOracleSources(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "oracle_sources")}, nil)
	goldenText(t, "plan_oracle_sources.txt", r.stdout)
	for _, want := range []string{"AMOUNT", "decimal(38,10)", "warning: AMOUNT is a NUMBER with no precision", "1 warning"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("the text does not say %q:\n%s", want, r.stdout)
		}
	}
}

// An SSAS plan reads as any other: the same marks, actions, changes and
// blocks, and exit 1 for what is blocked.
func TestPlanTextOfSSASPipelines(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "ssas_pipelines")}, nil)
	if r.code != 1 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 1 for the blocked pipelines, and no stderr", r.code, r.stderr)
	}
	goldenText(t, "plan_ssas_pipelines.txt", r.stdout)
	for _, want := range []string{
		"! budget ", "REPLACE TABLE", "~ Amount  decimal(19,4) -> float",
		"! sales ", "CREATE TABLE", "grouped by Month", "warning: Region is a string whose length an SSAS result does not give",
		"x photos ", "x sales_old ", "0xC1180001", "x sales_shut ", "Plan: 2 would run, 3 blocked, 0 skipped, 2 warnings.",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("the text lacks %q:\n%s", want, r.stdout)
		}
	}
}

// The header's line that no source rows were read says, of a plan with an
// SSAS pipeline, what follows from it: what a permission on the rows would
// refuse is met only by a run.
func TestPlanTextSaysACleanPlanDoesNotProveTheRowsCanBeRead(t *testing.T) {
	result := firstRun()
	result.Pipelines[0].SourceType = "ssas"
	r := planCommand(planEngine{result: result}, nil)
	const want = "Metadata only: no source rows were read. A clean plan does not prove the account may read the rows.\n"
	if header, _, _ := strings.Cut(r.stdout, "\n\n"); !strings.Contains(header+"\n", want) {
		t.Errorf("the header does not say %q:\n%s", want, header)
	}
}

// An Oracle query's warnings each show on their column's line; an
// overridden column's line shows none.
func TestPlanTextOfOracleQueries(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "oracle_queries")}, nil)
	if r.code != 1 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 1 for the blocked pipeline alone, and no stderr", r.code, r.stderr)
	}
	goldenText(t, "plan_oracle_queries.txt", r.stdout)
	warnings := map[string]string{"ACCOUNT": "nvarchar(4000)", "TOTAL": "decimal(38,10)"}
	for _, line := range strings.Split(r.stdout, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[0] != "+" {
			continue
		}
		// gl_history's added column is another test's.
		if fields[1] == "ADJUSTED" {
			continue
		}
		typ, warned := warnings[fields[1]]
		if has := strings.Contains(line, "warning: "+fields[1]+" "); has != warned || warned && fields[2] != typ {
			t.Errorf("column %s: warning on its line %v, want %v (type %s):\n%s", fields[1], has, warned, typ, line)
		}
		delete(warnings, fields[1])
	}
	if len(warnings) > 0 || !strings.Contains(r.stdout, "2 warnings") || !strings.Contains(r.stdout, "5 warnings.") {
		t.Errorf("the text lacks the lines of %v, or the counts of 2 and of 5 warnings:\n%s", warnings, r.stdout)
	}
}

// A later run lists no column it does not change, so a warning about such a
// column has no line of the column's to sit on: it is listed under the
// pipeline all the same. One about a column the run adds is on that line.
func TestPlanTextKeepsColumnWarningsOnALaterRun(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "oracle_queries")}, nil)
	details := r.stdout[strings.LastIndex(r.stdout, "! gl_history   "):strings.LastIndex(r.stdout, "x gl_retention   ")]
	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(details), "\n")[1:] {
		fields := strings.Fields(line)
		at := strings.Index(line, "warning: ")
		if strings.HasPrefix(line, "    made by a run that extracts rows") {
			continue
		}
		if at < 0 {
			t.Errorf("a line of gl_history without a warning: %s", line)
			continue
		}
		lines = append(lines, strings.Join(fields[:2], " ")+" | "+strings.Fields(line[at:])[1])
	}
	want := []string{"+ ADJUSTED | ADJUSTED", "warning: ACCOUNT | ACCOUNT", "warning: TOTAL | TOTAL"}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("gl_history's lines %q, want %q:\n%s", lines, want, details)
	}
}

// Warnings never change the exit code: a plan whose only pipeline would run
// with two warnings exits 0, and its JSON document lists each warning with
// its code, column and message.
func TestPlanWithWarningsAloneExitsZeroAndListsThemInJSON(t *testing.T) {
	warned := planned(t, "oracle_queries")
	warned.Pipelines = warned.Pipelines[2:]
	warned.Summary.Selected, warned.Summary.Blocked = 1, 0
	if r := planCommand(planEngine{result: warned}, nil); r.code != 0 {
		t.Errorf("text: exit %d, want 0:\n%s", r.code, r.stdout)
	}
	r := planCommand(planEngine{result: warned}, nil, "--format", "json")
	if r.code != 0 {
		t.Errorf("json: exit %d, want 0", r.code)
	}
	var doc struct {
		Pipelines []struct {
			Warnings []map[string]string `json:"warnings"`
		} `json:"pipelines"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil || len(doc.Pipelines) != 1 {
		t.Fatalf("stdout is not the plan document: %v\n%s", err, r.stdout)
	}
	var got []string
	for _, w := range doc.Pipelines[0].Warnings {
		if len(w) != 3 || w["message"] == "" {
			t.Errorf("a warning is not exactly code, column and message: %v", w)
		}
		got = append(got, w["code"]+" "+w["column"])
	}
	if want := []string{"unknown_string_length ACCOUNT", "unconstrained_number TOTAL"}; !reflect.DeepEqual(got, want) {
		t.Errorf("warnings %q, want %q", got, want)
	}
}

// A changed collation shows on the column's line with both sides in full,
// and an unchanged one shows nothing.
func TestPlanTextShowsACollationChangeWithBothSidesInFull(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "carried_collations")}, nil)
	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 0 and no stderr", r.code, r.stderr)
	}
	goldenText(t, "plan_carried_collations.txt", r.stdout)
	for _, line := range []string{
		"~ code  char(3) COLLATE Greek_CI_AS -> char(3) COLLATE Latin1_General_100_CI_AS",
		"~ name  varchar(40) COLLATE Greek_CI_AS -> varchar(40) COLLATE Latin1_General_100_CI_AS",
		"~ bio   varchar(max) COLLATE Greek_CI_AS -> varchar(max) COLLATE Latin1_General_100_CI_AS",
		"+ name   varchar(40) COLLATE Greek_CI_AS",
	} {
		if !strings.Contains(r.stdout, line) {
			t.Errorf("the text has no line %q:\n%s", line, r.stdout)
		}
	}
	if strings.Contains(r.stdout, "title") && strings.Contains(r.stdout, "~ title") {
		t.Errorf("an nvarchar column's collation is shown as a change:\n%s", r.stdout)
	}
}

// A column override shows as the pipeline declares it: a plain type for an
// overridden char or varchar, NOT NULL where it says so, and the extract's
// spelling of the column.
func TestPlanTextOfColumnOverrides(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "column_overrides")}, nil)
	if r.code != 1 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 1 for a blocked pipeline and no stderr", r.code, r.stderr)
	}
	goldenText(t, "plan_column_overrides.txt", r.stdout)
	for _, text := range []string{
		"char(12) NOT NULL",
		"varchar(40) COLLATE Greek_CI_AS",
		"decimal(9,2)",
		"~ SKU    varchar(12) COLLATE Greek_CI_AS NOT NULL -> char(12) COLLATE SQL_Latin1_General_CP1_CI_AS NOT NULL",
		"~ Id     int NOT NULL -> int",
		"multi_byte_code_page_override",
		"override_column_missing",
	} {
		if !strings.Contains(r.stdout, text) {
			t.Errorf("the text does not say %q:\n%s", text, r.stdout)
		}
	}
}

// Later runs of append pipelines: an insert with nothing to review, a column
// added in place, and a definition change that needs --full-refresh.
func TestPlanTextOfLaterRunsInPlace(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "later_runs_in_place")}, nil)
	if r.code != 1 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 1 for a blocked pipeline and no stderr", r.code, r.stderr)
	}
	goldenText(t, "plan_later_runs_in_place.txt", r.stdout)
	lines := strings.Split(r.stdout, "\n")
	line := func(start string) string {
		for _, l := range lines {
			if strings.HasPrefix(l, start) {
				return l
			}
		}
		t.Fatalf("no line starts with %q:\n%s", start, r.stdout)
		return ""
	}
	// An insert with an unchanged definition has nothing to review.
	if got := strings.Fields(line("  log_events")); strings.Join(got, " ") != "log_events append dw.log.events insert unchanged" {
		t.Errorf("the unchanged append's line: %q", got)
	}
	if got := line("! log_notes "); !strings.Contains(got, "insert") || !strings.Contains(got, "2 changes") {
		t.Errorf("the line of an append that adds columns: %q", got)
	}
	for _, column := range []string{"    + author", "    + edited_at"} {
		if got := line(column); !strings.Contains(got, "added in place") || !strings.Contains(got, "existing rows hold NULL") {
			t.Errorf("the added column does not say existing rows hold NULL: %q", got)
		}
	}
	// Plan reads no rows, so it cannot say the run will have any: a change
	// made in place waits for a run that does.
	const waits = "    made by a run that extracts rows: an empty extract leaves the target as it is, and the change waits"
	if n := strings.Count(r.stdout, waits+"\n"); n != 1 {
		t.Errorf("%d lines say the changes in place wait for a run with rows, want 1, under log_notes alone:\n%s", n, r.stdout)
	}
	if got := line("x log_payments "); !strings.Contains(got, "BLOCKED") || !strings.Contains(got, "definition change needs full refresh") {
		t.Errorf("the blocked append's line: %q", got)
	}
	if got := line("    ~ amount"); !strings.Contains(got, "decimal(18,2)") || !strings.Contains(got, "decimal(18,4)") {
		t.Errorf("the changed column does not show both types: %q", got)
	}
	if got := line("    ~ id"); !strings.Contains(got, "int NOT NULL") || !strings.Contains(got, "bigint") {
		t.Errorf("the changed column does not show both sides: %q", got)
	}
	if got := line("    - method"); !strings.Contains(got, "nvarchar(10)") {
		t.Errorf("the removed column does not show its type: %q", got)
	}
	// A column a blocked pipeline would have added is not said to be added
	// in place: nothing is added.
	if got := line("    + currency"); strings.Contains(got, "existing rows hold NULL") {
		t.Errorf("a blocked pipeline's added column: %q", got)
	}
}

// A plan under a run key: a skipped pipeline says SKIPPED, is marked for
// review and detailed with the earlier run, and does not change the exit
// code.
func TestPlanTextUnderARunKey(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "run_key")}, nil)
	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 0: a skipped pipeline never changes the code", r.code, r.stderr)
	}
	goldenText(t, "plan_run_key.txt", r.stdout)
	for _, want := range []string{
		`run key "scheduled__2026-12-18T02:00:00+00:00"`,
		"! fact_activity  group replace  dw.fact.activity  SKIPPED       -           run key",
		"! fact_activity   skipped (run_key): already succeeded in run 0193d2a4-7c1e-7b2a-9f3e-5a6b7c8d9e0f at 2026-12-18T02:04:09Z",
		"Plan: 2 would run, 0 blocked, 2 skipped, 0 warnings.",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("the plan does not say %q:\n%s", want, r.stdout)
		}
	}
}

// firstRun is a plan with nothing blocked.
func firstRun() engine.PlanResult {
	action := engine.ActionCreateTable
	return engine.PlanResult{
		Project: "finance_dw", Environment: "dev", StateSchemaExists: true,
		Summary: engine.PlanSummary{Selected: 1, WouldRun: 1},
		Pipelines: []engine.PipelinePlan{{
			Pipeline: "orders", Source: "erp", Target: "dw.stg.orders", Strategy: "full", GroupBy: []string{},
			Outcome: engine.PlanWouldRun, Action: &action, FirstRun: true,
			Definition:        []engine.DefinitionColumn{{Column: "id", Type: "int", Nullable: true}},
			DefinitionChanges: []engine.DefinitionChange{}, Warnings: []engine.Warning{},
		}},
	}
}

func TestPlanExitsZeroWhenNothingIsBlocked(t *testing.T) {
	r := planCommand(planEngine{result: firstRun()}, nil)
	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 0 and no stderr", r.code, r.stderr)
	}
	for _, text := range []string{"finance_dw", "dev", "1 pipeline selected", "no source rows were read", "CREATE TABLE", "new", "1 would run"} {
		if !strings.Contains(r.stdout, text) {
			t.Errorf("stdout does not say %q:\n%s", text, r.stdout)
		}
	}
	if strings.Contains(r.stdout, "_scoot does not exist") {
		t.Errorf("the header says the state schema is missing when it exists:\n%s", r.stdout)
	}
}

// Group replace pipelines: later runs shown as replace groups with their
// grouping columns in the extract's spelling, and the blocks of the
// strategy.
func TestPlanTextOfGroupReplacePipelines(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "group_replace")}, nil)
	if r.code != 1 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 1 for a blocked pipeline and no stderr", r.code, r.stderr)
	}
	goldenText(t, "plan_group_replace.txt", r.stdout)
	for _, text := range []string{"replace groups", "grouped by Month Start, Region", "invalid_group_by", "strategy_changed", "group_by_changed"} {
		if !strings.Contains(r.stdout, text) {
			t.Errorf("the plan does not say %q:\n%s", text, r.stdout)
		}
	}
}

// Merge pipelines: what one row is and that every row is read, on every line
// that would run, and the blocks of the strategy.
func TestPlanTextOfMergePipelines(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "merge")}, nil)
	if r.code != 1 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 1 for a blocked pipeline and no stderr", r.code, r.stderr)
	}
	goldenText(t, "plan_merge.txt", r.stdout)
	for name, says := range map[string]string{
		"  lines ":  "one row for each line, Order_Id; reads every row",
		"! fresh ":  "one row for each Order_Id, line; reads every row",
		"! orders ": "one row for each Order_Id; reads every row",
		"x kept ":   "key changed",
		"x notes ":  "invalid key",
	} {
		found := false
		for _, line := range strings.Split(r.stdout, "\n") {
			found = found || strings.HasPrefix(line, name) && strings.HasSuffix(line, says)
		}
		if !found {
			t.Errorf("no line of%q ends in %q:\n%s", name, says, r.stdout)
		}
	}
	// A pipeline of another strategy says neither.
	for _, other := range []string{"group_replace", "later_runs_in_place"} {
		if out := planCommand(planEngine{result: planned(t, other)}, nil).stdout; strings.Contains(out, "every row") || strings.Contains(out, "one row for each") {
			t.Errorf("the plan of %s speaks of a merge:\n%s", other, out)
		}
	}
}

// A merge past a watermark says where it starts to read, a read of every row
// that nobody asked for is a warning, and a value is shown without the zeros
// that say nothing.
func TestPlanTextOfMergesPastAWatermark(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "merge_watermark")}, nil)
	if r.code != 1 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 1 for a blocked pipeline and no stderr", r.code, r.stderr)
	}
	goldenText(t, "plan_merge_watermark.txt", r.stdout)
	for name, says := range map[string]string{
		"  empty ":       "one row for each id; reads every row, then keeps a watermark on Changed_At",
		"! fresh ":       "one row for each id; reads every row, then keeps a watermark on Changed_At",
		"  late ":        "one row for each id; reads Changed_At from 2026-12-20 08:00 on (the watermark 2026-12-20 10:00 less 2 hours)",
		"  late_numbers": "one row for each id; reads change_no from 1203000 on (the watermark 1204000 less 1000)",
		"  numbers ":     "one row for each id; reads change_no from 1204000 on",
		"  orders ":      "one row for each id; reads Changed_At from 2026-12-20 10:05:30.12 on",
		"  plain ":       "one row for each id; reads every row",
		"x text ":        "invalid watermark",
		"! unrecorded ":  "one row for each id; reads every row, then keeps a watermark on Changed_At; 1 warning",
	} {
		found := false
		for _, line := range strings.Split(r.stdout, "\n") {
			found = found || strings.HasPrefix(line, name) && strings.HasSuffix(line, says)
		}
		if !found {
			t.Errorf("no line of%q ends in %q:\n%s", name, says, r.stdout)
		}
	}
}

func TestPlanFormatJSONIsTheResultMarshalled(t *testing.T) {
	for _, name := range []string{"first_runs_and_blocks", "no_state_schema", "later_runs_in_place", "group_replace", "merge", "merge_watermark"} {
		want := planned(t, name)
		r := planCommand(planEngine{result: want}, nil, "--format", "json")
		if wantCode := 1; r.code != wantCode || r.stderr != "" {
			t.Errorf("%s: exit %d, stderr %q; want exit %d and no stderr", name, r.code, r.stderr, wantCode)
		}
		if strings.Count(r.stdout, "\n") != 1 {
			t.Errorf("%s: stdout is not one line holding one document:\n%s", name, r.stdout)
		}
		// The document on stdout says what the golden document says.
		var got, golden any
		if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
			t.Fatalf("%s: stdout is not JSON: %v", name, err)
		}
		doc, _ := os.ReadFile(filepath.Join("..", "plan", "testdata", name+".json"))
		if err := json.Unmarshal(doc, &golden); err != nil {
			t.Fatal(err)
		}
		gotText, _ := json.Marshal(got)
		goldenText, _ := json.Marshal(golden)
		if string(gotText) != string(goldenText) {
			t.Errorf("%s: the document differs from the golden one:\n%s", name, r.stdout)
		}
	}
}

func TestPlanWithAnEngineErrorExitsTwoWithNothingOnStdout(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		eng := planEngine{err: &engine.Error{Code: engine.CodeStateSchemaNewer, Message: "the state schema is at version 9", Problems: []engine.Problem{}}}
		r := planCommand(eng, nil, "--format", format)
		if r.code != 2 || r.stdout != "" {
			t.Errorf("--format %s: exit %d, stdout %q; want exit 2 and nothing on stdout", format, r.code, r.stdout)
		}
		if !strings.Contains(r.stderr, "ERROR") || !strings.Contains(r.stderr, "state_schema_newer") {
			t.Errorf("--format %s: stderr = %q", format, r.stderr)
		}
	}
}

func TestPlanPrintsAnInvalidProjectsProblemsOnStderrAndExitsTwo(t *testing.T) {
	eng := planEngine{err: &engine.Error{Code: engine.CodeInvalidProject, Message: "the project is not valid: 1 problem",
		Problems: []engine.Problem{{Path: "pipelines/orders.yaml", Line: 3, Column: 1, Message: "unknown key"}}}}
	r := planCommand(eng, nil)
	if r.code != 2 || r.stdout != "" {
		t.Errorf("exit %d, stdout %q; want exit 2 and nothing on stdout", r.code, r.stdout)
	}
	if !strings.HasPrefix(r.stderr, "pipelines/orders.yaml:3: unknown key\n") {
		t.Errorf("stderr = %q", r.stderr)
	}
}

func TestPlanChoosesTheProjectDirectoryAndTheEnvironmentAsRunDoes(t *testing.T) {
	var req engine.PlanRequest
	eng := planEngine{result: firstRun(), request: &req}
	planCommand(eng, map[string]string{"SCOOT_ENVIRONMENT": "from_the_variable"}, "--project-dir", "/somewhere")
	if req.ProjectDir != "/somewhere" || req.Environment != "from_the_variable" {
		t.Errorf("request = %+v", req)
	}
	planCommand(eng, map[string]string{"SCOOT_ENVIRONMENT": "from_the_variable"}, "-e", "from_the_flag")
	if req.ProjectDir != "." || req.Environment != "from_the_flag" {
		t.Errorf("request = %+v", req)
	}
	if req.Select == nil || req.Exclude == nil {
		t.Errorf("the selectors are nil, not empty lists: %+v", req)
	}
}

func TestPlanUsageErrorsExitTwo(t *testing.T) {
	for _, args := range [][]string{{"--format", "yaml"}, {"--nope", "x"}, {"extra"}, {"--format"}} {
		r := planCommand(planEngine{result: firstRun()}, nil, args...)
		if r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, "ERROR") {
			t.Errorf("plan %v: exit %d, stdout %q, stderr %q", args, r.code, r.stdout, r.stderr)
		}
	}
}

func TestHelpListsPlan(t *testing.T) {
	r := runWith(fakeEngine{}, "--help")
	if !strings.Contains(r.stdout, "scoot plan") {
		t.Errorf("the usage does not list plan:\n%s", r.stdout)
	}
}

// Pipelines that declare a clustered index: the key of a first run, and a
// change to the index as its own line of the changes.
func TestPlanTextOfClusteredIndexes(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "clustered_indexes")}, nil)
	if r.code != 1 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 1 for a blocked pipeline and no stderr", r.code, r.stderr)
	}
	goldenText(t, "plan_clustered_indexes.txt", r.stdout)
	for _, text := range []string{
		"    clustered index on MONTH_START, Region\n",
		"! rekeyed   replaces the table dw.mart.rekeyed: its definition changed; its 4,500 rows are discarded and grants made directly on it are lost\n" +
			"    ~ clustered index  MONTH_START -> Region, MONTH_START\n",
		"! appended   1 change in the definition of dw.mart.appended\n" +
			"    + clustered index  MONTH_START  built in place\n",
		"    - clustered index  Region  dropped in place\n",
		"    + note             nvarchar(max)          added in place: existing rows hold NULL\n" +
			"    ~ clustered index  MONTH_START -> Region  rebuilt in place\n",
		"x refused   invalid_clustered_index: ",
	} {
		if !strings.Contains(r.stdout, text) {
			t.Errorf("the text does not say %q:\n%s", text, r.stdout)
		}
	}
	// A pipeline whose index is unchanged has nothing to review.
	if strings.Contains(r.stdout, "! kept") || strings.Contains(r.stdout, "\nkept") {
		t.Errorf("an unchanged index is in the details:\n%s", r.stdout)
	}
}

// The caution that a clean plan does not prove the account may read the rows
// is an SSAS plan's alone: plan stops at an SSAS statement's schema block,
// and a permission error can come after it (spec #123, section 12). A plan
// of SQL Server and Oracle sources reads as it did before there was SSAS.
func TestOnlyAPlanWithAnSSASPipelineSaysACleanPlanProvesNoPermission(t *testing.T) {
	const caution = "A clean plan does not prove the account may read the rows."
	for name, want := range map[string]bool{
		"ssas_pipelines": true, "oracle_sources": false, "oracle_queries": false, "first_runs_and_blocks": false,
	} {
		r := planCommand(planEngine{result: planned(t, name)}, nil)
		if got := strings.Contains(r.stdout, caution); got != want {
			t.Errorf("%s: the header holds the caution: %v, want %v", name, got, want)
		}
		if !strings.Contains(r.stdout, "Metadata only: no source rows were read.") {
			t.Errorf("%s: the header does not say no source rows were read", name)
		}
	}
}

// SCOOT_XMLA_TRACE switches the trace on for plan and doctor as for run, so
// each warns on stderr that the file will hold real names and data. The
// result on stdout is as it is without the variable.
func TestPlanAndDoctorWarnThatAnXMLATraceHoldsRealNamesAndData(t *testing.T) {
	vars := map[string]string{"SCOOT_XMLA_TRACE": "/tmp/wire.trace"}
	for name, with := range map[string][2]result{
		"plan":   {planCommand(planEngine{result: firstRun()}, vars), planCommand(planEngine{result: firstRun()}, nil)},
		"doctor": {doctorCommand(doctorEngine{result: healthyDoctor()}, vars), doctorCommand(doctorEngine{result: healthyDoctor()}, nil)},
	} {
		traced, plain := with[0], with[1]
		for _, want := range []string{"WARN", "SCOOT_XMLA_TRACE", "/tmp/wire.trace", "real names and data"} {
			if !strings.Contains(traced.stderr, want) {
				t.Errorf("%s: stderr does not say %q: %q", name, want, traced.stderr)
			}
		}
		if strings.Count(traced.stderr, "\n") != 1 {
			t.Errorf("%s: stderr is not one line: %q", name, traced.stderr)
		}
		if traced.stdout != plain.stdout || traced.code != plain.code {
			t.Errorf("%s: the variable changed the result or the exit code", name)
		}
		if plain.stderr != "" {
			t.Errorf("%s: stderr without the variable: %q", name, plain.stderr)
		}
	}
	// As a JSON log line when the log format is JSON, and not below the level asked for.
	r := planCommand(planEngine{result: firstRun()}, vars, "--log-format", "json")
	var line struct{ Level, Msg, Event string }
	if err := json.Unmarshal([]byte(r.stderr), &line); err != nil || line.Level != "warn" || line.Event != "log" || !strings.Contains(line.Msg, "real names and data") {
		t.Errorf("the JSON log line is %q (%v)", r.stderr, err)
	}
	if r := planCommand(planEngine{result: firstRun()}, vars, "--log-level", "error"); r.stderr != "" {
		t.Errorf("the warning shows at --log-level error: %q", r.stderr)
	}
}
