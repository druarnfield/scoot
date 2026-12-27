package conversion_test

// What a preview shows of a value: what it became, as text, and what of it
// was lost on the way (file sources spec #394, section 22).

import (
	"testing"

	"github.com/druarnfield/scoot/internal/conversion"
)

func TestAValueIsWrittenAsItsTypeHoldsItAndSaysWhatWasLost(t *testing.T) {
	const kept, rounded, dropped = conversion.NothingLost, conversion.Rounded, conversion.TimeDropped
	percent := conversion.Keys{Percent: true}
	hours := conversion.Keys{Duration: "hours"}
	for _, c := range []struct {
		typ, in, want string
		lost          conversion.Loss
		keys          conversion.Keys
	}{
		{"int", " 007 ", "7", kept, conversion.Keys{}},
		{"bigint", "-9223372036854775808", "-9223372036854775808", kept, conversion.Keys{}},
		{"decimal(9,2)", "1204.5", "1204.50", kept, conversion.Keys{}},
		{"decimal(9,2)", "1.500", "1.50", kept, conversion.Keys{}},
		{"decimal(9,2)", "0.005", "0.01", rounded, conversion.Keys{}},
		{"decimal(9,2)", "-0.004", "0.00", rounded, conversion.Keys{}},
		{"decimal(9,2)", "-0.05", "-0.05", kept, conversion.Keys{}},
		{"decimal(9,0)", "12.0", "12", kept, conversion.Keys{}},
		{"decimal(9,2)", "1e-1000000", "0.00", rounded, conversion.Keys{}},
		{"decimal(38,2)", "123456789012345678901234567890123456.78", "123456789012345678901234567890123456.78", kept, conversion.Keys{}},
		{"decimal(38,2)", "-123456789012345678901234567890123456.785", "-123456789012345678901234567890123456.79", rounded, conversion.Keys{}},
		{"decimal(38,0)", "1.00000000000000000000000000000000000000001", "1", rounded, conversion.Keys{}},
		{"decimal(9,4)", "15%", "0.1500", kept, percent},
		{"decimal(9,2)", "15.55%", "0.16", rounded, percent},
		{"decimal(9,2)", "1:30", "1.50", kept, hours},
		{"decimal(9,2)", "1:20", "1.33", rounded, hours},
		{"money", "12.3456", "12.3456", kept, conversion.Keys{}},
		{"money", "12.34567", "12.3457", rounded, conversion.Keys{}},
		{"float", "0.1", "0.1", kept, conversion.Keys{}},
		{"float", "1e300", "1e+300", kept, conversion.Keys{}},
		{"float", "0.12345678901234567891", "0.12345678901234568", rounded, conversion.Keys{}},
		{"float", "9007199254740993", "9.007199254740992e+15", rounded, conversion.Keys{}},
		{"real", "0.1", "0.1", kept, conversion.Keys{}},
		{"real", "0.123456789", "0.12345679", rounded, conversion.Keys{}},
		{"bit", "Yes", "1", kept, conversion.Keys{}},
		{"bit", "n", "0", kept, conversion.Keys{}},
		{"date", "2026-11-03", "2026-11-03", kept, conversion.Keys{}},
		{"date", "2026-11-03 14:05:00", "2026-11-03", dropped, conversion.Keys{}},
		{"date", "2026-11-03 14:05", "2026-11-03", dropped, conversion.Keys{Formats: []string{"d/M/yyyy"}}},
		{"date", "3/11/2026 2:05 pm", "2026-11-03", dropped, conversion.Keys{Formats: []string{"d/M/yyyy h:mm tt"}}},
		{"date", "2026-11-03 00:00:00", "2026-11-03", kept, conversion.Keys{}},
		{"date", "2026-11-03 00:00:00.0000001", "2026-11-03", dropped, conversion.Keys{}},
		{"date", "0001-01-01", "0001-01-01", kept, conversion.Keys{}},
		{"datetime2(3)", "2026-11-03T14:05:00.125Z", "2026-11-03 14:05:00.125", kept, conversion.Keys{}},
		{"datetime2(0)", "2026-11-03 14:05:00.5", "2026-11-03 14:05:01", rounded, conversion.Keys{}},
		{"datetime2(6)", "2026-11-03 14:05:00.123456", "2026-11-03 14:05:00.123456", kept, conversion.Keys{}},
		{"datetime2(6)", "2026-11-03 14:05:00.1234567", "2026-11-03 14:05:00.123456", rounded, conversion.Keys{}},
		{"datetime2(3)", "1969-12-31 23:59:59.25", "1969-12-31 23:59:59.250", kept, conversion.Keys{}},
		{"datetime", "2026-11-03 14:05:00.123", "2026-11-03 14:05:00.123", kept, conversion.Keys{}},
		{"datetime", "2026-11-03 14:05:00.124", "2026-11-03 14:05:00.123", rounded, conversion.Keys{}},
		{"smalldatetime", "2026-11-03 14:05:00", "2026-11-03 14:05:00", kept, conversion.Keys{}},
		{"smalldatetime", "2026-11-03 14:05:40", "2026-11-03 14:06:00", rounded, conversion.Keys{}},
		{"time(0)", "14:05", "14:05:00", kept, conversion.Keys{}},
		{"time(1)", "14:05:00.26", "14:05:00.3", rounded, conversion.Keys{}},
		{"nvarchar(20)", " a ", " a ", kept, conversion.Keys{}},
		{"nvarchar(20)", "   ", "", kept, conversion.Keys{}},
		{"uniqueidentifier", "0f8fad5b-d9cb-469f-a165-70867728950e", "0f8fad5b-d9cb-469f-a165-70867728950e", kept, conversion.Keys{}},
	} {
		col, err := conversion.NewColumn(conversion.Spec{Type: c.typ, Keys: c.keys})
		if err != nil {
			t.Fatalf("%s: %v", c.typ, err)
		}
		col.Field([]byte(c.in), conversion.Place{Record: 1})
		if col.IsNull(0) {
			t.Errorf("%q under %s is NULL: %s", c.in, c.typ, col.Report("c"))
			continue
		}
		if got, lost := col.Written(0), col.Lost(0, []byte(c.in)); got != c.want || lost != c.lost {
			t.Errorf("%q under %s became %q, lost %v; want %q, %v", c.in, c.typ, got, lost, c.want, c.lost)
		}
	}
}

// A column whose values are taken as written gives back the file's text to
// the byte, spaces alone included, and matches no null word.
func TestAColumnAsWrittenKeepsTheFilesText(t *testing.T) {
	col, err := conversion.NewColumn(conversion.Spec{Type: "nvarchar(max)", AsWritten: true})
	if err != nil {
		t.Fatal(err)
	}
	for row, in := range []string{"", "  ", " x\n", "n/a", "\u00a0"} {
		col.Field([]byte(in), conversion.Place{Record: 1})
		if got := string(col.Text(row)); col.IsNull(row) || got != in {
			t.Errorf("%q came back as %q", in, got)
		}
	}
}

// One value that did not fit is worded alone as the report words it.
func TestAMisfitIsWordedAloneAsInTheReport(t *testing.T) {
	col, err := conversion.NewColumn(conversion.Spec{Type: "decimal(9,2)", NotNull: true})
	if err != nil {
		t.Fatal(err)
	}
	col.From("orders.csv")
	col.Field([]byte("1,204.50"), conversion.Place{Record: 1})
	col.Absent(conversion.Place{Record: 2})
	_, first := col.Misfits()
	one, two := first[0].String(), first[1].String()
	if one != `"1,204.50" is not a number written as digits, with a sign before them, one point and an exponent at most; declare thousands_mark: ","` {
		t.Errorf("the first is worded %s", one)
	}
	if two != "there is no value, and the column is declared nullable: false" {
		t.Errorf("the second is worded %s", two)
	}
	if want := "net: 2 values do not fit decimal(9,2). orders.csv, record 1: " + one + ". orders.csv, record 2: " + two + "."; col.Report("net") != want {
		t.Errorf("the report is\n  %s\nwant\n  %s", col.Report("net"), want)
	}
}
