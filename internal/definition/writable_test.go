package definition_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/source"
)

func TestAnOverrideTypeOnTheListIsAcceptedAndNormalised(t *testing.T) {
	for text, want := range map[string]string{
		"bit":                "bit",
		"tinyint":            "tinyint",
		"smallint":           "smallint",
		"int":                "int",
		"bigint":             "bigint",
		"decimal":            "decimal(18,0)",
		"decimal(10)":        "decimal(10,0)",
		"numeric":            "numeric(18,0)",
		"decimal(38,10)":     "decimal(38,10)",
		"numeric(18, 4)":     "numeric(18,4)",
		"money":              "money",
		"smallmoney":         "smallmoney",
		"float":              "float",
		"float(53)":          "float",
		"float(25)":          "float",
		"float(24)":          "real",
		"float(1)":           "real",
		"real":               "real",
		"date":               "date",
		"time":               "time(7)",
		"time(0)":            "time(0)",
		"time(7)":            "time(7)",
		"datetime":           "datetime",
		"smalldatetime":      "smalldatetime",
		"datetime2(0)":       "datetime2(0)",
		"datetime2(6)":       "datetime2(6)",
		"char(10)":           "char(10)",
		"varchar(8000)":      "varchar(8000)",
		"varchar(max)":       "varchar(max)",
		"nchar(4000)":        "nchar(4000)",
		"nvarchar(50)":       "nvarchar(50)",
		"NVARCHAR(MAX)":      "nvarchar(max)",
		"binary(8)":          "binary(8)",
		"varbinary(16)":      "varbinary(16)",
		" varbinary ( max )": "varbinary(max)",
		"uniqueidentifier":   "uniqueidentifier",
	} {
		got, err := definition.ParseWritableType(text)
		if err != nil {
			t.Errorf("ParseWritableType(%q): %v", text, err)
			continue
		}
		if got.String() != want {
			t.Errorf("ParseWritableType(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestAnOverrideTypeOffTheListIsRefused(t *testing.T) {
	for _, text := range []string{
		"", "string", "xml", "text", "ntext", "image", "sql_variant", "geography",
		"rowversion", "timestamp", "hierarchyid",
		"int(4)", "bit(1)", "date(3)",
		"decimal(0)", "decimal(39)", "decimal(10,11)", "decimal(max)", "decimal(1,2,3)",
		"float(0)", "float(54)", "time(8)",
		"char", "varchar", "nchar", "nvarchar", "binary", "varbinary",
		"char(0)", "char(8001)", "char(max)", "nchar(4001)", "nchar(max)", "nvarchar(4001)",
		"binary(max)", "varbinary(8001)", "varchar(10,2)",
		"varchar(10", "varchar 10", "var char(10)", "[int]", "int null", "int not null",
	} {
		if got, err := definition.ParseWritableType(text); err == nil {
			t.Errorf("ParseWritableType(%q) = %q, want an error", text, got)
		}
	}
}

// Step 1 spec, section 5: datetimeoffset, datetime2(7) and datetime2 with no
// precision are not on the list, and the message says to use datetime2(6).
func TestTheTypesScootCannotKeepSayToUseDatetime2Of6(t *testing.T) {
	for _, text := range []string{"datetimeoffset", "datetimeoffset(3)", "datetimeoffset(7)", "datetime2(7)", "datetime2", "DateTime2"} {
		_, err := definition.ParseWritableType(text)
		if err == nil {
			t.Errorf("ParseWritableType(%q) returned no error", text)
			continue
		}
		if !strings.Contains(err.Error(), "use datetime2(6)") {
			t.Errorf("ParseWritableType(%q): %q does not say to use datetime2(6)", text, err)
		}
	}
}

func TestAnOverrideCannotStateACollation(t *testing.T) {
	_, err := definition.ParseWritableType("varchar(10) COLLATE Latin1_General_CI_AS")
	if err == nil || !strings.Contains(err.Error(), "collation") {
		t.Fatalf("got %v, want an error about the collation", err)
	}
}

// SQL Server's metadata spells some types differently from how T-SQL lets
// them be written: a bare decimal is decimal(18,0), float(24) is real. An
// override written either way must compare equal to the column it made.
func TestAnOverrideTypeComparesEqualToTheLiveColumnItMakes(t *testing.T) {
	for written, live := range map[string]source.Column{
		"float(53)":   {Type: "float", Precision: 53},
		"float(30)":   {Type: "float", Precision: 53},
		"float(24)":   {Type: "real", Precision: 24},
		"decimal":     {Type: "decimal", Precision: 18, Scale: 0},
		"decimal(10)": {Type: "decimal", Precision: 10, Scale: 0},
		"numeric":     {Type: "numeric", Precision: 18, Scale: 0},
		"time":        {Type: "time", Scale: 7},
	} {
		live.Name, live.Nullable = "c", true
		derived, err := definition.Definition{Columns: []definition.Column{{Name: "c", Type: "nvarchar(10)", Nullable: true}}}.
			Override([]definition.Override{{Column: "c", Type: written}})
		if err != nil {
			t.Errorf("%s: %v", written, err)
			continue
		}
		if changes := definition.Compare(definition.OfLiveTable([]source.Column{live}), derived); len(changes) != 0 {
			t.Errorf("an override of %s against the column it makes: %s to %s, want no change", written, changes[0].From.Type, changes[0].To.Type)
		}
	}
}

func TestAnExactNumbersPrecisionAndScale(t *testing.T) {
	for text, want := range map[string][3]int{
		"decimal":       {18, 0, 1},
		"decimal(10)":   {10, 0, 1},
		"numeric(19,4)": {19, 4, 1},
		"money":         {19, 4, 1},
		"smallmoney":    {10, 4, 1},
		"bigint":        {0, 0, 0},
		"nvarchar(20)":  {0, 0, 0},
	} {
		declared, err := definition.ParseWritableType(text)
		if err != nil {
			t.Fatal(err)
		}
		precision, scale, ok := declared.PrecisionScale()
		if got := [3]int{precision, scale, map[bool]int{true: 1}[ok]}; got != want {
			t.Errorf("%s: precision, scale, ok = %v, want %v", text, got, want)
		}
	}
}
