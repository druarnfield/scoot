package definition

import (
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
)

// Change is one difference between a live table and the definition derived
// for it.
type Change struct {
	Change engine.DefinitionChangeCode
	// Column is the column's name: the extract's spelling, or the live
	// table's for a removed column.
	Column string
	// From is the live table's column, nil for an added column; To is the
	// derived one, nil for a removed column.
	From, To *Column
}

// Compare lists how a derived definition differs from the live table's
// columns. Columns match by name ignoring case, and column order never
// counts. Changed and added columns come first, in the derived definition's
// order, then removed columns in the live table's.
func Compare(live, derived Definition) []Change {
	var changes []Change
	matched := make([]bool, len(live.Columns))
	for _, to := range derived.Columns {
		at := -1
		for i, from := range live.Columns {
			if strings.EqualFold(from.Name, to.Name) {
				at = i
				break
			}
		}
		if at < 0 {
			changes = append(changes, Change{Change: engine.ChangeColumnAdded, Column: to.Name, To: &to})
			continue
		}
		matched[at] = true
		from := live.Columns[at]
		switch {
		case from.Type != to.Type:
			changes = append(changes, Change{Change: engine.ChangeTypeChanged, Column: to.Name, From: &from, To: &to})
		case from.Nullable != to.Nullable:
			changes = append(changes, Change{Change: engine.ChangeNullabilityChanged, Column: to.Name, From: &from, To: &to})
		}
	}
	for i, from := range live.Columns {
		if !matched[i] {
			changes = append(changes, Change{Change: engine.ChangeColumnRemoved, Column: from.Name, From: &from})
		}
	}
	return changes
}

// Written is the column's type as a statement or a message writes it, NOT
// NULL included.
func (c Column) Written() string {
	if c.Nullable {
		return c.Type
	}
	return c.Type + " NOT NULL"
}

// Max says the column lands as a max type: varchar(max), nvarchar(max) or
// varbinary(max).
func (c Column) Max() bool { return strings.Contains(strings.ToLower(c.Type), "(max)") }

// AddColumn is the statement that adds a column to a table that exists: at
// the end and nullable, so the rows the table holds are given NULL.
func AddColumn(table Table, c Column) string {
	return "ALTER TABLE " + table.Quoted() + " ADD " + bracket(c.Name) + " " + c.Type + " NULL"
}

// OfLiveTable is the definition a live table has, from its columns as SQL
// Server's metadata gives them: each type written as a derived definition
// writes it, and its own nullability. A type scoot never writes is given by
// name, so it differs from every type scoot would write.
func OfLiveTable(columns []source.Column) Definition {
	var def Definition
	for _, c := range columns {
		typ, ok := sqlServerType(c)
		if !ok {
			typ = strings.ToLower(c.Type)
		}
		def.Columns = append(def.Columns, Column{Name: c.Name, Type: typ, Nullable: c.Nullable})
	}
	return def
}
