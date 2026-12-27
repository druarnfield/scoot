package project_test

// The excel block and the keys of a column of a workbook in a pipeline file
// (file sources spec #394, sections 4, 7, 10 and 18), as far as they are
// built: which sheet, which rows count, and the columns by header name.

import (
	"reflect"
	"testing"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/project"
)

const branchSales = `source: sales_share
files: 2026/branch-sales-11.xlsx
format: excel
excel:
  sheet: Sales ???-??
  every_row_has: [order_no, units]
  drop_rows: [Total *, Subtotal]
  ends_at: All shops
  null_words: ["-", "#N/A"]
  thousands_mark: ","
  formats: [d/M/yyyy]
columns:
  order_no: nvarchar(20)
  order_date: {type: date, serials: false}
  channel: {type: nvarchar(20), optional: true}
  units: int
  net_sales: {type: "decimal(18,2)", nullable: false}
target: stg.branch_sales
strategy: full
`

func branchSalesPipeline(t *testing.T, text string) *project.Pipeline {
	t.Helper()
	loaded := load(t, share("type: local\nroot: /mnt/sales\n", text))
	wantProblems(t, loaded)
	for _, p := range loaded.Project.Pipelines {
		if p.Name == "orders" {
			return p
		}
	}
	t.Fatal("the pipeline was not loaded")
	return nil
}

func TestAPipelineDeclaresTheSheetTableItReadsFromAWorkbook(t *testing.T) {
	sales := branchSalesPipeline(t, branchSales)
	wantSheet := project.SheetTable{
		Sheet: "Sales ???-??", EveryRowHas: []string{"order_no", "units"}, DropRows: []string{"Total *", "Subtotal"}, EndsAt: "All shops",
	}
	if got := sales.SheetTable(); !reflect.DeepEqual(got, wantSheet) {
		t.Errorf("SheetTable = %+v, want %+v", got, wantSheet)
	}
	wantBlock := conversion.Block{ThousandsMark: ",", Formats: []string{"d/M/yyyy"}, NullWords: []string{"-", "#N/A"}}
	if got := sales.FileBlock(); !reflect.DeepEqual(got, wantBlock) {
		t.Errorf("FileBlock = %+v, want %+v", got, wantBlock)
	}
	want := []project.FileColumn{
		{Name: "order_no", Type: "nvarchar(20)", Nullable: true},
		{Name: "order_date", Type: "date", Nullable: true, Keys: conversion.Keys{NoSerials: true}},
		{Name: "channel", Type: "nvarchar(20)", Nullable: true, Optional: true},
		{Name: "units", Type: "int", Nullable: true},
		{Name: "net_sales", Type: "decimal(18,2)", Nullable: false},
	}
	if got := sales.FileColumns(); !reflect.DeepEqual(got, want) {
		t.Errorf("FileColumns =\n  %+v\nwant\n  %+v", got, want)
	}

	// The least a block can say.
	least := "source: sales_share\nfiles: customers.xlsx\nformat: excel\nexcel:\n  every_row_has: [name]\n  ends_at_blank_row: true\n" +
		"columns:\n  name: nvarchar(60)\ntarget: stg.customers\nstrategy: full\n"
	if got, want := branchSalesPipeline(t, least).SheetTable(), (project.SheetTable{EveryRowHas: []string{"name"}, EndsAtBlankRow: true}); !reflect.DeepEqual(got, want) {
		t.Errorf("SheetTable = %+v, want %+v", got, want)
	}
	// serials: true is what a column has with nothing said.
	said := replaced(t, branchSales, "serials: false", "serials: true")
	if keys := branchSalesPipeline(t, said).FileColumns()[1].Keys; keys.NoSerials {
		t.Error("serials: true was read as serials: false")
	}
}

func TestValidateRefusesAnExcelBlockThatCannotBeRead(t *testing.T) {
	for name, tc := range map[string]struct {
		old, new string
		want     []string
	}{
		"no excel block": {
			"excel:\n  sheet: Sales ???-??\n  every_row_has: [order_no, units]\n  drop_rows: [Total *, Subtotal]\n  ends_at: All shops\n  null_words: [\"-\", \"#N/A\"]\n  thousands_mark: \",\"\n  formats: [d/M/yyyy]\n", "",
			[]string{":3: format: excel needs an excel block, which says with every_row_has the columns every row of data holds"},
		},
		"no every_row_has": {
			"  every_row_has: [order_no, units]\n", "",
			[]string{`:5: excel: missing required key "every_row_has"`},
		},
		"an empty every_row_has": {
			"every_row_has: [order_no, units]", "every_row_has: []",
			[]string{":6: every_row_has: at least one column is needed: without one a total row would load as data"},
		},
		"every_row_has names no column": {
			"every_row_has: [order_no, units]", "every_row_has: [order_no, Units, shop]",
			[]string{":6: every_row_has: shop is not a column the pipeline lists"},
		},
		"every_row_has names an optional column": {
			"every_row_has: [order_no, units]", "every_row_has: [channel]",
			[]string{":6: every_row_has: channel is optional, so a workbook may lack it, and every row would then fail"},
		},
		"an empty text of drop_rows": {
			"drop_rows: [Total *, Subtotal]", `drop_rows: [Total *, " "]`,
			[]string{":7: drop_rows: a text cannot be empty: a blank row is dropped unasked"},
		},
		"an empty ends_at": {
			"ends_at: All shops", `ends_at: ""`,
			[]string{":8: ends_at: the text cannot be empty: ends_at_blank_row: true ends the table at the first blank row"},
		},
		"ends_at and ends_at_blank_row": {
			"ends_at: All shops", "ends_at: All shops\n  ends_at_blank_row: true",
			[]string{":9: ends_at_blank_row: the table ends at ends_at or at the first blank row, not both"},
		},
		"an empty sheet": {
			"sheet: Sales ???-??", `sheet: ""`,
			[]string{":5: sheet: a sheet's name or pattern cannot be empty: leave the key out to read the one sheet of a workbook that has one"},
		},
		"an empty null word": {
			`null_words: ["-", "#N/A"]`, `null_words: ["-", ""]`,
			[]string{":9: null_words: a null word cannot be empty text"},
		},
		"a mark that is not one": {
			`thousands_mark: ","`, `thousands_mark: ".."`,
			[]string{`:10: thousands_mark: a mark is one character, and ".." is 2`},
		},
		"a csv block beside it": {
			"columns:\n", "csv:\n  null_words: [x]\ncolumns:\n",
			[]string{":13: csv: is the block of format: csv, and this pipeline's format is excel"},
		},
		"a column with no type": {
			"units: int", "units: {nullable: false}",
			[]string{":16: units: a column of a excel file needs a type"},
		},
		"binary": {
			"units: int", "units: varbinary(8)",
			[]string{":16: type: varbinary(8) is in no family of types a excel value is read as"},
		},
		"serials on a column that is no date": {
			"units: int", "units: {type: int, serials: false}",
			[]string{":16: serials: only a date or a time takes serials, and int is not one"},
		},
		"a header or a place for a column, which are the next ticket's": {
			"units: int", "units: {type: int, header: [Qty, Units], column: 4}",
			[]string{":16: header: is not yet built for a workbook…found by its header's name", ":16: column: is not yet built for a workbook"},
		},
		"a key that is the next ticket's": {
			"  ends_at: All shops\n", "  ends_at: All shops\n  header_rows: 2\n",
			[]string{`:9: unknown key "header_rows"`},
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
}

func TestOnlyAnExcelPipelineTakesTheExcelBlockAndItsColumnKeys(t *testing.T) {
	onCSV := replaced(t, shareOrders, "columns:\n", "excel:\n  every_row_has: [units]\ncolumns:\n")
	onCSV = replaced(t, onCSV, "units: int", "units: {type: int, optional: true}\n  placed: {type: date, serials: false}")
	wantProblems(t, load(t, share("type: local\nroot: /mnt/sales\n", onCSV)),
		shareOrdersPath+":5: excel: is the block of format: excel, and this pipeline's format is csv",
		shareOrdersPath+":9: serials: only a column of a workbook takes serials: no value of a csv file is a stored number",
	)
	onTable := "source: erp\ntable: dbo.orders\ntarget: stg.keyed\nstrategy: full\nexcel:\n  every_row_has: [amount]\ncolumns:\n  amount: {type: \"decimal(18,2)\", optional: true}\n  placed: {nullable: false, serials: false}\n"
	wantProblems(t, load(t, validProject().with(files{"pipelines/keyed.yaml": onTable})),
		"pipelines/keyed.yaml:6: excel: only a pipeline that gives files takes excel",
		"pipelines/keyed.yaml:8: optional: only a pipeline that reads data files takes optional",
		"pipelines/keyed.yaml:9: serials: only a column of a pipeline that reads data files takes serials",
	)
}

// The hash of how files are read covers what the excel block says of the
// sheet and its rows, and what a column says of how it is found and read.
func TestTheHashOfHowFilesAreReadCoversTheExcelBlock(t *testing.T) {
	hash := func(text string) string { return branchSalesPipeline(t, text).ReadingSHA256() }
	base := hash(branchSales)
	if again := hash(branchSales); again != base {
		t.Fatal("the hash differs from one load to the next")
	}
	for name, change := range map[string][2]string{
		"the sheet":            {"sheet: Sales ???-??", "sheet: Sales*"},
		"every_row_has":        {"every_row_has: [order_no, units]", "every_row_has: [order_no]"},
		"drop_rows":            {"drop_rows: [Total *, Subtotal]", "drop_rows: [Total *]"},
		"ends_at":              {"ends_at: All shops", "ends_at: Grand total"},
		"the end at a blank":   {"ends_at: All shops", "ends_at_blank_row: true"},
		"a null word":          {`null_words: ["-", "#N/A"]`, `null_words: ["-"]`},
		"a mark of the block":  {`thousands_mark: ","`, `thousands_mark: " "`},
		"a format":             {"formats: [d/M/yyyy]", "formats: [M/d/yyyy]"},
		"serials":              {"serials: false", "serials: true"},
		"an optional column":   {"optional: true", "optional: false"},
		"a column's own key":   {"units: int", `units: {type: int, thousands_mark: " "}`},
		"a column's own words": {"order_no: nvarchar(20)", "order_no: nvarchar(20)\n  paid: {type: bit, yes: [ja], no: [nein]}"},
	} {
		if got := hash(replaced(t, branchSales, change[0], change[1])); got == base {
			t.Errorf("%s changed and the hash did not", name)
		}
	}
}
