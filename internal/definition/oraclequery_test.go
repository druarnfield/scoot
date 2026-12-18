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

// Every row of the step 1 spec's section 5 table "Oracle `query` /
// `query_file` sources": the DuckDB type of a result column alone decides
// its target type.
func TestAnOracleQueryMapsByItsDuckDBTypesAlone(t *testing.T) {
	cases := []struct{ duckType, want string }{
		{"BIGINT", "bigint"},
		{"DECIMAL(19,0)", "decimal(19,0)"},
		{"DECIMAL(9,2)", "decimal(9,2)"},
		{"DECIMAL(5,5)", "decimal(5,5)"},
		{"DECIMAL(38,3)", "decimal(38,3)"},
		{"DECIMAL(38,10)", "decimal(38,10)"},
		{"FLOAT", "real"},
		{"DOUBLE", "float"},
		{"VARCHAR", "nvarchar(4000)"},
		{"JSON", "nvarchar(max)"},
		{"BLOB", "varbinary(max)"},
		{"TIMESTAMP", "datetime2(6)"},
		{"TIMESTAMP_NS", "datetime2(6)"},
		{"TIMESTAMP WITH TIME ZONE", "datetimeoffset(6)"},
		{"BOOLEAN", "bit"},
	}
	for _, c := range cases {
		def, err := definition.FromOracleQuery([]source.Column{{Name: "C", Type: c.duckType}})
		if err != nil {
			t.Errorf("%s: %v", c.duckType, err)
			continue
		}
		want := []definition.Column{{Name: "C", Type: c.want, Nullable: true, OracleDate: def.Columns[0].OracleDate}}
		if !reflect.DeepEqual(def.Columns, want) {
			t.Errorf("%s: got %+v, want %+v", c.duckType, def.Columns, want)
		}
	}
}

// The list is closed: any other DuckDB type is refused, and the error names
// each column with the DuckDB type it arrived as.
func TestAnOracleQueryRefusesEveryOtherDuckDBType(t *testing.T) {
	for _, duckType := range []string{
		"INTERVAL", "INTEGER", "SMALLINT", "TINYINT", "HUGEINT", "UBIGINT", "DATE", "TIME", "TIMESTAMP_S", "TIMESTAMP_MS",
		"TIME WITH TIME ZONE", "UUID", "VARCHAR[]", "STRUCT(a INTEGER)", "DECIMAL", "DECIMAL(39,0)", "DECIMAL(x,y)", "DECIMAL(9,2) ", "",
	} {
		_, err := definition.FromOracleQuery([]source.Column{{Name: "OK", Type: "BIGINT"}, {Name: "ODD", Type: duckType}})
		var refused *definition.RefusedTypes
		if !errors.As(err, &refused) {
			t.Errorf("%q: got %v, want it refused", duckType, err)
			continue
		}
		want := []definition.RefusedColumn{{Column: "ODD", Type: duckType}}
		if !reflect.DeepEqual(refused.Columns, want) {
			t.Errorf("%q: refused %+v, want %+v", duckType, refused.Columns, want)
		}
	}

	_, err := definition.FromOracleQuery([]source.Column{{Name: "SPAN", Type: "INTERVAL"}})
	if err == nil || !strings.Contains(err.Error(), "column SPAN is INTERVAL") {
		t.Errorf("the error does not name the column and its DuckDB type: %v", err)
	}
}

// A string's length and an unconstrained NUMBER cannot be read off a DuckDB
// type, so each such column carries a warning naming it; nothing else does.
func TestAnOracleQueryWarnsOfEachStringAndEachDecimal3810(t *testing.T) {
	def, err := definition.FromOracleQuery([]source.Column{
		{Name: "ID", Type: "BIGINT"},
		{Name: "NAME", Type: "VARCHAR"},
		{Name: "TOTAL", Type: "DECIMAL(38,10)"},
		{Name: "PRICE", Type: "DECIMAL(38,9)"},
		{Name: "DOC", Type: "JSON"},
		{Name: "RAW", Type: "BLOB"},
		{Name: "NOTE", Type: "VARCHAR"},
	})
	if err != nil {
		t.Fatal(err)
	}
	type warning struct {
		code   engine.WarningCode
		column string
	}
	var got []warning
	for _, w := range def.Warnings {
		if w.Column == nil || !strings.Contains(w.Message, *w.Column) {
			t.Errorf("the warning does not name its column: %+v", w)
			continue
		}
		got = append(got, warning{w.Code, *w.Column})
	}
	want := []warning{
		{engine.WarnUnknownStringLength, "NAME"},
		{engine.WarnUnconstrainedNumber, "TOTAL"},
		{engine.WarnUnknownStringLength, "NOTE"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("warnings:\n got %+v\nwant %+v", got, want)
	}
}

// A column override on the column silences its warning, whichever it is;
// the other columns keep theirs.
func TestAColumnOverrideSilencesAnOracleQueryColumnsWarning(t *testing.T) {
	def, err := definition.FromOracleQuery([]source.Column{
		{Name: "NAME", Type: "VARCHAR"}, {Name: "TOTAL", Type: "DECIMAL(38,10)"}, {Name: "NOTE", Type: "VARCHAR"}, {Name: "SUM", Type: "DECIMAL(38,10)"},
	})
	if err != nil {
		t.Fatal(err)
	}
	keep := true
	def, err = def.Override([]definition.Override{{Column: "name", Type: "nvarchar(40)"}, {Column: "total", Nullable: &keep}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, w := range def.Warnings {
		got = append(got, string(w.Code)+" "+*w.Column)
	}
	if want := []string{"unknown_string_length NOTE", "unconstrained_number SUM"}; !reflect.DeepEqual(got, want) {
		t.Errorf("warnings %q, want %q", got, want)
	}
}

// A query's column that arrives as a timestamp is relabelled as a table's
// is. A TIMESTAMP_NS cannot hold a day before 1677, so there is nothing in
// one to relabel.
func TestEveryTimestampOfAnOracleQueryIsMarkedForTheRelabel(t *testing.T) {
	for duckType, want := range map[string]definition.OracleDate{
		"TIMESTAMP":                definition.OracleDay,
		"TIMESTAMP WITH TIME ZONE": definition.OracleDayUTC,
		"TIMESTAMP_NS":             "",
		"VARCHAR":                  "",
		"BIGINT":                   "",
	} {
		def, err := definition.FromOracleQuery([]source.Column{{Name: "C", Type: duckType}})
		if err != nil {
			t.Errorf("%s: %v", duckType, err)
			continue
		}
		if got := def.Columns[0].OracleDate; got != want {
			t.Errorf("%s: marked %q, want %q", duckType, got, want)
		}
	}
}

// A SQL Server column is never marked, whatever its type.
func TestNoSQLServerColumnIsMarkedForTheRelabel(t *testing.T) {
	def, err := definition.FromSQLServerTable([]source.Column{
		{Name: "a", Type: "date"}, {Name: "b", Type: "datetime2", Scale: 6}, {Name: "c", Type: "datetime"}, {Name: "d", Type: "smalldatetime"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range def.Columns {
		if c.OracleDate != "" {
			t.Errorf("%s is marked %q", c.Name, c.OracleDate)
		}
	}
}

// unknown_string_length says to declare a length, so only an override that
// declares the column's type silences it: one that declares nullability
// alone leaves the length as unknown as it was.
func TestOnlyADeclaredTypeSilencesUnknownStringLength(t *testing.T) {
	def, err := definition.FromOracleQuery([]source.Column{{Name: "NAME", Type: "VARCHAR"}, {Name: "NOTE", Type: "VARCHAR"}})
	if err != nil {
		t.Fatal(err)
	}
	no := false
	def, err = def.Override([]definition.Override{{Column: "name", Nullable: &no}, {Column: "note", Type: "nvarchar(200)", Nullable: &no}})
	if err != nil {
		t.Fatal(err)
	}
	if len(def.Warnings) != 1 || def.Warnings[0].Code != engine.WarnUnknownStringLength || *def.Warnings[0].Column != "NAME" {
		t.Errorf("warnings %+v, want NAME's unknown_string_length alone", def.Warnings)
	}
}
