package project

import (
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The rules of a pipeline on an SSAS source (SSAS spec, section 2).

// statementExtensions are the extensions of a query file that holds a DAX or
// MDX statement.
var statementExtensions = []string{"." + LanguageDAX, "." + LanguageMDX}

func isLanguage(s string) bool { return s == LanguageDAX || s == LanguageMDX }

// statementKeys checks that the pipeline gives its statement, and gives it
// once.
func (c check) statementKeys(file *PipelineFile) {
	if file.seen["table"] {
		c.add(file.At("table"), "table: an ssas source has no source objects; give the statement as query or query_file")
		return
	}
	c.readKeys(file, "query", "query_file")
}

// language checks the pipeline's language and returns it, or nothing when it
// is not settled. It is never read from the statement, nor from a
// chunks.query_file.
func (c check) language(file *PipelineFile) string {
	var fromFile string
	if ext := path.Ext(file.QueryFile); file.Has("query_file") && slices.Contains(statementExtensions, ext) {
		fromFile = strings.TrimPrefix(ext, ".")
	}
	switch {
	case !file.seen["language"]:
		if file.seen["query"] && !file.seen["query_file"] {
			c.add(file.At("query"), "language: needed with an inline query: %s or %s", LanguageDAX, LanguageMDX)
		}
		return fromFile
	case !file.Has("language"):
		return fromFile // it could not be read, which is reported
	case !isLanguage(file.Language):
		c.add(file.At("language"), "language: %q is not a language; it is %s or %s", file.Language, LanguageDAX, LanguageMDX)
		return fromFile
	case fromFile != "" && fromFile != file.Language:
		c.add(file.At("language"), "language: %s does not agree with query_file, which ends in .%s", file.Language, fromFile)
		return ""
	}
	return file.Language
}

// ssasOnly refuses the keys that only a pipeline on an SSAS source takes.
func (c check) ssasOnly(file *PipelineFile) {
	for _, key := range []string{"language", "chunks", "rename", "time_limit_minutes"} {
		if file.seen[key] {
			c.add(file.At(key), "%[1]s: only an ssas source takes %[1]s", key)
		}
	}
}

// chunks checks where the chunk values come from and returns the values
// statement, if that is where. A values statement is in the pipeline's
// language, which is empty when it is not settled.
func (c check) chunks(file *PipelineFile, language string) string {
	chunks := file.Chunks
	if chunks == nil {
		return ""
	}
	if c.exactlyOne(&chunks.Fields, "chunks: ", []string{"values", "query", "query_file"}) {
		switch listed := chunks.seen["values"]; {
		case listed && !chunks.seen["type"]:
			c.add(chunks.At("values"), "chunks: values needs type: %s, %s or %s", ChunkText, ChunkInteger, ChunkDate)
		case !listed && chunks.seen["type"]:
			c.add(chunks.At("type"), "chunks: type: goes with values only; the type of a values statement's chunk values is that of its one column")
		}
	}
	c.chunkValues(chunks)

	var statement string
	if chunks.Has("query") {
		statement = chunks.Query
		if strings.TrimSpace(statement) == "" {
			c.add(chunks.At("query"), "chunks: query: must not be empty")
		}
	}
	if chunks.Has("query_file") {
		extensions := statementExtensions
		if language != "" {
			extensions = []string{"." + language}
		}
		statement = c.queryFile(chunks.At("query_file"), "chunks: query_file", chunks.QueryFile, extensions)
	}
	key := givenQuery(&chunks.Fields)
	c.readOnly(chunks.At(key), "chunks: "+key, statement, language)
	if form := placeholderIn(statement); form != "" {
		c.add(chunks.At(key), "chunks: %s: holds the placeholder %s, which stands for a chunk value; a values statement is what returns them", key, form)
	}
	return statement
}

// chunkValues checks a list of chunk values: at least one, each of the
// declared type and none twice. A null is refused when the file is read.
func (c check) chunkValues(chunks *Chunks) {
	if chunks.Has("type") && !slices.Contains([]string{ChunkText, ChunkInteger, ChunkDate}, chunks.Type) {
		c.add(chunks.At("type"), "chunks: type: %q is not a type of chunk value; it is %s, %s or %s", chunks.Type, ChunkText, ChunkInteger, ChunkDate)
	}
	if !chunks.Has("values") {
		return
	}
	if len(chunks.Values) == 0 {
		c.add(chunks.At("values"), "chunks: values: at least one chunk value is needed")
	}
	seen := map[any]bool{}
	for i, written := range chunks.Values {
		var value any = written
		var fault string
		switch chunks.Type {
		case ChunkInteger:
			n, err := strconv.ParseInt(written, 10, 64)
			if err != nil || !wholeNumber.MatchString(written) {
				fault = "a whole number"
			}
			value = n
		case ChunkDate:
			day, err := time.Parse(time.DateOnly, written)
			if err != nil {
				fault = "a date; write it yyyy-mm-dd"
			}
			value = day
		}
		switch {
		case fault != "":
			c.add(chunks.ItemAt("values", i), "chunks: values: %q is not %s", written, fault)
			continue
		case seen[value]:
			c.add(chunks.ItemAt("values", i), "chunks: values: %q is listed twice", written)
		}
		seen[value] = true
	}
}

// The placeholder: where a chunk value goes in a statement, as a literal of
// the statement's language or as its bare text.
const (
	PlaceholderLiteral = "<<chunk>>"
	PlaceholderRaw     = "<<chunk:raw>>"
)

// placeholderIn is the form of the placeholder a statement holds, or nothing.
func placeholderIn(statement string) string {
	for _, form := range []string{PlaceholderLiteral, PlaceholderRaw} {
		if strings.Contains(statement, form) {
			return form
		}
	}
	return ""
}

// placeholder checks that the statement holds the placeholder exactly when
// the pipeline has chunks.
func (c check) placeholder(file *PipelineFile, statement string) {
	if strings.TrimSpace(statement) == "" {
		return // it is missing or could not be read, which is reported
	}
	key := givenQuery(&file.Fields)
	switch form := placeholderIn(statement); {
	case form == "" && file.seen["chunks"]:
		c.add(file.At(key), "%s: the pipeline has chunks and its statement holds no placeholder; write %s or %s where the chunk value goes",
			key, PlaceholderLiteral, PlaceholderRaw)
	case form != "" && !file.seen["chunks"]:
		c.add(file.At(key), "%s: the statement holds the placeholder %s and the pipeline has no chunks to fill it from", key, form)
	}
}

// givenQuery is the key a mapping gives its statement under.
func givenQuery(fields *Fields) string {
	if fields.Has("query_file") {
		return "query_file"
	}
	return "query"
}

// rename checks the new column names. That two columns end up with one name
// can only be told in full once the server's are known; two entries giving
// the same name can be told now.
func (c check) rename(file *PipelineFile) {
	seen := map[string]bool{}
	for _, name := range file.entries["rename"] {
		to, ok := file.Rename[name]
		if !ok {
			continue // it could not be read, which is reported
		}
		pos := file.At("rename[" + name + "]")
		folded := strings.ToLower(to)
		switch {
		case name == "":
			c.add(pos, "rename: a server column's name must not be empty")
		case to == "":
			c.add(pos, "rename: %q: the target column's name must not be empty", name)
		case seen[folded]:
			c.add(pos, "rename: %q is listed twice; columns match ignoring case", to)
		}
		seen[folded] = true
	}
}
