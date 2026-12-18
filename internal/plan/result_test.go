package plan_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/source"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// golden compares text with a golden file of testdata.
func golden(t *testing.T, name, got string) {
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

// catalog is a fake of everything planning reads: each source's column
// metadata, what the instance holds, and the state schema's targets.
type catalog struct {
	// unreachable maps a source that cannot be connected to, to its error.
	unreachable map[string]string
	// columns maps "source:object" to the object's columns.
	columns map[string][]source.Column
	// databases, schemas and tables are what the instance holds, each
	// lower-cased and fully named.
	databases, schemas, tables []string
	// managed are the targets of the state schema, lower-cased.
	managed []string
	// live maps a table the instance holds, lower-cased, to its columns.
	live map[string][]source.Column
	// createSchemas is the environment's create_schemas.
	createSchemas bool
}

// pipeline is a pipeline as its file declares it, its target three-part.
type pipeline struct {
	name, source, object, target, strategy string
	groupBy, clusteredIndex                []string
}

func has(list []string, name string) bool {
	for _, item := range list {
		if item == strings.ToLower(name) {
			return true
		}
	}
	return false
}

// input reads the catalog as the engine reads the real things.
func (c catalog) input(p pipeline) plan.Input {
	in := plan.Input{
		Pipeline: p.name, Strategy: p.strategy, GroupBy: p.groupBy, ClusteredIndex: p.clusteredIndex,
		CreateSchemas: c.createSchemas,
		Source:        plan.Source{Name: p.source, Object: p.object},
	}
	if text, down := c.unreachable[p.source]; down {
		in.Source.Unreachable = text
	} else if columns, found := c.columns[p.source+":"+p.object]; found {
		in.Source.Columns = columns
	} else {
		in.Source.MetadataError = "[" + p.object + "] does not exist on the source, or the login cannot see it"
	}
	parts := strings.Split(p.target, ".")
	in.Target = plan.Target{
		Name:           p.target,
		DatabaseExists: has(c.databases, parts[0]),
		SchemaExists:   has(c.schemas, parts[0]+"."+parts[1]),
		TableExists:    has(c.tables, p.target),
		Managed:        has(c.managed, p.target),
		Columns:        c.live[strings.ToLower(p.target)],
	}
	return in
}

func (c catalog) inputs(pipelines ...pipeline) []plan.Input {
	var out []plan.Input
	for _, p := range pipelines {
		out = append(out, c.input(p))
	}
	return out
}

func document(t *testing.T, result engine.PlanResult) string {
	t.Helper()
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(result); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

var erp = map[string][]source.Column{
	"erp:dbo.accounts": {
		{Name: "account_id", Type: "int"},
		{Name: "Account Name", Type: "nvarchar", Length: 80, Nullable: true},
		{Name: "opened_at", Type: "datetime2", Scale: 3, Nullable: true},
		{Name: "active", Type: "bit"},
	},
	"erp:fin.activity": {
		{Name: "Year", Type: "smallint"},
		{Name: "Account Id", Type: "int"},
		{Name: "amount", Type: "decimal", Precision: 18, Scale: 4},
		{Name: "note", Type: "nvarchar", Length: -1, Nullable: true},
	},
	"erp:dbo.customers": {{Name: "id", Type: "bigint"}},
	"erp:ref.geo":       {{Name: "id", Type: "int"}, {Name: "seen_at", Type: "datetimeoffset", Scale: 7}},
	"erp:dbo.notes":     {{Name: "id", Type: "int"}, {Name: "body", Type: "nvarchar", Length: 400}},
}

// A plan of first runs and of every block plan can see before a target
// exists.
func TestPlanOfFirstRunsAndBlocks(t *testing.T) {
	c := catalog{
		unreachable:   map[string]string{"crm": "MSSQL connection validation failed: Connection timed out to crm-db:1433"},
		columns:       erp,
		databases:     []string{"dw"},
		schemas:       []string{"dw.dim", "dw.dbo", "dw.ref", "dw.stg"},
		tables:        []string{"dw.dbo.customers"},
		createSchemas: true,
	}
	result := plan.Result(plan.Header{Project: "finance_dw", Environment: "prod", StateSchemaExists: true}, c.inputs(
		pipeline{name: "arc_notes", source: "erp", object: "dbo.notes", target: "archive.dbo.notes", strategy: "append"},
		pipeline{name: "dim_account", source: "erp", object: "dbo.accounts", target: "dw.dim.account", strategy: "full"},
		pipeline{name: "fact_activity", source: "erp", object: "fin.activity", target: "dw.fact.activity", strategy: "group_replace",
			groupBy: []string{"year"}, clusteredIndex: []string{"YEAR", "account id"}},
		pipeline{name: "legacy_customers", source: "erp", object: "dbo.customers", target: "dw.dbo.customers", strategy: "full"},
		pipeline{name: "ref_geo", source: "erp", object: "ref.geo", target: "dw.ref.geo", strategy: "full"},
		pipeline{name: "stg_orders", source: "crm", object: "sales.orders", target: "dw.stg.orders", strategy: "full"},
		pipeline{name: "stg_people", source: "crm", object: "sales.people", target: "dw.stg.people", strategy: "append"},
		pipeline{name: "stg_prices", source: "erp", object: "dbo.prices", target: "dw.stg.prices", strategy: "full"},
	))
	golden(t, "first_runs_and_blocks.json", document(t, result))
}

// A plan of later runs of tables whose string columns carry a collation: the
// collation is part of a char or varchar column's type, and never of an
// nchar or nvarchar column's.
func TestPlanOfCarriedCollations(t *testing.T) {
	people := func(collation string, nullable bool) []source.Column {
		return []source.Column{
			{Name: "id", Type: "int", Nullable: nullable},
			{Name: "code", Type: "char", Length: 3, Nullable: nullable, Collation: collation},
			{Name: "name", Type: "varchar", Length: 40, Nullable: nullable, Collation: collation},
			{Name: "bio", Type: "text", Nullable: nullable, Collation: collation},
			{Name: "title", Type: "nvarchar", Length: 40, Nullable: nullable, Collation: collation},
		}
	}
	landed := func(collation string) []source.Column {
		columns := people(collation, true)
		columns[3].Type, columns[3].Length = "varchar", -1
		return columns
	}
	c := catalog{
		columns: map[string][]source.Column{
			"hr:dbo.people": people("Latin1_General_100_CI_AS", false),
			"hr:dbo.staff":  people("SQL_Latin1_General_CP1_CI_AS", false),
			"hr:dbo.new":    people("Greek_CI_AS", false),
		},
		databases: []string{"dw"},
		schemas:   []string{"dw.hr"},
		tables:    []string{"dw.hr.people", "dw.hr.staff"},
		managed:   []string{"dw.hr.people", "dw.hr.staff"},
		live: map[string][]source.Column{
			"dw.hr.people": landed("Greek_CI_AS"),
			"dw.hr.staff":  landed("SQL_Latin1_General_CP1_CI_AS"),
		},
	}
	result := plan.Result(plan.Header{Project: "people_dw", Environment: "prod", StateSchemaExists: true}, c.inputs(
		pipeline{name: "new_people", source: "hr", object: "dbo.new", target: "dw.hr.new_people", strategy: "full"},
		pipeline{name: "people", source: "hr", object: "dbo.people", target: "dw.hr.people", strategy: "full"},
		pipeline{name: "staff", source: "hr", object: "dbo.staff", target: "dw.hr.staff", strategy: "full"},
	))
	golden(t, "carried_collations.json", document(t, result))
}

// With no state schema nothing is managed: a table that exists blocks, and
// everything else is a first run. create_schemas false blocks a missing
// schema.
func TestPlanWithoutAStateSchema(t *testing.T) {
	c := catalog{
		columns:   erp,
		databases: []string{"dw"},
		schemas:   []string{"dw.dim", "dw.dbo"},
		tables:    []string{"dw.dbo.customers"},
	}
	result := plan.Result(plan.Header{Project: "finance_dw", Environment: "dev", FullRefresh: true, RunKey: "nightly 2026-12-18"}, c.inputs(
		pipeline{name: "dim_account", source: "erp", object: "dbo.accounts", target: "dw.dim.account", strategy: "full"},
		pipeline{name: "fact_activity", source: "erp", object: "fin.activity", target: "dw.fact.activity", strategy: "append"},
		pipeline{name: "legacy_customers", source: "erp", object: "dbo.customers", target: "dw.dbo.customers", strategy: "full"},
	))
	golden(t, "no_state_schema.json", document(t, result))
}

// Every field of the plan result is always present, and no list is null.
func TestEveryPlanFieldIsAlwaysPresentAndNoListIsNull(t *testing.T) {
	c := catalog{columns: erp}
	result := plan.Result(plan.Header{Project: "p", Environment: "e"}, c.inputs(
		pipeline{name: "blocked", source: "erp", object: "dbo.notes", target: "dw.dbo.notes", strategy: "full"}))
	doc, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(doc, &top); err != nil {
		t.Fatal(err)
	}
	keys := func(raw json.RawMessage) map[string]json.RawMessage {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	want := func(where string, got map[string]json.RawMessage, names ...string) {
		for _, name := range names {
			if _, found := got[name]; !found {
				t.Errorf("%s has no %s", where, name)
			}
		}
		if len(got) != len(names) {
			t.Errorf("%s has %d fields, want the %d of the spec's section 13", where, len(got), len(names))
		}
	}
	want("the result", top, "project", "environment", "full_refresh", "run_key", "state_schema_exists", "summary", "pipelines")
	want("summary", keys(top["summary"]), "selected", "would_run", "blocked", "skipped", "warnings")
	var pipelines []json.RawMessage
	if err := json.Unmarshal(top["pipelines"], &pipelines); err != nil || len(pipelines) != 1 {
		t.Fatalf("pipelines: %s, %v", top["pipelines"], err)
	}
	entry := keys(pipelines[0])
	want("a pipeline", entry, "pipeline", "source", "target", "strategy", "group_by", "clustered_index", "outcome", "action",
		"first_run", "grants_lost", "creates_schema", "target_rows", "definition", "definition_changes", "warnings", "block", "skip")
	for _, list := range []string{"group_by", "definition_changes", "warnings"} {
		if string(entry[list]) != "[]" {
			t.Errorf("%s is %s, want []", list, entry[list])
		}
	}

	empty, err := json.Marshal(plan.Result(plan.Header{}, nil))
	if err != nil || !strings.Contains(string(empty), `"pipelines":[]`) {
		t.Errorf("a plan of no pipelines: %s, %v", empty, err)
	}
}
