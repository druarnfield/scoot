package definition

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
)

// Summary is a short text of changes, for the record of a pipeline run that
// applied them; empty when there are none.
func Summary(changes []Change) string {
	parts := make([]string, len(changes))
	for i, c := range changes {
		switch c.Change {
		case engine.ChangeClusteredIndexChanged:
			parts[i] = indexSummary(c)
		case engine.ChangeColumnAdded:
			parts[i] = fmt.Sprintf("added column %s %s", c.Column, c.To.Written())
		case engine.ChangeColumnRemoved:
			parts[i] = fmt.Sprintf("removed column %s %s", c.Column, c.From.Written())
		default:
			parts[i] = fmt.Sprintf("changed column %s from %s to %s", c.Column, c.From.Written(), c.To.Written())
		}
	}
	return strings.Join(parts, "; ")
}

// InOrderOf is the derived definition laid out as a table that already has
// its columns: the table's order and the table's spelling of each name. A
// whole-table switch needs the two tables alike column for column, and a
// definition that differs from the table only in order or in the case of a
// name is unchanged. Extract gives, for each column of the result, the
// extract's name for it. It is only for a definition with no changes.
func InOrderOf(live, derived Definition) (laid Definition, extract []string) {
	for _, l := range live.Columns {
		if at := derived.Find(l.Name); at >= 0 {
			c := derived.Columns[at]
			extract = append(extract, c.Name)
			c.Name = l.Name
			laid.Columns = append(laid.Columns, c)
		}
	}
	laid.DefaultCollation, laid.Warnings = derived.DefaultCollation, derived.Warnings
	return laid, extract
}

// SpelledAs is the derived definition with each column a table already has
// under the table's spelling of its name; the order and every other column
// are the derived definition's. Rows moved into a table are moved by column
// name, and a case-sensitive database tells the two spellings apart.
func SpelledAs(live, derived Definition) Definition {
	out := derived
	out.Columns = append([]Column(nil), derived.Columns...)
	for i, d := range out.Columns {
		if at := live.Find(d.Name); at >= 0 {
			out.Columns[i].Name = live.Columns[at].Name
		}
	}
	return out
}

// TruncateTable is the statement that removes every row of a table and
// keeps the table.
func TruncateTable(table Table) string { return "TRUNCATE TABLE " + table.Quoted() }

// SwitchTable is the statement that moves every row of one table into
// another, empty and alike, as a change of metadata.
func SwitchTable(from, to Table) string {
	return "ALTER TABLE " + from.Quoted() + " SWITCH TO " + to.Quoted()
}

// Find is the place of the column of a name, ignoring case as SQL Server's
// default collations do, or -1 when the definition has none.
func (d Definition) Find(name string) int {
	for i, c := range d.Columns {
		if strings.EqualFold(c.Name, name) {
			return i
		}
	}
	return -1
}

// Spelled is a list of column names, each as the definition spells it; a
// name the definition lacks stays as it was written. A nil list is nil.
func (d Definition) Spelled(names []string) []string {
	if names == nil {
		return nil
	}
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = name
		if at := d.Find(name); at >= 0 {
			out[i] = d.Columns[at].Name
		}
	}
	return out
}
