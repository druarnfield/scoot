package definition

import (
	"strings"

	"github.com/druarnfield/scoot/internal/source"
)

// FromLiveTable is the definition a table on the instance has now, from its
// own column metadata: each type as T-SQL writes it and each column's real
// nullability. A char or varchar column's type includes its effective
// collation, because the collation fixes which characters the column can
// hold. An nchar or nvarchar column's does not: scoot never writes a
// collation on one, and its collation is never compared.
func FromLiveTable(columns []source.Column) Definition {
	var def Definition
	for _, c := range columns {
		typ := sqlServerTypeText(c)
		switch strings.ToLower(c.Type) {
		case "char", "varchar":
			typ = collated(typ, c.Collation)
		}
		def.Columns = append(def.Columns, Column{Name: c.Name, Type: typ, Nullable: c.Nullable})
	}
	return def
}

// ChangeKind is a kind of difference between a derived definition and a
// live table.
type ChangeKind string

const (
	ColumnAdded        ChangeKind = "column_added"
	ColumnRemoved      ChangeKind = "column_removed"
	TypeChanged        ChangeKind = "type_changed"
	NullabilityChanged ChangeKind = "nullability_changed"
)

// Change is one difference between a derived definition and a live table.
type Change struct {
	Kind ChangeKind
	// Column is the column's name: the extract's spelling, or the live
	// table's for a column the extract no longer has.
	Column string
	// From is the live column and To the derived one; each is nil where
	// that side has no such column.
	From, To *Column
}

// Compare lists how a derived definition differs from the live table. The
// columns match by name ignoring case, and column order never counts. A
// type's length, precision and a char or varchar column's collation are all
// part of its type: any difference is a type change, in either direction.
// The changes are in the derived definition's column order, then the
// columns only the live table has.
func Compare(live, derived Definition) []Change {
	var changes []Change
	seen := map[string]bool{}
	for _, to := range derived.Columns {
		key := strings.ToLower(to.Name)
		seen[key] = true
		from, found := live.column(key)
		if !found {
			changes = append(changes, Change{Kind: ColumnAdded, Column: to.Name, To: &to})
			continue
		}
		// SQL Server compares type and collation names ignoring case.
		if !strings.EqualFold(from.Type, to.Type) {
			changes = append(changes, Change{Kind: TypeChanged, Column: to.Name, From: &from, To: &to})
		}
		if from.Nullable != to.Nullable {
			changes = append(changes, Change{Kind: NullabilityChanged, Column: to.Name, From: &from, To: &to})
		}
	}
	for _, from := range live.Columns {
		if !seen[strings.ToLower(from.Name)] {
			changes = append(changes, Change{Kind: ColumnRemoved, Column: from.Name, From: &from})
		}
	}
	return changes
}

// column finds a column by its lower-cased name.
func (d Definition) column(key string) (Column, bool) {
	for _, c := range d.Columns {
		if strings.ToLower(c.Name) == key {
			return c, true
		}
	}
	return Column{}, false
}
