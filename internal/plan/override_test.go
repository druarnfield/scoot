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

const cp1252 = "SQL_Latin1_General_CP1_CI_AS"

func no() *bool { b := false; return &b }

// in is a database with a default collation and its code page.
func in(collation string, codePage int, target plan.Target) plan.Target {
	target.Collation, target.CodePage = collation, codePage
	return target
}

var firstRun = plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}

func written(d plan.Decision) []string {
	if d.Definition == nil {
		return nil
	}
	out := make([]string, len(d.Definition.Columns))
	for i, c := range d.Definition.Columns {
		out[i] = c.Name + " " + c.Written()
	}
	return out
}

// The step 1 spec, section 5 "Column overrides": the target column is what
// the pipeline declares, in the extract's spelling, and only the listed
// columns change.
func TestDecideAppliesColumnOverridesToTheDerivedDefinition(t *testing.T) {
	got := plan.Decide(plan.Input{
		Strategy: "full", CreateSchemas: true,
		Overrides: []definition.Override{
			{Column: "ORDER ID", Nullable: no()},
			{Column: "Amount", Type: "decimal(10,2)"},
			{Column: "code", Type: "varchar(8)", Nullable: no()},
		},
		Source: extract(
			source.Column{Name: "Order Id", Type: "bigint"},
			source.Column{Name: "amount", Type: "decimal", Precision: 18, Scale: 4},
			source.Column{Name: "code", Type: "varchar", Length: 8, Collation: "Greek_CI_AS"},
			source.Column{Name: "kept", Type: "varchar", Length: 8, Collation: "Greek_CI_AS"},
		),
		Target: in(cp1252, 1252, firstRun),
	})
	want := []string{"Order Id bigint NOT NULL", "amount decimal(10,2)", "code varchar(8) NOT NULL", "kept varchar(8) COLLATE Greek_CI_AS"}
	if got.Block != nil || got.Action != engine.ActionCreateTable || !reflect.DeepEqual(written(got), want) {
		t.Errorf("got action %s, block %+v, definition %q; want %q", got.Action, got.Block, written(got), want)
	}
}

func TestDecideBlocksOnColumnOverrides(t *testing.T) {
	strings8 := extract(
		source.Column{Name: "id", Type: "int"},
		source.Column{Name: "code", Type: "nvarchar", Length: 8},
		source.Column{Name: "Body", Type: "nvarchar", Length: -1},
		source.Column{Name: "kept", Type: "varchar", Length: 8, Collation: "Japanese_CI_AS"},
	)
	cases := []struct {
		name      string
		overrides []definition.Override
		source    plan.Source
		target    plan.Target
		block     engine.PipelineErrorCode
		says      []string
	}{
		{name: "an override of a column the extract lacks",
			overrides: []definition.Override{{Column: "ID", Type: "bigint"}, {Column: "Total", Type: "int"}},
			source:    strings8, target: in(cp1252, 1252, firstRun),
			block: engine.BlockOverrideColumnMissing, says: []string{"Total", "dbo.orders", "columns does not rename"}},
		{name: "an override does not lift a refused datetimeoffset",
			overrides: []definition.Override{{Column: "moment", Type: "datetime2(3)"}},
			source:    extract(source.Column{Name: "moment", Type: "datetimeoffset", Scale: 3}), target: in(cp1252, 1252, firstRun),
			block: engine.BlockRefusedType, says: []string{"moment", "datetimeoffset(3)"}},
		{name: "an override does not lift a type refused in an Oracle query's result",
			overrides: []definition.Override{{Column: "kept_for", Type: "nvarchar(40)"}},
			source: plan.Source{Name: "fin", Type: "oracle", Object: "the query", Query: true,
				Columns: []source.Column{{Name: "KEPT_FOR", Type: "INTERVAL"}}},
			target: in(cp1252, 1252, firstRun),
			block:  engine.BlockRefusedType, says: []string{"KEPT_FOR", "INTERVAL"}},
		{name: "a char or varchar override where the database's default code page is multi-byte",
			overrides: []definition.Override{{Column: "CODE", Type: "char(8)"}, {Column: "body", Type: "varchar(max)"}, {Column: "id", Type: "bigint"}},
			source:    strings8, target: in("Japanese_CI_AS", 932, firstRun),
			block: engine.BlockMultiByteCodePageOverride,
			says:  []string{"code (char(8))", "Body (varchar(max))", "Japanese_CI_AS", "932", "nchar", "nvarchar", "dw.stg.orders"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := plan.Decide(plan.Input{Strategy: "full", CreateSchemas: true, Overrides: c.overrides, Source: c.source, Target: c.target})
			if got.Block == nil || got.Block.Code != c.block || got.Action != "" {
				t.Fatalf("got %+v (block %+v), want the block %s", got, got.Block, c.block)
			}
			for _, text := range c.says {
				if !strings.Contains(got.Block.Message, text) {
					t.Errorf("the message does not say %q: %s", text, got.Block.Message)
				}
			}
		})
	}

	for _, codePage := range []int{932, 936, 949, 950, 65001} {
		got := plan.Decide(plan.Input{Strategy: "full", CreateSchemas: true,
			Overrides: []definition.Override{{Column: "code", Type: "varchar(8)"}},
			Source:    strings8, Target: in("Some_Collation", codePage, firstRun)})
		if got.Block == nil || got.Block.Code != engine.BlockMultiByteCodePageOverride {
			t.Errorf("code page %d: got %+v (block %+v)", codePage, got, got.Block)
		}
	}

	// Unicode overrides, an override of nullability alone and a column
	// carrying its source's collation are not char or varchar overrides.
	free := plan.Decide(plan.Input{Strategy: "full", CreateSchemas: true,
		Overrides: []definition.Override{{Column: "code", Type: "nchar(8)"}, {Column: "body", Type: "nvarchar(100)"}, {Column: "kept", Nullable: no()}},
		Source:    strings8, Target: in("Japanese_CI_AS", 932, firstRun)})
	want := []string{"id int", "code nchar(8)", "Body nvarchar(100)", "kept varchar(8) COLLATE Japanese_CI_AS NOT NULL"}
	if free.Block != nil || !reflect.DeepEqual(written(free), want) {
		t.Errorf("in a multi-byte database: block %+v, definition %q; want %q", free.Block, written(free), want)
	}
}

// Section 5 "Collation": an override that replaces a carried collation, or
// is removed, is a type change; one whose column already has the database's
// default collation is none. A change of nullability alone is its own code.
func TestDecideComparesAnOverriddenColumnInTheDatabaseDefaultCollation(t *testing.T) {
	src := extract(
		source.Column{Name: "id", Type: "int"},
		source.Column{Name: "code", Type: "varchar", Length: 8, Collation: "Greek_CI_AS"},
	)
	// The live table was last loaded by the same strategy, so only its
	// columns can differ.
	live := func(strategy, collation string) plan.Target {
		return in(cp1252, 1252, lastRun(strategy, managed(7,
			definition.Column{Name: "id", Type: "int", Nullable: true},
			definition.Column{Name: "code", Type: "varchar(8) COLLATE " + collation, Nullable: true})))
	}
	override := []definition.Override{{Column: "code", Type: "varchar(8)"}}

	same := plan.Decide(plan.Input{Strategy: "append", Overrides: override, Source: src, Target: live("append", cp1252)})
	if same.Block != nil || same.Action != engine.ActionInsert || len(same.Changes) != 0 {
		t.Errorf("an override already applied: %+v (block %+v)", same, same.Block)
	}

	added := plan.Decide(plan.Input{Strategy: "full", Overrides: override, Source: src, Target: live("full", "Greek_CI_AS")})
	if added.Block != nil || added.Action != engine.ActionReplaceTable || !reflect.DeepEqual(changeCodes(added), []string{"type_changed code"}) {
		t.Fatalf("an override added over a carried collation: %+v (block %+v)", added, added.Block)
	}
	if from, to := added.Changes[0].From.Type, added.Changes[0].To.Type; from != "varchar(8) COLLATE Greek_CI_AS" || to != "varchar(8) COLLATE "+cp1252 {
		t.Errorf("the change is from %s to %s", from, to)
	}
	// The definition itself stays plain: that is what the DDL writes.
	if got := written(added)[1]; got != "code varchar(8)" {
		t.Errorf("the definition's column: %s", got)
	}

	removed := plan.Decide(plan.Input{Strategy: "append", Source: src, Target: live("append", cp1252)})
	if removed.Block == nil || removed.Block.Code != engine.BlockDefinitionChangeNeedsFullRefresh ||
		!reflect.DeepEqual(changeCodes(removed), []string{"type_changed code"}) {
		t.Errorf("an override removed: %+v (block %+v)", removed, removed.Block)
	}

	notNull := plan.Decide(plan.Input{Strategy: "full", Source: src, Target: live("full", "Greek_CI_AS"),
		Overrides: []definition.Override{{Column: "ID", Nullable: no()}}})
	if notNull.Block != nil || notNull.Action != engine.ActionReplaceTable || !reflect.DeepEqual(changeCodes(notNull), []string{"nullability_changed id"}) {
		t.Errorf("a change of nullability alone: %+v (block %+v)", notNull, notNull.Block)
	}
}
