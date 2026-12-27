package conversion_test

// The conversion as a table of cases: a value, a type, and the result or the
// reason (file sources spec #394, Testing Decisions; ADR 0026), for what
// arrives as the text of a CSV field with no key declared.

import (
	"fmt"
	"math/big"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/conversion"
)

func column(t testing.TB, typ string) *conversion.Column {
	t.Helper()
	c, err := conversion.NewColumn(conversion.Spec{Type: typ})
	if err != nil {
		t.Fatalf("NewColumn(%s): %v", typ, err)
	}
	return c
}

// at prints a row as SQL Server would.
func at(c *conversion.Column, row int) string {
	if c.IsNull(row) {
		return "NULL"
	}
	switch c.Holds() {
	case conversion.Integers:
		return strconv.FormatInt(c.Int(row), 10)
	case conversion.Decimals:
		_, scale := c.PrecisionScale()
		var u *big.Int
		if c.IsWide() {
			w := c.Wide(row)
			u = new(big.Int).Lsh(big.NewInt(w.Hi), 64)
			u.Add(u, new(big.Int).SetUint64(w.Lo))
		} else {
			u = big.NewInt(c.Int(row))
		}
		return new(big.Rat).SetFrac(u, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)).FloatString(scale)
	case conversion.Floats:
		return strconv.FormatFloat(c.Float(row), 'g', -1, 64)
	case conversion.Booleans:
		return fmt.Sprint(c.Bool(row))
	case conversion.Dates:
		return time.Unix(c.Int(row)*86400, 0).UTC().Format("2006-01-02")
	case conversion.Timestamps:
		return time.UnixMicro(c.Int(row)).UTC().Format("2006-01-02 15:04:05.999999")
	case conversion.Times:
		return time.UnixMicro(c.Int(row)).UTC().Format("15:04:05.999999")
	}
	return strconv.Quote(string(c.Text(row)))
}

// land gives what one field becomes: its value, NULL, or its reason.
func land(t testing.TB, typ, field string) string {
	t.Helper()
	c := column(t, typ)
	c.From("orders.csv")
	c.Field([]byte(field), conversion.Place{Record: 7})
	if c.Len() != 1 {
		t.Fatalf("%d rows after one field", c.Len())
	}
	count, first := c.Misfits()
	if count == 0 {
		return at(c, 0)
	}
	if !c.IsNull(0) || count != 1 || len(first) != 1 || first[0].Place.Record != 7 || first[0].File != "orders.csv" {
		t.Fatalf("a value that does not fit left %d misfits, %+v, and the row %s", count, first, at(c, 0))
	}
	return "fails: " + first[0].Reason
}

type check struct{ typ, in, want string }

func run(t *testing.T, checks []check) {
	t.Helper()
	for _, c := range checks {
		if got := land(t, c.typ, c.in); !strings.HasPrefix(got, c.want) || strings.HasPrefix(c.want, "fails") != strings.HasPrefix(got, "fails") {
			t.Errorf("%s %q\n got %s\nwant %s", c.typ, c.in, got, c.want)
		}
	}
}

// The reasons, each by how it starts.
const (
	notNumber = "fails: is not a number"
	notWhole  = "fails: is not a whole number"
	notDate   = "fails: is not ISO text"
	noDay     = "fails: names a day that never was"
	noTime    = "fails: names a time that never was"
	offset    = "fails: has a time zone offset"
	notYesNo  = "fails: is not a yes or a no"
	intRange  = "fails: is outside -2147483648 to 2147483647"
)

func TestATypeIsWrittenAsADatabasePipelineWritesIt(t *testing.T) {
	for in, want := range map[string]string{
		"decimal(18,2)": "decimal(18,2)", " Decimal ( 9 , 3 ) ": "decimal(9,3)", "numeric": "numeric(18,0)", "decimal(5)": "decimal(5,0)",
		"float": "float", "float(24)": "real", "float(53)": "float", "time": "time(7)", "time(0)": "time(0)", "datetime2(0)": "datetime2(0)",
		"NVARCHAR(MAX)": "nvarchar(max)", "varchar(10)": "varchar(10)", "bit": "bit", "smalldatetime": "smalldatetime",
	} {
		if got := column(t, in).Type(); got != want {
			t.Errorf("%q is %s, want %s", in, got, want)
		}
	}
}

func TestATypeOfNoFamilyIsRefused(t *testing.T) {
	for _, typ := range []string{"binary(4)", "varbinary(max)", "uniqueidentifier", "number", "datetime2", "datetimeoffset", "varchar"} {
		if _, err := conversion.NewColumn(conversion.Spec{Type: typ}); err == nil {
			t.Errorf("%s is taken", typ)
		}
	}
}

func TestANumberIsDigitsASignOnePointAndAnExponent(t *testing.T) {
	const d = "decimal(18,2)"
	run(t, []check{
		{d, "1200.5", "1200.50"}, {d, "-7", "-7.00"}, {d, "+7", "7.00"}, {d, "007.10", "7.10"},
		{"decimal(38,10)", "1.5E-7", "0.0000001500"}, {"float", "1.5E-7", "1.5e-07"}, {d, "1e3", "1000.00"}, {d, "1E+3", "1000.00"},
		{d, "0", "0.00"}, {d, "-0.00", "0.00"}, {d, ".5", notNumber}, {d, "5.", notNumber}, {d, "-.5", notNumber},
		{d, "1.2.3", notNumber}, {d, "1.2.3,5", notNumber}, {d, "--1", notNumber}, {d, "- 1", notNumber}, {d, "1 2", notNumber},
		{d, ".", notNumber}, {d, "+", notNumber}, {d, "1E", notNumber}, {d, "1E3.5", notNumber}, {d, "forty", notNumber},
		{d, "NaN", notNumber}, {"float", "Infinity", notNumber}, {d, "0x10", notNumber}, {d, "-", notNumber}, {d, "٣", notNumber},
		// Each of these needs a key, which is not yet built.
		{d, "1,200", notNumber}, {d, "(9.00)", notNumber}, {d, "£124.00", notNumber}, {d, "15%", notNumber}, {d, "5-", notNumber},
	})
}

func TestANarrowerScaleRoundsHalfAwayFromZeroAndAnIntegerTakesOnlyAWholeValue(t *testing.T) {
	const d = "decimal(18,2)"
	run(t, []check{
		{d, "1.005", "1.01"}, {d, "-1.005", "-1.01"}, {d, "1.0049999999999999999999999999999999999999999999", "1.00"},
		{"decimal(38,0)", "99999999999999999999999999999999999999.4", "99999999999999999999999999999999999999"},
		{"decimal(38,0)", "12345678901234567890123456789012345678.5", "12345678901234567890123456789012345679"},
		{"decimal(38,0)", "99999999999999999999999999999999999999.5", "fails: is outside the 38 digits before the point that decimal(38,0) holds"},
		{"decimal(38,2)", "-123456789012345678901234567890123456.785", "-123456789012345678901234567890123456.79"},
		{"money", "1.00005", "1.0001"}, {d, "1E-400", "0.00"}, {"float", "1E-400", "0"},
		{"int", "1.6", notWhole}, {"int", "1.0", "1"}, {"int", "1E3", "1000"}, {"int", "1500E-2", "15"}, {"int", "1E-30", notWhole}, {"int", "0E-30", "0"}, {"int", "0E99", "0"},
		{"bigint", "12.000000000000000000000000000000000000000000000000", "12"}, {"bigint", "12.000000000000000000000000000000000000000000000001", notWhole},
	})
}

func TestADateOrTimeIsISOText(t *testing.T) {
	run(t, []check{
		{"date", "2026-12-27", "2026-12-27"}, {"datetime2(0)", "2026-12-27 14:05:00", "2026-12-27 14:05:00"},
		{"datetime2(0)", "2026-12-27T14:05:00", "2026-12-27 14:05:00"}, {"datetime2(0)", "2026-12-27 14:05", "2026-12-27 14:05:00"},
		{"datetime2(0)", "2026-12-27", "2026-12-27 00:00:00"}, {"time(0)", "14:05", "14:05:00"}, {"time(3)", "14:05:06.125", "14:05:06.125"},
		{"date", "2028-02-29", "2028-02-29"}, {"date", "2026-02-29", noDay}, {"date", "2026-13-01", noDay}, {"date", "0000-01-01", noDay},
		{"date", "2026-1-2", notDate}, {"date", "20261227", notDate}, {"date", "03/04/2026", notDate}, {"date", "5 Nov 2026", notDate},
		{"time(0)", "9:05", notDate}, {"time(0)", "2:05 pm", notDate},
		{"datetime2(0)", "2026-12-27  14:05", notDate}, {"datetime2(0)", "2026-12-27 24:00", noTime}, {"datetime2(0)", "2026-12-27 14:60", noTime},
		{"datetime2(0)", "2026-12-27T", notDate},
	})
}

func TestAClosingZIsAllowedAndATimeZoneOffsetIsNot(t *testing.T) {
	run(t, []check{
		{"datetime2(0)", "2026-12-27T14:05:00Z", "2026-12-27 14:05:00"}, {"datetime2(3)", "2026-12-27 14:05:00.5Z", "2026-12-27 14:05:00.5"},
		{"time(0)", "14:05Z", "14:05:00"},
		{"datetime2(0)", "2026-12-27 14:05:00+01:00", offset}, {"datetime2(0)", "2026-12-27 14:05:00.5-05:00", offset},
		{"datetime2(0)", "2026-12-27T14:05:00ZZ", notDate},
	})
}

func TestADateDropsATimeAndATimeTakesNoDate(t *testing.T) {
	run(t, []check{
		{"date", "2026-12-27 14:05:00", "2026-12-27"}, {"date", "2026-12-27T23:59:59.999", "2026-12-27"},
		{"date", "14:05", "fails: has a time and no date"}, {"datetime2(0)", "14:05", "fails: has a time and no date"},
		{"time(0)", "2026-12-27", "fails: has a date, which a time column does not take"},
		{"time(0)", "2026-12-27 14:05:00", "fails: has a date, which a time column does not take"},
	})
}

func TestAFractionOfASecondIsReadToSevenDigitsAndCutToMicroseconds(t *testing.T) {
	run(t, []check{
		{"datetime2(6)", "2026-12-27 14:05:00.1234567", "2026-12-27 14:05:00.123456"}, {"time(7)", "14:05:00.9999999", "14:05:00.999999"},
		{"datetime2(6)", "2026-12-27 14:05:00.12345678", notDate},
		// The type's own precision rounds what is left.
		{"datetime2(3)", "1960-01-01 00:00:00.0005", "1960-01-01 00:00:00.001"}, {"datetime2(0)", "2026-12-31 23:59:59.5", "2027-01-01 00:00:00"},
		{"time(0)", "23:59:59.5", "23:59:59"},
	})
}

func TestYesOrNoIsTheFixedWordsWhateverTheCase(t *testing.T) {
	for _, y := range []string{"true", "TRUE", "Yes", "y", "Y", "1", " yes ", "\u00a0Yes\u00a0"} {
		run(t, []check{{"bit", y, "true"}})
	}
	for _, n := range []string{"false", "False", "NO", "n", "0"} {
		run(t, []check{{"bit", n, "false"}})
	}
	run(t, []check{{"bit", "on", notYesNo}, {"bit", "1.0", notYesNo}, {"bit", "2", notYesNo}, {"bit", "ja", notYesNo}})
}

// A quoted empty value is a field that is there and holds nothing.
func TestAnEmptyFieldOrOneOfSpacesIsEmptyTextInATextColumnAndNULLInAnyOther(t *testing.T) {
	for _, typ := range []string{"int", "decimal(9,2)", "decimal(38,2)", "float", "bit", "date", "datetime2(3)", "time(0)"} {
		run(t, []check{{typ, "", "NULL"}, {typ, "  ", "NULL"}, {typ, " \u00a0\t", "NULL"}})
	}
	run(t, []check{{"nvarchar(5)", "", `""`}, {"nvarchar(5)", "   ", `""`}, {"varchar(5)", "\u00a0", `""`}})
}

func TestTextLandsAsWrittenWithItsSpaces(t *testing.T) {
	run(t, []check{{"nvarchar(5)", "  a ", `"  a "`}, {"nvarchar(20)", "0010441", `"0010441"`}, {"nvarchar(20)", "NULL", `"NULL"`}, {"char(3)", "n/a", `"n/a"`}})
}

func TestANumberADateAndAYesOrNoIgnoreTheSpacesAroundThem(t *testing.T) {
	for _, s := range []string{" ", "\t", "\u00a0", "\u202f", "\n"} {
		run(t, []check{{"int", s + "5" + s, "5"}, {"date", s + "2026-12-27" + s, "2026-12-27"}, {"bit", s + "no" + s, "false"}, {"float", s + "1.5" + s, "1.5"}})
	}
}

func TestRangesAndLengths(t *testing.T) {
	const outMoney = "fails: is outside -922337203685477.5808 to 922337203685477.5807"
	const outSmall = "fails: is outside 1900-01-01 to 2079-06-06"
	const outOld = "fails: is outside 1753-01-01 to 9999-12-31"
	run(t, []check{
		{"tinyint", "255", "255"}, {"tinyint", "256", "fails: is outside 0 to 255"}, {"tinyint", "-1", "fails: is outside 0 to 255"}, {"tinyint", "-0", "0"},
		{"smallint", "-32768", "-32768"}, {"smallint", "32768", "fails: is outside -32768 to 32767"}, {"int", "2147483647", "2147483647"}, {"int", "2147483648", intRange}, {"int", "1E400", intRange},
		{"bigint", "-9223372036854775808", "-9223372036854775808"}, {"bigint", "9223372036854775808", "fails: is outside -9223372036854775808 to 9223372036854775807"},
		{"money", "922337203685477.5807", "922337203685477.5807"}, {"money", "-922337203685477.5808", "-922337203685477.5808"}, {"money", "922337203685477.58075", outMoney},
		{"smallmoney", "-214748.3648", "-214748.3648"}, {"smallmoney", "214748.36475", "fails: is outside -214748.3648 to 214748.3647"},
		{"decimal(4,2)", "99.994", "99.99"}, {"decimal(4,2)", "99.995", "fails: is outside the 2 digits before the point that decimal(4,2) holds"},
		{"float", "1.7976931348623157E308", "1.7976931348623157e+308"}, {"float", "1E309", "fails: is outside what float holds"}, {"real", "3.5E38", "fails: is outside what real holds"}, {"real", "0.1", "0.10000000149011612"},
		{"datetime", "1753-01-01", "1753-01-01 00:00:00"}, {"datetime", "1752-12-31 23:59:59.999", outOld}, {"datetime", "9999-12-31 23:59:59.998", "9999-12-31 23:59:59.996667"}, {"datetime", "9999-12-31 23:59:59.999", outOld},
		{"datetime", "2026-12-27 14:05:00.002", "2026-12-27 14:05:00.003333"}, {"datetime", "2026-12-27 14:05:00.005", "2026-12-27 14:05:00.006667"}, {"datetime", "2026-12-27 14:05:00.999", "2026-12-27 14:05:01"},
		{"smalldatetime", "2026-12-27 14:05:29.4", "2026-12-27 14:05:00"}, {"smalldatetime", "2026-12-27 14:05:29.5", "2026-12-27 14:06:00"}, {"smalldatetime", "1899-12-31", outSmall}, {"smalldatetime", "2079-06-06 23:59:29", "2079-06-06 23:59:00"}, {"smalldatetime", "2079-06-06 23:59:30", outSmall},
		{"datetime2(0)", "9999-12-31 23:59:59.5", "fails: is outside 0001-01-01 to 9999-12-31"},
		{"nvarchar(2)", "ab", `"ab"`}, {"nvarchar(2)", "éé", `"éé"`}, {"nvarchar(2)", "😀", `"😀"`}, {"nvarchar(2)", "😀a", "fails: is longer than 2 UTF-16 code units"},
		{"varchar(2)", "éé", `"éé"`}, {"varchar(2)", "abc", "fails: is longer than 2 characters"}, {"nvarchar(max)", strings.Repeat("a", 5000), strconv.Quote(strings.Repeat("a", 5000))},
	})
}

func TestEveryValueThatDoesNotFitIsCountedAndTheFirstFiveKept(t *testing.T) {
	c := column(t, "int")
	c.From("2026/orders.csv")
	for i := range 200 {
		if i%2 == 0 {
			c.Field([]byte(fmt.Sprintf("x%d", i)), conversion.Place{Record: int64(i + 1)})
		} else {
			c.Field([]byte(strconv.Itoa(i)), conversion.Place{Record: int64(i + 1)})
		}
	}
	count, first := c.Misfits()
	if count != 100 || len(first) != conversion.Kept || first[4].Place.Record != 9 || first[4].Value != "x8" || c.Len() != 200 {
		t.Fatalf("%d did not fit, %+v, %d rows", count, first, c.Len())
	}
	for i := range 200 {
		if c.IsNull(i) != (i%2 == 0) || i%2 == 1 && c.Int(i) != int64(i) {
			t.Fatalf("row %d is %s", i, at(c, i))
		}
	}
	want := `units: 100 values do not fit int. 2026/orders.csv, record 1: "x0" is not a number`
	if got := c.Report("units"); !strings.HasPrefix(got, want) || !strings.Contains(got, `; 2026/orders.csv, record 9: "x8" is not a number`) || !strings.HasSuffix(got, "; and 95 more.") {
		t.Errorf("the report is\n%s\nwant it to start\n%s\nto hold record 9 and to end with the 95 more", got, want)
	}

	// The next batch keeps what did not fit, and a later file is named.
	c.NextBatch()
	c.From("2026/late.csv")
	c.Field([]byte("7"), conversion.Place{Record: 1})
	c.Null()
	if count, _ := c.Misfits(); c.Len() != 2 || count != 100 || at(c, 0) != "7" || at(c, 1) != "NULL" {
		t.Fatalf("in the next batch: %d rows, %d misfits, %s and %s", c.Len(), count, at(c, 0), at(c, 1))
	}
	if got := column(t, "int").Report("units"); got != "" {
		t.Errorf("a column whose values all fit reports %q", got)
	}
}

func TestOneValueThatDoesNotFitIsNamedByItsFileItsRecordItsValueAndItsType(t *testing.T) {
	c := column(t, "decimal(18,2)")
	c.From("orders.csv")
	c.Field([]byte("1,204.50"), conversion.Place{Record: 42})
	want := `net: 1 value does not fit decimal(18,2). orders.csv, record 42: "1,204.50" is not a number written as digits, with a sign before them, one point and an exponent at most.`
	if got := c.Report("net"); got != want {
		t.Errorf("the report is\n%s\nwant\n%s", got, want)
	}
}

// Every number form against math/big, by a road that shares no code.
func TestNumbersAgainstBigRat(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	types := []string{"tinyint", "int", "bigint", "decimal(18,2)", "decimal(9,0)", "money", "smallmoney", "decimal(38,0)", "decimal(38,20)", "decimal(38,38)", "decimal(19,3)", "float", "real"}
	cols := map[string]*conversion.Column{}
	for _, typ := range types {
		cols[typ] = column(t, typ)
	}
	landed := 0
	for range 150_000 {
		var s strings.Builder
		if r.IntN(2) == 0 {
			s.WriteByte('-')
		}
		digits := func(n int) {
			for range n {
				s.WriteByte("00123455678999"[r.IntN(14)])
			}
		}
		digits(1 + r.IntN(1+r.IntN(40)))
		if r.IntN(3) > 0 {
			s.WriteByte('.')
			digits(1 + r.IntN(1+r.IntN(45)))
		}
		if r.IntN(4) == 0 {
			fmt.Fprintf(&s, "E%d", r.IntN(61)-30)
		}
		typ := types[r.IntN(len(types))]
		c := cols[typ]
		in := s.String()
		x, _ := new(big.Rat).SetString(in)
		want, ok := expected(typ, x)
		before, _ := c.Misfits()
		c.NextBatch()
		c.Field([]byte(in), conversion.Place{Record: 1})
		after, _ := c.Misfits()
		if fitted := after == before; ok != fitted || ok && at(c, 0) != want {
			t.Fatalf("%s %s: got %s, fitted %v; want %s, fits %v", typ, in, at(c, 0), fitted, want, ok)
		}
		if ok {
			landed++
		}
	}
	if landed < 30_000 {
		t.Errorf("only %d of 150000 landed: the cases do not test the values that fit", landed)
	}
}

func halfAway(x *big.Rat) *big.Int {
	num := new(big.Int).Abs(x.Num())
	num.Lsh(num, 1).Add(num, x.Denom())
	num.Quo(num, new(big.Int).Lsh(x.Denom(), 1))
	if x.Sign() < 0 {
		num.Neg(num)
	}
	return num
}

func ten(n int) *big.Rat {
	p := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(max(n, -n))), nil))
	if n < 0 {
		p.Inv(p)
	}
	return p
}

// bounds are the least and the greatest count of its smallest unit each
// type holds, and its scale, from SQL Server's documentation of the types.
var bounds = map[string]struct {
	least, most string
	scale       int
}{
	"tinyint": {"0", "255", 0}, "int": {"-2147483648", "2147483647", 0}, "bigint": {"-9223372036854775808", "9223372036854775807", 0},
	"decimal(18,2)": {"-" + strings.Repeat("9", 18), strings.Repeat("9", 18), 2}, "decimal(9,0)": {"-999999999", "999999999", 0},
	"money": {"-9223372036854775808", "9223372036854775807", 4}, "smallmoney": {"-2147483648", "2147483647", 4},
	"decimal(38,0)":  {"-" + strings.Repeat("9", 38), strings.Repeat("9", 38), 0},
	"decimal(38,20)": {"-" + strings.Repeat("9", 38), strings.Repeat("9", 38), 20},
	"decimal(38,38)": {"-" + strings.Repeat("9", 38), strings.Repeat("9", 38), 38},
	"decimal(19,3)":  {"-" + strings.Repeat("9", 19), strings.Repeat("9", 19), 3},
}

func expected(typ string, x *big.Rat) (string, bool) {
	switch typ {
	case "real":
		f, _ := x.Float32()
		if f > 3.4028234663852886e38 || f < -3.4028234663852886e38 {
			return "", false
		}
		return strconv.FormatFloat(float64(f), 'g', -1, 64), true
	case "float":
		f, _ := x.Float64()
		return strconv.FormatFloat(f, 'g', -1, 64), true
	}
	b := bounds[typ]
	if b.scale == 0 && !strings.HasPrefix(typ, "decimal") && !x.IsInt() {
		return "", false
	}
	u := halfAway(new(big.Rat).Mul(x, ten(b.scale)))
	least, _ := new(big.Int).SetString(b.least, 10)
	most, _ := new(big.Int).SetString(b.most, 10)
	if u.Cmp(most) > 0 || u.Cmp(least) < 0 {
		return "", false
	}
	if b.scale == 0 {
		return u.String(), true
	}
	return new(big.Rat).Mul(new(big.Rat).SetInt(u), ten(-b.scale)).FloatString(b.scale), true
}

// Every day there is, against package time.
func TestEveryDay(t *testing.T) {
	c := column(t, "date")
	d := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	for ; !d.After(last); d = d.AddDate(0, 0, 1) {
		c.NextBatch()
		c.Field([]byte(d.Format("2006-01-02")), conversion.Place{Record: 1})
		if want := d.Unix() / 86400; c.IsNull(0) || c.Int(0) != want {
			t.Fatalf("%s is %s, want day %d", d.Format("2006-01-02"), at(c, 0), want)
		}
	}
}

func FuzzNothingPanics(f *testing.F) {
	for _, s := range []string{"1,200.50", "(£5.00)", "2026-12-27T14:05:00.123Z", "5 Nov 2026 2:05 pm", "1E999999999", "15%", "76:30", ".", "-.E", "9999-12-31 23:59:59.9999999"} {
		f.Add(s)
	}
	var cols []*conversion.Column
	for _, typ := range []string{"tinyint", "bigint", "decimal(38,10)", "money", "real", "float", "bit", "date", "datetime", "smalldatetime", "datetime2(6)", "time(7)", "nvarchar(4)", "char(2)"} {
		cols = append(cols, column(f, typ))
	}
	f.Fuzz(func(_ *testing.T, s string) {
		for _, c := range cols {
			c.NextBatch()
			c.Field([]byte(s), conversion.Place{Record: 1})
			c.Report("x")
		}
	})
}
