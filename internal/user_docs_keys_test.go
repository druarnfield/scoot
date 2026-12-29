package internal_test

// Each reference page of a file kind has every key its JSON Schema allows
// (spec #458, "Testing Decisions"): the project file with its environments,
// the pipeline file, and a source file of each source kind. The schemas are
// asked which kinds and keys there are, so a new key or a new source kind
// fails here until a page has it.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

// fileKindPage is the reference page of a file kind and the keys it must
// have.
type fileKindPage struct {
	page string
	keys []string
}

type schemaObject struct {
	Properties           map[string]json.RawMessage `json:"properties"`
	AdditionalProperties json.RawMessage            `json:"additionalProperties"`
}

func keysOf(t *testing.T, raw json.RawMessage) (schemaObject, []string) {
	t.Helper()
	var object schemaObject
	if err := json.Unmarshal(raw, &object); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for key := range object.Properties {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return object, keys
}

// fileKindPages reads the three schemas. A key is one a file of the kind may
// hold at its top level and, in the project file, one an environment may
// hold. The keys of a block inside a pipeline file, as csv or excel, belong
// to the page of that block.
func fileKindPages(t *testing.T) []fileKindPage {
	t.Helper()
	schema := func(kind string) json.RawMessage {
		data, err := project.Schema(kind)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	projectFile, keys := keysOf(t, schema("project"))
	environments, _ := keysOf(t, projectFile.Properties["environments"])
	_, ofAnEnvironment := keysOf(t, environments.AdditionalProperties)
	if len(ofAnEnvironment) == 0 {
		t.Fatal("the schema of the project file names no key of an environment")
	}
	pages := []fileKindPage{{"docs/reference/project-file.md", append(keys, ofAnEnvironment...)}}

	_, keys = keysOf(t, schema("pipeline"))
	pages = append(pages, fileKindPage{"docs/reference/pipeline-file.md", keys})

	var sources struct {
		OneOf []json.RawMessage `json:"oneOf"`
	}
	if err := json.Unmarshal(schema("source"), &sources); err != nil {
		t.Fatal(err)
	}
	for _, one := range sources.OneOf {
		source, keys := keysOf(t, one)
		var kind struct{ Enum []string }
		if err := json.Unmarshal(source.Properties["type"], &kind); err != nil || len(kind.Enum) != 1 {
			t.Fatalf("the schema of a source file has a source with no one type: %s (%v)", source.Properties["type"], err)
		}
		pages = append(pages, fileKindPage{"docs/reference/" + kind.Enum[0] + "-source.md", keys})
	}
	return pages
}

// docKeysMissing are the keys a page does not have. A page has a key when it
// names it as code, as `port`, or when a YAML example of the page sets it.
func docKeysMissing(text string, keys []string) []string {
	var examples []string
	for _, block := range docBlocks(text) {
		if block.lang == "yaml" {
			examples = append(examples, block.text())
		}
	}
	set := strings.Join(examples, "\n")
	var missing []string
	for _, key := range keys {
		named := strings.Contains(text, "`"+key+"`")
		if !named && !regexp.MustCompile(`(?m)^\s*`+regexp.QuoteMeta(key)+`:`).MatchString(set) {
			missing = append(missing, key)
		}
	}
	return missing
}

func TestDocsKeyRuleFindsAKeyThePageLacks(t *testing.T) {
	page := "# A page\n\nThe `port` is optional, and tcps is not named as code.\n\n" +
		fenced("yaml", "# part of an environment", "host: h", "  retention_days: 90") +
		"\n" + fenced("", "service_name: not YAML")
	got := docKeysMissing(page, []string{"port", "host", "retention_days", "tcps", "service_name", "hos"})
	if want := []string{"tcps", "service_name", "hos"}; !slices.Equal(got, want) {
		t.Errorf("the keys missing are %v, want %v", got, want)
	}
}

// The schemas name the pages this test expects: one for the project file, one
// for the pipeline file and one for each source kind.
func TestDocsEveryFileKindHasAPageToBeHeldTo(t *testing.T) {
	var pages []string
	for _, kind := range fileKindPages(t) {
		pages = append(pages, kind.page)
		if len(kind.keys) == 0 {
			t.Errorf("%s: the schema allows no key", kind.page)
		}
	}
	want := []string{"docs/reference/project-file.md", "docs/reference/pipeline-file.md"}
	for _, kind := range project.SourceKinds {
		want = append(want, "docs/reference/"+kind+"-source.md")
	}
	if !slices.Equal(pages, want) {
		t.Errorf("the pages of the file kinds are %v, want %v", pages, want)
	}
}

func TestDocsReferencePagesHaveEveryKeyOfTheirSchema(t *testing.T) {
	held := 0
	for _, kind := range fileKindPages(t) {
		t.Run(kind.page, func(t *testing.T) {
			if _, err := os.Stat(filepath.Join("..", kind.page)); err != nil {
				t.Fatalf("there is no %s: every file kind has its reference page", kind.page)
			}
			held++
			for _, key := range docKeysMissing(readDoc(t, kind.page), kind.keys) {
				t.Errorf("%s does not have the key %s, which the schema allows: name it as `%s` or set it in a YAML example", kind.page, key, key)
			}
		})
	}
	if held == 0 {
		t.Error("no reference page of a file kind was held to its schema")
	}
}

// nestedBlock is a block inside a pipeline file whose keys the schema names,
// the pages that describe it, and its keys.
type nestedBlock struct {
	block string
	pages []string
	keys  []string
}

// nestedBlocks reads the schema of the pipeline file for the keys of its
// blocks (the owner's ruling 21): csv, excel, chunks and an entry of columns.
// A block's keys are described on the pages of that block, so each key must
// stand on one of them.
func nestedBlocks(t *testing.T) []nestedBlock {
	t.Helper()
	data, err := project.Schema("pipeline")
	if err != nil {
		t.Fatal(err)
	}
	pipeline, _ := keysOf(t, data)
	const csv, values, workbooks, statements = "docs/reference/csv-files.md", "docs/reference/column-values.md", "docs/reference/workbooks.md", "docs/reference/ssas-statements.md"
	blocks := []nestedBlock{
		{block: "csv", pages: []string{csv, values}},
		{block: "excel", pages: []string{workbooks, values}},
		{block: "chunks", pages: []string{statements}},
	}
	for n := range blocks {
		_, blocks[n].keys = keysOf(t, pipeline.Properties[blocks[n].block])
	}
	// An entry of columns is a type's name or a mapping, and the mapping has the keys.
	columns, _ := keysOf(t, pipeline.Properties["columns"])
	var entry struct {
		OneOf []json.RawMessage `json:"oneOf"`
	}
	if err := json.Unmarshal(columns.AdditionalProperties, &entry); err != nil {
		t.Fatal(err)
	}
	var ofAnEntry []string
	for _, one := range entry.OneOf {
		_, keys := keysOf(t, one)
		ofAnEntry = append(ofAnEntry, keys...)
	}
	blocks = append(blocks, nestedBlock{"a columns entry", []string{csv, values, workbooks, statements}, ofAnEntry})
	for _, block := range blocks {
		if len(block.keys) == 0 {
			t.Fatalf("the schema of the pipeline file names no key of %s", block.block)
		}
	}
	return blocks
}

// docNestedKeysMissing are the keys of a block that none of its pages has. A
// page has such a key when it names it as code, as `quote`, when a span of
// code sets it, as `ends_at_blank_row: true`, or when a YAML example of the
// page sets it inside a block, which is to say indented.
func docNestedKeysMissing(pages []string, keys []string) []string {
	var examples []string
	for _, text := range pages {
		for _, block := range docBlocks(text) {
			if block.lang == "yaml" {
				examples = append(examples, block.text())
			}
		}
	}
	all, set := strings.Join(pages, "\n"), strings.Join(examples, "\n")
	var missing []string
	for _, key := range keys {
		named := strings.Contains(all, "`"+key+"`") || strings.Contains(all, "`"+key+": ")
		if !named && !regexp.MustCompile(`(?m)^\s+`+regexp.QuoteMeta(key)+`:`).MatchString(set) {
			missing = append(missing, key)
		}
	}
	return missing
}

func TestDocsNestedKeyRuleFindsAKeyNoPageOfTheBlockHas(t *testing.T) {
	first := "# A page\n\nThe `quote` is one character, and `ends_at_blank_row: true` ends the table. A delimiter is not named as code.\n\n" +
		fenced("yaml", "# part of a pipeline file", "encoding: utf-8", "csv:", "  escape: '\\'")
	second := "# Another page\n\nThe `header` is a row.\n\n" + fenced("", "  null_text: not YAML")
	got := docNestedKeysMissing([]string{first, second}, []string{"quote", "ends_at_blank_row", "escape", "header", "delimiter", "encoding", "null_text", "quot"})
	if want := []string{"delimiter", "encoding", "null_text", "quot"}; !slices.Equal(got, want) {
		t.Errorf("the keys missing are %v, want %v", got, want)
	}
}

// The blocks the test asks for are the four of the schema, and each has keys.
func TestDocsEveryNestedBlockIsHeldToItsPages(t *testing.T) {
	var names []string
	keys := 0
	for _, block := range nestedBlocks(t) {
		names = append(names, block.block)
		keys += len(block.keys)
	}
	if want := []string{"csv", "excel", "chunks", "a columns entry"}; !slices.Equal(names, want) {
		t.Errorf("the blocks are %v, want %v", names, want)
	}
	if keys < 50 {
		t.Errorf("the schema names %d keys inside the blocks of a pipeline file: it was not read", keys)
	}
	// A block the schema gains is a block this test does not hold yet.
	data, err := project.Schema("pipeline")
	if err != nil {
		t.Fatal(err)
	}
	pipeline, top := keysOf(t, data)
	for _, key := range top {
		object, _ := keysOf(t, pipeline.Properties[key])
		if len(object.Properties) > 0 && !slices.Contains([]string{"csv", "excel", "chunks", "columns"}, key) {
			t.Errorf("the key %s of a pipeline file holds keys of its own, and no page is held to them: add its block to nestedBlocks", key)
		}
	}
}

func TestDocsReferencePagesHaveEveryKeyOfTheNestedBlocks(t *testing.T) {
	for _, block := range nestedBlocks(t) {
		var pages []string
		for _, page := range block.pages {
			pages = append(pages, readDoc(t, page))
		}
		for _, key := range docNestedKeysMissing(pages, block.keys) {
			t.Errorf("no page of %s (%s) has its key %s, which the schema allows: name it as `%s` or set it in a YAML example", block.block, strings.Join(block.pages, ", "), key, key)
		}
	}
}
