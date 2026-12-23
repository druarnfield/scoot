package definition

import (
	"fmt"

	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// OracleDate says a column of an Oracle extract holds dates, and how the
// staged extract holds them. Scoot's own decoder reads the fields Oracle
// prints, so a date arrives under Oracle's label and nothing relabels it
// (ADR 0003, as amended). A date the target cannot hold, a year before 1 or
// one of the twelve 29 Februaries of the Julian calendar alone, is not in
// the column at all: its row is NULL there and the companion column beside
// it holds the date as text. The zero value is a column that holds no
// Oracle date, which is every column of a SQL Server extract.
type OracleDate string

const (
	// OracleDay is a column staged as a TIMESTAMP with a companion column
	// beside it.
	OracleDay OracleDate = "day"
	// OracleDayUTC is the same staged as a TIMESTAMP WITH TIME ZONE, at
	// +00:00.
	OracleDayUTC OracleDate = "day_utc"
	// OraclePrinted is a column staged as the text Oracle printed, in the
	// format of the generated SELECT: it is parsed, and cut to
	// microseconds.
	OraclePrinted OracleDate = "printed"
	// OraclePrintedUTC is the same, the text being a UTC wall clock: it is
	// put at +00:00.
	OraclePrintedUTC OracleDate = "printed_utc"
)

// companion is the staged extract's companion column of a column of dates,
// as a DuckDB name; empty for any other column.
func (d Definition) companion(c Column) string {
	if c.OracleDate != OracleDay && c.OracleDate != OracleDayUTC {
		return ""
	}
	return sqltext.DuckName(source.OracleCompanion(d.Names(), c.Name))
}

// OracleDateRead is how one column holding Oracle dates is tested, and how
// it becomes the timestamps the target shows.
type OracleDateRead struct {
	// Check tests the column as it was staged: a value that has no date in
	// the calendar SQL Server uses offends. It shows the value as Oracle
	// prints it.
	Check Check
	// Type is the DuckDB type the column becomes and Using the DuckDB
	// expression, over the staged extract, that gives each value. Using
	// is only right for a column no value of which offends. Both are empty
	// for a column that is staged as it is loaded.
	Type, Using string
}

// printedInMicro is how much of the text Oracle prints holds the date down
// to its microseconds.
const printedInMicro = 26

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
			// The companion holds text only for a date the column could not.
			companion := d.companion(c)
			read.Check.Offends = companion + " IS NOT NULL"
			read.Check.Shows = companion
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
