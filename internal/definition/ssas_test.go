package definition_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
)

// Every row of the declared-types table of the SSAS spec #123, section 10:
// the type a rowset's schema block declares decides the target type, in the
// schema's order, and every column is nullable.
func TestAnSSASStatementMapsByItsDeclaredTypes(t *testing.T) {
	cases := []struct{ xsd, want string }{
		{"xsd:long", "bigint"}, {"xsd:int", "bigint"}, {"xsd:short", "bigint"}, {"xsd:byte", "bigint"},
		{"xsd:unsignedInt", "bigint"}, {"xsd:unsignedShort", "bigint"}, {"xsd:unsignedByte", "bigint"},
		{"xsd:double", "float"}, {"xsd:float", "float"},
		{"xsd:decimal", "decimal(19,4)"},
		{"xsd:string", "nvarchar(4000)"},
		{"xsd:dateTime", "datetime2(6)"},
		{"xsd:boolean", "bit"},
	}
	var columns []source.Column
	var want []definition.Column
	for _, c := range cases {
		// The source's nullability is never copied.
		columns = append(columns, source.Column{Name: "Sales[" + c.xsd + "]", Type: c.xsd, Nullable: len(columns)%2 == 0})
		want = append(want, definition.Column{Name: "Sales[" + c.xsd + "]", Type: c.want, Nullable: true})
	}
	def, err := definition.FromSSASStatement(columns)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(def.Columns, want) {
		t.Errorf("got %+v\nwant %+v", def.Columns, want)
	}
	// Only the string carries a warning, and it names its column.
	if len(def.Warnings) != 1 || def.Warnings[0].Code != engine.WarnUnknownStringLength ||
		def.Warnings[0].Column == nil || *def.Warnings[0].Column != "Sales[xsd:string]" {
		t.Errorf("warnings: %+v", def.Warnings)
	}
}

// The list is closed: any other declared type is refused under its own
// name, and so is a column that declares none.
func TestAnSSASStatementRefusesEveryOtherDeclaredType(t *testing.T) {
	for xsd, named := range map[string]string{
		"xsd:unsignedLong": "xsd:unsignedLong", "xsd:base64Binary": "xsd:base64Binary", "xsd:date": "xsd:date",
		"xsd:integer": "xsd:integer", "uuid": "uuid", "long": "long", "xsd:Long": "xsd:Long", "": "of no declared type",
	} {
		_, err := definition.FromSSASStatement([]source.Column{{Name: "Ok", Type: "xsd:long"}, {Name: "Odd", Type: xsd}})
		var refused *definition.RefusedTypes
		if !errors.As(err, &refused) {
			t.Errorf("%q: got %v, want it refused", xsd, err)
			continue
		}
		if want := []definition.RefusedColumn{{Column: "Odd", Type: named}}; !reflect.DeepEqual(refused.Columns, want) {
			t.Errorf("%q: refused %+v, want %+v", xsd, refused.Columns, want)
		}
	}
}
