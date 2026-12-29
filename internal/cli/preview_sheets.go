package cli

import (
	"bufio"
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
)

// formatExcel is the format of a workbook, whose preview is of its sheets,
// row by row.
const formatExcel = "excel"

// previewWorkbook writes a workbook's preview as a person reads it: the
// pipeline's columns, and then each sheet. It goes through a sheet row by
// row, or with table shows the table it gives and the rows not read by
// reason. It is no contract.
func previewWorkbook(to *bufio.Writer, r engine.PreviewResult, table bool) {
	// A table's last cell is often empty: no line ends in the spaces that
	// would pad it.
	var text bytes.Buffer
	b := bufio.NewWriter(&text)
	defer func() {
		b.Flush()
		for line := range strings.Lines(text.String()) {
			fmt.Fprintln(to, strings.TrimRight(line, " \n"))
		}
	}()
	if r.Undeclared {
		fmt.Fprint(b, "\nThe pipeline declares no columns, so these are the cells of its sheets as the workbook stores them.\n")
		shown, held := int64(0), int64(0)
		for _, sheet := range r.Sheets {
			storedSheet(b, sheet)
			shown, held = shown+int64(len(sheet.Rows)), held+sheet.RowsRead
		}
		if shown < held {
			fmt.Fprintf(b, "\nThe first %s that hold a cell are shown, of %s. --records N shows the first N, and --all-records every one.\n", numtext.Count(shown, "row"), numtext.Grouped(held))
		}
		fmt.Fprintf(b, "\nscoot suggest %s drafts the pipeline's excel block and columns from these cells, for you to check.\n", r.Pipeline)
		return
	}
	if len(r.Columns) > 0 {
		fmt.Fprint(b, "\n")
		declaredColumns(b, r.Columns)
	}
	for _, sheet := range r.Sheets {
		sheetSummary(b, sheet, len(r.Sheets))
		if table {
			sheetTable(b, sheet)
		} else {
			sheetRows(b, sheet)
		}
	}
	rowsShown(b, r.Sheets)
}

// rowsShown says how many rows of data are shown with their values, where
// that is not every one, and how to see the rest.
func rowsShown(b *bufio.Writer, sheets []engine.PreviewSheet) {
	var first, last, read int64
	for _, sheet := range sheets {
		read += sheet.RowsRead
		gap := false
		for _, row := range sheet.Rows {
			switch {
			case row.What != engine.PreviewRowRead:
			case !row.ValuesShown:
				gap = true
			case gap:
				last++
			default:
				first++
			}
		}
	}
	const more = "--records N shows the first N, and --all-records every one."
	switch {
	case first+last >= read:
	case last == 0:
		fmt.Fprintf(b, "\nThe values of the first %s of data are shown, of %s. %s\n", numtext.Count(first, "row"), numtext.Grouped(read), more)
	default:
		fmt.Fprintf(b, "\nThe values of the first %s and the last %s of the %s of data are shown. %s\n", numtext.Grouped(first), numtext.Grouped(last), numtext.Count(read, "row"), more)
	}
}

// declaredColumns is the table of the columns a workbook pipeline loads.
// Where each is on a sheet is said sheet by sheet.
func declaredColumns(b *bufio.Writer, columns []engine.PreviewColumn) {
	w := tabwriter.NewWriter(b, 0, 0, 2, ' ', 0)
	defer w.Flush()
	fmt.Fprint(w, "  COLUMN\tDECLARED\tLANDS AS\t\n")
	or := func(s *string) string {
		if s == nil {
			return "-"
		}
		return *s
	}
	for _, c := range columns {
		declared, note := or(c.Declared), c.Note
		if c.Optional {
			declared = strings.TrimPrefix(declared+", optional", "-, ")
		}
		if c.From != nil {
			switch *c.From {
			case engine.PreviewFromRowNumber:
				note = "from the file: the row's number on its sheet"
			case engine.PreviewFromSheetName:
				note = "from the file: the sheet's name"
			case engine.PreviewFromSheetNamePart:
				note = "from the file: a part of the sheet's name"
			case engine.PreviewFromNamePart:
				note = "from the file: its name: " + note
				if c.Value != nil {
					note = "from the file: its name gives " + shownText(*c.Value)
				}
			default:
				note = "from the file: its name: " + note
				if c.Value != nil {
					note = "from the file: its name: " + shownText(*c.Value)
				}
			}
		}
		fmt.Fprintf(w, "  %s\t%s\t%s\t%s\n", c.Column, declared, or(c.LandsAs), note)
	}
}

// rowsText names a row or a run of rows: row 7, rows 7 to 9.
func rowsText(first, last int64) string {
	if first == last {
		return fmt.Sprintf("row %d", first)
	}
	return fmt.Sprintf("rows %d to %d", first, last)
}

// sheetName is a sheet's name as a heading gives it.
func sheetName(sheet engine.PreviewSheet) string {
	name := "Sheet " + strconv.Quote(sheet.Sheet)
	if sheet.Hidden {
		name += " (hidden)"
	}
	if sheet.Cells != nil {
		name += ", within " + *sheet.Cells
	}
	return name
}

// sheetSummary says what a sheet gave, where its header and its end are,
// where each column was found, and what of it was hidden or not loaded.
func sheetSummary(b *bufio.Writer, sheet engine.PreviewSheet, sheets int) {
	fmt.Fprintf(b, "\n%s: %s of data read.", sheetName(sheet), numtext.Count(sheet.RowsRead, "row"))
	if sheet.HeaderFirst != nil {
		fmt.Fprintf(b, " The header is %s.", rowsText(*sheet.HeaderFirst, *sheet.HeaderLast))
	}
	if sheet.Ended != nil {
		switch *sheet.Ended {
		case engine.PreviewEndsAt:
			fmt.Fprintf(b, " The table ends after row %d, at the text of ends_at.", *sheet.EndedAfter)
		case engine.PreviewEndsAtBlankRow:
			fmt.Fprintf(b, " The table ends after row %d, at a blank row (ends_at_blank_row).", *sheet.EndedAfter)
		case engine.PreviewEndsWithCells:
			fmt.Fprintf(b, " The table ends at row %d, where the cells looked in end.", *sheet.EndedAfter)
		default:
			fmt.Fprintf(b, " The table ends at row %d, where the sheet ends.", *sheet.EndedAfter)
		}
	} else {
		fmt.Fprint(b, " The read failed before the table's end: see below.")
	}
	fmt.Fprint(b, "\n")
	var dropped []string
	for _, d := range sheet.Dropped {
		if d.Rows > 0 {
			dropped = append(dropped, fmt.Sprintf("%s %s", d.Rule, numtext.Grouped(d.Rows)))
		}
	}
	if len(dropped) > 0 {
		fmt.Fprintf(b, "Rows dropped, by rule: %s.\n", strings.Join(dropped, ", "))
	}
	if len(sheet.Columns) > 0 || len(sheet.NameParts) > 0 {
		fmt.Fprint(b, "\n  Where its columns are:\n")
		w := tabwriter.NewWriter(b, 0, 0, 2, ' ', 0)
		for _, c := range sheet.Columns {
			letter, header := "-", "-"
			if c.Letter != nil {
				letter = *c.Letter
			}
			if c.Header != nil {
				header = strconv.Quote(cut(*c.Header))
			}
			fmt.Fprintf(w, "    %s\t%s\t%s\t%s\n", c.Column, letter, header, c.Note)
		}
		for _, part := range sheet.NameParts {
			fmt.Fprintf(w, "    %s\t-\t-\tthe sheet's name gives %s\n", part.Column, shownText(part.Value))
		}
		w.Flush()
	}
	if len(sheet.NotLoaded) > 0 {
		names := make([]string, len(sheet.NotLoaded))
		for i, c := range sheet.NotLoaded {
			names[i] = fmt.Sprintf("%s (%s)", strconv.Quote(cut(c.Name)), columnLetters(c.Position))
		}
		fmt.Fprintf(b, "  Headed and not loaded: %s.\n", strings.Join(names, ", "))
	}
	var hidden []string
	for _, span := range sheet.HiddenRows {
		hidden = append(hidden, rowsText(span.First, span.Last))
	}
	for _, letter := range sheet.HiddenColumns {
		hidden = append(hidden, "column "+letter)
	}
	if len(hidden) > 0 {
		fmt.Fprintf(b, "  Hidden in the workbook, and loaded as any other: %s.\n", strings.Join(hidden, ", "))
	}
}

// columnLetters is a column's number as its letters: 2 is B.
func columnLetters(n int64) string {
	var out []byte
	for ; n > 0; n = (n - 1) / 26 {
		out = append([]byte{byte('A' + (n-1)%26)}, out...)
	}
	return string(out)
}

// shownCell is a cell as the workbook stores it: text in quotes, and a
// number with its number format where it has one, and with the number as
// shown, which a text column loads, where scoot shows it.
func shownCell(c engine.PreviewCell) string {
	switch {
	case c.Kind == "text":
		return strconv.Quote(cut(c.Stored))
	case c.Format != nil && c.Shown != nil:
		return cut(c.Stored) + " (" + cut(*c.Format) + ", shown as " + strconv.Quote(cut(*c.Shown)) + ")"
	case c.Format != nil:
		return cut(c.Stored) + " (" + cut(*c.Format) + ")"
	case c.Stored == "":
		return "(" + c.Kind + ")"
	}
	return cut(c.Stored)
}

// shownCells are a row's cells, each with its address.
func shownCells(cells []engine.PreviewCell) string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = c.At + " " + shownCell(c)
	}
	return strings.Join(out, "  ")
}

// became is what a value became, and what there is to say of it.
func became(v engine.PreviewSheetValue) (text, note string) {
	text = "NULL"
	switch {
	case v.Misfit != "":
		return "does not fit", v.Misfit
	case v.Became != nil:
		text = shownText(*v.Became)
	}
	var notes []string
	if v.Rounded {
		notes = append(notes, "rounded")
	}
	if v.TimeDropped {
		notes = append(notes, "its time was dropped")
	}
	if v.DateAsNumber {
		notes = append(notes, "the cell is formatted as a date, and its stored number landed")
	}
	if v.ViewerFormat {
		notes = append(notes, "the cell's format shows by the viewer's settings")
	}
	return text, strings.Join(notes, "; ")
}

// whatBecame says what became of a row that is not a row of data.
func whatBecame(row engine.PreviewRow) string {
	switch row.What {
	case engine.PreviewRowAbove:
		return "above the header"
	case engine.PreviewRowHeader:
		return "the header"
	case engine.PreviewRowBlank:
		return "blank"
	case engine.PreviewRowBelow:
		return "below the end"
	case engine.PreviewRowDropped:
		return "dropped by " + row.Rule
	case engine.PreviewRowHeading:
		return "a heading, " + strconv.Quote(cut(row.Text)) + ", for " + row.Rule
	case engine.PreviewRowLacks:
		return "has no " + row.Rule + ", which every_row_has asks of every row: a run fails"
	case engine.PreviewRowEnd:
		return "the end, by " + row.Rule
	}
	return row.What
}

// sheetRows goes through a sheet row by row: what became of each, and each
// value of a row of data as the sheet stores it and as it becomes.
func sheetRows(b *bufio.Writer, sheet engine.PreviewSheet) {
	if len(sheet.Rows) == 0 {
		return
	}
	fmt.Fprint(b, "\n  Row by row, each value as the sheet stores it and as it becomes:\n")
	for _, row := range sheet.Rows {
		rows := rowsText(row.Row, row.Last)
		if row.Hidden {
			rows += " (hidden)"
		}
		switch {
		case row.What != engine.PreviewRowRead:
			line := fmt.Sprintf("    %s: %s", rows, whatBecame(row))
			if len(row.Cells) > 0 && row.What != engine.PreviewRowHeading {
				line += ":  " + shownCells(row.Cells)
			}
			fmt.Fprintln(b, line)
		case !row.ValuesShown:
			fmt.Fprintf(b, "    %s: read, and not among the rows shown\n", rows)
		default:
			fmt.Fprintf(b, "    %s: read\n", rows)
			w := tabwriter.NewWriter(b, 0, 0, 2, ' ', 0)
			for _, v := range row.Values {
				at, stored := "-", "-"
				if v.Cell != nil {
					at, stored = v.Cell.At, shownCell(*v.Cell)
				}
				text, note := became(v)
				fmt.Fprintf(w, "        %s\t%s\t%s\t%s\t%s\n", v.Column, at, stored, text, note)
			}
			w.Flush()
		}
	}
}

// sheetTable shows the table a sheet gives, a line for each row of data,
// and then the rows not read, by reason.
func sheetTable(b *bufio.Writer, sheet engine.PreviewSheet) {
	type reason struct {
		what  string
		rows  []string
		first string
	}
	var reasons []reason
	var notes []string
	past, gap := int64(0), false
	w := tabwriter.NewWriter(b, 0, 0, 2, ' ', 0)
	headed := false
	for _, row := range sheet.Rows {
		switch {
		case row.What == engine.PreviewRowHeader:
		case row.What != engine.PreviewRowRead:
			what := whatBecame(row)
			if row.What == engine.PreviewRowHeading {
				what = "a heading, for " + row.Rule
			}
			at := -1
			for i := range reasons {
				if reasons[i].what == what {
					at = i
				}
			}
			if at < 0 {
				reasons = append(reasons, reason{what: what, first: shownCells(row.Cells)})
				at = len(reasons) - 1
			}
			reasons[at].rows = append(reasons[at].rows, strings.TrimPrefix(strings.TrimPrefix(rowsText(row.Row, row.Last), "rows "), "row "))
		case !row.ValuesShown:
			past += row.Last - row.Row + 1
			gap = headed
		default:
			if !headed {
				headed = true
				fmt.Fprint(b, "\n  The table:\n")
				line := "    ROW"
				for _, v := range row.Values {
					line += "\t" + v.Column
				}
				fmt.Fprintln(w, line+"\t")
			}
			if gap {
				// Rows of data that are not shown stand between these.
				fmt.Fprint(w, "    ...\t\n")
				gap = false
			}
			line := fmt.Sprintf("    %d", row.Row)
			for _, v := range row.Values {
				text, note := became(v)
				line += "\t" + text
				if note != "" {
					at := "-"
					if v.Cell != nil {
						at = v.Cell.At
					}
					notes = append(notes, fmt.Sprintf("%s, row %d (%s): %s", v.Column, row.Row, at, note))
				}
			}
			fmt.Fprintln(w, line+"\t")
		}
	}
	w.Flush()
	if past > 0 {
		fmt.Fprintf(b, "    and %s of data not among the rows shown\n", numtext.Count(past, "row"))
	}
	for i, note := range notes {
		if i == 0 {
			fmt.Fprint(b, "\n  Of its values:\n")
		}
		fmt.Fprintf(b, "    %s\n", note)
	}
	if len(reasons) > 0 {
		fmt.Fprint(b, "\n  Rows not read, by reason:\n")
		w := tabwriter.NewWriter(b, 0, 0, 2, ' ', 0)
		for _, r := range reasons {
			noun := "rows"
			if len(r.rows) == 1 && !strings.Contains(r.rows[0], " to ") {
				noun = "row"
			}
			fmt.Fprintf(w, "    %s\t%s %s\t%s\n", r.what, noun, cut(strings.Join(r.rows, ", ")), r.first)
		}
		w.Flush()
	}
}

// storedSheet shows a sheet nothing is declared of: its rows' cells.
func storedSheet(b *bufio.Writer, sheet engine.PreviewSheet) {
	if sheet.Note != "" {
		fmt.Fprintf(b, "\n%s: %s.\n", sheetName(sheet), sheet.Note)
		return
	}
	fmt.Fprintf(b, "\n%s: %s a cell.", sheetName(sheet), map[bool]string{true: "1 row holds", false: numtext.Grouped(sheet.RowsRead) + " rows hold"}[sheet.RowsRead == 1])
	if len(sheet.HiddenColumns) > 0 {
		fmt.Fprintf(b, " Hidden: column %s.", strings.Join(sheet.HiddenColumns, ", column "))
	}
	fmt.Fprint(b, "\n")
	for _, row := range sheet.Rows {
		rows := rowsText(row.Row, row.Last)
		if row.Hidden {
			rows += " (hidden)"
		}
		fmt.Fprintf(b, "    %s:  %s\n", rows, shownCells(row.Cells))
	}
}
