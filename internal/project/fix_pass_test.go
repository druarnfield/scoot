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

// serials and short_date say how a workbook's stored number is read, and a
// Parquet file has none: the keys would change nothing a run reads, and
// would still change the hash of how the files are read.
func TestAParquetColumnTakesNeitherSerialsNorShortDate(t *testing.T) {
	const local = "type: local\nroot: /mnt/sales\n"
	wantProblems(t, load(t, share(local, shareEvents+"columns:\n  day: {type: date, serials: true}\n  seen: {type: nvarchar(20), short_date: d/M/yyyy}\n")),
		"pipelines/orders.yaml:7: serials: only a column of a workbook takes serials: no value of a parquet file is a stored number",
		"pipelines/orders.yaml:8: short_date: only a column of a workbook takes short_date",
	)
}

// encoding: windows-1252 is the fourth encoding of a CSV file (entry 2 of
// the owner's rulings): what Excel on Windows saves one in.
func TestTheCSVBlockTakesWindows1252AsAnEncoding(t *testing.T) {
	wantProblems(t, load(t, share(localShare, withCSV("  encoding: windows-1252\n", "  order_no: nvarchar(20)\n"))))
	wantProblems(t, load(t, share(localShare, withCSV("  encoding: cp1252\n", "  order_no: nvarchar(20)\n"))),
		`pipelines/orders.yaml:5: encoding: "cp1252" is not an encoding scoot reads; it is utf-8, utf-16, latin-1 or windows-1252`)
}
