package project

import (
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/filepattern"
)

// The rules of a pipeline that reads data files (file sources spec #394,
// sections 4, 5, 7 and 18), as far as they are built: the files a pattern
// picks, read as CSV, as a workbook's sheet table or as Parquet
// (parquet.go). What is not yet built is refused by name.

// fileKeys checks that a pipeline on a file source says what it reads with
// files and format, and nothing else.
func (c check) fileKeys(file *PipelineFile, kind string) {
	if !file.seen["files"] {
		named := false
		for _, key := range []string{"table", "query", "query_file"} {
			if file.seen[key] {
				c.add(file.At(key), "%s: %s source has no source objects and takes no query: give files and format", key, aKind(kind))
				named = true
			}
		}
		if !named {
			c.exactlyOne(&file.Fields, "", readKeys)
		}
		return
	}
	c.exactlyOne(&file.Fields, "", readKeys)
	c.filePattern(file)
	c.settledFor(file)
	c.format(file)
}

// aKind is a kind with its article, as a sentence names a source of it.
func aKind(kind string) string {
	if kind == SourceSFTP || kind == SourceSSAS || kind == SourceFTP || kind == SourceS3 {
		return "an " + kind
	}
	return "a " + kind
}

// NoFilesOK is the one value of no_files.
const NoFilesOK = "ok"

// filePattern checks the file pattern and the keys that go with it.
func (c check) filePattern(file *PipelineFile) {
	if file.Has("files") {
		if _, err := filepattern.Parse(file.Files); err != nil {
			c.add(file.At("files"), "files: %v", err)
		}
	}
	for i, written := range file.Except {
		if !file.Has("except") {
			break // an entry could not be read, which is reported
		}
		at := file.ItemAt("except", i)
		pattern, err := filepattern.Parse(written)
		switch {
		case err != nil:
			c.add(at, "except: %v", err)
		case len(pattern.Parts()) > 0:
			c.add(at, "except: %q holds the name part {%s}, and a data file left out gives no row a value: write * for any text", written, pattern.Parts()[0])
		}
	}
	if file.Has("no_files") && file.NoFiles != NoFilesOK {
		c.add(file.At("no_files"), "no_files: %q is not a value of it; it is %s, or the key is left out", file.NoFiles, NoFilesOK)
	}
}

// NameParts are the names of the name parts in the pipeline's file pattern,
// in its order; none for a pipeline that reads no data file.
func (p *Pipeline) NameParts() []string {
	pattern, err := filepattern.Parse(p.File.Files)
	if err != nil {
		return nil // it is reported, or there is no pattern
	}
	return pattern.Parts()
}

// format checks the format, which is compulsory and never taken from a
// file's ending.
func (c check) format(file *PipelineFile) {
	switch {
	case !file.seen["format"]:
		c.add(file.At("files"), "files: needs format: %s", orList(formats))
	case !file.Has("format"):
		// It could not be read, which is reported.
	case !slices.Contains(formats, file.Format):
		c.add(file.At("format"), "format: %q is not a format; it is %s", file.Format, orList(formats))
	case !slices.Contains(builtFormats, file.Format):
		c.add(file.At("format"), "format: %s is not yet built: this engine reads only %s", file.Format, keyList(builtFormats))
	}
}

// orList is a list of words for a message: a, b or c.
func orList(words []string) string {
	last := len(words) - 1
	return strings.Join(words[:last], ", ") + " or " + words[last]
}

// noFiles refuses the keys of a pipeline that reads data files on a source
// that is not a file source.
func (c check) noFiles(file *PipelineFile, source *Source) {
	if file.seen["files"] {
		c.add(file.At("files"), "files: only a file source takes files, and %s is of type %s", source.Name, source.Type)
		return
	}
	for _, key := range []string{"format", "except", "no_files", "settled_for", "csv", "excel"} {
		if file.seen[key] {
			c.add(file.At(key), "%[1]s: only a pipeline that gives files takes %[1]s", key)
		}
	}
}

// fileStrategy checks the strategy of a pipeline that reads data files.
func (c check) fileStrategy(file *PipelineFile) {
	if file.seen["overlap"] && file.Strategy == StrategyMerge {
		// The other rules of an overlap would ask for what it cannot use.
		c.add(file.At("overlap"), "overlap: a pipeline that reads data files takes no overlap: its watermark is only the age of a row and limits nothing, so there is nothing to count back from")
		seen := file.seen["overlap"]
		file.seen["overlap"] = false
		defer func() { file.seen["overlap"] = seen }()
	}
	c.strategy(file, false)
}

// fileColumns checks the columns of a pipeline that reads data files, which
// are every column it loads. A CSV file states no type, so each entry gives
// one, from the families a value that arrives as text is read by (ADR 0026).
// A file column is no column of the data, and its entry has rules of its own.
func (c check) fileColumns(pipeline *Pipeline) {
	file := &pipeline.File
	if !slices.Contains(builtFormats, file.Format) {
		return // the format is reported, and says what its columns need
	}
	if file.Format == FormatParquet {
		c.parquetColumns(pipeline)
		return
	}
	switch {
	case !file.seen["columns"]:
		c.add(file.At("format"), needsColumns, file.Format)
		return
	case file.Has("columns") && len(file.entries["columns"]) == 0:
		c.add(file.At("columns"), "columns: at least one column is needed")
		return
	}
	c.fileColumnUses(pipeline)
	fileColumns := append(pipeline.NameParts(), pipeline.SheetParts()...)
	for _, column := range pipeline.FromColumns() {
		fileColumns = append(fileColumns, column.Name)
	}
	ofTheData := 0
	seen := map[string]bool{}
	for _, name := range file.entries["columns"] {
		entry := file.Columns[name]
		if entry == nil {
			ofTheData++
			continue // it could not be read, which is reported
		}
		folded := strings.ToLower(name)
		switch {
		case name == "":
			c.add(entry.Pos(), "columns: a column name must not be empty")
		case seen[folded]:
			c.add(entry.Pos(), "columns: %q is listed twice; columns match ignoring case", name)
		}
		seen[folded] = true
		switch {
		case pipeline.isNamePart(name):
			of := "files"
			if slices.ContainsFunc(pipeline.SheetParts(), func(part string) bool { return strings.EqualFold(part, name) }) {
				of = "sheets"
			}
			c.namePartEntry(name, entry, of)
			continue
		case entry.seen["from"]:
			c.fromEntry(name, entry, file.Format)
			continue
		}
		ofTheData++
		if entry.seen["format"] {
			c.add(entry.At("format"), "format: only a name part of files takes format: how a column's dates are written is formats:, a list")
		}
		switch {
		case !entry.seen["type"]:
			c.add(entry.Pos(), "%s: a column of a %s file needs a type", name, file.Format)
		case entry.Has("type"):
			if c.fileColumnType(entry, file.Format) {
				c.conversionKeys(entry, conversion.Spec{Type: entry.Type, Keys: entry.conversionKeys(), Block: pipeline.FileBlock()})
			}
		}
		if file.Format != FormatExcel {
			c.foundBy(name, entry, file.Format, file.CSVKeys().NoHeader)
		} else if c.sheetColumn(name, entry, pipeline) {
			c.foundBy(name, entry, file.Format, pipeline.SheetTable().NoHeader)
		}
		c.notAFileColumn(entry, fileColumns)
		c.formatColumnKeys(entry, file.Format)
	}
	c.sheetColumnsFound(pipeline)
	if file.Has("columns") && ofTheData == 0 {
		c.add(file.At("columns"), "columns: at least one column of the data is needed: every one listed is a file column")
	}
}

// formatColumnKeys refuses an entry's keys that its pipeline's format does
// not take.
func (c check) formatColumnKeys(entry *ColumnOverride, format string) {
	if format != FormatExcel {
		if entry.seen["serials"] {
			c.add(entry.At("serials"), "serials: only a column of a workbook takes serials: no value of a %s file is a stored number", format)
		}
		if entry.seen["short_date"] {
			c.add(entry.At("short_date"), "short_date: only a column of a workbook takes short_date: no value of a %s file is a stored number under a number format", format)
		}
		c.workbookKeys(entry, format)
	}
}

// excelBlock checks the excel block, which belongs to format excel and
// which that format needs: the sheet and its rows here, and the
// conversion's keys by the conversion's own rules (ADR 0026).
func (c check) excelBlock(pipeline *Pipeline) {
	file := &pipeline.File
	if file.seen["excel"] && file.Has("format") && slices.Contains(formats, file.Format) && file.Format != FormatExcel {
		c.add(file.At("excel"), "excel: is the block of format: excel, and this pipeline's format is %s", file.Format)
		return
	}
	if file.Format != FormatExcel || !file.Has("format") {
		return
	}
	if !file.seen["excel"] {
		c.add(file.At("format"), "%s", needsExcelBlock)
		return
	}
	if file.Excel == nil {
		return // it could not be read, which is reported
	}
	c.sheetTable(pipeline)
	if file.Excel.Password.IsLiteral() {
		c.add(file.Excel.Password.Pos, "password: a literal password is refused; give it as {env: NAME} and set that environment variable")
	}
	for _, p := range conversion.BlockProblems(pipeline.FileBlock()) {
		c.add(keyAt(&file.Excel.Fields, p), "%s", p.Message)
	}
}

// sheetTable checks what an excel block says of the sheet and its rows
// (file sources spec #394, section 10).
func (c check) sheetTable(pipeline *Pipeline) {
	block := pipeline.File.Excel
	c.sheetLayout(pipeline)
	if block.Has("sheet") && strings.TrimSpace(block.Sheet) == "" {
		c.add(block.At("sheet"), "sheet: a sheet's name or pattern cannot be empty: leave the key out to read the one sheet of a workbook that has one")
	}
	if block.Has("every_row_has") && len(block.EveryRowHas) == 0 {
		c.add(block.At("every_row_has"), "every_row_has: at least one column is needed: without one a total row would load as data")
	}
	for i, name := range block.EveryRowHas {
		if !block.Has("every_row_has") {
			break // an entry could not be read, which is reported
		}
		if why := pipeline.notOfTheRow(name); why != "" {
			c.add(block.ItemAt("every_row_has", i), "every_row_has: %s", why)
			continue
		}
		for _, column := range pipeline.FileColumns() {
			if strings.EqualFold(column.Name, name) && column.Optional {
				c.add(block.ItemAt("every_row_has", i), "every_row_has: %s is optional, so a workbook may lack it, and every row would then fail", name)
			}
		}
	}
	for i, text := range block.DropRows {
		if block.Has("drop_rows") && strings.TrimSpace(text) == "" {
			c.add(block.ItemAt("drop_rows", i), "drop_rows: a text cannot be empty: a blank row is dropped unasked")
		}
	}
	if block.Has("ends_at") && strings.TrimSpace(block.EndsAt) == "" {
		c.add(block.At("ends_at"), "ends_at: the text cannot be empty: ends_at_blank_row: true ends the table at the first blank row")
	}
	if block.Has("ends_at") && block.EndsAtBlankRow {
		c.add(block.At("ends_at_blank_row"), "ends_at_blank_row: the table ends at ends_at or at the first blank row, not both")
	}
}

// conversionKeys checks an entry's own keys of the conversion against its
// type and the block's keys (ADR 0026).
func (c check) conversionKeys(entry *ColumnOverride, spec conversion.Spec) {
	for _, p := range conversion.Problems(spec) {
		c.add(keyAt(&entry.Fields, p), "%s", p.Message)
	}
}

// keyAt is where a problem of the conversion's keys is: at its key, or at
// the entry of its list.
func keyAt(fields *Fields, p conversion.Problem) Pos {
	if p.Item >= 0 {
		return fields.ItemAt(p.Key, p.Item)
	}
	return fields.At(p.Key)
}

// conversionKeyNames are the keys of the conversion an entry of columns
// takes, in the order a message lists them.
var conversionKeyNames = []string{"decimal_mark", "thousands_mark", "negative", "symbols", "percent", "duration", "formats", "yes", "no"}

// fileColumnKeyNames are every key only a column of a pipeline that reads
// data files takes.
var fileColumnKeyNames = append(append(slices.Clone(conversionKeyNames), "serials", "short_date"), workbookColumnKeys...)

// fileColumnType checks the type of a column read from text, and says
// whether it is one.
func (c check) fileColumnType(entry *ColumnOverride, format string) bool {
	t, err := definition.ParseWritableType(entry.Type)
	switch {
	case err != nil:
		c.add(entry.At("type"), "type: %v", err)
	case t.Name == "binary" || t.Name == "varbinary":
		c.add(entry.At("type"), "type: %s is in no family of types a %s value is read as: binary and varbinary are refused", t, format)
	default:
		return true
	}
	return false
}
