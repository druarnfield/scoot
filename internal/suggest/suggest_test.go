package suggest_test

// The guess scoot suggest makes of a sheet table's declaration (file sources
// spec #394, section 22; issue #420), held to small sheets written out here:
// each test is a sheet as a person lays one out, and the draft it must give.

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/suggest"
)

// shown is a number cell under a number format: what it stores and what it
// shows. on is one under a date format.
type shown struct {
	stored, as string
}

type on struct {
	stored, as string
}

// fails is a cell that holds one of Excel's errors.
type fails string

// rows makes a sheet's rows from values written as a person reads them: a
// text, a number, true or false, nil for no cell, and the three types above.
// first is the number of the first row; a nil row is a row with no cell.
func rows(first int, written ...[]any) []suggest.Row {
	var out []suggest.Row
	for i, values := range written {
		row := suggest.Row{N: first + i}
		for at, v := range values {
			cell := suggest.Cell{Col: at + 1}
			switch v := v.(type) {
			case nil:
				continue
			case string:
				cell.Kind, cell.Stored, cell.Shown = suggest.Text, v, v
			case bool:
				cell.Kind, cell.Stored = suggest.Boolean, strings.ToUpper(map[bool]string{true: "true", false: "false"}[v])
				cell.Shown = cell.Stored
			case shown:
				cell.Kind, cell.Stored, cell.Shown = suggest.Number, v.stored, v.as
			case on:
				cell.Kind, cell.Stored, cell.Shown, cell.DateFormat = suggest.Number, v.stored, v.as, true
			case fails:
				cell.Kind, cell.Stored, cell.Shown = suggest.Error, string(v), string(v)
			default:
				cell.Kind, cell.Stored = suggest.Number, fmt.Sprint(v)
				cell.Shown = cell.Stored
			}
			// A run reads a header of a text and of a number as shown.
			if cell.Kind == suggest.Text || cell.Kind == suggest.Number {
				cell.Head = strings.Join(strings.Fields(cell.Shown), " ")
			}
			row.Cells = append(row.Cells, cell)
		}
		if len(row.Cells) > 0 {
			out = append(out, row)
		}
	}
	return out
}

// headerKey is the rule a column's name is matched to its header by, as the
// reader has it: case, spaces, - and / do not count.
func headerKey(name string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return r == ' ' || r == '_' || r == '-' || r == '/' || r == '\n' }), "_")
}

func book(sheets ...suggest.Sheet) suggest.Book {
	return suggest.Book{File: "orders-2026-11.xlsx", Sheets: sheets, HeaderKey: headerKey}
}

// draftOf is the draft's text for a book, less its first line, which names
// the file.
func draftOf(t *testing.T, b suggest.Book, hints suggest.Hints) string {
	t.Helper()
	draft, err := suggest.Guess(b, hints)
	if err != nil {
		t.Fatal(err)
	}
	return draft.Text(suggest.Written{Files: b.File})
}

func same(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("the draft is\n%s\nwant\n%s", got, want)
	}
}

func TestAPlainSheetIsDraftedWithItsColumnsTheirTypesAndTheThreeBlanks(t *testing.T) {
	sheet := suggest.Sheet{Name: "Orders", Rows: rows(1,
		[]any{"Order No", "Customer", "Units", "Net Sales", "Invoice Date", "Paid"},
		[]any{"A-1001", "Quill & Sons", 40, shown{"212", "212.00"}, on{"46268", "3-Sep-26"}, true},
		[]any{"A-1002", "Larkfield Mills", 15, shown{"79.5", "79.50"}, on{"46279", "14-Sep-26"}, false},
		[]any{"A-1003", "Bramble Hardware", 24, shown{"299.76", "299.76"}, on{"46269", "4-Sep-26"}, true},
	)}
	same(t, draftOf(t, book(sheet), suggest.Hints{}), `# A draft by scoot suggest from orders-2026-11.xlsx, sheet "Orders".
# Every line is a guess, made once: check it against the preview below.
source:
files: orders-2026-11.xlsx
format: excel
excel:
  every_row_has: [order_no]  # filled on every row of data in this file
columns:
  order_no: nvarchar(10)
  customer: nvarchar(30)
  units: int
  net_sales: float
  invoice_date: date
  paid: bit
target:
strategy:
`)
}

// lines are the draft's lines that are not comments of their own.
func has(t *testing.T, draft string, want ...string) {
	t.Helper()
	for _, line := range want {
		if !strings.Contains(draft, line+"\n") {
			t.Errorf("the draft has no line\n%s\nit is\n%s", line, draft)
		}
	}
}

func hasNot(t *testing.T, draft string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if strings.Contains(draft, text) {
			t.Errorf("the draft holds %q:\n%s", text, draft)
		}
	}
}

func TestATitleAboveIsPassedOverAndATotalBelowIsDroppedByItsWord(t *testing.T) {
	sheet := suggest.Sheet{Name: "Sales", Rows: rows(1,
		[]any{"Regional sales"},
		[]any{"Month: September 2026"},
		nil,
		[]any{"Region", "Cust No", "Units", "Net Sales (£)"},
		[]any{"North", "C0114", 40, 212.5},
		[]any{"South", "C0022", 24, 299.76},
		[]any{"Total", nil, 64, 512.26},
	)}
	draft := draftOf(t, book(sheet), suggest.Hints{})
	has(t, draft,
		// A total nobody listed must fail the run, so the column every row
		// has is one the total leaves blank.
		"  every_row_has: [cust_no]  # filled on every row of data in this file",
		"  drop_rows: [Total]",
		"  region: nvarchar(10)",
		"  cust_no: nvarchar(10)",
		"  units: int",
		`  net_sales: {type: float, header: "Net Sales (£)"}`,
	)
	hasNot(t, draft, "sheet:", "header_rows", "ends_at")
}

func TestSectionHeadingsBecomeAColumnAndAGrandTotalEndsTheTable(t *testing.T) {
	sheet := suggest.Sheet{Name: "Count", Rows: rows(1,
		[]any{nil, "Stock count, Harbour Lane"},
		nil,
		[]any{nil, "Aisle 01 - Ambient"},
		[]any{nil, "Bin", "Item", "Counted"},
		[]any{nil, "01-A-1", "Twine", 118},
		[]any{nil, "01-A-2", "Hessian sack", 940},
		[]any{nil, nil, "Total", 1058},
		nil,
		[]any{nil, "Aisle 02 - Hardware"},
		[]any{nil, "Bin", "Item", "Counted"},
		[]any{nil, "02-A-1", "Pail", 77},
		[]any{nil, nil, "Total", 77},
		nil,
		[]any{nil, "Grand total", nil, 1135},
		nil,
		[]any{nil, "Counted by: ________"},
	)}
	draft := draftOf(t, book(sheet), suggest.Hints{})
	has(t, draft,
		`  section: {type: nvarchar(50), heading_in: bin, like: "Aisle *"}  # from headings such as "Aisle 01 - Ambient": give it a name`,
		"  every_row_has: [bin, item]  # filled on every row of data in this file",
		"  drop_rows: [Total]",
		"  ends_at: Grand total",
	)
}

func TestACellGivenOnceAndBlankBelowIsFilledDown(t *testing.T) {
	sheet := suggest.Sheet{Name: "Roster", Rows: rows(1,
		[]any{"Depot", "Emp No", "Name", "Hours"},
		[]any{"Kelso Street", "E-1", "A. Marsh", 38},
		[]any{nil, "E-2", "B. Okoro", 40},
		[]any{"Harbour Lane", "E-3", "C. Lind", 12},
		[]any{nil, "E-4", "D. Voss", 30},
	)}
	has(t, draftOf(t, book(sheet), suggest.Hints{}),
		"  depot: {type: nvarchar(20), fill_down: true}  # blank cells take the value above: check that is meant",
		"  every_row_has: [emp_no]  # filled on every row of data in this file",
	)
}

func TestAHeaderOverTwoRowsWithMergedCellsIsJoinedAsTheReadJoinsIt(t *testing.T) {
	sheet := suggest.Sheet{Name: "Pack", Merged: []suggest.Cells{
		{Row1: 1, Col1: 1, Row2: 2, Col2: 1}, {Row1: 1, Col1: 2, Row2: 1, Col2: 3}, {Row1: 1, Col1: 4, Row2: 1, Col2: 5},
	}, Rows: rows(1,
		[]any{"Code", "October 2026", nil, "Year to date"},
		[]any{nil, "Actual", "Budget", "Actual", "Budget"},
		[]any{"4000", 12.5, 11.5, 120.25, 118},
		[]any{"4100", 3.25, 4, 30, 41.5},
	)}
	has(t, draftOf(t, book(sheet), suggest.Hints{}),
		"  header_rows: 2",
		// Digits typed as text are a code, and stay text.
		"  code: nvarchar(10)",
		`  actual: {type: float, header: "* 20?? / Actual"}  # * 20?? is October 2026 in this file`,
		`  budget: {type: float, header: "* 20?? / Budget"}  # * 20?? is October 2026 in this file`,
		"  year_to_date_actual: float",
		"  year_to_date_budget: float",
	)
}

func TestNumbersAndDatesTypedAsTextGetTheKeysThatReadThem(t *testing.T) {
	sheet := suggest.Sheet{Name: "Export", Rows: rows(1,
		[]any{"Ref", "Amount", "Raised", "Paid", "Qty", "Code"},
		[]any{"R1", "1,204.50", "27/11/2026", "Yes", 4, "00417"},
		[]any{"R2", "(9.00)", "03/11/2026", "No", "n/a", "00418"},
		[]any{"R3", "£310.00-", "5 Nov 2026", "Y", fails("#N/A"), "10419"},
		[]any{"R4", "12.00", "2026-11-09", "N", 7, "00420"},
	)}
	draft := draftOf(t, book(sheet), suggest.Hints{})
	has(t, draft,
		`  amount: {type: float, thousands_mark: ",", negative: [brackets, trailing_minus], symbols: ["£"]}`,
		`  raised: {type: date, formats: [d/M/yyyy, d MMM yyyy]}`,
		"  paid: bit",
		"  qty: int",
		"  code: nvarchar(10)",
		`  null_words: ["n/a", "#N/A"]  # these load as NULL in every column: check that is meant`,
	)
}

func TestADateThatCouldBeReadTwoWaysIsSaid(t *testing.T) {
	sheet := suggest.Sheet{Name: "Invoices", Rows: rows(1,
		[]any{"Invoice", "Net", "Dated"},
		[]any{"I-1", 10, "03/04/2026"},
		[]any{"I-2", 12, "05/06/2026"},
	)}
	has(t, draftOf(t, book(sheet), suggest.Hints{}),
		`  dated: {type: date, formats: [d/M/yyyy]}  # 05/06/2026 could be day first or month first, and day first is guessed: check`)
}

func TestTheSheetWithTheMostNamesIsDraftedAndTheOthersAreNamed(t *testing.T) {
	prices := suggest.Sheet{Name: "Price list", Rows: rows(1, []any{"SKU", "Description", "Price"}, []any{"TW-500", "Twine", 5.3})}
	rates := suggest.Sheet{Name: "Rates", Rows: rows(1, []any{"Zone", "Rate"}, []any{"A", 6.2})}
	old := suggest.Sheet{Name: "Old prices", Hidden: true, Rows: rows(1, []any{"SKU", "Description", "Price", "Was"}, []any{"TW-500", "Twine", 5.3, 5})}
	chart := suggest.Sheet{Name: "Chart", NoCells: true}
	b := book(rates, prices, old, chart)
	draft := draftOf(t, b, suggest.Hints{})
	has(t, draft,
		`# A draft by scoot suggest from orders-2026-11.xlsx, sheet "Price list".`,
		"# Other sheets look like tables too: Rates. For one of those, give --sheet.",
		"  sheet: Price list",
		"  sku: nvarchar(10)",
	)
	// A sheet that is asked for is drafted, hidden or not.
	has(t, draftOf(t, b, suggest.Hints{Sheet: "old prices"}), "  sheet: Old prices", "  was: int")
	has(t, draftOf(t, b, suggest.Hints{Sheet: "Rat*"}), "  sheet: Rates", "  zone: nvarchar(10)")
}

func TestSheetsOfOneHeaderAreReadTogether(t *testing.T) {
	one := func(name string) suggest.Sheet {
		return suggest.Sheet{Name: name, Rows: rows(1, []any{"Department:", name}, nil, []any{"Item", "Jan", "Feb"}, []any{"Travel", 10, 12})}
	}
	draft := draftOf(t, book(one("Budget - Sales"), one("Budget - IT"), suggest.Sheet{Name: "Notes", Rows: rows(1, []any{"Read me"})}), suggest.Hints{})
	has(t, draft,
		"# 2 sheets have the same header and are read together: Budget - Sales, Budget - IT.",
		`  sheets: "Budget - *"`,
		`  department: {type: nvarchar(30), right_of: "Department:"}  # the cell beside the label, above the header: "Budget - Sales" on this sheet`,
		"  item: nvarchar(10)",
	)
}

func TestARangeAndAHeaderThatAreGivenAreTaken(t *testing.T) {
	sheet := suggest.Sheet{Name: "Dashboard", Rows: rows(1,
		[]any{nil, "Depots", nil, nil, nil, "Incidents"},
		[]any{nil, "Depot", "Orders", nil, nil, "Ref", "Raised", "Where"},
		[]any{nil, "Kelso Street", 410, nil, nil, "I-7", on{"46330", "04/11/2026"}, "Yard"},
		[]any{nil, "Harbour Lane", 388, nil, nil, "I-8", on{"46331", "05/11/2026"}, "Dock"},
	)}
	// With nothing said the whole sheet is one table, and the empty
	// columns between the two are pointed out.
	has(t, draftOf(t, book(sheet), suggest.Hints{}),
		"# Column D is empty. If there is a table on each side of it, give --range, such as B:C.")
	draft := draftOf(t, book(sheet), suggest.Hints{Range: "f:h"})
	has(t, draft, "  range: F:H", "  ref: nvarchar(10)", "  raised: date", "  where: nvarchar(10)")
	hasNot(t, draft, "depot:", "orders:")

	// A sheet of words alone has no row that looks like a header until it
	// is said which.
	contacts := suggest.Sheet{Name: "Contacts", Rows: rows(1, []any{"Our contacts"}, []any{"Name", "Town"}, []any{"A. Marsh", "Kelso"}, []any{"B. Okoro", "Leith"})}
	_, err := suggest.Guess(book(contacts), suggest.Hints{})
	var none *suggest.NoDraft
	if !errors.As(err, &none) || !strings.Contains(err.Error(), "--header 3") {
		t.Fatalf("a sheet of words alone gives %v, want no draft and where to say the header is", err)
	}
	has(t, draftOf(t, book(contacts), suggest.Hints{HeaderFirst: 2, HeaderLast: 2}), "  name: nvarchar(20)", "  town: nvarchar(10)", "  every_row_has: [name]  # filled on every row of data in this file")
}

func TestAnExcelTableOrANamedRangeOverTheHeaderIsWhereTheDraftLooks(t *testing.T) {
	sheet := suggest.Sheet{Name: "Prices", ExcelTables: []suggest.ExcelTable{{Name: "PriceList", At: suggest.Cells{Row1: 3, Col1: 1, Row2: 5, Col2: 2}}}, Rows: rows(1,
		[]any{"Trade prices"}, nil, []any{"SKU", "Price", "Note"}, []any{"TW-500", 5.3, "new"}, []any{"HS-001", 2.95, "new"})}
	draft := draftOf(t, book(sheet), suggest.Hints{})
	has(t, draft, "  excel_table: PriceList", "  sku: nvarchar(10)", "  price: float")
	hasNot(t, draft, "note:", "sheet:")

	sheet.ExcelTables = nil
	b := book(sheet)
	b.Names = []suggest.DefinedName{{Name: "Prices_2026", Sheet: "Prices", At: suggest.Cells{Row1: 3, Col1: 1, Row2: 5, Col2: 3}}}
	has(t, draftOf(t, b, suggest.Hints{}), "  named_range: Prices_2026", "  note: nvarchar(10)")
}

func TestTwoColumnsOfOneHeaderAreToldApartByLetterAndAColumnWithNoneIsNamedByIts(t *testing.T) {
	sheet := suggest.Sheet{Name: "Export", Rows: rows(1,
		[]any{"Order", "Amount", "Amount"},
		[]any{"A1", 54, 54.5, "South"},
		[]any{"A2", 12, 12.5, "North"},
	)}
	has(t, draftOf(t, book(sheet), suggest.Hints{}),
		"  amount: {type: int, header: Amount, column: B}  # another column has this header: check which is which",
		"  amount_2: {type: float, header: Amount, column: C}  # another column has this header: check which is which",
		"  column_d: {type: nvarchar(10), column: D}  # no header: give it a name",
	)
}

func TestAValueThatIsNotOfItsColumnsKindIsNamedInTheDraft(t *testing.T) {
	sheet := suggest.Sheet{Name: "Orders", Rows: rows(1,
		[]any{"Order", "Qty"}, []any{"A1", 5}, []any{"A2", 6}, []any{"A3", 7}, []any{"A4", "forty"},
	)}
	has(t, draftOf(t, book(sheet), suggest.Hints{}), `  qty: int  # does not fit: B5 "forty"`)
}
