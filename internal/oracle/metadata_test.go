package oracle_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/testdb"
)

func object(t *testing.T, written string) source.OracleObject {
	t.Helper()
	o, err := source.ParseOracleObject(written)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// Every column is described as ALL_TAB_COLUMNS describes it, in column
// order: a string's length in characters, a NUMBER's precision and scale
// where it declares them.
func TestTableColumnsReadsAllTabColumnsInColumnOrder(t *testing.T) {
	t.Parallel()
	o := testdb.NewOracle(t)
	ctx := context.Background()
	table := o.CreateTable("COLS", `ID NUMBER(4) NOT NULL, VC_B VARCHAR2(20 BYTE), VC_C VARCHAR2(5 CHAR), NVC NVARCHAR2(10),
		CH CHAR(10 BYTE), CH_C CHAR(5 CHAR), NCH NCHAR(5), CL CLOB, NCL NCLOB, X XMLTYPE, JS JSON,
		I19 NUMBER(19), INTG INTEGER, N9_2 NUMBER(9,2), NNEG NUMBER(10,-2), NSTAR NUMBER(*,3), N NUMBER,
		F FLOAT, F10 FLOAT(10), BF BINARY_FLOAT, BD BINARY_DOUBLE, D DATE, T0 TIMESTAMP(0), T6 TIMESTAMP, T9 TIMESTAMP(9),
		TL TIMESTAMP WITH LOCAL TIME ZONE, TL9 TIMESTAMP(9) WITH LOCAL TIME ZONE, TZ TIMESTAMP WITH TIME ZONE,
		IYM INTERVAL YEAR TO MONTH, IDS INTERVAL DAY TO SECOND, BL BLOB, R RAW(16), RID ROWID, BF2 BFILE, "Mixed Case" VARCHAR2(3)`)

	got, err := o.Database().TableColumns(ctx, object(t, table))
	if err != nil {
		t.Fatal(err)
	}
	want := []source.Column{
		{Name: "ID", Type: "NUMBER", Precision: 4},
		{Name: "VC_B", Type: "VARCHAR2", Length: 20, Nullable: true},
		{Name: "VC_C", Type: "VARCHAR2", Length: 5, Nullable: true},
		{Name: "NVC", Type: "NVARCHAR2", Length: 10, Nullable: true},
		{Name: "CH", Type: "CHAR", Length: 10, Nullable: true},
		{Name: "CH_C", Type: "CHAR", Length: 5, Nullable: true},
		{Name: "NCH", Type: "NCHAR", Length: 5, Nullable: true},
		{Name: "CL", Type: "CLOB", Nullable: true},
		{Name: "NCL", Type: "NCLOB", Nullable: true},
		{Name: "X", Type: "XMLTYPE", Nullable: true},
		{Name: "JS", Type: "JSON", Nullable: true},
		{Name: "I19", Type: "NUMBER", Precision: 19, Nullable: true},
		{Name: "INTG", Type: "NUMBER", Nullable: true},
		{Name: "N9_2", Type: "NUMBER", Precision: 9, Scale: 2, Nullable: true},
		{Name: "NNEG", Type: "NUMBER", Precision: 10, Scale: -2, Nullable: true},
		{Name: "NSTAR", Type: "NUMBER", Scale: 3, Nullable: true},
		{Name: "N", Type: "NUMBER", Unconstrained: true, Nullable: true},
		{Name: "F", Type: "FLOAT", Precision: 126, Nullable: true},
		{Name: "F10", Type: "FLOAT", Precision: 10, Nullable: true},
		{Name: "BF", Type: "BINARY_FLOAT", Nullable: true},
		{Name: "BD", Type: "BINARY_DOUBLE", Nullable: true},
		{Name: "D", Type: "DATE", Nullable: true},
		{Name: "T0", Type: "TIMESTAMP(0)", Nullable: true},
		{Name: "T6", Type: "TIMESTAMP(6)", Scale: 6, Nullable: true},
		{Name: "T9", Type: "TIMESTAMP(9)", Scale: 9, Nullable: true},
		{Name: "TL", Type: "TIMESTAMP(6) WITH LOCAL TIME ZONE", Scale: 6, Nullable: true},
		{Name: "TL9", Type: "TIMESTAMP(9) WITH LOCAL TIME ZONE", Scale: 9, Nullable: true},
		{Name: "TZ", Type: "TIMESTAMP(6) WITH TIME ZONE", Scale: 6, Nullable: true},
		{Name: "IYM", Type: "INTERVAL YEAR(2) TO MONTH", Precision: 2, Nullable: true},
		{Name: "IDS", Type: "INTERVAL DAY(2) TO SECOND(6)", Precision: 2, Scale: 6, Nullable: true},
		{Name: "BL", Type: "BLOB", Nullable: true},
		{Name: "R", Type: "RAW", Length: 16, Nullable: true},
		{Name: "RID", Type: "ROWID", Nullable: true},
		{Name: "BF2", Type: "BFILE", Nullable: true},
		{Name: "Mixed Case", Type: "VARCHAR2", Length: 3, Nullable: true},
	}
	if len(got) != len(want) {
		t.Fatalf("%d columns, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("column %d:\n got %+v\nwant %+v", i, got[i], want[i])
		}
	}
}

// A column of a type that belongs to a schema is named with its owner, so it
// can never be taken for a built-in type of the same name.
func TestTableColumnsNamesAnObjectTypeWithItsOwner(t *testing.T) {
	t.Parallel()
	o := testdb.NewOracle(t)
	typ := o.Table("ADDR")
	o.Admin("CREATE TYPE " + typ + " AS OBJECT (STREET VARCHAR2(10))")
	o.Dropping("TYPE " + typ)
	table := o.CreateTable("OBJ", "ID NUMBER(4), A "+typ)

	got, err := o.Database().TableColumns(context.Background(), object(t, table))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1].Type != typ {
		t.Errorf("columns: %+v, want the second of type %s", got, typ)
	}
}

// A view's columns are read as a table's are. A table named without a
// schema is the connecting user's own.
func TestTableColumnsReadsAViewAndAMissingTableIsNoSuchObject(t *testing.T) {
	t.Parallel()
	o := testdb.NewOracle(t)
	ctx := context.Background()
	table := o.CreateTable("BASE", "ID NUMBER(10) NOT NULL, AMOUNT NUMBER")
	view := o.Table("V")
	o.Admin("CREATE VIEW " + view + " AS SELECT ID, AMOUNT * 2 AS DOUBLED FROM " + table)
	o.Dropping("VIEW " + view)

	got, err := o.Database().TableColumns(ctx, object(t, view))
	if err != nil {
		t.Fatal(err)
	}
	want := []source.Column{
		{Name: "ID", Type: "NUMBER", Precision: 10},
		{Name: "DOUBLED", Type: "NUMBER", Unconstrained: true, Nullable: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("columns:\n got %+v\nwant %+v", got, want)
	}

	for _, missing := range []string{o.Table("NO_SUCH_TABLE"), "NO_SUCH_SCHEMA.T", strings.TrimPrefix(table, testdb.OracleSchema+".")} {
		_, err = o.Database().TableColumns(ctx, object(t, missing))
		var none *oracle.ErrNoSuchObject
		if !errors.As(err, &none) {
			t.Errorf("%s gave %v, want ErrNoSuchObject", missing, err)
		}
	}
}
