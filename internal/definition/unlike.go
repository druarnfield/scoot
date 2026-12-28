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
	equal, unlike := alike(def, key, "l", "t")
	if unlike == "" {
		return ""
	}
	return fmt.Sprintf("SELECT TOP (%d) COUNT_BIG(*) OVER (), %s, %s FROM %s AS l INNER JOIN %s AS t ON %s WHERE (%s) ORDER BY %s",
		most, asText("l", def, key), asText("t", def, key), load.Quoted(), target.Quoted(), equal, unlike, qualified("l", key))
}

// TwoWays is a merge key that a load table holds in two ways, which are equal
// as the target compares them and are not the same value.
type TwoWays struct {
	// One and Other are the key columns' values as text, in the key's order.
	One, Other []string
}

// KeysInTwoWays is the query that finds the keys a load table holds in more
// than one way, where only the newest row of each key is to be kept: the older
// way would be dropped as an older version, and may be another row. It is
// asked before KeepNewest, while the table holds every version. def and key
// are as in UnlikeKeys. A row of the result is one such key, at most most of
// them: how many there are in all, the value of each key column as text in one
// way, and then the same in a second.
//
// It is empty for a key whose columns hold no two values that are equal and
// not the same: there is nothing to ask. One scan of the load table answers
// it, and its plan is not kept, as in RepeatedKeys.
func KeysInTwoWays(load Table, def Definition, key []string, most int) string {
	// The values as they are stored: a row of forms is one way of one key.
	var stored []string
	for _, name := range key {
		if at := def.Find(name); at >= 0 && equalButUnlike(def.Columns[at].Type) {
			column := "l." + sqltext.Bracket(name)
			stored = append(stored, "DATALENGTH("+column+")", "CONVERT(varbinary(8000), "+column+")")
		}
	}
	if len(stored) == 0 {
		return ""
	}
	forms := make([]string, len(key))
	one, other := make([]string, len(key)), make([]string, len(key))
	for i := range key {
		forms[i] = fmt.Sprintf("l.%s AS k%d, MIN(%s) AS t%[2]d", sqltext.Bracket(key[i]), i, textOf("l", def, key[i]))
		one[i] = fmt.Sprintf("MIN(CASE WHEN f.way = 1 THEN f.t%d END)", i)
		other[i] = fmt.Sprintf("MIN(CASE WHEN f.way = 2 THEN f.t%d END)", i)
	}
	keys := make([]string, len(key))
	for i := range key {
		keys[i] = fmt.Sprintf("f.k%d", i)
	}
	return fmt.Sprintf("WITH f AS (SELECT %s, ROW_NUMBER() OVER (PARTITION BY %s ORDER BY %s) AS way FROM %s AS l GROUP BY %[2]s, %[3]s) "+
		"SELECT TOP (%[5]d) COUNT_BIG(*) OVER (), %[6]s, %[7]s FROM f GROUP BY %[8]s HAVING MAX(f.way) > 1 ORDER BY %[8]s OPTION (RECOMPILE)",
		strings.Join(forms, ", "), qualified("l", key), strings.Join(stored, ", "), load.Quoted(),
		most, strings.Join(one, ", "), strings.Join(other, ", "), strings.Join(keys, ", "))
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
func KeysUnlike(target string, def Definition, key []string, total int64, keys []UnlikeKey) Report {
	return reportOf(showUnlike(def, key, total, keys, "would replace"), keyIs(key), func(rows string) string {
		return fmt.Sprintf("the extract has %s that %s compares as equal to one it holds and that is not the same value, and nothing was changed: %s; a merge does not replace a row by such a key, because the two may be different rows and one would be lost: if they are, tell them apart in the query or with one more key column; if the source only writes the key in another way now, run with --reread, which reads every row of the source, replaces such a row and discards nothing else, and which fails where the source holds both keys",
			numtext.Count(total, "key"), target, rows)
	})
}

// KeysWrittenInTwoWays is the message of a merge that keeps the newest row of
// each key, whose extract holds a key in two ways. keys are some of the total
// such keys.
func KeysWrittenInTwoWays(target string, def Definition, key []string, total int64, keys []TwoWays) Report {
	return reportOf(showTwoWays(def, key, total, keys), keyIs(key), func(rows string) string {
		return fmt.Sprintf("the extract has %s written in more than one way, which %s compares as equal, and nothing was changed: %s; duplicate_keys: newest keeps the newest row of a key that is written in one way only, because two ways may be two rows and one would be lost: write the key in one way in the query, or tell the rows apart with one more key column",
			numtext.Count(total, "key"), target, rows)
	})
}

// showTwoWays is some of the total keys held in two ways, as a message shows
// them.
func showTwoWays(def Definition, key []string, total int64, keys []TwoWays) string {
	shown := make([]string, len(keys))
	for i, k := range keys {
		shown[i] = showKey(def, key, k.One) + " and " + showKey(def, key, k.Other)
	}
	if total > int64(len(keys)) {
		shown = append(shown, "…")
	}
	return strings.Join(shown, "; ")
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
