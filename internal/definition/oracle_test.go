package definition_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
)

// Every row of the step 1 spec's section 5 table "Oracle `table` sources",
// each column as ALL_TAB_COLUMNS describes it.
func TestAnOracleTableMapsByTheSpecsTable(t *testing.T) {
	cases := []struct {
		declared string
		column   source.Column
		want     string
	}{
		// Strings: the declared length in characters, always Unicode.
		{"VARCHAR2(20 BYTE)", source.Column{Type: "VARCHAR2", Length: 20}, "nvarchar(20)"},
		{"VARCHAR2(5 CHAR)", source.Column{Type: "VARCHAR2", Length: 5}, "nvarchar(5)"},
		{"VARCHAR2(4000)", source.Column{Type: "VARCHAR2", Length: 4000}, "nvarchar(4000)"},
		{"NVARCHAR2(10)", source.Column{Type: "NVARCHAR2", Length: 10}, "nvarchar(10)"},
		{"CHAR(10 BYTE)", source.Column{Type: "CHAR", Length: 10}, "nchar(10)"},
		{"CHAR(5 CHAR)", source.Column{Type: "CHAR", Length: 5}, "nchar(5)"},
		{"NCHAR(5)", source.Column{Type: "NCHAR", Length: 5}, "nchar(5)"},
		{"VARCHAR2(4001), extended", source.Column{Type: "VARCHAR2", Length: 4001}, "nvarchar(max)"},
		{"VARCHAR2(32767), extended", source.Column{Type: "VARCHAR2", Length: 32767}, "nvarchar(max)"},
		{"NVARCHAR2(16383), extended", source.Column{Type: "NVARCHAR2", Length: 16383}, "nvarchar(max)"},
		{"CLOB", source.Column{Type: "CLOB"}, "nvarchar(max)"},
		{"NCLOB", source.Column{Type: "NCLOB"}, "nvarchar(max)"},
		{"LONG", source.Column{Type: "LONG"}, "nvarchar(max)"},
		{"XMLTYPE", source.Column{Type: "XMLTYPE"}, "nvarchar(max)"},
		{"JSON", source.Column{Type: "JSON"}, "nvarchar(max)"},

		// Numbers.
		{"NUMBER(1)", source.Column{Type: "NUMBER", Precision: 1}, "bigint"},
		{"NUMBER(10)", source.Column{Type: "NUMBER", Precision: 10}, "bigint"},
		{"NUMBER(18)", source.Column{Type: "NUMBER", Precision: 18}, "bigint"},
		{"NUMBER(19)", source.Column{Type: "NUMBER", Precision: 19}, "decimal(19,0)"},
		{"NUMBER(38)", source.Column{Type: "NUMBER", Precision: 38}, "decimal(38,0)"},
		{"NUMBER(9,2)", source.Column{Type: "NUMBER", Precision: 9, Scale: 2}, "decimal(9,2)"},
		{"NUMBER(38,38)", source.Column{Type: "NUMBER", Precision: 38, Scale: 38}, "decimal(38,38)"},
		{"NUMBER(*,3)", source.Column{Type: "NUMBER", Scale: 3}, "decimal(38,3)"},
		{"INTEGER", source.Column{Type: "NUMBER", Scale: 0}, "decimal(38,0)"},
		// A scale SQL Server's decimal cannot state still gives a type it
		// can create: a negative one has no fraction, and one past 38 is
		// held to 38 places.
		{"NUMBER(*,-2)", source.Column{Type: "NUMBER", Scale: -2}, "decimal(38,0)"},
		{"NUMBER(*,40)", source.Column{Type: "NUMBER", Scale: 40}, "decimal(38,38)"},
		{"NUMBER(10,40)", source.Column{Type: "NUMBER", Precision: 10, Scale: 40}, "decimal(38,38)"},
		{"NUMBER(10,-2)", source.Column{Type: "NUMBER", Precision: 10, Scale: -2}, "bigint"},
		{"NUMBER(16,-2)", source.Column{Type: "NUMBER", Precision: 16, Scale: -2}, "bigint"},
		{"NUMBER(17,-2)", source.Column{Type: "NUMBER", Precision: 17, Scale: -2}, "decimal(19,0)"},
		{"NUMBER(30,-5)", source.Column{Type: "NUMBER", Precision: 30, Scale: -5}, "decimal(35,0)"},
		{"NUMBER", source.Column{Type: "NUMBER", Unconstrained: true}, "decimal(38,10)"},
		{"FLOAT", source.Column{Type: "FLOAT", Precision: 126}, "float"},
		{"FLOAT(1)", source.Column{Type: "FLOAT", Precision: 1}, "float"},
		{"FLOAT(38)", source.Column{Type: "FLOAT", Precision: 38}, "float"},
		{"BINARY_FLOAT", source.Column{Type: "BINARY_FLOAT"}, "real"},
		{"BINARY_DOUBLE", source.Column{Type: "BINARY_DOUBLE"}, "float"},

		// Dates and times.
		{"DATE", source.Column{Type: "DATE"}, "datetime2(0)"},
		{"TIMESTAMP(0)", source.Column{Type: "TIMESTAMP(0)", Scale: 0}, "datetime2(0)"},
		{"TIMESTAMP(3)", source.Column{Type: "TIMESTAMP(3)", Scale: 3}, "datetime2(3)"},
		{"TIMESTAMP(6)", source.Column{Type: "TIMESTAMP(6)", Scale: 6}, "datetime2(6)"},
		{"TIMESTAMP(7)", source.Column{Type: "TIMESTAMP(7)", Scale: 7}, "datetime2(6)"},
		{"TIMESTAMP(8)", source.Column{Type: "TIMESTAMP(8)", Scale: 8}, "datetime2(6)"},
		{"TIMESTAMP(9)", source.Column{Type: "TIMESTAMP(9)", Scale: 9}, "datetime2(6)"},
		{"TIMESTAMP(0) WITH LOCAL TIME ZONE", source.Column{Type: "TIMESTAMP(0) WITH LOCAL TIME ZONE"}, "datetimeoffset(6)"},
		{"TIMESTAMP(6) WITH LOCAL TIME ZONE", source.Column{Type: "TIMESTAMP(6) WITH LOCAL TIME ZONE", Scale: 6}, "datetimeoffset(6)"},
		{"TIMESTAMP(9) WITH LOCAL TIME ZONE", source.Column{Type: "TIMESTAMP(9) WITH LOCAL TIME ZONE", Scale: 9}, "datetimeoffset(6)"},

		// Binary, and the rest.
		{"BLOB", source.Column{Type: "BLOB"}, "varbinary(max)"},
		{"LONG RAW", source.Column{Type: "LONG RAW"}, "varbinary(max)"},
		{"RAW(16)", source.Column{Type: "RAW", Length: 16}, "varbinary(16)"},
		{"RAW(2000)", source.Column{Type: "RAW", Length: 2000}, "varbinary(2000)"},
		{"ROWID", source.Column{Type: "ROWID"}, "varchar(18)"},
		{"BOOLEAN", source.Column{Type: "BOOLEAN"}, "bit"},
	}
	for _, c := range cases {
		c.column.Name = "C"
		got, err := definition.FromOracleTable([]source.Column{c.column})
		if err != nil {
			t.Errorf("%s: %v", c.declared, err)
			continue
		}
		want := []definition.Column{{Name: "C", Type: c.want, Nullable: true, OracleDate: got.Columns[0].OracleDate, SourceType: got.Columns[0].SourceType, TooWide: got.Columns[0].TooWide}}
		if !reflect.DeepEqual(got.Columns, want) {
			t.Errorf("%s: got %+v, want %s", c.declared, got.Columns, c.want)
		}
		if c.declared != "NUMBER" && len(got.Warnings) != 0 {
			t.Errorf("%s: warnings %+v, want none", c.declared, got.Warnings)
		}
	}
}

func TestAnOracleNumberWithNoPrecisionCarriesAWarningOnItsColumn(t *testing.T) {
	got, err := definition.FromOracleTable([]source.Column{
		{Name: "ID", Type: "NUMBER", Precision: 10},
		{Name: "AMOUNT", Type: "NUMBER", Unconstrained: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Warnings) != 1 {
		t.Fatalf("warnings: %+v, want one", got.Warnings)
	}
	w := got.Warnings[0]
	if w.Code != engine.WarnUnconstrainedNumber || w.Column == nil || *w.Column != "AMOUNT" {
		t.Errorf("warning: %+v, want unconstrained_number on AMOUNT", w)
	}
	for _, want := range []string{"AMOUNT", "decimal(38,10)"} {
		if !strings.Contains(w.Message, want) {
			t.Errorf("the message does not say %s: %s", want, w.Message)
		}
	}
}

// The mapping is a closed list: what it does not name is refused.
func TestOracleTypesScootCannotCarryAreRefused(t *testing.T) {
	refusedTypes := []string{
		"TIMESTAMP(6) WITH TIME ZONE",
		"TIMESTAMP(9) WITH TIME ZONE",
		"INTERVAL YEAR(2) TO MONTH",
		"INTERVAL DAY(2) TO SECOND(6)",
		"VECTOR",
		"BFILE",
		"SCOTT.ADDRESS_T",
		"MDSYS.SDO_GEOMETRY",
		"UROWID",
		"SOMETHING NEW",
	}
	columns := []source.Column{{Name: "ID", Type: "NUMBER", Precision: 10}}
	for _, typ := range refusedTypes {
		columns = append(columns, source.Column{Name: "C" + typ, Type: typ})
	}
	_, err := definition.FromOracleTable(columns)
	var refused *definition.RefusedTypes
	if !errors.As(err, &refused) {
		t.Fatalf("error is %v, want refused types", err)
	}
	if len(refused.Columns) != len(refusedTypes) {
		t.Fatalf("refused %+v, want %d columns", refused.Columns, len(refusedTypes))
	}
	for i, typ := range refusedTypes {
		if refused.Columns[i] != (definition.RefusedColumn{Column: "C" + typ, Type: typ}) {
			t.Errorf("refused[%d] = %+v, want %s", i, refused.Columns[i], typ)
		}
	}
}

// Target columns take Oracle's names exactly, in order.
func TestAnOracleTableKeepsItsNamesAndOrder(t *testing.T) {
	got, err := definition.FromOracleTable([]source.Column{
		{Name: "ORDER_ID", Type: "NUMBER", Precision: 10},
		{Name: "Mixed Case", Type: "DATE"},
		{Name: "CUSTOMER", Type: "VARCHAR2", Length: 40, Nullable: false},
	})
	if err != nil {
		t.Fatal(err)
	}
	if names := got.Names(); !reflect.DeepEqual(names, []string{"ORDER_ID", "Mixed Case", "CUSTOMER"}) {
		t.Errorf("names: %v", names)
	}
	for _, c := range got.Columns {
		if !c.Nullable {
			t.Errorf("%s is not nullable: NOT NULL is never copied", c.Name)
		}
	}
}

// Every column that arrives as a date or a timestamp is marked for the
// relabel; one read as the text Oracle printed is marked as that, and no
// other column is marked at all.
func TestEveryOracleDateColumnIsMarkedByHowItIsStaged(t *testing.T) {
	cases := []struct {
		typ  string
		want definition.OracleDate
	}{
		{"DATE", definition.OracleDay},
		{"TIMESTAMP(0)", definition.OracleDay},
		{"TIMESTAMP(6)", definition.OracleDay},
		{"TIMESTAMP(0) WITH LOCAL TIME ZONE", definition.OracleDayUTC},
		{"TIMESTAMP(6) WITH LOCAL TIME ZONE", definition.OracleDayUTC},
		{"TIMESTAMP(7)", definition.OraclePrinted},
		{"TIMESTAMP(9)", definition.OraclePrinted},
		{"TIMESTAMP(7) WITH LOCAL TIME ZONE", definition.OraclePrintedUTC},
		{"TIMESTAMP(9) WITH LOCAL TIME ZONE", definition.OraclePrintedUTC},
		{"VARCHAR2", ""},
		{"NUMBER", ""},
		{"RAW", ""},
	}
	for _, c := range cases {
		got, err := definition.FromOracleTable([]source.Column{{Name: "C", Type: c.typ, Length: 10}})
		if err != nil {
			t.Errorf("%s: %v", c.typ, err)
			continue
		}
		if got.Columns[0].OracleDate != c.want {
			t.Errorf("%s: marked %q, want %q", c.typ, got.Columns[0].OracleDate, c.want)
		}
	}
	// An override keeps the mark: the relabel comes before the conversion.
	def, _ := definition.FromOracleTable([]source.Column{{Name: "C", Type: "DATE"}})
	def, err := def.Override([]definition.Override{{Column: "c", Type: "date"}})
	if err != nil || def.Columns[0].OracleDate != definition.OracleDay {
		t.Errorf("overridden: %+v, %v", def.Columns, err)
	}
}
