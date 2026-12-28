package fileread

import (
	"context"
	"errors"
	"fmt"

	"github.com/druarnfield/scoot/internal/filepattern"
	"github.com/druarnfield/scoot/internal/suggest"
	"github.com/druarnfield/scoot/internal/workbook"
)

// DraftBook gives the guess of scoot suggest the workbook it guesses from
// (file sources spec #394, section 22): every sheet's cells as the format
// reader gives them, each number as it is shown, with the merged cells, the
// Excel tables and the defined names. Of each sheet it keeps the first most
// rows that hold a cell; every sheet is read to its end all the same, so a
// workbook a run could not read is refused here in the reader's words. The
// read's columns and its excel block, but for the password, are not looked
// at.
func (r Read) DraftBook(ctx context.Context, most int) (suggest.Book, error) {
	if r.Format != Excel || len(r.Files) != 1 {
		return suggest.Book{}, fmt.Errorf("a draft is of one %s file", Excel)
	}
	file := r.Files[0]
	book, f, err := openBook(file, r.Excel.Password)
	if err != nil {
		return suggest.Book{}, err
	}
	defer f.Close()
	out := suggest.Book{File: file.Name, HeaderKey: HeaderKey}
	cells := sheetTable{bounds: everyCell, shown: newShownAs(r.Block), date1904: book.Date1904}
	for at, of := range book.Sheets {
		sheet := suggest.Sheet{Name: of.Name, Hidden: of.Hidden(), NoCells: of.Kind != workbook.SheetOfCells}
		for _, table := range of.Tables {
			sheet.ExcelTables = append(sheet.ExcelTables, suggest.ExcelTable{Name: cmpOr(table.DisplayName, table.Name), At: draftCells(table.Ref)})
		}
		if sheet.NoCells {
			out.Sheets = append(out.Sheets, sheet)
			continue
		}
		layout, err := book.Rows(at, func(row *workbook.Row) error {
			if row.N&1023 == 0 && ctx.Err() != nil {
				return context.Cause(ctx)
			}
			switch {
			case len(row.Cells) == 0:
			case len(sheet.Rows) >= most:
				sheet.CutShort = true
			default:
				sheet.Rows = append(sheet.Rows, cells.draftRow(row))
			}
			return nil
		})
		if ctx.Err() != nil {
			return suggest.Book{}, context.Cause(ctx)
		}
		if err != nil {
			return suggest.Book{}, fmt.Errorf("the data file %s could not be read: %w", file.Name, err)
		}
		for _, merged := range layout.Merged {
			sheet.Merged = append(sheet.Merged, draftCells(merged))
		}
		out.Sheets = append(out.Sheets, sheet)
	}
	for _, name := range book.Names {
		// A name of the whole workbook for one block of one sheet's cells:
		// what named_range takes without a sheet beside it.
		if sheet, at, err := filepattern.RefersTo(name.Refers); err == nil && name.Sheet < 0 && !name.Hidden {
			out.Names = append(out.Names, suggest.DefinedName{Name: name.Name, Sheet: sheet, At: at})
		}
	}
	return out, nil
}

func draftCells(r workbook.Range) suggest.Cells {
	return suggest.Cells{Row1: int(r.Row1), Col1: int(r.Col1), Row2: int(r.Row2), Col2: int(r.Col2)}
}

// draftRow is a row's cells as the guess takes them.
func (t *sheetTable) draftRow(row *workbook.Row) suggest.Row {
	out := suggest.Row{N: int(row.N), Cells: make([]suggest.Cell, len(row.Cells))}
	for i := range row.Cells {
		cell := &row.Cells[i]
		to := suggest.Cell{Col: int(cell.Col), Stored: string(cell.Raw)}
		switch cell.Kind {
		case workbook.Number:
			to.Kind, to.DateFormat = suggest.Number, t.shown.isDate(cell.Format)
		case workbook.Boolean:
			to.Kind, to.Stored = suggest.Boolean, "FALSE"
			if string(cell.Raw) == "1" {
				to.Stored = "TRUE"
			}
		case workbook.ErrorValue:
			to.Kind = suggest.Error
		case workbook.ISODate:
			to.Kind = suggest.ISODate
		case workbook.FormulaNoValue:
			to.Kind = suggest.NoSavedValue
		default:
			to.Kind = suggest.Text
		}
		to.Shown = to.Stored
		if cell.Kind == workbook.Number {
			if shown, ok := t.shown.text(cell, t.date1904); ok {
				to.Shown = shown
			}
		}
		to.Head = t.headText(cell)
		out.Cells[i] = to
	}
	return out
}

// NoPassword says a failure is an encrypted workbook for which no password
// is declared, whatever wraps it.
func NoPassword(err error) bool { return errors.Is(err, workbook.ErrNoPassword) }
