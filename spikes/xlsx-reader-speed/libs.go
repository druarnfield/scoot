package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/tealeg/xlsx/v3"
	"github.com/thedatashed/xlsxreader"
	"github.com/xuri/excelize/v2"
)

var sheetName = "Data"

// readExcelize is the row iterator giving stored values, as the excelize
// research measured it.
func readExcelize(path, tmp string, e emit) error {
	f, err := excelize.OpenFile(path, excelize.Options{RawCellValue: true, TmpDir: tmp})
	if err != nil {
		return err
	}
	defer f.Close()
	rows, err := f.Rows(sheetName)
	if err != nil {
		return err
	}
	r := 0
	for rows.Next() {
		r++
		cols, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return err
		}
		for i, v := range cols {
			if v != "" {
				e(r, i+1, v)
			}
		}
	}
	if err := rows.Error(); err != nil {
		return err
	}
	return rows.Close()
}

func readXlsxreader(path, _ string, e emit) error {
	x, err := xlsxreader.OpenFile(path)
	if err != nil {
		return err
	}
	defer x.Close()
	for row := range x.ReadRows(sheetName) {
		if row.Error != nil {
			return fmt.Errorf("row %d: %w", row.Index, row.Error)
		}
		for _, c := range row.Cells {
			e(row.Index, c.ColumnIndex()+1, c.Value)
		}
	}
	return nil
}

func readTealeg(path, _ string, e emit) error {
	f, err := xlsx.OpenFile(path, xlsx.ValueOnly())
	if err != nil {
		return err
	}
	sh, ok := f.Sheet[sheetName]
	if !ok {
		return fmt.Errorf("no sheet %s", sheetName)
	}
	defer sh.Close()
	return sh.ForEachRow(func(r *xlsx.Row) error {
		return r.ForEachCell(func(c *xlsx.Cell) error {
			if c.Value != "" {
				x, y := c.GetCoordinates()
				e(y+1, x+1, c.Value)
			}
			return nil
		}, xlsx.SkipEmptyCells)
	})
}

// asXlsxreaderDate turns a stored date serial into the text xlsxreader
// gives for a date-formatted cell, so dumps can be compared. The conversion
// is excelize's ExcelDateToTime, in the 1900 date system.
func asXlsxreaderDate(v string) string {
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return v
	}
	t, err := excelize.ExcelDateToTime(f, false)
	if err != nil {
		return v
	}
	if f == float64(int64(f)) {
		return t.Format("2006-01-02")
	}
	return t.UTC().Format(time.RFC3339)
}

// readExcelizeMeta is the excelize half of a hybrid: open the workbook and
// ask about it (sheets, their visibility, defined names, the date system),
// reading no cells. With tables, it also asks for each sheet's Excel tables,
// which loads the sheet whole.
func readExcelizeMeta(path, tmp string, e emit) error { return excelizeMeta(path, tmp, false) }

func readExcelizeMetaTables(path, tmp string, e emit) error { return excelizeMeta(path, tmp, true) }

func excelizeMeta(path, tmp string, tables bool) error {
	f, err := excelize.OpenFile(path, excelize.Options{RawCellValue: true, TmpDir: tmp})
	if err != nil {
		return err
	}
	defer f.Close()
	for _, s := range f.GetSheetList() {
		if _, err := f.GetSheetVisible(s); err != nil {
			return err
		}
		if !tables {
			continue
		}
		if _, err := f.GetTables(s); err != nil {
			return err
		}
	}
	_ = f.GetDefinedName()
	if _, err := f.GetWorkbookProps(); err != nil {
		return err
	}
	return nil
}
