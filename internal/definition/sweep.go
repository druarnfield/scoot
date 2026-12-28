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

// neverRowByRow ends a query that joins a key table to its target: the server
// may join them by hash or by merge, and not look one row up for each row of
// the other, which on a table with no index is a scan of it for each (#330).
const neverRowByRow = " OPTION (HASH JOIN, MERGE JOIN)"

// Found is the query of what a sweep found, as the ranges of the watermark
// column to read again, at most `most` of them, a row for each from the lowest
// on: its two ends as text, how many rows in it were found, how many of those
// are missing, and how many rows of the key table it holds in all. A row of a
// key table with a value in the column below is found when the target does not
// hold its key, which is missing, or holds it with another value of the
// watermark column or none, which is different. There is no row where nothing
// was found.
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
//
// The server may not join the key table to the target row by row. The query
// this one replaced first left out the rows that were not found, and the
// server, which expected next to none to be left, looked each of them up: on a
// heap that is a scan of the target for each, whose pages grow with the square
// of the rows. Half a million rows of which 1% were different took it 24.5
// million pages and 91 seconds (#330). This one asks both questions of every
// row, and the server has not been seen to join it so; the hint keeps it from
// ever doing so. A hash or a merge join reads the target twice.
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
		"c AS (SELECT below, found, missing, n, SUM(CASE WHEN found = 0 THEN n ELSE 0 END) OVER (ORDER BY below ROWS UNBOUNDED PRECEDING) AS held FROM v), "+
		// The gap below each found value: the rows between it and the found value before.
		"f AS (SELECT below, found, missing, n, held, held - LAG(held) OVER (ORDER BY below) AS gap FROM c WHERE found > 0), "+
		"g AS (SELECT below, found, missing, n, held, gap, ROW_NUMBER() OVER (ORDER BY gap DESC, below) AS widest FROM f), "+
		"r AS (SELECT below, found, missing, n, held, SUM(CASE WHEN gap IS NULL OR (gap > 0 AND widest < %[6]d) THEN 1 ELSE 0 END) OVER (ORDER BY below ROWS UNBOUNDED PRECEDING) AS part FROM g) "+
		// A range holds every row at its found values, and those between them.
		"SELECT %[7]s, %[8]s, SUM(r.found), SUM(r.missing), SUM(r.n) + MAX(r.held) - MIN(r.held) FROM r GROUP BY r.part ORDER BY MIN(r.below)"+neverRowByRow,
		sqltext.Bracket(below), target.Quoted(), held, same("t", "k", []string{watermark}), keys.Quoted(), most, end("MIN"), end("MAX"))
}

// NotAtSource is the query of how many rows of the target have a key the key
// table does not hold: the rows the source no longer has, whatever their
// watermark value. key is as in Found, and compared as there, and the two
// tables are joined as there: never row by row.
func NotAtSource(target, keys Table, key []string) string {
	return fmt.Sprintf("SELECT COUNT_BIG(*) FROM %s AS t WHERE NOT EXISTS (SELECT 1 FROM %s AS k WHERE %s)"+neverRowByRow,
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

// MostIsReadAgain is what a sweep says, before it reads its ranges, when they
// hold more than half of the rows it compared, and nothing otherwise. Rows
// missing all over a table do that, and a full refresh was quicker than such a
// sweep every time it was measured (#331, #368): at half the rows it would
// have been in three of the four cases measured across servers, going by the
// sweeps of no range and of nearly every row. read is what the pipeline reads.
// A full refresh discards the rows the source no longer has, so the message
// says that too, and it skips a protected pipeline.
func MostIsReadAgain(read string, inRanges, compared int64, protected bool) string {
	if inRanges <= compared-inRanges {
		return ""
	}
	instead := "a full refresh (--full-refresh) would probably be quicker, and discards the rows the source no longer has"
	if protected {
		instead = "a full refresh (--full-refresh) would probably be quicker, but skips this pipeline, which is protected"
	}
	return fmt.Sprintf("the sweep reads most of the source again: %s of the %s of %s it compared; %s",
		numtext.Grouped(inRanges), numtext.Count(compared, "row"), read, instead)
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

// DeleteOlder is the statement that deletes from a load table the rows with a
// value in the column below that are older than the newest row the source has
// of their key, which a key table that keeps the newest row of each key holds:
// one whose value in below is greater, or that has none, being at or past the
// start of the ordinary read. It is what a range brought in of the older
// versions of a key, which may be merged over no newer row. Both columns hold
// the watermark as the source has it, so an override that rounds two versions
// to one value does not hide which is older. A row with no value in below is
// never deleted, nor is the newest row itself.
func DeleteOlder(load, keys Table, key []string, below string) string {
	column := sqltext.Bracket(below)
	return fmt.Sprintf("DELETE l FROM %s AS l WITH (TABLOCK) WHERE l.%[2]s IS NOT NULL AND EXISTS (SELECT 1 FROM %s AS k WHERE %s AND (k.%[2]s IS NULL OR k.%[2]s > l.%[2]s))",
		load.Quoted(), column, keys.Quoted(), same("k", "l", key))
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
func KeysRepeatedAtSource(target, read string, def Definition, key []string, total int64, keys []RepeatedKey) Report {
	return reportOf(showRepeated(def, key, total, keys), keptRepeated(key, total, keys), func(rows string) string {
		return fmt.Sprintf("%s has %s on more than one row, and nothing was changed in %s: %s; a sweep reads the key of every row, and an ordinary run fails only when one extract holds both rows of a key, so the runs before this one may never have seen these together; a merge loads one row for each key, and two keys are one where they are equal as the target compares them: name a key that tells the rows apart",
			read, numtext.Count(total, "key"), target, rows)
	})
}

// neverSeenTogether is what the failure of a sweep under duplicate_keys:
// newest says of rows that no extract of an ordinary run need have held
// together.
const neverSeenTogether = "a sweep reads the key and the watermark column of every row, and an ordinary run fails only when one extract holds both rows, so the runs before this one may never have seen these together"

// KeysTiedAtSource is the message of a sweep of a merge that keeps the newest
// row of each key, whose key table has a key with more than one: rows with the
// same watermark, and no row above them. read is what the pipeline reads, and
// keys are some of the total such keys, each with the rows that tie.
func KeysTiedAtSource(target, read string, def Definition, key []string, watermark string, total int64, keys []RepeatedKey) Report {
	return reportOf(showRepeated(def, key, total, keys), keptRepeated(key, total, keys), func(rows string) string {
		return fmt.Sprintf("%s has %s with a tie for the newest row, and nothing was changed in %s: %s; %s; duplicate_keys: newest keeps the row with the greatest %s, and these rows of a key share it, so none of them is the newest: keep one row of each key at the source, or name a key that tells them apart",
			read, numtext.Count(total, "key"), target, rows, neverSeenTogether, watermark)
	})
}

// KeysWrittenInTwoWaysAtSource is the message of such a sweep whose key table
// holds a key in two ways. keys are some of the total such keys.
func KeysWrittenInTwoWaysAtSource(target, read string, def Definition, key []string, total int64, keys []TwoWays) Report {
	return reportOf(showTwoWays(def, key, total, keys), keyIs(key), func(rows string) string {
		return fmt.Sprintf("%s has %s written in more than one way, which %s compares as equal, and nothing was changed: %s; %s; duplicate_keys: newest keeps the newest row of a key that is written in one way only, because two ways may be two rows and one would be lost: write the key in one way at the source, or tell the rows apart with one more key column",
			read, numtext.Count(total, "key"), target, rows, neverSeenTogether)
	})
}
