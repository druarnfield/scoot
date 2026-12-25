package definition

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// RepeatedKey is a merge key that more than one row of a load table has.
type RepeatedKey struct {
	// Values are the key columns' values as text, in the key's order.
	Values []string
	Rows   int64
}

// RepeatedKeys is the query that finds the keys more than one row of a table
// has, as the server compares them: in the collation of the table's columns,
// which are the target's. def is the table's definition and key its key
// columns, as it spells them. A row of the result is one such key, at most
// most of them: how many there are in all, the rows this one has, and the
// value of each key column as text.
func RepeatedKeys(table Table, def Definition, key []string, most int) string {
	values := make([]string, len(key))
	for i, name := range key {
		column := "l." + sqltext.Bracket(name)
		style := ""
		if at := def.Find(name); at >= 0 {
			style = textStyle(def.Columns[at].Type)
		}
		values[i] = "CONVERT(nvarchar(4000), " + column + style + ")"
	}
	return fmt.Sprintf("SELECT TOP (%d) COUNT_BIG(*) OVER (), COUNT_BIG(*), %s FROM %s AS l GROUP BY %[4]s HAVING COUNT_BIG(*) > 1 ORDER BY %[4]s",
		most, strings.Join(values, ", "), table.Quoted(), qualified("l", key))
}

// textStyle is the style that CONVERT prints a type in without loss, with the
// comma before it; empty where the type has one form only.
func textStyle(typ string) string {
	switch readType(typ).name {
	case "date", "datetime", "datetime2", "smalldatetime", "datetimeoffset", "time":
		return ", 121"
	case "binary", "varbinary":
		return ", 1"
	case "float", "real":
		return ", 3"
	case "money", "smallmoney":
		return ", 2"
	}
	return ""
}

// KeysRepeated is the message of a merge whose extract has one key on more
// than one row. keys are some of the total such keys.
func KeysRepeated(target string, def Definition, key []string, total int64, keys []RepeatedKey) string {
	shown := make([]string, len(keys))
	for i, k := range keys {
		values := make([]string, len(key))
		for j, name := range key {
			quoted := false
			if at := def.Find(name); at >= 0 {
				switch readType(def.Columns[at].Type).name {
				case "char", "varchar", "nchar", "nvarchar":
					quoted = true
				}
			}
			values[j] = name + " " + show(k.Values[j], quoted)
		}
		shown[i] = strings.Join(values, ", ") + " (" + numtext.Count(k.Rows, "row") + ")"
	}
	if total > int64(len(keys)) {
		shown = append(shown, "…")
	}
	return fmt.Sprintf("the extract has %s on more than one row, and nothing was changed in %s: %s; a merge loads one row for each key, and two keys are one where they are equal as the target compares them: keep one row of each in the query, or name a key that tells them apart",
		numtext.Count(total, "key"), target, strings.Join(shown, "; "))
}
