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
		{"docs/authoring.md", map[string][]string{
			"the three file kinds": {"scoot_project.yaml", "sources/", "pipelines/"},
			"strategies":           {"full", "append", "group_replace"},
			"column overrides":     {"columns:", "nullable"},
			"the clustered index":  {"clustered_index", "heap"},
			"selectors and tags":   {"--select", "--exclude", "tag:"},
			"full refresh warning": {"self-scoping", "--full-refresh", "recent"},
			"re-runnable load":     {"re-run", "group replace"},
			"datetimeoffset casts": {"AT TIME ZONE 'UTC'", "DATEPART(tz", "datetime2(n)"},
			"Oracle FLOAT":         {"TO_BINARY_DOUBLE"},
			"Oracle time zones":    {"TIMESTAMP WITH TIME ZONE"},
			"read expressions":     {"SYS_EXTRACT_UTC", "XMLSERIALIZE", "CAST(col AS nvarchar(n))", "TO_CHAR(col, 'SYYYY-MM-DD HH24:MI:SS.FF9')"},
			"float grouping":       {"float", "real", "exactly as stored"},
			"Oracle dates":         {"1582-10-15", "printed", "29 February"},
		}},
		{"docs/operations.md", map[string][]string{
			"CA bundle":            {"SSL_CERT_FILE", "65532"},
			"certificate keys":     {"host_name_in_certificate", "trust_server_certificate"},
			"TCP Keep Alive":       {"TCP Keep Alive", "30 seconds"},
			"loading without GHCR": {"docker save", "docker load"},
			"working data":         {"SCOOT_TEMP_DIR", "SCOOT_MEMORY_LIMIT"},
			"recovery":             {"run it again"},
			"stable contracts":     {"exit codes", "--format json", "do not parse"},
		}},
		{"docs/airflow.md", map[string][]string{
			"templated environment": {"environment", "Connections"},
			"password naming":       {"PASSWORD"},
			"exit codes":            {"skip_on_exit_code", "non-zero"},
			"retries with run key":  {"--run-key", "run_id", "retries"},
			"full refresh schedule": {"--full-refresh"},
			"developer env file":    {"docker run", "--env-file"},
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
	for _, doc := range []string{"docs/authoring.md", "docs/operations.md", "docs/airflow.md", "GLOSSARY.md"} {
		if !strings.Contains(readme, "]("+doc+")") {
			t.Errorf("README.md does not link %s", doc)
		}
	}
	link := regexp.MustCompile(`\]\(([^)#]+)(?:#[^)]*)?\)`)
	for _, file := range []string{"README.md", "docs/authoring.md", "docs/operations.md", "docs/airflow.md"} {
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
