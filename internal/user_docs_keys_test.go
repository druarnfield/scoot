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

// movedFrom is the guide that the reference pages of the file kinds are made
// from. While it stays, a page that is not there is not yet made, and is
// skipped by name. Once it is gone every page must be there.
const movedFrom = "docs/authoring.md"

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
	_, err := os.Stat(filepath.Join("..", movedFrom))
	moving := err == nil
	held := 0
	for _, kind := range fileKindPages(t) {
		t.Run(kind.page, func(t *testing.T) {
			if _, err := os.Stat(filepath.Join("..", kind.page)); err != nil {
				if moving {
					t.Skipf("%s is not yet made: its keys are still in %s", kind.page, movedFrom)
				}
				t.Fatalf("there is no %s, and %s is gone: every file kind has its reference page", kind.page, movedFrom)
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
