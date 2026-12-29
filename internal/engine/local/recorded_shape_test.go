package local_test

// What scoot's records keep of a data file that is not the shape its pipeline
// declares, or is damaged: neither the names in the row taken for a header,
// which are values where a file came without its header, nor the text of a
// damaged workbook's cell (file sources spec #394, section 20; the owner's
// decision of 29 December 2026).

import (
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

func TestTheNamesInARowTakenForAHeaderAreNotWrittenToScootsRecords(t *testing.T) {
	t.Parallel()
	t.Run("a CSV file that came without its header", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		s := newShare(t, f, "orders.csv")
		s.put(t, "orders.csv", "KX-7001,5,10.00,yes,2026-12-01,2026-12-01 08:00:00\nKX-7002,6,11.00,no,2026-12-01,2026-12-01 09:00:00\n")
		result, sink := s.run(t)
		textsNotRecorded(t, f, result, sink, engine.FailExtractFailed, []string{"KX-7001", "2026-12-01 08:00:00"}, []string{
			"the data file orders.csv has no column order_no, units, net,", "its header names 6 columns; the names are in the run's log, and are not kept in scoot's records",
		})
	})
	t.Run("a workbook's nearest row to a header", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		s := branchSales(t, f, "branch-sales.xlsx", "full")
		b := workbooktest.New()
		b.Sheet("Sales Dec-26").Row(2, "Order No", "Order Date", "KX-7001", "Paid").Row(3, "S-0009", "2026-12-01", 2.5, true)
		s.put(t, "branch-sales.xlsx", string(b.Bytes()))
		result, sink := s.run(t)
		textsNotRecorded(t, f, result, sink, engine.FailExtractFailed, []string{"KX-7001"}, []string{
			`the data file branch-sales.xlsx, sheet "Sales Dec-26", has no column units`,
			"the nearest row to one is row 2; the names are in the run's log, and are not kept in scoot's records",
		})
	})
}

func TestTheTextOfADamagedWorkbooksCellIsNotWrittenToScootsRecords(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := branchSales(t, f, "branch-sales.xlsx", "full")
	b := workbooktest.New()
	b.Sheet("Sales Dec-26").Row(2, "Order No", "Order Date", "Units", "Net Sales", "Paid").
		Row(3, "S-0009", "2026-12-01", workbooktest.Formatted{Number: "KX-7001", Format: "0"}, 2.5, true)
	s.put(t, "branch-sales.xlsx", string(b.Bytes()))
	result, sink := s.run(t)
	textsNotRecorded(t, f, result, sink, engine.FailExtractFailed, []string{"KX-7001"}, []string{
		"the data file branch-sales.xlsx could not be read", `sheet "Sales Dec-26"`, "cell C3",
		"a number cell that holds no number; its text is in the run's log, and is not kept in scoot's records",
	})
}
