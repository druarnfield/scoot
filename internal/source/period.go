package source

// PROTOTYPE (#259): throwaway. What a window counts in: which values are
// periods, how they are written, and how to count back from one.
//
// A period is held in one form whatever the column's: the first day of a day,
// month or year as yyyy-mm-dd, or a plain whole number.

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/sqltext"
)

// The values of a window's `period`.
const (
	PeriodDay    = "day"
	PeriodMonth  = "month"
	PeriodYear   = "year"
	PeriodNumber = "number"
)

// How a column writes its periods.
const (
	WrittenDate    = "date"    // a date or date and time
	WrittenCompact = "compact" // 20261224, 202612, 2026: a whole number
	WrittenDigits  = "digits"  // the same, as text
	WrittenDashed  = "dashed"  // 2026-12-24, 2026-12: text
	WrittenNumber  = "number"  // period: number
)

// PeriodFamily is date, whole or text for a column that can hold periods.
func PeriodFamily(oracle bool, c Column) (string, bool) {
	switch strings.ToUpper(c.Type) {
	case "CHAR", "VARCHAR", "NCHAR", "NVARCHAR", "VARCHAR2", "NVARCHAR2", "XSD:STRING":
		return "text", true
	case "XSD:LONG", "XSD:INT", "XSD:SHORT":
		return "whole", true
	case "XSD:DATETIME":
		return "date", true
	}
	switch family, _ := WatermarkFamily(oracle, c); family {
	case WatermarkNumber:
		return "whole", true
	case WatermarkDatetime:
		return "date", true
	}
	return "", false
}

var layouts = map[string][2]string{
	PeriodDay: {"20060102", "2006-01-02"}, PeriodMonth: {"200601", "2006-01"}, PeriodYear: {"2006", "2006"},
}

// ParsePeriod reads one value of a period column.
func ParsePeriod(period, family, value string) (canonical, written string, ok bool) {
	value = strings.TrimRight(value, " ") // a char column's fill
	if period == PeriodNumber {
		n, err := strconv.ParseInt(value, 10, 64)
		return strconv.FormatInt(n, 10), WrittenNumber, err == nil && family != "date"
	}
	if family == "date" {
		if len(value) < 10 {
			return "", "", false
		}
		t, err := time.Parse(time.DateOnly, value[:10])
		return start(period, t).Format(time.DateOnly), WrittenDate, err == nil
	}
	l := layouts[period]
	if t, err := time.Parse(l[0], value); err == nil {
		written = WrittenDigits
		if family == "whole" {
			written = WrittenCompact
		}
		return t.Format(time.DateOnly), written, true
	}
	if t, err := time.Parse(l[1], value); err == nil && family == "text" {
		return t.Format(time.DateOnly), WrittenDashed, true
	}
	return "", "", false
}

func start(period string, t time.Time) time.Time {
	switch period {
	case PeriodMonth:
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	case PeriodYear:
		return time.Date(t.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// PeriodLess orders two periods.
func PeriodLess(period, a, b string) bool {
	if period != PeriodNumber {
		return a < b
	}
	x, _ := strconv.ParseInt(a, 10, 64)
	y, _ := strconv.ParseInt(b, 10, 64)
	return x < y
}

// WindowStart is the first of the `length` periods that end with newest.
func WindowStart(period, newest string, length int) (string, error) {
	back := length - 1
	if period == PeriodNumber {
		n, err := strconv.ParseInt(newest, 10, 64)
		return strconv.FormatInt(n-int64(back), 10), err
	}
	t, err := time.Parse(time.DateOnly, newest)
	if err != nil {
		return "", err
	}
	t = start(period, t) // the record may be of another unit: month to year, say
	switch period {
	case PeriodDay:
		t = t.AddDate(0, 0, -back)
	case PeriodMonth:
		t = t.AddDate(0, -back, 0)
	case PeriodYear:
		t = t.AddDate(-back, 0, 0)
	}
	return t.Format(time.DateOnly), nil
}

// Begun says a period has begun by the clock. The clock never moves a window;
// it only keeps a period of the future from being recorded as the newest.
func Begun(period, canonical string, now time.Time) bool {
	return period == PeriodNumber || canonical <= now.UTC().Format(time.DateOnly)
}

// ShowPeriod is a period as a message names it.
func ShowPeriod(period, canonical string) string {
	switch {
	case period == PeriodMonth && len(canonical) == 10:
		return canonical[:7]
	case period == PeriodYear && len(canonical) == 10:
		return canonical[:4]
	}
	return canonical
}

// WritePeriod is a period as its column writes it, as a literal both servers
// read. dateLiteral wraps a date.
func WritePeriod(period, written, canonical string, dateLiteral func(string) string) string {
	switch written {
	case WrittenDate:
		return dateLiteral(canonical)
	case WrittenNumber:
		return canonical
	}
	t, _ := time.Parse(time.DateOnly, canonical)
	switch written {
	case WrittenCompact:
		return t.Format(layouts[period][0])
	case WrittenDigits:
		return sqltext.String(t.Format(layouts[period][0]))
	}
	return sqltext.String(t.Format(layouts[period][1]))
}

// SQLServerFrom and OracleFrom are the WHERE clause that reads a window. The
// column stands bare, so that an index on it can be used. A row with no
// period is read on every run, which keeps the group of NULLs whole.
func SQLServerFrom(c Column, period, written, from string) string {
	name := sqltext.Bracket(c.Name)
	return where(name+" >= "+WritePeriod(period, written, from, func(d string) string {
		return "CAST('" + d + "' AS date)"
	}), name, c.Nullable)
}

func OracleFrom(c Column, period, written, from string) string {
	name := oracleQuote(c.Name)
	return where(name+" >= "+WritePeriod(period, written, from, func(d string) string {
		return "DATE '" + d + "'"
	}), name, c.Nullable)
}

// PeriodValuesSQL lists a staged extract's distinct period values, by day for
// a date column.
func PeriodValuesSQL(family, duckColumn, duckTable string) string {
	q := sqltext.DuckName(duckColumn)
	value := "CAST(" + q + " AS VARCHAR)"
	if family == "date" {
		value = "left(ltrim(" + value + "), 10)"
	}
	return fmt.Sprintf("SELECT %s, count(*) FROM %s GROUP BY 1 ORDER BY 1", value, sqltext.DuckName(duckTable))
}
