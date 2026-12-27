package project_test

// The layout keys of a messy sheet in a pipeline file (file sources spec
// #394, sections 5, 6, 10 and 18; issue #415): which sheets and where on
// them, how deep the header is, how a column is found, and the columns that
// do not come from one cell of the row.

import (
	"reflect"
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

const budgets = `source: sales_share
files: budgets-{year}.xlsx
format: excel
excel:
  sheets: Budget - {department}
  range: B:J
  header_rows: 2
  every_row_has: [item]
columns:
  centre: {type: nvarchar(10), right_of: "Cost centre:"}
  section: {type: nvarchar(30), heading_in: item, like: "* costs"}
  category: {type: nvarchar(30), fill_down: true}
  item: nvarchar(60)
  jan: {type: int, header: ["* / Jan", January], column: H}
  spare: {type: int, column: j}
  year: int
  department: {type: nvarchar(20), nullable: false}
  at_row: {from: row_number}
target: stg.budgets
strategy: full
`

func TestAPipelineDeclaresTheLayoutOfAMessySheet(t *testing.T) {
	p := branchSalesPipeline(t, budgets)
	wantSheet := project.SheetTable{Sheets: "Budget - {department}", Range: "B:J", HeaderRows: 2, EveryRowHas: []string{"item"}}
	if got := p.SheetTable(); !reflect.DeepEqual(got, wantSheet) {
		t.Errorf("SheetTable = %+v, want %+v", got, wantSheet)
	}
	want := []project.FileColumn{
		{Name: "centre", Type: "nvarchar(10)", Nullable: true, RightOf: "Cost centre:"},
		{Name: "section", Type: "nvarchar(30)", Nullable: true, HeadingIn: "item", Like: "* costs"},
		{Name: "category", Type: "nvarchar(30)", Nullable: true, FillDown: true},
		{Name: "item", Type: "nvarchar(60)", Nullable: true},
		{Name: "jan", Type: "int", Nullable: true, Header: []string{"* / Jan", "January"}, Position: 8},
		{Name: "spare", Type: "int", Nullable: true, Position: 10},
	}
	if got := p.FileColumns(); !reflect.DeepEqual(got, want) {
		t.Errorf("FileColumns =\n  %+v\nwant\n  %+v", got, want)
	}
	// A name part of the sheet pattern is a column of its own kind: it is
	// not one of the file pattern's, which decide which files are read.
	if got, want := p.NamePartColumns(), []project.NamePartColumn{{Name: "year", Type: "int", Nullable: true}}; !reflect.DeepEqual(got, want) {
		t.Errorf("NamePartColumns = %+v, want %+v", got, want)
	}
	if got, want := p.SheetPartColumns(), []project.NamePartColumn{{Name: "department", Type: "nvarchar(20)"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("SheetPartColumns = %+v, want %+v", got, want)
	}
	// One with no entry is text, as a name part of files is.
	unlisted := branchSalesPipeline(t, replaced(t, budgets, "  department: {type: nvarchar(20), nullable: false}\n", ""))
	if got, want := unlisted.SheetPartColumns(), []project.NamePartColumn{{Name: "department", Type: "nvarchar(450)", Nullable: true}}; !reflect.DeepEqual(got, want) {
		t.Errorf("SheetPartColumns = %+v, want %+v", got, want)
	}
	// header_rows: 0 is a sheet table with no header, every column by letter.
	headerless := "source: sales_share\nfiles: dump.xlsx\nformat: excel\nexcel:\n  header_rows: 0\n  every_row_has: [order_no]\n" +
		"columns:\n  order_no: {type: nvarchar(10), column: A}\n  units: {type: int, column: AB, optional: true}\ntarget: stg.dump\nstrategy: full\n"
	q := branchSalesPipeline(t, headerless)
	if got, want := q.SheetTable(), (project.SheetTable{NoHeader: true, EveryRowHas: []string{"order_no"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("SheetTable = %+v, want %+v", got, want)
	}
	if got := q.FileColumns(); got[0].Position != 1 || got[1].Position != 28 {
		t.Errorf("the letters A and AB were read as the columns %d and %d", got[0].Position, got[1].Position)
	}
}

func TestValidateRefusesALayoutThatCannotBeRead(t *testing.T) {
	for name, tc := range map[string]struct {
		old, new string
		want     []string
	}{
		"sheet beside sheets": {
			"  sheets: Budget - {department}\n", "  sheet: Lists\n  sheets: Budget - {department}\n",
			[]string{":6: sheets: the block takes sheet, for one sheet, or sheets, for every sheet that fits, not both"},
		},
		"a name part in sheet": {
			"  sheets: Budget - {department}\n", "  sheet: Budget - {department}\n",
			[]string{`:5: sheet: "Budget - {department}" holds a name part, and sheet reads one sheet…sheets reads every sheet that fits, and takes name parts`},
		},
		"a sheet pattern that cannot be read": {
			"sheets: Budget - {department}", "sheets: Budget - {department}{site}",
			[]string{":5: sheets: \"Budget - {department}{site}\" has nothing between the name parts department and site"},
		},
		"one name in files and in sheets": {
			"sheets: Budget - {department}", "sheets: Budget {year} - {department}",
			[]string{":5: sheets: the name part {year} is in files too: one name is used in files or in the sheet pattern, not both"},
		},
		"a key a name part of sheets does not take": {
			"department: {type: nvarchar(20), nullable: false}", "department: {type: nvarchar(20), header: Dept}",
			[]string{":17: header: department is a name part of sheets, and its entry takes type, format and nullable alone"},
		},
		"a name part of sheets as a watermark, as text": {
			"strategy: full", "strategy: merge\nkey: [item]\nwatermark: department",
			[]string{":22: watermark: department is a name part loaded as text"},
		},
		"two keys that say where to look": {
			"  range: B:J\n", "  range: B:J\n  named_range: Budget_Lines\n",
			[]string{":7: named_range: range already says where to look: the block takes one of excel_table, named_range and range"},
		},
		"an Excel table beside a sheet": {
			"  range: B:J\n", "  excel_table: Lines\n",
			[]string{":5: sheets: an Excel table's name is one in its whole workbook, so excel_table says which sheet is read: leave sheets out"},
		},
		"a range that is none": {
			"range: B:J", "range: B:4",
			[]string{`:6: range: "B:4" is not a range of a sheet: it is columns, as B:J, rows, as 4:20, or cells, as B4:J20`},
		},
		"a header too deep": {
			"header_rows: 2", "header_rows: 11",
			[]string{":7: header_rows: 11 is not how deep a header is: it is 1 to 10 rows, or 0 for a sheet table with no header"},
		},
		"a number for a workbook's column": {
			"column: H", "column: 8",
			[]string{":14: column: 8 is a number, and a workbook's column is found by its letter, as Excel names it: A for the first"},
		},
		"letters that name no column": {
			"column: j", "column: Total",
			[]string{`:15: column: "Total" is not a column's letter as Excel names one, from A to XFD`},
		},
		"a file column in every_row_has: a name part of files": {
			"every_row_has: [item]", "every_row_has: [item, year]",
			[]string{":8: every_row_has: year is a file column, a name part of files, and a rule about a sheet's rows looks at their cells"},
		},
		"a name part of sheets": {
			"every_row_has: [item]", "every_row_has: [item, Department]",
			[]string{":8: every_row_has: Department is a file column, a name part of sheets, and a rule about a sheet's rows looks at their cells"},
		},
		"a from column": {
			"every_row_has: [item]", "every_row_has: [at_row]",
			[]string{":8: every_row_has: at_row is a file column (from: row_number), and a rule about a sheet's rows looks at their cells"},
		},
		"a heading in every_row_has": {
			"every_row_has: [item]", "every_row_has: [section, centre]",
			[]string{
				":8: every_row_has: section is the heading above a block of rows (heading_in), which is no cell of a row",
				":8: every_row_has: centre is the cell beside a label above the table (right_of), which is no cell of a row",
			},
		},
		"a file column in heading_in": {
			"heading_in: item", "heading_in: year",
			[]string{":11: heading_in: year is a file column, a name part of files, and a rule about a sheet's rows looks at their cells"},
		},
		"a heading in a column that is not listed": {
			"heading_in: item", "heading_in: line",
			[]string{":11: heading_in: line is not a column the pipeline lists"},
		},
		"a heading in a heading": {
			"category: {type: nvarchar(30), fill_down: true}", "category: {type: nvarchar(30), heading_in: section}",
			[]string{":12: heading_in: section is the heading above a block of rows (heading_in), which is no cell of a row"},
		},
		"a heading in itself": {
			"heading_in: item", "heading_in: section",
			[]string{":11: heading_in: section cannot take the headings that stand in itself"},
		},
		"like with no heading_in": {
			"fill_down: true", `fill_down: true, like: "A*"`,
			[]string{":12: like: is the pattern a heading reads like, and goes with heading_in"},
		},
		"a heading that is found by a header too": {
			`heading_in: item, like: "* costs"`, `heading_in: item, header: Section, fill_down: true`,
			[]string{
				":11: header: section is the heading above a block of rows (heading_in), and takes no header",
				":11: fill_down: section is the heading above a block of rows (heading_in), and takes no fill_down",
			},
		},
		"a label that is found by a letter too": {
			`right_of: "Cost centre:"`, `right_of: "", column: C, optional: true`,
			[]string{
				":10: right_of: the label cannot be empty",
				":10: column: centre is the cell beside a label above the table (right_of), and takes no column",
				":10: optional: centre is the cell beside a label above the table (right_of), and takes no optional",
			},
		},
		"no header, and a column with no letter, a header or a label": {
			"header_rows: 2", "header_rows: 0",
			[]string{
				":10: right_of: header_rows: 0 says the sheet table has no header, so no row stands above the table for a label to be in",
				":12: category: header_rows: 0 reads every column by its letter, so it needs column:, its letter on the sheet",
				":13: item: header_rows: 0 reads every column by its letter, so it needs column:, its letter on the sheet",
				`:14: header: header_rows: 0 says the files have no header to find * / Jan or January by`,
			},
		},
		"every column by its letter, and a header to find": {
			"  category: {type: nvarchar(30), fill_down: true}\n  item: nvarchar(60)\n  jan: {type: int, header: [\"* / Jan\", January], column: H}\n", "  item: {type: nvarchar(60), column: C}\n",
			[]string{":10: columns: every column is found by its letter alone, so no row can be told to be the header: give one its header, or say header_rows: 0"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			text := replaced(t, budgets, tc.old, tc.new)
			want := make([]string, len(tc.want))
			for i, w := range tc.want {
				want[i] = shareOrdersPath + w
			}
			wantProblems(t, load(t, share("type: local\nroot: /mnt/sales\n", text)), want...)
		})
	}
}

func TestOnlyAWorkbooksColumnTakesTheKeysOfAColumnThatIsNoCellOfItsRow(t *testing.T) {
	onCSV := replaced(t, shareOrders, "units: int", "units: {type: int, fill_down: true}\n  shop: {type: nvarchar(20), heading_in: units, like: Shop *}\n  region: {type: nvarchar(20), right_of: Region}")
	wantProblems(t, load(t, share("type: local\nroot: /mnt/sales\n", onCSV)),
		shareOrdersPath+":6: fill_down: only a column of a workbook takes fill_down, and this pipeline's format is csv",
		shareOrdersPath+":7: heading_in: only a column of a workbook takes heading_in, and this pipeline's format is csv",
		shareOrdersPath+":7: like: only a column of a workbook takes like, and this pipeline's format is csv",
		shareOrdersPath+":8: right_of: only a column of a workbook takes right_of, and this pipeline's format is csv",
	)
	onTable := "source: erp\ntable: dbo.orders\ntarget: stg.keyed\nstrategy: full\ncolumns:\n  amount: {type: \"decimal(18,2)\", fill_down: true}\n"
	wantProblems(t, load(t, validProject().with(files{"pipelines/keyed.yaml": onTable})),
		"pipelines/keyed.yaml:6: fill_down: only a column of a pipeline that reads data files takes fill_down",
	)
}

func TestTheHashOfHowFilesAreReadCoversTheLayoutKeys(t *testing.T) {
	hash := func(text string) string { return branchSalesPipeline(t, text).ReadingSHA256() }
	base := hash(budgets)
	for name, change := range map[string][2]string{
		"the sheets":             {"sheets: Budget - {department}", "sheets: Budgets - {department}"},
		"the range":              {"range: B:J", "range: B:K"},
		"a named range":          {"range: B:J", "named_range: Lines"},
		"an Excel table":         {"  sheets: Budget - {department}\n  range: B:J", "  excel_table: Lines"},
		"how deep the header is": {"header_rows: 2", "header_rows: 3"},
		"no header":              {"  header_rows: 2\n", ""},
		"a letter":               {"column: H", "column: I"},
		"fill_down":              {", fill_down: true", ""},
		"heading_in":             {"heading_in: item", "heading_in: category"},
		"like":                   {`like: "* costs"`, `like: "*costs"`},
		"right_of":               {`right_of: "Cost centre:"`, `right_of: "Centre:"`},
		"a name part's type":     {"department: {type: nvarchar(20), nullable: false}", "department: {type: nvarchar(30), nullable: false}"},
	} {
		if got := hash(replaced(t, budgets, change[0], change[1])); got == base {
			t.Errorf("%s changed and the hash did not", name)
		}
	}
	// header_rows: 1 is what a block says with nothing said.
	plain := replaced(t, replaced(t, budgets, "  header_rows: 2\n", ""), `header: ["* / Jan", January], `, "")
	if hash(replaced(t, plain, "  every_row_has", "  header_rows: 1\n  every_row_has")) != hash(plain) {
		t.Error("header_rows: 1 written out changed the hash")
	}
}
