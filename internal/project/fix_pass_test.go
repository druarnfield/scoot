package project_test

// Two checks validate did not make of a pipeline that reads Parquet files
// (the fix pass of spec #394).

import (
	"strings"
	"testing"
)

// The uses of a file column are checked whether columns is given or not:
// a name part is a file column of a pipeline that lists none.
func TestAParquetPipelineWithNoColumnsHasItsFileColumnsCheckedAllTheSame(t *testing.T) {
	const local = "type: local\nroot: /mnt/sales\n"
	merge := strings.NewReplacer("events-*", "events-{month}", "strategy: full", "strategy: merge\nkey: [id]\nwatermark: month").Replace(shareEvents)
	// With the name part given a type the same pipeline is valid.
	wantProblems(t, load(t, share(local, merge+"columns:\n  id:\n  month: int\n")))
	wantProblems(t, load(t, share(local, merge+"columns:\n  id:\n")), "pipelines/orders.yaml:7: watermark: month is a name part loaded as text")
	wantProblems(t, load(t, share(local, merge)), "pipelines/orders.yaml:7: watermark: month is a name part loaded as text")
}

// encoding: windows-1252 is the fourth encoding of a CSV file (entry 2 of
// the owner's rulings): what Excel on Windows saves one in.
func TestTheCSVBlockTakesWindows1252AsAnEncoding(t *testing.T) {
	wantProblems(t, load(t, share(localShare, withCSV("  encoding: windows-1252\n", "  order_no: nvarchar(20)\n"))))
	wantProblems(t, load(t, share(localShare, withCSV("  encoding: cp1252\n", "  order_no: nvarchar(20)\n"))),
		`pipelines/orders.yaml:5: encoding: "cp1252" is not an encoding scoot reads; it is utf-8, utf-16, latin-1 or windows-1252`)
}
