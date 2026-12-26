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

// Found is the query of what a sweep found, as the ranges of the watermark
// column to read again, at most `most` of them, a row for each from the lowest
// on: its two ends as text, how many rows in it were found, and how many of
// those are missing. A row of a key table with a value in the column below is
// found when the target does not hold its key, which is missing, or holds it
// with another value of the watermark column or none, which is different.
// There is no row where nothing was found.
//
// A range is read whole, so the rows between two found rows that are not
// found themselves are read for nothing. Two found values with no such row
// between them are in one range. Where that leaves more ranges than most,
// the gaps with the most such rows stay apart and the others are joined, so
// that the fewest rows are read. A gap is measured in rows of the key table,
// and not by how far apart its ends are.
//
// key and watermark are columns of both tables, as they spell them: the key
// table's types are the target's, so each is compared as the target compares
// it. below, whose type is belowType, holds the watermark as the source has
// it, which the target's column may have rounded.
func Found(target, keys Table, key []string, watermark, below, belowType string, most int) string {
	held := same("t", "k", key)
	end := func(of string) string {
		return fmt.Sprintf("CONVERT(nvarchar(60), %s(r.below)%s)", of, writtenStyle(belowType))
	}
	return fmt.Sprintf("WITH k AS (SELECT k.%[1]s AS below, "+
		"CASE WHEN EXISTS (SELECT 1 FROM %[2]s AS t WHERE %[3]s AND %[4]s) THEN CAST(0 AS bigint) ELSE CAST(1 AS bigint) END AS found, "+
		"CASE WHEN EXISTS (SELECT 1 FROM %[2]s AS t WHERE %[3]s) THEN CAST(0 AS bigint) ELSE CAST(1 AS bigint) END AS missing "+
		"FROM %[5]s AS k WHERE k.%[1]s IS NOT NULL), "+
		// Each value of below: the rows found at it, and the rows there are.
		"v AS (SELECT below, SUM(found) AS found, SUM(missing) AS missing, COUNT_BIG(*) AS n FROM k GROUP BY below), "+
		// The rows so far at values where nothing was found.
		"c AS (SELECT below, found, missing, SUM(CASE WHEN found = 0 THEN n ELSE 0 END) OVER (ORDER BY below ROWS UNBOUNDED PRECEDING) AS held FROM v), "+
		// The gap below each found value: the rows between it and the found value before.
		"f AS (SELECT below, found, missing, held - LAG(held) OVER (ORDER BY below) AS gap FROM c WHERE found > 0), "+
		"g AS (SELECT below, found, missing, gap, ROW_NUMBER() OVER (ORDER BY gap DESC, below) AS widest FROM f), "+
		"r AS (SELECT below, found, missing, SUM(CASE WHEN gap IS NULL OR (gap > 0 AND widest < %[6]d) THEN 1 ELSE 0 END) OVER (ORDER BY below ROWS UNBOUNDED PRECEDING) AS part FROM g) "+
		"SELECT %[7]s, %[8]s, SUM(r.found), SUM(r.missing) FROM r GROUP BY r.part ORDER BY MIN(r.below)",
		sqltext.Bracket(below), target.Quoted(), held, same("t", "k", []string{watermark}), keys.Quoted(), most, end("MIN"), end("MAX"))
}

// NotAtSource is the query of how many rows of the target have a key the key
// table does not hold: the rows the source no longer has, whatever their
// watermark value. key is as in Found, and compared as there.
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
