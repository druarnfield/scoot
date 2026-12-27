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
// database.
func (c check) parquetColumns(pipeline *Pipeline) {
	file := &pipeline.File
	if !file.seen["columns"] {
		return
	}
	if file.Has("columns") && len(file.entries["columns"]) == 0 {
		c.add(file.At("columns"), "columns: it lists no column: list each column the pipeline loads, or leave columns out to load every column of the files")
		return
	}
	parts := pipeline.NameParts()
	seen := map[string]bool{}
	for _, name := range file.entries["columns"] {
		entry := file.Columns[name]
		if entry == nil {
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
		case slices.ContainsFunc(parts, func(part string) bool { return strings.EqualFold(part, name) }):
			c.add(entry.Pos(), "%s: it is a name part of files, and giving one a type is not yet built: it is loaded as %s with no entry here, so take the entry out",
				name, definition.NamePartType)
		case entry.Has("type"):
			if _, err := definition.ParseWritableType(entry.Type); err != nil {
				c.add(entry.At("type"), "type: %v", err)
			}
		}
	}
}
