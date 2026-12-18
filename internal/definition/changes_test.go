package definition_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
)

func col(name, typ string, nullable bool) definition.Column {
	return definition.Column{Name: name, Type: typ, Nullable: nullable}
}

func TestChangesMatchColumnsByNameIgnoringCaseAndNeverCountOrder(t *testing.T) {
	live := definition.Definition{Columns: []definition.Column{
		col("ID", "int", true), col("name", "nvarchar(40)", true), col("amount", "decimal(18,4)", true),
	}}
	derived := definition.Definition{Columns: []definition.Column{
		col("Amount", "decimal(18,4)", true), col("id", "int", true), col("NAME", "nvarchar(40)", true),
	}}
	if got := definition.Compare(live, derived); len(got) != 0 {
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
	got := definition.Compare(live, derived)
	var kinds []string
	for _, change := range got {
		kinds = append(kinds, string(change.Change)+" "+change.Column)
	}
	if got, want := strings.Join(kinds, ", "), "column_added new, nullability_changed ID, type_changed name, type_changed amount, type_changed at, column_removed gone"; got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	text := "added column new smallint; changed column ID from int NOT NULL to int; changed column name from nvarchar(40) to nvarchar(80); " +
		"changed column amount from decimal(18,4) NOT NULL to decimal(18,2); changed column at from datetime2(3) to datetime2(6); removed column gone bit"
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
