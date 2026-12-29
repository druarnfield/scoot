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
	// Files are the data files its rows came from, where they are known: the
	// first and the last of them in the order they were read, or the one
	// file that holds them all.
	Files []string
}

// RepeatedKeys is the query that finds the keys more than one row of a table
// has, as the server compares them: in the collation of the table's columns,
// which are the target's. def is the table's definition and key its key
// columns, as it spells them. A row of the result is one such key, at most
// most of them: how many there are in all, the rows this one has, and the
// value of each key column as text.
//
// Its plan is not kept. A first run renames its load table to the target, and
// a kept plan still means that table: the next run's query would wait for a
// lock on the target, held by whoever is changing it, before it looked the
// name up again.
func RepeatedKeys(table Table, def Definition, key []string, most int) string {
	return fmt.Sprintf("SELECT TOP (%d) COUNT_BIG(*) OVER (), COUNT_BIG(*), %s FROM %s AS l GROUP BY %[4]s HAVING COUNT_BIG(*) > 1 ORDER BY %[4]s OPTION (RECOMPILE)",
		most, asText("l", def, key), table.Quoted(), qualified("l", key))
}

// KeepNewest is the statement that deletes from a load table every row that
// has a newer one with its key: one with a greater value of the column by.
// Rows that are the newest together all stay. Keys are compared as in
// RepeatedKeys, whose plan is not kept for the same reason. The table lock
// lets the emptied pages go, which a load table that becomes the target would
// keep.
func KeepNewest(load Table, key []string, by string) string {
	return fmt.Sprintf("DELETE v FROM (SELECT RANK() OVER (PARTITION BY %s ORDER BY l.%s DESC) AS place FROM %s AS l WITH (TABLOCK)) AS v WHERE v.place > 1 OPTION (RECOMPILE)",
		qualified("l", key), sqltext.Bracket(by), load.Quoted())
}

// DeleteOlderThanTarget is the statement that deletes from a load table every
// row of which the target holds a newer one: a row of its key with a greater
// value of the watermark column. A row with an equal value stays, and so
// replaces the target's (ADR 0022). key and watermark are columns of both
// tables, of one type in each: the load table has the target's.
func DeleteOlderThanTarget(target, load Table, key []string, watermark string) string {
	column := sqltext.Bracket(watermark)
	return fmt.Sprintf("DELETE l FROM %s AS l WITH (TABLOCK) WHERE EXISTS (SELECT 1 FROM %s AS t WHERE %s AND t.%s > l.%[4]s)",
		load.Quoted(), target.Quoted(), same("t", "l", key), column)
}

// asText is the value of each key column of the table called alias, as text,
// for a SELECT list.
func asText(alias string, def Definition, key []string) string {
	values := make([]string, len(key))
	for i, name := range key {
		values[i] = textOf(alias, def, name)
	}
	return strings.Join(values, ", ")
}

// textOf is one of the columns of asText.
func textOf(alias string, def Definition, name string) string {
	style := ""
	if at := def.Find(name); at >= 0 {
		style = textStyle(def.Columns[at].Type)
	}
	return "CONVERT(nvarchar(4000), " + alias + "." + sqltext.Bracket(name) + style + ")"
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
func KeysRepeated(target string, def Definition, key []string, total int64, keys []RepeatedKey) Report {
	return reportOf(showRepeated(def, key, total, keys), keptRepeated(key, total, keys), func(rows string) string {
		return fmt.Sprintf("the extract has %s on more than one row, and nothing was changed in %s: %s; a merge loads one row for each key, and two keys are one where they are equal as the target compares them: keep one row of each in the query, or name a key that tells them apart",
			numtext.Count(total, "key"), target, rows)
	})
}

// inFiles says which data files a repeated key's rows came from; nothing
// where that is not known.
func inFiles(k RepeatedKey) string {
	switch {
	case len(k.Files) == 1 && k.Rows == 2:
		return ", both in " + k.Files[0]
	case len(k.Files) == 1:
		return ", all in " + k.Files[0]
	case len(k.Files) == 2:
		return ", in " + k.Files[0] + " and " + k.Files[1]
	}
	return ""
}

// RepeatedKeyFiles is the query that finds, for the keys RepeatedKeys finds,
// the first and the last data file each one's rows came from. table holds the
// key columns of every row of an extract, and in the column place the place
// of the row's data file among those read. A row of the result is one key, in
// the order of RepeatedKeys: the two places, and the value of each key column
// as text.
func RepeatedKeyFiles(table Table, def Definition, key []string, place string, most int) string {
	column := "l." + sqltext.Bracket(place)
	return fmt.Sprintf("SELECT TOP (%d) MIN(%s), MAX(%[2]s), %s FROM %s AS l GROUP BY %[5]s HAVING COUNT_BIG(*) > 1 ORDER BY %[5]s OPTION (RECOMPILE)",
		most, column, asText("l", def, key), table.Quoted(), qualified("l", key))
}

// KeysRepeatedInFiles is the message of a merge over data files whose file
// set has one key on more than one row. keys are some of the total such keys,
// each with the files its rows came from where they are known.
func KeysRepeatedInFiles(target string, def Definition, key []string, total int64, keys []RepeatedKey) Report {
	return reportOf(showRepeated(def, key, total, keys), keptRepeated(key, total, keys), func(rows string) string {
		return fmt.Sprintf("the data files have %s on more than one row, and nothing was changed in %s: %s; a merge loads one row for each key, and two keys are one where they are equal as the target compares them: keep one row of each key in the files, name a key that tells them apart, or declare a watermark and duplicate_keys: newest to keep the newest row of each key",
			numtext.Count(total, "key"), target, rows)
	})
}

// KeysTied is the message of a merge that keeps the newest row of each key,
// whose extract has a key with more than one: rows with the same watermark,
// and no row above them. keys are some of the total such keys, each with the
// rows that tie.
func KeysTied(target string, def Definition, key []string, watermark string, total int64, keys []RepeatedKey) Report {
	return reportOf(showRepeated(def, key, total, keys), keptRepeated(key, total, keys), func(rows string) string {
		return fmt.Sprintf("the extract has %s with a tie for the newest row, and nothing was changed in %s: %s; duplicate_keys: newest keeps the row with the greatest %s, and these rows of a key share it, so none of them is the newest: keep one row of each key in the query, or name a key that tells them apart",
			numtext.Count(total, "key"), target, rows, watermark)
	})
}

func showRepeated(def Definition, key []string, total int64, keys []RepeatedKey) string {
	shown := make([]string, len(keys))
	for i, k := range keys {
		shown[i] = showKey(def, key, k.Values) + " (" + numtext.Count(k.Rows, "row") + inFiles(k) + ")"
	}
	if total > int64(len(keys)) {
		shown = append(shown, "…")
	}
	return strings.Join(shown, "; ")
}

// keptRepeated is what scoot's records keep of repeated keys in place of their
// values: the columns, and how many rows each key shown has and in which files.
func keptRepeated(key []string, total int64, keys []RepeatedKey) string {
	rows := make([]string, len(keys))
	for i, k := range keys {
		rows[i] = "a key with " + numtext.Count(k.Rows, "row") + inFiles(k)
	}
	if total > int64(len(keys)) {
		rows = append(rows, "…")
	}
	return keyIs(key) + " (" + strings.Join(rows, "; ") + ")"
}

// showKey is one key as a message shows it: each column's name and value.
func showKey(def Definition, key, values []string) string {
	shown := make([]string, len(key))
	for i, name := range key {
		quoted := false
		if at := def.Find(name); at >= 0 {
			switch readType(def.Columns[at].Type).name {
			case "char", "varchar", "nchar", "nvarchar":
				quoted = true
			}
		}
		shown[i] = name + " " + show(values[i], quoted)
	}
	return strings.Join(shown, ", ")
}
