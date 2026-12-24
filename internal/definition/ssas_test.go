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
		want = append(want, definition.Column{Name: "Sales[" + c.xsd + "]", Type: c.want, Nullable: true, SourceType: c.xsd})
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
// name.
func TestAnSSASStatementRefusesEveryOtherDeclaredType(t *testing.T) {
	for xsd, named := range map[string]string{
		"xsd:unsignedLong": "xsd:unsignedLong", "xsd:base64Binary": "xsd:base64Binary", "xsd:date": "xsd:date",
		"xsd:integer": "xsd:integer", "uuid": "uuid", "long": "long", "xsd:Long": "xsd:Long",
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

// A column that declares no type, an MDX measure, lands as float with the
// warning undeclared_type, which names the column and says what a currency
// measure passes through and the override that reads it exactly (SSAS spec
// #123, section 10).
func TestAnUndeclaredSSASColumnLandsAsFloatWithAWarning(t *testing.T) {
	def, err := definition.FromSSASStatement([]source.Column{
		{Name: "[Product].[Category].[Category].[MEMBER_CAPTION]", Type: "xsd:string"},
		{Name: "[Measures].[Sales Amount]", Type: ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := (definition.Column{Name: "[Measures].[Sales Amount]", Type: "float", Nullable: true}); def.Columns[1] != want {
		t.Errorf("got %+v, want %+v", def.Columns[1], want)
	}
	var found []engine.Warning
	for _, w := range def.Warnings {
		if w.Code == engine.WarnUndeclaredType {
			found = append(found, w)
		}
	}
	if len(found) != 1 || found[0].Column == nil || *found[0].Column != "[Measures].[Sales Amount]" {
		t.Fatalf("warnings: %+v", def.Warnings)
	}
	for _, says := range []string{"[Measures].[Sales Amount]", "float", "a currency measure passes through a double", "decimal(19,4)", "exactly"} {
		if !strings.Contains(found[0].Message, says) {
			t.Errorf("the warning does not say %q: %s", says, found[0].Message)
		}
	}
}

// An override that declares a type silences undeclared_type; one that
// declares only nullability does not, since the column is still read as a
// double.
func TestOnlyADeclaredTypeSilencesUndeclaredType(t *testing.T) {
	columns := []source.Column{{Name: "[Measures].[Amount]", Type: ""}}
	no := false
	for name, c := range map[string]struct {
		override definition.Override
		typ      string
		warned   bool
	}{
		"a type":           {definition.Override{Column: "[measures].[amount]", Type: "decimal(19,4)"}, "decimal(19,4)", false},
		"nullability only": {definition.Override{Column: "[Measures].[Amount]", Nullable: &no}, "float", true},
	} {
		def, err := definition.FromSSASStatement(columns)
		if err != nil {
			t.Fatal(err)
		}
		def, err = def.Override([]definition.Override{c.override})
		if err != nil {
			t.Fatal(err)
		}
		if def.Columns[0].Type != c.typ {
			t.Errorf("%s: the column is %s, want %s", name, def.Columns[0].Type, c.typ)
		}
		if warned := len(def.Warnings) == 1 && def.Warnings[0].Code == engine.WarnUndeclaredType; warned != c.warned {
			t.Errorf("%s: warnings %+v, want warned %v", name, def.Warnings, c.warned)
		}
	}
}
