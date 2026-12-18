package definition

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// ClusteredIndexName is the name of the clustered index scoot builds. An
// index's name is its table's own, so every target's index has this one.
const ClusteredIndexName = "scoot_clustered"

// MaxKeyBytes is the most bytes SQL Server gives a clustered index key.
const MaxKeyBytes = 900

// Index is a live table's clustered index.
type Index struct {
	Name string
	// Columns are the key columns, in key order.
	Columns []string
	// Plain says the index is as scoot writes one: rowstore, not unique,
	// every key column ascending, and no constraint's.
	Plain bool
	// Constraint says the index belongs to a primary key or unique
	// constraint, and is dropped by dropping that.
	Constraint bool
}

// InvalidClusteredIndex is the error for a declared clustered index that
// cannot be built on the definition.
type InvalidClusteredIndex struct {
	// Missing are the listed columns the extract lacks, as declared.
	Missing []string
	// Max are the listed columns that land as a max type.
	Max []KeyColumn
	// Key is every key column with its size and Bytes their sum, filled
	// when the key is over MaxKeyBytes.
	Key   []KeyColumn
	Bytes int
}

// KeyColumn is one key column: its type as the DDL writes it and the most
// bytes it holds.
type KeyColumn struct {
	Column, Type string
	Bytes        int
}

func (e *InvalidClusteredIndex) Error() string {
	var problems []string
	if len(e.Missing) == 1 {
		problems = append(problems, "column "+e.Missing[0]+" is not in the extract")
	} else if len(e.Missing) > 1 {
		problems = append(problems, "columns "+strings.Join(e.Missing, ", ")+" are not in the extract")
	}
	if len(e.Max) > 0 {
		parts := make([]string, len(e.Max))
		for i, c := range e.Max {
			parts[i] = fmt.Sprintf("%s (%s)", c.Column, c.Type)
		}
		if len(parts) == 1 {
			problems = append(problems, "column "+parts[0]+" lands as a max type, which cannot be a key column")
		} else {
			problems = append(problems, "columns "+strings.Join(parts, ", ")+" land as a max type, which cannot be a key column")
		}
	}
	if e.Bytes > MaxKeyBytes {
		parts := make([]string, len(e.Key))
		for i, c := range e.Key {
			parts[i] = fmt.Sprintf("%s (%s, %s)", c.Column, c.Type, bytesText(c.Bytes))
		}
		problems = append(problems, fmt.Sprintf("the key can be %d bytes, over the %d a clustered index key may be: %s",
			e.Bytes, MaxKeyBytes, strings.Join(parts, ", ")))
	}
	return strings.Join(problems, "; ")
}

func bytesText(n int) string {
	if n == 1 {
		return "1 byte"
	}
	return strconv.Itoa(n) + " bytes"
}

// ClusteredIndex is the key of the clustered index a pipeline declares, in
// the definition's spelling: a declared column matches a column of the
// definition ignoring case. It is nil when none is declared: the target is
// a heap. A key that names a column the definition lacks, or one that lands
// as a max type, or that can hold more than MaxKeyBytes, is an
// *InvalidClusteredIndex.
func ClusteredIndex(def Definition, declared []string) ([]string, error) {
	if len(declared) == 0 {
		return nil, nil
	}
	var (
		key     []string
		sized   []KeyColumn
		invalid InvalidClusteredIndex
		total   int
	)
	for _, written := range declared {
		at := -1
		for i, c := range def.Columns {
			if strings.EqualFold(c.Name, written) {
				at = i
				break
			}
		}
		if at < 0 {
			invalid.Missing = append(invalid.Missing, written)
			continue
		}
		c := def.Columns[at]
		if c.Max() {
			invalid.Max = append(invalid.Max, KeyColumn{Column: c.Name, Type: c.Type})
			continue
		}
		n := keyBytes(c.Type)
		total += n
		key = append(key, c.Name)
		sized = append(sized, KeyColumn{Column: c.Name, Type: c.Type, Bytes: n})
	}
	if invalid.Missing == nil && invalid.Max == nil && total > MaxKeyBytes {
		invalid.Key, invalid.Bytes = sized, total
	}
	if invalid.Missing != nil || invalid.Max != nil || invalid.Bytes > 0 {
		return nil, &invalid
	}
	return key, nil
}

// keyBytes is the most bytes a column of a type holds in an index key, the
// type given as the DDL writes it. A type it does not know counts nothing.
func keyBytes(written string) int {
	base, _ := splitCollation(written)
	name, rest, _ := strings.Cut(strings.ToLower(base), "(")
	var args []int
	for _, a := range strings.Split(strings.TrimSuffix(rest, ")"), ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(a)); err == nil {
			args = append(args, n)
		}
	}
	// arg is the type's first argument, or what the type takes without one.
	arg := func(otherwise int) int {
		if len(args) > 0 {
			return args[0]
		}
		return otherwise
	}
	// fractional is a size that grows with fractional-second digits.
	fractional := func(least int) int {
		switch p := arg(7); {
		case p <= 2:
			return least
		case p <= 4:
			return least + 1
		}
		return least + 2
	}
	switch name {
	case "bit", "tinyint":
		return 1
	case "smallint":
		return 2
	case "int", "real", "smallmoney", "smalldatetime":
		return 4
	case "bigint", "money", "datetime":
		return 8
	case "float":
		if arg(53) <= 24 {
			return 4
		}
		return 8
	case "date":
		return 3
	case "uniqueidentifier":
		return 16
	case "decimal", "numeric":
		switch p := arg(18); {
		case p <= 9:
			return 5
		case p <= 19:
			return 9
		case p <= 28:
			return 13
		}
		return 17
	case "time":
		return fractional(3)
	case "datetime2":
		return fractional(6)
	case "datetimeoffset":
		return fractional(8)
	case "char", "varchar", "binary", "varbinary":
		return arg(1)
	case "nchar", "nvarchar":
		return 2 * arg(1)
	}
	return 0
}

// CompareIndex is the change between a live table's clustered index and
// the key a pipeline declares, or nil when there is none. live is nil for a
// heap and key for no declared index. Key columns match ignoring case and
// their order counts. A live index scoot would not have written is a change
// whatever its key: it is rebuilt as declared.
func CompareIndex(live *Index, key []string) *Change {
	if live == nil && len(key) == 0 {
		return nil
	}
	c := &Change{Change: engine.ChangeClusteredIndexChanged}
	if len(key) > 0 {
		c.ToIndex = key
	}
	if live == nil {
		return c
	}
	c.FromIndex = live.Columns
	if !live.Plain || len(live.Columns) != len(key) {
		return c
	}
	for i := range key {
		if !strings.EqualFold(live.Columns[i], key[i]) {
			return c
		}
	}
	return nil
}

// CreateClusteredIndex is the statement that builds a table's clustered
// index: rowstore, not unique, every key column ascending.
func CreateClusteredIndex(table Table, key []string) string {
	columns := make([]string, len(key))
	for i, name := range key {
		columns[i] = sqltext.Bracket(name) + " ASC"
	}
	return "CREATE CLUSTERED INDEX " + sqltext.Bracket(ClusteredIndexName) + " ON " + table.Quoted() + " (" + strings.Join(columns, ", ") + ")"
}

// DropClusteredIndex is the statement that drops a table's clustered index,
// leaving a heap.
func DropClusteredIndex(table Table, index Index) string {
	if index.Constraint {
		return "ALTER TABLE " + table.Quoted() + " DROP CONSTRAINT " + sqltext.Bracket(index.Name)
	}
	return "DROP INDEX " + sqltext.Bracket(index.Name) + " ON " + table.Quoted()
}

// indexSummary is a short text of a change to the clustered index.
func indexSummary(c Change) string {
	from, to := strings.Join(c.FromIndex, ", "), strings.Join(c.ToIndex, ", ")
	switch {
	case c.FromIndex == nil:
		return "added the clustered index on " + to
	case c.ToIndex == nil:
		return "removed the clustered index on " + from
	}
	return "changed the clustered index from " + from + " to " + to
}
