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
// the same depth or a higher one. A # in a block of code is no heading.
func docSection(t *testing.T, path, heading string) string {
	t.Helper()
	depth := strings.Index(heading, " ")
	var out []string
	inside, code := false, false
	for _, line := range strings.Split(readDoc(t, path), "\n") {
		if strings.HasPrefix(line, "```") {
			code = !code
		}
		if marks := len(line) - len(strings.TrimLeft(line, "#")); !code && marks > 0 && strings.HasPrefix(line[marks:], " ") {
			if inside && marks <= depth {
				break
			}
			inside = inside || line == heading
		}
		if inside {
			out = append(out, line)
		}
	}
	if !inside {
		t.Fatalf("%s has no heading %q", path, heading)
	}
	return strings.Join(out, "\n")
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

// The records document lists every source kind that may stand in a stored
// row, and for a file source what each kind writes as `host` in the record
// beside the list of loaded files. A run compares that text, and another one
// is a source that moved (`root_moved`): so a change to how a kind writes it
// fails here, and is a new format once migration 5 is closed.
func TestTheRecordsDocumentHasEverySourceKindAndTheHostItWrites(t *testing.T) {
	const doc = "docs/maintainers/changing-the-records.md"
	text := readDoc(t, doc)
	names := regexp.MustCompile(`(?m)^2\. \*\*Names stored as values are fixed\.\*\*.*$`).FindString(text)
	kinds := regexp.MustCompile(`(?m)^\s*Source\w+\s*=\s*"(\w+)"`).FindAllStringSubmatch(readDoc(t, "internal/project/schema.go"), -1)
	if len(kinds) < 7 {
		t.Fatalf("internal/project/schema.go gives the source kinds %v", kinds)
	}
	for _, k := range kinds {
		holds(t, doc+", rule 2", names, "`"+k[1]+"`")
	}
	record := docSection(t, doc, "### The record beside the list, format 1")
	for kind, host := range map[string]struct {
		documented, file string
		written          []string
	}{
		"local": {"| `local` | An empty string", "internal/extract/files.go", []string{"Address{Kind: project.SourceLocal, Root: cfg.Root}"}},
		"sftp":  {"| `sftp`, `ftp` | `<host>:<port>`", "internal/extract/sftp.go", []string{`Address{Kind: project.SourceSFTP, Host: fmt.Sprintf("%s:%d", cfg.Host, cfg.Port), Root: cfg.Root}`}},
		"ftp":   {"| `sftp`, `ftp` | `<host>:<port>`", "internal/extract/ftp.go", []string{`Address{Kind: project.SourceFTP, Host: fmt.Sprintf("%s:%d", cfg.Host, cfg.Port), Root: cfg.Root}`}},
		"s3": {"| `s3` | `<bucket> in S3`", "internal/extract/s3.go", []string{
			"Address{Kind: project.SourceS3, Host: s3Host(cfg), Root: cfg.Root}", `return cfg.Bucket + " in S3"`, `return cfg.Bucket + " at " + at.Host`,
		}},
	} {
		holds(t, doc+", the record beside the list, "+kind, record, host.documented)
		code := readDoc(t, host.file)
		for _, w := range host.written {
			if !strings.Contains(code, w) {
				t.Errorf("%s: no longer has %q: what a %s source records as its host is fixed once migration 5 is closed (%s)", host.file, w, kind, doc)
			}
		}
	}
	holds(t, doc+", the record beside the list", record, "`<bucket> at <the endpoint's host>`")
}

// The columns migration 5 gives the run record are in the spec's table of
// them, and in the records document.
func TestEveryColumnOfMigration5IsInTheSpec(t *testing.T) {
	migrations := readDoc(t, "internal/state/migrate.go")
	at := strings.Index(migrations, "// 5: file sources")
	if at < 0 {
		t.Fatal("internal/state/migrate.go has no migration 5")
	}
	added := regexp.MustCompile("(?s)ALTER TABLE _scoot.pipeline_runs ADD(.*?)`").FindStringSubmatch(migrations[at:])
	if added == nil {
		t.Fatal("migration 5 adds no column to pipeline_runs")
	}
	columns := regexp.MustCompile(`(?m)^\s*([a-z_]+) \w+`).FindAllStringSubmatch(added[1], -1)
	if len(columns) < 8 {
		t.Fatalf("migration 5 adds the columns %v", columns)
	}
	section := docSection(t, fileSourcesSpec, "### 23. State schema")
	for _, c := range columns {
		holds(t, fileSourcesSpec+", section 23", section, "`"+c[1]+"`")
	}
}

// What crosses the source interface beside the extract is in its ADR, and the
// package's comment says the same (ADR 0012).
func TestTheSourceInterfacesADRHasWhatADataFileIsAskedFor(t *testing.T) {
	const adr = "docs/adr/0012-a-source-fills-the-extract-table.md"
	holds(t, adr, readDoc(t, adr), "`HashFile`", "`CompareFiles`", "`HoldsRow`", "`ReadFiles`", "`MarkFiles`", "`FileRecords`", "`FileSheets`", "`DraftBook`")
	comment, _, _ := strings.Cut(readDoc(t, "internal/extract/extract.go"), "\npackage extract\n")
	says(t, "the comment of package extract", comment, "no\n// row crosses the interface", "A preview is the same read")
	holds(t, "the comment of package extract", comment, "scoot preview and scoot suggest")
}

// What the guides promise of file sources, and what no run has shown (the
// audit of 28 December 2026).
func TestTheGuidesSayWhatOfFileSourcesIsNotTested(t *testing.T) {
	const operations, authoring = "docs/operations.md", "docs/authoring.md"
	tested := docSection(t, operations, "### What is tested of file sources")
	holds(t, operations+", what is tested", tested,
		"Versity Gateway", "`endpoint` set and `path_style: true`", "the bucket in the URL's path",
		"The bucket in the host name", "has never read a file, and nor has Amazon's S3 itself",
		"No pipeline that reads data files has been run through `scoot.exe`",
		"Nothing has been opened in Excel",
		"written by Spark",
		"IIS",
		"network file system",
	)
	sources := docSection(t, operations, "## File sources")
	holds(t, operations+", file sources", sources, "On Windows the folder has the permissions of the folder it is in")
	says(t, operations, sources, "that only scoot's account can read, so", "`etag` is for what is not yet built")
	guide := readDoc(t, authoring)
	// Beside the first example, which leaves endpoint out.
	first, _, _ := strings.Cut(docSection(t, authoring, "### An s3 source"), "# sources/store.yaml")
	holds(t, authoring+", the first s3 example", first, "has never read a file, and nor has Amazon's S3 itself", "Versity Gateway")
	says(t, authoring, guide, "scoot has not been run on Windows against Parquet files", "both as Excel shows them", "decrypted in memory and never written to disk")
	holds(t, authoring, guide,
		"clears those filled down to its right",
		"its rows can reach the disk",
		"](operations.md#what-is-tested-of-file-sources)",
	)
}

// Words the commands and the guides of file sources use for one thing each.
func TestTheGlossaryHasTheWordsOfAPreviewAndAListing(t *testing.T) {
	glossary := readDoc(t, "GLOSSARY.md")
	for _, term := range []string{"Listing", "Record", "Preview", "Draft"} {
		if !strings.Contains(glossary, "\n**"+term+"**:\n") {
			t.Errorf("GLOSSARY.md has no entry for %s", term)
		}
	}
}

// The owner's rulings of 28 December 2026 on calls the build made: what each
// guide says of one that stays as built.
func TestTheGuidesSayTheCallsTheOwnerRuledToKeep(t *testing.T) {
	const operations, authoring = "docs/operations.md", "docs/authoring.md"
	holds(t, authoring+", picking files", docSection(t, authoring, "### Picking files by a pattern"),
		"a loaded file that `except` now leaves out leaves its group", "its rows go")
	merge := docSection(t, authoring, "### A merge over data files")
	holds(t, authoring+", a merge", merge, "with no warning")
	up, _, _ := strings.Cut(merge, "```yaml")
	holds(t, authoring+", the start of a merge", up, "a first load of a backlog", "`--reread`", "though every daily run succeeds", "`duplicate_keys: newest`", "`watermark`")
	holds(t, authoring+", groups", docSection(t, authoring, "### Groups of files"), "stay, with no warning")
	holds(t, authoring+", an encrypted workbook", docSection(t, authoring, "#### An encrypted workbook"), "used to the byte", "line break")
	ftp := docSection(t, authoring, "### An ftp source")
	holds(t, authoring+", an ftp source", ftp, "as if it were UTC")
	holds(t, operations, docSection(t, operations, "## File sources"),
		"as if it were UTC",
		"In a CSV file or a workbook the code is `extract_failed`, and in a Parquet file `check_failed`",
	)
	holds(t, authoring+", null words", docSection(t, authoring, "### How a workbook is read"), "never matched against the number as shown", "no column has null words of its own")

	spec := docSection(t, fileSourcesSpec, "### 7. Columns, types and the conversion (ADRs 0025, 0026)")
	says(t, fileSourcesSpec+", section 7", spec, "`formats` and `short_date` may be given once in the `csv:` or `excel:` block")
	holds(t, fileSourcesSpec+", section 7", spec, "`short_date` may be given once in the `excel:` block alone (ADR 0029)")
}

// The authoring guide's table of pipeline keys has every key of a pipeline
// that reads data files, and each format.
func TestTheTableOfPipelineKeysHasTheKeysOfAFilePipeline(t *testing.T) {
	const authoring = "docs/authoring.md"
	table := docSection(t, authoring, "### A pipeline file")
	keys := regexp.MustCompile("(?s)for _, key := range \\[\\]string\\{(\"format\".*?)\\}").FindStringSubmatch(readDoc(t, "internal/project/files.go"))
	if keys == nil {
		t.Fatal("internal/project/files.go no longer lists the keys that go with files")
	}
	for _, m := range regexp.MustCompile(`"(\w+)"`).FindAllStringSubmatch(keys[1], -1) {
		holds(t, authoring+", the pipeline keys", table, "\n| `"+m[1]+"` | ")
	}
	holds(t, authoring+", the pipeline keys", table, "`csv`, `parquet` or `excel`", "[Parquet files](#parquet-files) alone may leave it out")
}

// The owner's answers of 28 December 2026 on what the ADRs say.
func TestTheADRsHaveTheOwnersAnswersOnFileSources(t *testing.T) {
	says(t, "ADR 0012", readDoc(t, "docs/adr/0012-a-source-fills-the-extract-table.md"), "(proposed)", "A proposal, for the owner")
	holds(t, "ADR 0029", readDoc(t, "docs/adr/0029-a-number-is-shown-one-fixed-way-and-never-by-the-viewers-settings.md"),
		"42 and 44", "the currency of whoever opens the workbook")
	holds(t, "ADR 0026", readDoc(t, "docs/adr/0026-a-columns-type-is-a-sql-server-type-and-text-is-taken-strictly.md"),
		"A Parquet column of nanoseconds is the exception", "cut to 100 nanoseconds")
	holds(t, "docs/maintainers/testing.md", readDoc(t, "docs/maintainers/testing.md"), "An SSAS connection may take 5 seconds more to close")
}

// The two rules of an ADR that file sources met a limit of, each with its
// exceptions named and the test that holds them (the owner, 28 December 2026).
func TestTheADRsNameTheExceptionsOfFileSources(t *testing.T) {
	const lists = "docs/adr/0007-engine-result-types-are-the-json-contract.md"
	holds(t, lists, docSection(t, lists, "## Amendment: four lists of the plan document stay null"),
		"`pipelines[].clustered_index`", "`pipelines[].definition`",
		"`pipelines[].definition_changes[].from.clustered_index`", "`pipelines[].definition_changes[].to.clustered_index`",
		"`TestNoListOfADocumentACommandPrintsIsNull`")
	spec := readDoc(t, "docs/specs/step-1-engine-cli.md")
	says(t, "docs/specs/step-1-engine-cli.md", spec, "Lists are `[]`, never `null`.\n")

	const texts = "docs/adr/0018-scoot-recognises-a-drivers-error-by-its-code-and-words-it-itself.md"
	holds(t, texts, docSection(t, texts, "## Amendment: what a file source matches on text"),
		"`unable to authenticate`", "`TestALoginTheSSHLibrarySaysWasRefusedIsRecognisedByItsText`",
		"`checksum did not match`", "`TestTheSDKsChecksumFailureIsRecognisedByItsText`",
		"`TLS handshake timeout`", "`TestTheHTTPClientsHandshakeTimeoutIsRecognisedByItsText`",
		"`Unsupported converted type (20)`", "`TestAFileWithABSONColumnFailsByName`",
	)
}
