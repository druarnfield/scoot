package definition

import (
	"fmt"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
)

// SSASDecimal is where an xsd:decimal lands: Tabular's fixed decimal
// exactly.
const SSASDecimal = "decimal(19,4)"

// FromSSASStatement derives the target definition of a DAX or MDX statement
// from the columns its rowset's schema block declares, never from a row:
// the columns' names as given (see NameSSASColumns) and the server's order,
// every column nullable, each declared type
// by the closed table of the SSAS spec #123, section 10. A column's Type is
// the XML Schema type as the schema block writes it ("xsd:long"). Any other
// type is refused under that name. A string carries a warning: the schema
// block does not say how long it is. A column with no declared type, an MDX
// measure, lands as float, with a warning that names the override which
// reads it exactly.
func FromSSASStatement(columns []source.Column) (Definition, error) {
	var def Definition
	var refused []RefusedColumn
	for _, c := range columns {
		if c.Type == "" {
			name := c.Name
			def.Columns = append(def.Columns, Column{Name: c.Name, Type: "float", Nullable: true})
			def.Warnings = append(def.Warnings, engine.Warning{
				Code: engine.WarnUndeclaredType, Column: &name,
				Message: fmt.Sprintf("%s is a measure whose type the server does not declare, and lands as float: a currency measure passes through a double on its way; "+
					"declare its type as %s under the pipeline's columns to read it exactly", c.Name, SSASDecimal),
			})
			continue
		}
		typ, ok := ssasType(c.Type)
		if !ok {
			refused = append(refused, RefusedColumn{Column: c.Name, Type: c.Type})
			continue
		}
		def.Columns = append(def.Columns, Column{Name: c.Name, Type: typ, Nullable: true, SourceType: c.Type})
		if typ == UnknownLengthString {
			name := c.Name
			def.Warnings = append(def.Warnings, engine.Warning{
				Code: engine.WarnUnknownStringLength, Column: &name,
				Message: fmt.Sprintf("%s is a string whose length an SSAS result does not give, and lands as %s; declare its type under the pipeline's columns to give it its own", c.Name, UnknownLengthString),
			})
		}
	}
	if refused != nil {
		return Definition{}, &RefusedTypes{Columns: refused}
	}
	return def, nil
}

// ssasType is the target type of a declared XML Schema type, when it is one
// of the closed list.
func ssasType(xsdType string) (string, bool) {
	switch xsdType {
	case "xsd:long", "xsd:int", "xsd:short", "xsd:byte",
		"xsd:unsignedInt", "xsd:unsignedShort", "xsd:unsignedByte":
		return "bigint", true
	case "xsd:double", "xsd:float":
		return "float", true
	case "xsd:decimal":
		return SSASDecimal, true
	case "xsd:string":
		return UnknownLengthString, true
	case "xsd:dateTime":
		return "datetime2(6)", true
	case "xsd:boolean":
		return "bit", true
	}
	return "", false
}
