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
		"s3": {"| `s3` | `s3://<bucket>`", "internal/extract/s3.go", []string{
			"Address{Kind: project.SourceS3, Host: s3Host(cfg), Root: cfg.Root}", `return "s3://" + cfg.Bucket`, `return at.Host + "/" + cfg.Bucket`,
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
	holds(t, doc+", the record beside the list", record, "`<the endpoint's host>/<bucket>`")
}

// The columns migration 5 gives the run record are in the spec's table of
// them.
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
	const operations, whatIsTested, install = "docs/reference/operating-file-sources.md", "docs/reference/what-is-tested.md", "docs/how-to/install-scoot.md"
	const s3Source, workbooks, parquet = "docs/reference/s3-source.md", "docs/reference/workbooks.md", "docs/reference/parquet-files.md"
	tested := docSection(t, whatIsTested, "## What is tested of file sources")
	holds(t, whatIsTested+", what is tested", tested,
		"Versity Gateway", "`endpoint` set and `path_style: true`", "the bucket in the URL's path",
		"The bucket in the host name", "has never read a file, and nor has Amazon's S3 itself",
		"CSV files and a workbook from a `local` root", "under `append`",
		"Not run through `scoot.exe`: a Parquet file, another strategy over data files, an encrypted workbook, an `sftp`, `ftp` or `s3` source, and a mapped or `\\\\server\\share` root",
		"Nothing has been opened in Excel",
		"written by a Spark other than 4.3.0", "by Spark 4.3.0 are read in CI",
		"IIS",
		"network file system",
	)
	// scoot.exe loads data files on Windows (cmd/scoot/exe_files_windows_test.go).
	windows := []string{"Windows is proven by one SQL Server pipeline", "No pipeline that reads data files has been run through",
		"no data file has been loaded into a target on Windows", "the `windows-amd64` binary reading any file source"}
	noPageSays(t, windows...)
	// Files Spark wrote are among the reader's test data (#434).
	noPageSays(t, "Not tested: a file written by Spark", "**A Parquet file written by Spark.**")
	holds(t, parquet+", files written by Spark", docSection(t, parquet, "## Files written by Spark"), "INT96", "`datetime2(6)`", "`datetimeoffset(6)`", "(`files_differ`)")
	for _, doc := range []string{fileSourcesSpec, "docs/maintainers/testing.md"} {
		says(t, doc, readDoc(t, doc), windows...)
	}
	sources := docSection(t, operations, "# Operating file sources")
	holds(t, operations+", file sources", sources, "On Windows the folder has the permissions of the folder it is in")
	noPageSays(t, "that only scoot's account can read, so", "`etag` is for what is not yet built")
	// Beside the first example, which leaves endpoint out.
	first, _, _ := strings.Cut(docSection(t, s3Source, "# An s3 source"), "# sources/store.yaml")
	holds(t, s3Source+", the first s3 example", first, "has never read a file, and nor has Amazon's S3 itself", "Versity Gateway",
		"](what-is-tested.md#what-is-tested-of-file-sources)")
	noPageSays(t, "scoot has not been run on Windows against Parquet files", "both as Excel shows them", "its rows can reach the disk")
	holds(t, workbooks, readDoc(t, workbooks),
		"clears those filled down to its right",
		"Its rows are not written to disk either", "swap is outside scoot", "declares no `password`",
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
	const operations = "docs/reference/operating-file-sources.md"
	const patterns, loaded, workbooks, ftpSource = "docs/reference/file-patterns.md", "docs/reference/loaded-files.md", "docs/reference/workbooks.md", "docs/reference/ftp-source.md"
	holds(t, patterns+", picking files", docSection(t, patterns, "## Picking files by a pattern"),
		"a loaded file that `except` now leaves out leaves its group", "its rows go")
	merge := docSection(t, loaded, "## A merge over data files")
	holds(t, loaded+", a merge", merge, "with no warning")
	up, _, _ := strings.Cut(merge, "```yaml")
	holds(t, loaded+", the start of a merge", up, "a first load of a backlog", "`--reread`", "though every daily run succeeds", "`duplicate_keys: newest`", "`watermark`")
	holds(t, loaded+", groups", docSection(t, loaded, "## Groups of files"), "stay, with no warning")
	holds(t, workbooks+", an encrypted workbook", docSection(t, workbooks, "## An encrypted workbook"), "used to the byte", "line break")
	ftp := docSection(t, ftpSource, "# An ftp source")
	holds(t, ftpSource+", an ftp source", ftp, "as if it were UTC")
	holds(t, operations, docSection(t, operations, "# Operating file sources"),
		"as if it were UTC",
		"In a CSV file or a workbook the code is `extract_failed`, and in a Parquet file `check_failed`",
	)
	holds(t, workbooks+", null words", docSection(t, workbooks, "# How a workbook is read"), "never matched against the number as shown", "no column has null words of its own")

	spec := docSection(t, fileSourcesSpec, "### 7. Columns, types and the conversion (ADRs 0025, 0026)")
	says(t, fileSourcesSpec+", section 7", spec, "`formats` and `short_date` may be given once in the `csv:` or `excel:` block")
	holds(t, fileSourcesSpec+", section 7", spec, "`short_date` may be given once in the `excel:` block alone (ADR 0029)")
}

// The pipeline file's table of keys has every key of a pipeline that reads
// data files, and each format.
func TestTheTableOfPipelineKeysHasTheKeysOfAFilePipeline(t *testing.T) {
	const page = "docs/reference/pipeline-file.md"
	table := docSection(t, page, "# The pipeline file")
	keys := regexp.MustCompile("(?s)for _, key := range \\[\\]string\\{(\"format\".*?)\\}").FindStringSubmatch(readDoc(t, "internal/project/files.go"))
	if keys == nil {
		t.Fatal("internal/project/files.go no longer lists the keys that go with files")
	}
	for _, m := range regexp.MustCompile(`"(\w+)"`).FindAllStringSubmatch(keys[1], -1) {
		holds(t, page+", the pipeline keys", table, "\n| `"+m[1]+"` | ")
	}
	holds(t, page+", the pipeline keys", table, "`csv`, `parquet` or `excel`", "[Parquet files](parquet-files.md) alone may leave it out")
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

// What the fixes after the audit of 28 December 2026 built is in the spec, in
// the section that has the rule.
func TestTheSpecHasTheRulesTheFixesOfFileSourcesBuilt(t *testing.T) {
	for heading, rule := range map[string]struct{ holds, says []string }{
		"### 5. Picking files (ADR 0023)": {
			[]string{"`file_name_case`", "`file_pattern_backslash`", "`invalid_file_name`", "over 450 characters", "a folder the pattern names", "`source_metadata_failed`", "`held_while_settling`", "a full refresh", "held by nothing"},
			[]string{"Under `group_replace` a group is read without a file still settling, and again once it settles"},
		},
		"### 8. CSV (ADR 0025)": {[]string{"`windows-1252`"}, []string{"`utf-16` and `latin-1` besides; any other is refused"}},
		"### 9. Parquet (ADR 0025)": {
			[]string{"finer than 100 ns is cut to 100 ns"},
			[]string{"A nanosecond value finer than 100 ns fails the check"},
		},
		"### 10. Excel: the declaration": {
			[]string{"`totals_row`", "under `excel_table` alone", "hidden sheets are not counted", "With no `like`", "`every_row_has` is never asked of it", "an error cell and a boolean cell as shown"},
			[]string{"the workbook must hold exactly one sheet a pipeline can read |"},
		},
		"### 11. Excel: the format reader (ADR 0027)": {
			[]string{"no row of it is written to disk", "`SCOOT_MEMORY_LIMIT`", "swap", "is still encrypted", "tries that password second"},
			nil,
		},
		"### 14. Loaded files (ADR 0021)": {
			[]string{"`loaded_files_without_target`", "Two new files of one run", "`s3://BUCKET`", "`HOST:PORT/BUCKET`"}, nil,
		},
		"### 15. Strategies (ADRs 0021, 0022)": {
			[]string{"`held_while_settling`", "more than a day ahead", "is a name part"}, nil,
		},
		"### 17. `plan`": {
			[]string{"reads no row into a table", "`invalid_file_name`", "`held_while_settling`", "`loaded_files_without_target`", "`file_name_case`", "`file_pattern_backslash`"}, nil,
		},
		"### 20. What a run logs, and `status`": {
			[]string{"no value of a row", "how many keys", "about its data files", "each column's count and the places of its first values", "still settling"},
			[]string{"Not yet so for a merge's keys", "Every warning line of a file pipeline carries a `code`", "scoot's records hold no text from a sheet", "The dropped-row total joins the figures"},
		},
		"### 22. `scoot preview` and `scoot suggest`": {
			[]string{"the first 20", "`--records N`", "`--all-records`", "columns and types alone", "passed over", "`--password-env NAME`", "the first 10 rows of data and the last 5 of each sheet", "`except:`"}, nil,
		},
		"### 23. State schema": {
			[]string{"`files_settling`", "`files_reread`", "`new_files`"}, []string{"Both are empty beside a filled `files_read`"},
		},
	} {
		section := docSection(t, fileSourcesSpec, heading)
		holds(t, fileSourcesSpec+", "+heading, section, rule.holds...)
		says(t, fileSourcesSpec+", "+heading, section, rule.says...)
	}
	spec := readDoc(t, fileSourcesSpec)
	says(t, fileSourcesSpec, spec, "an `encoding` outside the three", "CSV encodings beyond UTF-8, UTF-16 and Latin-1,**")

	// The numbers the spec gives are the commands' own.
	preview, suggest := readDoc(t, "internal/cli/preview.go"), readDoc(t, "internal/cli/suggest.go")
	holds(t, "internal/cli/preview.go", preview, "const PreviewRecords = 20\n")
	holds(t, "internal/cli/suggest.go", suggest, "SuggestRecords     = 10\n", "SuggestLastRecords = 5\n")
}

// The ADRs whose rule a fix of file sources changed or bounded say so.
func TestTheADRsHaveWhatTheFixesOfFileSourcesChanged(t *testing.T) {
	for adr, words := range map[string][]string{
		"docs/adr/0007-engine-result-types-are-the-json-contract.md":                        {"`engine.Document`", "`TestEveryCommandPrintsItsDocumentThroughTheEnginesPrinter`"},
		"docs/adr/0018-scoot-recognises-a-drivers-error-by-its-code-and-words-it-itself.md": {"`failed to parse certificate`", "marks of scoot's own"},
		"docs/adr/0021-a-data-file-is-known-by-its-name-and-its-content.md":                 {"`loaded_files_without_target`", "Two new files of one run", "`invalid_file_name`"},
		"docs/adr/0022-group-replace-reads-whole-groups-of-data-files.md":                   {"`held_while_settling`", "more than a day ahead"},
		"docs/adr/0023-a-file-pattern-takes-wildcards-and-name-parts-and-never-guesses.md":  {"`held_while_settling`", "full refresh", "`file_name_case`", "`file_pattern_backslash`", "a folder the pattern names"},
		"docs/adr/0025-csv-is-read-as-text-and-parquets-types-are-the-files.md":             {"`windows-1252`", "`TestExeLoadsEachCSVFileOfAFolderOnce`"},
		"docs/adr/0027-scoot-reads-a-workbook-with-a-format-reader-of-its-own.md": {
			"## Amendment: the rows of an encrypted workbook are not written to disk either", "`SCOOT_MEMORY_LIMIT`", "swap",
			"`TestADuckDBWithNoTempDirectoryFailsWhatDoesNotFitInMemoryAndWritesNothing`", "`TestTheRowsOfAnEncryptedWorkbookNeverReachTheTempDirectory`",
			"declares no password",
		},
	} {
		holds(t, adr, readDoc(t, adr), words...)
	}
	says(t, "ADR 0025", readDoc(t, "docs/adr/0025-csv-is-read-as-text-and-parquets-types-are-the-files.md"), "Still not run: a file written by Spark, and a data file read by the `windows-amd64` binary")
}

// Every test an ADR or a maintainers' document of file sources names is there.
func TestEveryTestTheADRsNameIsThere(t *testing.T) {
	found := map[string]bool{}
	declared := regexp.MustCompile(`(?m)^func (Test\w+)\(`)
	for _, root := range []string{".", filepath.Join("..", "cmd")} {
		err := filepath.WalkDir(root, func(file string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(file, "_test.go") {
				return err
			}
			text, err := os.ReadFile(file)
			for _, m := range declared.FindAllStringSubmatch(string(text), -1) {
				found[m[1]] = true
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	adrs, err := filepath.Glob(filepath.Join("..", "docs", "adr", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	named := 0
	for _, adr := range adrs {
		text, err := os.ReadFile(adr)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile("`(Test[A-Z]\\w+)`").FindAllStringSubmatch(string(text), -1) {
			named++
			if !found[m[1]] {
				t.Errorf("%s names the test %s, which is not there", filepath.Base(adr), m[1])
			}
		}
	}
	if named < 6 {
		t.Errorf("the ADRs name %d tests: the pattern no longer reads them", named)
	}
}

// The page of file sources has what the fixes of file sources left untrue in the guide.
func TestThePageOfFileSourcesHasWhatTheFixesOfFileSourcesChanged(t *testing.T) {
	const operations, records = "docs/reference/operating-file-sources.md", "docs/maintainers/changing-the-records.md"
	sources := docSection(t, operations, "# Operating file sources")
	holds(t, operations, sources, "`loaded_files_without_target`", "`totals_row`")
	noPageSays(t, "The run that reads the second fails at its apply", "its header still says that a plan reads no row")
	says(t, records, readDoc(t, records), "It also takes out a loaded file of such a group that it left as still settling")
	holds(t, "docs/maintainers/testing.md", docSection(t, "docs/maintainers/testing.md", "## Crash safety and the stage points"), "`files_fetched`")
	glossary := readDoc(t, "GLOSSARY.md")
	holds(t, "GLOSSARY.md", glossary, "A loaded file still within it holds back what a run would replace")
}
