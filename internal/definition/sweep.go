package definition

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// keyTableSuffix ends every key table's name. A target's name is a regular
// identifier with no $ in it, so no target and no load table has such a name.
const keyTableSuffix = "$keys"

// KeyTable is the key table of a target, which a sweep fills with the key and
// the watermark column of every source row: beside the load table and named
// for it, scoot_load_<target table>$keys. A target name too long for that is
// cut as LoadTable cuts one.
func KeyTable(target Table) Table { return beside(target, keyTableSuffix) }

// IsKeyTable says a table's name is a key table's.
func IsKeyTable(name string) bool { return strings.HasSuffix(name, keyTableSuffix) }

// MissingOrDifferent is the query of what a sweep found: the rows of a key
// table with a value in the column below whose key the target does not hold,
// which are missing, or holds with another value of the watermark column or
// none, which are different. Its one row is how many such rows there are, how
// many of them are missing, and the lowest and the highest value of below
// among them as text, NULL when there are none. key and watermark are columns
// of both tables, as they spell them: the key table's types are the target's,
// so each is compared as the target compares it. below, whose type is
// belowType, holds the watermark as the source has it, which the target's
// column may have rounded.
func MissingOrDifferent(target, keys Table, key []string, watermark, below, belowType string) string {
	held := same("t", "k", key)
	end := func(of string) string {
		return fmt.Sprintf("CONVERT(nvarchar(60), %s(v.below)%s)", of, writtenStyle(belowType))
	}
	return fmt.Sprintf("SELECT COUNT_BIG(*), COALESCE(SUM(v.missing), 0), %s, %s FROM (SELECT k.%s AS below, "+
		"CASE WHEN EXISTS (SELECT 1 FROM %[4]s AS t WHERE %[5]s) THEN CAST(0 AS bigint) ELSE CAST(1 AS bigint) END AS missing "+
		"FROM %[6]s AS k WHERE k.%[3]s IS NOT NULL AND NOT EXISTS (SELECT 1 FROM %[4]s AS t WHERE %[5]s AND %[7]s)) AS v",
		end("MIN"), end("MAX"), sqltext.Bracket(below), target.Quoted(), held, keys.Quoted(), same("t", "k", []string{watermark}))
}

// NotAtSource is the query of how many rows of the target have a key the key
// table does not hold: the rows the source no longer has, whatever their
// watermark value. key is as in MissingOrDifferent, and compared as there.
func NotAtSource(target, keys Table, key []string) string {
	return fmt.Sprintf("SELECT COUNT_BIG(*) FROM %s AS t WHERE NOT EXISTS (SELECT 1 FROM %s AS k WHERE %s)",
		target.Quoted(), keys.Quoted(), same("t", "k", key))
}

// RowsNotAtSource is what a sweep says of the rows of the target, one or more,
// whose key the source no longer has. A source that purges looks the same as
// one that deletes, so it does not say which it was.
func RowsNotAtSource(target string, rows int64) string {
	why := "they were deleted or purged there, or their key was changed; they stay"
	if rows == 1 {
		why = "it was deleted or purged there, or its key was changed; it stays"
	}
	return fmt.Sprintf("%s holds %s whose key the source no longer has: %s", target, numtext.Count(rows, "row"), why)
}

// DeleteHeld is the statement that deletes from a load table the rows with a
// value in the column below that the target holds with the same key and the
// same value of its watermark column: what a sweep read again and found
// neither missing nor different. A row with no value in below is never
// deleted.
func DeleteHeld(target, load Table, key []string, watermark, below string) string {
	return fmt.Sprintf("DELETE l FROM %s AS l WITH (TABLOCK) WHERE l.%s IS NOT NULL AND EXISTS (SELECT 1 FROM %s AS t WHERE %s)",
		load.Quoted(), sqltext.Bracket(below), target.Quoted(), same("t", "l", append(append([]string{}, key...), watermark)))
}

// same is the test that two tables' rows hold the same value in each of some
// columns.
func same(one, other string, columns []string) string {
	equal := make([]string, len(columns))
	for i, name := range columns {
		column := sqltext.Bracket(name)
		equal[i] = one + "." + column + " = " + other + "." + column
	}
	return strings.Join(equal, " AND ")
}

// writtenStyle is the style CONVERT prints a value of a watermark in as a
// watermark's value is written, with the comma before it: a rowversion without
// the 0x.
func writtenStyle(typ string) string {
	if readType(typ).name == "binary" {
		return ", 2"
	}
	return textStyle(typ)
}

// KeysRepeatedAtSource is the message of a sweep whose key table has one key
// on more than one row: read is what the pipeline reads. keys are some of the
// total such keys.
func KeysRepeatedAtSource(target, read string, def Definition, key []string, total int64, keys []RepeatedKey) string {
	return fmt.Sprintf("%s has %s on more than one row, and nothing was changed in %s: %s; a sweep reads the key of every row, and an ordinary run fails only when one extract holds both rows of a key, so the runs before this one may never have seen these together; a merge loads one row for each key, and two keys are one where they are equal as the target compares them: name a key that tells the rows apart",
		read, numtext.Count(total, "key"), target, showRepeated(def, key, total, keys))
}
