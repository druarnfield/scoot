package definition

import (
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// Change is one difference between a live table and the definition derived
// for it.
type Change struct {
	Change engine.DefinitionChangeCode
	// Column is the column's name: the extract's spelling, or the live
	// table's for a removed column.
	Column string
	// From is the live table's column, nil for an added column; To is the
	// derived one, nil for a removed column. Both are nil for a change to
	// the clustered index, and Column is empty.
	From, To *Column
	// FromIndex and ToIndex are the key columns of the live table's
	// clustered index and of the declared one, for a change to the index;
	// nil on a side that is a heap.
	FromIndex, ToIndex []string
}

// Compare lists how a derived definition differs from the live table's
// columns. A derived char or varchar column with no collation is compared in
// the derived definition's DefaultCollation. Columns match by name ignoring case, and column order never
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
		fromBase, fromCollation := splitCollation(from.Type)
		toBase, toCollation := splitCollation(to.Type)
		// A char or varchar column written plain, as a column override's
		// is, takes the database's default collation. It shows as a plain
		// type on both sides unless the collations differ; then both sides
		// show theirs in full.
		if toCollation == "" && fromCollation != "" && derived.DefaultCollation != "" && codePageString(toBase) {
			toCollation = derived.DefaultCollation
			if strings.EqualFold(fromCollation, toCollation) {
				from.Type = fromBase
			} else {
				to.Type = collated(toBase, toCollation)
			}
		}
		switch {
		// A char or varchar column's collation is part of its type, and SQL
		// Server compares type and collation names ignoring case.
		case !strings.EqualFold(fromBase, toBase) || !strings.EqualFold(fromCollation, toCollation):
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
	return "ALTER TABLE " + table.Quoted() + " ADD " + sqltext.Bracket(c.Name) + " " + c.Type + " NULL"
}

// OfLiveTable is the definition a live table has, from its columns as SQL
// Server's metadata gives them: each type as T-SQL writes it, and its own
// nullability. A char or varchar column's type includes its effective
// collation, because the collation fixes which characters the column can
// hold. An nchar or nvarchar column's does not, because scoot never writes a
// collation on one: it is the column's Collation, which is no part of the
// definition. A type scoot never writes is given by name, so it differs from
// every type scoot would write.
func OfLiveTable(columns []source.Column) Definition {
	var def Definition
	for _, c := range columns {
		column := Column{Name: c.Name, Type: sqlServerTypeText(c), Nullable: c.Nullable}
		switch strings.ToLower(c.Type) {
		case "char", "varchar":
			column.Type = collated(column.Type, c.Collation)
		case "nchar", "nvarchar":
			column.Collation = c.Collation
		}
		def.Columns = append(def.Columns, column)
	}
	return def
}
