package definition_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/source"
)

// The type mapping table of the step 1 spec, section 5 "SQL Server sources":
// the target type is the source type exactly, except for the rows of that
// table.
func TestEverySQLServerTypeLandsAsTheSpecSays(t *testing.T) {
	const cp1252, greek = "SQL_Latin1_General_CP1_CI_AS", "Greek_CI_AS"
	cases := []struct {
		source source.Column
		target string
	}{
		// The source type exactly.
		{source.Column{Type: "bit", Precision: 1}, "bit"},
		{source.Column{Type: "tinyint", Precision: 3}, "tinyint"},
		{source.Column{Type: "smallint", Precision: 5}, "smallint"},
		{source.Column{Type: "int", Precision: 10}, "int"},
		{source.Column{Type: "bigint", Precision: 19}, "bigint"},
		{source.Column{Type: "decimal", Precision: 38, Scale: 0}, "decimal(38,0)"},
		{source.Column{Type: "decimal", Precision: 38, Scale: 38}, "decimal(38,38)"},
		{source.Column{Type: "numeric", Precision: 18, Scale: 4}, "numeric(18,4)"},
		{source.Column{Type: "money", Precision: 19, Scale: 4}, "money"},
		{source.Column{Type: "smallmoney", Precision: 10, Scale: 4}, "smallmoney"},
		{source.Column{Type: "real", Precision: 24}, "real"},
		{source.Column{Type: "float", Precision: 53}, "float"},
		{source.Column{Type: "date", Precision: 10}, "date"},
		{source.Column{Type: "datetime", Precision: 23, Scale: 3}, "datetime"},
		{source.Column{Type: "smalldatetime", Precision: 16}, "smalldatetime"},
		{source.Column{Type: "datetime2", Precision: 19, Scale: 0}, "datetime2(0)"},
		{source.Column{Type: "datetime2", Precision: 23, Scale: 3}, "datetime2(3)"},
		{source.Column{Type: "datetime2", Precision: 26, Scale: 6}, "datetime2(6)"},
		{source.Column{Type: "time", Precision: 8, Scale: 0}, "time(0)"},
		{source.Column{Type: "time", Precision: 15, Scale: 6}, "time(6)"},
		{source.Column{Type: "nchar", Length: 10, Collation: cp1252}, "nchar(10)"},
		{source.Column{Type: "nvarchar", Length: 4000, Collation: greek}, "nvarchar(4000)"},
		{source.Column{Type: "nvarchar", Length: -1, Collation: cp1252}, "nvarchar(max)"},
		{source.Column{Type: "binary", Length: 8}, "binary(8)"},
		{source.Column{Type: "varbinary", Length: 16}, "varbinary(16)"},
		{source.Column{Type: "varbinary", Length: -1}, "varbinary(max)"},
		{source.Column{Type: "uniqueidentifier"}, "uniqueidentifier"},

		// char and varchar carry the source column's collation.
		{source.Column{Type: "char", Length: 10, Collation: cp1252}, "char(10) COLLATE " + cp1252},
		{source.Column{Type: "char", Length: 8000, Collation: greek}, "char(8000) COLLATE " + greek},
		{source.Column{Type: "varchar", Length: 10, Collation: greek}, "varchar(10) COLLATE " + greek},
		{source.Column{Type: "varchar", Length: -1, Collation: cp1252}, "varchar(max) COLLATE " + cp1252},

		// The old large types.
		{source.Column{Type: "text", Length: 16, Collation: greek}, "varchar(max) COLLATE " + greek},
		{source.Column{Type: "ntext", Length: 16, Collation: greek}, "nvarchar(max)"},
		{source.Column{Type: "image", Length: 16}, "varbinary(max)"},
		{source.Column{Type: "xml", Length: -1}, "nvarchar(max)"},

		// rowversion, which sys.types calls timestamp.
		{source.Column{Type: "timestamp", Length: 8}, "binary(8)"},
		{source.Column{Type: "rowversion", Length: 8}, "binary(8)"},

		// Seven digits are cut to six.
		{source.Column{Type: "datetime2", Precision: 27, Scale: 7}, "datetime2(6)"},
		{source.Column{Type: "time", Precision: 16, Scale: 7}, "time(6)"},

		// The source's spelling of a type name does not count.
		{source.Column{Type: "VARCHAR", Length: 5, Collation: cp1252}, "varchar(5) COLLATE " + cp1252},
	}
	for _, c := range cases {
		c.source.Name = "col"
		def, err := definition.FromSQLServerTable([]source.Column{c.source})
		if err != nil {
			t.Errorf("%s: %v", c.source.Type, err)
			continue
		}
		if got := def.Columns[0]; got != (definition.Column{Name: "col", Type: c.target, Nullable: true, SourceType: got.SourceType}) {
			t.Errorf("%+v lands as %+v, want the nullable type %s", c.source, got, c.target)
		}
	}
}

func TestEveryRefusedSQLServerTypeIsRefusedInItsOwnWords(t *testing.T) {
	cases := []struct {
		source source.Column
		named  string
	}{
		{source.Column{Type: "datetimeoffset", Precision: 34, Scale: 7}, "datetimeoffset(7)"},
		{source.Column{Type: "datetimeoffset", Precision: 26, Scale: 0}, "datetimeoffset(0)"},
		{source.Column{Type: "sql_variant"}, "sql_variant"},
		{source.Column{Type: "hierarchyid"}, "hierarchyid"},
		{source.Column{Type: "geography"}, "geography"},
		{source.Column{Type: "geometry"}, "geometry"},
		// The list is closed: a type scoot does not know is not guessed at.
		{source.Column{Type: "some_clr_type"}, "some_clr_type"},
	}
	for _, c := range cases {
		c.source.Name = "the_column"
		_, err := definition.FromSQLServerTable([]source.Column{{Name: "id", Type: "int"}, c.source})
		var refused *definition.RefusedTypes
		if !errors.As(err, &refused) {
			t.Errorf("%s: error is %v, want refused types", c.source.Type, err)
			continue
		}
		if want := []definition.RefusedColumn{{Column: "the_column", Type: c.named}}; len(refused.Columns) != 1 || refused.Columns[0] != want[0] {
			t.Errorf("%s: refused %+v, want %+v", c.source.Type, refused.Columns, want)
		}
		for _, text := range []string{"the_column", c.named, "cast or drop the column in a query"} {
			if !strings.Contains(err.Error(), text) {
				t.Errorf("%s: the message does not say %q: %v", c.source.Type, text, err)
			}
		}
	}
}

// The step 1 spec, section 5 "Names, order, nullability": two extract
// columns whose names differ only by case, or a name over 128 characters, is
// an error.
func TestExtractColumnNamesMustBeDistinctIgnoringCaseAndFitSQLServer(t *testing.T) {
	longest := strings.Repeat("n", 128)
	if err := definition.CheckNames([]string{"id", "Name", "name_2", longest, "naïve", "NAÏVE2"}); err != nil {
		t.Errorf("valid names were refused: %v", err)
	}

	err := definition.CheckNames([]string{"id", "Name", "amount", "NAME", "name", "Amount", longest + "n"})
	var invalid *definition.InvalidNames
	if !errors.As(err, &invalid) {
		t.Fatalf("error is %v, want invalid names", err)
	}
	wantSame := [][]string{{"Name", "NAME", "name"}, {"amount", "Amount"}}
	if len(invalid.SameIgnoringCase) != 2 || strings.Join(invalid.SameIgnoringCase[0], ",") != strings.Join(wantSame[0], ",") ||
		strings.Join(invalid.SameIgnoringCase[1], ",") != strings.Join(wantSame[1], ",") {
		t.Errorf("same ignoring case = %v, want %v", invalid.SameIgnoringCase, wantSame)
	}
	if len(invalid.TooLong) != 1 || invalid.TooLong[0] != longest+"n" {
		t.Errorf("too long = %v", invalid.TooLong)
	}
	for _, text := range []string{"Name, NAME and name", "amount and Amount", "differ only by case", "129 characters", "128"} {
		if !strings.Contains(err.Error(), text) {
			t.Errorf("the message does not say %q: %v", text, err)
		}
	}

	// A name is measured as SQL Server measures it, in UTF-16 units: 64
	// characters outside the basic plane are 128, and one more is too long.
	if err := definition.CheckNames([]string{strings.Repeat("😀", 64)}); err != nil {
		t.Errorf("64 two-unit characters were refused: %v", err)
	}
	if err := definition.CheckNames([]string{strings.Repeat("😀", 64) + "x"}); err == nil {
		t.Error("129 UTF-16 units were accepted")
	}
}
