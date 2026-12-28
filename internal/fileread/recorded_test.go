package fileread_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

// A column that is not where its entry says is reported with what stands
// there. That is a value where the row is no header, so the text for scoot's
// records says only that something else does.
func TestWhatStandsInAColumnsPlaceIsNotInTheTextForScootsRecords(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Orders").Row(1, "Order No", "KX-7001").Row(2, "A-1", 5)
	listed := append(columns("order_no nvarchar(20)"), at(2, "units int"))
	for name, c := range map[string]struct {
		read fileread.Read
		says string
	}{
		"a CSV file": {fileread.Read{Format: "csv", Files: []fileread.DataFile{dataFile(t, "orders.csv", "Order No,KX-7001\nA-1,5\n")}, Columns: listed},
			"has no column units at column: 2 (which has another header): its header names 2 columns; "},
		"a workbook": {fileread.Read{Format: "excel", Files: []fileread.DataFile{bookFile(t, "orders.xlsx", b)}, Columns: listed},
			"has no column units at column: B (which has another header) in its header, row 1; "},
	} {
		_, err := c.read.Into(context.Background(), db, "refused")
		if err == nil || !strings.Contains(err.Error(), `which is headed "KX-7001"`) {
			t.Errorf("%s: the failure is %v, want it to show the header that stands there", name, err)
			continue
		}
		var kept interface{ Recorded() string }
		if !errors.As(err, &kept) {
			t.Errorf("%s: the failure has no text for scoot's records: %v", name, err)
			continue
		}
		if got := kept.Recorded(); strings.Contains(got, "KX-7001") || !strings.Contains(got, c.says) {
			t.Errorf("%s: the text for scoot's records is\n  %s\nwant it to say\n  %s", name, got, c.says)
		}
	}
}
