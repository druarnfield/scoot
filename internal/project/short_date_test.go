package project_test

// short_date, on a text column of a workbook or once in the excel block
// (file sources spec #394, sections 7 and 12; ADR 0029): how the built-in
// number formats 14 and 22, the system's short date, are shown.

import (
	"testing"
)

func TestShortDateIsGivenOnATextColumnOfAWorkbookOrOnceInTheExcelBlock(t *testing.T) {
	text := replaced(t, branchSales, "  formats: [d/M/yyyy]\n", "  formats: [d/M/yyyy]\n  short_date: dd/MM/yyyy\n")
	text = replaced(t, text, "order_no: nvarchar(20)", "order_no: {type: nvarchar(20), short_date: d.M.yyyy}")
	sales := branchSalesPipeline(t, text)
	if got := sales.FileBlock().ShortDate; got != "dd/MM/yyyy" {
		t.Errorf("the block's short_date is %q", got)
	}
	columns := sales.FileColumns()
	if got := columns[0].Keys.ShortDate; got != "d.M.yyyy" {
		t.Errorf("order_no's short_date is %q", got)
	}
	if got := columns[2].Keys.ShortDate; got != "" {
		t.Errorf("channel gives no short_date, and has %q", got)
	}

	// It changes what a text column loads, so the hash of how the files are
	// read covers it, the block's and a column's.
	base := branchSalesPipeline(t, branchSales).ReadingSHA256()
	block := branchSalesPipeline(t, replaced(t, branchSales, "  formats: [d/M/yyyy]\n", "  formats: [d/M/yyyy]\n  short_date: dd/MM/yyyy\n")).ReadingSHA256()
	other := branchSalesPipeline(t, replaced(t, branchSales, "  formats: [d/M/yyyy]\n", "  formats: [d/M/yyyy]\n  short_date: MM/dd/yyyy\n")).ReadingSHA256()
	column := branchSalesPipeline(t, replaced(t, branchSales, "order_no: nvarchar(20)", "order_no: {type: nvarchar(20), short_date: dd/MM/yyyy}")).ReadingSHA256()
	if block == base || other == base || other == block || column == base || column == block {
		t.Errorf("the hash does not tell apart no short_date %s, the block's %s, another %s and a column's %s", base, block, other, column)
	}
}

func TestValidateRefusesAShortDateThatIsNotOneOrIsWhereNoneIsTaken(t *testing.T) {
	for name, tc := range map[string]struct {
		old, new string
		want     []string
	}{
		"letters of a time, in the block": {
			"  formats: [d/M/yyyy]\n", "  formats: [d/M/yyyy]\n  short_date: dd/mm/yyyy\n",
			[]string{`:12: short_date: "dd/mm/yyyy" holds a time (m), and the short date is a date and no more: a month is M`},
		},
		"no year": {
			"order_no: nvarchar(20)", "order_no: {type: nvarchar(20), short_date: dd/MM}",
			[]string{`:13: short_date: "dd/MM" holds part of a date, and a date needs a day (d or dd), a month and a year`},
		},
		"on a date column": {
			"order_date: {type: date, serials: false}", "order_date: {type: date, short_date: dd/MM/yyyy}",
			[]string{":14: short_date: only a text column takes short_date, and date is not one: a date column takes the cell whatever its format"},
		},
		"on a number column": {
			"units: int", "units: {type: int, short_date: dd/MM/yyyy}",
			[]string{":16: short_date: only a text column takes short_date, and int is not one"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			text := replaced(t, branchSales, tc.old, tc.new)
			want := make([]string, len(tc.want))
			for i, w := range tc.want {
				want[i] = shareOrdersPath + w
			}
			wantProblems(t, load(t, share("type: local\nroot: /mnt/sales\n", text)), want...)
		})
	}

	// A CSV file has no number format: neither its block nor its columns
	// take the key.
	onCSV := replaced(t, shareOrders, "units: int", "units: int\n  ref: {type: nvarchar(20), short_date: dd/MM/yyyy}")
	wantProblems(t, load(t, share("type: local\nroot: /mnt/sales\n", onCSV)),
		shareOrdersPath+":7: short_date: only a column of a workbook takes short_date: no value of a csv file is a stored number under a number format",
	)
	onTable := "source: erp\ntable: dbo.orders\ntarget: stg.keyed\nstrategy: full\ncolumns:\n  ref: {type: nvarchar(20), short_date: dd/MM/yyyy}\n"
	wantProblems(t, load(t, validProject().with(files{"pipelines/keyed.yaml": onTable})),
		"pipelines/keyed.yaml:6: short_date: only a column of a pipeline that reads data files takes short_date",
	)
}
