package definition

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// UnlikeKey is a merge key of a load table and the key of the target's row it
// would replace, which are equal as the target compares them and are not the
// same value.
type UnlikeKey struct {
	// Loaded and Held are the key columns' values as text, in the key's
	// order.
	Loaded, Held []string
}

// UnlikeKeys is the query that finds the keys of a load table that would
// replace a row of the target whose key is not the same value, and only
// compares as equal: in case, in an accent, in width or in the spaces at its
// end, as the target's collation has it. def is the load table's definition,
// whose types and names are the target's, and key its key columns, as it
// spells them. A row of the result is one such key, at most most of them: how
// many there are in all, the value of each key column in the load table as
// text, and then the same of the target.
//
// It is empty for a key whose columns hold no two values that are equal and
// not the same: there is nothing to ask.
func UnlikeKeys(target, load Table, def Definition, key []string, most int) string {
	var unlike []string
	equal := make([]string, len(key))
	for i, name := range key {
		column := sqltext.Bracket(name)
		equal[i] = "l." + column + " = t." + column
		if at := def.Find(name); at >= 0 && equalButUnlike(def.Columns[at].Type) {
			// The bytes, and how many: SQL Server ignores zero bytes at the
			// end when it compares binary values.
			unlike = append(unlike, fmt.Sprintf("DATALENGTH(l.%[1]s) <> DATALENGTH(t.%[1]s) OR CONVERT(varbinary(8000), l.%[1]s) <> CONVERT(varbinary(8000), t.%[1]s)", column))
		}
	}
	if len(unlike) == 0 {
		return ""
	}
	return fmt.Sprintf("SELECT TOP (%d) COUNT_BIG(*) OVER (), %s, %s FROM %s AS l INNER JOIN %s AS t ON %s WHERE %s ORDER BY %s",
		most, asText("l", def, key), asText("t", def, key), load.Quoted(), target.Quoted(),
		strings.Join(equal, " AND "), strings.Join(unlike, " OR "), qualified("l", key))
}

// equalButUnlike says that two values of a type can be equal and not the same
// value: text by its collation and the spaces at its end, a varbinary by the
// zero bytes at its end, and a float by the sign of a zero. A datetimeoffset
// would be another, by its offset, but scoot writes one at +00:00 only.
func equalButUnlike(typ string) bool {
	switch readType(typ).name {
	case "char", "varchar", "nchar", "nvarchar", "varbinary", "float", "real":
		return true
	}
	return false
}

// KeysUnlike is the message of a merge that would replace rows of the target
// whose key only compares as equal. keys are some of the total such keys, and
// wayOut is what clears them.
func KeysUnlike(target string, def Definition, key []string, total int64, keys []UnlikeKey, wayOut string) string {
	shown := make([]string, len(keys))
	for i, k := range keys {
		shown[i] = showKey(def, key, k.Loaded) + " would replace " + showKey(def, key, k.Held)
	}
	if total > int64(len(keys)) {
		shown = append(shown, "…")
	}
	return fmt.Sprintf("the extract has %s that %s compares as equal to one it holds and that is not the same value, and nothing was changed: %s; a merge does not replace a row by such a key, because the two may be different rows and one would be lost: if they are, tell them apart in the query or with one more key column; if the source only writes the key in another way now, %s",
		numtext.Count(total, "key"), target, strings.Join(shown, "; "), wayOut)
}
