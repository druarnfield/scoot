package definition

import (
	"fmt"

	"github.com/druarnfield/scoot/internal/source"
)

// NamePartType is the type of a name part's column: its text exactly as
// matched, in the longest type SQL Server takes as the key of an index (ADR
// 0024).
const NamePartType = "nvarchar(450)"

// FromFileColumns derives the target definition of a pipeline that reads
// data files whose columns it declares, CSV and Excel (file sources spec
// #394, section 16): the declaration is the definition. A column's Type is
// the type as the pipeline writes it, and Nullable what it declares. Each
// column's type is a declared one, so the check before writing tests it as
// it does a column override's. No column has a source type: the data file
// states none.
func FromFileColumns(columns []source.Column) (Definition, error) {
	var def Definition
	for _, c := range columns {
		declared, err := ParseWritableType(c.Type)
		if err != nil {
			return Definition{}, fmt.Errorf("column %s: %w", c.Name, err)
		}
		def.Columns = append(def.Columns, Column{Name: c.Name, Type: declared.String(), Nullable: c.Nullable, Declared: &declared})
	}
	return def, nil
}
