package definition_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/source"
)

func TestASQLServerTableGivesItsOwnTypesAllNullableInOrder(t *testing.T) {
	got, err := definition.FromSQLServerTable([]source.Column{
		{Name: "id", Type: "int", Nullable: false},
		{Name: "tiny", Type: "tinyint"},
		{Name: "small", Type: "smallint"},
		{Name: "big", Type: "bigint"},
		{Name: "Name", Type: "nvarchar", Length: 40, Collation: "Latin1_General_CI_AS"},
		{Name: "notes", Type: "nvarchar", Length: -1},
		{Name: "amount", Type: "decimal", Precision: 18, Scale: 4},
		{Name: "ratio", Type: "numeric", Precision: 9, Scale: 0},
		{Name: "at", Type: "datetime2", Scale: 6},
		{Name: "on_the_second", Type: "datetime2", Scale: 0},
		{Name: "flag", Type: "bit", Nullable: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []definition.Column{
		{Name: "id", Type: "int", Nullable: true},
		{Name: "tiny", Type: "tinyint", Nullable: true},
		{Name: "small", Type: "smallint", Nullable: true},
		{Name: "big", Type: "bigint", Nullable: true},
		{Name: "Name", Type: "nvarchar(40)", Nullable: true},
		{Name: "notes", Type: "nvarchar(max)", Nullable: true},
		{Name: "amount", Type: "decimal(18,4)", Nullable: true},
		{Name: "ratio", Type: "numeric(9,0)", Nullable: true},
		{Name: "at", Type: "datetime2(6)", Nullable: true},
		{Name: "on_the_second", Type: "datetime2(0)", Nullable: true},
		{Name: "flag", Type: "bit", Nullable: true},
	}
	if len(got.Columns) != len(want) {
		t.Fatalf("%d columns, want %d", len(got.Columns), len(want))
	}
	for i := range want {
		if got.Columns[i] != want[i] {
			t.Errorf("column %d = %+v, want %+v", i, got.Columns[i], want[i])
		}
	}
}

func TestATypeScootCannotCarryIsRefusedNamingTheColumn(t *testing.T) {
	_, err := definition.FromSQLServerTable([]source.Column{
		{Name: "id", Type: "int"},
		{Name: "moment", Type: "datetimeoffset", Scale: 7},
		{Name: "shape", Type: "geometry"},
	})
	var refused *definition.RefusedTypes
	if !errors.As(err, &refused) {
		t.Fatalf("error is %v, want refused types", err)
	}
	for _, want := range []string{"moment", "datetimeoffset", "shape", "geometry"} {
		if !strings.Contains(refused.Error(), want) {
			t.Errorf("the message does not name %s: %s", want, refused)
		}
	}
}

func TestCreateTableIsABareHeapWithBracketedNames(t *testing.T) {
	def := definition.Definition{Columns: []definition.Column{
		{Name: "id", Type: "int", Nullable: true},
		{Name: "Order Date", Type: "datetime2(3)", Nullable: true},
		{Name: "odd]name", Type: "nvarchar(10)", Nullable: false},
	}}
	got := definition.CreateTable(definition.Table{Database: "dw", Schema: "stg", Name: "orders"}, def)
	want := "CREATE TABLE [dw].[stg].[orders] ([id] int NULL, [Order Date] datetime2(3) NULL, [odd]]name] nvarchar(10) NOT NULL)"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestTheLoadTableIsNamedForItsTarget(t *testing.T) {
	target := definition.Table{Database: "dw", Schema: "stg", Name: "orders"}
	if got, want := definition.LoadTable(target), (definition.Table{Database: "dw", Schema: "stg", Name: "scoot_load_orders"}); got != want {
		t.Errorf("load table = %+v, want %+v", got, want)
	}

	// 117 characters is the longest target name whose load table fits SQL
	// Server's 128.
	fits := strings.Repeat("a", 117)
	if got := definition.LoadTable(definition.Table{Name: fits}).Name; got != "scoot_load_"+fits {
		t.Errorf("a 117-character name was changed: %s", got)
	}

	long := strings.Repeat("a", 118)
	got := definition.LoadTable(definition.Table{Name: long}).Name
	if len(got) != 128 || !strings.HasPrefix(got, "scoot_load_aaaa") {
		t.Errorf("a 118-character name gives %q (%d characters); want 128 starting scoot_load_", got, len(got))
	}
	// Two long names that differ only at the end keep different load tables.
	other := definition.LoadTable(definition.Table{Name: long[:117] + "b"}).Name
	if other == got {
		t.Errorf("two targets share the load table %s", got)
	}
	// The name does not depend on how the target is cased.
	if upper := definition.LoadTable(definition.Table{Name: strings.ToUpper(long)}).Name; !strings.EqualFold(upper, got) {
		t.Errorf("casing changes the load table: %s and %s", upper, got)
	}
}

func TestATableIsWrittenAsOneThreePartName(t *testing.T) {
	table := definition.Table{Database: "DW", Schema: "Stg", Name: "Orders"}
	if got := table.String(); got != "DW.Stg.Orders" {
		t.Errorf("String = %s", got)
	}
	if got := table.Key(); got != "dw.stg.orders" {
		t.Errorf("Key = %s", got)
	}
	if got := definition.RenameTable(table, "orders_new"); got != "EXEC [DW].sys.sp_rename N'[Stg].[Orders]', N'orders_new'" {
		t.Errorf("RenameTable = %s", got)
	}
}

// The statements of an append: a column added at the end as nullable, and
// the insert from the load table under a table lock, columns by name.
func TestTheStatementsThatChangeATargetInPlace(t *testing.T) {
	target := definition.Table{Database: "dw", Schema: "log", Name: "events"}
	load := definition.LoadTable(target)
	def := definition.Definition{Columns: []definition.Column{
		{Name: "id", Type: "bigint", Nullable: true},
		{Name: "odd ] name", Type: "nvarchar(20)", Nullable: true},
	}}
	if got, want := definition.InsertFrom(target, load, def),
		"INSERT INTO [dw].[log].[events] WITH (TABLOCK) ([id], [odd ]] name]) SELECT [id], [odd ]] name] FROM [dw].[log].[scoot_load_events]"; got != want {
		t.Errorf("InsertFrom:\n got %s\nwant %s", got, want)
	}
	// Nullable whatever the column says: the rows the table holds have no
	// value for it.
	if got, want := definition.AddColumn(target, definition.Column{Name: "odd ] name", Type: "nvarchar(20)"}),
		"ALTER TABLE [dw].[log].[events] ADD [odd ]] name] nvarchar(20) NULL"; got != want {
		t.Errorf("AddColumn:\n got %s\nwant %s", got, want)
	}
}
