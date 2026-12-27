package cli

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
)

// The text of a plan's data files (file sources spec #394, section 17).

// shownFiles is how many data files of a file set the text names, and
// shownValues how many values of a name part it lists. The JSON has them all.
const (
	shownFiles  = 10
	shownValues = 50
)

// planFilesNote is the note on a file pipeline's one row: how much of what
// matches a run would read, and what was listed.
func planFilesNote(files engine.PlanFiles) string {
	note := "no matching file: a run changes nothing"
	if files.Matched > 0 {
		note = fmt.Sprintf("%s of %s: %s", numtext.Grouped(len(files.FileSet)), numtext.Count(files.Matched, "matching file"), fileReasons(files.FileSet))
	}
	return note + "; " + numtext.Count(files.Listed, "name") + " listed" + hiddenFiles(files)
}

func hiddenFiles(files engine.PlanFiles) string {
	if files.Hidden == 0 {
		return ""
	}
	return ", " + numtext.Grouped(files.Hidden) + " passed over as hidden"
}

// fileReasons counts the data files of a file set by why each is in it, in
// the order the reasons are met.
func fileReasons(set []engine.PlanFile) string {
	var reasons []engine.FileReason
	count := map[engine.FileReason]int64{}
	for _, file := range set {
		if count[file.Reason]++; count[file.Reason] == 1 {
			reasons = append(reasons, file.Reason)
		}
	}
	words := make([]string, len(reasons))
	for i, reason := range reasons {
		words[i] = numtext.Grouped(count[reason]) + " " + spaced(string(reason))
	}
	return strings.Join(words, ", ")
}

// planFiles writes what was listed of a marked pipeline's data files, and the
// file set: the first ten by name and, past ten, how many files have each
// value of each name part.
func planFiles(b *strings.Builder, files engine.PlanFiles) {
	matched := "none"
	if files.Matched > 0 {
		matched = numtext.Grouped(files.Matched)
	}
	fmt.Fprintf(b, "    files: %s listed, %s matched%s\n", numtext.Count(files.Listed, "name"), matched, hiddenFiles(files))
	set := files.FileSet
	if len(set) == 0 {
		return
	}
	fmt.Fprintf(b, "    reads %s: %s\n", numtext.Count(len(set), "data file"), fileReasons(set))
	names := slices.Sorted(maps.Keys(set[0].NameParts))
	var rows [][]string
	for _, file := range set[:min(len(set), shownFiles)] {
		row := []string{"     ", oneLine(file.Name)}
		var parts []string
		for _, name := range names {
			parts = append(parts, name+" "+oneLine(file.NameParts[name]))
		}
		if parts != nil {
			row = append(row, strings.Join(parts, ", "))
		}
		rows = append(rows, row)
	}
	writeTable(b, rows)
	if len(set) <= shownFiles {
		return
	}
	fmt.Fprintf(b, "      and %s more\n", numtext.Grouped(len(set)-shownFiles))
	for _, name := range names {
		count := map[string]int64{}
		for _, file := range set {
			count[file.NameParts[name]]++
		}
		values := slices.Sorted(maps.Keys(count))
		var shown []string
		for _, value := range values[:min(len(values), shownValues)] {
			shown = append(shown, fmt.Sprintf("%s (%s)", oneLine(value), numtext.Grouped(count[value])))
		}
		more := ""
		if len(values) > shownValues {
			more = " and " + numtext.Count(len(values)-shownValues, "more value")
		}
		fmt.Fprintf(b, "      %s: %s%s\n", name, strings.Join(shown, ", "), more)
	}
}
