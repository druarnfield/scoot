package project

import (
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
)

// parquetColumns checks the columns of a pipeline that reads Parquet files
// (file sources spec #394, section 9, ADR 0025). A Parquet file states its
// columns' types, so columns may be left out, and every column of the files
// then loads under its file's type. Where it is given it is every column the
// pipeline loads, and an entry may give no type. One that does is a column
// override: any type scoot can write, as on a pipeline that reads a
// database. File columns are declared as they are for every format.
func (c check) parquetColumns(pipeline *Pipeline) {
	file := &pipeline.File
	if !file.seen["columns"] {
		// Its name parts are file columns all the same.
		c.fileColumnUses(pipeline)
		return
	}
	if file.Has("columns") && len(file.entries["columns"]) == 0 {
		c.add(file.At("columns"), "columns: it lists no column: list each column the pipeline loads, or leave columns out to load every column of the files")
		return
	}
	c.fileColumnUses(pipeline)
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
			c.namePartEntry(name, entry, "files")
			continue
		case entry.seen["from"]:
			c.fromEntry(name, entry, file.Format)
			continue
		}
		ofTheData++
		c.parquetEntry(entry)
	}
	if file.Has("columns") && ofTheData == 0 {
		// The list is the whole table where it is given, so it does not mean
		// every column of the files with these beside them.
		c.add(file.At("columns"), "columns: every column listed is a file column, and where columns is given it is every column the pipeline loads: list the columns of the data too, each of which may be its name alone")
	}
}

// parquetEntry checks the entry of a column of the data. A Parquet file's
// values are typed and its columns are found by their names, so the keys
// that say how text is read or where a column stands are not for it.
func (c check) parquetEntry(entry *ColumnOverride) {
	for _, key := range []string{"header", "column"} {
		if entry.seen[key] {
			c.add(entry.At(key), "%s: a column of a %s file is found by its name alone", key, FormatParquet)
		}
	}
	for _, key := range append(slices.Clone(conversionKeyNames), "format") {
		if entry.seen[key] {
			c.add(entry.At(key), "%[1]s: a column of a %[2]s file takes no %[1]s: its values have the type the file states, and type: converts them to another", key, FormatParquet)
		}
	}
	c.formatColumnKeys(entry, FormatParquet)
	if entry.Has("type") {
		if _, err := definition.ParseWritableType(entry.Type); err != nil {
			c.add(entry.At("type"), "type: %v", err)
		}
	}
}
