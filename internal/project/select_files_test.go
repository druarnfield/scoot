package project_test

// What --file of scoot files picks (file sources spec #394, section 21;
// issue #409).

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

func TestDataFilesArePickedByExactNameOrByFilePattern(t *testing.T) {
	names := []string{".archive/old.csv", "2026/Jan.csv", "2026/jan.csv", "2026/q1/feb.csv", "in/a*.csv", "in/ab.csv", "in/odd{1.csv", "in/x-y-z.csv"}
	for _, c := range []struct {
		name, asked, picked, unmatched string
	}{
		{"an exact name, its case included", "2026/jan.csv", "2026/jan.csv", ""},
		{"a pattern within one folder", "2026/*.csv", "2026/Jan.csv 2026/jan.csv", ""},
		{"a pattern over folders", "2026/**/*.csv", "2026/Jan.csv 2026/jan.csv 2026/q1/feb.csv", ""},
		{"a name part, which two readings do not stop", "in/{a}-{b}.csv", "in/x-y-z.csv", ""},
		{"several, in the order of the names and each once", "in/ab.csv 2026/jan.csv 2026/j*.csv", "2026/jan.csv in/ab.csv", ""},
		{"a name that is also a pattern is the name", "in/a*.csv", "in/a*.csv", ""},
		{"a name that is no pattern", "in/odd{1.csv", "in/odd{1.csv", ""},
		{"a hidden name, which only the pipeline's pattern passes over", "**/*.csv", strings.Join(names, " "), ""},
		{"what picks nothing", "in/ab.csv in/none.csv out/*.csv", "in/ab.csv", "in/none.csv out/*.csv"},
	} {
		picked, unmatched, err := project.SelectFiles(strings.Fields(c.asked), names)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := strings.Join(picked, " "); got != c.picked {
			t.Errorf("%s: picked %q, want %q", c.name, got, c.picked)
		}
		if got := strings.Join(unmatched, " "); got != c.unmatched {
			t.Errorf("%s: unmatched %q, want %q", c.name, got, c.unmatched)
		}
	}
	if _, _, err := project.SelectFiles([]string{"/in/ab.csv"}, names); err == nil || !strings.Contains(err.Error(), "from the source's root") {
		t.Errorf("a name from the machine's root: %v; want an error that says a name is written from the source's root", err)
	}
}
