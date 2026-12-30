package plan_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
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
	// types maps a source to its type; a source not in it is SQL Server.
	types map[string]string
	// unreachable maps a source that cannot be connected to, to its error.
	unreachable map[string]string
	// metadataErrors maps a source that refuses to give any columns, to its
	// error.
	metadataErrors map[string]string
	// columns maps "source:object" to the object's columns.
	columns map[string][]source.Column
	// databases, schemas and tables are what the instance holds, each
	// lower-cased and fully named.
	databases, schemas, tables []string
	// managed are the targets of the state schema, lower-cased.
	managed []string
	// strategy maps a managed target, lower-cased, to the strategy of its
	// last successful pipeline run, where that is not the pipeline's own;
	// groupBy maps it to that run's grouping columns.
	strategy map[string]string
	groupBy  map[string][]string
	// key maps a managed target, lower-cased, to the merge key of that run.
	key map[string][]string
	// watermark maps a managed target, lower-cased, to its recorded watermark.
	watermark map[string]*source.Watermark
	// live maps a managed target's table, lower-cased, to its columns, and
	// rows to its row count.
	live map[string][]definition.Column
	rows map[string]int64
	// index maps a managed target's table, lower-cased, to the key of its
	// clustered index, as scoot writes one; a table not in it is a heap.
	index map[string][]string
	// createSchemas is the environment's create_schemas.
	createSchemas bool
	// succeeded maps a pipeline to its earlier success under the run key.
	succeeded map[string]plan.EarlierSuccess
	// collations maps a database, lower-cased, to its default collation;
	// one not named has the server's.
	collations map[string]collation
	// fullRefresh says the planned run is a full refresh.
	fullRefresh bool
	// reread says it is a reread, and rereadFrom the value it is one from.
	reread     bool
	rereadFrom string
	// sweep says a sweep was asked for.
	sweep bool
}

// collation is a database's default collation and its code page.
type collation struct {
	name     string
	codePage int
}

// pipeline is a pipeline as its file declares it, its target three-part.
type pipeline struct {
	name, source, object, target, strategy string
	// query says the pipeline reads a query its author wrote.
	query                   bool
	groupBy, clusteredIndex []string
	key                     []string
	watermark, overlap      string
	overrides               []definition.Override
	protected               bool
	// newest says the pipeline declares duplicate_keys: newest.
	newest bool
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
		Pipeline: p.name, Strategy: p.strategy, GroupBy: p.groupBy, Key: p.key, Watermark: p.watermark, ClusteredIndex: p.clusteredIndex,
		Overrides: p.overrides, CreateSchemas: c.createSchemas,
		Protected: p.protected, FullRefresh: c.fullRefresh, Reread: c.reread, RereadFrom: c.rereadFrom, Sweep: c.sweep, Newest: p.newest,
		Source: plan.Source{Name: p.source, Type: c.types[p.source], Object: p.object, Query: p.query},
	}
	in.Overlap, _ = source.ParseOverlap(p.overlap)
	// A pipeline that already succeeded under the run key is not looked at.
	if e, found := c.succeeded[p.name]; found {
		in.Succeeded = &e
		in.Target.Name = p.target
		return in
	}
	if text, down := c.unreachable[p.source]; down {
		in.Source.Unreachable = text
	} else if text, refused := c.metadataErrors[p.source]; refused {
		in.Source.MetadataError = text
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
	}
	if in.Target.Managed {
		in.Target.Strategy, in.Target.GroupBy = p.strategy, c.groupBy[strings.ToLower(p.target)]
		in.Target.Key = c.key[strings.ToLower(p.target)]
		in.Target.Watermark = c.watermark[strings.ToLower(p.target)]
		if recorded, found := c.strategy[strings.ToLower(p.target)]; found {
			in.Target.Strategy = recorded
		}
	}
	if in.Target.DatabaseExists {
		in.Target.Collation, in.Target.CodePage = "SQL_Latin1_General_CP1_CI_AS", 1252
		if own, found := c.collations[strings.ToLower(parts[0])]; found {
			in.Target.Collation, in.Target.CodePage = own.name, own.codePage
		}
	}
	if in.Target.TableExists && in.Target.Managed {
		in.Target.Columns = c.live[strings.ToLower(p.target)]
		rows := c.rows[strings.ToLower(p.target)]
		in.Target.Rows = &rows
		if key, found := c.index[strings.ToLower(p.target)]; found {
			in.Target.ClusteredIndex = &definition.Index{Name: definition.ClusteredIndexName, Columns: key, Plain: true}
		}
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
		live: map[string][]definition.Column{
			"dw.hr.people": definition.OfLiveTable(landed("Greek_CI_AS")).Columns,
			"dw.hr.staff":  definition.OfLiveTable(landed("SQL_Latin1_General_CP1_CI_AS")).Columns,
		},
		rows: map[string]int64{"dw.hr.people": 1204, "dw.hr.staff": 18},
	}
	result := plan.Result(plan.Header{Project: "people_dw", Environment: "prod", StateSchemaExists: true}, c.inputs(
		pipeline{name: "new_people", source: "hr", object: "dbo.new", target: "dw.hr.new_people", strategy: "full"},
		pipeline{name: "people", source: "hr", object: "dbo.people", target: "dw.hr.people", strategy: "full"},
		pipeline{name: "staff", source: "hr", object: "dbo.staff", target: "dw.hr.staff", strategy: "full"},
	))
	golden(t, "carried_collations.json", document(t, result))
}

// A plan of later runs of pipelines that change their target in place: an
// unchanged definition, a column added at the source, and the definition
// changes only --full-refresh can apply.
func TestPlanOfLaterRunsInPlace(t *testing.T) {
	nullable := func(name, typ string) definition.Column {
		return definition.Column{Name: name, Type: typ, Nullable: true}
	}
	c := catalog{
		columns: map[string][]source.Column{
			"erp:dbo.events": {{Name: "id", Type: "bigint"}, {Name: "kind", Type: "nvarchar", Length: 20}},
			"erp:dbo.notes": {
				{Name: "id", Type: "int"}, {Name: "author", Type: "nvarchar", Length: 60},
				{Name: "body", Type: "nvarchar", Length: 400}, {Name: "edited_at", Type: "datetime2", Scale: 3},
			},
			"erp:dbo.payments": {
				{Name: "id", Type: "bigint"}, {Name: "amount", Type: "decimal", Precision: 18, Scale: 4},
				{Name: "currency", Type: "nvarchar", Length: 3}, {Name: "paid", Type: "bit"},
			},
		},
		databases: []string{"dw"},
		schemas:   []string{"dw.log"},
		tables:    []string{"dw.log.events", "dw.log.notes", "dw.log.payments"},
		managed:   []string{"dw.log.events", "dw.log.notes", "dw.log.payments"},
		live: map[string][]definition.Column{
			"dw.log.events": {nullable("ID", "bigint"), nullable("kind", "nvarchar(20)")},
			"dw.log.notes":  {nullable("id", "int"), nullable("body", "nvarchar(400)")},
			"dw.log.payments": {
				{Name: "id", Type: "int"}, nullable("amount", "decimal(18,2)"),
				nullable("paid", "bit"), nullable("method", "nvarchar(10)"),
			},
		},
		rows: map[string]int64{"dw.log.events": 1204551, "dw.log.notes": 88, "dw.log.payments": 52310},
	}
	result := plan.Result(plan.Header{Project: "finance_dw", Environment: "prod", StateSchemaExists: true}, c.inputs(
		pipeline{name: "log_events", source: "erp", object: "dbo.events", target: "dw.log.events", strategy: "append"},
		pipeline{name: "log_notes", source: "erp", object: "dbo.notes", target: "dw.log.notes", strategy: "append"},
		pipeline{name: "log_payments", source: "erp", object: "dbo.payments", target: "dw.log.payments", strategy: "append"},
	))
	golden(t, "later_runs_in_place.json", document(t, result))

	events, notes, payments := result.Pipelines[0], result.Pipelines[1], result.Pipelines[2]
	if events.Action == nil || *events.Action != engine.ActionInsert || len(events.DefinitionChanges) != 0 ||
		events.TargetRows == nil || *events.TargetRows != 1204551 || events.FirstRun || events.Definition != nil {
		t.Errorf("an unchanged append: %+v", events)
	}
	if notes.Action == nil || *notes.Action != engine.ActionInsert || len(notes.DefinitionChanges) != 2 {
		t.Fatalf("an append with added columns: %+v", notes)
	}
	added := notes.DefinitionChanges[1]
	if added.Change != engine.ChangeColumnAdded || added.Column == nil || *added.Column != "edited_at" || added.From != nil ||
		added.To == nil || *added.To.Type != "datetime2(3)" || !*added.To.Nullable || added.To.ClusteredIndex != nil {
		t.Errorf("the added column: %+v", added)
	}
	if payments.Outcome != engine.PlanBlocked || payments.Action != nil || payments.Block == nil ||
		payments.Block.Code != engine.BlockDefinitionChangeNeedsFullRefresh {
		t.Fatalf("a blocked append: %+v", payments)
	}
	var codes []string
	for _, ch := range payments.DefinitionChanges {
		codes = append(codes, string(ch.Change)+" "+*ch.Column)
	}
	// Changed and added columns in the extract's order, then removed ones.
	want := []string{"type_changed id", "type_changed amount", "column_added currency", "column_removed method"}
	if strings.Join(codes, ", ") != strings.Join(want, ", ") {
		t.Errorf("changes %v, want %v", codes, want)
	}
	if removed := payments.DefinitionChanges[3]; removed.To != nil || removed.From == nil || *removed.From.Type != "nvarchar(10)" {
		t.Errorf("the removed column: %+v", removed)
	}
	if result.Summary.WouldRun != 2 || result.Summary.Blocked != 1 {
		t.Errorf("summary: %+v", result.Summary)
	}
}

// Full pipelines whose targets exist: an unchanged definition keeps the
// table, in whatever order and case the extract now spells its columns; any
// change replaces it, and the plan names each one and says the grants are
// lost.
func TestPlanOfLaterFullRuns(t *testing.T) {
	nullable := func(name, typ string) definition.Column {
		return definition.Column{Name: name, Type: typ, Nullable: true}
	}
	c := catalog{
		columns:   erp,
		databases: []string{"dw"},
		schemas:   []string{"dw.dim", "dw.fact", "dw.dbo"},
		tables:    []string{"dw.dim.account", "dw.fact.activity", "dw.dbo.customers"},
		managed:   []string{"dw.dim.account", "dw.fact.activity", "dw.dbo.customers"},
		live: map[string][]definition.Column{
			// As scoot made it, the columns in another order and case.
			"dw.dim.account": {
				nullable("ACTIVE", "bit"), nullable("account_id", "int"),
				nullable("account name", "nvarchar(80)"), nullable("opened_at", "datetime2(3)"),
			},
			// Every kind of change: a nullability, two types, a column the
			// table lacks (note) and one the extract no longer has.
			"dw.fact.activity": {
				{Name: "Year", Type: "smallint"}, nullable("Account Id", "bigint"),
				{Name: "amount", Type: "decimal(18,2)"}, nullable("posted_by", "varchar(30) COLLATE Latin1_General_CI_AS"),
			},
			"dw.dbo.customers": {nullable("id", "bigint")},
		},
		rows: map[string]int64{"dw.dim.account": 1204, "dw.fact.activity": 48211973, "dw.dbo.customers": 0},
	}
	result := plan.Result(plan.Header{Project: "finance_dw", Environment: "prod", StateSchemaExists: true}, c.inputs(
		pipeline{name: "dim_account", source: "erp", object: "dbo.accounts", target: "dw.dim.account", strategy: "full"},
		pipeline{name: "empty_customers", source: "erp", object: "dbo.customers", target: "dw.dbo.customers", strategy: "full"},
		pipeline{name: "fact_activity", source: "erp", object: "fin.activity", target: "dw.fact.activity", strategy: "full"},
	))
	golden(t, "later_full_runs.json", document(t, result))

	account, activity := result.Pipelines[0], result.Pipelines[2]
	if *account.Action != engine.ActionTruncateAndSwitch || account.GrantsLost || len(account.DefinitionChanges) != 0 || *account.TargetRows != 1204 {
		t.Errorf("dim_account: %+v", account)
	}
	if *activity.Action != engine.ActionReplaceTable || !activity.GrantsLost || *activity.TargetRows != 48211973 {
		t.Errorf("fact_activity: %+v", activity)
	}
	var kinds []string
	for _, change := range activity.DefinitionChanges {
		kinds = append(kinds, string(change.Change)+" "+*change.Column)
	}
	if got, want := strings.Join(kinds, ", "), "nullability_changed Year, type_changed Account Id, type_changed amount, column_added note, column_removed posted_by"; got != want {
		t.Errorf("fact_activity changes: %s\nwant %s", got, want)
	}
}

// A plan of group replace pipelines: a later run, a column added in place,
// grouping columns re-ordered and re-cased, and every block of the
// strategy.
func TestPlanOfGroupReplacePipelines(t *testing.T) {
	nullable := func(name, typ string) definition.Column {
		return definition.Column{Name: name, Type: typ, Nullable: true}
	}
	sales := []source.Column{
		{Name: "Month Start", Type: "datetime2", Scale: 0}, {Name: "Region", Type: "nvarchar", Length: 8, Nullable: true},
		{Name: "amount", Type: "decimal", Precision: 18, Scale: 2}, {Name: "note", Type: "nvarchar", Length: -1, Nullable: true},
	}
	live := []definition.Column{
		nullable("Month Start", "datetime2(0)"), nullable("Region", "nvarchar(8)"), nullable("amount", "decimal(18,2)"), nullable("note", "nvarchar(max)"),
	}
	c := catalog{
		columns: map[string][]source.Column{
			"erp:dbo.sales": sales,
			"erp:dbo.stock": append(append([]source.Column{}, sales...), source.Column{Name: "counted_by", Type: "nvarchar", Length: 40}),
		},
		databases: []string{"dw"},
		schemas:   []string{"dw.fact"},
		tables:    []string{"dw.fact.sales", "dw.fact.stock", "dw.fact.orders", "dw.fact.returns", "dw.fact.costs"},
		managed:   []string{"dw.fact.sales", "dw.fact.stock", "dw.fact.orders", "dw.fact.returns", "dw.fact.costs"},
		strategy:  map[string]string{"dw.fact.orders": "append"},
		groupBy: map[string][]string{
			"dw.fact.sales": {"Month Start", "Region"}, "dw.fact.stock": {"Month Start"},
			"dw.fact.returns": {"Month Start"}, "dw.fact.costs": {"Month Start"},
		},
		live: map[string][]definition.Column{
			"dw.fact.sales": live, "dw.fact.stock": live, "dw.fact.orders": live, "dw.fact.returns": live, "dw.fact.costs": live,
		},
		rows: map[string]int64{"dw.fact.sales": 4810220, "dw.fact.stock": 91000, "dw.fact.orders": 1250, "dw.fact.returns": 1, "dw.fact.costs": 300},
	}
	result := plan.Result(plan.Header{Project: "finance_dw", Environment: "prod", StateSchemaExists: true}, c.inputs(
		pipeline{name: "fact_costs", source: "erp", object: "dbo.sales", target: "dw.fact.costs", strategy: "group_replace",
			groupBy: []string{"month start", "NOTE", "cost centre"}},
		pipeline{name: "fact_orders", source: "erp", object: "dbo.sales", target: "dw.fact.orders", strategy: "group_replace",
			groupBy: []string{"Month Start"}},
		pipeline{name: "fact_plans", source: "erp", object: "dbo.sales", target: "dw.fact.plans", strategy: "group_replace",
			groupBy: []string{"note"}},
		pipeline{name: "fact_returns", source: "erp", object: "dbo.sales", target: "dw.fact.returns", strategy: "group_replace",
			groupBy: []string{"Month Start", "region"}},
		pipeline{name: "fact_sales", source: "erp", object: "dbo.sales", target: "dw.fact.sales", strategy: "group_replace",
			groupBy: []string{"REGION", "month start"}},
		pipeline{name: "fact_stock", source: "erp", object: "dbo.stock", target: "dw.fact.stock", strategy: "group_replace",
			groupBy: []string{"Month Start"}},
	))
	golden(t, "group_replace.json", document(t, result))

	costs, orders, plans, returns, sales1, stock := result.Pipelines[0], result.Pipelines[1], result.Pipelines[2], result.Pipelines[3], result.Pipelines[4], result.Pipelines[5]
	for _, blocked := range []struct {
		entry engine.PipelinePlan
		code  engine.PipelineErrorCode
	}{
		{costs, engine.BlockInvalidGroupBy}, {orders, engine.BlockStrategyChanged},
		{plans, engine.BlockInvalidGroupBy}, {returns, engine.BlockGroupByChanged},
	} {
		if e := blocked.entry; e.Outcome != engine.PlanBlocked || e.Action != nil || e.Block == nil || e.Block.Code != blocked.code {
			t.Errorf("%s: %+v (block %+v), want %s", e.Pipeline, e, e.Block, blocked.code)
		}
	}
	// Re-ordered and re-cased grouping columns are no change, and are shown
	// in the extract's spelling.
	if sales1.Action == nil || *sales1.Action != engine.ActionReplaceGroups || sales1.FirstRun ||
		strings.Join(sales1.GroupBy, "|") != "Region|Month Start" || sales1.TargetRows == nil || *sales1.TargetRows != 4810220 {
		t.Errorf("a later group replace run: %+v (block %+v)", sales1, sales1.Block)
	}
	if stock.Action == nil || *stock.Action != engine.ActionReplaceGroups || len(stock.DefinitionChanges) != 1 ||
		stock.DefinitionChanges[0].Change != engine.ChangeColumnAdded {
		t.Errorf("a group replace run that adds a column: %+v (block %+v)", stock, stock.Block)
	}
}

// A plan of pipelines with column overrides: a first run whose columns are
// what the pipeline declares, an override already applied, overrides added
// over a carried collation and removed, an override of a column the extract
// lacks, and a varchar override in a database whose code page is multi-byte.
func TestPlanOfColumnOverrides(t *testing.T) {
	no := false
	products := []source.Column{
		{Name: "Id", Type: "int"},
		{Name: "SKU", Type: "varchar", Length: 12, Collation: "Greek_CI_AS"},
		{Name: "Label", Type: "varchar", Length: 40, Collation: "Greek_CI_AS"},
		{Name: "price", Type: "float"},
		{Name: "listed", Type: "nvarchar", Length: 30},
	}
	declared := []definition.Override{
		{Column: "id", Nullable: &no},
		{Column: "sku", Type: "char(12)", Nullable: &no},
		{Column: "PRICE", Type: "decimal(9, 2)"},
		{Column: "listed", Type: "date"},
	}
	live := func(sku, label string) []definition.Column {
		return []definition.Column{
			{Name: "Id", Type: "int"}, {Name: "SKU", Type: sku}, {Name: "Label", Type: label, Nullable: true},
			{Name: "price", Type: "decimal(9,2)", Nullable: true}, {Name: "listed", Type: "date", Nullable: true},
		}
	}
	c := catalog{
		columns:    map[string][]source.Column{"shop:dbo.products": products},
		databases:  []string{"dw", "jp"},
		schemas:    []string{"dw.shop", "jp.shop"},
		tables:     []string{"dw.shop.products", "dw.shop.products_old"},
		managed:    []string{"dw.shop.products", "dw.shop.products_old"},
		collations: map[string]collation{"jp": {"Japanese_CI_AS", 932}},
		live: map[string][]definition.Column{
			"dw.shop.products": live("char(12) COLLATE SQL_Latin1_General_CP1_CI_AS", "varchar(40) COLLATE Greek_CI_AS"),
			// SKU carried its source's collation and Label was overridden;
			// now it is the other way round, and Id's NOT NULL is gone.
			"dw.shop.products_old": live("varchar(12) COLLATE Greek_CI_AS", "varchar(40) COLLATE SQL_Latin1_General_CP1_CI_AS"),
		},
		rows: map[string]int64{"dw.shop.products": 5120, "dw.shop.products_old": 5120},
	}
	result := plan.Result(plan.Header{Project: "shop_dw", Environment: "prod", StateSchemaExists: true}, c.inputs(
		pipeline{name: "products", source: "shop", object: "dbo.products", target: "dw.shop.products", strategy: "append", overrides: declared},
		pipeline{name: "products_jp", source: "shop", object: "dbo.products", target: "jp.shop.products", strategy: "full", overrides: declared},
		pipeline{name: "products_new", source: "shop", object: "dbo.products", target: "dw.shop.products_new", strategy: "full", overrides: declared},
		pipeline{name: "products_old", source: "shop", object: "dbo.products", target: "dw.shop.products_old", strategy: "full",
			overrides: declared[1:]},
		pipeline{name: "products_typo", source: "shop", object: "dbo.products", target: "dw.shop.products_typo", strategy: "full",
			overrides: []definition.Override{{Column: "cost", Type: "money"}}},
	))
	golden(t, "column_overrides.json", document(t, result))

	applied, old := result.Pipelines[0], result.Pipelines[3]
	if applied.Outcome != engine.PlanWouldRun || len(applied.DefinitionChanges) != 0 {
		t.Errorf("overrides already applied: %+v", applied)
	}
	var changes []string
	for _, ch := range old.DefinitionChanges {
		changes = append(changes, string(ch.Change)+" "+*ch.Column+" "+*ch.From.Type+" -> "+*ch.To.Type)
	}
	want := []string{
		"nullability_changed Id int -> int",
		"type_changed SKU varchar(12) COLLATE Greek_CI_AS -> char(12) COLLATE SQL_Latin1_General_CP1_CI_AS",
		"type_changed Label varchar(40) COLLATE SQL_Latin1_General_CP1_CI_AS -> varchar(40) COLLATE Greek_CI_AS",
	}
	if strings.Join(changes, "\n") != strings.Join(want, "\n") {
		t.Errorf("changes:\n%s\nwant:\n%s", strings.Join(changes, "\n"), strings.Join(want, "\n"))
	}
	for i, code := range map[int]engine.PipelineErrorCode{1: engine.BlockMultiByteCodePageOverride, 4: engine.BlockOverrideColumnMissing} {
		if p := result.Pipelines[i]; p.Block == nil || p.Block.Code != code {
			t.Errorf("%s: block %+v, want %s", p.Pipeline, p.Block, code)
		}
	}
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

// A plan under a run key: the pipelines that already succeeded under it are
// skipped, naming the earlier run and when it succeeded, whatever their
// source and target hold now; the rest are planned as ever.
func TestPlanUnderARunKey(t *testing.T) {
	const key = "scheduled__2026-12-18T02:00:00+00:00"
	c := catalog{
		// The source of a skipped pipeline is down: it is not asked.
		unreachable: map[string]string{"crm": "MSSQL connection validation failed: Connection timed out to crm-db:1433"},
		columns:     erp,
		databases:   []string{"dw"},
		schemas:     []string{"dw.dim", "dw.log"},
		tables:      []string{"dw.log.notes"},
		managed:     []string{"dw.log.notes"},
		live: map[string][]definition.Column{
			"dw.log.notes": {{Name: "id", Type: "int", Nullable: true}, {Name: "body", Type: "nvarchar(400)", Nullable: true}},
		},
		rows: map[string]int64{"dw.log.notes": 88},
		succeeded: map[string]plan.EarlierSuccess{
			"fact_activity": {RunKey: key, RunID: "0193d2a4-7c1e-7b2a-9f3e-5a6b7c8d9e0f", At: time.Date(2026, 12, 18, 2, 4, 9, 487e6, time.UTC)},
			"stg_orders":    {RunKey: key, RunID: "0193d2a4-7c1e-7b2a-9f3e-5a6b7c8d9e0f", At: time.Date(2026, 12, 18, 2, 11, 53, 0, time.FixedZone("", 3600))},
		},
	}
	result := plan.Result(plan.Header{Project: "finance_dw", Environment: "prod", RunKey: key, StateSchemaExists: true}, c.inputs(
		pipeline{name: "dim_account", source: "erp", object: "dbo.accounts", target: "dw.dim.account", strategy: "full"},
		pipeline{name: "fact_activity", source: "erp", object: "fin.activity", target: "dw.fact.activity", strategy: "group_replace",
			groupBy: []string{"year"}, clusteredIndex: []string{"YEAR", "account id"}},
		pipeline{name: "log_notes", source: "erp", object: "dbo.notes", target: "dw.log.notes", strategy: "append"},
		pipeline{name: "stg_orders", source: "crm", object: "sales.orders", target: "dw.stg.orders", strategy: "append"},
	))
	golden(t, "run_key.json", document(t, result))

	if result.Summary != (engine.PlanSummary{Selected: 4, WouldRun: 2, Skipped: 2}) {
		t.Errorf("summary: %+v", result.Summary)
	}
	activity, orders := result.Pipelines[1], result.Pipelines[3]
	want := `already succeeded in run 0193d2a4-7c1e-7b2a-9f3e-5a6b7c8d9e0f at 2026-12-18T02:04:09Z under the run key "` + key + `"`
	if activity.Outcome != engine.PlanSkipped || activity.Skip == nil || activity.Skip.Code != engine.SkipRunKey || activity.Skip.Message != want {
		t.Errorf("fact_activity: outcome %s, skip %+v, want the message %q", activity.Outcome, activity.Skip, want)
	}
	if activity.Action != nil || activity.Block != nil || activity.FirstRun || activity.Definition != nil || activity.TargetRows != nil ||
		activity.Target != "dw.fact.activity" || activity.Source != "erp" || !reflect.DeepEqual(activity.GroupBy, []string{"year"}) {
		t.Errorf("fact_activity: %+v", activity)
	}
	// The time is said in UTC, and a source that is down does not block a
	// pipeline the run would skip.
	if orders.Outcome != engine.PlanSkipped || orders.Skip == nil || !strings.Contains(orders.Skip.Message, "at 2026-12-18T01:11:53Z") {
		t.Errorf("stg_orders: outcome %s, skip %+v", orders.Outcome, orders.Skip)
	}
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
	want("the result", top, "project", "environment", "full_refresh", "reread", "reread_from", "sweep", "run_key", "state_schema_exists", "summary", "pipelines")
	want("summary", keys(top["summary"]), "selected", "would_run", "blocked", "skipped", "warnings")
	var pipelines []json.RawMessage
	if err := json.Unmarshal(top["pipelines"], &pipelines); err != nil || len(pipelines) != 1 {
		t.Fatalf("pipelines: %s, %v", top["pipelines"], err)
	}
	entry := keys(pipelines[0])
	want("a pipeline", entry, "pipeline", "source", "source_type", "target", "strategy", "group_by", "key", "clustered_index", "outcome", "action",
		"first_run", "grants_lost", "creates_schema", "target_rows", "definition", "definition_changes", "warnings", "block", "skip", "watermark", "sweep", "files",
		"values_statement_ran")
	for _, list := range []string{"group_by", "key", "definition_changes", "warnings"} {
		if string(entry[list]) != "[]" {
			t.Errorf("%s is %s, want []", list, entry[list])
		}
	}

	empty, err := json.Marshal(plan.Result(plan.Header{}, nil))
	if err != nil || !strings.Contains(string(empty), `"pipelines":[]`) {
		t.Errorf("a plan of no pipelines: %s, %v", empty, err)
	}
}

// Oracle table sources: Oracle's names, the types of the spec's mapping
// table, the warning on a NUMBER with no precision, a refused type, and a
// table that cannot be seen.
func TestPlanOfOracleSources(t *testing.T) {
	c := catalog{
		types: map[string]string{"fin": "oracle"},
		columns: map[string][]source.Column{
			"fin:FIN.GL_LINES": {
				{Name: "LINE_ID", Type: "NUMBER", Precision: 12},
				{Name: "ACCOUNT", Type: "VARCHAR2", Length: 20},
				{Name: "AMOUNT", Type: "NUMBER", Unconstrained: true, Nullable: true},
				{Name: "RATE", Type: "FLOAT", Precision: 126, Nullable: true},
				{Name: "BOOKED", Type: "DATE"},
				{Name: "CHANGED_AT", Type: "TIMESTAMP(9)", Scale: 9, Nullable: true},
				{Name: "SEEN_AT", Type: "TIMESTAMP(6) WITH LOCAL TIME ZONE", Scale: 6, Nullable: true},
				{Name: "Free Text", Type: "CLOB", Nullable: true},
			},
			"fin:fin.audit_trail": {
				{Name: "ID", Type: "NUMBER", Precision: 10},
				{Name: "AT", Type: "TIMESTAMP(6) WITH TIME ZONE", Scale: 6},
				{Name: "KEPT_FOR", Type: "INTERVAL YEAR(2) TO MONTH", Precision: 2},
			},
		},
		databases:     []string{"dw"},
		schemas:       []string{"dw.stg"},
		createSchemas: true,
	}
	result := plan.Result(plan.Header{Project: "finance_dw", Environment: "prod", StateSchemaExists: true}, c.inputs(
		pipeline{name: "gl_audit", source: "fin", object: "fin.audit_trail", target: "dw.stg.gl_audit", strategy: "full"},
		pipeline{name: "gl_lines", source: "fin", object: "FIN.GL_LINES", target: "dw.stg.gl_lines", strategy: "full"},
		pipeline{name: "gl_missing", source: "fin", object: "fin.no_such", target: "dw.stg.gl_missing", strategy: "append"},
	))
	golden(t, "oracle_sources.json", document(t, result))

	lines := result.Pipelines[1]
	if len(lines.Warnings) != 1 || lines.Warnings[0].Code != engine.WarnUnconstrainedNumber ||
		lines.Warnings[0].Column == nil || *lines.Warnings[0].Column != "AMOUNT" {
		t.Errorf("gl_lines warnings: %+v, want unconstrained_number on AMOUNT", lines.Warnings)
	}
	if result.Summary.Warnings != 1 {
		t.Errorf("summary: %+v, want one warning", result.Summary)
	}
	if b := result.Pipelines[0].Block; b == nil || b.Code != engine.BlockRefusedType {
		t.Errorf("gl_audit block: %+v, want refused_type", b)
	}
}

// SSAS pipelines: the type each column of the schema block declares gives the
// definition, with a warning on each string no override types. A later run
// shows its changes, and what the server refused keeps its words.
func TestPlanOfSSASPipelines(t *testing.T) {
	no := false
	const refused = `xmla: the server refused the statement: 0xC1180001 Either the user, 'CORP\reader', does not have access to the 'Sales' database, or the database does not exist.`
	c := catalog{
		types: map[string]string{"cube": "ssas", "gone": "ssas", "shut": "ssas"},
		columns: map[string][]source.Column{
			"cube:the query file queries/sales.dax": {
				{Name: "Month", Type: "xsd:long", Nullable: true},
				{Name: "Region", Type: "xsd:string", Nullable: true},
				{Name: "Product Code", Type: "xsd:string", Nullable: true},
				{Name: "Amount", Type: "xsd:decimal", Nullable: true},
				{Name: "Ratio", Type: "xsd:double", Nullable: true},
				{Name: "Closed At", Type: "xsd:dateTime", Nullable: true},
				{Name: "Final", Type: "xsd:boolean", Nullable: true},
			},
			"cube:the query file queries/budget.mdx": {
				{Name: "Year", Type: "xsd:string", Nullable: true},
				{Name: "Amount", Type: "xsd:double", Nullable: true},
			},
			"cube:the query": {
				{Name: "Id", Type: "xsd:long", Nullable: true},
				{Name: "Photo", Type: "xsd:base64Binary", Nullable: true},
			},
		},
		metadataErrors: map[string]string{"gone": refused},
		unreachable:    map[string]string{"shut": "xmla: connect to ssas.corp:2383: connection refused"},
		databases:      []string{"dw"},
		schemas:        []string{"dw.stg"},
		tables:         []string{"dw.stg.budget"},
		managed:        []string{"dw.stg.budget"},
		live: map[string][]definition.Column{"dw.stg.budget": {
			{Name: "Year", Type: "nvarchar(4000)", Nullable: true}, {Name: "Amount", Type: "decimal(19,4)", Nullable: true}}},
		rows:          map[string]int64{"dw.stg.budget": 1200},
		createSchemas: true,
	}
	result := plan.Result(plan.Header{Project: "finance_dw", Environment: "prod", StateSchemaExists: true}, c.inputs(
		pipeline{name: "budget", source: "cube", object: "the query file queries/budget.mdx", query: true, target: "dw.stg.budget", strategy: "full"},
		pipeline{name: "photos", source: "cube", object: "the query", query: true, target: "dw.stg.photos", strategy: "full"},
		pipeline{name: "sales", source: "cube", object: "the query file queries/sales.dax", query: true, target: "dw.stg.sales", strategy: "group_replace",
			groupBy: []string{"month"}, clusteredIndex: []string{"month", "product code"},
			overrides: []definition.Override{{Column: "month", Nullable: &no}, {Column: "product code", Type: "nvarchar(20)"}}},
		pipeline{name: "sales_old", source: "gone", object: "the query", query: true, target: "dw.stg.sales_old", strategy: "full"},
		pipeline{name: "sales_shut", source: "shut", object: "the query", query: true, target: "dw.stg.sales_shut", strategy: "full"},
	))
	golden(t, "ssas_pipelines.json", document(t, result))

	if want := (engine.PlanSummary{Selected: 5, WouldRun: 2, Blocked: 3, Warnings: 2}); result.Summary != want {
		t.Errorf("summary = %+v, want %+v", result.Summary, want)
	}
	for i, code := range map[int]engine.PipelineErrorCode{
		1: engine.BlockRefusedType, 3: engine.BlockSourceMetadataFailed, 4: engine.BlockSourceUnreachable,
	} {
		if b := result.Pipelines[i].Block; b == nil || b.Code != code {
			t.Errorf("%s: block %+v, want %s", result.Pipelines[i].Pipeline, b, code)
		}
	}
	if b := result.Pipelines[3].Block; b != nil && !strings.Contains(b.Message, refused) {
		t.Errorf("the block does not carry the server's code and message: %s", b.Message)
	}
}

// Oracle query pipelines: the DuckDB type of each result column alone gives
// the definition. A string and a DECIMAL(38,10) each carry a warning, which
// a column override silences; an INTERVAL is refused under its DuckDB name.
func TestPlanOfOracleQueries(t *testing.T) {
	no := false
	c := catalog{
		types: map[string]string{"fin": "oracle"},
		columns: map[string][]source.Column{
			"fin:the query": {
				{Name: "ACCOUNT", Type: "VARCHAR"},
				{Name: "LINES", Type: "DECIMAL(38,10)"},
				{Name: "TOTAL", Type: "DECIMAL(38,10)"},
				{Name: "LAST_ID", Type: "BIGINT"},
				{Name: "RATE", Type: "DOUBLE"},
				{Name: "CHANGED_AT", Type: "TIMESTAMP"},
				{Name: "SEEN_AT", Type: "TIMESTAMP WITH TIME ZONE"},
				{Name: "DOC", Type: "JSON"},
				{Name: "DIGEST", Type: "BLOB"},
				{Name: "NOTE", Type: "VARCHAR"},
			},
			"fin:the query file queries/gl_retention.sql": {
				{Name: "ID", Type: "BIGINT"},
				{Name: "KEPT_FOR", Type: "INTERVAL"},
			},
			// A later run: two columns the target has, each with a warning
			// still, and one the query gained.
			"fin:the query file queries/gl_history.sql": {
				{Name: "ACCOUNT", Type: "VARCHAR"},
				{Name: "TOTAL", Type: "DECIMAL(38,10)"},
				{Name: "ADJUSTED", Type: "DECIMAL(38,10)"},
			},
		},
		databases: []string{"dw"},
		schemas:   []string{"dw.stg"},
		tables:    []string{"dw.stg.gl_history"},
		managed:   []string{"dw.stg.gl_history"},
		live: map[string][]definition.Column{"dw.stg.gl_history": {
			{Name: "ACCOUNT", Type: "nvarchar(4000)", Nullable: true}, {Name: "TOTAL", Type: "decimal(38,10)", Nullable: true}}},
		rows:          map[string]int64{"dw.stg.gl_history": 5120},
		createSchemas: true,
	}
	result := plan.Result(plan.Header{Project: "finance_dw", Environment: "prod", StateSchemaExists: true}, c.inputs(
		pipeline{name: "gl_history", source: "fin", object: "the query file queries/gl_history.sql", query: true, target: "dw.stg.gl_history", strategy: "append"},
		pipeline{name: "gl_retention", source: "fin", object: "the query file queries/gl_retention.sql", query: true, target: "dw.stg.gl_retention", strategy: "full"},
		pipeline{name: "gl_totals", source: "fin", object: "the query", query: true, target: "dw.stg.gl_totals", strategy: "full",
			overrides: []definition.Override{{Column: "lines", Type: "bigint"}, {Column: "note", Type: "nvarchar(200)", Nullable: &no}}},
	))
	golden(t, "oracle_queries.json", document(t, result))

	totals := result.Pipelines[2]
	wantColumns := []engine.DefinitionColumn{
		{Column: "ACCOUNT", Type: "nvarchar(4000)", Nullable: true},
		{Column: "LINES", Type: "bigint", Nullable: true},
		{Column: "TOTAL", Type: "decimal(38,10)", Nullable: true},
		{Column: "LAST_ID", Type: "bigint", Nullable: true},
		{Column: "RATE", Type: "float", Nullable: true},
		{Column: "CHANGED_AT", Type: "datetime2(6)", Nullable: true},
		{Column: "SEEN_AT", Type: "datetimeoffset(6)", Nullable: true},
		{Column: "DOC", Type: "nvarchar(max)", Nullable: true},
		{Column: "DIGEST", Type: "varbinary(max)", Nullable: true},
		{Column: "NOTE", Type: "nvarchar(200)", Nullable: false},
	}
	if totals.Outcome != engine.PlanWouldRun || !reflect.DeepEqual(totals.Definition, wantColumns) {
		t.Errorf("gl_totals: outcome %s, block %+v, definition\n got %+v\nwant %+v", totals.Outcome, totals.Block, totals.Definition, wantColumns)
	}
	var warned []string
	for _, w := range totals.Warnings {
		if w.Column == nil || w.Message == "" {
			t.Errorf("a warning without its column or message: %+v", w)
			continue
		}
		warned = append(warned, string(w.Code)+" "+*w.Column)
	}
	if want := []string{"unknown_string_length ACCOUNT", "unconstrained_number TOTAL"}; !reflect.DeepEqual(warned, want) {
		t.Errorf("gl_totals warnings %q, want %q", warned, want)
	}
	if result.Summary.Warnings != 5 || result.Summary.WouldRun != 2 || result.Summary.Blocked != 1 {
		t.Errorf("summary: %+v, want two would run with five warnings, one blocked", result.Summary)
	}
	// A later run carries its columns' warnings as a first run does.
	if history := result.Pipelines[0]; history.FirstRun || len(history.Warnings) != 3 || len(history.DefinitionChanges) != 1 {
		t.Errorf("gl_history: first run %t, %d warnings, %d changes; want a later run with 3 warnings and the added column",
			history.FirstRun, len(history.Warnings), len(history.DefinitionChanges))
	}
	b := result.Pipelines[1].Block
	if b == nil || b.Code != engine.BlockRefusedType || !strings.Contains(b.Message, "column KEPT_FOR is INTERVAL") {
		t.Errorf("gl_retention block: %+v, want refused_type naming KEPT_FOR and INTERVAL", b)
	}
}

// A plan of a full refresh: what it would discard and reload under each
// strategy, the protected pipelines it would skip, and the ones it leaves
// as any run would.
func TestPlanOfAFullRefresh(t *testing.T) {
	nullable := func(name, typ string) definition.Column {
		return definition.Column{Name: name, Type: typ, Nullable: true}
	}
	accounts := []definition.Column{
		nullable("account_id", "int"), nullable("Account Name", "nvarchar(80)"),
		nullable("opened_at", "datetime2(3)"), nullable("active", "bit"),
	}
	c := catalog{
		fullRefresh: true,
		columns:     erp,
		databases:   []string{"dw"},
		schemas:     []string{"dw.dim", "dw.fact", "dw.hist"},
		tables:      []string{"dw.dim.account", "dw.fact.activity", "dw.fact.ledger", "dw.hist.account", "dw.hist.customers", "dw.hist.notes"},
		managed:     []string{"dw.dim.account", "dw.fact.activity", "dw.fact.ledger", "dw.hist.account", "dw.hist.customers", "dw.hist.notes"},
		// fact_ledger was a full pipeline, and hist_customers one too.
		strategy: map[string]string{"dw.fact.ledger": "full", "dw.hist.customers": "full"},
		groupBy:  map[string][]string{"dw.fact.activity": {"Year"}},
		live: map[string][]definition.Column{
			"dw.dim.account": accounts,
			// The amount was narrower and the note is new.
			"dw.fact.activity":  {nullable("Year", "smallint"), nullable("Account Id", "int"), nullable("amount", "decimal(18,2)")},
			"dw.fact.ledger":    accounts,
			"dw.hist.account":   accounts,
			"dw.hist.customers": {nullable("id", "bigint")},
			"dw.hist.notes":     {nullable("id", "int"), nullable("body", "nvarchar(400)")},
		},
		rows: map[string]int64{
			"dw.dim.account": 1204, "dw.fact.activity": 48211973, "dw.fact.ledger": 1,
			"dw.hist.account": 96771405, "dw.hist.customers": 310, "dw.hist.notes": 7,
		},
	}
	result := plan.Result(plan.Header{Project: "finance_dw", Environment: "prod", FullRefresh: true, StateSchemaExists: true}, c.inputs(
		pipeline{name: "dim_account", source: "erp", object: "dbo.accounts", target: "dw.dim.account", strategy: "full"},
		pipeline{name: "fact_activity", source: "erp", object: "fin.activity", target: "dw.fact.activity", strategy: "group_replace", groupBy: []string{"year", "Account Id"}},
		pipeline{name: "fact_ledger", source: "erp", object: "dbo.accounts", target: "dw.fact.ledger", strategy: "append"},
		pipeline{name: "hist_account", source: "erp", object: "dbo.accounts", target: "dw.hist.account", strategy: "append", protected: true},
		pipeline{name: "hist_customers", source: "erp", object: "dbo.customers", target: "dw.hist.customers", strategy: "append", protected: true},
		pipeline{name: "hist_notes", source: "erp", object: "dbo.notes", target: "dw.hist.notes", strategy: "full", protected: true},
		pipeline{name: "new_notes", source: "erp", object: "dbo.notes", target: "dw.dim.notes", strategy: "append", protected: true},
	))
	golden(t, "full_refresh.json", document(t, result))

	if !result.FullRefresh {
		t.Error("the plan does not say it is of a full refresh")
	}
	if s := result.Summary; s.Selected != 7 || s.WouldRun != 4 || s.Skipped != 2 || s.Blocked != 1 {
		t.Errorf("summary: %+v", s)
	}
	by := map[string]engine.PipelinePlan{}
	for _, p := range result.Pipelines {
		by[p.Pipeline] = p
	}
	// The flag changes nothing on a full pipeline.
	if p := by["dim_account"]; *p.Action != engine.ActionTruncateAndSwitch || *p.TargetRows != 1204 {
		t.Errorf("dim_account: %+v", p)
	}
	// Changed grouping columns and a changed definition are both cleared:
	// the table is replaced, and the plan says what that discards.
	if p := by["fact_activity"]; *p.Action != engine.ActionDiscardAndReload || !p.GrantsLost || len(p.DefinitionChanges) != 2 || *p.TargetRows != 48211973 {
		t.Errorf("fact_activity: %+v", p)
	}
	// A changed strategy is cleared, and an unchanged table keeps its
	// identity.
	if p := by["fact_ledger"]; *p.Action != engine.ActionDiscardAndReload || p.GrantsLost || len(p.DefinitionChanges) != 0 || *p.TargetRows != 1 {
		t.Errorf("fact_ledger: %+v", p)
	}
	for _, name := range []string{"hist_account", "hist_notes"} {
		p := by[name]
		if p.Outcome != engine.PlanSkipped || p.Skip == nil || p.Skip.Code != engine.SkipProtected || p.Action != nil || p.TargetRows == nil {
			t.Errorf("%s: %+v", name, p)
		}
	}
	// A protected pipeline blocked by its changed strategy stays blocked.
	if p := by["hist_customers"]; p.Outcome != engine.PlanBlocked || p.Block.Code != engine.BlockStrategyChanged || *p.TargetRows != 310 ||
		!strings.Contains(p.Block.Message, "310 rows") {
		t.Errorf("hist_customers: %+v", p)
	}
	// A protected pipeline's first run is not affected.
	if p := by["new_notes"]; *p.Action != engine.ActionCreateTable || !p.FirstRun {
		t.Errorf("new_notes: %+v", p)
	}
}

// A plan of pipelines that declare a clustered index, or stopped declaring
// one: the key is always shown, a change to it is the last definition
// change, full applies it by replacing the table and append and group
// replace in place, and a key that cannot be built blocks.
func TestPlanOfClusteredIndexes(t *testing.T) {
	nullable := func(name, typ string) definition.Column {
		return definition.Column{Name: name, Type: typ, Nullable: true}
	}
	sales := []source.Column{
		{Name: "MONTH_START", Type: "date"}, {Name: "Region", Type: "nvarchar", Length: 8},
		{Name: "amount", Type: "decimal", Precision: 18, Scale: 2}, {Name: "note", Type: "nvarchar", Length: -1},
	}
	live := []definition.Column{
		nullable("MONTH_START", "date"), nullable("Region", "nvarchar(8)"), nullable("amount", "decimal(18,2)"), nullable("note", "nvarchar(max)"),
	}
	c := catalog{
		columns:   map[string][]source.Column{"erp:dbo.sales": sales},
		databases: []string{"dw"},
		schemas:   []string{"dw.mart"},
		tables:    []string{"dw.mart.kept", "dw.mart.rekeyed", "dw.mart.appended", "dw.mart.heaped", "dw.mart.grown"},
		managed:   []string{"dw.mart.kept", "dw.mart.rekeyed", "dw.mart.appended", "dw.mart.heaped", "dw.mart.grown"},
		live: map[string][]definition.Column{
			"dw.mart.kept": live, "dw.mart.rekeyed": live, "dw.mart.appended": live, "dw.mart.heaped": live,
			"dw.mart.grown": live[:3],
		},
		rows: map[string]int64{"dw.mart.kept": 120, "dw.mart.rekeyed": 4500, "dw.mart.appended": 98000, "dw.mart.heaped": 7, "dw.mart.grown": 31},
		index: map[string][]string{
			"dw.mart.kept": {"MONTH_START", "Region"}, "dw.mart.rekeyed": {"MONTH_START"}, "dw.mart.heaped": {"Region"},
			"dw.mart.grown": {"MONTH_START"},
		},
		groupBy: map[string][]string{"dw.mart.heaped": {"MONTH_START"}},
	}
	p := func(name, strategy string, key ...string) pipeline {
		return pipeline{name: name, source: "erp", object: "dbo.sales", target: "dw.mart." + name, strategy: strategy, clusteredIndex: key}
	}
	heaped := p("heaped", "group_replace")
	heaped.groupBy = []string{"month_start"}
	result := plan.Result(plan.Header{Project: "finance_dw", Environment: "prod", StateSchemaExists: true}, c.inputs(
		p("created", "full", "month_start", "REGION"),
		p("kept", "full", "month_start", "region"),
		p("rekeyed", "full", "region", "month_start"),
		p("appended", "append", "month_start"),
		heaped,
		p("grown", "append", "region"),
		p("refused", "full", "note", "month"),
	))
	golden(t, "clustered_indexes.json", document(t, result))

	entry := map[string]engine.PipelinePlan{}
	for _, e := range result.Pipelines {
		entry[e.Pipeline] = e
	}
	if e := entry["created"]; !e.FirstRun || !reflect.DeepEqual(e.ClusteredIndex, []string{"MONTH_START", "Region"}) || len(e.DefinitionChanges) != 0 {
		t.Errorf("created: %+v", e)
	}
	// The key is outside definition: a definition entry is a column.
	if e := entry["created"]; len(e.Definition) != 4 {
		t.Errorf("created: definition %+v", e.Definition)
	}
	if e := entry["kept"]; *e.Action != engine.ActionTruncateAndSwitch || len(e.DefinitionChanges) != 0 || !reflect.DeepEqual(e.ClusteredIndex, []string{"MONTH_START", "Region"}) {
		t.Errorf("kept: %+v", e)
	}
	if e := entry["rekeyed"]; *e.Action != engine.ActionReplaceTable || !e.GrantsLost || len(e.DefinitionChanges) != 1 {
		t.Errorf("rekeyed: %+v", e)
	}
	if e := entry["appended"]; *e.Action != engine.ActionInsert || e.GrantsLost || len(e.DefinitionChanges) != 1 ||
		e.DefinitionChanges[0].From != nil || e.DefinitionChanges[0].Column != nil {
		t.Errorf("appended: %+v", e)
	}
	if e := entry["heaped"]; *e.Action != engine.ActionReplaceGroups || e.ClusteredIndex != nil || len(e.DefinitionChanges) != 1 || e.DefinitionChanges[0].To != nil {
		t.Errorf("heaped: %+v", e)
	}
	// The index change is last, after the column added in place.
	if e := entry["grown"]; len(e.DefinitionChanges) != 2 || e.DefinitionChanges[1].Change != engine.ChangeClusteredIndexChanged ||
		e.DefinitionChanges[1].Column != nil || e.DefinitionChanges[1].From.Type != nil || e.DefinitionChanges[1].From.Nullable != nil {
		t.Errorf("grown: %+v", e)
	}
	if e := entry["refused"]; e.Block == nil || e.Block.Code != engine.BlockInvalidClusteredIndex || !reflect.DeepEqual(e.ClusteredIndex, []string{"note", "month"}) {
		t.Errorf("refused: %+v", e)
	}
}
