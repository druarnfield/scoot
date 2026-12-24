package plan_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

func TestDecide(t *testing.T) {
	there := plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
	with := func(change func(*plan.Target)) plan.Target {
		target := there
		change(&target)
		return target
	}
	cases := []struct {
		name          string
		in            plan.Input
		action        engine.Action
		firstRun      bool
		createsSchema bool
		block         engine.PipelineErrorCode
	}{
		{name: "a first run creates the table",
			in:     plan.Input{Strategy: "full", CreateSchemas: true, Target: there},
			action: engine.ActionCreateTable, firstRun: true},
		{name: "a first run is the same under append",
			in:     plan.Input{Strategy: "append", CreateSchemas: true, Target: there},
			action: engine.ActionCreateTable, firstRun: true},
		{name: "a first run is the same under group replace",
			in:     plan.Input{Strategy: "group_replace", CreateSchemas: true, Target: there},
			action: engine.ActionCreateTable, firstRun: true},
		{name: "a first run creates a missing schema when the environment allows it",
			in:     plan.Input{Strategy: "full", CreateSchemas: true, Target: with(func(t *plan.Target) { t.SchemaExists = false })},
			action: engine.ActionCreateTable, firstRun: true, createsSchema: true},
		{name: "a missing schema blocks when create_schemas is false",
			in:    plan.Input{Strategy: "full", Target: with(func(t *plan.Target) { t.SchemaExists = false })},
			block: engine.BlockMissingSchema},
		{name: "a missing database blocks: scoot never creates one",
			in:    plan.Input{Strategy: "full", CreateSchemas: true, Target: plan.Target{Name: "dw.stg.orders"}},
			block: engine.BlockMissingDatabase},
		{name: "a table scoot did not create blocks",
			in:    plan.Input{Strategy: "full", CreateSchemas: true, Target: with(func(t *plan.Target) { t.TableExists = true })},
			block: engine.BlockTargetNotManaged},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := plan.Decide(c.in)
			if c.block != "" {
				if got.Block == nil || got.Block.Code != c.block || got.Action != "" {
					t.Fatalf("got %+v (block %+v), want the block %s and no action", got, got.Block, c.block)
				}
				if !strings.Contains(got.Block.Message, "dw.stg.orders") {
					t.Errorf("the message does not name the target: %s", got.Block.Message)
				}
				return
			}
			if got.Block != nil {
				t.Fatalf("blocked: %+v", got.Block)
			}
			if got.Action != c.action || got.FirstRun != c.firstRun || got.CreatesSchema != c.createsSchema {
				t.Errorf("got %+v, want action %s, first run %v, creates schema %v", got, c.action, c.firstRun, c.createsSchema)
			}
		})
	}
}

// An SSAS pipeline's definition is derived from the types its statement's
// schema block declares: a string lands as nvarchar(4000) with its warning,
// a type outside the list is refused, and no column is held to the rule for
// a SQL Server query's code-page strings.
func TestDecideDerivesAnSSASPipelineFromItsDeclaredTypes(t *testing.T) {
	target := plan.Target{Name: "dw.stg.sales", DatabaseExists: true, SchemaExists: true}
	src := plan.Source{Name: "cube", Type: "ssas", Object: "the query", Query: true, Columns: []source.Column{
		{Name: "Sales[Month]", Type: "xsd:long"}, {Name: "Sales[Region]", Type: "xsd:string", Collation: "Greek_CI_AS"}, {Name: "[Amount]", Type: "xsd:decimal"},
	}}
	got := plan.Decide(plan.Input{Strategy: "full", CreateSchemas: true, Source: src, Target: target})
	if got.Block != nil || got.Definition == nil {
		t.Fatalf("got %+v (block %+v), want a definition", got, got.Block)
	}
	want := []definition.Column{
		{Name: "Month", Type: "bigint", Nullable: true, SourceType: "xsd:long"}, {Name: "Region", Type: "nvarchar(4000)", Nullable: true, SourceType: "xsd:string"},
		{Name: "Amount", Type: "decimal(19,4)", Nullable: true, SourceType: "xsd:decimal"},
	}
	if !reflect.DeepEqual(got.Definition.Columns, want) {
		t.Errorf("definition:\n got %+v\nwant %+v", got.Definition.Columns, want)
	}
	warnings := got.Definition.Warnings
	if len(warnings) != 1 || warnings[0].Code != engine.WarnUnknownStringLength || warnings[0].Column == nil || *warnings[0].Column != "Region" {
		t.Errorf("warnings: %+v", warnings)
	}

	src.Columns = append(src.Columns, source.Column{Name: "Big", Type: "xsd:unsignedLong"})
	got = plan.Decide(plan.Input{Strategy: "full", CreateSchemas: true, Source: src, Target: target})
	if got.Block == nil || got.Block.Code != engine.BlockRefusedType || !strings.Contains(got.Block.Message, "column Big is xsd:unsignedLong") {
		t.Errorf("got %+v (block %+v), want it refused naming Big", got, got.Block)
	}
}

// The target column names of an SSAS pipeline are decided before anything
// else of its definition. A rename key that matches no column blocks, with
// the server's names to choose from, and so do columns that come to have one
// name, with each one's server name. Only an SSAS source's names are touched.
func TestDecideNamesTheColumnsOfAnSSASPipeline(t *testing.T) {
	columns := []source.Column{
		{Name: "[Measures].[Amount]", Type: "xsd:double"}, {Name: "[Date].[Calendar].[Year].[MEMBER_CAPTION]", Type: "xsd:string"},
		{Name: "Budget[Amount]", Type: "xsd:unsignedLong"},
	}
	decide := func(typ string, rename map[string]string) plan.Decision {
		return plan.Decide(plan.Input{
			Strategy: "full", CreateSchemas: true, Rename: rename,
			Source: plan.Source{Name: "cube", Type: typ, Object: "the query", Query: true, Columns: columns},
			Target: plan.Target{Name: "dw.stg.sales", DatabaseExists: true, SchemaExists: true},
		})
	}
	for name, c := range map[string]struct {
		rename map[string]string
		code   engine.PipelineErrorCode
		says   []string
	}{
		"a collision": {nil, engine.BlockColumnNameCollision,
			[]string{"[Measures].[Amount] and Budget[Amount]", "the column Amount", "alias", "rename"}},
		"a rename key that matches no column": {map[string]string{"Budget[Amuont]": "Budget"}, engine.BlockRenameColumnMissing,
			[]string{"Budget[Amuont]", "[Measures].[Amount], [Date].[Calendar].[Year].[MEMBER_CAPTION], Budget[Amount]"}},
		"a refused type, under its target's name": {map[string]string{"Budget[Amount]": "Planned"}, engine.BlockRefusedType,
			[]string{"column Planned is xsd:unsignedLong"}},
	} {
		got := decide("ssas", c.rename)
		if got.Block == nil || got.Block.Code != c.code || got.Definition != nil {
			t.Errorf("%s: got %+v (block %+v), want %s", name, got, got.Block, c.code)
			continue
		}
		for _, text := range c.says {
			if !strings.Contains(got.Block.Message, text) {
				t.Errorf("%s: the message does not say %q: %s", name, text, got.Block.Message)
			}
		}
	}
	if columns[0].Name != "[Measures].[Amount]" {
		t.Errorf("the caller's columns were renamed: %+v", columns)
	}

	columns = []source.Column{{Name: "[net]", Type: "int"}}
	if got := decide("sqlserver", nil); got.Definition == nil || got.Definition.Columns[0].Name != "[net]" {
		t.Errorf("a SQL Server column's name was changed: %+v", got.Definition)
	}
}

// A source that cannot give its columns blocks the pipeline before anything
// about the target counts, and no definition is derived.
func TestDecideBlocksOnTheSource(t *testing.T) {
	target := plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
	cases := []struct {
		name   string
		source plan.Source
		block  engine.PipelineErrorCode
		says   []string
		never  []string
	}{
		{name: "a source that could not be connected to",
			source: plan.Source{Name: "erp", Object: "dbo.orders", Unreachable: "Connection timed out to erp-db:1433"},
			block:  engine.BlockSourceUnreachable, says: []string{"erp", "Connection timed out to erp-db:1433"}},
		{name: "a source whose metadata could not be read carries the source's error text",
			source: plan.Source{Name: "erp", Object: "dbo.orders", MetadataError: "[229] The SELECT permission was denied"},
			block:  engine.BlockSourceMetadataFailed, says: []string{"erp", "dbo.orders", "[229] The SELECT permission was denied"}},
		{name: "a values statement whose rows cannot be chunk values",
			source: plan.Source{Name: "cube", Type: "ssas", Object: "the query", Query: true, InvalidChunkValues: "it returned no chunk value"},
			block:  engine.BlockInvalidChunkValues, says: []string{"cube", "the query", "it returned no chunk value"}},
		{name: "a type scoot cannot carry",
			source: plan.Source{Name: "erp", Object: "dbo.orders", Columns: []source.Column{
				{Name: "id", Type: "int"}, {Name: "moment", Type: "datetimeoffset", Scale: 3}}},
			block: engine.BlockRefusedType, says: []string{"moment", "datetimeoffset(3)", "cast or drop the column in a query"}},
		{name: "a query with code-page strings names each column and the cast to write",
			source: plan.Source{Name: "erp", Object: "the query", Query: true, Columns: []source.Column{
				{Name: "id", Type: "int"},
				{Name: "Customer Name", Type: "varchar", Length: 40, Collation: "SQL_Latin1_General_CP1_CI_AS"},
				{Name: "code", Type: "char", Length: 3, Collation: "Greek_CI_AS"},
				{Name: "wide", Type: "varchar", Length: 8000, Collation: "Greek_CI_AS"},
				{Name: "long", Type: "varchar", Length: -1, Collation: "Greek_CI_AS"},
				{Name: "body", Type: "text", Collation: "Greek_CI_AS"},
				{Name: "utf", Type: "varchar", Length: 40, Collation: "Latin1_General_100_CI_AS_SC_UTF8"},
				{Name: "uni", Type: "nvarchar", Length: 40, Collation: "Greek_CI_AS"}}},
			block: engine.BlockCodePageStringInQuery, says: []string{
				"column Customer Name is varchar(40) COLLATE SQL_Latin1_General_CP1_CI_AS: write CAST(<expression> AS nvarchar(40)) AS [Customer Name]",
				"column code is char(3) COLLATE Greek_CI_AS: write CAST(<expression> AS nchar(3)) AS [code]",
				"column wide is varchar(8000) COLLATE Greek_CI_AS: write CAST(<expression> AS nvarchar(max)) AS [wide]",
				"column long is varchar(max) COLLATE Greek_CI_AS: write CAST(<expression> AS nvarchar(max)) AS [long]",
				"column body is text COLLATE Greek_CI_AS: write CAST(<expression> AS nvarchar(max)) AS [body]"},
			never: []string{"column id", "column utf", "column uni"}},
		{name: "a refused type in a query is refused as a table's is",
			source: plan.Source{Name: "erp", Object: "the query", Query: true, Columns: []source.Column{
				{Name: "moment", Type: "datetimeoffset", Scale: 3}, {Name: "name", Type: "varchar", Length: 40, Collation: "Greek_CI_AS"}}},
			block: engine.BlockRefusedType, says: []string{"the query", "moment", "datetimeoffset(3)"}},
		{name: "two columns that differ only by case",
			source: plan.Source{Name: "erp", Object: "dbo.orders", Columns: []source.Column{
				{Name: "id", Type: "int"}, {Name: "Total", Type: "int"}, {Name: "total", Type: "int"}}},
			block: engine.BlockInvalidColumnNames, says: []string{"dbo.orders", "Total and total", "differ only by case"}},
		{name: "a column name over 128 characters",
			source: plan.Source{Name: "erp", Object: "dbo.orders", Columns: []source.Column{
				{Name: "id", Type: "int"}, {Name: strings.Repeat("x", 129), Type: "int"}}},
			block: engine.BlockInvalidColumnNames, says: []string{"dbo.orders", "129 characters"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := plan.Decide(plan.Input{Strategy: "full", CreateSchemas: true, Source: c.source, Target: target})
			if got.Block == nil || got.Block.Code != c.block || got.Action != "" || got.FirstRun {
				t.Fatalf("got %+v (block %+v), want the block %s, no action and no first run", got, got.Block, c.block)
			}
			for _, text := range c.says {
				if !strings.Contains(got.Block.Message, text) {
					t.Errorf("the message does not say %q: %s", text, got.Block.Message)
				}
			}
			for _, text := range c.never {
				if strings.Contains(got.Block.Message, text) {
					t.Errorf("the message says %q: %s", text, got.Block.Message)
				}
			}
			if got.Definition != nil {
				t.Errorf("a definition was derived: %+v", got.Definition)
			}
		})
	}
}

func TestDecideDerivesTheDefinitionInTheExtractsOrder(t *testing.T) {
	got := plan.Decide(plan.Input{
		Strategy: "append", CreateSchemas: true,
		Source: plan.Source{Name: "erp", Object: "dbo.orders", Columns: []source.Column{
			{Name: "Order Id", Type: "bigint"},
			{Name: "amount", Type: "decimal", Precision: 18, Scale: 4},
			{Name: "note", Type: "nvarchar", Length: -1},
		}},
		Target: plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true},
	})
	want := &definition.Definition{Columns: []definition.Column{
		{Name: "Order Id", Type: "bigint", Nullable: true, SourceType: "bigint"},
		{Name: "amount", Type: "decimal(18,4)", Nullable: true, SourceType: "decimal(18,4)"},
		{Name: "note", Type: "nvarchar(max)", Nullable: true, SourceType: "nvarchar(max)"},
	}}
	if got.Block != nil || !reflect.DeepEqual(got.Definition, want) {
		t.Errorf("got block %+v, definition %+v; want %+v", got.Block, got.Definition, want)
	}
}

// A managed target is compared with the definition derived now: a changed
// collation on a char or varchar column is a type change, and under full it
// replaces the table.
func TestDecideComparesTheDerivedDefinitionWithTheLiveTable(t *testing.T) {
	columns := func(collation string) []source.Column {
		return []source.Column{
			{Name: "id", Type: "int", Nullable: true},
			{Name: "code", Type: "varchar", Length: 8, Nullable: true, Collation: collation},
			{Name: "title", Type: "nvarchar", Length: 40, Nullable: true, Collation: collation},
		}
	}
	input := func(strategy, source, live string) plan.Input {
		return plan.Input{Strategy: strategy, CreateSchemas: true,
			Source: plan.Source{Name: "erp", Object: "dbo.orders", Columns: columns(source)},
			Target: plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true, TableExists: true, Managed: true, Strategy: strategy,
				Columns: definition.OfLiveTable(columns(live)).Columns}}
	}

	same := plan.Decide(input("full", "Greek_CI_AS", "Greek_CI_AS"))
	if same.Block != nil || same.Action != engine.ActionTruncateAndSwitch || len(same.Changes) != 0 {
		t.Errorf("an unchanged definition: %+v (block %+v)", same, same.Block)
	}

	changed := plan.Decide(input("full", "Latin1_General_CI_AS", "Greek_CI_AS"))
	want := []definition.Change{{Change: engine.ChangeTypeChanged, Column: "code",
		From: &definition.Column{Name: "code", Type: "varchar(8) COLLATE Greek_CI_AS", Nullable: true},
		To:   &definition.Column{Name: "code", Type: "varchar(8) COLLATE Latin1_General_CI_AS", Nullable: true, SourceType: "varchar(8)"}}}
	if changed.Block != nil || changed.Action != engine.ActionReplaceTable || !reflect.DeepEqual(changed.Changes, want) {
		t.Errorf("a changed collation: action %s, block %+v, changes %+v", changed.Action, changed.Block, changed.Changes)
	}

	entry := plan.Entry(input("full", "Latin1_General_CI_AS", "Greek_CI_AS"), changed)
	column, from, to, yes := "code", "varchar(8) COLLATE Greek_CI_AS", "varchar(8) COLLATE Latin1_General_CI_AS", true
	wantEntry := []engine.DefinitionChange{{Change: engine.ChangeTypeChanged, Column: &column,
		From: &engine.DefinitionSide{Type: &from, Nullable: &yes}, To: &engine.DefinitionSide{Type: &to, Nullable: &yes}}}
	if !reflect.DeepEqual(entry.DefinitionChanges, wantEntry) {
		t.Errorf("the plan's definition changes: %+v", entry.DefinitionChanges)
	}
	if entry.FirstRun || entry.Definition != nil {
		t.Errorf("a later run shows a whole definition: %+v", entry)
	}
}

// managed is a managed target that holds rows, with the live table's
// columns.
func managed(rows int64, columns ...definition.Column) plan.Target {
	return plan.Target{
		Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true, TableExists: true, Managed: true,
		Columns: columns, Rows: &rows,
	}
}

// lastRun is a managed target whose last successful pipeline run was of a
// strategy, without grouping columns.
func lastRun(strategy string, target plan.Target) plan.Target {
	target.Strategy = strategy
	return target
}

func extract(columns ...source.Column) plan.Source {
	return plan.Source{Name: "erp", Object: "dbo.orders", Columns: columns}
}

func changeCodes(d plan.Decision) []string {
	var out []string
	for _, c := range d.Changes {
		out = append(out, string(c.Change)+" "+c.Column)
	}
	return out
}

// A later run of an append or group replace pipeline changes its target in
// place, so only a column added at the source can be applied.
func TestDecideALaterRunThatChangesTheTargetInPlace(t *testing.T) {
	id := definition.Column{Name: "id", Type: "int", Nullable: true}
	name := definition.Column{Name: "name", Type: "nvarchar(20)", Nullable: true}
	srcID := source.Column{Name: "id", Type: "int"}
	srcName := source.Column{Name: "name", Type: "nvarchar", Length: 20}

	t.Run("an unchanged definition inserts", func(t *testing.T) {
		got := plan.Decide(plan.Input{Strategy: "append", Source: extract(srcID, srcName), Target: lastRun("append", managed(5, id, name))})
		if got.Block != nil || got.Action != engine.ActionInsert || got.FirstRun || len(got.Changes) != 0 {
			t.Errorf("got %+v (block %+v)", got, got.Block)
		}
	})
	t.Run("columns match by name ignoring case, and their order never counts", func(t *testing.T) {
		got := plan.Decide(plan.Input{Strategy: "append",
			Source: extract(source.Column{Name: "NAME", Type: "nvarchar", Length: 20}, source.Column{Name: "Id", Type: "int"}),
			Target: lastRun("append", managed(5, id, name))})
		if got.Block != nil || got.Action != engine.ActionInsert || len(got.Changes) != 0 {
			t.Errorf("got %+v (block %+v)", got, got.Block)
		}
	})
	t.Run("a column added at the source is added in place", func(t *testing.T) {
		for strategy, action := range map[string]engine.Action{"append": engine.ActionInsert, "group_replace": engine.ActionReplaceGroups} {
			got := plan.Decide(plan.Input{Strategy: strategy,
				Source: extract(srcID, source.Column{Name: "placed_at", Type: "datetime2", Scale: 3}, srcName),
				Target: lastRun(strategy, managed(5, id, name))})
			if got.Block != nil || got.Action != action {
				t.Fatalf("%s: got %+v (block %+v)", strategy, got, got.Block)
			}
			if codes := changeCodes(got); !reflect.DeepEqual(codes, []string{"column_added placed_at"}) {
				t.Errorf("%s: changes %v", strategy, codes)
			}
			c := got.Changes[0]
			if c.From != nil || c.To == nil || *c.To != (definition.Column{Name: "placed_at", Type: "datetime2(3)", Nullable: true, SourceType: "datetime2(3)"}) {
				t.Errorf("%s: the change is from %+v to %+v", strategy, c.From, c.To)
			}
		}
	})

	blocks := []struct {
		name    string
		source  plan.Source
		target  plan.Target
		changes []string
		says    []string
		// overrides are the pipeline's column overrides, when it has any.
		overrides []definition.Override
	}{
		// A column added in place is nullable, since the rows the table
		// holds are given NULL: one declared NOT NULL cannot be added so.
		{name: "an added column declared NOT NULL",
			source: extract(srcID, srcName, source.Column{Name: "extra", Type: "bit"}), target: managed(2, id, name),
			overrides: []definition.Override{{Column: "extra", Nullable: new(bool)}},
			changes:   []string{"column_added extra"},
			says:      []string{"extra", "bit NOT NULL", "added in place is nullable", "--full-refresh", "2 rows"}},
		{name: "a removed column",
			source: extract(srcID), target: managed(1234567, id, name),
			changes: []string{"column_removed name"},
			says:    []string{"name", "removed", "--full-refresh", "1,234,567 rows"}},
		{name: "a changed type",
			source: extract(source.Column{Name: "id", Type: "bigint"}, srcName), target: managed(1, id, name),
			changes: []string{"type_changed id"},
			says:    []string{"id", "int", "bigint", "--full-refresh", "1 row"}},
		{name: "a changed length",
			source: extract(srcID, source.Column{Name: "name", Type: "nvarchar", Length: 40}), target: managed(0, id, name),
			changes: []string{"type_changed name"},
			says:    []string{"nvarchar(20)", "nvarchar(40)", "--full-refresh"}},
		{name: "a changed precision",
			source:  extract(source.Column{Name: "amount", Type: "decimal", Precision: 18, Scale: 4}),
			target:  managed(2, definition.Column{Name: "amount", Type: "decimal(18,2)", Nullable: true}),
			changes: []string{"type_changed amount"},
			says:    []string{"decimal(18,2)", "decimal(18,4)"}},
		{name: "a changed nullability",
			source: extract(srcID, srcName), target: managed(2, definition.Column{Name: "id", Type: "int"}, name),
			changes: []string{"nullability_changed id"},
			says:    []string{"id", "NOT NULL", "--full-refresh"}},
		{name: "an added column does not excuse a removed one",
			source: extract(srcID, source.Column{Name: "extra", Type: "bit"}), target: managed(2, id, name),
			changes: []string{"column_added extra", "column_removed name"},
			says:    []string{"name", "removed"}},
	}
	for _, c := range blocks {
		for _, strategy := range []string{"append", "group_replace"} {
			t.Run(c.name+" blocks under "+strategy, func(t *testing.T) {
				got := plan.Decide(plan.Input{Strategy: strategy, Source: c.source, Target: lastRun(strategy, c.target), Overrides: c.overrides})
				if got.Block == nil || got.Block.Code != engine.BlockDefinitionChangeNeedsFullRefresh || got.Action != "" {
					t.Fatalf("got %+v (block %+v), want definition_change_needs_full_refresh", got, got.Block)
				}
				if codes := changeCodes(got); !reflect.DeepEqual(codes, c.changes) {
					t.Errorf("changes %v, want %v", codes, c.changes)
				}
				for _, text := range append(c.says, "dw.stg.orders") {
					if !strings.Contains(got.Block.Message, text) {
						t.Errorf("the message does not say %q: %s", text, got.Block.Message)
					}
				}
			})
		}
	}
}

// A grouping column must be a column of the extract and must not land as a
// max type, on a first run as on any other. Nothing else is refused.
func TestDecideRefusesAGroupingColumnThatIsMissingOrAMaxType(t *testing.T) {
	period := source.Column{Name: "Period", Type: "int", Nullable: true}
	region := source.Column{Name: "region", Type: "nvarchar", Length: 8, Nullable: true}
	note := source.Column{Name: "Note", Type: "nvarchar", Length: -1, Nullable: true}
	first := plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
	later := managed(5,
		definition.Column{Name: "Period", Type: "int", Nullable: true},
		definition.Column{Name: "region", Type: "nvarchar(8)", Nullable: true},
		definition.Column{Name: "Note", Type: "nvarchar(max)", Nullable: true})
	later.Strategy, later.GroupBy = "group_replace", []string{"Period"}

	for name, target := range map[string]plan.Target{"a first run": first, "a later run": later} {
		t.Run("a missing column on "+name, func(t *testing.T) {
			got := plan.Decide(plan.Input{Pipeline: "orders", Strategy: "group_replace", GroupBy: []string{"period", "Month"},
				Source: extract(period, region, note), Target: target})
			if got.Block == nil || got.Block.Code != engine.BlockInvalidGroupBy || got.Action != "" {
				t.Fatalf("got %+v (block %+v), want invalid_group_by", got, got.Block)
			}
			if msg := got.Block.Message; !strings.Contains(msg, "Month") || !strings.Contains(msg, "dbo.orders") || strings.Contains(msg, "eriod") {
				t.Errorf("the message does not name the missing column, and only it: %s", msg)
			}
		})
		t.Run("a max type on "+name, func(t *testing.T) {
			got := plan.Decide(plan.Input{Pipeline: "orders", Strategy: "group_replace", GroupBy: []string{"period", "NOTE"},
				Source: extract(period, region, note), Target: target})
			if got.Block == nil || got.Block.Code != engine.BlockInvalidGroupBy || got.Action != "" {
				t.Fatalf("got %+v (block %+v), want invalid_group_by", got, got.Block)
			}
			// The column is named in the extract's spelling.
			if msg := got.Block.Message; !strings.Contains(msg, "Note") || !strings.Contains(msg, "nvarchar(max)") {
				t.Errorf("the message does not name the column and its type: %s", msg)
			}
		})
		t.Run("a nullable column in another case is fine on "+name, func(t *testing.T) {
			got := plan.Decide(plan.Input{Pipeline: "orders", Strategy: "group_replace", GroupBy: []string{"PERIOD"},
				Source: extract(period, region, note), Target: target})
			if got.Block != nil || got.Action == "" {
				t.Errorf("got %+v (block %+v)", got, got.Block)
			}
		})
	}
	// A pipeline of another strategy has no grouping columns to refuse.
	got := plan.Decide(plan.Input{Strategy: "append", GroupBy: []string{"nope"}, Source: extract(period), Target: first})
	if got.Block != nil {
		t.Errorf("an append pipeline was blocked: %+v", got.Block)
	}
}

// A pipeline whose strategy or grouping columns differ from those of its
// target's last successful pipeline run is stopped before it touches the
// target. Grouping columns are compared as sets, ignoring case and order.
func TestDecideGuardsAChangedStrategyOrGroupingColumns(t *testing.T) {
	period := source.Column{Name: "Period", Type: "int", Nullable: true}
	region := source.Column{Name: "region", Type: "nvarchar", Length: 8, Nullable: true}
	target := func(strategy string, groupBy ...string) plan.Target {
		t := managed(1500,
			definition.Column{Name: "Period", Type: "int", Nullable: true},
			definition.Column{Name: "region", Type: "nvarchar(8)", Nullable: true})
		t.Strategy, t.GroupBy = strategy, groupBy
		return t
	}
	decide := func(strategy string, groupBy []string, target plan.Target) plan.Decision {
		return plan.Decide(plan.Input{Pipeline: "orders", Strategy: strategy, GroupBy: groupBy, Source: extract(period, region), Target: target})
	}

	changed := []struct {
		name     string
		strategy string
		groupBy  []string
		target   plan.Target
		code     engine.PipelineErrorCode
		says     []string
	}{
		{"append became group replace", "group_replace", []string{"Period"}, target("append"),
			engine.BlockStrategyChanged, []string{"append", "group_replace"}},
		{"group replace became append", "append", nil, target("group_replace", "Period"),
			engine.BlockStrategyChanged, []string{"append", "group_replace"}},
		{"full became append", "append", nil, target("full"),
			engine.BlockStrategyChanged, []string{"full", "append"}},
		{"append became full", "full", nil, target("append"),
			engine.BlockStrategyChanged, []string{"full", "append"}},
		{"a grouping column was added", "group_replace", []string{"Period", "region"}, target("group_replace", "Period"),
			engine.BlockGroupByChanged, []string{"Period, region", "Period"}},
		{"a grouping column was removed", "group_replace", []string{"region"}, target("group_replace", "Period", "region"),
			engine.BlockGroupByChanged, []string{"region", "Period, region"}},
		{"a grouping column was swapped", "group_replace", []string{"region"}, target("group_replace", "Period"),
			engine.BlockGroupByChanged, []string{"region", "Period"}},
	}
	for _, c := range changed {
		t.Run(c.name, func(t *testing.T) {
			got := decide(c.strategy, c.groupBy, c.target)
			if got.Block == nil || got.Block.Code != c.code || got.Action != "" {
				t.Fatalf("got %+v (block %+v), want %s", got, got.Block, c.code)
			}
			for _, text := range append(c.says, "--full-refresh", "1,500 rows", "dw.stg.orders") {
				if !strings.Contains(got.Block.Message, text) {
					t.Errorf("the message does not say %q: %s", text, got.Block.Message)
				}
			}
		})
	}

	same := []struct {
		name     string
		strategy string
		groupBy  []string
		target   plan.Target
		action   engine.Action
	}{
		{"the same columns", "group_replace", []string{"Period", "region"}, target("group_replace", "Period", "region"), engine.ActionReplaceGroups},
		{"re-ordered", "group_replace", []string{"region", "Period"}, target("group_replace", "Period", "region"), engine.ActionReplaceGroups},
		{"re-cased", "group_replace", []string{"PERIOD", "Region"}, target("group_replace", "Period", "region"), engine.ActionReplaceGroups},
		{"append still", "append", nil, target("append"), engine.ActionInsert},
		{"full still", "full", nil, target("full"), engine.ActionTruncateAndSwitch},
	}
	for _, c := range same {
		t.Run(c.name+" is no change", func(t *testing.T) {
			got := decide(c.strategy, c.groupBy, c.target)
			if got.Block != nil || got.Action != c.action {
				t.Errorf("got %+v (block %+v), want %s", got, got.Block, c.action)
			}
		})
	}
}

// A table's code-page strings are read through a cast scoot writes, and a
// query's _UTF8 strings arrive as text: neither is refused, and both carry
// their collation.
func TestDecideCarriesCodePageStringsOfATableAndUTF8StringsOfAQuery(t *testing.T) {
	target := plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
	for name, src := range map[string]plan.Source{
		"table": {Name: "erp", Object: "dbo.orders", Columns: []source.Column{{Name: "name", Type: "varchar", Length: 40, Collation: "Greek_CI_AS"}}},
		"query": {Name: "erp", Object: "the query", Query: true, Columns: []source.Column{{Name: "name", Type: "varchar", Length: 40, Collation: "Greek_100_CI_AS_SC_UTF8"}}},
	} {
		got := plan.Decide(plan.Input{Strategy: "full", CreateSchemas: true, Source: src, Target: target})
		if got.Block != nil || got.Action != engine.ActionCreateTable {
			t.Fatalf("%s: got %+v (block %+v), want a first run", name, got, got.Block)
		}
		if want := "varchar(40) COLLATE " + src.Columns[0].Collation; got.Definition.Columns[0].Type != want {
			t.Errorf("%s: the column is %s, want %s", name, got.Definition.Columns[0].Type, want)
		}
	}
}

// The code-page check is of SQL Server's types and collations: an Oracle
// query's string, which has no SQL Server collation, is not blocked by it.
func TestDecideLeavesTheCodePageCheckOffAnOracleQuery(t *testing.T) {
	got := plan.Decide(plan.Input{Strategy: "full", CreateSchemas: true,
		Source: plan.Source{Name: "ledger", Type: project.SourceOracle, Object: "the query", Query: true, Columns: []source.Column{
			{Name: "ID", Type: "BIGINT", Nullable: true}, {Name: "CODE", Type: "VARCHAR", Nullable: true}}},
		Target: plan.Target{Name: "dw.stg.codes", DatabaseExists: true, SchemaExists: true}})
	if got.Block != nil || got.Action != engine.ActionCreateTable {
		t.Errorf("got %+v (block %+v), want a first run", got, got.Block)
	}
}

// An Oracle table's columns are ALL_TAB_COLUMNS' and an Oracle query's are
// DuckDB's: the same type name is read by the mapping of its own kind.
func TestDecideMapsAnOracleQueryByDuckDBTypesAndAnOracleTableByOracles(t *testing.T) {
	decide := func(query bool, typ string) plan.Decision {
		return plan.Decide(plan.Input{Strategy: "full", CreateSchemas: true,
			Source: plan.Source{Name: "ledger", Type: project.SourceOracle, Object: "it", Query: query, Columns: []source.Column{{Name: "C", Type: typ}}},
			Target: plan.Target{Name: "dw.stg.c", DatabaseExists: true, SchemaExists: true}})
	}
	// FLOAT is Oracle's decimal float in a table and DuckDB's single in a
	// query; a table's DATE has no DuckDB TIMESTAMP's fraction.
	for _, c := range []struct {
		query     bool
		typ, want string
	}{
		{false, "FLOAT", "float"}, {true, "FLOAT", "real"},
		{false, "BLOB", "varbinary(max)"}, {true, "TIMESTAMP", "datetime2(6)"},
	} {
		got := decide(c.query, c.typ)
		if got.Block != nil || got.Definition.Columns[0].Type != c.want {
			t.Errorf("query %v, %s: block %+v, definition %+v, want %s", c.query, c.typ, got.Block, got.Definition, c.want)
		}
	}
	for _, c := range []struct {
		query bool
		typ   string
	}{{false, "VARCHAR"}, {false, "TIMESTAMP_NS"}, {true, "VARCHAR2"}, {true, "DATE"}, {true, "INTERVAL DAY TO SECOND"}, {true, "XMLTYPE"}, {true, "TIMESTAMP_NS"}} {
		got := decide(c.query, c.typ)
		if got.Block == nil || got.Block.Code != engine.BlockRefusedType || !strings.Contains(got.Block.Message, "column C is "+c.typ) {
			t.Errorf("query %v, %s: got %+v (block %+v), want refused_type naming the type", c.query, c.typ, got, got.Block)
		}
	}
}
