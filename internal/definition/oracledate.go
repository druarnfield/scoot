package definition

import (
	"fmt"

	"github.com/druarnfield/scoot/internal/sqltext"
)

// OracleDate says a column of an Oracle extract holds dates, and how the
// staged extract holds them. Oracle labels a day before 1582-10-15 by the
// Julian calendar, and the extension carries the day across, not its
// label: such a column is relabelled before anything else looks at it, so
// the target shows the date Oracle prints (ADR 0003). The zero value is a
// column that holds no Oracle date, which is every column of a SQL Server
// extract.
type OracleDate string

const (
	// OracleDay is a column staged as a TIMESTAMP that carries Oracle's
	// day: it is relabelled.
	OracleDay OracleDate = "day"
	// OracleDayUTC is the same staged as a TIMESTAMP WITH TIME ZONE: it is
	// relabelled on its UTC wall clock.
	OracleDayUTC OracleDate = "day_utc"
	// OraclePrinted is a column staged as the text Oracle printed, in the
	// format of the generated SELECT: it already has Oracle's label, and
	// is only parsed, and cut to microseconds.
	OraclePrinted OracleDate = "printed"
	// OraclePrintedUTC is the same, the text being a UTC wall clock: it is
	// put at +00:00.
	OraclePrintedUTC OracleDate = "printed_utc"
)

// OracleDateRead is how one column holding Oracle dates becomes the
// timestamps the target shows.
type OracleDateRead struct {
	// Check tests the column as it was staged: a value that is not NULL
	// and has no date in the calendar SQL Server uses offends. It shows
	// the value as Oracle prints it.
	Check Check
	// Type is the DuckDB type the column becomes and Using the DuckDB
	// expression, over the staged extract, that gives each value. Using
	// is only right for a column no value of which offends.
	Type, Using string
}

// The first day Oracle and DuckDB label alike, and the day number of
// Oracle's 0001-01-01.
const (
	gregorianFrom  = "TIMESTAMP '1582-10-15 00:00:00'"
	julianYearOne  = 1721424
	printedInMicro = 26
)

// OracleDates is how each column of the definition that holds Oracle dates
// is read, in the definition's order. It is settled before any conversion
// to a declared type and before every other test.
func (d Definition) OracleDates() []OracleDateRead {
	var out []OracleDateRead
	for _, c := range d.Columns {
		q := sqltext.DuckName(c.Name)
		read := OracleDateRead{Check: Check{Column: c.Name, Type: c.Written(), Kind: CheckOracleDate}}
		switch c.OracleDate {
		case OracleDay, OracleDayUTC:
			// The wall clock the day is counted on.
			wall, suffix := q, ""
			if c.OracleDate == OracleDayUTC {
				wall, suffix = "timezone('UTC', "+q+")", " || ' +00:00'"
			}
			l := julianDayOf(wall)
			before := wall + " < " + gregorianFrom
			read.Check.Offends = fmt.Sprintf("%s AND (%s < %d OR %s IS NULL)", before, l.day, julianYearOne, l.date())
			read.Check.Shows = fmt.Sprintf("%[1]s || ' ' || strftime(%[2]s, '%%H:%%M:%%S') || "+
				"CASE WHEN microsecond(%[2]s) %% 1000000 = 0 THEN '' ELSE '.' || lpad(CAST(microsecond(%[2]s) %% 1000000 AS VARCHAR), 6, '0') END%[3]s",
				l.printed(), wall, suffix)
			read.Type = "TIMESTAMP"
			read.Using = fmt.Sprintf("CASE WHEN %s THEN %s + (%s - date_trunc('day', %s)) ELSE %s END", before, l.date(), wall, wall, wall)
			if c.OracleDate == OracleDayUTC {
				read.Type, read.Using = "TIMESTAMP WITH TIME ZONE", "timezone('UTC', "+read.Using+")"
			}
		case OraclePrinted, OraclePrintedUTC:
			// A space or a minus sign before the year, then nine digits of
			// the second: cut, not rounded, to six. A year before 1 and a
			// day the Gregorian calendar lacks are no timestamp.
			parsed := fmt.Sprintf("TRY_CAST(substr(ltrim(%s), 1, %d) AS TIMESTAMP)", q, printedInMicro)
			read.Check.Offends = fmt.Sprintf("%[1]s IS NOT NULL AND (ltrim(%[1]s) LIKE '-%%' OR %[2]s IS NULL)", q, parsed)
			read.Check.Shows = "trim(" + q + ")"
			read.Type, read.Using = "TIMESTAMP", parsed
			if c.OracleDate == OraclePrintedUTC {
				read.Type, read.Using = "TIMESTAMP WITH TIME ZONE", "timezone('UTC', "+parsed+")"
			}
		default:
			continue
		}
		out = append(out, read)
	}
	return out
}

// julianDay is the Julian calendar's label of the day a DuckDB timestamp is
// on, as DuckDB expressions: the arithmetic of the relabel macros of the
// spike oracle-early-dates, written out. Every division is of whole,
// positive numbers.
type julianDay struct {
	day, year, month, dayOfMonth string
}

func julianDayOf(timestamp string) julianDay {
	day := "CAST(julian(CAST(" + timestamp + " AS DATE)) AS BIGINT)"
	e := "(4 * (" + day + " + 1401) + 3)"
	h := "(5 * ((" + e + " % 1461) // 4) + 2)"
	month := "(((" + h + " // 153 + 2) % 12) + 1)"
	return julianDay{
		day:        day,
		month:      month,
		dayOfMonth: "((" + h + " % 153) // 5 + 1)",
		year:       "(" + e + " // 1461 - 4716 + (14 - " + month + ") // 12)",
	}
}

// date is the date of that label in the calendar DuckDB and SQL Server
// use: NULL when it has none, which is so of 29 February in the twelve
// century years that calendar does not make leap years.
func (l julianDay) date() string {
	return "TRY_CAST(format('{:04d}-{:02d}-{:02d}', " + l.year + ", " + l.month + ", " + l.dayOfMonth + ") AS DATE)"
}

// printed is the label as Oracle prints it, with a signed year: its -0001
// is the year before its 0001.
func (l julianDay) printed() string {
	return fmt.Sprintf("(CASE WHEN %[1]s > 0 THEN lpad(CAST(%[1]s AS VARCHAR), 4, '0') ELSE '-' || lpad(CAST(-%[1]s AS VARCHAR), 4, '0') END"+
		" || '-' || lpad(CAST(%[2]s AS VARCHAR), 2, '0') || '-' || lpad(CAST(%[3]s AS VARCHAR), 2, '0'))", l.year, l.month, l.dayOfMonth)
}
