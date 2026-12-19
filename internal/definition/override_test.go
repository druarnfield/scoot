package definition_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
)

func no() *bool { b := false; return &b }

func yes() *bool { b := true; return &b }

// described is a definition as its DDL says it, one column a line.
func described(def definition.Definition) []string {
	out := make([]string, len(def.Columns))
	for i, c := range def.Columns {
		out[i] = c.Name + " " + c.Written()
	}
	return out
}

// The step 1 spec, section 5 "Column overrides": a type, a nullability or
// both replace what scoot would derive, for the listed columns only. A name
// matches an extract column ignoring case, and the column keeps the
// extract's spelling: columns does not rename.
func TestAnOverrideReplacesTheTypeOrNullabilityOfItsColumnOnly(t *testing.T) {
	def := derived(t,
		source.Column{Name: "Id", Type: "int"},
		source.Column{Name: "Amount", Type: "decimal", Precision: 18, Scale: 4},
		source.Column{Name: "Customer Name", Type: "nvarchar", Length: 40},
		source.Column{Name: "code", Type: "varchar", Length: 10, Collation: "Greek_CI_AS"},
		source.Column{Name: "kept", Type: "varchar", Length: 10, Collation: "Greek_CI_AS"},
	)
	got, err := def.Override([]definition.Override{
		{Column: "ID", Nullable: no()},
		{Column: "amount", Type: "Decimal(10, 2)"},
		{Column: "customer name", Type: "varchar(40)", Nullable: no()},
		{Column: "CODE", Type: "varchar(10)", Nullable: yes()},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Id int NOT NULL",
		"Amount decimal(10,2)",
		"Customer Name varchar(40) NOT NULL",
		// An overridden char or varchar is written plain: it takes the
		// target database's default collation.
		"code varchar(10)",
		"kept varchar(10) COLLATE Greek_CI_AS",
	}
	if !reflect.DeepEqual(described(got), want) {
		t.Errorf("the definition:\n got %q\nwant %q", described(got), want)
	}
	if len(def.Columns) != 5 || def.Columns[0].Nullable != true || def.Columns[1].Type != "decimal(18,4)" {
		t.Errorf("the derived definition was changed: %q", described(def))
	}
}

// A column named in columns that the extract lacks is an error naming every
// such column, as the file writes it.
func TestAnOverrideOfAColumnTheExtractLacksIsAnError(t *testing.T) {
	def := derived(t, source.Column{Name: "id", Type: "int"})
	_, err := def.Override([]definition.Override{
		{Column: "ID", Nullable: no()},
		{Column: "Total", Type: "int"},
		{Column: "placed", Type: "date"},
	})
	var missing *definition.MissingOverrideColumns
	if !errors.As(err, &missing) {
		t.Fatalf("got %v, want a MissingOverrideColumns", err)
	}
	if want := []string{"Total", "placed"}; !reflect.DeepEqual(missing.Columns, want) {
		t.Errorf("missing columns %q, want %q", missing.Columns, want)
	}
}

const cp1252 = "SQL_Latin1_General_CP1_CI_AS"

// overridden is a derived definition with overrides, in a database whose
// default collation is cp1252.
func overridden(t *testing.T, columns []source.Column, overrides ...definition.Override) definition.Definition {
	t.Helper()
	def, err := derived(t, columns...).Override(overrides)
	if err != nil {
		t.Fatal(err)
	}
	def.DefaultCollation = cp1252
	return def
}

// The step 1 spec, section 5 "Collation": what is compared is the live
// column's effective collation against the one scoot would now write, which
// for a column override is the target database's default. A difference is a
// type change with both collations in full; where there is none, an
// overridden column shows as a plain type on both sides.
func TestAnOverriddenCodePageStringIsComparedInTheDatabaseDefaultCollation(t *testing.T) {
	columns := []source.Column{
		{Name: "same", Type: "nvarchar", Length: 20},
		{Name: "replaced", Type: "varchar", Length: 20, Collation: "Greek_CI_AS"},
		{Name: "restored", Type: "varchar", Length: 20, Collation: "Greek_CI_AS"},
		{Name: "longer", Type: "nvarchar", Length: 20},
		{Name: "fixed", Type: "nvarchar", Length: 3},
		{Name: "moved", Type: "nvarchar", Length: 20},
		{Name: "needed", Type: "int"},
	}
	got := definition.Compare(
		live(
			source.Column{Name: "same", Type: "varchar", Length: 20, Nullable: true, Collation: "sql_latin1_general_cp1_ci_as"},
			// Carried from the source by an earlier run; now overridden.
			source.Column{Name: "replaced", Type: "varchar", Length: 20, Nullable: true, Collation: "Greek_CI_AS"},
			// Overridden by an earlier run; the override is now gone.
			source.Column{Name: "restored", Type: "varchar", Length: 20, Nullable: true, Collation: cp1252},
			source.Column{Name: "longer", Type: "varchar", Length: 10, Nullable: true, Collation: cp1252},
			source.Column{Name: "fixed", Type: "char", Length: 3, Nullable: true, Collation: cp1252},
			// The database's default changed under an overridden column.
			source.Column{Name: "moved", Type: "varchar", Length: 20, Nullable: true, Collation: "Latin1_General_CI_AS"},
			source.Column{Name: "needed", Type: "int", Nullable: true},
		),
		overridden(t, columns,
			definition.Override{Column: "same", Type: "varchar(20)"},
			definition.Override{Column: "replaced", Type: "varchar(20)"},
			definition.Override{Column: "longer", Type: "varchar(20)"},
			definition.Override{Column: "fixed", Type: "char(3)", Nullable: no()},
			definition.Override{Column: "moved", Type: "varchar(20)"},
			definition.Override{Column: "needed", Nullable: no()},
		))
	want := `
  type_changed replaced from varchar(20) COLLATE Greek_CI_AS to varchar(20) COLLATE SQL_Latin1_General_CP1_CI_AS
  type_changed restored from varchar(20) COLLATE SQL_Latin1_General_CP1_CI_AS to varchar(20) COLLATE Greek_CI_AS
  type_changed longer from varchar(10) to varchar(20)
  nullability_changed fixed from char(3) to char(3) NOT NULL
  type_changed moved from varchar(20) COLLATE Latin1_General_CI_AS to varchar(20) COLLATE SQL_Latin1_General_CP1_CI_AS
  nullability_changed needed from int to int NOT NULL`
	if show(got) != want {
		t.Errorf("changes:\n got %s\nwant %s", show(got), want)
	}
}

// Scoot converts the extract to the declared type in DuckDB: each type on
// the fixed list has the DuckDB type the mssql extension reads it as (the
// types DESCRIBE gives for a table of every one), so a converted column is
// written exactly as a carried one is.
func TestEveryWritableTypeHasTheDuckDBTypeItIsConvertedTo(t *testing.T) {
	for written, want := range map[string]string{
		"bit": "BOOLEAN", "tinyint": "UTINYINT", "smallint": "SMALLINT", "int": "INTEGER", "bigint": "BIGINT",
		"money": "DECIMAL(19,4)", "smallmoney": "DECIMAL(10,4)",
		"decimal(10,2)": "DECIMAL(10,2)", "numeric(5)": "DECIMAL(5,0)", "decimal": "DECIMAL(18,0)", "numeric(38,10)": "DECIMAL(38,10)",
		"real": "FLOAT", "float": "DOUBLE", "float(53)": "DOUBLE", "float(25)": "DOUBLE", "float(24)": "FLOAT", "float(1)": "FLOAT",
		"date": "DATE", "datetime": "TIMESTAMP", "smalldatetime": "TIMESTAMP", "datetime2(0)": "TIMESTAMP", "datetime2(6)": "TIMESTAMP",
		"time": "TIME", "time(3)": "TIME", "time(7)": "TIME",
		"uniqueidentifier": "UUID",
		"char(5)":          "VARCHAR", "varchar(5)": "VARCHAR", "varchar(max)": "VARCHAR",
		"nchar(5)": "VARCHAR", "nvarchar(5)": "VARCHAR", "nvarchar(max)": "VARCHAR",
		"binary(4)": "BLOB", "varbinary(4)": "BLOB", "varbinary(max)": "BLOB",
	} {
		typ, err := definition.ParseWritableType(written)
		if err != nil {
			t.Errorf("%s: %v", written, err)
			continue
		}
		if got := typ.DuckDB(); got != want {
			t.Errorf("%s converts to %s, want %s", written, got, want)
		}
	}
}

// A column override on a column silences the warnings about it; the
// warnings about other columns stay.
func TestAnOverrideSilencesTheWarningsAboutItsColumn(t *testing.T) {
	name := func(s string) *string { return &s }
	def := definition.Definition{
		Columns: []definition.Column{{Name: "Amount", Type: "decimal(38,10)", Nullable: true}, {Name: "Qty", Type: "decimal(38,10)", Nullable: true}},
		Warnings: []engine.Warning{
			{Code: engine.WarnUnconstrainedNumber, Column: name("Amount")},
			{Code: engine.WarnUnconstrainedNumber, Column: name("Qty")},
		},
	}
	got, err := def.Override([]definition.Override{{Column: "amount", Type: "decimal(18,2)"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Warnings) != 1 || *got.Warnings[0].Column != "Qty" {
		t.Errorf("warnings: %+v, want only Qty's", got.Warnings)
	}
	if kept, _ := def.Override(nil); len(kept.Warnings) != 2 {
		t.Errorf("no override: warnings %+v, want both", kept.Warnings)
	}
}
