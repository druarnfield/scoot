package definition

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
)

// Override is a column override as a pipeline declares it: the type, the
// nullability or both of one target column.
type Override struct {
	// Column is the column's name as the file writes it. It matches an
	// extract column ignoring case.
	Column string
	// Type is the declared type, written as in T-SQL; empty when the
	// override declares none.
	Type string
	// Nullable is the declared nullability; nil when the override declares
	// none.
	Nullable *bool
}

// MissingOverrideColumns is the error for column overrides that name
// columns the extract lacks.
type MissingOverrideColumns struct {
	// Columns are the names, as the file writes them.
	Columns []string
}

func (e *MissingOverrideColumns) Error() string {
	if len(e.Columns) == 1 {
		return fmt.Sprintf("columns names %s, which the extract lacks", e.Columns[0])
	}
	return fmt.Sprintf("columns names %s, which the extract lacks", list(e.Columns))
}

// Override is the definition with a pipeline's column overrides applied:
// each one replaces the type, the nullability or both of the extract column
// its name matches ignoring case, and no other column changes. A column
// keeps the extract's name: an override never renames. An overridden char
// or varchar is written without a collation, so it takes the target
// database's default. A warning about a column an override names is
// silenced, except unknown_string_length and undeclared_type under an
// override that declares no type; the others are kept. The error is a *MissingOverrideColumns
// when an override names a column the extract lacks.
func (d Definition) Override(overrides []Override) (Definition, error) {
	out := Definition{Columns: append([]Column(nil), d.Columns...), DefaultCollation: d.DefaultCollation}
	var missing []string
	for _, o := range overrides {
		at := out.Find(o.Column)
		if at < 0 {
			missing = append(missing, o.Column)
			continue
		}
		c := &out.Columns[at]
		c.Overridden = true
		if o.Type != "" {
			declared, err := ParseWritableType(o.Type)
			if err != nil {
				return Definition{}, fmt.Errorf("the override of column %s: %w", c.Name, err)
			}
			c.Type, c.Declared = declared.String(), &declared
		}
		if o.Nullable != nil {
			c.Nullable = *o.Nullable
		}
	}
	if missing != nil {
		return Definition{}, &MissingOverrideColumns{Columns: missing}
	}
	for _, w := range d.Warnings {
		silenced := false
		for _, c := range out.Columns {
			if !c.Overridden || w.Column == nil || !strings.EqualFold(c.Name, *w.Column) {
				continue
			}
			// An unknown length stays unknown, and an undeclared type
			// read as a double, until a type is declared.
			silenced = c.Declared != nil || w.Code != engine.WarnUnknownStringLength && w.Code != engine.WarnUndeclaredType
			break
		}
		if !silenced {
			out.Warnings = append(out.Warnings, w)
		}
	}
	return out, nil
}
