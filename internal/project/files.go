package project

import (
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
)

// The rules of a pipeline that reads data files (file sources spec #394,
// sections 4, 5, 7 and 18), as far as they are built: one file by its path,
// read as CSV, under full. What is not yet built is refused by name.

// fileKeys checks that a pipeline on a file source says what it reads with
// files and format, and nothing else.
func (c check) fileKeys(file *PipelineFile, kind string) {
	if !file.seen["files"] {
		named := false
		for _, key := range []string{"table", "query", "query_file"} {
			if file.seen[key] {
				c.add(file.At(key), "%s: a %s source has no source objects and takes no query: give files and format", key, kind)
				named = true
			}
		}
		if !named {
			c.exactlyOne(&file.Fields, "", readKeys)
		}
		return
	}
	c.exactlyOne(&file.Fields, "", readKeys)
	if file.Has("files") {
		c.filePattern(file)
	}
	c.format(file)
}

// patternSigns are the characters that make a file pattern more than the
// path of one file: the wildcards, the sign that makes one literal, and the
// brackets of a name part.
const patternSigns = "*?~{}"

// filePattern checks the file pattern. Only the path of one file is built.
func (c check) filePattern(file *PipelineFile) {
	at, written := file.At("files"), file.Files
	switch sign := strings.IndexAny(written, patternSigns); {
	case strings.TrimSpace(written) == "":
		c.add(at, "files: must not be empty")
	case strings.HasPrefix(written, "/"):
		c.add(at, "files: %q starts with /: a file's name is written from the source's root", written)
	case slices.Contains(strings.Split(written, "/"), ".."):
		c.add(at, "files: %q holds ..: a file's name is written from the source's root, and never leaves it", written)
	case sign >= 0:
		c.add(at, "files: a file pattern is not yet built: give the path of one file, with no %q in it", written[sign:sign+1])
	}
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
	} else if file.seen["format"] {
		c.add(file.At("format"), "format: only a pipeline that gives files takes format")
	}
}

// fileStrategy checks the strategy of a pipeline that reads data files. The
// others need the list of loaded files, which is not yet built.
func (c check) fileStrategy(file *PipelineFile) {
	if file.Has("strategy") && slices.Contains(strategies, file.Strategy) && file.Strategy != StrategyFull {
		c.add(file.At("strategy"), "strategy: %s is not yet built for a pipeline that reads data files: only %s is", file.Strategy, StrategyFull)
		return
	}
	c.strategy(file, false)
}

// fileColumns checks the columns of a pipeline that reads data files, which
// are every column it loads. A CSV file states no type, so each entry gives
// one, from the families a value that arrives as text is read by (ADR 0026).
func (c check) fileColumns(file *PipelineFile) {
	if !slices.Contains(builtFormats, file.Format) {
		return // the format is reported, and says what its columns need
	}
	switch {
	case !file.seen["columns"]:
		c.add(file.At("format"), "format: %s needs columns, the list of every column it loads, each with its type", file.Format)
		return
	case file.Has("columns") && len(file.entries["columns"]) == 0:
		c.add(file.At("columns"), "columns: at least one column is needed")
		return
	}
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
		case !entry.seen["type"]:
			c.add(entry.Pos(), "%s: a column of a %s file needs a type", name, file.Format)
		case entry.Has("type"):
			c.fileColumnType(entry, file.Format)
		}
	}
}

// fileColumnType checks the type of a column read from text.
func (c check) fileColumnType(entry *ColumnOverride, format string) {
	t, err := definition.ParseWritableType(entry.Type)
	switch {
	case err != nil:
		c.add(entry.At("type"), "type: %v", err)
	case t.Name == "binary" || t.Name == "varbinary":
		c.add(entry.At("type"), "type: %s is in no family of types a %s value is read as: binary and varbinary are refused", t, format)
	case t.Name == "uniqueidentifier":
		c.add(entry.At("type"), "type: uniqueidentifier is not yet built for a %s column", format)
	}
}
