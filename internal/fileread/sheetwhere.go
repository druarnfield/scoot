package fileread

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/druarnfield/scoot/internal/filepattern"
	"github.com/druarnfield/scoot/internal/workbook"
)

// Where a pipeline looks in a workbook (file sources spec #394, section
// 10): the sheets its excel block picks, and on each the cells that an Excel
// table, a defined name or a range narrows the look to. A range says where
// to look, not what is a row of data: the header is still found in it, and
// its rows are still dropped by the block's rules. One row is no row of data
// by the workbook's own word: an Excel table's totals row (excel_totals.go).

// sheetPlace is one sheet a pipeline reads, by its place among the
// workbook's sheets, and the cells looked in on it.
type sheetPlace struct {
	sheet int
	cells filepattern.Range
	// totals is how many rows at the foot of cells are the totals rows of
	// an Excel table, which the workbook says; 0 for any other place.
	totals int
	// partNames are the name parts of the sheet pattern and parts the texts
	// the sheet's name gives them.
	partNames, parts []string
}

// everyCell is a whole sheet.
var everyCell = filepattern.Range{Row1: 1, Col1: 1, Row2: filepattern.MaxRow, Col2: filepattern.MaxColumn}

// sheetsOf finds the sheets the excel block means, in the workbook's order,
// each with the cells looked in. The error is worded to follow the data
// file's name.
func sheetsOf(book *workbook.Book, keys ExcelKeys) ([]sheetPlace, error) {
	var places []sheetPlace
	switch {
	case keys.ExcelTable != "":
		return excelTable(book, keys.ExcelTable)
	case keys.Sheets != "":
		var err error
		if places, err = pickSheets(book.Sheets, keys.Sheets); err != nil {
			return nil, err
		}
	case keys.Sheet == "" && keys.NamedRange != "":
		return namedRange(book, keys.NamedRange)
	default:
		at, err := pickSheet(book.Sheets, keys.Sheet)
		if err != nil {
			return nil, err
		}
		places = []sheetPlace{{sheet: at}}
	}
	for i := range places {
		place := &places[i]
		switch place.cells = everyCell; {
		case keys.Range != "":
			cells, err := filepattern.ParseRange(keys.Range)
			if err != nil {
				return nil, fmt.Errorf("cannot be read by range: %w", err)
			}
			place.cells = cells
		case keys.NamedRange != "":
			cells, err := rangeOn(book, keys.NamedRange, place.sheet)
			if err != nil {
				return nil, err
			}
			place.cells = cells
		}
	}
	return places, nil
}

// excelTable finds an Excel table by its name, on whichever sheet has it.
func excelTable(book *workbook.Book, name string) ([]sheetPlace, error) {
	var has []string
	for at, sheet := range book.Sheets {
		for _, table := range sheet.Tables {
			if strings.EqualFold(table.Name, name) || strings.EqualFold(table.DisplayName, name) {
				ref := table.Ref
				return []sheetPlace{{
					sheet: at, totals: max(table.TotalsRows, 0),
					cells: filepattern.Range{Row1: int(ref.Row1), Col1: int(ref.Col1), Row2: int(ref.Row2), Col2: int(ref.Col2)},
				}}, nil
			}
			has = append(has, fmt.Sprintf("%s on sheet %s", cmpOr(table.DisplayName, table.Name), strconv.Quote(sheet.Name)))
		}
	}
	if has == nil {
		return nil, fmt.Errorf("has no Excel table %s: it has no Excel table at all; a named range is read by named_range and a block of cells by range", strconv.Quote(name))
	}
	return nil, fmt.Errorf("has no Excel table %s: it has %s", strconv.Quote(name), list(has, "and"))
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// namedRange finds the sheet and the cells of a defined name, with no sheet
// given: a name of the whole workbook, or one that a single sheet has.
func namedRange(book *workbook.Book, name string) ([]sheetPlace, error) {
	var local []workbook.DefinedName
	for _, defined := range book.Names {
		if !strings.EqualFold(defined.Name, name) {
			continue
		}
		if defined.Sheet < 0 {
			return refersTo(book, defined)
		}
		local = append(local, defined)
	}
	switch len(local) {
	case 0:
		return nil, noRange(book, name)
	case 1:
		return refersTo(book, local[0])
	}
	return nil, fmt.Errorf("has %d ranges named %s, each on a sheet of its own: say which with sheet, or read them all with sheets", len(local), strconv.Quote(name))
}

// noRange is the failure of a workbook that lacks a defined name.
func noRange(book *workbook.Book, name string) error {
	var has []string
	for _, defined := range book.Names {
		if !defined.Hidden && !strings.HasPrefix(defined.Name, "_xlnm.") && !contains(has, defined.Name) {
			has = append(has, defined.Name)
		}
	}
	if has == nil {
		return fmt.Errorf("has no range named %s: it defines no name at all", strconv.Quote(name))
	}
	return fmt.Errorf("has no range named %s: it has %s", strconv.Quote(name), list(has, "and"))
}

func contains(words []string, word string) bool {
	for _, w := range words {
		if strings.EqualFold(w, word) {
			return true
		}
	}
	return false
}

// refersTo is the place a defined name refers to.
func refersTo(book *workbook.Book, defined workbook.DefinedName) ([]sheetPlace, error) {
	name, cells, err := filepattern.RefersTo(defined.Refers)
	if err != nil {
		return nil, fmt.Errorf("has the name %s, and %w", defined.Name, err)
	}
	for at, sheet := range book.Sheets {
		if !sameSheetName(sheet.Name, name) {
			continue
		}
		if sheet.Kind != workbook.SheetOfCells {
			return nil, fmt.Errorf("has the name %s on %q, a %s, which is not a sheet a pipeline can read", defined.Name, sheet.Name, sheet.Kind)
		}
		return []sheetPlace{{sheet: at, cells: cells}}, nil
	}
	return nil, fmt.Errorf("has the name %s, which refers to the sheet %q, and it has no such sheet: it has %s", defined.Name, name, sheetList(book.Sheets))
}

// rangeOn is the cells of a defined name on one sheet: the name that is the
// sheet's own, or one of the whole workbook that refers to the sheet.
func rangeOn(book *workbook.Book, name string, sheet int) (filepattern.Range, error) {
	var of *workbook.DefinedName
	for i := range book.Names {
		defined := &book.Names[i]
		if !strings.EqualFold(defined.Name, name) {
			continue
		}
		if defined.Sheet == sheet {
			of = defined
			break
		}
		if defined.Sheet < 0 {
			of = defined
		}
	}
	on := strconv.Quote(book.Sheets[sheet].Name)
	if of == nil {
		if contains(namesOf(book), name) {
			return filepattern.Range{}, fmt.Errorf("has no range named %s on its sheet %s: the name is another sheet's own", strconv.Quote(name), on)
		}
		return filepattern.Range{}, noRange(book, name)
	}
	refers, cells, err := filepattern.RefersTo(of.Refers)
	switch {
	case err != nil:
		return filepattern.Range{}, fmt.Errorf("has the name %s, and %w", of.Name, err)
	case !sameSheetName(refers, book.Sheets[sheet].Name):
		return filepattern.Range{}, fmt.Errorf("has the name %s, which refers to the sheet %q and not to %s, the sheet the excel block picks", of.Name, refers, on)
	}
	return cells, nil
}

func namesOf(book *workbook.Book) []string {
	names := make([]string, len(book.Names))
	for i, defined := range book.Names {
		names[i] = defined.Name
	}
	return names
}

// pickSheets finds every sheet a sheet pattern fits, in the workbook's
// order. A pattern that is a sheet's name is that sheet, hidden or not; any
// other passes over hidden sheets and over chart and macro sheets. A data
// file with no sheet that fits fails.
func pickSheets(sheets []workbook.Sheet, written string) ([]sheetPlace, error) {
	pattern, err := filepattern.ParseSheets(written)
	if err != nil {
		return nil, fmt.Errorf("cannot be read by sheets: %w", err)
	}
	if pattern.Plain() {
		for at, s := range sheets {
			if len(pattern.Readings(s.Name)) == 0 {
				continue
			}
			if s.Kind != workbook.SheetOfCells {
				return nil, fmt.Errorf("has %q as a %s, which is not a sheet a pipeline can read: it holds no cells", s.Name, s.Kind)
			}
			return []sheetPlace{{sheet: at}}, nil
		}
	}
	var fit []sheetPlace
	var passed []string
	for at, s := range sheets {
		readings := pattern.Readings(s.Name)
		switch {
		case len(readings) == 0:
		case s.Kind != workbook.SheetOfCells:
			passed = append(passed, fmt.Sprintf("%q is a %s", s.Name, s.Kind))
		case s.Hidden():
			passed = append(passed, fmt.Sprintf("%q is hidden", s.Name))
		case len(readings) > 1:
			return nil, fmt.Errorf("has the sheet %q, whose name fits sheets: %s in more than one way: %s or %s; scoot picks neither",
				s.Name, strconv.Quote(written), reading(pattern.Parts(), readings[0]), reading(pattern.Parts(), readings[1]))
		default:
			fit = append(fit, sheetPlace{sheet: at, partNames: pattern.Parts(), parts: readings[0]})
		}
	}
	if len(fit) == 0 {
		over := ""
		if len(passed) > 0 {
			over = fmt.Sprintf("; a pattern passes over a sheet that is hidden or holds no cells, and %s: a hidden sheet is read by its exact name", list(passed, "and"))
		}
		return nil, fmt.Errorf("has no sheet that sheets: %s fits: it has %s%s", strconv.Quote(written), sheetList(sheets), over)
	}
	return fit, nil
}

// reading is one way a name fits a pattern, as a message gives it.
func reading(parts, texts []string) string {
	out := make([]string, len(parts))
	for i, part := range parts {
		out[i] = fmt.Sprintf("%s as %q", part, texts[i])
	}
	return list(out, "and")
}
