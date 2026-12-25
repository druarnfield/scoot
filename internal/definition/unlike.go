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
	return unlikeKeys(target, load, def, key, most, "")
}

// UnlikeKeysInTwoWays is the same query of a load table that still holds
// every version of a row, before KeepNewest leaves the newest by the column
// by. It finds the keys that the newest row would replace in that way and that
// the load table holds in another way too: one more row of the extract
// compares as equal and is not the same value. Nothing says then that the two
// are one row.
func UnlikeKeysInTwoWays(target, load Table, def Definition, key []string, by string, most int) string {
	equal, unlike := alike(def, key, "l", "o")
	newer, _ := alike(def, key, "l", "n")
	return unlikeKeys(target, load, def, key, most, fmt.Sprintf(
		" AND EXISTS (SELECT 1 FROM %[1]s AS o WHERE %[2]s AND (%[3]s)) AND NOT EXISTS (SELECT 1 FROM %[1]s AS n WHERE %[4]s AND n.%[5]s > l.%[5]s)",
		load.Quoted(), equal, unlike, newer, sqltext.Bracket(by)))
}

// unlikeKeys is the query of both, with what else has to be true of a row l of
// the load table.
func unlikeKeys(target, load Table, def Definition, key []string, most int, and string) string {
	equal, unlike := alike(def, key, "l", "t")
	if unlike == "" {
		return ""
	}
	return fmt.Sprintf("SELECT TOP (%d) COUNT_BIG(*) OVER (), %s, %s FROM %s AS l INNER JOIN %s AS t ON %s WHERE (%s)%s ORDER BY %s",
		most, asText("l", def, key), asText("t", def, key), load.Quoted(), target.Quoted(), equal, unlike, and, qualified("l", key))
}

// alike is the condition that two rows, by their tables' aliases, have keys
// the server compares as equal, and the condition that two such keys are not
// the same value: empty where they always are.
func alike(def Definition, key []string, a, b string) (equal, unlike string) {
	equals := make([]string, len(key))
	var differs []string
	for i, name := range key {
		column := sqltext.Bracket(name)
		equals[i] = fmt.Sprintf("%s.%[3]s = %[2]s.%[3]s", a, b, column)
		if at := def.Find(name); at >= 0 && equalButUnlike(def.Columns[at].Type) {
			// The bytes, and how many: SQL Server ignores zero bytes at the
			// end when it compares binary values.
			differs = append(differs, fmt.Sprintf("DATALENGTH(%[1]s.%[3]s) <> DATALENGTH(%[2]s.%[3]s) OR CONVERT(varbinary(8000), %[1]s.%[3]s) <> CONVERT(varbinary(8000), %[2]s.%[3]s)", a, b, column))
		}
	}
	return strings.Join(equals, " AND "), strings.Join(differs, " OR ")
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
// whose key only compares as equal. keys are some of the total such keys.
func KeysUnlike(target string, def Definition, key []string, total int64, keys []UnlikeKey) string {
	return fmt.Sprintf("the extract has %s that %s compares as equal to one it holds and that is not the same value, and nothing was changed: %s; a merge does not replace a row by such a key, because the two may be different rows and one would be lost: if they are, tell them apart in the query or with one more key column; if the source only writes the key in another way now, run with --reread, which reads every row of the source, replaces such a row and discards nothing else, and which fails where the source holds both keys",
		numtext.Count(total, "key"), target, showUnlike(def, key, total, keys, "would replace"))
}

// KeysUnlikeInTwoWays is the message of a reread that would replace such rows
// by the newest row of a key, where the extract holds the key in another way
// too.
func KeysUnlikeInTwoWays(target string, def Definition, key []string, total int64, keys []UnlikeKey) string {
	return fmt.Sprintf("the extract has %s written in more than one way, which %s compares as equal, and nothing was changed: %s; a reread replaces a row by a key written in another way only where the source writes it in one way, because the two may be different rows and one would be lost: tell them apart in the query or with one more key column, or have the query write the key in one way",
		numtext.Count(total, "key"), target, showUnlike(def, key, total, keys, "would replace"))
}

// KeysReplaced is what a reread says of the rows of the target it replaces by
// a key that is written in another way.
func KeysReplaced(target string, def Definition, key []string, total int64, keys []UnlikeKey) string {
	return fmt.Sprintf("the source writes %s in another way than %s holds it, and this reread replaces the row: %s; if the source has purged the row the target held and this is another one, the old one is lost",
		numtext.Count(total, "key"), target, showUnlike(def, key, total, keys, "replaces"))
}

func showUnlike(def Definition, key []string, total int64, keys []UnlikeKey, verb string) string {
	shown := make([]string, len(keys))
	for i, k := range keys {
		shown[i] = showKey(def, key, k.Loaded) + " " + verb + " " + showKey(def, key, k.Held)
	}
	if total > int64(len(keys)) {
		shown = append(shown, "…")
	}
	return strings.Join(shown, "; ")
}
