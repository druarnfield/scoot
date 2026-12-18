package definition_test

import (
	"reflect"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
)

func col(name, typ string, nullable bool) definition.Column {
	return definition.Column{Name: name, Type: typ, Nullable: nullable}
}

func TestALiveTablesDefinitionIsWrittenAsDDLWritesIt(t *testing.T) {
	got := definition.FromLiveTable([]source.Column{
		{Name: "id", Type: "int"},
		{Name: "Name", Type: "nvarchar", Length: 40, Nullable: true},
		{Name: "body", Type: "nvarchar", Length: -1, Nullable: true},
		{Name: "amount", Type: "decimal", Precision: 18, Scale: 4, Nullable: true},
		{Name: "n", Type: "numeric", Precision: 9, Scale: 0, Nullable: true},
		{Name: "at", Type: "datetime2", Scale: 3, Nullable: true},
		{Name: "code", Type: "varchar", Length: 8, Collation: "Latin1_General_CI_AS", Nullable: true},
		{Name: "raw", Type: "varbinary", Length: 16, Nullable: true},
		{Name: "f", Type: "float", Precision: 53, Nullable: true},
		{Name: "d", Type: "date", Precision: 10, Nullable: true},
	})
	want := []definition.Column{
		col("id", "int", false), col("Name", "nvarchar(40)", true), col("body", "nvarchar(max)", true),
		col("amount", "decimal(18,4)", true), col("n", "numeric(9,0)", true), col("at", "datetime2(3)", true),
		col("code", "varchar(8) COLLATE Latin1_General_CI_AS", true), col("raw", "varbinary(16)", true),
		col("f", "float", true), col("d", "date", true),
	}
	if !reflect.DeepEqual(got.Columns, want) {
		t.Errorf("got %+v\nwant %+v", got.Columns, want)
	}
}

func TestChangesMatchColumnsByNameIgnoringCaseAndNeverCountOrder(t *testing.T) {
	live := definition.Definition{Columns: []definition.Column{
		col("ID", "int", true), col("name", "nvarchar(40)", true), col("amount", "decimal(18,4)", true),
	}}
	derived := definition.Definition{Columns: []definition.Column{
		col("Amount", "decimal(18,4)", true), col("id", "int", true), col("NAME", "nvarchar(40)", true),
	}}
	if got := definition.Changes(live, derived); len(got) != 0 {
		t.Errorf("a re-ordered, re-cased definition is no change, got %+v", got)
	}
	if got := definition.Summary(nil); got != "" {
		t.Errorf("the summary of no changes is %q", got)
	}

	// For the switch the load table is laid out as the table is, and filled
	// from the extract's columns by their own names.
	laid, extract := definition.InOrderOf(live, derived)
	if !reflect.DeepEqual(laid, live) || !reflect.DeepEqual(extract, []string{"id", "NAME", "Amount"}) {
		t.Errorf("laid out as %+v from %v", laid, extract)
	}
}

func TestChangesNameEachDifferenceInAFixedOrder(t *testing.T) {
	live := definition.Definition{Columns: []definition.Column{
		col("gone", "bit", true),
		col("id", "int", false),
		col("name", "nvarchar(40)", true),
		col("amount", "decimal(18,4)", false),
		col("at", "datetime2(3)", true),
		col("same", "bigint", true),
	}}
	derived := definition.Definition{Columns: []definition.Column{
		col("new", "smallint", true),
		col("ID", "int", true),
		col("name", "nvarchar(80)", true),
		col("amount", "decimal(18,2)", true),
		col("same", "bigint", true),
		col("at", "datetime2(6)", true),
	}}
	got := definition.Changes(live, derived)
	c := func(kind engine.DefinitionChangeCode, name string, from, to *definition.Column) definition.Change {
		return definition.Change{Kind: kind, Column: name, From: from, To: to}
	}
	want := []definition.Change{
		c(engine.ChangeColumnAdded, "new", nil, &derived.Columns[0]),
		c(engine.ChangeNullabilityChanged, "ID", &live.Columns[1], &derived.Columns[1]),
		c(engine.ChangeTypeChanged, "name", &live.Columns[2], &derived.Columns[2]),
		// The type differs and the nullability with it: one type change.
		c(engine.ChangeTypeChanged, "amount", &live.Columns[3], &derived.Columns[3]),
		c(engine.ChangeTypeChanged, "at", &live.Columns[4], &derived.Columns[5]),
		c(engine.ChangeColumnRemoved, "gone", &live.Columns[0], nil),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	text := "added new smallint NULL; changed ID from int NOT NULL to int NULL; changed name from nvarchar(40) NULL to nvarchar(80) NULL; " +
		"changed amount from decimal(18,4) NOT NULL to decimal(18,2) NULL; changed at from datetime2(3) NULL to datetime2(6) NULL; removed gone bit NULL"
	if got := definition.Summary(got); got != text {
		t.Errorf("summary:\n got %s\nwant %s", got, text)
	}
}

func TestTheSwapStatements(t *testing.T) {
	target := definition.Table{Database: "dw", Schema: "dim", Name: "acc]ount"}
	load := definition.LoadTable(target)
	if got, want := definition.TruncateTable(target), "TRUNCATE TABLE [dw].[dim].[acc]]ount]"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if got, want := definition.SwitchTable(load, target), "ALTER TABLE [dw].[dim].[scoot_load_acc]]ount] SWITCH TO [dw].[dim].[acc]]ount]"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
