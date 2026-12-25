package definition_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/source"
)

// An Oracle NUMBER whose type can need more than 38 digits is one no decimal
// holds: it is refused unless the pipeline declares the column's type. A
// NUMBER of 38 digits or fewer is not.
func TestAnOracleNumberWiderThanADecimalIsRefusedUntilItsTypeIsDeclared(t *testing.T) {
	t.Parallel()
	number := func(precision, scale int) source.Column {
		return source.Column{Name: "MARK", Type: "NUMBER", Precision: precision, Scale: scale, Nullable: true}
	}
	no := false
	for name, c := range map[string]struct {
		column source.Column
		says   []string
	}{
		"NUMBER(38,-1)":  {number(38, -1), []string{"MARK is NUMBER(38,-1)", "39 digits", "nvarchar(40)"}},
		"NUMBER(38,-5)":  {number(38, -5), []string{"MARK is NUMBER(38,-5)", "43 digits", "nvarchar(44)"}},
		"NUMBER(1,-38)":  {number(1, -38), []string{"MARK is NUMBER(1,-38)", "39 digits"}},
		"NUMBER(*,-1)":   {number(0, -1), []string{"MARK is NUMBER(*,-1)", "39 digits"}},
		"NUMBER(*,-84)":  {number(0, -84), []string{"122 digits", "nvarchar(123)"}},
		"NUMBER(30,-8)":  {column: number(30, -8)},
		"NUMBER(38)":     {column: number(38, 0)},
		"NUMBER(38,38)":  {column: number(38, 38)},
		"NUMBER(38,127)": {column: number(38, 127)},
		"INTEGER":        {column: number(0, 0)},
		"NUMBER(*,40)":   {column: number(0, 40)},
		"NUMBER":         {column: source.Column{Name: "MARK", Type: "NUMBER", Unconstrained: true}},
		"FLOAT(126)":     {column: source.Column{Name: "MARK", Type: "FLOAT", Precision: 126}},
	} {
		def, err := definition.FromOracleTable([]source.Column{c.column})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		err = def.CheckWidth()
		if c.says == nil {
			if err != nil {
				t.Errorf("%s is refused: %v", name, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s is not refused", name)
			continue
		}
		for _, text := range c.says {
			if !strings.Contains(err.Error(), text) {
				t.Errorf("%s: the refusal does not say %q: %v", name, text, err)
			}
		}
		// A nullability alone declares no type.
		for _, o := range []struct {
			override definition.Override
			refused  bool
		}{
			{definition.Override{Column: "mark", Nullable: &no}, true},
			{definition.Override{Column: "mark", Type: "decimal(38,0)"}, false},
		} {
			over, err := def.Override([]definition.Override{o.override})
			if err != nil {
				t.Fatal(err)
			}
			if got := over.CheckWidth() != nil; got != o.refused {
				t.Errorf("%s under %+v: refused %t, want %t", name, o.override, got, o.refused)
			}
		}
	}
}
