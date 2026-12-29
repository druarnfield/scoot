package definition_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
)

// tested is what the check before writing tests of a definition, one test a
// line: the column, the kind of test and the bound or range it holds the
// column to.
func tested(checks []definition.Check) []string {
	out := make([]string, len(checks))
	for i, c := range checks {
		out[i] = strings.TrimSpace(c.Column + " " + string(c.Kind) + " " + c.Bound)
	}
	return out
}

func declared(t *testing.T, name, typ string) definition.Column {
	t.Helper()
	w, err := definition.ParseWritableType(typ)
	if err != nil {
		t.Fatal(err)
	}
	return definition.Column{Name: name, Type: w.String(), Nullable: true, Overridden: true, Declared: &w}
}

func carried(name, typ string) definition.Column {
	return definition.Column{Name: name, Type: typ, Nullable: true}
}

var latin1 = &definition.CodePage{Number: 1252, Database: "warehouse", Collation: "Latin1_General_CI_AS", Holds: []int{0x41, 0x42, 0x43, 0xE9}}

// The step 1 spec, section 8: the length of every bounded string and binary
// column is tested. nchar and nvarchar are counted in UTF-16 code units,
// char and varchar in characters, binary and varbinary in bytes. A max
// column and a column of any other type have no length to test.
func TestTheLengthOfEveryBoundedStringAndBinaryColumnIsTested(t *testing.T) {
	def := definition.Definition{Columns: []definition.Column{
		carried("id", "int"),
		carried("name", "nvarchar(40)"),
		carried("code", "nchar(3)"),
		carried("greek", "varchar(10) COLLATE Greek_CI_AS"),
		carried("flag", "char(1) COLLATE Latin1_General_CI_AS"),
		carried("hash", "binary(8)"),
		carried("blob", "varbinary(4000)"),
		carried("body", "nvarchar(max)"),
		carried("text", "varchar(max) COLLATE Greek_CI_AS"),
		carried("image", "varbinary(max)"),
		carried("amount", "decimal(18,4)"),
		declared(t, "wide", "nvarchar(4000)"),
	}}
	want := []string{
		"name length at most 40 UTF-16 code units",
		"code length at most 3 UTF-16 code units",
		"greek length at most 10 characters",
		"flag length at most 1 character",
		"hash length at most 8 bytes",
		"blob length at most 4000 bytes",
		"wide length at most 4000 UTF-16 code units",
	}
	if got := tested(def.Checks(nil)); !reflect.DeepEqual(got, want) {
		t.Errorf("the tests:\n got %q\nwant %q", got, want)
	}
}

// A NULL in a non-nullable column is a violation; a nullable column is not
// tested for one.
func TestEveryNonNullableColumnIsTestedForNULLs(t *testing.T) {
	def := definition.Definition{Columns: []definition.Column{
		{Name: "id", Type: "int", Nullable: false, Overridden: true},
		{Name: "name", Type: "nvarchar(max)", Nullable: false, Overridden: true},
		carried("qty", "int"),
	}}
	want := []string{"id null", "name null"}
	if got := tested(def.Checks(nil)); !reflect.DeepEqual(got, want) {
		t.Errorf("the tests:\n got %q\nwant %q", got, want)
	}
}

// Every date and time column is tested against the range of its target
// type, datetime and smalldatetime included.
func TestEveryDateAndTimeColumnIsTestedAgainstItsTargetTypesRange(t *testing.T) {
	def := definition.Definition{Columns: []definition.Column{
		carried("d", "date"),
		carried("d2", "datetime2(6)"),
		carried("d0", "datetime2(0)"),
		carried("dt", "datetime"),
		carried("sdt", "smalldatetime"),
		carried("dto", "datetimeoffset(6)"),
		carried("tm", "time(6)"),
		declared(t, "odt", "datetime"),
		carried("n", "int"),
	}}
	want := []string{
		"d range 0001-01-01 to 9999-12-31",
		"d2 range 0001-01-01 to 9999-12-31",
		"d0 range 0001-01-01 to 9999-12-31",
		"dt range 1753-01-01 to 9999-12-31",
		"sdt range 1900-01-01 to 2079-06-06",
		"dto range 0001-01-01 to 9999-12-31",
		"tm range 00:00:00 to 23:59:59.999999",
		"odt range 1753-01-01 to 9999-12-31",
	}
	if got := tested(def.Checks(nil)); !reflect.DeepEqual(got, want) {
		t.Errorf("the tests:\n got %q\nwant %q", got, want)
	}
}

// Every money and smallmoney column, carried or declared, is tested against
// its type's range, which the decimal it is staged as exceeds. No other
// decimal or integer column is.
func TestEveryMoneyAndSmallmoneyColumnIsTestedAgainstItsRange(t *testing.T) {
	def := definition.Definition{Columns: []definition.Column{
		carried("m", "money"),
		carried("s", "smallmoney"),
		declared(t, "om", "money"),
		carried("d", "decimal(19,4)"),
		carried("n", "bigint"),
	}}
	want := []string{
		"m range -922337203685477.5808 to 922337203685477.5807",
		"s range -214748.3648 to 214748.3647",
		"om range -922337203685477.5808 to 922337203685477.5807",
	}
	if got := tested(def.Checks(nil)); !reflect.DeepEqual(got, want) {
		t.Errorf("the tests:\n got %q\nwant %q", got, want)
	}
}

// Every character of an overridden char or varchar column, varchar(max)
// included, is tested against the target database's default code page. A
// column carrying its source's collation is not, and neither is a Unicode
// column.
func TestEveryOverriddenCharAndVarcharColumnIsTestedAgainstTheCodePage(t *testing.T) {
	def := definition.Definition{Columns: []definition.Column{
		declared(t, "name", "varchar(20)"),
		declared(t, "flag", "char(1)"),
		declared(t, "body", "varchar(max)"),
		declared(t, "title", "nvarchar(20)"),
		carried("greek", "varchar(10) COLLATE Greek_CI_AS"),
	}}
	page := "the characters of code page 1252, the default of the database warehouse (Latin1_General_CI_AS)"
	want := []string{
		"name length at most 20 characters",
		"name code_page " + page,
		"flag length at most 1 character",
		"flag code_page " + page,
		"body code_page " + page,
		"title length at most 20 UTF-16 code units",
		"greek length at most 10 characters",
	}
	if got := tested(def.Checks(latin1)); !reflect.DeepEqual(got, want) {
		t.Errorf("the tests:\n got %q\nwant %q", got, want)
	}
	if !def.NeedsCodePage() {
		t.Error("a definition with an overridden varchar does not ask for the code page")
	}
	plain := definition.Definition{Columns: []definition.Column{declared(t, "title", "nvarchar(20)"), carried("greek", "varchar(10) COLLATE Greek_CI_AS")}}
	if plain.NeedsCodePage() {
		t.Error("a definition without an overridden char or varchar asks for the code page")
	}
}

// Every conversion to a declared type is tested, before the column is
// converted: a column whose type is derived has none.
func TestEveryConversionToADeclaredTypeIsTested(t *testing.T) {
	def := definition.Definition{Columns: []definition.Column{
		declared(t, "qty", "int"),
		declared(t, "amount", "decimal(10,2)"),
		{Name: "id", Type: "int", Nullable: false, Overridden: true},
		carried("name", "nvarchar(40)"),
	}}
	want := []string{"qty conversion", "amount conversion"}
	if got := tested(def.Conversions()); !reflect.DeepEqual(got, want) {
		t.Errorf("the tests:\n got %q\nwant %q", got, want)
	}
}

// The code-page test is one regular expression: a character class of
// everything the code page does not hold, built from the code points the
// server said it holds.
func TestTheCodePagePatternMatchesAnyCharacterTheCodePageLacks(t *testing.T) {
	page := definition.CodePage{Holds: []int{0x43, 0x41, 0x42, 0xE9, 0x20AC, 0x0}}
	if got, want := page.Misfit(), `[^\x{0}\x{41}-\x{43}\x{e9}\x{20ac}]`; got != want {
		t.Errorf("the pattern: got %s, want %s", got, want)
	}
}

// One failure reports every offending column: its target type, its bound or
// range, the number of offending rows and up to five distinct offending
// values, and tells the author to handle the values in the query.
func TestOneFailureReportsEveryOffendingColumn(t *testing.T) {
	def := definition.Definition{Columns: []definition.Column{
		{Name: "id", Type: "int", Nullable: false, Overridden: true},
		carried("name", "nvarchar(5)"),
		declared(t, "seen", "datetime"),
		declared(t, "city", "varchar(20)"),
		carried("hash", "binary(2)"),
	}}
	checks := def.Checks(latin1)
	find := func(column string, kind definition.CheckKind) definition.Check {
		for _, c := range checks {
			if c.Column == column && c.Kind == kind {
				return c
			}
		}
		t.Fatalf("no %s test of %s", kind, column)
		return definition.Check{}
	}
	long := strings.Repeat("x", 100)
	report := definition.CheckFailed("warehouse.dbo.people", []definition.Violation{
		{Check: find("id", definition.CheckNull), Rows: 3},
		{Check: find("name", definition.CheckLength), Rows: 7, Values: []string{"abcdef", "it's long", long, "d", "e"}, More: true},
		{Check: find("seen", definition.CheckRange), Rows: 1, Values: []string{"1066-10-14 00:00:00"}},
		{Check: find("city", definition.CheckCodePage), Rows: 2, Values: []string{"Łódź", "Ωmega"}},
		{Check: find("hash", definition.CheckLength), Rows: 1, Values: []string{"0x010203"}},
		{Check: def.Conversions()[0], Rows: 1, Values: []string{"yesterday"}},
	})
	want := "the extract does not fit warehouse.dbo.people, and nothing was written: " +
		"column id is int NOT NULL, and 3 rows hold NULL; " +
		"column name is nvarchar(5), which holds at most 5 UTF-16 code units, and 7 rows hold a longer value: 'abcdef', 'it's long', '" + strings.Repeat("x", 60) + "…' (100 characters), 'd', 'e', …; " +
		"column seen is datetime, which holds 1753-01-01 to 9999-12-31, and 1 row holds a value outside it: 1066-10-14 00:00:00; " +
		"column city is varchar(20), which holds only the characters of code page 1252, the default of the database warehouse (Latin1_General_CI_AS), and 2 rows hold another character: 'Łódź', 'Ωmega'; " +
		"column hash is binary(2), which holds at most 2 bytes, and 1 row holds a longer value: 0x010203; " +
		"column seen is declared datetime by a column override, and 1 row holds a value that cannot be converted to it: yesterday; " +
		"handle the values in the query"
	if got := report.Message; got != want {
		t.Errorf("the message:\n got %s\nwant %s", got, want)
	}

	// Scoot's records keep the same with no value in it.
	want = "the extract does not fit warehouse.dbo.people, and nothing was written: " +
		"column id is int NOT NULL, and 3 rows hold NULL; " +
		"column name is nvarchar(5), which holds at most 5 UTF-16 code units, and 7 rows hold a longer value; " +
		"column seen is datetime, which holds 1753-01-01 to 9999-12-31, and 1 row holds a value outside it; " +
		"column city is varchar(20), which holds only the characters of code page 1252, the default of the database warehouse (Latin1_General_CI_AS), and 2 rows hold another character; " +
		"column hash is binary(2), which holds at most 2 bytes, and 1 row holds a longer value; " +
		"column seen is declared datetime by a column override, and 1 row holds a value that cannot be converted to it; " +
		"handle the values in the query; the values are in the run's log, and are not kept in scoot's records"
	if got := report.Recorded; got != want {
		t.Errorf("the message as it is recorded:\n got %s\nwant %s", got, want)
	}
}

// The message for a NULL in a merge key says that the column is of the key:
// its type alone takes NULLs.
func TestANULLInAKeyColumnIsReportedAsOne(t *testing.T) {
	def := definition.Definition{Columns: []definition.Column{carried("id", "bigint"), carried("line", "int"), carried("note", "nvarchar(5)")}}
	nulls := def.KeyNulls([]string{"line", "id"})
	if len(nulls) != 2 || nulls[0].Column != "id" || nulls[1].Column != "line" || nulls[0].Kind != definition.CheckKeyNull {
		t.Fatalf("the tests of the key: %+v", nulls)
	}
	want := "the extract does not fit warehouse.dbo.people, and nothing was written: " +
		"column id is part of the key, and 2 rows hold NULL; column line is part of the key, and 1 row holds NULL; handle the values in the query"
	if got := definition.CheckFailed("warehouse.dbo.people", []definition.Violation{{Check: nulls[0], Rows: 2}, {Check: nulls[1], Rows: 1}}); got != (definition.Report{Message: want}) {
		t.Errorf("the message:\n got %+v\nwant %s, which shows no value and so is what is recorded", got, want)
	}
}

// An Oracle date with no date in the calendar SQL Server uses is reported
// with its column, its target type, the rows and the values as Oracle
// prints them. A column the decoder staged is tested by its companion
// column, named for it, and stays as it was staged; one staged as the text
// Oracle printed is parsed.
func TestAnOracleDateWithNoGregorianLabelIsReportedAsOraclePrintsIt(t *testing.T) {
	def := definition.Definition{Columns: []definition.Column{
		carried("id", "bigint"),
		{Name: "BORN", Type: "datetime2(0)", Nullable: true, OracleDate: definition.OracleDay},
		{Name: "SEEN", Type: "datetime2(6)", Nullable: true, OracleDate: definition.OraclePrinted},
	}}
	dates := def.OracleDates()
	if len(dates) != 2 || dates[0].Check.Column != "BORN" || dates[1].Check.Column != "SEEN" {
		t.Fatalf("the date columns: %+v", dates)
	}
	for _, d := range dates {
		if d.Check.Kind != definition.CheckOracleDate || d.Check.Offends == "" || d.Check.Shows == "" {
			t.Errorf("%s: %+v", d.Check.Column, d)
		}
	}
	if born := dates[0]; born.Check.Offends != `"BORN__PRINTED" IS NOT NULL` || born.Check.Shows != `"BORN__PRINTED"` || born.Type != "" || born.Using != "" {
		t.Errorf("BORN, staged by the decoder: %+v", born)
	}
	if seen := dates[1]; seen.Type != "TIMESTAMP" || seen.Using == "" {
		t.Errorf("SEEN, staged as printed: %+v", seen)
	}
	report := definition.CheckFailed("warehouse.dbo.people", []definition.Violation{
		{Check: dates[0].Check, Rows: 2, Values: []string{"-0044-03-15 00:00:00", "0100-02-29 00:00:00"}},
		{Check: dates[1].Check, Rows: 1, Values: []string{"1500-02-29 12:00:00.123456700"}},
	})
	want := "the extract does not fit warehouse.dbo.people, and nothing was written: " +
		"column BORN is datetime2(0), and 2 rows hold an Oracle date the calendar SQL Server uses does not have (a year before 1, or a 29 February of the Julian calendar alone): -0044-03-15 00:00:00, 0100-02-29 00:00:00; " +
		"column SEEN is datetime2(6), and 1 row holds an Oracle date the calendar SQL Server uses does not have (a year before 1, or a 29 February of the Julian calendar alone): 1500-02-29 12:00:00.123456700; " +
		"handle the values in the query"
	if got := report.Message; got != want {
		t.Errorf("the message:\n got %s\nwant %s", got, want)
	}
}
