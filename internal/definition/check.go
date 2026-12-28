package definition

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// CheckKind is what one test of the check before writing tests.
type CheckKind string

const (
	// CheckNull is a NULL in a non-nullable column.
	CheckNull CheckKind = "null"
	// CheckKeyNull is a NULL in a column of a merge key that takes NULLs
	// everywhere else.
	CheckKeyNull CheckKind = "key_null"
	// CheckWatermarkNull is a NULL in the watermark column of a merge that
	// keeps the newest row of each key: such a row is never the newest, and
	// read again alone it would replace one that is.
	CheckWatermarkNull CheckKind = "watermark_null"
	// CheckWatermarkAhead is a date more than a day ahead of scoot's clock in
	// the watermark column of such a merge: the row would be the newest of its
	// key on every run.
	CheckWatermarkAhead CheckKind = "watermark_ahead"
	// CheckLength is a value longer than a bounded string or binary column.
	CheckLength CheckKind = "length"
	// CheckRange is a date or time outside the range of its target type, a
	// money or smallmoney value outside its type's range, or a
	// floating-point number that is not finite.
	CheckRange CheckKind = "range"
	// CheckCodePage is a character the target database's default code page
	// does not hold, in an overridden char or varchar column.
	CheckCodePage CheckKind = "code_page"
	// CheckConversion is a value that cannot be converted to the type a
	// column override declares.
	CheckConversion CheckKind = "conversion"
	// CheckOracleDate is an Oracle date with no date in the calendar SQL
	// Server uses: one before year 1, or a 29 February only the Julian
	// calendar has.
	CheckOracleDate CheckKind = "oracle_date"
)

// Check is one test of the check before writing: of one column of the
// staged extract against its target column. It is run in DuckDB, where the
// extract is staged, before anything is sent.
type Check struct {
	// Column is the column's name and Type its target type as the DDL
	// writes it, NOT NULL included.
	Column, Type string
	Kind         CheckKind
	// Bound is the bound or range the column is held to, in words; empty
	// where the type says it all.
	Bound string
	// Offends is a DuckDB predicate over the staged extract that is true of
	// an offending row.
	Offends string
	// Shows is a DuckDB expression that prints an offending row's value as
	// text; empty when the value is NULL.
	Shows string
	// quoted says the value is text, shown in quotes.
	quoted bool
}

// CodePage is the default code page of a target's database, and what the
// server said it holds.
type CodePage struct {
	// Number is the code page and Collation the database's default
	// collation, which fixes it.
	Number    int
	Database  string
	Collation string
	// Holds are the code points of U+0000 to U+FFFF the code page holds
	// exactly, in any order.
	Holds []int
}

// Misfit is a regular expression that matches any character the code page
// does not hold: one character class, the complement of what it holds. A
// character above U+FFFF is never held.
func (p CodePage) Misfit() string {
	points := slices.Clone(p.Holds)
	slices.Sort(points)
	var b strings.Builder
	b.WriteString("[^")
	for i := 0; i < len(points); {
		j := i
		for j+1 < len(points) && points[j+1] <= points[j]+1 {
			j++
		}
		fmt.Fprintf(&b, `\x{%x}`, points[i])
		if points[j] != points[i] {
			fmt.Fprintf(&b, `-\x{%x}`, points[j])
		}
		i = j + 1
	}
	b.WriteString("]")
	return b.String()
}

// targetType is a target type's name, lower case, with the first number in
// its brackets.
type targetType struct {
	name string
	n    int
	// bounded says the type was written with a number: a length or a
	// precision.
	bounded bool
}

var typeParts = regexp.MustCompile(`^([a-z0-9_]+)\s*(?:\(\s*(\d+|max)\b)?`)

func readType(written string) targetType {
	m := typeParts.FindStringSubmatch(strings.ToLower(strings.TrimSpace(written)))
	if m == nil {
		return targetType{}
	}
	t := targetType{name: m[1]}
	if n, err := strconv.Atoi(m[2]); err == nil {
		t.n, t.bounded = n, true
	}
	return t
}

// charOverride says the column is a char or varchar a column override
// declares: the columns that take the target database's default collation.
func (c Column) charOverride() bool {
	return c.Declared != nil && (c.Declared.Name == "char" || c.Declared.Name == "varchar")
}

// NeedsCodePage says the check tests a column against the target database's
// default code page, so the server must be asked what that holds.
func (d Definition) NeedsCodePage() bool {
	return slices.ContainsFunc(d.Columns, Column.charOverride)
}

// Conversions are the tests of every conversion to a declared type, run on
// the extract as it was staged: a value that is not NULL and does not
// convert offends. A value that converts with less precision does not.
func (d Definition) Conversions() []Check {
	var out []Check
	for _, c := range d.Columns {
		if c.Declared == nil {
			continue
		}
		q := sqltext.DuckName(c.Name)
		out = append(out, Check{
			Column: c.Name, Type: c.Written(), Kind: CheckConversion,
			Offends: fmt.Sprintf("%s IS NOT NULL AND TRY_CAST(%s AS %s) IS NULL", q, q, c.Declared.DuckDB()),
			Shows:   "CAST(" + q + " AS VARCHAR)",
		})
	}
	return out
}

// longerInUTF16 is the DuckDB predicate for a string longer than a bound as
// nchar and nvarchar count it: in UTF-16 code units, two for each character
// above U+FFFF. DuckDB's length counts code points and strlen bytes, which
// settle most values: only one with more bytes than the bound and no more
// code points has its characters above U+FFFF counted.
const longerInUTF16 = `CASE WHEN length(%[1]s) > %[2]d THEN true WHEN strlen(%[1]s) <= %[2]d THEN false ` +
	`ELSE length(%[1]s) + length(regexp_replace(%[1]s, '[^\x{10000}-\x{10FFFF}]', '', 'g')) > %[2]d END`

// Checks are the tests of the staged extract against the definition, run
// once every declared type is converted to: the length of every bounded
// string and binary column, a NULL in every non-nullable column, every
// date and time column against the range of its target type, every money
// and smallmoney column against its type's range, every float and real
// column for a number that is not finite, and every
// character of an overridden char or varchar column against the code page,
// when one is given. Loss of precision is never tested.
func (d Definition) Checks(page *CodePage) []Check {
	var out []Check
	for _, c := range d.Columns {
		q := sqltext.DuckName(c.Name)
		check := func(kind CheckKind, bound, offends, shows string, quoted bool) {
			out = append(out, Check{Column: c.Name, Type: c.Written(), Kind: kind, Bound: bound, Offends: offends, Shows: shows, quoted: quoted})
		}
		if !c.Nullable {
			check(CheckNull, "", d.null(c), "", false)
		}
		if c.parquetNanos() {
			// Staged in nanoseconds, and its column holds units of 100: a
			// finer value is cut by the bulk encoder, as every read of
			// scoot's cuts a fraction. It has no test: every moment a count
			// of nanoseconds holds is inside the column's range, and the
			// encoder refuses a time past the day's end by itself.
			continue
		}
		t := readType(c.Type)
		switch t.name {
		case "nchar", "nvarchar":
			if t.bounded {
				check(CheckLength, fmt.Sprintf("at most %d UTF-16 code units", t.n),
					fmt.Sprintf(longerInUTF16, q, t.n), q, true)
			}
		case "char", "varchar":
			// Counted in characters: exact for an override, which exists
			// only in a single-byte code page, and never more than the
			// bytes a carried column's values already fitted in.
			if t.bounded {
				check(CheckLength, "at most "+lengthOf(t.n, "character"), fmt.Sprintf("length(%s) > %d", q, t.n), q, true)
			}
			if page != nil && c.charOverride() {
				check(CheckCodePage,
					fmt.Sprintf("the characters of code page %d, the default of the database %s (%s)", page.Number, page.Database, page.Collation),
					fmt.Sprintf("regexp_matches(%s, %s)", q, sqltext.String(page.Misfit())), q, true)
			}
		case "binary", "varbinary":
			if t.bounded {
				check(CheckLength, "at most "+lengthOf(t.n, "byte"), fmt.Sprintf("octet_length(%s) > %d", q, t.n), "'0x' || hex("+q+")", false)
			}
		case "date":
			check(CheckRange, "0001-01-01 to 9999-12-31",
				fmt.Sprintf("%[1]s < DATE '0001-01-01' OR %[1]s > DATE '9999-12-31'", q), "CAST("+q+" AS VARCHAR)", false)
		case "datetime2":
			// The last instant the declared precision holds: a later one
			// would round into year 10000.
			last := "9999-12-31 23:59:59"
			if t.n > 0 {
				last += "." + strings.Repeat("9", min(t.n, 6))
			}
			check(CheckRange, "0001-01-01 to 9999-12-31",
				fmt.Sprintf("%[1]s < TIMESTAMP '0001-01-01 00:00:00' OR %[1]s > TIMESTAMP '%[2]s'", q, last), "CAST("+q+" AS VARCHAR)", false)
		case "datetime":
			// datetime rounds to a three-hundredth of a second: .998 is the
			// last value that rounds down to its last instant.
			check(CheckRange, "1753-01-01 to 9999-12-31",
				fmt.Sprintf("%[1]s < TIMESTAMP '1753-01-01 00:00:00' OR %[1]s > TIMESTAMP '9999-12-31 23:59:59.998'", q), "CAST("+q+" AS VARCHAR)", false)
		case "smalldatetime":
			// smalldatetime rounds to the minute: half a minute past its
			// last one rounds out of range. The value is rounded to the
			// second before the server rounds it, so 23:59:29.5 is already
			// 23:59:30.
			check(CheckRange, "1900-01-01 to 2079-06-06",
				fmt.Sprintf("%[1]s < TIMESTAMP '1900-01-01 00:00:00' OR %[1]s >= TIMESTAMP '2079-06-06 23:59:29.5'", q), "CAST("+q+" AS VARCHAR)", false)
		case "money":
			// Staged as DECIMAL(19,4), which holds more than money does.
			check(CheckRange, "-922337203685477.5808 to 922337203685477.5807",
				fmt.Sprintf("%[1]s < -922337203685477.5808 OR %[1]s > 922337203685477.5807", q), "CAST("+q+" AS VARCHAR)", false)
		case "smallmoney":
			// Staged as DECIMAL(10,4), which holds more than smallmoney does.
			check(CheckRange, "-214748.3648 to 214748.3647",
				fmt.Sprintf("%[1]s < -214748.3648 OR %[1]s > 214748.3647", q), "CAST("+q+" AS VARCHAR)", false)
		case "datetimeoffset":
			check(CheckRange, "0001-01-01 to 9999-12-31",
				fmt.Sprintf("%[1]s < TIMESTAMPTZ '0001-01-01 00:00:00+00' OR %[1]s > TIMESTAMPTZ '9999-12-31 23:59:59.999999+00'", q), "CAST("+q+" AS VARCHAR)", false)
		case "float", "real":
			// DuckDB's floating-point types hold NaN and the infinities,
			// which SQL Server's lack.
			check(CheckRange, "finite numbers only",
				fmt.Sprintf("isnan(%[1]s) OR isinf(%[1]s)", q), "CAST("+q+" AS VARCHAR)", false)
		case "time":
			// DuckDB's TIME also holds 24:00:00, which SQL Server's lacks.
			check(CheckRange, "00:00:00 to 23:59:59.999999",
				fmt.Sprintf("%s > TIME '23:59:59.999999'", q), "CAST("+q+" AS VARCHAR)", false)
		}
	}
	return out
}

// KeyNulls are the tests of the staged extract for a NULL in a column of a
// merge key, one for each that Checks does not test already because the
// column takes no NULL at all.
func (d Definition) KeyNulls(key []string) []Check {
	var out []Check
	for _, c := range d.Columns {
		if c.Nullable && slices.ContainsFunc(key, func(name string) bool { return strings.EqualFold(name, c.Name) }) {
			out = append(out, Check{Column: c.Name, Type: c.Written(), Kind: CheckKeyNull, Offends: d.null(c)})
		}
	}
	return out
}

// WatermarkNulls is the test of the staged extract for a NULL in the watermark
// column, for a merge that keeps the newest row of each key. There is none
// where Checks tests for it already, because the column takes no NULL at all.
func (d Definition) WatermarkNulls(watermark string) []Check {
	at := d.Find(watermark)
	if at < 0 || !d.Columns[at].Nullable {
		return nil
	}
	c := d.Columns[at]
	return []Check{{Column: c.Name, Type: c.Written(), Kind: CheckWatermarkNull, Offends: d.null(c)}}
}

// null is the DuckDB predicate for a NULL of the source's in a column.
func (d Definition) null(c Column) string {
	null := sqltext.DuckName(c.Name) + " IS NULL"
	if companion := d.companion(c); companion != "" {
		// A date the column could not hold is in its companion, and is
		// reported there: the row is not a NULL as well.
		null += " AND " + companion + " IS NULL"
	}
	return null
}

// Violation is a test of the check before writing that rows of the extract
// offend.
type Violation struct {
	Check Check
	// Rows is the number of offending rows.
	Rows int64
	// Values are up to five distinct offending values, as the source
	// prints them; More says there are others.
	Values []string
	More   bool
}

// shownLength is the most characters of one offending value a message
// shows.
const shownLength = 60

// CheckFailed is the message of a pipeline run the check before writing
// failed: every offending column with its target type, its bound or range,
// the number of offending rows and the offending values given.
func CheckFailed(target string, violations []Violation) Report {
	return reportOf(offences(violations, true), offences(violations, false), func(rows string) string {
		return fmt.Sprintf("the extract does not fit %s, and nothing was written: %s; handle the values in the query", target, rows)
	})
}

// offences is the violations as a message says them, with the values given or,
// for scoot's records, without.
func offences(violations []Violation, values bool) string {
	parts := make([]string, len(violations))
	for i, v := range violations {
		c := v.Check
		rows := numtext.Count(v.Rows, "row") + " hold"
		if v.Rows == 1 {
			rows += "s"
		}
		var s string
		switch c.Kind {
		case CheckNull:
			s = fmt.Sprintf("column %s is %s, and %s NULL", c.Column, c.Type, rows)
		case CheckKeyNull:
			s = fmt.Sprintf("column %s is part of the key, and %s NULL", c.Column, rows)
		case CheckWatermarkNull:
			s = fmt.Sprintf("column %s is the watermark, by which duplicate_keys: newest tells the newest row of a key, and %s NULL", c.Column, rows)
		case CheckWatermarkAhead:
			s = fmt.Sprintf("column %s is the watermark, by which duplicate_keys: newest tells the newest row of a key, and %s a date more than a day ahead of scoot's clock, in UTC", c.Column, rows)
		case CheckLength:
			s = fmt.Sprintf("column %s is %s, which holds %s, and %s a longer value", c.Column, c.Type, c.Bound, rows)
		case CheckRange:
			s = fmt.Sprintf("column %s is %s, which holds %s, and %s a value outside it", c.Column, c.Type, c.Bound, rows)
		case CheckCodePage:
			s = fmt.Sprintf("column %s is %s, which holds only %s, and %s another character", c.Column, c.Type, c.Bound, rows)
		case CheckOracleDate:
			s = fmt.Sprintf("column %s is %s, and %s an Oracle date the calendar SQL Server uses does not have (a year before 1, or a 29 February of the Julian calendar alone)", c.Column, c.Type, rows)
		case CheckConversion:
			s = fmt.Sprintf("column %s is declared %s by a column override, and %s a value that cannot be converted to it", c.Column, c.Type, rows)
		}
		if values && len(v.Values) > 0 {
			shown := make([]string, len(v.Values))
			for j, value := range v.Values {
				shown[j] = show(value, c.quoted)
			}
			if v.More {
				shown = append(shown, "…")
			}
			s += ": " + strings.Join(shown, ", ")
		}
		parts[i] = s
	}
	return strings.Join(parts, "; ")
}

// SweepCheckFailed is CheckFailed for the rows a sweep read of the key and
// the watermark column of everything a pipeline reads, which is read. An
// ordinary run tests only the rows it reads, so it may never have met them.
func SweepCheckFailed(target, read string, violations []Violation) Report {
	// A row with no watermark value, or one dated far ahead, is read by every
	// run: under duplicate_keys: newest each fails an ordinary run as well.
	everyRun := len(violations) > 0
	for _, v := range violations {
		everyRun = everyRun && (v.Check.Kind == CheckWatermarkNull || v.Check.Kind == CheckWatermarkAhead)
	}
	return reportOf(offences(violations, true), offences(violations, false), func(rows string) string {
		if everyRun {
			return fmt.Sprintf("the keys of %s do not fit %s, and nothing was written: %s; every run reads such a row, so a run without a sweep fails on it as well: handle the values at the source",
				read, target, rows)
		}
		return fmt.Sprintf("the keys of %s do not fit %s, and nothing was written: %s; a sweep reads the key and the watermark column of every row, and an ordinary run tests only the rows it reads, so the runs before this one may never have seen these rows: handle the values at the source, or name a key that has one in every row",
			read, target, rows)
	})
}

// show is one offending value as a message shows it: text in quotes, and a
// long value cut, with its length.
func show(value string, quoted bool) string {
	runes := []rune(value)
	cut := len(runes) > shownLength
	if cut {
		value = string(runes[:shownLength]) + "…"
	}
	if quoted {
		value = "'" + value + "'"
	}
	if cut {
		value += fmt.Sprintf(" (%d characters)", len(runes))
	}
	return value
}

// lengthOf is a length and its unit, the number written as the type writes
// it: 4000 bytes, as in varbinary(4000), not 4,000.
func lengthOf(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}
