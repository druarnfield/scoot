package definition

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// Table is a table on the environment's instance, by its three parts.
type Table struct {
	Database, Schema, Name string
}

// String is the table as one three-part name, in the spelling it was given.
func (t Table) String() string { return t.Database + "." + t.Schema + "." + t.Name }

// Key is the three-part name lower-cased: how a target is recorded and
// compared.
func (t Table) Key() string { return strings.ToLower(t.String()) }

// Quoted is the three-part name with every part in brackets, for a
// statement.
func (t Table) Quoted() string {
	return sqltext.Bracket(t.Database) + "." + sqltext.Bracket(t.Schema) + "." + sqltext.Bracket(t.Name)
}

// Column is one column of a target definition.
type Column struct {
	// Name is the extract's name for the column, exactly.
	Name string
	// Type is the type as the DDL writes it.
	Type     string
	Nullable bool
	// Overridden says a column override declares the column's type, its
	// nullability or both.
	Overridden bool
	// Declared is the type a column override declares; nil when the type
	// is derived from the source.
	Declared *WritableType
	// OracleDate says the column holds Oracle dates and how the staged
	// extract holds them; empty for any other column.
	OracleDate OracleDate
}

// Definition is a target definition: the columns in the extract's order.
type Definition struct {
	Columns []Column
	// DefaultCollation is the default collation of the target's database:
	// the collation of every char or varchar column written without one,
	// which is how a column override's is written. Empty when it is not
	// known.
	DefaultCollation string
	// Warnings are what deriving the definition found to review: nothing in
	// them stops a run.
	Warnings []engine.Warning
}

// Names are the column names, in order.
func (d Definition) Names() []string {
	names := make([]string, len(d.Columns))
	for i, c := range d.Columns {
		names[i] = c.Name
	}
	return names
}

// RefusedTypes is the error for source columns whose types scoot cannot
// carry to a target.
type RefusedTypes struct {
	// Columns are the refused columns, each with its source type.
	Columns []RefusedColumn
}

// RefusedColumn is one column with a refused type.
type RefusedColumn struct {
	Column, Type string
}

func (e *RefusedTypes) Error() string {
	parts := make([]string, len(e.Columns))
	for i, c := range e.Columns {
		parts[i] = fmt.Sprintf("column %s is %s", c.Column, c.Type)
	}
	noun := "a type"
	if len(parts) > 1 {
		noun = "types"
	}
	return fmt.Sprintf("%s scoot cannot carry to a target: %s; cast or drop the column in a query", noun, strings.Join(parts, ", "))
}

// FromSQLServerTable derives the target definition of a SQL Server table
// from its columns: the source's names and order, each type as the mapping
// table of sqlserver.go gives it, every column nullable.
func FromSQLServerTable(columns []source.Column) (Definition, error) {
	var def Definition
	var refused []RefusedColumn
	for _, c := range columns {
		typ, ok := sqlServerType(c)
		if !ok {
			refused = append(refused, RefusedColumn{Column: c.Name, Type: sqlServerTypeText(c)})
			continue
		}
		def.Columns = append(def.Columns, Column{Name: c.Name, Type: typ, Nullable: true})
	}
	if refused != nil {
		return Definition{}, &RefusedTypes{Columns: refused}
	}
	return def, nil
}

// CreateTable is the statement that creates a table with a definition, as a
// bare heap.
func CreateTable(table Table, def Definition) string {
	cols := make([]string, len(def.Columns))
	for i, c := range def.Columns {
		null := "NULL"
		if !c.Nullable {
			null = "NOT NULL"
		}
		cols[i] = sqltext.Bracket(c.Name) + " " + c.Type + " " + null
	}
	return "CREATE TABLE " + table.Quoted() + " (" + strings.Join(cols, ", ") + ")"
}

// DropTable is the statement that drops a table if it is there.
func DropTable(table Table) string { return "DROP TABLE IF EXISTS " + table.Quoted() }

// RenameTable is the statement that gives a table a new name in its own
// schema.
func RenameTable(table Table, name string) string {
	return fmt.Sprintf("EXEC %s.sys.sp_rename %s, %s", sqltext.Bracket(table.Database),
		sqltext.NString(sqltext.Bracket(table.Schema)+"."+sqltext.Bracket(table.Name)), sqltext.NString(name))
}

// InsertFrom is the statement that adds every row of one table to another
// that has the same columns, under a table lock so the insert is minimally
// logged where the recovery model allows. Columns are matched by name: their
// order in the two tables never counts.
func InsertFrom(target, from Table, def Definition) string {
	names := make([]string, len(def.Columns))
	for i, c := range def.Columns {
		names[i] = sqltext.Bracket(c.Name)
	}
	list := strings.Join(names, ", ")
	return "INSERT INTO " + target.Quoted() + " WITH (TABLOCK) (" + list + ") SELECT " + list + " FROM " + from.Quoted()
}

// DeleteGroups is the statement that deletes from a target the rows of
// every group present in another table with the same grouping columns, under
// a table lock. A group matches through INTERSECT, so a NULL in a grouping
// column matches a NULL: plain equality would leave such rows in place.
func DeleteGroups(target, from Table, groupBy []string) string {
	return "DELETE t FROM " + target.Quoted() + " AS t WITH (TABLOCK) INNER JOIN (" + groups(from, groupBy) + ") AS k ON EXISTS (SELECT " +
		qualified("t", groupBy) + " INTERSECT SELECT " + qualified("k", groupBy) + ")"
}

// DeleteKeys deletes from a target the rows whose key is in another table.
// No key holds a NULL, so plain equality matches them. PROTOTYPE (#258).
func DeleteKeys(target, from Table, key []string) string {
	on := make([]string, len(key))
	for i, name := range key {
		on[i] = "t." + sqltext.Bracket(name) + " = k." + sqltext.Bracket(name)
	}
	return "DELETE t FROM " + target.Quoted() + " AS t WITH (TABLOCK) INNER JOIN " + from.Quoted() + " AS k ON " + strings.Join(on, " AND ")
}

// DropOlderVersions deletes every row of a table that has a newer one with
// its key. Rows that are the newest together all stay. PROTOTYPE (#258).
func DropOlderVersions(table Table, key []string, by string) string {
	return "WITH v AS (SELECT RANK() OVER (PARTITION BY " + qualified("l", key) + " ORDER BY l." + sqltext.Bracket(by) + " DESC) AS place FROM " +
		table.Quoted() + " AS l) DELETE FROM v WHERE place > 1"
}

// DuplicateKeys is the query that counts the keys more than one row of a
// table has, and the rows that have them: as the server compares them, in the
// target's collation. PROTOTYPE (#258).
func DuplicateKeys(table Table, key []string) string {
	return "SELECT COUNT_BIG(*), COALESCE(SUM(n), 0) FROM (SELECT COUNT_BIG(*) AS n FROM " + table.Quoted() + " AS l GROUP BY " + qualified("l", key) + " HAVING COUNT_BIG(*) > 1) AS d"
}

// CountGroups is the query that counts the groups present in a table: the
// distinct values of its grouping columns, a NULL being a value.
func CountGroups(table Table, groupBy []string) string {
	return "SELECT COUNT_BIG(*) FROM (" + groups(table, groupBy) + ") AS k"
}

func groups(table Table, groupBy []string) string {
	names := make([]string, len(groupBy))
	for i, name := range groupBy {
		names[i] = sqltext.Bracket(name)
	}
	return "SELECT DISTINCT " + strings.Join(names, ", ") + " FROM " + table.Quoted()
}

func qualified(alias string, columns []string) string {
	names := make([]string, len(columns))
	for i, name := range columns {
		names[i] = alias + "." + sqltext.Bracket(name)
	}
	return strings.Join(names, ", ")
}

// CreateSchema is the statement that creates a schema in a database.
func CreateSchema(database, schema string) string {
	return fmt.Sprintf("EXEC %s.sys.sp_executesql %s", sqltext.Bracket(database), sqltext.NString("CREATE SCHEMA "+sqltext.Bracket(schema)))
}

// LoadTablePrefix starts every load table's name.
const LoadTablePrefix = "scoot_load_"

// maxName is the longest name SQL Server gives a table, in UTF-16 code
// units: a name is an nvarchar(128).
const maxName = 128

// LoadTable is the load table of a target: in the target's own database and
// schema, named scoot_load_<target table>. A target name too long for that
// is cut, between characters, and ends in a hash of the whole name.
func LoadTable(target Table) Table {
	name := LoadTablePrefix + target.Name
	if units(name) > maxName {
		sum := sha256.Sum256([]byte(strings.ToLower(target.Name)))
		hash := hex.EncodeToString(sum[:8])
		keep := maxName - len(LoadTablePrefix) - 1 - len(hash)
		var kept []rune
		for _, r := range target.Name {
			if keep -= utf16.RuneLen(r); keep < 0 {
				break
			}
			kept = append(kept, r)
		}
		name = LoadTablePrefix + string(kept) + "_" + hash
	}
	return Table{Database: target.Database, Schema: target.Schema, Name: name}
}

// units is a string's length in UTF-16 code units, which is how SQL Server
// counts a name.
func units(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}
