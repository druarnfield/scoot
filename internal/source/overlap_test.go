package source_test

import (
	"testing"

	"github.com/druarnfield/scoot/internal/source"
)

func overlap(t *testing.T, written string) source.Overlap {
	t.Helper()
	o, ok := source.ParseOverlap(written)
	if !ok {
		t.Fatalf("%q is not read as an overlap", written)
	}
	return o
}

// The form of an overlap: a whole number from 1 to 999,999, alone or of
// minutes, hours or days (#286, section 2). It is shown with the unit its
// number takes.
func TestTheFormOfAnOverlap(t *testing.T) {
	for written, shown := range map[string]string{
		"1": "1", "100": "100", "999999": "999999",
		"1 minute": "1 minute", "90 minutes": "90 minutes", "2 hours": "2 hours", "3 days": "3 days", "999999 days": "999999 days",
		"1 hours": "1 hour", "2 day": "2 days",
	} {
		if got := overlap(t, written).String(); got != shown {
			t.Errorf("%q is shown as %q, want %q", written, got, shown)
		}
	}
	for _, written := range []string{
		"", " ", "0", "0 hours", "00", "012", "-1", "-2 hours", "+5", "1.5", "1.5 hours", "1e3", "1_000", "1,000", "1000000", "1000000 minutes",
		"2 weeks", "2 seconds", "2 h", "2h", "2hours", "2  hours", "2 Hours", " 2 hours", "2 hours ", "2 hours\n", "hours", "two hours", "2 hours 30 minutes",
	} {
		if o, ok := source.ParseOverlap(written); ok || o != (source.Overlap{}) {
			t.Errorf("%q is read as the overlap %q, want it refused", written, o)
		}
	}
}

func TestWhichOverlapFitsWhichFamily(t *testing.T) {
	for written, fits := range map[string]source.Family{
		"100": source.FamilyNumber, "2 minutes": source.FamilyDatetime, "2 hours": source.FamilyDatetime, "2 days": source.FamilyDatetime,
	} {
		for _, family := range []source.Family{source.FamilyNumber, source.FamilyDatetime, source.FamilyRowversion} {
			if got := overlap(t, written).Fits(family); got != (family == fits) {
				t.Errorf("%s fits a %s: %t", written, family, got)
			}
		}
	}
}

// A value less an overlap is exact, written as the value is, and never below
// the least value the column's type can hold, which the source could not
// compare with.
func TestAValueLessAnOverlap(t *testing.T) {
	const at = "2026-12-20 10:00:00.123456"
	for _, c := range []struct {
		column               source.Column
		value, overlap, want string
	}{
		{source.Column{Type: "int"}, "1204000", "1000", "1203000"},
		{source.Column{Type: "int"}, "-5", "100", "-105"},
		{source.Column{Type: "int"}, "50", "100", "-50"},
		{source.Column{Type: "bigint"}, "9223372036854775807", "7", "9223372036854775800"},
		{source.Column{Type: "decimal", Precision: 38, Scale: 10}, "1234567890123456789012345678.0000000001", "8", "1234567890123456789012345670.0000000001"},
		{source.Column{Type: "decimal", Precision: 9, Scale: 2}, "0.25", "1", "-0.75"},
		{source.Column{Type: "decimal", Precision: 9, Scale: 2}, "-1.51", "2", "-3.51"},
		{source.Column{Type: "money"}, "922337203685477.5806", "999999", "922337202685478.5806"},
		// The least value of each type.
		{source.Column{Type: "tinyint"}, "7", "100", "0"},
		{source.Column{Type: "smallint"}, "-32760", "100", "-32768"},
		{source.Column{Type: "int"}, "-2147483640", "100", "-2147483648"},
		{source.Column{Type: "bigint"}, "-9223372036854775800", "100", "-9223372036854775808"},
		{source.Column{Type: "decimal", Precision: 3}, "5", "999999", "-999"},
		{source.Column{Type: "numeric", Precision: 5, Scale: 2}, "5.00", "999999", "-999.99"},
		{source.Column{Type: "money"}, "-922337203685477.0000", "5", "-922337203685477.5808"},
		{source.Column{Type: "smallmoney"}, "1.2345", "999999", "-214748.3648"},

		{source.Column{Type: "datetime2", Scale: 6}, at, "2 hours", "2026-12-20 08:00:00.123456"},
		{source.Column{Type: "datetime2", Scale: 6}, at, "90 minutes", "2026-12-20 08:30:00.123456"},
		{source.Column{Type: "datetime2", Scale: 6}, "2028-03-01 10:00:00.000000", "1 day", "2028-02-29 10:00:00.000000"},
		{source.Column{Type: "datetime"}, "2026-12-20 00:30:00.003333", "1 hour", "2026-12-19 23:30:00.003333"},
		{source.Column{Type: "smalldatetime"}, "2026-01-01 00:00:00.000000", "1 minute", "2025-12-31 23:59:00.000000"},
		// A date holds no time, so the read starts at the start of the day.
		{source.Column{Type: "date"}, "2026-12-20 00:00:00.000000", "2 days", "2026-12-18 00:00:00.000000"},
		{source.Column{Type: "date"}, "2026-12-20 00:00:00.000000", "1 minute", "2026-12-19 00:00:00.000000"},
		{source.Column{Type: "date"}, "2026-12-20 00:00:00.000000", "25 hours", "2026-12-18 00:00:00.000000"},
		{source.Column{Type: "date"}, "2026-12-20 00:00:00.000000", "999999 days", "0001-01-01 00:00:00.000000"},
		{source.Column{Type: "datetime2", Scale: 7}, at, "999999 days", "0001-01-01 00:00:00.000000"},
		{source.Column{Type: "datetime"}, at, "999999 days", "1753-01-01 00:00:00.000000"},
		{source.Column{Type: "smalldatetime"}, "2026-01-01 00:00:00.000000", "50000 days", "1900-01-01 00:00:00.000000"},
	} {
		if got := source.SQLServerLess(c.column, c.value, overlap(t, c.overlap)); got != c.want {
			t.Errorf("SQL Server %s: %s less %s is %s, want %s", c.column.Type, c.value, c.overlap, got, c.want)
		}
	}
	for _, c := range []struct {
		column               source.Column
		value, overlap, want string
	}{
		{source.Column{Type: "NUMBER", Precision: 10}, "-5", "100", "-105"},
		{source.Column{Type: "NUMBER", Precision: 10, Scale: 2}, "5.25", "7", "-1.75"},
		{source.Column{Type: "NUMBER", Precision: 10, Scale: -2}, "1200", "100", "1100"},
		{source.Column{Type: "NUMBER", Unconstrained: true}, "2.0000000001", "3", "-0.9999999999"},
		{source.Column{Type: "NUMBER", Scale: 3}, "2.125", "1", "1.125"},
		{source.Column{Type: "NUMBER", Precision: 3}, "5", "999999", "-999"},
		{source.Column{Type: "NUMBER", Precision: 3, Scale: -2}, "500", "999999", "-99900"},
		// 38 digits and no more: Oracle rounds a longer number.
		{source.Column{Type: "NUMBER", Precision: 38}, "-99999999999999999999999999999999999998", "5", "-99999999999999999999999999999999999999"},
		{source.Column{Type: "NUMBER"}, "-99999999999999999999999999999999999998", "5", "-99999999999999999999999999999999999999"},
		// A DATE of Oracle holds a time.
		{source.Column{Type: "DATE"}, "2026-12-20 00:30:00.000000", "1 hour", "2026-12-19 23:30:00.000000"},
		{source.Column{Type: "TIMESTAMP(9)"}, at, "2 days", "2026-12-18 10:00:00.123456"},
		{source.Column{Type: "DATE"}, "2026-12-20 00:30:00.000000", "999999 days", "0001-01-01 00:00:00.000000"},
	} {
		if got := source.OracleLess(c.column, c.value, overlap(t, c.overlap)); got != c.want {
			t.Errorf("Oracle %s: %s less %s is %s, want %s", c.column.Type, c.value, c.overlap, got, c.want)
		}
	}
	// None takes nothing off.
	if got := source.SQLServerLess(source.Column{Type: "timestamp"}, "00000000000007D1", source.Overlap{}); got != "00000000000007D1" {
		t.Errorf("a rowversion less no overlap is %s", got)
	}
}
