package definition_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/source"
)

// The target definition of a pipeline that reads CSV comes from its
// declaration (file sources spec #394, section 16): the columns listed are
// the whole table, each of the type it declares and nullable unless it says
// otherwise.
func TestTheDefinitionOfDeclaredFileColumnsIsTheDeclaration(t *testing.T) {
	def, err := definition.FromFileColumns([]source.Column{
		{Name: "order_no", Type: "NVARCHAR(20)", Nullable: true},
		{Name: "units", Type: "int", Nullable: true},
		{Name: "net", Type: "decimal(18, 2)", Nullable: false},
		{Name: "region", Type: "varchar(3)", Nullable: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range def.Columns {
		null := "NULL"
		if !c.Nullable {
			null = "NOT NULL"
		}
		// A declared type is converted to and checked as a column
		// override's is.
		if c.Declared == nil || c.Declared.String() != c.Type || c.SourceType != "" {
			t.Errorf("column %s declares %v and came from the source type %q, want its own type declared and no source type", c.Name, c.Declared, c.SourceType)
		}
		got = append(got, c.Name+" "+c.Type+" "+null)
	}
	want := "order_no nvarchar(20) NULL, units int NULL, net decimal(18,2) NOT NULL, region varchar(3) NULL"
	if strings.Join(got, ", ") != want {
		t.Errorf("the definition is %s\nwant %s", strings.Join(got, ", "), want)
	}
	if len(def.Warnings) != 0 {
		t.Errorf("it warns: %+v", def.Warnings)
	}
	// The check before writing tests a char or varchar against the target's
	// code page, as it does an override's.
	if !def.NeedsCodePage() {
		t.Error("a declared varchar is not tested against the code page")
	}
}

func TestADeclaredFileColumnOfATypeScootCannotWriteIsRefused(t *testing.T) {
	_, err := definition.FromFileColumns([]source.Column{{Name: "units", Type: "number"}})
	if err == nil || !strings.Contains(err.Error(), "units") || !strings.Contains(err.Error(), "number") {
		t.Errorf("got %v, want an error that names the column and the type", err)
	}
}
