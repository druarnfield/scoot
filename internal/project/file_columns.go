package project

import (
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/filepattern"
)

// File columns (ADR 0024; file sources spec #394, section 6): the columns of
// the extract whose value scoot takes from the data file or the sheet a row
// came from. A name part is one by being written in the file pattern, and
// its entry in columns may give it a type; the others are entries with from.
// The declaration is the same for every format, and its rules are all here.

// The values of an entry's `from`: what a file column's value is.
const (
	// FromFileName is the data file's whole name under its source's root.
	FromFileName = "file_name"
	// FromSheetName is the name of the sheet a row sat on: format excel's.
	FromSheetName = "sheet_name"
	// FromRowNumber is where a row sits in its file as a person counts it:
	// the record's position from 1 with the header not counted, and in a
	// workbook the sheet's row number.
	FromRowNumber = "row_number"
)

// froms are all of them, in the order a message lists them.
var froms = []string{FromFileName, FromSheetName, FromRowNumber}

// fromRules are what a value of from is called, the type it has when its
// entry gives none, and the types it may be given.
var fromRules = map[string]struct {
	words, byDefault string
	types            []string
}{
	FromFileName:  {"the file's name", definition.NamePartType, textTypes},
	FromSheetName: {"the sheet's name", "nvarchar(31)", textTypes},
	FromRowNumber: {"the row's number", "int", []string{"int", "bigint"}},
}

var textTypes = []string{"char", "varchar", "nchar", "nvarchar"}

// NamePartColumn is the column of one name part.
type NamePartColumn struct {
	Name string
	// Type is the type its entry in columns gives, as the file writes it, or
	// definition.NamePartType, and Format how a date is written in the name.
	Type, Format string
	// Nullable is true unless its entry says nullable: false.
	Nullable bool
}

// FromColumn is one entry of columns with from.
type FromColumn struct {
	Name string
	// From is FromFileName, FromSheetName or FromRowNumber.
	From string
	// Type is the type its entry gives, as the file writes it, or the one
	// such a column has.
	Type     string
	Nullable bool
}

// NamePartColumns are the columns of the name parts in the pipeline's file
// pattern, in its order. They stand after the data's columns (FileColumns).
func (p *Pipeline) NamePartColumns() []NamePartColumn {
	var out []NamePartColumn
	for _, name := range p.NameParts() {
		out = append(out, p.namePartColumn(name))
	}
	return out
}

// SheetParts are the names of the name parts in the pipeline's sheet
// pattern (the excel block's sheets), in its order; none for a pipeline that
// has none.
func (p *Pipeline) SheetParts() []string {
	block := p.File.Excel
	if block == nil || p.File.Format != FormatExcel || !block.Has("sheets") {
		return nil
	}
	pattern, err := filepattern.ParseSheets(block.Sheets)
	if err != nil {
		return nil // it is reported
	}
	return pattern.Parts()
}

// SheetPartColumns are the columns of the name parts in the pipeline's
// sheet pattern, in its order. They stand after those of the file pattern's
// (NamePartColumns), and unlike those their value is a row's and not a data
// file's: they never decide which files are read.
func (p *Pipeline) SheetPartColumns() []NamePartColumn {
	var out []NamePartColumn
	for _, name := range p.SheetParts() {
		out = append(out, p.namePartColumn(name))
	}
	return out
}

// namePartColumn is the column of a name part, of either pattern.
func (p *Pipeline) namePartColumn(name string) NamePartColumn {
	c := NamePartColumn{Name: name, Type: definition.NamePartType, Nullable: true}
	if entry := p.File.entryOf(name); entry != nil {
		if entry.Has("type") {
			c.Type = entry.Type
		}
		c.Format, c.Nullable = entry.Format, entry.nullable()
	}
	return c
}

// FromColumns are the entries of columns with from, in the order the file
// lists them. They stand last in the target definition, after the name
// parts.
func (p *Pipeline) FromColumns() []FromColumn {
	var out []FromColumn
	for _, name := range p.File.entries["columns"] {
		entry := p.File.Columns[name]
		if entry == nil || !entry.seen["from"] || p.isNamePart(name) {
			continue
		}
		c := FromColumn{Name: name, From: entry.From, Type: fromRules[entry.From].byDefault, Nullable: entry.nullable()}
		if entry.Has("type") {
			c.Type = entry.Type
		}
		out = append(out, c)
	}
	return out
}

// isNamePart says whether a column's name is that of a name part, of the
// file pattern or of the sheet pattern.
func (p *Pipeline) isNamePart(name string) bool {
	is := func(part string) bool { return strings.EqualFold(part, name) }
	return slices.ContainsFunc(p.NameParts(), is) || slices.ContainsFunc(p.SheetParts(), is)
}

// entryOf is the entry of columns under a name, whatever its case; nil when
// there is none or it could not be read.
func (f *PipelineFile) entryOf(name string) *ColumnOverride {
	for _, written := range f.entries["columns"] {
		if strings.EqualFold(written, name) {
			return f.Columns[written]
		}
	}
	return nil
}

// nullable says the entry's column may be NULL: a pipeline that reads data
// files says so unless the entry says otherwise.
func (c *ColumnOverride) nullable() bool { return !c.Has("nullable") || c.Nullable }

// onlyKeys reports each key of a file column's entry but those it takes.
// says is why, to follow the key.
func (c check) onlyKeys(entry *ColumnOverride, says string, takes ...string) {
	for key := range entry.seen {
		if !slices.Contains(takes, key) {
			c.add(entry.At(key), "%s: %s", key, says)
		}
	}
}

// namePartEntry checks the entry that gives a name part its type.
func (c check) namePartEntry(name string, entry *ColumnOverride, of string) {
	c.onlyKeys(entry, name+" is a name part of "+of+", and its entry takes type, format and nullable alone", "type", "format", "nullable")
	if entry.seen["type"] && !entry.Has("type") || entry.seen["format"] && !entry.Has("format") {
		return // it could not be read, which is reported
	}
	typ := definition.NamePartType
	if entry.Has("type") {
		typ = entry.Type
		if _, err := definition.ParseWritableType(typ); err != nil {
			c.add(entry.At("type"), "type: %v", err)
			return
		}
	}
	if entry.Has("format") && entry.Format == "" {
		c.add(entry.At("format"), "format: must not be empty")
		return
	}
	for _, p := range conversion.NamePartProblems(typ, entry.Format) {
		c.add(keyAt(&entry.Fields, p), "%s", p.Message)
	}
}

// fromEntry checks an entry with from.
func (c check) fromEntry(name string, entry *ColumnOverride, format string) {
	c.onlyKeys(entry, name+" is given by from:, and its entry takes type and nullable beside it, nothing else", "from", "type", "nullable")
	if !entry.Has("from") {
		return // it could not be read, which is reported
	}
	rule, known := fromRules[entry.From]
	switch {
	case !known:
		c.add(entry.At("from"), "from: %q is not what a file column is taken from; it is %s", entry.From, orList(froms))
		return
	case entry.From == FromSheetName && format != FormatExcel:
		c.add(entry.At("from"), "from: %s is for format: %s alone, and this pipeline's format is %s", FromSheetName, FormatExcel, format)
		return
	case !entry.Has("type"):
		return
	}
	switch t, err := definition.ParseWritableType(entry.Type); {
	case err != nil:
		c.add(entry.At("type"), "type: %v", err)
	case !slices.Contains(rule.types, t.Name):
		c.add(entry.At("type"), "type: %s cannot hold %s: from: %s takes %s", t, rule.words, entry.From, orList(rule.types))
	}
}

// notAFileColumn checks that no column of the data, as an entry's header
// names it, has a file column's name. An entry's own name is told by its
// being listed twice.
func (c check) notAFileColumn(entry *ColumnOverride, fileColumns []string) {
	if !entry.Has("header") {
		return
	}
	for _, header := range entry.Header {
		at := slices.IndexFunc(fileColumns, func(name string) bool { return strings.EqualFold(name, strings.TrimSpace(header)) })
		if at >= 0 {
			c.add(entry.At("header"), "header: %q would be a column of the data, and %s is a file column: give the file column another name", header, fileColumns[at])
		}
	}
}

// fileColumnUses checks where the pipeline names its file columns (the table
// of section 6): in clustered_index and key any may stand, in group_by all
// but the row's number, and as the watermark only a name part that is a date
// or a whole number. A key its strategy does not take is reported as that.
func (c check) fileColumnUses(pipeline *Pipeline) {
	file := &pipeline.File
	from := func(column string) (string, bool) {
		columns := pipeline.FromColumns()
		at := slices.IndexFunc(columns, func(f FromColumn) bool { return strings.EqualFold(f.Name, column) })
		if at < 0 {
			return "", false
		}
		return columns[at].From, true
	}
	if file.Strategy == StrategyGroupReplace && file.Has("group_by") {
		for i, column := range file.GroupBy {
			if of, _ := from(column); of == FromRowNumber {
				c.add(file.ItemAt("group_by", i), "group_by: %s is the row's number (from: %s), and no two rows of a data file share one: it cannot be a grouping column", column, of)
			}
		}
	}
	if file.Strategy != StrategyMerge || !file.Has("watermark") {
		return
	}
	at, column := file.At("watermark"), file.Watermark
	if of, is := from(column); is {
		if rule, known := fromRules[of]; known {
			c.add(at, "watermark: %s is %s (from: %s): of the file columns only a name part that is a date or a whole number can be a watermark", column, rule.words, of)
		}
		return
	}
	for _, part := range append(pipeline.NamePartColumns(), pipeline.SheetPartColumns()...) {
		if !strings.EqualFold(part.Name, column) {
			continue
		}
		if t, err := definition.ParseWritableType(part.Type); err == nil && slices.Contains(textTypes, t.Name) {
			c.add(at, "watermark: %s is a name part loaded as text: give it a type under columns, a date with its format or a whole number", column)
		}
	}
}
