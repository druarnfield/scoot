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
// picks, read as CSV or as Parquet (parquet.go). What is not yet built is
// refused by name.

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
	c.format(file)
}

// aKind is a kind with its article, as a sentence names a source of it.
func aKind(kind string) string {
	if kind == SourceSFTP || kind == SourceSSAS {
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
	for _, key := range []string{"format", "except", "no_files", "csv"} {
		if file.seen[key] {
			c.add(file.At(key), "%[1]s: only a pipeline that gives files takes %[1]s", key)
		}
	}
}

// fileStrategies are the strategies built for a pipeline that reads data
// files: full reads every matching file, append leaves the loaded files out,
// and merge reads a changed file again as well. group_replace over a file set
// is not yet built.
var fileStrategies = []string{StrategyFull, StrategyAppend, StrategyMerge}

// fileStrategy checks the strategy of a pipeline that reads data files.
func (c check) fileStrategy(file *PipelineFile) {
	if file.Has("strategy") && slices.Contains(strategies, file.Strategy) && !slices.Contains(fileStrategies, file.Strategy) {
		c.add(file.At("strategy"), "strategy: %s is not yet built for a pipeline that reads data files: only %s are", file.Strategy, keyList(fileStrategies))
		return
	}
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
		c.add(file.At("format"), "format: %s needs columns, the list of every column it loads, each with its type", file.Format)
		return
	case file.Has("columns") && len(file.entries["columns"]) == 0:
		c.add(file.At("columns"), "columns: at least one column is needed")
		return
	}
	c.fileColumnUses(pipeline)
	fileColumns := pipeline.NameParts()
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
			c.namePartEntry(name, entry)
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
		c.foundBy(name, entry, file.CSVKeys().NoHeader)
		c.notAFileColumn(entry, fileColumns)
	}
	if file.Has("columns") && ofTheData == 0 {
		c.add(file.At("columns"), "columns: at least one column of the data is needed: every one listed is a file column")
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
