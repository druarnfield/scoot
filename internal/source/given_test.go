package source_test

import (
	"testing"

	"github.com/druarnfield/scoot/internal/source"
)

// A value an operator gives is written as plan prints a watermark, or as a
// record holds one, and has to be one the column's type can hold. It is taken
// as it is or refused, never rounded (#286, section 8).
func TestAGivenValueIsOneTheColumnCanHold(t *testing.T) {
	const day = "2026-12-20 00:00:00.000000"
	for _, c := range []struct {
		column source.Column
		family source.Family
		// fits maps what is written to the value it is.
		fits    map[string]string
		refused []string
		// form is what the error says is expected.
		form string
	}{
		{source.Column{Type: "bigint"}, source.FamilyNumber, map[string]string{"1200": "1200", "-3": "-3", "007": "7"},
			[]string{"", " 1200", "1200.5", "1,200", "1e3", "+5", "0x10", "2026-12-20", "9223372036854775808", "1) OR (1=1"}, "a whole number"},
		{source.Column{Type: "tinyint"}, source.FamilyNumber, map[string]string{"255": "255"}, []string{"256", "-1"}, "a whole number"},
		{source.Column{Type: "decimal", Precision: 5, Scale: 2}, source.FamilyNumber, map[string]string{"10": "10.00", "10.5": "10.50", "10.500": "10.50"},
			[]string{"10.501", "1000", ".5", "5."}, "a number with at most 2 decimals"},
		{source.Column{Type: "money"}, source.FamilyNumber, map[string]string{"1.2345": "1.2345"}, []string{"1.23456"}, "a number with at most 4 decimals"},
		{source.Column{Type: "NUMBER", Precision: 5, Scale: -2}, source.FamilyNumber, map[string]string{"1200": "1200"}, []string{"1250", "1200.5"},
			"a whole number that ends in 2 zeros"},
		{source.Column{Type: "NUMBER", Unconstrained: true}, source.FamilyNumber, map[string]string{"7": "7.0000000000", "7.0000000001": "7.0000000001"},
			[]string{"7.00000000001", "10000000000000000000000000000"}, "a number with at most 10 decimals"},
		{source.Column{Type: "NUMBER", Scale: 3}, source.FamilyNumber, map[string]string{"7.125": "7.125"}, []string{"7.1255"}, "a number with at most 3 decimals"},
		// The columns of an Oracle query have the DuckDB types they are read as.
		{source.Column{Type: "BIGINT"}, source.FamilyNumber, map[string]string{"7": "7"}, []string{"7.5"}, "a whole number"},
		{source.Column{Type: "DECIMAL(5,2)"}, source.FamilyNumber, map[string]string{"7.5": "7.50"}, []string{"7.555", "1000"}, "a number with at most 2 decimals"},
		{source.Column{Type: "TIMESTAMP"}, source.FamilyDatetime, map[string]string{"2026-12-20 10:00:00.123456": "2026-12-20 10:00:00.123456"}, []string{"1200"}, "a date and time"},

		{source.Column{Type: "datetime2", Scale: 3}, source.FamilyDatetime, map[string]string{
			"2026-12-20": day, "2026-12-20 00:00": day, "2026-12-20 10:42": "2026-12-20 10:42:00.000000", "2026-12-20 10:42:58": "2026-12-20 10:42:58.000000",
			"2026-12-20 10:42:58.12": "2026-12-20 10:42:58.120000", "2026-12-20 10:42:58.123000": "2026-12-20 10:42:58.123000",
		}, []string{"", "7", "20/12/2026", "2026-12-20T10:42", "2026-12-20 10", "2026-13-01", "2026-02-30", "2026-12-20 24:00", "2026-12-20 10:42:58,123",
			"2026-12-20 10:42:58.1234", "2026-12-20 10:42Z", "2026-12-20 10:42 ", "0000-01-01"}, "a date and time with at most 3 decimals of a second"},
		{source.Column{Type: "datetime2", Scale: 7}, source.FamilyDatetime, map[string]string{"2026-12-20 10:42:58.123456": "2026-12-20 10:42:58.123456"},
			[]string{"2026-12-20 10:42:58.1234567"}, "a date and time with at most 6 decimals of a second"},
		// A datetime's 300ths are recorded with six decimals.
		{source.Column{Type: "datetime"}, source.FamilyDatetime, map[string]string{"2026-12-20 10:42:58.003333": "2026-12-20 10:42:58.003333"}, []string{"1752-12-31"}, "a date and time"},
		{source.Column{Type: "smalldatetime"}, source.FamilyDatetime, map[string]string{"2026-12-20 10:42": "2026-12-20 10:42:00.000000"}, []string{"2026-12-20 10:42:58", "1899-12-31"},
			"a date and time in whole minutes"},
		{source.Column{Type: "date"}, source.FamilyDatetime, map[string]string{"2026-12-20": day, "2026-12-20 00:00": day}, []string{"2026-12-20 10:42"}, "a date with no time"},
		{source.Column{Type: "DATE"}, source.FamilyDatetime, map[string]string{"2026-12-20 10:42:58": "2026-12-20 10:42:58.000000"}, []string{"2026-12-20 10:42:58.5"},
			"a date and time in whole seconds"},
		{source.Column{Type: "TIMESTAMP(2)"}, source.FamilyDatetime, map[string]string{"2026-12-20 10:42:58.12": "2026-12-20 10:42:58.120000"}, []string{"2026-12-20 10:42:58.123"},
			"a date and time with at most 2 decimals of a second"},

		{source.Column{Type: "timestamp"}, source.FamilyRowversion, map[string]string{"00000000000007D1": "00000000000007D1"},
			[]string{"7D1", "0x00000000000007D1", "00000000000007d1", "2001"}, "16 hexadecimal digits"},
	} {
		if got := source.GivenForm(c.column, c.family); got != c.form {
			t.Errorf("%+v: the form is %q, want %q", c.column, got, c.form)
		}
		for written, want := range c.fits {
			if got, ok := source.GivenValue(c.column, c.family, written); !ok || got != want {
				t.Errorf("%+v: %q is %q, %t; want %q", c.column, written, got, ok, want)
			}
		}
		for _, written := range c.refused {
			if got, ok := source.GivenValue(c.column, c.family, written); ok {
				t.Errorf("%+v: %q is taken as %q, want it refused", c.column, written, got)
			}
		}
	}
}

// Where a read starts is what its filter compares with, so a value that is
// read as another type now is cut down first. Values of one family are in the
// order of what they stand for and not of their text.
func TestTheOrderOfTheStartsOfTwoReads(t *testing.T) {
	const at = "2026-12-20 10:42:58.129456"
	for name, c := range map[string]struct {
		cut   func(source.Start) string
		start source.Start
		want  string
	}{
		"SQL Server, its own type":        {source.SQLServerCut, source.Start{Column: source.Column{Type: "datetime2", Scale: 6}, Value: at}, at},
		"SQL Server, a narrower type":     {source.SQLServerCut, source.Start{Column: source.Column{Type: "datetime2", Scale: 3}, Value: at, ReadAs: "datetime2(6)"}, "2026-12-20 10:42:58.129000"},
		"SQL Server, a date":              {source.SQLServerCut, source.Start{Column: source.Column{Type: "date"}, Value: at, ReadAs: "datetime2(6)"}, "2026-12-20 00:00:00.000000"},
		"SQL Server, a number":            {source.SQLServerCut, source.Start{Column: source.Column{Type: "int"}, Value: "10.50", ReadAs: "decimal(4,2)"}, "10"},
		"Oracle, a number":                {source.OracleCut, source.Start{Column: source.Column{Type: "NUMBER", Precision: 10}, Value: "1.51", ReadAs: "NUMBER(10,2)"}, "1"},
		"Oracle, a DATE":                  {source.OracleCut, source.Start{Column: source.Column{Type: "DATE"}, Value: at, ReadAs: "TIMESTAMP(6)"}, "2026-12-20 10:42:58.000000"},
		"Oracle, its own type":            {source.OracleCut, source.Start{Column: source.Column{Type: "TIMESTAMP(6)"}, Value: at}, at},
		"an Oracle query, another number": {source.OracleCut, source.Start{Column: source.Column{Type: "DECIMAL(9,1)"}, Value: "1.55", ReadAs: "NUMBER(10,2)"}, "1"},
	} {
		if got := c.cut(c.start); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
	for _, c := range []struct {
		family        source.Family
		lower, higher string
	}{
		{source.FamilyNumber, "9", "10"}, {source.FamilyNumber, "-10", "-9.5"}, {source.FamilyNumber, "9.99", "10.0"},
		{source.FamilyDatetime, "2026-12-20 10:00:00.000000", "2026-12-20 10:00:00.000001"},
		{source.FamilyRowversion, "00000000000007D1", "00000000000007DA"},
	} {
		if !source.Past(c.family, c.higher, c.lower) || source.Past(c.family, c.lower, c.higher) || source.Past(c.family, c.lower, c.lower) {
			t.Errorf("%s: %s is not told to be past %s", c.family, c.higher, c.lower)
		}
	}
	if source.Past(source.FamilyNumber, "10.00", "10") {
		t.Error("10.00 is past 10")
	}
}
