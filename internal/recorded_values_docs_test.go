package internal_test

import "testing"

// Scoot writes no value of a row that fails a check to its records, and the
// documents say so with no exception for the keys of a merge
// (TestTheKeysAMergeFailsOverAreNotWrittenToScootsRecords and
// TestTheValuesThatFailTheCheckAreNotWrittenToScootsRecords hold it).
func TestTheDocumentsSayThatTheRecordsKeepNoValueARunFailedOver(t *testing.T) {
	const fileSources, runRecord, engine = "docs/reference/operating-file-sources.md", "docs/reference/run-record.md", "docs/specs/step-1-engine-cli.md"
	for _, doc := range []struct{ path, heading, says string }{
		{fileSourcesSpec, "### 20. What a run logs, and `status`", "how many keys, which columns are the key"},
		{fileSources, "# Operating file sources", "how many keys, which columns are the key"},
		{runRecord, "## What one run recorded", "none of the values it shows"},
		{engine, "### 8. The check before writing (ADR 0002, \"Scoot checks the extract before writing\")", "none of the values"},
	} {
		section := docSection(t, doc.path, doc.heading)
		holds(t, doc.path+", "+doc.heading, section, doc.says)
		says(t, doc.path+", "+doc.heading, section, "Not yet so for a merge's keys", "does record the values", "records its message whole, with the values")
	}
	noPageSays(t, "Not yet so for a merge's keys", "does record the values", "records its message whole, with the values")
	holds(t, engine, readDoc(t, engine), "the first error's text, less the values of rows that scoot shows in it")
}

// Fewer bytes than the listing gave may be a transfer cut short, and the
// documents that give the rule say it.
func TestTheDocumentsSayThatFewerBytesMayBeATransferCutShort(t *testing.T) {
	for path, heading := range map[string]string{
		fileSourcesSpec: "### 13. Reaching the files (ADR 0020)",
		"docs/reference/operating-file-sources.md":                                    "# Operating file sources",
		"docs/adr/0020-go-fetches-a-remote-data-file-whole-before-duckdb-reads-it.md": "## Consequences",
	} {
		holds(t, path+", "+heading, docSection(t, path, heading), "transfer was cut short", "running again cures both")
	}
}

// Neither the names in a row taken for a header nor the text of a damaged
// workbook's cell is recorded, and the chunk value of an SSAS extract is.
func TestTheDocumentsSayWhatTheRecordsKeepOfAFileThatIsNotAsDeclared(t *testing.T) {
	for path, heading := range map[string]string{
		fileSourcesSpec: "### 20. What a run logs, and `status`",
		"docs/reference/operating-file-sources.md": "# Operating file sources",
	} {
		section := docSection(t, path, heading)
		holds(t, path+", "+heading, section, "how many columns the row taken for a header names", "the cell of a damaged workbook",
			"it keeps the places and not the header", "DuckDB's words, which can quote a value")
		says(t, path+", "+heading, section, "**Not decided,**")
	}
	noPageSays(t, "**Not decided,**")
	holds(t, fileSourcesSpec, docSection(t, fileSourcesSpec, "### 20. What a run logs, and `status`"), "the chunk value an SSAS extract failed on is recorded")
}
