package conversion_test

// What did not fit, when the rows of one column are converted on several
// goroutines (#430): each converts a batch of the file's rows on a column of
// its own, and what did not fit in each batch is put together in the order
// of the file.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/conversion"
)

func TestTheMisfitsOfBatchesConvertedApartAreReportedInTheOrderOfTheFile(t *testing.T) {
	whole := column(t, "int")
	// Three batches of 40 records each, converted last batch first, each on
	// a column of its own.
	const records = 40
	taken := make([]conversion.Misfits, 3)
	for _, batch := range []int{2, 0, 1} {
		c := whole.Another()
		c.From("2026/orders.csv")
		for i := range records {
			record := int64(batch*records + i + 1)
			c.Field([]byte(fmt.Sprintf("x%d", record)), conversion.Place{Record: record})
		}
		taken[batch] = c.TakeMisfits()
		if count, first := c.Misfits(); count != 0 || len(first) != 0 {
			t.Fatalf("a column whose misfits were taken still holds %d, %+v", count, first)
		}
	}
	for _, m := range taken {
		if m.Count != records || len(m.First) != conversion.Kept {
			t.Fatalf("a batch gave %d misfits and kept %d", m.Count, len(m.First))
		}
		whole.AddMisfits(m)
	}
	count, first := whole.Misfits()
	if count != 3*records || len(first) != conversion.Kept {
		t.Fatalf("%d misfits, %d kept", count, len(first))
	}
	for i, m := range first {
		if m.Place.Record != int64(i+1) || m.File != "2026/orders.csv" {
			t.Errorf("misfit %d is of %s, %s; want record %d", i, m.File, m.Place, i+1)
		}
	}
	want := `units: 120 values do not fit int. 2026/orders.csv, record 1: "x1" is not a number`
	if got := whole.Report("units"); !strings.HasPrefix(got, want) || !strings.HasSuffix(got, "; and 115 more.") {
		t.Errorf("the report is\n%s\nwant it to start\n%s\nand to end with the 115 more", got, want)
	}
}

func TestAnotherColumnConvertsAsTheFirstDoesAndSharesNothingWithIt(t *testing.T) {
	first := column(t, "decimal(9,2)")
	first.Field([]byte("1.5"), conversion.Place{Record: 1})
	other := first.Another()
	if other.Len() != 0 || other.Type() != "decimal(9,2)" {
		t.Fatalf("another column holds %d rows of %s", other.Len(), other.Type())
	}
	other.Field([]byte("2.25"), conversion.Place{Record: 1})
	other.Field([]byte("x"), conversion.Place{Record: 2})
	if at(first, 0) != "1.50" || first.Len() != 1 || at(other, 0) != "2.25" {
		t.Errorf("the first holds %d rows, %s; the other %s", first.Len(), at(first, 0), at(other, 0))
	}
	if count, _ := first.Misfits(); count != 0 {
		t.Errorf("the first column was given %d of the other's misfits", count)
	}
}
