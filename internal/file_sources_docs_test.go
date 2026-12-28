package internal_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// What the documents say of file sources (spec #394), held to what is built.

const fileSourcesSpec = "docs/specs/file-sources.md"

// docSection is the part of a document from a heading to the next heading of
// the same depth or a higher one.
func docSection(t *testing.T, path, heading string) string {
	t.Helper()
	text := readDoc(t, path)
	at := strings.Index("\n"+text, "\n"+heading+"\n")
	if at < 0 {
		t.Fatalf("%s has no heading %q", path, heading)
	}
	rest := text[at+len(heading):]
	depth := len(heading) - len(strings.TrimLeft(heading, "#"))
	if end := regexp.MustCompile(`(?m)^#{1,` + string(rune('0'+depth)) + `} `).FindStringIndex(rest); end != nil {
		rest = rest[:end[0]]
	}
	return rest
}

func holds(t *testing.T, where, text string, words ...string) {
	t.Helper()
	for _, w := range words {
		if !strings.Contains(strings.ToLower(text), strings.ToLower(w)) {
			t.Errorf("%s: does not contain %q", where, w)
		}
	}
}

func says(t *testing.T, where, text string, stale ...string) {
	t.Helper()
	for _, s := range stale {
		if strings.Contains(strings.ToLower(text), strings.ToLower(s)) {
			t.Errorf("%s: still says %q", where, s)
		}
	}
}

// A CSV file is read by scoot's own tokenizer, and a record's number is
// scoot's own count (ADR 0025 as amended, #432).
func TestNoDocumentRestsACSVReadOnDuckDB(t *testing.T) {
	spec := readDoc(t, fileSourcesSpec)
	says(t, fileSourcesSpec, spec,
		"DuckDB's built-in readers read CSV and Parquet from disk",
		"rests on the order DuckDB reads records in",
		"with DuckDB's sniffer off",
		"a first read of one row",
		"One test holds DuckDB to the record order",
	)
	holds(t, fileSourcesSpec, spec, "a tokenizer of scoot's own", "scoot's own count of the records")
	const adr = "docs/adr/0024-a-file-column-is-declared-and-scoot-puts-no-run-column-on-target-rows.md"
	holds(t, adr, docSection(t, adr, "## Amendment: a CSV row number is scoot's own count"), "ADR 0025", "#432")
	holds(t, "ADR 0020", readDoc(t, "docs/adr/0020-go-fetches-a-remote-data-file-whole-before-duckdb-reads-it.md"),
		"## Amendment: what reads the copy, and what has been run")
}

// Every code an engine result, an event or an engine error can carry is in a
// spec: the names are a contract once released (ADR 0007).
func TestEveryCodeOfTheEngineIsInASpec(t *testing.T) {
	var specs strings.Builder
	for _, dir := range []string{"docs/specs"} {
		entries, err := os.ReadDir(filepath.Join("..", dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".md") {
				specs.WriteString(readDoc(t, dir+"/"+e.Name()))
			}
		}
	}
	code := regexp.MustCompile(`(?m)^\s*(\w+)\s+(\w*(?:Code|Kind|Reason))\s*=\s*"([a-z_]+)"`)
	files, err := filepath.Glob(filepath.Join("engine", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range code.FindAllStringSubmatch(string(text), -1) {
			found++
			if !strings.Contains(specs.String(), "`"+m[3]+"`") {
				t.Errorf("no spec has `%s` (%s, a %s of internal/%s)", m[3], m[1], m[2], filepath.ToSlash(file))
			}
		}
	}
	if found < 60 {
		t.Errorf("found %d codes in internal/engine: the pattern no longer reads them", found)
	}
}
