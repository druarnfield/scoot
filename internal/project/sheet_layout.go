package project

import (
	"regexp"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/filepattern"
)

// The layout keys of a sheet laid out for a reader (file sources spec #394,
// sections 6 and 10): which sheets are read and where on them, how deep the
// header is, and the columns that do not come from one cell of the row.

// workbookColumnKeys are the keys only a workbook's column takes: those of
// a column that does not come from one cell of its row.
var workbookColumnKeys = []string{"fill_down", "heading_in", "like", "right_of"}

// maxHeaderRows is how deep a header may be declared.
const maxHeaderRows = 10

// namePartWritten is a name part as a pattern writes one.
var namePartWritten = regexp.MustCompile(`\{[^{}]*\}`)

// sheetLayout checks the excel block's keys of where scoot looks.
func (c check) sheetLayout(pipeline *Pipeline) {
	block := pipeline.File.Excel
	if block.Has("sheet") && namePartWritten.MatchString(block.Sheet) {
		c.add(block.At("sheet"), "sheet: %q holds a name part, and sheet reads one sheet, whose name is the same for every row: sheets reads every sheet that fits, and takes name parts", block.Sheet)
	}
	if block.Has("sheets") {
		c.sheetPattern(pipeline)
	}
	if block.Has("header_rows") && (block.HeaderRows < 0 || block.HeaderRows > maxHeaderRows) {
		c.add(block.At("header_rows"), "header_rows: %d is not how deep a header is: it is 1 to %d rows, or 0 for a sheet table with no header", block.HeaderRows, maxHeaderRows)
	}
	var narrows []string
	for _, key := range []string{"excel_table", "named_range", "range"} {
		if block.seen[key] {
			narrows = append(narrows, key)
		}
	}
	slices.SortFunc(narrows, func(a, b string) int { return block.At(a).Line - block.At(b).Line })
	if len(narrows) > 1 {
		c.add(block.At(narrows[1]), "%s: %s already says where to look: the block takes one of excel_table, named_range and range", narrows[1], narrows[0])
	}
	for key, value := range map[string]string{"excel_table": block.ExcelTable, "named_range": block.NamedRange} {
		if block.Has(key) && strings.TrimSpace(value) == "" {
			c.add(block.At(key), "%s: a name cannot be empty", key)
		}
	}
	if block.Has("excel_table") {
		for _, key := range []string{"sheet", "sheets"} {
			if block.seen[key] {
				c.add(block.At(key), "%s: an Excel table's name is one in its whole workbook, so excel_table says which sheet is read: leave %s out", key, key)
			}
		}
	}
	if block.Has("range") {
		if _, err := filepattern.ParseRange(block.Range); err != nil {
			c.add(block.At("range"), "range: %v", err)
		}
	}
}

// sheetPattern checks the pattern of sheets and its name parts.
func (c check) sheetPattern(pipeline *Pipeline) {
	block := pipeline.File.Excel
	if block.seen["sheet"] {
		c.add(block.At("sheets"), "sheets: the block takes sheet, for one sheet, or sheets, for every sheet that fits, not both")
	}
	pattern, err := filepattern.ParseSheets(block.Sheets)
	if err != nil {
		c.add(block.At("sheets"), "sheets: %v", err)
		return
	}
	for _, part := range pattern.Parts() {
		if slices.ContainsFunc(pipeline.NameParts(), func(of string) bool { return strings.EqualFold(of, part) }) {
			c.add(block.At("sheets"), "sheets: the name part {%s} is in files too: one name is used in files or in the sheet pattern, not both, since each is one column", part)
		}
	}
}

// notOfTheRow says why a column cannot be named in a rule about a sheet's
// rows, which look at cells; empty for a column that is a cell of the row.
func (p *Pipeline) notOfTheRow(name string) string {
	is := func(other string) bool { return strings.EqualFold(other, name) }
	switch {
	case slices.ContainsFunc(p.NameParts(), is):
		return name + " is a file column, a name part of files, and a rule about a sheet's rows looks at their cells"
	case slices.ContainsFunc(p.SheetParts(), is):
		return name + " is a file column, a name part of sheets, and a rule about a sheet's rows looks at their cells"
	}
	entry := p.File.entryOf(name)
	switch {
	case entry == nil:
		return name + " is not a column the pipeline lists"
	case entry.seen["from"]:
		return name + " is a file column (from: " + entry.From + "), and a rule about a sheet's rows looks at their cells"
	case entry.seen["heading_in"]:
		return name + " is the heading above a block of rows (heading_in), which is no cell of a row"
	case entry.seen["right_of"]:
		return name + " is the cell beside a label above the table (right_of), which is no cell of a row"
	}
	return ""
}

// sheetColumn checks the keys of a workbook's column that say where its
// value comes from, and says whether it is a cell of the row.
func (c check) sheetColumn(name string, entry *ColumnOverride, pipeline *Pipeline) (ofCell bool) {
	headerless := pipeline.SheetTable().NoHeader
	other := func(why string, keys ...string) {
		for _, with := range keys {
			if entry.seen[with] {
				c.add(entry.At(with), "%s: %s %s, and takes no %s", with, name, why, with)
			}
		}
	}
	if entry.seen["like"] && !entry.seen["heading_in"] {
		c.add(entry.At("like"), "like: is the pattern a heading reads like, and goes with heading_in")
	}
	if entry.Has("like") && strings.TrimSpace(entry.Like) == "" {
		c.add(entry.At("like"), "like: the pattern cannot be empty: leave the key out and any row whose only text is in the column is a heading")
	}
	switch {
	case entry.seen["heading_in"]:
		other("is the heading above a block of rows (heading_in)", "header", "column", "optional", "fill_down", "right_of")
		if !entry.Has("heading_in") {
			break
		}
		switch why := pipeline.notOfTheRow(entry.HeadingIn); {
		case strings.TrimSpace(entry.HeadingIn) == "":
			c.add(entry.At("heading_in"), "heading_in: names the column a heading stands in, and cannot be empty")
		case strings.EqualFold(entry.HeadingIn, name):
			c.add(entry.At("heading_in"), "heading_in: %s cannot take the headings that stand in itself: it names another column, the one of the sheet that a heading is written in", name)
		case why != "":
			c.add(entry.At("heading_in"), "heading_in: %s", why)
		}
		return false
	case entry.seen["right_of"]:
		other("is the cell beside a label above the table (right_of)", "header", "column", "optional", "fill_down")
		switch {
		case entry.Has("right_of") && strings.TrimSpace(entry.RightOf) == "":
			c.add(entry.At("right_of"), "right_of: the label cannot be empty")
		case headerless:
			c.add(entry.At("right_of"), "right_of: header_rows: 0 says the sheet table has no header, so no row stands above the table for a label to be in")
		}
		return false
	}
	return true
}

// sheetColumnsFound checks that a header can be found: some column of the
// row must be found by its header.
func (c check) sheetColumnsFound(pipeline *Pipeline) {
	file := &pipeline.File
	if file.Format != FormatExcel || pipeline.SheetTable().NoHeader {
		return
	}
	cells := 0
	for _, column := range pipeline.FileColumns() {
		if column.HeadingIn != "" || column.RightOf != "" {
			continue
		}
		if cells++; column.Position == 0 || len(column.Header) > 0 {
			return
		}
	}
	if cells > 0 {
		c.add(file.At("columns"), "columns: every column is found by its letter alone, so no row can be told to be the header: give one its header, or say header_rows: 0 in the excel block for a sheet table with none")
	}
}

// workbookKeys refuses the keys of a workbook's column on a column of any
// other format.
func (c check) workbookKeys(entry *ColumnOverride, format string) {
	for _, key := range workbookColumnKeys {
		if entry.seen[key] {
			c.add(entry.At(key), "%s: only a column of a workbook takes %s, and this pipeline's format is %s", key, key, format)
		}
	}
}
