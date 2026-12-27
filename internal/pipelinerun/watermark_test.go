package pipelinerun

import (
	"context"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/source"
)

// The watermark is the greatest value of the staged column, written in full.
// A NULL is never it, nor is a date past the limit, and both are counted.
func TestTheGreatestValueOfAStagedColumn(t *testing.T) {
	limit := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		query         string
		family        source.Family
		scale         int
		want          string
		without, past int64
	}{
		"whole numbers":    {"SELECT unnest([9, 10, -3, NULL])::INTEGER AS c", source.FamilyNumber, 0, "10", 1, 0},
		"a wide decimal":   {"SELECT unnest(['12345678901234567890123456.0000000001', '7'])::DECIMAL(38,10) AS c", source.FamilyNumber, 10, "12345678901234567890123456.0000000001", 0, 0},
		"negative numbers": {"SELECT unnest([-1.50, -20])::DECIMAL(9,2) AS c", source.FamilyNumber, 2, "-1.50", 0, 0},
		// DuckDB leaves out the 0 before the point where a type has no digit
		// there, and a watermark never does.
		"only decimal places":          {"SELECT unnest([0.5, 0.25])::DECIMAL(5,5) AS c", source.FamilyNumber, 5, "0.50000", 0, 0},
		"negative decimal places":      {"SELECT unnest([-0.5, -0.75])::DECIMAL(5,5) AS c", source.FamilyNumber, 5, "-0.50000", 0, 0},
		"zero with only places":        {"SELECT unnest([0, -0.75])::DECIMAL(5,5) AS c", source.FamilyNumber, 5, "0.00000", 0, 0},
		"decimal places, held as text": {"SELECT unnest(['0.5', '0.25']) AS c", source.FamilyNumber, 40, "0.50000000000000000000000000000000000000", 0, 0},
		"numbers as text":              {"SELECT unnest(['9', '10', NULL]) AS c", source.FamilyNumber, -5, "10", 1, 0},
		"dates":                        {"SELECT unnest(['2026-12-20', '2062-01-01', NULL, '2026-12-21'])::DATE AS c", source.FamilyDatetime, 0, "2026-12-21 00:00:00.000000", 1, 1},
		"microseconds":                 {"SELECT unnest(['2026-12-20 10:00:00.003333', '2026-12-20 10:00:00'])::TIMESTAMP AS c", source.FamilyDatetime, 3, "2026-12-20 10:00:00.003333", 0, 0},
		"at the limit":                 {"SELECT unnest(['2026-12-21 10:00:00', '2026-12-21 10:00:00.000001'])::TIMESTAMP AS c", source.FamilyDatetime, 6, "2026-12-21 10:00:00.000000", 0, 1},
		"an early year":                {"SELECT '0033-04-03 15:00:00'::TIMESTAMP AS c", source.FamilyDatetime, 0, "0033-04-03 15:00:00.000000", 0, 0},
		"nine digits as text": {"SELECT unnest([' 2026-12-20 10:00:00.123456789', ' 2026-12-20 10:00:00.123456', '-0044-03-15 00:00:00.000000000', ' 9999-12-31 00:00:00.000000000']) AS c",
			source.FamilyDatetime, 9, "2026-12-20 10:00:00.123456", 0, 1},
		"rowversions":    {"SELECT unnest(['\\x00\\x00\\x00\\x00\\x00\\x00\\x07\\xD1'::BLOB, '\\x00\\x00\\x00\\x00\\x00\\x00\\x08\\x00'::BLOB]) AS c", source.FamilyRowversion, 0, "0000000000000800", 0, 0},
		"no row":         {"SELECT 1 AS c WHERE false", source.FamilyNumber, 0, "none", 0, 0},
		"no usable date": {"SELECT unnest([NULL, '2062-01-01'])::DATE AS c", source.FamilyDatetime, 0, "none", 1, 1},
	} {
		t.Run(name, func(t *testing.T) {
			db := staged(t, c.query)
			got, without, past, err := greatestValue(context.Background(), db, "stage", source.Column{Name: "c", Scale: c.scale}, c.family, limit, "true")
			if err != nil {
				t.Fatal(err)
			}
			value := "none"
			if got != nil {
				value = *got
				document, err := source.Watermark{Column: "c", Family: c.family, Value: got}.Document()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := source.ReadWatermark(source.WatermarkFormat, document); err != nil {
					t.Errorf("the value cannot be read back: %v", err)
				}
			}
			if value != c.want || without != c.without || past != c.past {
				t.Errorf("got %s with %d without a value and %d past the limit, want %s, %d and %d", value, without, past, c.want, c.without, c.past)
			}
		})
	}
}
