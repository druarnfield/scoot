package source

// PROTOTYPE (#252): throwaway. A watermark on an append pipeline: which
// source columns can carry one, and the predicate the next extract is read
// with, in each source's own SQL.

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/sqltext"
)

// What a watermark is a value of, coarsely: how its text is written and
// compared. The family is recorded beside the value; the exact type is not.
const (
	WatermarkNumber     = "number"
	WatermarkDatetime   = "datetime"
	WatermarkRowversion = "rowversion"
)

// WatermarkFamily is the family of a source column, or false for a column no
// watermark can be of: a string (the source's collation orders it, DuckDB
// takes the maximum), a float, a time of day, anything else unordered.
func WatermarkFamily(oracle bool, c Column) (string, bool) {
	t := strings.ToUpper(c.Type)
	if oracle {
		if _, local, ok := OracleTimestamp(t); ok {
			return WatermarkDatetime, !local
		}
		switch {
		// A table's NUMBER, or a query's by its DuckDB type.
		case t == "NUMBER", t == "BIGINT", strings.HasPrefix(t, "DECIMAL("):
			return WatermarkNumber, true
		case t == "DATE", t == "TIMESTAMP":
			return WatermarkDatetime, true
		}
		return "", false
	}
	switch t {
	case "TINYINT", "SMALLINT", "INT", "BIGINT", "DECIMAL", "NUMERIC", "MONEY", "SMALLMONEY":
		return WatermarkNumber, true
	case "DATE", "SMALLDATETIME", "DATETIME", "DATETIME2":
		return WatermarkDatetime, true
	case "TIMESTAMP", "ROWVERSION":
		return WatermarkRowversion, true
	}
	return "", false
}

// SQLServerAfter is the WHERE clause that reads the rows past a watermark.
// The value is always cast to the column's own type: compared as a
// datetime2, a datetime is past its own printed value (.003 is .0033333),
// and the newest row would be read again on every run.
func SQLServerAfter(c Column, value string) string {
	name := sqltext.Bracket(c.Name)
	lit := sqltext.NString(value)
	var after string
	switch t := strings.ToLower(c.Type); t {
	case "datetime", "smalldatetime":
		after = fmt.Sprintf("%s > CAST(CAST(%s AS datetime2(6)) AS %s)", name, lit, t)
	case "datetime2":
		if c.Scale == 7 {
			// The read cuts the seventh digit, so the watermark is below
			// the row it came from: go on from the next microsecond.
			after = fmt.Sprintf("%s >= DATEADD(microsecond, 1, CAST(%s AS datetime2(7)))", name, lit)
			break
		}
		after = fmt.Sprintf("%s > CAST(%s AS datetime2(%d))", name, lit, c.Scale)
	case "timestamp", "rowversion":
		after = name + " > 0x" + value
	case "decimal", "numeric":
		after = fmt.Sprintf("%s > CAST(%s AS decimal(%d,%d))", name, lit, c.Precision, c.Scale)
	default:
		after = fmt.Sprintf("%s > CAST(%s AS %s)", name, lit, t)
	}
	return where(after, name, c.Nullable)
}

// OracleAfter is the same for Oracle.
func OracleAfter(c Column, value string) string {
	name := oracleQuote(c.Name)
	lit := sqltext.String(value)
	var after string
	t := strings.ToUpper(c.Type)
	family, _ := WatermarkFamily(true, c)
	switch {
	case family == WatermarkNumber:
		after = name + " > " + value
	case t == "DATE":
		after = fmt.Sprintf("%s > TO_DATE(%s, 'YYYY-MM-DD HH24:MI:SS')", name, sqltext.String(value[:19]))
	case t == "TIMESTAMP":
		// A query's: a DATE, or a timestamp whose digits past the sixth were
		// cut. The next microsecond is right for both.
		after = fmt.Sprintf("%s >= TO_TIMESTAMP(%s, 'YYYY-MM-DD HH24:MI:SS.FF9') + INTERVAL '0.000001' SECOND", name, lit)
	default:
		after = fmt.Sprintf("%s > TO_TIMESTAMP(%s, 'YYYY-MM-DD HH24:MI:SS.FF9')", name, lit)
	}
	return where(after, name, c.Nullable)
}

// where adds the rows whose watermark column is NULL: no watermark is ever
// past them, so without this they would be left behind in silence. They are
// read so that the run can fail and say so.
func where(after, name string, nullable bool) string {
	if nullable {
		after += " OR " + name + " IS NULL"
	}
	return " WHERE " + after
}

// A query is read past a watermark as the source of another SELECT. It is
// wrapped on every run, the first included, so that one that cannot be
// (SQL Server: a WITH, an ORDER BY) is refused before anything is loaded.
func SQLServerWrap(sql string) string { return "SELECT * FROM (\n" + sql + "\n) AS scoot_query" }
func OracleWrap(sql string) string    { return "SELECT * FROM (\n" + sql + "\n)" }

// WatermarkSQL is the DuckDB expression that takes the watermark of a staged
// extract, from the column as it was staged: before any column override
// rounds it. Text is what a TIMESTAMP(7-9) of Oracle is staged as.
func WatermarkSQL(family, duckColumn, duckType string) string {
	q := sqltext.DuckName(duckColumn)
	switch {
	case duckType == "VARCHAR":
		return "max(ltrim(" + q + "))"
	case family == WatermarkDatetime:
		return "strftime(max(" + q + "), '%Y-%m-%d %H:%M:%S.%f')"
	case family == WatermarkRowversion:
		return "hex(max(" + q + "))"
	}
	return "CAST(max(" + q + ") AS VARCHAR)"
}
