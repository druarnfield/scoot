package fileread_test

// The number as shown, through the read of a workbook (file sources spec
// #394, section 12; ADR 0029; issue #417): a text column loads a cell that
// holds a number as its number format shows it, a header cell that holds a
// number is read the same way, and a preview shows what the run loads. The
// renderer's own table of cases is in internal/numshown, and the
// conversion's in internal/conversion.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

type builtIn = workbooktest.BuiltIn

func TestATextColumnOverANumberCellLoadsTheNumberAsItsCellShowsIt(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Export").Row(1, "Order No", "EAN", "Raised", "Weight", "Balance").
		Row(2, "0010441", "9312350001234", "02/11/2026", "1.5", "-").
		Row(3, formatted{Number: "10442", Format: "0000000"}, 9312350004518, formatted{Number: "46328", Format: "dd/mm/yyyy"},
			formatted{Number: "1200.5", Format: "#,##0.00"}, formatted{Number: "0", Format: `_(* #,##0_);_(* \(#,##0\);_(* "-"_);_(@_)`}).
		Row(4, formatted{Number: "7", Format: `"SKU-"000`}, 54.505000000000003, formatted{Number: "46328", Format: "d mmmm yyyy"},
			formatted{Number: "0", Format: "0;;;@"}, formatted{Number: "-1200.5", Format: `_(* #,##0_);_(* \(#,##0\);_(* "-"_);_(@_)`})
	read := sheetRead(bookFile(t, "export.xlsx", b), fileread.ExcelKeys{EveryRowHas: []string{"order_no"}},
		"order_no nvarchar(20)", "ean varchar(13)", "raised varchar(20)", "weight varchar(10)", "balance varchar(10)")
	same(t, loaded(t, db, read), []string{
		`"0010441" | "9312350001234" | "02/11/2026" | "1.5" | "-"`,
		`"0010442" | "9312350004518" | "02/11/2026" | "1,200.50" | "-"`,
		// General at 15 significant digits; a format that hides the value
		// lands empty text; padding shows nothing.
		`"SKU-007" | "54.505" | "2 November 2026" | "" | "(1,201)"`,
	})

	// A null word is matched against the stored digits, never against the
	// number as shown: the 0 that shows as - is not NULL, and the text - is.
	read.Block.NullWords = []string{"-"}
	same(t, loaded(t, db, read), []string{
		`"0010441" | "9312350001234" | "02/11/2026" | "1.5" | NULL`,
		`"0010442" | "9312350004518" | "02/11/2026" | "1,200.50" | "-"`,
		`"SKU-007" | "54.505" | "2 November 2026" | "" | "(1,201)"`,
	})
}

func logBook() *workbooktest.Book {
	b := workbooktest.New()
	b.Sheet("Log").Row(1, "Ref", "Raised", "Logged").
		Row(2, "R-1", builtIn{Number: "46328", ID: 14}, builtIn{Number: "46328.5", ID: 22}).
		// The codes of the two built-in formats, on formats the workbook
		// defines itself.
		Row(3, "R-2", formatted{Number: "46328", Format: "mm-dd-yy"}, formatted{Number: "46328.5", Format: "m/d/yy h:mm"})
	return b
}

func TestBuiltInFormats14And22FailInATextColumnNamingTheCellUntilShortDateSaysHowTheyAreShown(t *testing.T) {
	db := duckDB(t)
	file := bookFile(t, "log.xlsx", logBook())
	read := sheetRead(file, fileread.ExcelKeys{EveryRowHas: []string{"ref"}}, "ref varchar(5)", "raised varchar(20)", "logged varchar(20)")
	const declare = "declare short_date on the column or in the excel block to say how that date is written, or make the column a date column, which takes the cell whatever its format"
	refused(t, db, read,
		"2 values of the data file log.xlsx do not fit the types its columns declare",
		`raised: 1 value does not fit varchar(20). log.xlsx, sheet "Log", B2: "46328" is a stored number in a cell of built-in format 14, the short date of whoever opens the workbook`,
		`logged: 1 value does not fit varchar(20). log.xlsx, sheet "Log", C2: "46328.5" is a stored number in a cell of built-in format 22, the short date of whoever opens the workbook`,
		declare)

	// short_date in the excel block says how 14 is shown, and 22 is that
	// date, a space and H:mm. The formats of the workbook's own are shown
	// as their codes are written.
	read.Block.ShortDate = "dd/MM/yyyy"
	same(t, loaded(t, db, read), []string{
		`"R-1" | "02/11/2026" | "02/11/2026 12:00"`,
		`"R-2" | "11-02-26" | "11/2/26 12:00"`,
	})
	// A column's own replaces the block's.
	read.Columns[1].Keys.ShortDate = "d.M.yyyy"
	same(t, loaded(t, db, read), []string{
		`"R-1" | "2.11.2026" | "02/11/2026 12:00"`,
		`"R-2" | "11-02-26" | "11/2/26 12:00"`,
	})
	// On the column alone, the other column still fails.
	read.Block.ShortDate = ""
	refused(t, db, read, `logged: 1 value does not fit varchar(20). log.xlsx, sheet "Log", C2: `, declare)

	// A date column takes the cell whatever its format.
	dates := sheetRead(file, fileread.ExcelKeys{EveryRowHas: []string{"ref"}}, "ref varchar(5)", "raised date", "logged datetime2(0)")
	same(t, loaded(t, db, dates), []string{
		`"R-1" | 2026-11-02 | 2026-11-02 12:00:00`,
		`"R-2" | 2026-11-02 | 2026-11-02 12:00:00`,
	})
}

func TestTheTagsOfTheSystemsLongDateAndTimeAndWhatCannotBeShownExactlyFailNamingTheCellAndTheFormat(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Log").Row(1, "Ref", "Raised", "At", "Share", "Era").
		Row(2, "R-1", formatted{Number: "46328", Format: `[$-F800]dddd\,\ mmmm\ dd\,\ yyyy`}, formatted{Number: "0.5", Format: `[$-F400]h:mm:ss\ AM/PM`},
			formatted{Number: "0.5", Format: "# ?/?"}, builtIn{Number: "46328", ID: 30})
	read := sheetRead(bookFile(t, "log.xlsx", b), fileread.ExcelKeys{EveryRowHas: []string{"ref"}},
		"ref varchar(5)", "raised varchar(40)", "at varchar(40)", "share varchar(40)", "era varchar(40)")
	for _, short := range []string{"", "dd/MM/yyyy"} {
		read.Block.ShortDate = short
		refused(t, db, read,
			"4 values of the data file log.xlsx do not fit the types its columns declare",
			`raised: 1 value does not fit varchar(40). log.xlsx, sheet "Log", B2: "46328" is a stored number in a cell whose number format, "[$-F800]dddd\\,\\ mmmm\\ dd\\,\\ yyyy", is the long date or the time of whoever opens the workbook`,
			`at: 1 value does not fit varchar(40). log.xlsx, sheet "Log", C2: "0.5" is a stored number in a cell whose number format, "[$-F400]h:mm:ss\\ AM/PM", is the long date or the time of whoever opens the workbook`,
			"no key says how it is written: a date column takes the cell whatever its format",
			`share: 1 value does not fit varchar(40). log.xlsx, sheet "Log", D2: "0.5" is a stored number that scoot cannot show exactly as its cell's number format, "# ?/?", shows it (a fraction (?/?))`,
			`era: 1 value does not fit varchar(40). log.xlsx, sheet "Log", E2: "46328" is a stored number that scoot cannot show exactly as its cell's number format, built-in format 30, shows it (Excel shows it by the language of whoever opens the workbook)`)
	}
}

func TestAHeaderCellThatHoldsANumberIsReadAsItIsShown(t *testing.T) {
	db := duckDB(t)
	// Years typed as numbers over their columns.
	b := workbooktest.New()
	b.Sheet("Plan").Row(1, "Budget by year").
		Row(3, "Item", 2025, 2026, formatted{Number: "46328", Format: "mmm-yy"}).
		Row(4, "Rent", 1200, 1260, 105)
	read := sheetRead(bookFile(t, "plan.xlsx", b), fileread.ExcelKeys{EveryRowHas: []string{"item"}}, "item varchar(10)")
	read.Columns = append(read.Columns, headed("last_year int", "2025"), headed("this_year int", "2026"), headed("this_month int", "Nov-26"))
	same(t, loaded(t, db, read), []string{`"Rent" | 1200 | 1260 | 105`})

	// A header two rows deep whose second row is dates shown as weekdays.
	b = workbooktest.New()
	day := func(serial string) formatted { return formatted{Number: serial, Format: "ddd"} }
	b.Sheet("Roster").
		Row(2, "Name", "Week 1", nil, nil, "Week 2").
		Row(3, nil, day("46328"), day("46329"), day("46330"), day("46335"), day("46336")).
		Row(4, "A. Trevanion", "E", "L", "N", "RDO", "E").
		Merge("A2:A3", "B2:D2", "E2:F2")
	read = sheetRead(bookFile(t, "roster.xlsx", b), fileread.ExcelKeys{HeaderRows: 2, EveryRowHas: []string{"name"}}, "name varchar(20)")
	read.Columns = append(read.Columns,
		headed("week_1_mon varchar(3)", "Week 1 / Mon"), headed("week_1_tue varchar(3)", "Week 1 / Tue"), headed("week_1_wed varchar(3)", "Week 1 / Wed"),
		headed("week_2_mon varchar(3)", "Week 2 / Mon"), headed("week_2_tue varchar(3)", "Week 2 / Tue"))
	same(t, loaded(t, db, read), []string{`"A. Trevanion" | "E" | "L" | "N" | "RDO" | "E"`})

	// A header cell under the system's short date is no header text until
	// the excel block's short_date says how it is shown.
	b = workbooktest.New()
	b.Sheet("Counts").Row(1, "Bin", builtIn{Number: "46328", ID: 14}).Row(2, "A-01", 12)
	read = sheetRead(bookFile(t, "counts.xlsx", b), fileread.ExcelKeys{EveryRowHas: []string{"bin"}}, "bin varchar(10)")
	read.Columns = append(read.Columns, headed("counted int", "02/11/2026"))
	refused(t, db, read, `the data file counts.xlsx, sheet "Counts", has no column counted (header: "02/11/2026")`, "the nearest row to one is row 1, which names Bin")
	read.Block.ShortDate = "dd/MM/yyyy"
	same(t, loaded(t, db, read), []string{`"A-01" | 12`})
}

func TestAPreviewShowsANumberAsTheRunLoadsItAndAStoredCellAsItIsShown(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Export").
		Row(1, "Order No", formatted{Number: "46328", Format: "mmm-yy"}, "Raised").
		Row(2, formatted{Number: "10442", Format: "0000000"}, 12, builtIn{Number: "46328", ID: 14}).
		Row(3, "Total", formatted{Number: "1200.5", Format: "#,##0.00"}, formatted{Number: "0.5", Format: "# ?/?"})
	read := sheetRead(bookFile(t, "export.xlsx", b), fileread.ExcelKeys{EveryRowHas: []string{"order_no"}, DropRows: []string{"Total"}},
		"order_no nvarchar(20)")
	read.Columns = append(read.Columns, headed("units varchar(5)", "Nov-26"), columns("raised varchar(20)")[0])
	p := previewedSheets(t, db, read, -1)
	if p.Failure == nil || !strings.Contains(p.Failure.Error(), "built-in format 14") {
		t.Errorf("the preview's failure is %v, want the run's, which names built-in format 14", p.Failure)
	}
	rows := p.Sheets[0].Rows
	if len(rows) != 3 {
		t.Fatalf("the sheet has %d rows, want 3: %+v", len(rows), rows)
	}
	if got := p.Sheets[0].Columns[1].Header; got != "Nov-26" {
		t.Errorf("the header of units is %q, want Nov-26", got)
	}
	values := rows[1].Values
	if values[0].Became == nil || *values[0].Became != "0010442" || values[0].Cell.Stored != "10442" || values[0].Cell.Format != "0000000" || values[0].Cell.Shown != nil {
		t.Errorf("order_no: %+v, cell %+v", values[0], values[0].Cell)
	}
	if values[1].Became == nil || *values[1].Became != "12" {
		t.Errorf("units: %+v", values[1])
	}
	if !strings.Contains(values[2].Misfit, "built-in format 14") || !values[2].ViewerFormat {
		t.Errorf("raised: %+v", values[2])
	}
	// A cell of a row that is not data says what it shows, where scoot
	// shows it.
	shown := func(c fileread.SheetCell) string {
		if c.Shown == nil {
			return c.At + " not shown"
		}
		return c.At + " " + *c.Shown
	}
	var got []string
	for _, c := range rows[2].Cells {
		got = append(got, shown(c))
	}
	same(t, got, []string{"A3 not shown", "B3 1,200.50", "C3 not shown"})

	// With short_date the run loads it, and the preview shows the same.
	read.Block.ShortDate = "dd/MM/yyyy"
	p = previewedSheets(t, db, read, -1)
	if p.Failure != nil {
		t.Fatal(p.Failure)
	}
	if v := p.Sheets[0].Rows[1].Values[2]; v.Became == nil || *v.Became != "02/11/2026" || !v.ViewerFormat {
		t.Errorf("raised under short_date: %+v", v)
	}
	same(t, loaded(t, db, read), []string{`"0010442" | "12" | "02/11/2026"`})

	// The stored-cells view, of a workbook nothing is declared of.
	read.Columns = nil
	stored, err := read.StoredSheets(t.Context(), -1)
	if err != nil || stored.Failure != nil {
		t.Fatal(err, stored.Failure)
	}
	got = nil
	for _, row := range stored.Sheets[0].Rows {
		for _, c := range row.Cells {
			got = append(got, shown(c))
		}
	}
	same(t, got, []string{"A1 not shown", "B1 Nov-26", "C1 not shown", "A2 0010442", "B2 not shown", "C2 02/11/2026", "A3 not shown", "B3 1,200.50", "C3 not shown"})
}
