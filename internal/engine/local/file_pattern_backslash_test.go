package local_test

// A file pattern that holds a backslash, where listed names would fit it with
// each backslash read as / (the fix pass of file sources spec #394; found on
// Windows, where `files: in\orders-*.csv` passes validate and matches
// nothing with no word of why). Every file is generated here, under made-up
// names.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestAPatternWrittenWithABackslashWarnsWhenFilesWouldFitItWithASlash(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, `'in\orders-*.csv'`, "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	s.put(t, "in/notes.txt", "no data\n")

	const want = `the file pattern in\orders-*.csv of orders holds a backslash, and 2 files on the source share would fit it with each backslash read as /: ` +
		`a folder is written with / on every machine, so write in/orders-*.csv`
	entry := s.ordersPlan(t)
	if entry.Block == nil || entry.Block.Code != engine.BlockNoMatchingFile {
		t.Fatalf("the plan: outcome %s, block %+v; want no_matching_file", entry.Outcome, entry.Block)
	}
	if len(entry.Warnings) != 1 || entry.Warnings[0].Code != engine.WarnFilePatternBackslash || entry.Warnings[0].Message != want {
		t.Errorf("the plan warns\n  %+v\nwant %s:\n  %s", entry.Warnings, engine.WarnFilePatternBackslash, want)
	}
	result, evs := s.run(t)
	fileRunFailed(t, first(result, evs), engine.BlockNoMatchingFile)
	if got := warnedOnce(t, evs, engine.WarnFilePatternBackslash); got != want {
		t.Errorf("the run warned\n  %s\nwant\n  %s", got, want)
	}
}

// A name that truly holds a backslash draws no warning: nothing would fit
// the pattern with a slash.
func TestAPatternWithABackslashThatNoFileWouldFitWithASlashDrawsNoWarning(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a file's name holds no backslash here")
	}
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, `'in\orders-*.csv'`, "append")
	if err := os.WriteFile(filepath.Join(s.root, `in\orders-1.csv`), []byte(mondayOrders), 0o600); err != nil {
		t.Fatal(err)
	}
	if entry := s.ordersPlan(t); entry.Block != nil || len(entry.Warnings) != 0 {
		t.Errorf("the plan: block %+v, warnings %+v; want neither", entry.Block, entry.Warnings)
	}
	result, evs := s.run(t)
	loaded(t, result)
	if said := warningLines(evs); len(said) > 0 {
		t.Errorf("the run warned: %q", strings.Join(said, "; "))
	}
	if got, want := s.orderNumbers(t), "A-0001 A-0002"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
}
