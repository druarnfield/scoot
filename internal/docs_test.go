package internal_test

// The documents a pipeline author, a DAG author and an operator read instead
// of the spec (ticket #91; step 1 spec, section 18 and every "the docs say").
// Each case names a fact a reader must be able to find, so a rewrite that
// drops one fails here.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func readDoc(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", path))
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return string(b)
}

func TestDocsSayWhatEachReaderNeeds(t *testing.T) {
	cases := []struct {
		file  string
		facts map[string][]string
	}{
		{"docs/reference/project-layout.md", map[string][]string{
			"the three file kinds": {"scoot_project.yaml", "sources/", "pipelines/"},
		}},
		{"docs/reference/strategies.md", map[string][]string{
			"strategies":           {"full", "append", "group_replace", "`merge`"},
			"full refresh warning": {"self-scoping", "--full-refresh", "recent"},
			"re-runnable load":     {"re-run", "group replace"},
			"float grouping":       {"float", "real", "exactly as stored"},
		}},
		{"docs/reference/merge.md", map[string][]string{
			"what merge leaves": {"`key`", "a row deleted at the source stays", "the old row of a key changed at the source stays", "in two different extracts", "coarser", "the later row wins"},
		}},
		{"docs/explanation/choosing-a-strategy.md", map[string][]string{
			"scattered rows":      {"Rows missing all over the table are the case to avoid", "says so before it reads them"},
			"when to merge":       {"## When merge is worth it, and which indexes to have", "about 1% of the rows or less", "locked", "](../maintainers/merge-on-a-large-target.md)"},
			"indexes for a merge": {"Never start it with another column for the merge's sake", "one row in a thousand", "`(changed_at, 0)`"},
		}},
		{"docs/reference/target.md", map[string][]string{
			"column overrides":    {"columns:", "nullable"},
			"the clustered index": {"clustered_index", "heap"},
		}},
		{"docs/reference/selectors.md", map[string][]string{
			"selectors and tags": {"--select", "--exclude", "tag:"},
		}},
		{"docs/reference/sqlserver-types.md", map[string][]string{
			"datetimeoffset casts": {"AT TIME ZONE 'UTC'", "DATEPART(tz", "datetime2(n)"},
			"read expressions":     {"CAST(col AS nvarchar(n))"},
		}},
		{"docs/reference/oracle-types.md", map[string][]string{
			"Oracle FLOAT":      {"TO_BINARY_DOUBLE"},
			"Oracle time zones": {"TIMESTAMP WITH TIME ZONE"},
			"read expressions":  {"SYS_EXTRACT_UTC", "XMLSERIALIZE"},
			"Oracle dates":      {"1582-10-15", "printed", "29 February"},
		}},
		{"docs/reference/sqlserver-encryption.md", map[string][]string{
			"SQL Server encryption": {"`encrypt`", "`certificate`", "`server_certificate`", "`tls_min`", "`.pem` or `.der`"},
		}},
		{"docs/reference/what-is-tested.md", map[string][]string{
			"SQL Server encryption": {"`strict` is tested against SQL Server 2022 on Windows only"},
		}},
		{"docs/reference/oracle-source.md", map[string][]string{
			"Oracle encryption": {"`tcps`", "`trust_server_certificate`", "`wallet`", "`native_encryption`", "`data_integrity`", "cwallet.sso", "never the login"},
		}},
		{"docs/reference/project-file.md", map[string][]string{
			"the retention period":  {"`retention_days`", "at least 7", "pruning forgets run keys", "scoot cannot detect it", "first failure after that success", "also for a pipeline you have deleted"},
			"SQL Server encryption": {"SQL Server connections are encrypted by default"},
		}},
		{"docs/how-to/find-and-load-the-rows-a-merge-missed.md", map[string][]string{
			"most is read again": {"the sweep reads most of the source again: 31,394 of the 31,463 rows", "not a warning", "unless the target must keep rows the source has purged"},
		}},
		{"docs/how-to/connect-to-a-sql-server-whose-certificate-is-refused.md", map[string][]string{
			"CA bundle":           {"SSL_CERT_FILE", "65532"},
			"certificate keys":    {"host_name_in_certificate", "trust_server_certificate"},
			"SQL Server over TLS": {"SQL Server connections are encrypted by default", "`tls_min` says otherwise"},
			"on Windows":          {"Windows certificate store", "in place of the store"},
		}},
		{"docs/how-to/connect-to-oracle-over-tcps.md", map[string][]string{
			"Oracle over TLS": {"as the server and your settings make it", "ORA-12660"},
		}},
		{"docs/reference/operating-an-oracle-source.md", map[string][]string{
			"Oracle over TLS": {"unpatched Oracle 19c"},
		}},
		{"docs/reference/what-is-tested.md", map[string][]string{
			"SQL Server over TLS": {"a load under `encrypt: strict` with `certificate`", "`encrypt: strict` is not tested on Linux"},
			"Oracle over TLS":     {"Not tested: a patched 19c, release 23 over TCPS"},
			"what Windows proves": {"one pipeline from SQL Server", "Oracle read is untested on Windows"},
		}},
		{"docs/reference/environment-connections.md", map[string][]string{
			"TCP Keep Alive": {"TCP Keep Alive", "30 seconds"},
		}},
		{"docs/reference/variables.md", map[string][]string{
			"on Windows":   {"`scoot` under the user's temp directory"},
			"working data": {"SCOOT_TEMP_DIR", "SCOOT_MEMORY_LIMIT", "80% of the machine's memory", "cgroup", "about 78%"},
		}},
		{"docs/how-to/install-scoot.md", map[string][]string{
			"loading without GHCR": {"docker save", "docker load"},
			"the binaries":         {"linux-amd64.tar.gz", "windows-amd64.zip", "SHA256SUMS", "sha256sum --check", "Get-FileHash", "glibc 2.34"},
			"the engine's version": {"the engine's version exactly", "where that version's release is"},
		}},
		{"docs/reference/releases.md", map[string][]string{
			"the binaries":           {"linux-amd64.tar.gz", "windows-amd64.zip", "SHA256SUMS", "glibc 2.34", "Enterprise Linux 8", "ATTRIBUTION.md"},
			"the archive's licences": {"`LICENSE` and `NOTICE`", "Apache License 2.0", "`internal/xmla/LICENSE`"},
			"an unsigned exe":        {"Neither binary is signed", "SmartScreen", "antivirus"},
			"the engine's version":   {"the engine's version exactly"},
			"image or binary":        {"A **release** is one engine version, published as an image and two binaries", "The **image** is a release as a container image", "A **binary** is a release as one program file"},
			"native calls":           {"\nscoot plan\n", "$env:SCOOT_DEV_HOST"},
		}},
		{"docs/how-to/recover-from-a-failed-run.md", map[string][]string{
			"on Windows": {"Ctrl+C", "143 is Linux only", "Task Manager"},
			"recovery":   {"run it again"},
			"pruning":    {"loads an `append` pipeline that reads a table or a query again"},
		}},
		{"docs/how-to/upgrade-scoot.md", map[string][]string{
			"upgrading":       {"Do not upgrade while a run is in progress", "checks the state schema's version only when a run starts", "no way back", "builds indexes on scoot's records", "pick a quiet time"},
			"a real in a key": {"never stops to ask for a full refresh because of an upgrade", "a `merge` whose `key`, or a `group_replace` whose `group_by`, holds a 4-byte real from an SSAS source", "releases up to 0.3", "once with `--full-refresh`", "stay beside the new ones, with no error", "](../reference/ssas-types.md)"},
		}},
		{"docs/reference/state-schema.md", map[string][]string{
			"upgrading":       {"holds it to the commit", "names the migration", "no later pipeline is started"},
			"scoot's records": {"only while scoot is the target's only writer", "tolerated, not supported"},
			"pruning":         {"`retention_days`", "at most 60 seconds", "is a warning"},
		}},
		{"docs/reference/run-record.md", map[string][]string{
			"total rows":         {"documents as approximate", "can only hint"},
			"definition history": {"where the record begins", "An empty extract", "cannot be read"},
			"not recorded":       {"`not_recorded`", "too old to record them"},
		}},
		{"docs/reference/what-you-may-rely-on.md", map[string][]string{
			"stable contracts": {"exit codes", "--format json", "do not parse"},
		}},
		{"docs/adr/0005-a-run-key-makes-retries-safe.md", map[string][]string{
			"how long a key lasts": {"a key lasts as long as its rows", "retention period", "scoot cannot detect it"},
		}},
		{"docs/how-to/call-scoot-from-airflow.md", map[string][]string{
			"templated environment": {"environment", "Connections"},
			"password naming":       {"PASSWORD"},
			"exit codes":            {"skip_on_exit_code", "non-zero"},
			"retries with run key":  {"--run-key", "run_id", "retries"},
			"a forgotten run key":   {"`retention_days`", "its key is forgotten"},
			"full refresh schedule": {"--full-refresh"},
			"developer env file":    {"docker run", "--env-file"},
			"developer's binary":    {"or run the binary of the same version"},
		}},
		{"docs/maintainers/changing-the-records.md", map[string][]string{
			"the promise":             {"with the project unchanged except its `engine` key", "never stops to ask for a full refresh because of the upgrade", "v0.1.0"},
			"what a migration may do": {"| Allowed | Forbidden |", "nullable or has a default", "Edit a released migration", "outside `_scoot`"},
			"migration 4 is closed":   {"how long the key read and the comparison took | Closed |"},
			"an open migration":       {"open until its checksum is recorded", "no build of `main` runs against a real environment"},
			"what a format covers":    {"fields, encoding and meaning", "collation"},
			"the definition history":  {"### Format 1", "`source_type`", "left out for a heap", "more detail, no change", "The third is the rule"},
			"names stored as values":  {"never renamed", "`group_replace`", "`merge`", "`succeeded`", "`a query`"},
			"the declaration's hash":  {"the method never changes", "`pipeline_file`", "`query_file`", "`values_statement_file`", "one byte order mark", "each CR LF becomes LF"},
		}},
		{"docs/maintainers/run-record-indexes.md", map[string][]string{
			"every index":       {"`ix_scoot_runs_run_key`", "`ix_scoot_runs_started_at`", "`ix_scoot_runs_running`", "`ix_scoot_pipeline_runs_running`", "`ix_scoot_pipeline_runs_pipeline`"},
			"measuring again":   {"make measure-run-record RUNS="},
			"the one minute":    {"It passes one minute at about"},
			"the release notes": {"## For the release notes", "builds indexes"},
		}},
		{"docs/maintainers/merge-on-a-large-target.md", map[string][]string{
			"measuring again":      {"make measure-merge DATABASE_SET=2 ROWS=10000000 ROUNDS=3 MEASURE=", "SCOOT_TEST_MSSQL_MEMORY_MB=16384"},
			"each target":          {"Heap", "Index on the key", "Index on the date, then the key"},
			"each source":          {"### SQL Server", "### Oracle", "nullable", "NOT NULL"},
			"what was not covered": {"## What was not measured"},
			"a sweep's source":     {"make measure-sweep-dev-servers", "crossed the internet", "waited for round trips", "Take Oracle's figures as a floor"},
		}},
		{"docs/maintainers/oracle-rows-a-fetch.md", map[string][]string{
			"measuring again":      {"make measure-oracle-fetch-dev-servers", "make measure-oracle-fetch ROUNDS=5"},
			"near and far":         {"## With Oracle at a distance", "## With Oracle close by"},
			"what was decided":     {"fixed at 25,000, not 65,535, not worked out from the row, not a setting"},
			"the driver's limit":   {"65,535 rows at most", "`TestAFetchHoldsAtMost65535Rows`"},
			"what bounds them":     {"2 CPU threads and 2 GB of memory", "Take the figures as a floor"},
			"what was not covered": {"## What was not measured"},
		}},
		{"README.md", map[string][]string{
			"image or binary": {"shipped as a container image or a binary for Linux or Windows", "installing the binary or loading the image", "this machine or container can run the project"},
			"the licence":     {"Apache License 2.0", "](LICENSE)", "](NOTICE)", "`third_party/`"},
		}},
		{"GLOSSARY.md", map[string][]string{
			"the compatibility contract": {"with the project unchanged except its `engine` key"},
			"a release":                  {"published as an image and two binaries"},
			"the retention period":       {"**Retention period**"},
			"a platform":                 {"linux-amd64", "windows-amd64"},
			"what a sweep reads again":   {"reads again the ranges of the watermark that hold those that are missing or differ"},
		}},
		{"docs/maintainers/releasing.md", map[string][]string{
			"three artefacts": {"linux-amd64.tar.gz", "windows-amd64.zip", "SHA256SUMS", "CentOS Stream 9", "Ubuntu 22.04"},
			"a rerun":         {"adds what is missing and replaces nothing"},
			"version rules":   {"is a **minor** release", "is a **patch** release"},
			"moving Go":       {"GO_VERSION", "GO_SHA256"},
			"a rehearsal":     {"rehearsal"},
			"saved records":   {"make save-records RELEASE=", "releasedMigrations", "never edited"},
			"upgrade test":    {"### The upgrade test", "make image test-upgrade VERSION=", "A failure stops the release", "It finds the last release by itself"},
			"migration notes": {"Run nothing during the upgrade", "There is no going back", "builds indexes on scoot's records", "pick a quiet time", "It passes one minute at about"},
			"merge's notes":   {"For migration 3, first in the release that brings merge", "builds no index and stops no target", "**Merge is owed:**"},
			"sweep's notes":   {"For migration 4, first in the release that brings sweep", "It adds columns, builds no index and stops no target", "The same run makes room for what a sweep finds", "to make room for what a sweep finds"},
			"licences":        {"`NOTICE`", "Apache License 2.0", "contributed under that upstream's licence"},
		}},
	}
	for _, c := range cases {
		text := strings.ToLower(readDoc(t, c.file))
		for fact, words := range c.facts {
			for _, w := range words {
				if !strings.Contains(text, strings.ToLower(w)) {
					t.Errorf("%s: %s: does not contain %q", c.file, fact, w)
				}
			}
		}
	}
}

// Documents link to each other by relative path; a link must land.
func TestReadmePointsAtTheDocs(t *testing.T) {
	readme := readDoc(t, "README.md")
	for _, doc := range []string{"docs/README.md", "docs/how-to/call-scoot-from-airflow.md", "GLOSSARY.md"} {
		if !strings.Contains(readme, "]("+doc+")") {
			t.Errorf("README.md does not link %s", doc)
		}
	}
	link := regexp.MustCompile(`\]\(([^)#]+)(?:#[^)]*)?\)`)
	for _, file := range []string{"README.md"} {
		dir := filepath.Dir(file)
		for _, m := range link.FindAllStringSubmatch(readDoc(t, file), -1) {
			target := m[1]
			if strings.Contains(target, "://") {
				continue
			}
			if _, err := os.Stat(filepath.Join("..", dir, target)); err != nil {
				t.Errorf("%s links %s, which does not exist", file, target)
			}
		}
	}
}

// The README uses the glossary's words, not the ones it says to avoid.
func TestReadmeUsesGlossaryTerms(t *testing.T) {
	readme := strings.ToLower(readDoc(t, "README.md"))
	for _, avoid := range []string{"truncate-and-load", "idempotency key", "staging table", "schema drift", "incremental load"} {
		if strings.Contains(readme, avoid) {
			t.Errorf("README.md uses %q, which the glossary says to avoid", avoid)
		}
	}
	for _, term := range []string{"pipeline", "source", "target", "environment", "extract", "strategy", "run key", "full refresh"} {
		if !strings.Contains(readme, term) {
			t.Errorf("README.md never uses the glossary term %q", term)
		}
	}
}

// The SSAS source (spec #123, section 16 and every place it says the docs for
// an author state something; ticket #150).
func TestDocsCoverTheSSASSource(t *testing.T) {
	cases := []struct {
		file  string
		facts map[string][]string
	}{
		{"docs/reference/ssas-source.md", map[string][]string{
			"the source keys":        {"type: ssas", "chunk_connections", "time_limit_minutes", "instance", "DOMAIN\\user"},
			"the account's grant":    {"not an SSAS administrator", "model permission `read`", "`Read` on each cube"},
			"guard is no substitute": {"no substitute for a read-only account", "administrator"},
		}},
		{"docs/reference/pipeline-file.md", map[string][]string{
			"languages": {"`.dax`", "`.mdx`", "`language`"},
		}},
		{"docs/reference/ssas-statements.md", map[string][]string{
			"placeholders":              {"<<chunk>>", "<<chunk:raw>>", "DATE(y,m,d)", `CDate("yyyy-mm-dd")`},
			"values statement":          {"values statement", "one column", "tried once"},
			"column names":              {"`rename`", "column_name_collision", "rename_column_missing", "Level OTHER_PROPERTY"},
			"what an MDX author meets":  {"xsd:string", "All member", "one row of measures"},
			"silent null":               {"reads as null", "nothing", "Multidimensional"},
			"no row order":              {"promises no row order"},
			"first chunk fixes columns": {"first chunk value", "bigint", "invalid_chunk_values"},
			"an empty MDX chunk":        {"A chunk with no row is an empty chunk", "The first chunk value with a row does", "the same for every chunk value"},
			"an MDX result with no row": {"which keeps its definition", "no target is made", "`NON EMPTY` on the row axis is safe"},
			"raw placeholder":           {"only inside a member key"},
			"a DAX refusal":             {"CALCULATETABLE", "0xC13A009C"},
		}},
		{"docs/reference/ssas-types.md", map[string][]string{
			"undeclared measures":        {"undeclared_type", "decimal(19,4)", "never through a double"},
			"overrides":                  {"names the target column"},
			"undeclared overrides":       {"as the server printed it", "Date cells only"},
			"where an override converts": {"extract_failed", "check_failed", "in the check stage"},
			"a real, a NaN and negative zero": {
				"The real itself, widened to a double", "`0.10000000149011612`", "`0.100000001`",
				"one NaN whatever the server held", "The sign of a zero is not kept",
				"A 4-byte real can land another value than it did in releases up to 0.3,", "A real such as `1.5`, which nine digits name exactly, is unchanged",
			},
			"where the three land so":         {"where the column lands as `float`"},
			"a real under a text override":    {"the text of the widened value", "up to 17 digits", "give the column room", "the text `nan`", "`-0`, `NaN` and a real's nine digits stay as they are"},
			"a real past the range":           {"past the range of a 4-byte real", "`xsd:float` column or cell", "One too small for a 4-byte real is read as `0`"},
			"a real in a key after upgrading": {"A `merge` whose `key`, or a `group_replace` whose `group_by`, holds a column declared `xsd:float` needs one run with `--full-refresh`", "stay beside the new ones", "](strategies.md#full-refresh)"},
		}},
		{"docs/reference/ssas-statements.md", map[string][]string{
			"date forms tried": {"each selected its one date"},
		}},
		{"docs/reference/validate-plan-and-run.md", map[string][]string{
			"caution is an SSAS plan's": {"A clean plan of an SSAS pipeline does not prove"},
		}},
		{"docs/reference/operating-an-ssas-source.md", map[string][]string{
			"time limit":        {"time_limit_minutes", "30 minutes", "closes that connection"},
			"retries":           {"three attempts", "no wait", "new connection", "never retried", "tried once in a run"},
			"log lines":         {"chunk_finished", "attempt_retried"},
			"failed extract":    {"extract_failed", "0xC1180001", "after 3 attempts"},
			"doctor":            {"SQL Server Browser", "knows no Analysis Services instance", "is known to the SQL Server Browser", "closed the connection during login", "could not be opened"},
			"trace":             {"SCOOT_XMLA_TRACE", "real names and data", "run, plan and doctor"},
			"plan reads values": {"values statement", "to its end"},
		}},
		{"docs/maintainers/testing.md", map[string][]string{
			"adomd variable":   {"SCOOT_TEST_SSAS_ADOMD"},
			"one recorder":     {"one recorder for both", "TestLiveAWorkloadsStatementIsAnsweredInItsForm"},
			"CI jobs":          {"SSAS paths", "SSAS live", "Race detector"},
			"windows job":      {"Windows build and tests", "windows-2025", "scoot.exe", ".gitattributes", "not pinned"},
			"windows pipeline": {"scripts/windows-runner/setup.ps1", "SCOOT_EXE", "one pipeline from SQL Server", "tested on Linux only", "A pipeline under `encrypt: strict`"},
			"required check":   {"required status checks", "touched.sh"},
			"VM targets":       {"make test-ssas-parity", "--file-variables", "every address it resolves to"},
			"check 8":          {"has run only against the fake"},
			"yardsticks":       {"only the Oracle read floor installs it, at test time and on purpose"},
		}},
		{"docs/maintainers/benchmarks.md", map[string][]string{
			"yardsticks kept": {"testdb.Yardstick", "until the extension can no longer be installed for scoot's DuckDB", "Nothing in the product or the pull-request suite loads an extension"},
			"floors recorded": {"#218 (Actions run 51084376927", "#224 (Actions run 51135410513", "figure last recorded, on #221"},
		}},
		{"docs/adr/0007-extensions-are-installed-when-the-image-is-built.md", map[string][]string{
			"yardsticks kept": {"testdb.Yardstick", "nothing in the product or the pull-request suite loads an extension"},
		}},
		{"docs/adr/0010-ssas-rows-reach-duckdb-through-a-go-table-function.md", map[string][]string{
			"first chunk": {"the first chunk value's schema block"},
		}},
		{"docs/specs/step-1-engine-cli.md", map[string][]string{
			"codes":          {"column_name_collision", "rename_column_missing", "invalid_chunk_values", "undeclared_type", "chunk_finished", "attempt_retried"},
			"SSAS exception": {"an SSAS source"},
		}},
	}
	for _, c := range cases {
		text := strings.ToLower(readDoc(t, c.file))
		for fact, words := range c.facts {
			for _, w := range words {
				if !strings.Contains(text, strings.ToLower(w)) {
					t.Errorf("%s: %s: does not contain %q", c.file, fact, w)
				}
			}
		}
	}
	// Left undone: no ADR for retirement.
	entries, _ := os.ReadDir(filepath.Join("..", "docs", "adr"))
	for _, e := range entries {
		if strings.Contains(strings.ToLower(e.Name()), "retire") {
			t.Errorf("docs/adr/%s: no ADR is written for retirement", e.Name())
		}
	}
	if strings.Contains(readDoc(t, "docs/adr/0010-ssas-rows-reach-duckdb-through-a-go-table-function.md"), "the first schema block to arrive") {
		t.Error("ADR 0010 still has the old consequence")
	}
	// Both floors were measured at their cutovers, and their yardsticks kept.
	for _, stale := range []string{"nothing to measure it beside", "is to be measured before"} {
		if strings.Contains(readDoc(t, "docs/maintainers/benchmarks.md"), stale) {
			t.Errorf("docs/maintainers/benchmarks.md still says %q", stale)
		}
	}
}

// The parity harness compared two images while scoot moved from the DuckDB
// extensions to Go drivers, and went with the last of the cutovers (spec #209,
// change 8). Nothing may still send a reader or a job to it. The SSAS fork's
// harness is another one and stays.
func TestTheCutoverParityHarnessIsGone(t *testing.T) {
	if _, err := os.Stat(filepath.Join("..", "_cutover")); !os.IsNotExist(err) {
		t.Errorf("_cutover is still there (%v)", err)
	}
	if _, err := os.Stat(filepath.Join("..", "_parity", "README.md")); err != nil {
		t.Errorf("the SSAS fork's harness: %v", err)
	}
	for file, names := range map[string][]string{
		"Makefile":                           {"_cutover", "test-cutover"},
		".github/workflows/pull-request.yml": {"_cutover", "test-cutover", "Cutover parity"},
		"docs/maintainers/testing.md":        {"_cutover", "test-cutover", "Cutover parity", "cutover parity harness"},
	} {
		text := readDoc(t, file)
		for _, name := range names {
			if strings.Contains(text, name) {
				t.Errorf("%s still names %q", file, name)
			}
		}
	}
}

// A workflow with only workflow_dispatch cannot be started until its file is on
// main, so each floor workflow also runs on a push to a branch pattern of its
// own (tickets #239, #418), and on no other push: a push that measures one
// floor starts no other.
func TestTheFloorWorkflowsRunOnAPushToFloorBranches(t *testing.T) {
	benchmarks := strings.ToLower(readDoc(t, "docs/maintainers/benchmarks.md"))
	for file, prefix := range map[string]string{
		".github/workflows/oracle-read-floor.yml": "oracle-floor/",
		".github/workflows/mssql-write-floor.yml": "mssql-floor/",
		".github/workflows/csv-read-floor.yml":    "csv-floor/",
		".github/workflows/excel-read-floor.yml":  "excel-floor/",
		".github/workflows/ssas-read-floor.yml":   "ssas-floor/",
	} {
		branches := prefix + "**"
		if !strings.Contains(benchmarks, "`"+prefix+"<name>`") {
			t.Errorf("docs/maintainers/benchmarks.md: does not name the branch %s<name>", prefix)
		}
		var wf struct {
			On struct {
				Push struct {
					Branches []string `yaml:"branches"`
					Tags     []string `yaml:"tags"`
					Paths    []string `yaml:"paths"`
				} `yaml:"push"`
				PullRequest any `yaml:"pull_request"`
				Dispatch    any `yaml:"workflow_dispatch"`
			} `yaml:"on"`
		}
		if err := yaml.Unmarshal([]byte(readDoc(t, file)), &wf); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if got := wf.On.Push.Branches; len(got) != 1 || got[0] != branches {
			t.Errorf("%s: push branches = %v, want [%s]", file, got, branches)
		}
		if len(wf.On.Push.Tags) != 0 {
			t.Errorf("%s: a push of a tag starts it: %v", file, wf.On.Push.Tags)
		}
		if wf.On.Dispatch == nil {
			t.Errorf("%s: workflow_dispatch is gone", file)
		}
		if wf.On.PullRequest != nil {
			t.Errorf("%s: a pull request starts it", file)
		}
	}
	for _, w := range []string{"starts no other", "run it twice", "delete the branch"} {
		if !strings.Contains(benchmarks, w) {
			t.Errorf("docs/maintainers/benchmarks.md: does not contain %q", w)
		}
	}
}

// Scoot has had a licence of its own since #235; no document may still say it
// has none.
func TestNoDocSaysScootHasNoLicence(t *testing.T) {
	said := []string{"scoot itself has no licence", "has no licence of its own", "no licence of its own"}
	noPageSays(t, said...)
	for _, file := range []string{"docs/maintainers/releasing.md", "GLOSSARY.md"} {
		says(t, file, readDoc(t, file), said...)
	}
}
