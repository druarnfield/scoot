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
