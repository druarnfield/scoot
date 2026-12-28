package internal_test

import (
	"strings"
	"testing"
)

// The Excel read floor (file sources spec #394, section 26; ticket #418) is
// run as the other floors are, on the ledger the messy workbooks' generator
// makes, and the maintainers' document says how and what it holds. That its
// workflow starts by hand or on excel-floor/** alone is held with theirs.
func TestTheExcelReadFloorIsMeasuredAndRecorded(t *testing.T) {
	for file, words := range map[string][]string{
		".github/workflows/excel-read-floor.yml": {"runs-on: ubuntu-24.04", "make test-excel-read-floor ROWS="},
		"internal/extract/excel_floor_test.go":   {"= 9 * time.Second\n"},
		"Makefile": {
			"go run . -large -rows $(ROWS)", "SCOOT_EXCEL_FLOOR_ROWS=$(ROWS)", "-run '^TestExcelReadFloor$$' ./internal/extract",
			"test-excel-read-floor: ROWS = 400000",
		},
		"docs/maintainers/benchmarks.md": {
			"## The Excel read floor", `gh workflow run "Excel read floor"`, "`TestExcelReadFloor`", "make test-excel-read-floor",
			"400,000 rows and 30 columns", "`excel-floor/<name>`",
			"no more than 9 seconds", "Actions run 52229718220",
			"Actions run 52326128040", "#455",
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

// The ledger's generator is a module of its own, and the floor's runner has
// the Go that scoot's go.mod asks for and fetches no other: a generator that
// asked for a newer one would not run there.
func TestTheLedgersGeneratorAsksForScootsGo(t *testing.T) {
	version := func(file string) string {
		for line := range strings.Lines(readDoc(t, file)) {
			if v, ok := strings.CutPrefix(line, "go "); ok {
				return strings.TrimSpace(v)
			}
		}
		t.Fatalf("%s: no go line", file)
		return ""
	}
	if got, want := version("internal/fileread/testdata/messy-workbooks/go.mod"), version("go.mod"); got != want {
		t.Errorf("the generator's go.mod asks for Go %s, want scoot's %s", got, want)
	}
}
