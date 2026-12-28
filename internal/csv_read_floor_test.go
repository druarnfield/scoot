package internal_test

import (
	"strings"
	"testing"
)

// The CSV read floor (file sources spec #394, section 26; ticket #404) is run
// as the other floors are, and the maintainers' document says how and what it
// holds. That its workflow starts by hand or on csv-floor/** alone is held with
// theirs.
func TestTheCSVReadFloorIsMeasuredAndRecorded(t *testing.T) {
	for file, words := range map[string][]string{
		".github/workflows/csv-read-floor.yml": {"runs-on: ubuntu-24.04", "make test-csv-read-floor ROWS="},
		"internal/fileread/floor_test.go":      {"floor = 5, 2.5\n"},
		"Makefile":                             {"SCOOT_CSV_FLOOR_ROWS=$(ROWS)", "-run '^TestCSVReadFloor$$' ./internal/fileread", "test-csv-read-floor: ROWS = 3000000"},
		"docs/maintainers/benchmarks.md": {
			"## The CSV read floor", `gh workflow run "CSV read floor"`, "`TestCSVReadFloor`", "make test-csv-read-floor",
			"3,000,000 rows and 20 columns", "#433",
			"no more than 2.5 times", "Actions run 52156376531",
		},
	} {
		text := readDoc(t, file)
		for _, w := range words {
			if !strings.Contains(text, w) {
				t.Errorf("%s: does not contain %q", file, w)
			}
		}
	}
}
