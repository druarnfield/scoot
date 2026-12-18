package definition

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
)

// FromLiveTable is the definition a table has now, from its own column
// metadata: its names, its order, each column's type as DDL would write it
// and its true nullability. It is what a derived definition is compared
// with; nothing is refused, because the table is already there.
func FromLiveTable(columns []source.Column) Definition {
	var def Definition
	for _, c := range columns {
		def.Columns = append(def.Columns, Column{Name: c.Name, Type: liveType(c), Nullable: c.Nullable})
	}
	return def
}

// liveType writes the type of a live column as DDL writes it, for every
// SQL Server type, so a column changed by hand to a type scoot would never
// write still shows as what it is.
func liveType(c source.Column) string {
	name := strings.ToLower(c.Type)
	length := func() string {
		if c.Length < 0 {
			return name + "(max)"
		}
		return fmt.Sprintf("%s(%d)", name, c.Length)
	}
	switch name {
	case "nchar", "nvarchar", "binary", "varbinary":
		return length()
	case "char", "varchar":
		// The collation fixes the code page, so it is part of the type.
		if c.Collation != "" {
			return length() + " COLLATE " + c.Collation
		}
		return length()
	case "decimal", "numeric":
		return fmt.Sprintf("%s(%d,%d)", name, c.Precision, c.Scale)
	case "datetime2", "time", "datetimeoffset":
		return fmt.Sprintf("%s(%d)", name, c.Scale)
	}
	return name
}

// Change is one difference between a table as it stands and the definition
// derived for it.
type Change struct {
	Kind engine.DefinitionChangeCode
	// Column is the column's name: the extract's spelling, or the table's
	// for a column the extract lacks.
	Column string
	// From is the column as the table has it; nil for an added column. To
	// is the column as derived; nil for a removed one.
	From, To *Column
}

// Changes compares a table as it stands with the definition derived for it.
// Columns match by name ignoring case, and column order never counts. The
// changes come in a fixed order: changed and added columns in the derived
// definition's order, then removed columns in the table's.
func Changes(live, derived Definition) []Change {
	var changes []Change
	matched := map[int]bool{}
	for i := range derived.Columns {
		to := &derived.Columns[i]
		var from *Column
		for j := range live.Columns {
			if strings.EqualFold(live.Columns[j].Name, to.Name) {
				from = &live.Columns[j]
				matched[j] = true
				break
			}
		}
		switch {
		case from == nil:
			changes = append(changes, Change{Kind: engine.ChangeColumnAdded, Column: to.Name, To: to})
		case from.Type != to.Type:
			changes = append(changes, Change{Kind: engine.ChangeTypeChanged, Column: to.Name, From: from, To: to})
		case from.Nullable != to.Nullable:
			changes = append(changes, Change{Kind: engine.ChangeNullabilityChanged, Column: to.Name, From: from, To: to})
		}
	}
	for j := range live.Columns {
		if !matched[j] {
			from := &live.Columns[j]
			changes = append(changes, Change{Kind: engine.ChangeColumnRemoved, Column: from.Name, From: from})
		}
	}
	return changes
}

// Summary is a short text of changes, for the record of a pipeline run that
// applied them; empty when there are none.
func Summary(changes []Change) string {
	parts := make([]string, len(changes))
	for i, c := range changes {
		switch c.Kind {
		case engine.ChangeColumnAdded:
			parts[i] = fmt.Sprintf("added %s %s", c.Column, c.To.text())
		case engine.ChangeColumnRemoved:
			parts[i] = fmt.Sprintf("removed %s %s", c.Column, c.From.text())
		default:
			parts[i] = fmt.Sprintf("changed %s from %s to %s", c.Column, c.From.text(), c.To.text())
		}
	}
	return strings.Join(parts, "; ")
}

// text is a column's type and nullability as DDL writes them.
func (c *Column) text() string {
	if c.Nullable {
		return c.Type + " NULL"
	}
	return c.Type + " NOT NULL"
}

// InOrderOf is the derived definition laid out as a table that already has
// its columns: the table's order and the table's spelling of each name. A
// whole-table switch needs the two tables alike column for column, and a
// definition that differs from the table only in order or in the case of a
// name is unchanged. Extract gives, for each column of the result, the
// extract's name for it. It is only for a definition with no changes.
func InOrderOf(live, derived Definition) (laid Definition, extract []string) {
	for _, l := range live.Columns {
		for _, d := range derived.Columns {
			if strings.EqualFold(l.Name, d.Name) {
				laid.Columns = append(laid.Columns, Column{Name: l.Name, Type: d.Type, Nullable: d.Nullable})
				extract = append(extract, d.Name)
				break
			}
		}
	}
	return laid, extract
}

// TruncateTable is the statement that removes every row of a table and
// keeps the table.
func TruncateTable(table Table) string { return "TRUNCATE TABLE " + table.Quoted() }

// SwitchTable is the statement that moves every row of one table into
// another, empty and alike, as a change of metadata.
func SwitchTable(from, to Table) string {
	return "ALTER TABLE " + from.Quoted() + " SWITCH TO " + to.Quoted()
}
