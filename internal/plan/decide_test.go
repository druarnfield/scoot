package plan_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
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

// A source that cannot give its columns blocks the pipeline before anything
// about the target counts, and no definition is derived.
func TestDecideBlocksOnTheSource(t *testing.T) {
	target := plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
	cases := []struct {
		name   string
		source plan.Source
		block  engine.PipelineErrorCode
		says   []string
	}{
		{name: "a source that could not be connected to",
			source: plan.Source{Name: "erp", Object: "dbo.orders", Unreachable: "Connection timed out to erp-db:1433"},
			block:  engine.BlockSourceUnreachable, says: []string{"erp", "Connection timed out to erp-db:1433"}},
		{name: "a source whose metadata could not be read carries the source's error text",
			source: plan.Source{Name: "erp", Object: "dbo.orders", MetadataError: "[229] The SELECT permission was denied"},
			block:  engine.BlockSourceMetadataFailed, says: []string{"erp", "dbo.orders", "[229] The SELECT permission was denied"}},
		{name: "a type scoot cannot carry",
			source: plan.Source{Name: "erp", Object: "dbo.orders", Columns: []source.Column{
				{Name: "id", Type: "int"}, {Name: "moment", Type: "datetimeoffset", Scale: 3}}},
			block: engine.BlockRefusedType, says: []string{"moment", "datetimeoffset(3)", "cast or drop the column in a query"}},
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
		{Name: "Order Id", Type: "bigint", Nullable: true},
		{Name: "amount", Type: "decimal(18,4)", Nullable: true},
		{Name: "note", Type: "nvarchar(max)", Nullable: true},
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
			Target: plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true, TableExists: true, Managed: true,
				Columns: columns(live)}}
	}

	same := plan.Decide(input("full", "Greek_CI_AS", "Greek_CI_AS"))
	if same.Block != nil || same.Action != engine.ActionTruncateAndSwitch || len(same.Changes) != 0 {
		t.Errorf("an unchanged definition: %+v (block %+v)", same, same.Block)
	}

	changed := plan.Decide(input("full", "Latin1_General_CI_AS", "Greek_CI_AS"))
	want := []definition.Change{{Kind: definition.TypeChanged, Column: "code",
		From: &definition.Column{Name: "code", Type: "varchar(8) COLLATE Greek_CI_AS", Nullable: true},
		To:   &definition.Column{Name: "code", Type: "varchar(8) COLLATE Latin1_General_CI_AS", Nullable: true}}}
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
