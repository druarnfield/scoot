package conv

import (
	"errors"
	"fmt"
	"math/big"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"time"

	"scoot-prototype/workbookreader/cell"
)

func number(s string) cell.Value  { return cell.Value{Kind: cell.Number, Raw: []byte(s)} }
func text(s string) cell.Value    { return cell.Value{Kind: cell.Text, Raw: []byte(s)} }
func isoDate(s string) cell.Value { return cell.Value{Kind: cell.ISODate, Raw: []byte(s)} }
func formatted(s, format string) cell.Value {
	return cell.Value{Kind: cell.Number, Raw: []byte(s), Format: format}
}

var (
	yesCell = cell.Value{Kind: cell.Bool, Raw: []byte("1")}
	noCell  = cell.Value{Kind: cell.Bool, Raw: []byte("0")}
	naCell  = cell.Value{Kind: cell.Error, Raw: []byte("#N/A")}
	blank   = cell.Value{}
	noValue = cell.Value{Kind: cell.FormulaNoValue}
)

// shownFake stands for the package that renders a number.
func shownFake(raw []byte, format string) (string, error) {
	switch format {
	case "0000000":
		n, _ := strconv.Atoi(string(raw))
		return fmt.Sprintf("%07d", n), nil
	case "dd/mm/yyyy":
		if string(raw) == "0" {
			return "00/01/1900", nil
		}
		f, _ := strconv.ParseFloat(string(raw), 64)
		return time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(f)).Format("02/01/2006"), nil
	case "accounting":
		if string(raw) == "0" {
			return " -   ", nil
		}
		return " " + string(raw) + " ", nil
	case "broken":
		return "", errors.New("broken")
	}
	return string(raw), nil
}

var book = Book{Shown: shownFake}

func column(t testing.TB, s Spec, b Book) *Column {
	t.Helper()
	c, err := NewColumn(s, b)
	if err != nil {
		t.Fatalf("NewColumn(%+v): %v", s, err)
	}
	return c
}

// at prints a row as SQL Server would.
func at(c *Column, i int) string {
	if c.Null(i) {
		return "NULL"
	}
	units := func(u *big.Int) string {
		s := new(big.Int).Abs(u).String()
		for len(s) <= c.scale {
			s = "0" + s
		}
		if c.scale > 0 {
			s = s[:len(s)-c.scale] + "." + s[len(s)-c.scale:]
		}
		if u.Sign() < 0 {
			s = "-" + s
		}
		return s
	}
	switch {
	case c.store == Text:
		return strconv.Quote(string(c.TextAt(i)))
	case c.store == Float64:
		return strconv.FormatFloat(c.Floats[i], 'g', -1, 64)
	case c.store == Boolean:
		return fmt.Sprint(c.Bools[i])
	case c.store == Int128s:
		return units(wideInt(c.Wide[i]))
	case c.fam == famDate:
		return time.Unix(c.Ints[i]*86400, 0).UTC().Format("2006-01-02")
	case c.fam == famStamp:
		return time.UnixMicro(c.Ints[i]).UTC().Format("2006-01-02 15:04:05.999999")
	case c.fam == famTime:
		return time.UnixMicro(c.Ints[i]).UTC().Format("15:04:05.999999")
	}
	return units(big.NewInt(c.Ints[i]))
}

func wideInt(v Int128) *big.Int {
	x := new(big.Int).Lsh(big.NewInt(v.Hi), 64)
	return x.Add(x, new(big.Int).SetUint64(v.Lo))
}

// land gives what one value becomes: its value, NULL, or its reason and key.
func land(t testing.TB, s Spec, b Book, v cell.Value) string {
	t.Helper()
	c := column(t, s, b)
	c.Add(v, 7)
	if c.Len() != 1 {
		t.Fatalf("%d rows after one Add", c.Len())
	}
	if c.Failed == 0 {
		return at(c, 0)
	}
	if !c.Null(0) || c.Failures[0].Row != 7 {
		t.Fatalf("a failure left %+v", c)
	}
	out := "fails: " + c.Failures[0].Reason
	if k := c.Failures[0].Key; k != "" {
		out += "; " + k
	}
	return out
}

type check struct {
	spec Spec
	in   cell.Value
	want string
}

func run(t *testing.T, b Book, checks []check) {
	t.Helper()
	for _, c := range checks {
		if got := land(t, c.spec, b, c.in); got != c.want {
			t.Errorf("%s %s %q\n got %s\nwant %s", c.spec.Type, c.in.Kind, c.in.Raw, got, c.want)
		}
	}
}

func of(typ string) Spec { return Spec{Type: typ} }

const (
	notNumber = "fails: it is not a number"
	notWhole  = "fails: it is not a whole number"
	notDate   = "fails: it is not ISO text"
	notListed = "fails: it is not ISO text and fits none of the formats declared"
	noDay     = "fails: there is no such day"
	noTime    = "fails: there is no such time"
	twoWays   = "fails: it can be read as two different dates or times"
	offset    = "fails: it has a time zone offset"
	intRange  = "fails: it is outside -2147483648 to 2147483647"
)

func TestATypeIsWrittenAsADatabasePipelineWritesIt(t *testing.T) {
	for in, want := range map[string]string{
		"decimal(18,2)": "decimal(18,2)", " Decimal ( 9 , 3 ) ": "decimal(9,3)", "numeric": "numeric(18,0)", "decimal(5)": "decimal(5,0)",
		"float": "float", "float(24)": "real", "float(53)": "float", "time": "time(7)", "time(0)": "time(0)", "datetime2(0)": "datetime2(0)",
		"NVARCHAR(MAX)": "nvarchar(max)", "varchar(8000)": "varchar(8000)", "nchar(4000)": "nchar(4000)",
	} {
		if c := column(t, of(in), book); c.Type() != want {
			t.Errorf("%q is %q, want %q", in, c.Type(), want)
		}
	}
	for _, in := range []string{"number", "text", "yes_no", "hours", "", "int(4)", "decimal(39,2)", "decimal(4,5)", "decimal(max)", "float(54)",
		"datetime2", "datetime2(7)", "datetime2(8)", "time(8)", "datetimeoffset", "datetimeoffset(3)", "varchar", "varchar(0)", "varchar(8001)",
		"nvarchar(4001)", "char(max)", "varchar(max,2)", "uniqueidentifier", "varbinary(10)", "decimal(99999999999999999999)", "xml"} {
		if _, err := NewColumn(of(in), book); err == nil {
			t.Errorf("type %q is taken", in)
		}
	}
}

func TestADeclarationThatCannotHoldIsRefused(t *testing.T) {
	for name, s := range map[string]Spec{
		"percent on text":             {Type: "nvarchar(9)", Percent: true},
		"duration on a date":          {Type: "date", Duration: "hours"},
		"duration on bit":             {Type: "bit", Duration: "hours"},
		"an unknown unit":             {Type: "int", Duration: "weeks"},
		"duration and percent":        {Type: "float", Duration: "hours", Percent: true},
		"yes on an int":               {Type: "int", Yes: []string{"J"}, No: []string{"N"}},
		"yes with no no":              {Type: "bit", Yes: []string{"J"}},
		"a word in both":              {Type: "bit", Yes: []string{"J", "x"}, No: []string{"X"}},
		"an empty null word":          {Type: "int", NullWords: []string{" "}},
		"one mark for both":           {Type: "int", ThousandsMark: "."},
		"a mark of two characters":    {Type: "int", ThousandsMark: ",,"},
		"a digit as a mark":           {Type: "int", DecimalMark: "5"},
		"an unknown negative":         {Type: "int", Negative: []string{"red"}},
		"a percent sign as a symbol":  {Type: "int", Symbols: []string{"%"}},
		"an empty symbol":             {Type: "int", Symbols: []string{""}},
		"the decimal mark a symbol":   {Type: "int", Symbols: []string{"."}},
		"a format of Excel's":         {Type: "date", Formats: []string{"dd/mm/yyyy"}},
		"a strptime format":           {Type: "date", Formats: []string{"%d/%m/%Y"}},
		"a format with an offset":     {Type: "datetime2(0)", Formats: []string{"yyyy-MM-dd HH:mm zzz"}},
		"a quoted Z after a time":     {Type: "datetime2(0)", Formats: []string{"yyyy-MM-ddTHH:mm:ss'Z'"}},
		"a format with no year":       {Type: "date", Formats: []string{"d MMM"}},
		"a format with no day":        {Type: "date", Formats: []string{"MMM yyyy"}},
		"a 12-hour hour with no tt":   {Type: "time(0)", Formats: []string{"hh:mm"}},
		"tt with a 24-hour hour":      {Type: "time(0)", Formats: []string{"HH:mm tt"}},
		"one letter then digits":      {Type: "date", Formats: []string{"dMyyyy"}},
		"H then mm":                   {Type: "time(0)", Formats: []string{"Hmm"}},
		"a weekday":                   {Type: "date", Formats: []string{"ddd d MMM yyyy"}},
		"five y":                      {Type: "date", Formats: []string{"d/M/yyyyy"}},
		"a letter twice":              {Type: "date", Formats: []string{"d/M/yyyy d"}},
		"a quote left open":           {Type: "date", Formats: []string{"d/M/yyyy 'at"}},
		"no letters":                  {Type: "date", Formats: []string{"--"}},
		"an empty format":             {Type: "date", Formats: []string{""}},
		"a letter that is no letter":  {Type: "date", Formats: []string{"d/M/yyyy at"}},
		"minutes with no hour":        {Type: "time(0)", Formats: []string{"mm:ss"}},
		"a word of yes that is blank": {Type: "bit", Yes: []string{""}, No: []string{"n"}},
	} {
		if _, err := NewColumn(s, book); err == nil {
			t.Errorf("%s is taken", name)
		}
	}
	// The block's keys reach every column, so another family's are passed over.
	column(t, Spec{Type: "nvarchar(9)", DecimalMark: ",", ThousandsMark: ".", Symbols: []string{"£"}, Negative: []string{"brackets"}, Formats: []string{"d/M/yyyy"}}, book)
}

func TestANumberIsDigitsASignOnePointAndAnExponent(t *testing.T) {
	d := of("decimal(18,2)")
	run(t, book, []check{
		{d, text("1200.5"), "1200.50"}, {d, text("-7"), "-7.00"}, {d, text("+7"), "7.00"}, {d, text("007.10"), "7.10"},
		{of("decimal(38,10)"), text("1.5E-7"), "0.0000001500"}, {of("float"), text("1.5E-7"), "1.5e-07"}, {d, text("1e3"), "1000.00"}, {d, text("1E+3"), "1000.00"},
		{d, text("0"), "0.00"}, {d, text("-0.00"), "0.00"},
		{d, text("1.2.3"), notNumber}, {d, text("1.2.3,5"), notNumber}, {d, text("--1"), notNumber}, {d, text("- 1"), notNumber}, {d, text("1 2"), notNumber},
		{d, text(".5"), notNumber}, {d, text("5."), notNumber}, {d, text("1E"), notNumber + `; symbols: ["E"]`}, {d, text("1E3.5"), notNumber}, {d, text("forty"), notNumber},
		{d, text("NaN"), notNumber + `; null_words: ["NaN"]`}, {of("float"), text("Infinity"), notNumber}, {d, text("0x10"), notNumber}, {d, text("-"), notNumber + `; null_words: ["-"]`},
		{d, text("٣"), notNumber},
	})
}

func TestAnythingElseNeedsAKeyAndTheMessageNamesIt(t *testing.T) {
	d := of("decimal(18,2)")
	marks := Spec{Type: "decimal(18,2)", ThousandsMark: ","}
	comma := Spec{Type: "decimal(18,2)", DecimalMark: ","}
	europe := Spec{Type: "decimal(18,2)", DecimalMark: ",", ThousandsMark: "."}
	const badGroups = "fails: its thousands marks are not in groups of three"
	run(t, book, []check{
		{d, text("1,200"), notNumber + `; thousands_mark: "," or decimal_mark: ","`},
		{of("int"), text("1,200"), notNumber + `; thousands_mark: ","`},
		{d, text("1,200.50"), notNumber + `; thousands_mark: ","`},
		{d, text("1.200,50"), notNumber + `; thousands_mark: "." and decimal_mark: ","`},
		{d, text("1 200"), notNumber + `; thousands_mark: " "`},
		{d, text("1,2"), notNumber + `; decimal_mark: ","`},
		{marks, text("1,200"), "1200.00"}, {marks, text("1,234,567.89"), "1234567.89"}, {marks, text("1200"), "1200.00"}, {marks, text("-1,200"), "-1200.00"},
		{marks, text("12,00"), badGroups}, {marks, text("1,2000"), badGroups}, {marks, text("1200,000"), badGroups}, {marks, text("1,200,00"), badGroups},
		{marks, text("0,123"), badGroups}, {marks, text(",200"), notNumber}, {marks, text("1,"), badGroups}, {marks, text("1.200,300"), notNumber + `; thousands_mark: "." and decimal_mark: ","`},
		{comma, text("1,5"), "1.50"}, {comma, text("1.5"), notNumber + `; decimal_mark: "."`}, {comma, number("1.5"), "1.50"},
		{europe, text("1.200,50"), "1200.50"}, {europe, text("1.200"), "1200.00"}, {europe, text("1,200.50"), notNumber + `; thousands_mark: "," and decimal_mark: "."`},
		{Spec{Type: "int", ThousandsMark: "\u00a0"}, text("1\u00a0200"), "1200"}, {Spec{Type: "int", ThousandsMark: " "}, text("1\u00a0200"), notNumber + "; thousands_mark: \"\\u00a0\""},

		{d, text("(9.00)"), "fails: it is in brackets; negative: [brackets]"},
		{d, text("310.00-"), "fails: its minus sign is at the end; negative: [trailing_minus]"},
		{Spec{Type: "money", Negative: []string{"brackets"}}, text("(9.00)"), "-9.0000"},
		{Spec{Type: "money", Negative: []string{"trailing_minus"}}, text("310.00-"), "-310.0000"},
		{Spec{Type: "money", Negative: []string{"brackets"}}, text("310.00-"), "fails: its minus sign is at the end; negative: [trailing_minus]"},
		{Spec{Type: "money", Negative: []string{"brackets", "trailing_minus"}}, text("(-9.00)"), "fails: it is marked negative twice"},
		{Spec{Type: "money", Negative: []string{"brackets", "trailing_minus"}}, text("-9.00-"), "fails: it is marked negative twice"},
		{Spec{Type: "money", Negative: []string{"brackets", "trailing_minus"}}, text("(9.00)-"), notNumber},
		{Spec{Type: "money", Negative: []string{"brackets"}}, text("(9.00"), notNumber},
		{Spec{Type: "money", Negative: []string{"brackets"}}, text("()"), notNumber},

		{d, text("£124.00"), notNumber + `; symbols: ["£"]`},
		{d, text("£2,015.00"), notNumber + `; symbols: ["£"] and thousands_mark: ","`},
		{d, text("(3,250.00)"), `fails: it is in brackets; negative: [brackets] and thousands_mark: ","`},
		{d, text("12 kg"), notNumber + `; symbols: ["kg"]`},
		{Spec{Type: "money", Symbols: []string{"£"}}, text("£124.00"), "124.0000"},
		{Spec{Type: "money", Symbols: []string{"£"}}, text("$124.00"), notNumber + `; symbols: ["$"]`},
		{Spec{Type: "money", Symbols: []string{"£"}}, text("££124.00"), "fails: the symbol £ is not at either end of it; symbols: [\"££\"]"},
		{Spec{Type: "money", Symbols: []string{"$", "US$"}}, text("US$5"), "5.0000"},
		{Spec{Type: "money", Symbols: []string{"EUR", "€"}}, text("€ 5 EUR"), "5.0000"},
		{Spec{Type: "money", Symbols: []string{"£"}}, text("£-5.00"), "-5.0000"},
		{Spec{Type: "money", Symbols: []string{"£"}}, text("-£5.00"), "fails: the symbol £ is not at either end of it"},
		{Spec{Type: "money", Symbols: []string{"£"}, Negative: []string{"brackets"}}, text("(£5.00)"), "fails: the symbol £ is not at either end of it"},
		{Spec{Type: "money", Symbols: []string{"£"}}, text("£"), notNumber},
	})
}

func TestPercentTakes15PercentAsExcelStoresItAndStillTheFraction(t *testing.T) {
	p := Spec{Type: "decimal(9,4)", Percent: true}
	run(t, book, []check{
		{p, text("15%"), "0.1500"}, {p, text("0.15"), "0.1500"}, {p, text("-2.5%"), "-0.0250"}, {p, number("0.15"), "0.1500"}, {p, text("15 %"), notNumber},
		{of("decimal(9,4)"), text("15%"), "fails: it has a percent sign; percent: true"},
		{Spec{Type: "decimal(9,4)", Percent: true, Negative: []string{"brackets"}}, text("(15%)"), "-0.1500"},
		{Spec{Type: "decimal(9,4)", Percent: true, ThousandsMark: ","}, text("1,500%"), "15.0000"},
	})
}

func TestADateOrTimeIsISOText(t *testing.T) {
	run(t, book, []check{
		{of("date"), text("2026-12-27"), "2026-12-27"}, {of("datetime2(0)"), text("2026-12-27 14:05:00"), "2026-12-27 14:05:00"},
		{of("datetime2(0)"), text("2026-12-27T14:05:00"), "2026-12-27 14:05:00"}, {of("datetime2(0)"), text("2026-12-27 14:05"), "2026-12-27 14:05:00"},
		{of("datetime2(0)"), text("2026-12-27"), "2026-12-27 00:00:00"}, {of("time(0)"), text("14:05"), "14:05:00"}, {of("time(3)"), text("14:05:06.125"), "14:05:06.125"},
		{of("datetime2(6)"), text("2026-12-27 14:05:00.1234567"), "2026-12-27 14:05:00.123457"},
		{of("date"), text("2028-02-29"), "2028-02-29"}, {of("date"), text("2026-02-29"), noDay}, {of("date"), text("2026-13-01"), noDay}, {of("date"), text("0000-01-01"), noDay},
		{of("date"), text("2026-1-2"), notDate + `; formats: ["yyyy-M-d"]`}, {of("date"), text("20261227"), notDate + `; formats: ["yyyyMMdd"]`},
		{of("datetime2(0)"), text("2026-12-27  14:05"), notDate}, {of("datetime2(0)"), text("2026-12-27 24:00"), noTime}, {of("datetime2(0)"), text("2026-12-27 14:60"), noTime},
		{of("datetime2(0)"), text("2026-12-27 "), "2026-12-27 00:00:00"}, {of("datetime2(0)"), text("2026-12-27T"), notDate},
		{of("date"), text("14:05"), "fails: it has a time and no date"}, {of("time(0)"), text("2026-12-27"), "fails: it has a date, which a time column does not take"},
		{of("time(0)"), text("2026-12-27 14:05:00"), "fails: it has a date, which a time column does not take"},
		{of("date"), text("03/04/2026"), notDate + `; formats: ["d/M/yyyy"] or formats: ["M/d/yyyy"]`}, {of("date"), text("31/11/2026"), notDate},
		{of("date"), text("5 Nov 2026"), notDate + `; formats: ["d MMM yyyy"]`}, {of("time(0)"), text("9:05"), notDate + `; formats: ["H:mm"]`},
		{of("time(0)"), text("2:05 pm"), notDate + `; formats: ["h:mm tt"]`}, {of("datetime2(0)"), text("27/12/2026 9:05"), notDate + `; formats: ["d/M/yyyy H:mm"]`},
		{of("datetime2(0)"), text("2026-12-27T14:05:00Z"), offset}, {of("datetime2(0)"), text("2026-12-27 14:05:00+01:00"), offset}, {of("datetime2(0)"), text("2026-12-27 14:05:00.5-05:00"), offset},
	})
}

func TestAFormatIsInTheLettersOfFORMAT(t *testing.T) {
	in := func(typ string, f ...string) Spec { return Spec{Type: typ, Formats: f} }
	run(t, book, []check{
		{in("datetime2(0)", "d/M/yyyy HH:mm:ss"), text("3/11/2026 09:15:00"), "2026-11-03 09:15:00"},
		{in("datetime2(0)", "d/M/yyyy HH:mm:ss"), text("03/11/2026 9:15:00"), notListed + `; formats: ["d/M/yyyy H:mm:ss"] or formats: ["M/d/yyyy H:mm:ss"]`},
		{in("date", "d/M/yyyy"), text("03/11/2026"), "2026-11-03"}, {in("date", "d/M/yyyy"), text("003/11/2026"), notListed},
		{in("date", "dd/MM/yyyy"), text("3/11/2026"), notListed + `; formats: ["d/M/yyyy"] or formats: ["M/d/yyyy"]`}, {in("date", "dd/MM/yyyy"), text("03/11/2026"), "2026-11-03"},
		{in("date", "d/M/yyyy"), text("03/11/26"), notListed + `; formats: ["d/M/yy"] or formats: ["M/d/yy"]`},
		{in("date", "d/M/yyyy"), text("31/11/2026"), noDay}, {in("date", "d/M/yyyy"), text("3-11-2026"), notListed + `; formats: ["d-M-yyyy"] or formats: ["M-d-yyyy"]`},
		// The three dates that DuckDB's conversion got wrong, or that are near it.
		{in("date", "d/M/yy"), text("03/01/26"), "2026-01-03"}, {in("date", "d/M/yy"), text("03/01/49"), "2049-01-03"}, {in("date", "d/M/yy"), text("03/01/50"), "1950-01-03"},
		{in("date", "d/M/yy"), text("03/01/00"), "2000-01-03"}, {in("date", "d/M/yy"), text("03/01/99"), "1999-01-03"},
		{in("date", "d MMM yyyy"), text("5 Nov 2026"), "2026-11-05"}, {in("date", "d MMM yyyy"), text("5 NOV 2026"), "2026-11-05"}, {in("date", "d MMM yyyy"), text("5 November 2026"), notListed + `; formats: ["d MMMM yyyy"]`},
		{in("date", "d MMMM yyyy"), text("5 november 2026"), "2026-11-05"}, {in("date", "d MMM yyyy"), text("5 Mai 2026"), notListed}, {in("date", "d MMM yyyy"), text("5 Sept 2026"), notListed},
		{in("time(0)", "h:mm tt"), text("2:05 PM"), "14:05:00"}, {in("time(0)", "h:mm tt"), text("12:05 am"), "00:05:00"}, {in("time(0)", "h:mm tt"), text("12:05 pm"), "12:05:00"},
		{in("time(0)", "h:mm tt"), text("13:05 pm"), noTime}, {in("time(0)", "h:mm tt"), text("0:05 am"), noTime},
		{in("time(3)", "HH:mm:ss.fff"), text("14:05:06.125"), "14:05:06.125"}, {in("time(0)", "HH:mm"), text("24:05"), noTime},
		{in("datetime2(0)", "yyyy-MM-ddTHH:mm"), text("2026-11-03T09:15"), "2026-11-03 09:15:00"}, {in("datetime2(0)", `d/M/yyyy 'at' HH\hmm`), text("3/11/2026 at 09h15"), "2026-11-03 09:15:00"},
		{in("date", "d/M/yyyy"), text("2026-11-03"), "2026-11-03"}, // ISO text needs no key
		{in("date", "d/M/yyyy"), text("n/a"), notListed + `; null_words: ["n/a"]`},
		// A block's formats reach every column: one with no date is no reading of a date.
		{in("date", "HH:mm", "d/M/yyyy"), text("3/11/2026"), "2026-11-03"}, {in("date", "HH:mm"), text("09:15"), "fails: it has a time and no date"},
		{in("time(0)", "d/M/yyyy", "H:mm"), text("9:15"), "09:15:00"},
	})
}

func TestTwoFormatsThatDisagreeFail(t *testing.T) {
	both := Spec{Type: "date", Formats: []string{"d/M/yyyy", "M/d/yyyy"}}
	turned := Spec{Type: "date", Formats: []string{"M/d/yyyy", "d/M/yyyy"}}
	run(t, book, []check{
		{both, text("03/04/2026"), twoWays}, {turned, text("03/04/2026"), twoWays},
		{both, text("04/04/2026"), "2026-04-04"}, {both, text("27/12/2026"), "2026-12-27"}, {both, text("12/27/2026"), "2026-12-27"},
		{Spec{Type: "date", Formats: []string{"d/M/yyyy", "dd/MM/yyyy"}}, text("03/04/2026"), "2026-04-03"},
		{Spec{Type: "date", Formats: []string{"yyyy-dd-MM"}}, text("2026-03-04"), twoWays}, {Spec{Type: "date", Formats: []string{"yyyy-dd-MM"}}, text("2026-13-04"), "2026-04-13"},
	})
}

func TestYesOrNo(t *testing.T) {
	b := of("bit")
	own := Spec{Type: "bit", Yes: []string{"Ja", "x"}, No: []string{"Nein"}}
	coded := Spec{Type: "bit", Yes: []string{"2"}, No: []string{"1"}}
	const reversed = "fails: it is stored as a number that the lists of yes and no words give the other meaning"
	const notOne = "fails: it is stored as a number other than 1 or 0"
	for _, y := range []string{"true", "TRUE", "Yes", "y", "Y", "1", " yes ", "\u00a0Yes\u00a0"} {
		run(t, book, []check{{b, text(y), "true"}})
	}
	for _, n := range []string{"false", "False", "NO", "n", "0"} {
		run(t, book, []check{{b, text(n), "false"}})
	}
	run(t, book, []check{
		{b, text("on"), `fails: it is not a yes or a no; yes: or no:, with "on" in the list`}, {b, text("1.0"), `fails: it is not a yes or a no; yes: or no:, with "1.0" in the list`},
		{own, text("JA"), "true"}, {own, text("X"), "true"}, {own, text("nein"), "false"}, {own, text("yes"), `fails: it is not a yes or a no; yes: or no:, with "yes" in the list`},
		{b, yesCell, "true"}, {b, noCell, "false"}, {own, yesCell, "true"},
		{b, number("1"), "true"}, {b, number("0"), "false"}, {b, number("1.0"), "true"}, {b, number("1E0"), "true"}, {b, number("0.99999999999999999"), "true"},
		{b, number("2"), notOne}, {b, number("-1"), notOne}, {b, number("0.5"), notOne}, {b, number("10"), notOne}, {b, number("0.1"), notOne}, {b, number("1E1"), notOne}, {own, number("1"), "true"},
		{coded, text("2"), "true"}, {coded, text("1"), "false"}, {coded, number("1"), reversed}, {coded, number("2"), notOne},
	})
}

func TestADurationIsANumberInTheUnitDeclared(t *testing.T) {
	d := func(typ, unit string) Spec { return Spec{Type: typ, Duration: unit} }
	const notDuration = "fails: it is not h:mm or h:mm:ss"
	run(t, book, []check{
		{d("decimal(9,2)", "hours"), text("76:30"), "76.50"}, {d("decimal(9,2)", "hours"), number("3.1875"), "76.50"}, {d("decimal(9,2)", "hours"), text("36:30:18"), "36.51"},
		{d("int", "minutes"), text("76:30"), "4590"}, {d("int", "hours"), text("76:30"), notWhole}, {d("int", "seconds"), text("0:00:07"), "7"},
		{d("float", "days"), text("36:00"), "1.5"}, {d("real", "hours"), text("0:20"), "0.3333333432674408"}, {d("float", "days"), number("1.5"), "1.5"},
		{d("int", "hours"), number("0.33333333333333331"), "8"}, {d("decimal(38,20)", "hours"), text("0:20"), "0.33333333333333333333"}, {d("decimal(38,30)", "hours"), text("0:40"), "0.666666666666666666666666666667"},
		{d("money", "hours"), number("-6.25E-2"), "-1.5000"}, {d("tinyint", "hours"), text("300:00"), "fails: it is outside 0 to 255"},
		{d("decimal(9,2)", "hours"), number("7.5"), "180.00"}, // whatever its number format
		{d("decimal(9,2)", "hours"), text("7.5"), notDuration}, {d("decimal(9,2)", "hours"), text("7:5"), notDuration}, {d("decimal(9,2)", "hours"), text("7:60"), notDuration},
		{d("decimal(9,2)", "hours"), text("-1:30"), notDuration}, {d("decimal(9,2)", "hours"), text(":30"), notDuration}, {d("decimal(9,2)", "hours"), text("1:30:00.5"), notDuration},
		{d("decimal(9,2)", "hours"), text("1:30 PM"), notDuration}, {d("decimal(9,2)", "hours"), yesCell, "fails: it is a boolean cell"},
		{of("decimal(9,2)"), text("76:30"), notNumber + "; duration: hours or duration: minutes or duration: seconds or duration: days"},
		{of("int"), text("76:30"), notNumber + "; duration: minutes or duration: seconds"},
	})
}

func TestANarrowerScaleRoundsHalfAwayFromZeroAndAnIntegerTakesOnlyAWholeValue(t *testing.T) {
	d := of("decimal(18,2)")
	run(t, book, []check{
		{d, text("1.005"), "1.01"}, {d, text("-1.005"), "-1.01"}, {d, text("1.0049999999999999999999999999999999999999999999"), "1.00"}, {d, number("0.995"), "1.00"},
		{of("decimal(38,0)"), text("99999999999999999999999999999999999999.4"), "99999999999999999999999999999999999999"},
		{of("decimal(38,0)"), text("12345678901234567890123456789012345678.5"), "12345678901234567890123456789012345679"},
		{of("decimal(38,0)"), text("99999999999999999999999999999999999999.5"), "fails: it is outside the 38 digits before the point that decimal(38,0) holds"},
		{of("decimal(38,2)"), text("-123456789012345678901234567890123456.785"), "-123456789012345678901234567890123456.79"},
		{of("money"), text("1.00005"), "1.0001"}, {d, text("1E-400"), "0.00"}, {of("float"), text("1E-400"), "0"},
		{of("int"), text("1.6"), notWhole}, {of("int"), number("1.6"), notWhole}, {of("int"), text("1.0"), "1"}, {of("int"), text("1E3"), "1000"}, {of("int"), number("1E3"), "1000"},
		{of("int"), number("1.0"), "1"}, {of("int"), text("1500E-2"), "15"}, {of("int"), text("1E-30"), notWhole}, {of("int"), text("0E-30"), "0"}, {of("int"), text("0E99"), "0"},
		{of("bigint"), text("12.000000000000000000000000000000000000000000000000"), "12"}, {of("bigint"), text("12.000000000000000000000000000000000000000000000001"), notWhole},
	})
}

func TestAStoredNumberIsFirstRoundedTo15Digits(t *testing.T) {
	run(t, book, []check{
		{of("int"), number("3.0000000000000004"), "3"}, {of("float"), number("106.82999999999998"), "106.83"}, {of("decimal(38,20)"), number("0.1000000000000000055"), "0.10000000000000000000"},
		{of("float"), number("0.30000000000000004"), "0.3"}, {of("float"), number("99999999999999.999"), "1e+14"}, {of("bigint"), number("9312350001234"), "9312350001234"},
		{of("bigint"), number("123456789012345678"), "123456789012346000"}, {of("bigint"), text("123456789012345678"), "123456789012345678"},
		{of("float"), text("0.30000000000000004"), "0.30000000000000004"}, {of("int"), text("3.0000000000000004"), notWhole},
		{of("decimal(18,2)"), number("4.5E-2"), "0.05"}, {of("decimal(18,2)"), number(".5"), "0.50"}, {of("float"), number("-0"), "0"}, {of("int"), number("x"), notNumber}, {of("int"), number(""), notNumber},
	})
}

func TestAStoredNumberInADateColumnIsASerialAndIsTriedAsItsDigits(t *testing.T) {
	const past = "fails: it is stored as a number past 9999-12-31"
	ymd := Spec{Type: "date", Formats: []string{"yyyyMMdd"}}
	run(t, book, []check{
		{of("date"), formatted("46383", "dd/mm/yyyy"), "2026-12-27"}, {of("date"), formatted("46383", "General"), "2026-12-27"},
		{ymd, number("20261227"), "2026-12-27"}, {ymd, number("46383"), "2026-12-27"}, {of("date"), number("20261227"), past + `; formats: ["yyyyMMdd"]`},
		{Spec{Type: "date", Formats: []string{"yyMMdd"}}, number("261227"), twoWays}, {Spec{Type: "smalldatetime", Formats: []string{"yyMMdd"}}, number("261227"), twoWays},
		{Spec{Type: "date", Formats: []string{"d/M/yyyy", "yyyyMMdd"}}, number("20261232"), past},
		// A nought lost from the front: only the serial fits, and it lands.
		{Spec{Type: "date", Formats: []string{"ddMMyyyy"}}, number("1122026"), "4971-12-31"},
		{Spec{Type: "time(0)", Formats: []string{"HHmm"}}, number("1405"), "14:05:00"}, {Spec{Type: "date", Formats: []string{"d.M.yyyy"}}, number("1.5"), "1900-01-01"},
	})
}

func TestADateDropsATimeAndATimeTakesOnlyPartOfADay(t *testing.T) {
	const long = "fails: it is stored as a number of 1 or more, which is a day or longer"
	run(t, book, []check{
		{of("date"), number("46383.99"), "2026-12-27"}, {of("date"), text("2026-12-27 23:59:59.9999999"), "2026-12-27"}, {of("date"), number("46383.999999999"), "2026-12-28"},
		{of("time(0)"), number("0"), "00:00:00"}, {of("time(0)"), number("0.5"), "12:00:00"}, {of("time(3)"), number("0.58680555555555558"), "14:05:00"},
		{of("time(0)"), number("1.1574074074074073E-5"), "00:00:01"}, {of("time(3)"), number("1.1574074074074074E-8"), "00:00:00.001"}, {of("time(3)"), number("1E-30"), "00:00:00"}, {of("time(3)"), number("1E-300"), "00:00:00"},
		{of("time(0)"), number("1"), long}, {of("time(0)"), number("46383.5"), long}, {of("time(0)"), number("3.1875"), long},
		{of("time(0)"), number("-0.5"), "fails: it is stored as a negative number, which is not a date or a time"},
		{of("time(3)"), number("0.9999999999"), "23:59:59.999"}, {of("time(0)"), text("23:59:59.7"), "23:59:59"}, {of("time"), text("14:05:00.1234567"), "14:05:00.123457"},
	})
}

func TestTheDateSystemIsHonoured(t *testing.T) {
	const zero = "fails: it is stored as day 0, which is not a date"
	const past = "fails: it is stored as a number past 9999-12-31"
	b1904 := Book{Date1904: true, Shown: shownFake}
	run(t, book, []check{
		{of("date"), number("1"), "1900-01-01"}, {of("date"), number("59"), "1900-02-28"}, {of("date"), number("61"), "1900-03-01"},
		{of("date"), number("60"), "fails: it is stored as day 60, which Excel has as 29 February 1900, a day that never was"},
		{of("datetime2(3)"), number("59.9999999999"), "fails: it is stored as day 60, which Excel has as 29 February 1900, a day that never was"},
		{of("date"), number("2958465"), "9999-12-31"}, {of("date"), number("2958466"), past}, {of("date"), number("1E300"), past},
		{of("date"), formatted("0", "dd/mm/yyyy"), zero + `; null_words: ["00/01/1900"]`}, {of("datetime2(0)"), number("0.5"), zero + `; null_words: ["0.5"]`},
		{of("date"), number("-1"), "fails: it is stored as a negative number, which is not a date or a time"},
		{of("datetime2(3)"), number("46383.586805555555"), "2026-12-27 14:05:00"}, {of("datetime2(6)"), number("46329.385416666664"), "2026-11-03 09:15:00"},
	})
	run(t, b1904, []check{
		{of("date"), number("44921"), "2026-12-27"}, {of("date"), number("1"), "1904-01-02"}, {of("date"), number("60"), "1904-03-01"}, {of("date"), number("0"), zero + `; null_words: ["0"]`},
		{of("date"), number("2957003"), "9999-12-31"}, {of("date"), number("2957004"), past},
	})
}

func TestANullWordIsMatchedFirstAsShown(t *testing.T) {
	n := func(typ string, w ...string) Spec { return Spec{Type: typ, NullWords: w} }
	run(t, book, []check{
		{n("int", "n/a", "-"), text(" N/A "), "NULL"}, {n("nvarchar(3)", "n/a"), text("N/A"), "NULL"}, {n("nvarchar(3)", "n/a"), text("n/a x"), "fails: it is longer than 3 UTF-16 code units"},
		{n("bit", "tbc"), text("TBC"), "NULL"}, {n("date", "00/01/1900"), formatted("0", "dd/mm/yyyy"), "NULL"}, {n("date", "00/01/1900"), formatted("46383", "dd/mm/yyyy"), "2026-12-27"},
		{n("money", "-"), formatted("0", "accounting"), "NULL"}, {n("money", "-"), formatted("5", "accounting"), "5.0000"}, {n("money", "-"), number("-5"), "-5.0000"},
		{n("int", "0"), number("0"), "NULL"}, {n("int", "-"), formatted("5", "broken"), "fails: scoot cannot show it as Excel does"},
		{n("int", "#n/a"), naCell, "NULL"}, {n("bit", "false"), noCell, "NULL"}, {n("bit", "false"), yesCell, "true"}, {n("nvarchar(9)", "éa"), text("ÉA"), "NULL"}, {n("nvarchar(9)", "k"), text("\u212a"), "NULL"},
		{n("int", "#N/A"), noValue, "fails: its formula has no saved value"},
	})
	for f, want := range map[string]bool{"": true, "General": true, "0.00": true, "#,##0.00;[Red]-#,##0.00": true, "#,##0": true, "#": false, "0;-0;;@": false, `0;-0;"-"`: false,
		`_-* #,##0.00_-;-* #,##0.00_-;_-* "-"??_-;_-@_-`: false, "dd/mm/yyyy": true, "[h]:mm": true, "mmm": false, "ddd": false, "mmm-yy": true, `"0"`: false, `\0`: false, "[>100]#": false, "@": false} {
		if got := alwaysShowsDigit(f); got != want {
			t.Errorf("alwaysShowsDigit(%q) = %v", f, got)
		}
	}
}

func TestNothingAndEmptyTextAndSpaces(t *testing.T) {
	csv := Book{CSV: true}
	words := []string{"int", "decimal(9,2)", "decimal(38,2)", "float", "bit", "date", "datetime2(3)", "time(0)"}
	for _, typ := range words {
		run(t, book, []check{{of(typ), blank, "NULL"}, {of(typ), text(""), "NULL"}, {of(typ), text("  \u00a0"), "NULL"}})
		run(t, csv, []check{{of(typ), blank, "NULL"}, {of(typ), text(""), "NULL"}, {of(typ), text("  "), "fails: it holds only spaces"}})
	}
	run(t, book, []check{{of("nvarchar(5)"), blank, "NULL"}, {of("nvarchar(5)"), text(""), `""`}, {of("nvarchar(5)"), text("   \u00a0   "), `""`}, {of("nvarchar(5)"), text("\u00a0ab \n"), `"ab"`}})
	run(t, csv, []check{{of("nvarchar(5)"), blank, "NULL"}, {of("nvarchar(5)"), text(""), `""`}, {of("nvarchar(5)"), text("  a "), `"  a "`}})
}

func TestWhatEachKindOfCellFits(t *testing.T) {
	const boolean, saved, date = "fails: it is a boolean cell", "fails: its formula has no saved value", "fails: it is a date cell"
	const errorCell = `fails: it is an error cell; null_words: ["#N/A"]`
	run(t, book, []check{
		{of("nvarchar(5)"), yesCell, `"TRUE"`}, {of("varchar(5)"), noCell, `"FALSE"`}, {of("int"), yesCell, boolean}, {of("float"), noCell, boolean}, {of("date"), yesCell, boolean},
		{of("int"), formatted("46383", "dd/mm/yyyy"), "46383"}, {of("float"), formatted("46383.5", "dd/mm/yyyy hh:mm"), "46383.5"},
		{of("int"), noValue, saved}, {of("nvarchar(5)"), noValue, saved}, {of("date"), noValue, saved}, {of("bit"), noValue, saved},
		{of("int"), naCell, errorCell}, {of("nvarchar(5)"), naCell, errorCell}, {of("bit"), naCell, errorCell},
		{of("nvarchar(7)"), formatted("10442", "0000000"), `"0010442"`}, {of("nvarchar(10)"), formatted("46383", "dd/mm/yyyy"), `"27/12/2026"`}, {of("nvarchar(10)"), formatted("0", "accounting"), `"-"`},
		{of("nvarchar(6)"), formatted("10442", "0000000"), "fails: it is longer than 6 UTF-16 code units"}, {of("nvarchar(6)"), formatted("1", "broken"), "fails: scoot cannot show it as Excel does"},
		{of("date"), isoDate("2026-12-27"), "2026-12-27"}, {of("datetime2(3)"), isoDate("2026-12-27T14:05:00.0004"), "2026-12-27 14:05:00"}, {of("time(0)"), isoDate("14:05:00"), "14:05:00"},
		{of("int"), isoDate("2026-12-27"), date}, {of("bit"), isoDate("2026-12-27"), date}, {of("nvarchar(10)"), cell.Value{Kind: cell.ISODate, Raw: []byte("2026-12-27"), Format: "dd/mm/yyyy"}, `"27/12/2026"`},
		{of("nvarchar(10)"), isoDate("1900-02-28"), `"59"`},
	})
}

func TestSpacesAroundAValueAreIgnored(t *testing.T) {
	for _, s := range []string{" ", "\t", "\u00a0", "\u202f", "\n"} {
		run(t, book, []check{{of("int"), text(s + "5" + s), "5"}, {of("date"), text(s + "2026-12-27" + s), "2026-12-27"}, {of("bit"), text(s + "no" + s), "false"}})
	}
}

func TestRangesAndLengths(t *testing.T) {
	const outMoney = "fails: it is outside -922337203685477.5808 to 922337203685477.5807"
	const outSmall = "fails: it is outside 1900-01-01 to 2079-06-06"
	const outOld = "fails: it is outside 1753-01-01 to 9999-12-31"
	run(t, book, []check{
		{of("tinyint"), text("255"), "255"}, {of("tinyint"), text("256"), "fails: it is outside 0 to 255"}, {of("tinyint"), text("-1"), "fails: it is outside 0 to 255"}, {of("tinyint"), text("-0"), "0"},
		{of("smallint"), text("-32768"), "-32768"}, {of("smallint"), text("32768"), "fails: it is outside -32768 to 32767"}, {of("int"), text("2147483647"), "2147483647"}, {of("int"), text("2147483648"), intRange}, {of("int"), text("1E400"), intRange},
		{of("bigint"), text("-9223372036854775808"), "-9223372036854775808"}, {of("bigint"), text("9223372036854775808"), "fails: it is outside -9223372036854775808 to 9223372036854775807"},
		{of("money"), text("922337203685477.5807"), "922337203685477.5807"}, {of("money"), text("-922337203685477.5808"), "-922337203685477.5808"}, {of("money"), text("922337203685477.58075"), outMoney},
		{of("smallmoney"), text("-214748.3648"), "-214748.3648"}, {of("smallmoney"), text("214748.36475"), "fails: it is outside -214748.3648 to 214748.3647"},
		{of("decimal(4,2)"), text("99.994"), "99.99"}, {of("decimal(4,2)"), text("99.995"), "fails: it is outside the 2 digits before the point that decimal(4,2) holds"},
		{of("float"), text("1.7976931348623157E308"), "1.7976931348623157e+308"}, {of("float"), text("1E309"), "fails: it is outside what float holds"}, {of("real"), text("3.5E38"), "fails: it is outside what real holds"}, {of("real"), text("0.1"), "0.10000000149011612"},
		{of("datetime"), text("1753-01-01"), "1753-01-01 00:00:00"}, {of("datetime"), text("1752-12-31 23:59:59.999"), outOld}, {of("datetime"), text("9999-12-31 23:59:59.998"), "9999-12-31 23:59:59.996667"}, {of("datetime"), text("9999-12-31 23:59:59.999"), outOld},
		{of("datetime"), text("2026-12-27 14:05:00.002"), "2026-12-27 14:05:00.003333"}, {of("datetime"), text("2026-12-27 14:05:00.005"), "2026-12-27 14:05:00.006667"}, {of("datetime"), text("2026-12-27 14:05:00.999"), "2026-12-27 14:05:01"}, {of("datetime"), text("1753-01-01 00:00:00.001"), "1753-01-01 00:00:00"},
		{of("smalldatetime"), text("2026-12-27 14:05:29.4"), "2026-12-27 14:05:00"}, {of("smalldatetime"), text("2026-12-27 14:05:29.5"), "2026-12-27 14:06:00"}, {of("smalldatetime"), text("1899-12-31"), outSmall}, {of("smalldatetime"), text("2079-06-06 23:59:29"), "2079-06-06 23:59:00"}, {of("smalldatetime"), text("2079-06-06 23:59:30"), outSmall},
		{of("datetime2(0)"), text("2026-12-31 23:59:59.5"), "2027-01-01 00:00:00"}, {of("datetime2(3)"), text("1960-01-01 00:00:00.0005"), "1960-01-01 00:00:00.001"}, {of("datetime2(0)"), text("9999-12-31 23:59:59.5"), "fails: it is outside 0001-01-01 to 9999-12-31"},
		{of("nvarchar(2)"), text("ab"), `"ab"`}, {of("nvarchar(2)"), text("éé"), `"éé"`}, {of("nvarchar(2)"), text("😀"), `"😀"`}, {of("nvarchar(2)"), text("😀a"), "fails: it is longer than 2 UTF-16 code units"},
		{of("varchar(2)"), text("éé"), `"éé"`}, {of("varchar(2)"), text("abc"), "fails: it is longer than 2 characters"}, {of("nvarchar(max)"), text(strings.Repeat("a", 5000)), strconv.Quote(strings.Repeat("a", 5000))},
	})
}

// The cells of the generated messy workbooks, under one declaration a column.
func TestTheMessyWorkbooksCells(t *testing.T) {
	amount := Spec{Type: "decimal(12,2)", ThousandsMark: ",", Negative: []string{"brackets", "trailing_minus"}, Symbols: []string{"£"}, NullWords: []string{"n/a", "tbc", "-", "NULL", "#N/A", "#REF!", "#VALUE!"}}
	day := Spec{Type: "date", Formats: []string{"dd/MM/yyyy", "d MMM yyyy"}}
	sent := Spec{Type: "datetime2(0)", NullWords: []string{"00/01/1900"}}
	flag := of("bit")
	run(t, book, []check{
		{amount, text("(3,250.00)"), "-3250.00"}, {amount, text("£2,015.00"), "2015.00"}, {amount, text("1,200"), "1200.00"}, {amount, text("25.00"), "25.00"}, {amount, text("310.00-"), "-310.00"}, {amount, text("(9.00)"), "-9.00"}, {amount, text("£124.00"), "124.00"},
		{amount, text("n/a"), "NULL"}, {amount, text("tbc"), "NULL"}, {amount, text("-"), "NULL"}, {amount, naCell, "NULL"}, {amount, cell.Value{Kind: cell.Error, Raw: []byte("#VALUE!")}, "NULL"}, {amount, number("56.97"), "56.97"}, {amount, text("forty"), notNumber},
		{day, text("03/11/2026"), "2026-11-03"}, {day, text("2026-11-03"), "2026-11-03"}, {day, number("46330"), "2026-11-04"}, {day, text("5 Nov 2026"), "2026-11-05"}, {day, text("31/11/2026"), noDay},
		{sent, text("2026-11-05 08:30:00"), "2026-11-05 08:30:00"}, {sent, formatted("0", "dd/mm/yyyy"), "NULL"},
		{flag, yesCell, "true"}, {flag, text("Yes"), "true"}, {flag, text("Y"), "true"}, {flag, noCell, "false"}, {flag, text("No"), "false"}, {flag, text("N"), "false"},
		{Spec{Type: "decimal(6,2)", Duration: "hours"}, text("76:30"), "76.50"}, {of("nvarchar(30)"), text("\u00a0Tidewater Chandlery"), `"Tidewater Chandlery"`}, {of("bigint"), text("9312350007777"), "9312350007777"},
	})
}

func TestEveryFailureIsCountedAndTheFirstFiveKept(t *testing.T) {
	c := column(t, of("int"), book)
	for i := range 200 {
		if i%2 == 0 {
			c.Add(text(fmt.Sprintf("x%d", i)), int32(i+2))
		} else {
			c.Add(number(strconv.Itoa(i)), int32(i+2))
		}
	}
	if c.Failed != 100 || len(c.Failures) != Kept || c.Failures[4].Row != 10 || c.Failures[4].Value != "x8" || c.Len() != 200 || len(c.Ints) != 200 {
		t.Fatalf("%d failed, %+v, %d rows", c.Failed, c.Failures, c.Len())
	}
	for i := range 200 {
		if c.Null(i) != (i%2 == 0) || i%2 == 1 && c.Ints[i] != int64(i) {
			t.Fatalf("row %d is %s", i, at(c, i))
		}
	}
	c.Reset()
	c.Add(number("7"), 300)
	if c.Len() != 1 || c.Failed != 100 || at(c, 0) != "7" {
		t.Fatalf("after Reset %+v", c)
	}
}

// Every number form against math/big, by a road that shares no code.
func TestNumbersAgainstBigRat(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	types := []string{"int", "bigint", "decimal(18,2)", "decimal(9,0)", "money", "smallmoney", "decimal(38,0)", "decimal(38,20)", "decimal(38,38)", "decimal(19,3)", "float", "real"}
	cols := map[string]*Column{}
	for _, typ := range types {
		cols[typ] = column(t, of(typ), book)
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
		stored := r.IntN(2) == 0
		typ := types[r.IntN(len(types))]
		c := cols[typ]
		in := s.String()
		x, _ := new(big.Rat).SetString(in)
		v := text(in)
		if stored {
			v, x = number(in), to15(x)
		}
		want, ok := expected(c, x)
		c.Reset()
		c.Failed = 0
		c.Add(v, 1)
		if ok != (c.Failed == 0) || ok && at(c, 0) != want {
			t.Fatalf("%s stored=%v %s: got %s failed %d, want %s %v", typ, stored, in, at(c, 0), c.Failed, want, ok)
		}
		if ok {
			landed++
		}
	}
	t.Logf("%d of 150000 landed", landed)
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

func to15(x *big.Rat) *big.Rat {
	if x.Sign() == 0 {
		return x
	}
	e := 0
	abs := new(big.Rat).Abs(x)
	for ; new(big.Rat).Mul(abs, ten(e)).Cmp(ten(14)) < 0; e++ {
	}
	for ; new(big.Rat).Mul(abs, ten(e)).Cmp(ten(15)) >= 0; e-- {
	}
	return new(big.Rat).Mul(new(big.Rat).SetInt(halfAway(new(big.Rat).Mul(x, ten(e)))), ten(-e))
}

func expected(c *Column, x *big.Rat) (string, bool) {
	switch {
	case c.typ.name == "real":
		f, _ := x.Float32()
		if f > 3.4028234663852886e38 || f < -3.4028234663852886e38 {
			return "", false
		}
		return strconv.FormatFloat(float64(f), 'g', -1, 64), true
	case c.store == Float64:
		f, _ := x.Float64()
		return strconv.FormatFloat(f, 'g', -1, 64), true
	case c.fam == famInt && !x.IsInt():
		return "", false
	}
	u := halfAway(new(big.Rat).Mul(x, ten(c.scale)))
	most := new(big.Int).Lsh(new(big.Int).SetUint64(c.posMax.hi), 64)
	most.Add(most, new(big.Int).SetUint64(c.posMax.lo))
	least := new(big.Int).Lsh(new(big.Int).SetUint64(c.negMax.hi), 64)
	least.Add(least, new(big.Int).SetUint64(c.negMax.lo)).Neg(least)
	if u.Cmp(most) > 0 || u.Cmp(least) < 0 {
		return "", false
	}
	s := new(big.Rat).Mul(new(big.Rat).SetInt(u), ten(-c.scale)).FloatString(c.scale)
	return s, true
}

// Every day there is, against package time, as ISO text and as a serial.
func TestEveryDay(t *testing.T) {
	c := column(t, of("date"), book)
	d := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	for days := int64(firstDay); days <= lastDay; days++ {
		c.Add(text(d.Format("2006-01-02")), 1)
		if c.Ints[0] != days || c.Null(0) {
			t.Fatalf("%s is %d, want %d", d.Format("2006-01-02"), c.Ints[0], days)
		}
		c.Reset()
		if serial := days - base1900; serial > 60 {
			c.Add(number(strconv.FormatInt(serial, 10)), 1)
			if c.Ints[0] != days {
				t.Fatalf("serial %d is %d, want %d", serial, c.Ints[0], days)
			}
			c.Reset()
		}
		d = d.AddDate(0, 0, 1)
	}
}

// Every second of a day, stored as Excel stores it, comes back whole.
func TestEverySecondOfADaySurvivesTheSerial(t *testing.T) {
	stamp, clock, hours := column(t, of("datetime2(6)"), book), column(t, of("time(6)"), book), column(t, Spec{Type: "int", Duration: "seconds"}, book)
	for s := range 86400 {
		at := strconv.FormatFloat(46383+float64(s)/86400, 'g', 17, 64)
		stamp.Add(number(at), 1)
		part := strconv.FormatFloat(float64(s)/86400, 'g', 17, 64)
		clock.Add(number(part), 1)
		hours.Add(number(part), 1)
		if stamp.Failed+clock.Failed+hours.Failed > 0 || stamp.Ints[0] != (46383+base1900)*dayMicros+int64(s)*1e6 || clock.Ints[0] != int64(s)*1e6 || hours.Ints[0] != int64(s) {
			t.Fatalf("second %d: %s is %d, %s is %d and %d", s, at, stamp.Ints[0], part, clock.Ints[0], hours.Ints[0])
		}
		stamp.Reset()
		clock.Reset()
		hours.Reset()
	}
}

func FuzzNothingPanics(f *testing.F) {
	for _, s := range []string{"1,200.50", "(£5.00)", "2026-12-27T14:05:00.123Z", "5 Nov 2026 2:05 pm", "1E999999999", "15%", "76:30"} {
		f.Add(s)
	}
	var cols []*Column
	for _, typ := range []string{"int", "decimal(18,2)", "decimal(38,20)", "real", "date", "datetime", "smalldatetime", "time(3)", "bit", "nvarchar(4)"} {
		s := Spec{Type: typ, ThousandsMark: ",", Symbols: []string{"£"}, Negative: []string{"brackets", "trailing_minus"}, Formats: []string{"d/M/yyyy", "yyyyMMdd", "h:mm tt", "d MMM yyyy"}, NullWords: []string{"-"}}
		cols = append(cols, column(f, s, book), column(f, of(typ), book))
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, c := range cols {
			for k := cell.Blank; k <= cell.FormulaNoValue; k++ {
				c.Reset()
				if c.Failures = c.Failures[:0]; len(s)%16 != 0 {
					c.Failures = make([]Failure, Kept) // naming a key is slow
				}
				c.Add(cell.Value{Kind: k, Raw: []byte(s), Format: "General"}, 1)
				if c.Len() != 1 {
					t.Fatal("not one row")
				}
			}
		}
	})
}
