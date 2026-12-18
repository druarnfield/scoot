package definition_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
)

func TestAnOverrideTypeOnTheListIsAcceptedAndNormalised(t *testing.T) {
	for text, want := range map[string]string{
		"bit":                "bit",
		"tinyint":            "tinyint",
		"smallint":           "smallint",
		"int":                "int",
		"bigint":             "bigint",
		"decimal":            "decimal",
		"decimal(10)":        "decimal(10)",
		"decimal(38,10)":     "decimal(38,10)",
		"numeric(18, 4)":     "numeric(18,4)",
		"money":              "money",
		"smallmoney":         "smallmoney",
		"float":              "float",
		"float(24)":          "float(24)",
		"real":               "real",
		"date":               "date",
		"time":               "time",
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
