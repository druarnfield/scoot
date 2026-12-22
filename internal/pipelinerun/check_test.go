package pipelinerun

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
)

// staged is a DuckDB holding one staged extract, the table "stage", made
// from the given SELECT.
func staged(t *testing.T, query string) *sql.DB {
	t.Helper()
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`CREATE TABLE "stage" AS ` + query); err != nil {
		t.Fatal(err)
	}
	return db
}

// found is what a check found, one violation a line: the column, the kind
// of test, the offending rows and the values shown.
func found(t *testing.T, db *sql.DB, def definition.Definition, page *definition.CodePage) []string {
	t.Helper()
	violations, err := Check(context.Background(), db, "stage", def, page)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, v := range violations {
		line := fmt.Sprintf("%s %s %d: %s", v.Check.Column, v.Check.Kind, v.Rows, strings.Join(v.Values, "|"))
		if v.More {
			line += "|more"
		}
		out = append(out, line)
	}
	return out
}

func column(name, typ string) definition.Column {
	return definition.Column{Name: name, Type: typ, Nullable: true}
}

func override(t *testing.T, name, typ string) definition.Column {
	t.Helper()
	w, err := definition.ParseWritableType(typ)
	if err != nil {
		t.Fatal(err)
	}
	return definition.Column{Name: name, Type: w.String(), Nullable: true, Overridden: true, Declared: &w}
}

func same(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the violations:\n got %q\nwant %q", got, want)
	}
}

// nvarchar counts UTF-16 code units, so a character above U+FFFF counts
// twice; varchar counts characters; binary counts bytes.
func TestAValueLongerThanItsColumnIsAViolation(t *testing.T) {
	db := staged(t, `SELECT * FROM (VALUES
		('ab', 'ééé', '\x01\x02'::BLOB),
		('😀', 'abc', '\x01'::BLOB),
		('abc', 'abcd', '\x01\x02\x03'::BLOB),
		('😀😀', NULL, NULL),
		('a😀', 'ééé', NULL)) t(n, v, b)`)
	def := definition.Definition{Columns: []definition.Column{
		column("n", "nvarchar(2)"), column("v", "varchar(3) COLLATE Latin1_General_CI_AS"), column("b", "varbinary(2)"),
	}}
	same(t, found(t, db, def, nil), []string{
		"n length 3: abc|a😀|😀😀",
		"v length 1: abcd",
		"b length 1: 0x010203",
	})
}

func TestANULLInANonNullableColumnIsAViolation(t *testing.T) {
	db := staged(t, `SELECT * FROM (VALUES (1, 'a'), (NULL, 'b'), (NULL, NULL)) t(id, name)`)
	def := definition.Definition{Columns: []definition.Column{
		{Name: "id", Type: "int", Nullable: false, Overridden: true}, column("name", "nvarchar(5)"),
	}}
	same(t, found(t, db, def, nil), []string{"id null 2: "})
}

// Each date and time type has its own range; the first and last values a
// type holds pass.
func TestADateOutsideItsTargetTypesRangeIsAViolation(t *testing.T) {
	db := staged(t, `SELECT d::DATE AS d, ts::TIMESTAMP AS d2, ts::TIMESTAMP AS dt, ts::TIMESTAMP AS sdt FROM (VALUES
		('0001-01-01', '0001-01-01 00:00:00'),
		('9999-12-31', '9999-12-31 23:59:59.999999'),
		('0044-03-15 (BC)', '0044-03-15 (BC) 12:00:00'),
		('1752-12-31', '1752-12-31 23:59:59.999999'),
		('1753-01-01', '1753-01-01 00:00:00'),
		('1899-12-31', '1899-12-31 23:59:59'),
		('1900-01-01', '1900-01-01 00:00:00'),
		('2079-06-06', '2079-06-06 23:59:29'),
		('2079-06-07', '2079-06-07 00:00:00'),
		(NULL, NULL)) t(d, ts)`)
	def := definition.Definition{Columns: []definition.Column{
		column("d", "date"), column("d2", "datetime2(6)"), column("dt", "datetime"), column("sdt", "smalldatetime"),
	}}
	same(t, found(t, db, def, nil), []string{
		"d range 1: 0044-03-15 (BC)",
		"d2 range 1: 0044-03-15 (BC) 12:00:00",
		"dt range 4: 0001-01-01 00:00:00|0044-03-15 (BC) 12:00:00|1752-12-31 23:59:59.999999|9999-12-31 23:59:59.999999",
		"sdt range 7: 0001-01-01 00:00:00|0044-03-15 (BC) 12:00:00|1752-12-31 23:59:59.999999|1753-01-01 00:00:00|1899-12-31 23:59:59|more",
	})
}

// A smalldatetime value is rounded to the second before the server rounds it
// to the minute, so the last value its range holds is 2079-06-06
// 23:59:29.499999: 23:59:29.5 rounds to 23:59:30 and then out of range.
func TestASmalldatetimeThatRoundsPastItsLastMinuteIsAViolation(t *testing.T) {
	db := staged(t, `SELECT ts::TIMESTAMP AS sdt, ts::TIMESTAMP AS seen FROM (VALUES
		('2079-06-06 23:59:29'),
		('2079-06-06 23:59:29.499999'),
		('2079-06-06 23:59:29.5'),
		('2079-06-06 23:59:29.999999'),
		('2079-06-06 23:59:30'),
		(NULL)) t(ts)`)
	def := definition.Definition{Columns: []definition.Column{
		column("sdt", "smalldatetime"), override(t, "seen", "smalldatetime"),
	}}
	same(t, found(t, db, def, nil), []string{
		"sdt range 3: 2079-06-06 23:59:29.5|2079-06-06 23:59:29.999999|2079-06-06 23:59:30",
		"seen range 3: 2079-06-06 23:59:29.5|2079-06-06 23:59:29.999999|2079-06-06 23:59:30",
	})
}

// money and smallmoney are staged as DECIMAL(19,4) and DECIMAL(10,4), which
// hold more than the two types do: a value beyond the type's range is a
// violation, and the first and last values it holds pass. The ranges are
// SQL Server's, measured on 2019: -922337203685477.5808 converts to money
// and -214748.3648 to smallmoney, and 214748.3648 overflows smallmoney.
func TestAMoneyOrSmallmoneyValueOutsideItsRangeIsAViolation(t *testing.T) {
	db := staged(t, `SELECT m::DECIMAL(19,4) AS m, s::DECIMAL(10,4) AS s, s::DECIMAL(10,4) AS o FROM (VALUES
		('-922337203685477.5808', '-214748.3648'),
		('922337203685477.5807', '214748.3647'),
		('-922337203685477.5809', '-214748.3649'),
		('922337203685477.5808', '214748.3648'),
		('999999999999999.9999', '999999.9999'),
		('0', '0'),
		(NULL, NULL)) t(m, s)`)
	def := definition.Definition{Columns: []definition.Column{
		column("m", "money"), column("s", "smallmoney"), override(t, "o", "smallmoney"),
	}}
	same(t, found(t, db, def, nil), []string{
		"m range 3: -922337203685477.5809|922337203685477.5808|999999999999999.9999",
		"s range 3: -214748.3649|214748.3648|999999.9999",
		"o range 3: -214748.3649|214748.3648|999999.9999",
	})
}

// A value that cannot be converted to the declared type is a violation, and
// the column's other tests wait for a run in which it converts.
func TestAValueThatDoesNotConvertToTheDeclaredTypeIsAViolation(t *testing.T) {
	db := staged(t, `SELECT * FROM (VALUES ('42', 12, 'x', 1.5), ('many', 300, 'yz', 2.5), (NULL, NULL, 'wxyz', NULL), ('7.5', -1, '', 99999.99)) t(qty, small, code, amount)`)
	def := definition.Definition{Columns: []definition.Column{
		override(t, "qty", "int"), override(t, "small", "tinyint"), override(t, "code", "varchar(2)"), override(t, "amount", "decimal(5,1)"),
	}}
	def.Columns[0].Nullable = false
	same(t, found(t, db, def, nil), []string{
		"qty conversion 1: many",
		"qty null 1: ",
		"small conversion 2: -1|300",
		"code length 1: wxyz",
		"amount conversion 1: 99999.99",
	})
}

// Loss of precision is not a violation: a narrower scale rounds, and the
// staged column is left holding the declared type.
func TestLossOfPrecisionIsNotAViolationAndTheColumnIsConverted(t *testing.T) {
	db := staged(t, `SELECT * FROM (VALUES (12.345, '2024-02-29 13:45:10.123456'::TIMESTAMP, '42'), (-0.005, '1999-12-31 23:59:59.999999'::TIMESTAMP, NULL)) t(amount, seen, qty)`)
	def := definition.Definition{Columns: []definition.Column{
		override(t, "amount", "decimal(10,2)"), override(t, "seen", "smalldatetime"), override(t, "qty", "int"),
	}}
	same(t, found(t, db, def, nil), nil)
	var types, amounts string
	err := db.QueryRow(`SELECT (SELECT string_agg(typeof(amount) || ' ' || typeof(seen) || ' ' || typeof(qty), '') FROM (SELECT * FROM "stage" LIMIT 1)),
		(SELECT string_agg(CAST(amount AS VARCHAR), ' ' ORDER BY amount) FROM "stage")`).Scan(&types, &amounts)
	if err != nil {
		t.Fatal(err)
	}
	if types != "DECIMAL(10,2) TIMESTAMP INTEGER" || amounts != "-0.01 12.35" {
		t.Errorf("the staged columns are %s holding %s", types, amounts)
	}
}

// One regular expression finds any character the code page lacks, a
// character above U+FFFF included, in an overridden char or varchar
// column, however long the value.
func TestACharacterOutsideTheCodePageIsAViolation(t *testing.T) {
	long := strings.Repeat("abc def ", 40)
	db := staged(t, fmt.Sprintf(`SELECT * FROM (VALUES
		('café', 'café'), ('line
two', 'Ω'), ('Ωmega', NULL), ('😀', 'x'), ('a𝄞b', 'x'), ('𠀀', 'x'), ('%[1]s', 'x'), ('%[1]sŁ', 'x'), (NULL, 'x'), ('', 'x')) t(name, kept)`, long))
	holds := []int{'\n', 0xE9}
	for c := ' '; c <= '~'; c++ {
		holds = append(holds, int(c))
	}
	page := &definition.CodePage{Number: 1252, Database: "db", Collation: "Latin1_General_CI_AS", Holds: holds}
	def := definition.Definition{Columns: []definition.Column{
		override(t, "name", "varchar(400)"), column("kept", "varchar(10) COLLATE Greek_CI_AS"),
	}}
	same(t, found(t, db, def, page), []string{
		"name code_page 5: " + long + "Ł|a𝄞b|Ωmega|😀|𠀀",
	})
}

// A failure shows up to five distinct offending values and counts every
// offending row.
func TestAViolationShowsUpToFiveDistinctValuesAndCountsEveryRow(t *testing.T) {
	db := staged(t, `SELECT 'value ' || (i % 7) AS name FROM range(21) t(i)`)
	def := definition.Definition{Columns: []definition.Column{column("name", "nvarchar(3)")}}
	same(t, found(t, db, def, nil), []string{"name length 21: value 0|value 1|value 2|value 3|value 4|more"})
}

// held is every row of the staged extract, each value as DuckDB prints it.
func held(t *testing.T, db *sql.DB, columns ...string) []string {
	t.Helper()
	for i, c := range columns {
		columns[i] = "COALESCE(CAST(" + c + " AS VARCHAR), 'NULL')"
	}
	rows, err := db.Query(`SELECT ` + strings.Join(columns, " || ' ' || ") + ` FROM "stage" ORDER BY rowid`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func oracleDate(name, typ string, as definition.OracleDate) definition.Column {
	return definition.Column{Name: name, Type: typ, Nullable: true, OracleDate: as}
}

// The values are those the early-date spike read: what DuckDB holds for a
// date Oracle prints. Before 1582-10-15 the extension carries the day and
// not its label, and the check puts the label back.
func TestAnOracleDateBefore1582IsRelabelledToTheDateOraclePrints(t *testing.T) {
	db := staged(t, `SELECT * FROM (VALUES
		(1, TIMESTAMP '0001-12-30 (BC) 00:00:00'),
		(2, TIMESTAMP '0001-12-31 (BC) 00:00:00'),
		(3, TIMESTAMP '0001-01-01 00:00:00'),
		(4, TIMESTAMP '0001-12-30 (BC) 13:14:15'),
		(5, TIMESTAMP '0001-12-29 00:00:00'),
		(6, TIMESTAMP '0100-02-28 00:00:00'),
		(7, TIMESTAMP '0200-03-01 00:00:00'),
		(8, TIMESTAMP '0300-03-02 00:00:00'),
		(9, TIMESTAMP '1000-01-06 00:00:00'),
		(10, TIMESTAMP '1500-03-11 00:00:00'),
		(11, TIMESTAMP '1582-10-14 23:59:59.999999'),
		(12, TIMESTAMP '1582-10-15 00:00:00'),
		(13, TIMESTAMP '1752-12-31 00:00:00'),
		(14, TIMESTAMP '2026-12-17 13:14:15'),
		(15, TIMESTAMP '9999-12-31 23:59:59'),
		(16, NULL)) t(id, d)`)
	def := definition.Definition{Columns: []definition.Column{
		column("id", "int"), oracleDate("d", "datetime2(6)", definition.OracleDay),
	}}
	same(t, found(t, db, def, nil), nil)
	same(t, held(t, db, "id", "d"), []string{
		"1 0001-01-01 00:00:00",
		"2 0001-01-02 00:00:00",
		"3 0001-01-03 00:00:00",
		"4 0001-01-01 13:14:15",
		"5 0001-12-31 00:00:00",
		"6 0100-03-01 00:00:00",
		"7 0200-03-01 00:00:00",
		"8 0300-03-01 00:00:00",
		"9 1000-01-01 00:00:00",
		"10 1500-03-01 00:00:00",
		"11 1582-10-04 23:59:59.999999",
		"12 1582-10-15 00:00:00",
		"13 1752-12-31 00:00:00",
		"14 2026-12-17 13:14:15",
		"15 9999-12-31 23:59:59",
		"16 NULL",
	})
}

// A year before 1 and a 29 February the Gregorian calendar lacks have no
// date SQL Server holds. They are shown as Oracle prints them, their column
// is left as it was staged, and the other columns are still relabelled.
// Oracle's -0044-03-15 arrives as 13 March 45 BC and its -0001-12-31 as 29
// December 2 BC (measured by the spikes).
func TestAnOracleDateWithNoGregorianLabelIsAViolationShownAsOraclePrintsIt(t *testing.T) {
	db := staged(t, `SELECT * FROM (VALUES
		(TIMESTAMP '0045-03-13 (BC) 00:00:00', TIMESTAMP '1000-01-06 00:00:00', TIMESTAMP '2020-01-01 00:00:00'),
		(TIMESTAMP '0002-12-29 (BC) 13:14:15.5', TIMESTAMP '1000-01-06 00:00:00', NULL),
		(TIMESTAMP '0100-02-27 00:00:00', TIMESTAMP '1000-01-06 00:00:00', NULL),
		(TIMESTAMP '0100-02-27 00:00:00', TIMESTAMP '1000-01-06 00:00:00', NULL),
		(TIMESTAMP '1000-01-06 00:00:00', NULL, NULL)) t(bad, good, needed)`)
	def := definition.Definition{Columns: []definition.Column{
		oracleDate("bad", "datetime", definition.OracleDay),
		oracleDate("good", "datetime2(0)", definition.OracleDay),
		{Name: "needed", Type: "datetime2(0)", OracleDate: definition.OracleDay},
	}}
	same(t, found(t, db, def, nil), []string{
		"bad oracle_date 4: -0001-12-31 13:14:15.500000|-0044-03-15 00:00:00|0100-02-29 00:00:00",
		"needed null 4: ",
	})
	same(t, held(t, db, "bad", "good"), []string{
		"0045-03-13 (BC) 00:00:00 1000-01-01 00:00:00",
		"0002-12-29 (BC) 13:14:15.5 1000-01-01 00:00:00",
		"0100-02-27 00:00:00 1000-01-01 00:00:00",
		"0100-02-27 00:00:00 1000-01-01 00:00:00",
		"1000-01-06 00:00:00 NULL",
	})
}

// A TIMESTAMP WITH LOCAL TIME ZONE is staged at +00:00 and relabelled on
// its UTC wall clock, whatever the session's time zone.
func TestAnOracleTimestampStagedWithATimeZoneIsRelabelledOnItsUTCWallClock(t *testing.T) {
	db := staged(t, `SELECT * FROM (VALUES
		(TIMESTAMPTZ '1000-01-06 23:30:00+00', TIMESTAMPTZ '2020-01-01 00:00:00+00'),
		(TIMESTAMPTZ '0001-12-30 (BC) 00:00:00+00', TIMESTAMPTZ '0100-02-27 12:00:00+00'),
		(TIMESTAMPTZ '2020-06-15 12:00:00+05', NULL)) t(tl, bad)`)
	if _, err := db.Exec(`SET TimeZone = 'Pacific/Auckland'`); err != nil {
		t.Skipf("this DuckDB has no time zones: %v", err)
	}
	def := definition.Definition{Columns: []definition.Column{
		oracleDate("tl", "datetimeoffset(6)", definition.OracleDayUTC),
		oracleDate("bad", "datetimeoffset(6)", definition.OracleDayUTC),
	}}
	same(t, found(t, db, def, nil), []string{"bad oracle_date 1: 0100-02-29 12:00:00 +00:00"})
	same(t, held(t, db, "typeof(tl)", "timezone('UTC', tl)"), []string{
		"TIMESTAMP WITH TIME ZONE 1000-01-01 23:30:00",
		"TIMESTAMP WITH TIME ZONE 0001-01-01 00:00:00",
		"TIMESTAMP WITH TIME ZONE 2020-06-15 07:00:00",
	})
}

// A TIMESTAMP(7-9) is staged as the text Oracle printed: it has Oracle's
// label already, so it is parsed and cut to microseconds and never
// relabelled. A value that does not parse is an unloadable date.
func TestAnOracleTimestampStagedAsPrintedTextIsParsedAndNotRelabelled(t *testing.T) {
	db := staged(t, `SELECT * FROM (VALUES
		(' 1000-01-01 00:00:00.123456789', ' 1500-03-01 00:00:00.999999999', ' 2020-06-15 01:02:03.000000000'),
		(' 0001-01-01 00:00:00.000000000', ' 0001-01-01 00:00:00.000000000', ' 1500-02-29 12:00:00.123456700'),
		(NULL, NULL, '-0044-03-15 12:00:00.123456789')) t(t9, tl9, bad)`)
	def := definition.Definition{Columns: []definition.Column{
		oracleDate("t9", "datetime2(6)", definition.OraclePrinted),
		oracleDate("tl9", "datetimeoffset(6)", definition.OraclePrintedUTC),
		oracleDate("bad", "datetime2(6)", definition.OraclePrinted),
	}}
	same(t, found(t, db, def, nil), []string{
		"bad oracle_date 2: -0044-03-15 12:00:00.123456789|1500-02-29 12:00:00.123456700",
	})
	same(t, held(t, db, "typeof(t9)", "t9", "typeof(tl9)", "timezone('UTC', tl9)", "typeof(bad)"), []string{
		"TIMESTAMP 1000-01-01 00:00:00.123456 TIMESTAMP WITH TIME ZONE 1500-03-01 00:00:00.999999 VARCHAR",
		"TIMESTAMP 0001-01-01 00:00:00 TIMESTAMP WITH TIME ZONE 0001-01-01 00:00:00 VARCHAR",
		"TIMESTAMP NULL TIMESTAMP WITH TIME ZONE NULL VARCHAR",
	})
}

// The relabel comes before a conversion to a declared type: an override of
// date gets the date Oracle prints.
func TestAnOracleDateIsRelabelledBeforeItIsConvertedToADeclaredType(t *testing.T) {
	db := staged(t, `SELECT * FROM (VALUES
		(TIMESTAMP '1500-03-11 12:00:00', TIMESTAMP '0100-02-27 00:00:00'),
		(TIMESTAMP '0001-12-30 (BC) 00:00:00', NULL)) t(d, bad)`)
	d, bad := override(t, "d", "date"), override(t, "bad", "varchar(30)")
	d.OracleDate, bad.OracleDate = definition.OracleDay, definition.OracleDay
	same(t, found(t, db, definition.Definition{Columns: []definition.Column{d, bad}}, nil), []string{
		"bad oracle_date 1: 0100-02-29 00:00:00",
	})
	same(t, held(t, db, "typeof(d)", "d"), []string{"DATE 1500-03-01", "DATE 0001-01-01"})
}

// A column that holds no Oracle date is never relabelled: that is every
// column of a SQL Server extract.
func TestADateThatIsNotOraclesIsNeverRelabelled(t *testing.T) {
	db := staged(t, `SELECT * FROM (VALUES
		(TIMESTAMP '1000-01-06 00:00:00', DATE '0100-02-28'), (TIMESTAMP '0001-01-01 00:00:00', DATE '1582-10-04')) t(ts, d)`)
	def := definition.Definition{Columns: []definition.Column{column("ts", "datetime2(6)"), column("d", "date")}}
	same(t, found(t, db, def, nil), nil)
	same(t, held(t, db, "ts", "d"), []string{"1000-01-06 00:00:00 0100-02-28", "0001-01-01 00:00:00 1582-10-04"})
}

// Every day from Oracle's 0001-01-01 to its 1582-10-04, the sweep of the
// early-date spike. The labels are counted out here by the Julian
// calendar's own rule, a leap year every fourth year, from the two ends the
// spike measured: Oracle's 0001-01-01 arrives as 30 December 1 BC and its
// 1582-10-04 as 1582-10-14.
func TestEveryDayBefore1582IsRelabelledToItsJulianLabel(t *testing.T) {
	var labels, unlabelled []string
	var leapDays []string
	year, month, day := 1, 1, 1
	for year != 1582 || month != 10 || day != 5 {
		label := fmt.Sprintf("%04d-%02d-%02d", year, month, day)
		if month == 2 && day == 29 && year%100 == 0 && year%400 != 0 {
			leapDays = append(leapDays, fmt.Sprint(len(labels)))
			unlabelled = append(unlabelled, label+" 00:00:00")
		}
		labels = append(labels, label)
		length := []int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}[month-1]
		if month == 2 && year%4 == 0 {
			length = 29
		}
		if day++; day > length {
			day = 1
			if month++; month > 12 {
				month, year = 1, year+1
			}
		}
	}
	if len(leapDays) != 12 {
		t.Fatalf("%d days with no Gregorian label, want the twelve of ADR 0003", len(leapDays))
	}
	days := fmt.Sprintf(`SELECT i, TIMESTAMP '0001-12-30 (BC) 00:00:00' + to_days(CAST(i AS INTEGER)) AS d FROM range(%d) r(i)`, len(labels))
	def := definition.Definition{Columns: []definition.Column{column("i", "bigint"), oracleDate("d", "datetime2(0)", definition.OracleDay)}}

	// The twelve are all found, and nothing else is.
	db := staged(t, days)
	same(t, found(t, db, def, nil), []string{"d oracle_date 12: " + strings.Join(unlabelled[:5], "|") + "|more"})

	db = staged(t, days+` WHERE i NOT IN (`+strings.Join(leapDays, ", ")+`)`)
	same(t, found(t, db, def, nil), nil)
	rows, err := db.Query(`SELECT i, CAST(CAST(d AS DATE) AS VARCHAR), CAST(max(d) OVER () AS VARCHAR) FROM "stage" ORDER BY i`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	wrong, seen := 0, 0
	for rows.Next() {
		var i int
		var got, last string
		if err := rows.Scan(&i, &got, &last); err != nil {
			t.Fatal(err)
		}
		seen++
		if got != labels[i] {
			if wrong++; wrong <= 10 {
				t.Errorf("day %d is relabelled %s, and the Julian calendar calls it %s", i, got, labels[i])
			}
		}
		if last != "1582-10-04 00:00:00" {
			t.Fatalf("the last day is relabelled %s", last)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if want := len(labels) - 12; seen != want || wrong > 0 {
		t.Errorf("%d days read, want %d; %d relabelled wrongly", seen, want, wrong)
	}
}

// SQL Server's float and real hold no NaN and no infinity, and DuckDB's do.
func TestANumberThatIsNotFiniteIsAViolation(t *testing.T) {
	db := staged(t, `SELECT d::DOUBLE AS d, r::FLOAT AS r FROM (VALUES
		('1.5', '1.5'), ('NaN', '2'), ('Infinity', '-Infinity'), ('-Infinity', 'NaN'), ('4.9406564584124654e-324', '-0.0'), (NULL, NULL)) t(d, r)`)
	def := definition.Definition{Columns: []definition.Column{column("d", "float"), column("r", "real")}}
	same(t, found(t, db, def, nil), []string{
		"d range 3: -inf|inf|nan",
		"r range 2: -inf|nan",
	})
}
