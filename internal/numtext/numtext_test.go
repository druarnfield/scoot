package numtext_test

import (
	"testing"

	"github.com/druarnfield/scoot/internal/numtext"
)

func TestANumberIsGroupedInThreesAndCountedWithItsNoun(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 999: "999", 1000: "1,000", 1204000: "1,204,000", -1234: "-1,234", -100: "-100"} {
		if got := numtext.Grouped(n); got != want {
			t.Errorf("Grouped(%d) = %s, want %s", n, got, want)
		}
	}
	for n, want := range map[int]string{0: "0 rows", 1: "1 row", 2: "2 rows", 51200: "51,200 rows"} {
		if got := numtext.Count(n, "row"); got != want {
			t.Errorf("Count(%d) = %s, want %s", n, got, want)
		}
	}
}

func TestAWatermarkIsShownWithoutTheZerosThatSayNothing(t *testing.T) {
	for value, want := range map[string]string{
		"2026-12-20 10:00:00.000000": "2026-12-20 10:00",
		"2026-12-20 00:00:00.000000": "2026-12-20 00:00",
		"2026-12-20 10:00:30.000000": "2026-12-20 10:00:30",
		"2026-12-20 10:00:00.120000": "2026-12-20 10:00:00.12",
		"1204000":                    "1204000",
		"-12.500":                    "-12.500",
		"00000000000007D1":           "00000000000007D1",
	} {
		if got := numtext.Watermark(value); got != want {
			t.Errorf("Watermark(%s) = %s, want %s", value, got, want)
		}
	}
}

// How late a row was reads as a time where the watermark is a date and time,
// and as the number it is otherwise.
func TestHowFarBelowAWatermark(t *testing.T) {
	const moment = "2026-12-20 10:00:00.000000"
	for _, c := range []struct {
		by        float64
		watermark string
		want      string
	}{
		{72000, moment, "20h0m"},
		{5400, moment, "1h30m"},
		{3601, moment, "1h0m1s"},
		{180000.25, moment, "50h0m"},
		{86399935200, moment, "23999982h0m"},
		{300, moment, "5m"},
		{330.5, moment, "5m30s"},
		{60, moment, "1m"},
		{30, moment, "30s"},
		{10, moment, "10s"},
		{0.003, moment, "0.003s"},
		{72000, "1090", "72000"},
		{0.0001, "-3.50", "0.0001"},
		{999999.25, "3", "999999.25"},
	} {
		if got := numtext.Behind(c.by, c.watermark); got != c.want {
			t.Errorf("%v below %s: %s, want %s", c.by, c.watermark, got, c.want)
		}
	}
}
