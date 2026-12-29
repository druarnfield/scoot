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

// strategyAppend is the strategy whose runs warn of loaded content under a
// new name, as a plan entry names it.
const strategyAppend = "append"

// planFilesNote is the note on a file pipeline's one row: how much of what
// matches a run would read, what it leaves out as loaded or still settling,
// and what was listed.
func planFilesNote(files engine.PlanFiles) string {
	var note string
	switch {
	case files.Matched == 0:
		note = "no matching file: a run changes nothing"
	case len(files.FileSet) == 0 && files.Settling > 0:
		note = numtext.NoSettledFile(files.Loaded, files.Settling) + ", and a run changes nothing"
	case len(files.FileSet) == 0 && files.Loaded == 1:
		note = "no new data file: the 1 matching file is loaded, and a run changes nothing"
	case len(files.FileSet) == 0:
		note = fmt.Sprintf("no new data file: the %s are loaded, and a run changes nothing", numtext.Count(files.Loaded, "matching file"))
	default:
		note = fmt.Sprintf("%s of %s: %s", numtext.Grouped(len(files.FileSet)), numtext.Count(files.Matched, "matching file"), fileReasons(files.FileSet))
		if files.Loaded > 0 {
			note += "; " + numtext.Grouped(files.Loaded) + " left out as loaded"
		}
		if files.Settling > 0 {
			note += "; " + numtext.Grouped(files.Settling) + " left as still settling"
		}
	}
	return note + "; " + numtext.Count(files.Listed, "name") + " listed" + hiddenFiles(files)
}

func hiddenFiles(files engine.PlanFiles) string {
	if files.Hidden == 0 {
		return ""
	}
	return ", " + numtext.Grouped(files.Hidden) + " passed over as hidden"
}

// filesLeft counts the matching files a run would leave out: those that are
// loaded, and those still within their settling time.
func filesLeft(files engine.PlanFiles) string {
	var left string
	if files.Loaded > 0 {
		left += ", " + numtext.Grouped(files.Loaded) + " left out as loaded"
	}
	if files.Settling > 0 {
		left += ", " + numtext.Grouped(files.Settling) + " left as still settling"
	}
	return left
}

// planFilesRead is the line of a plan's header that says which data files it
// fetched or read and why, and what it therefore cannot show. A local file
// hashed where it is counts as read, and so does one whose footer was read;
// a file of any other kind of source was fetched for it.
func planFilesRead(pipelines []engine.PipelinePlan) string {
	var read, size, compared, hashed int64
	appends, fetched, inPlace := false, false, false
	for _, p := range pipelines {
		if p.Files != nil {
			f := p.Files.Fetched
			read, size, compared, hashed = read+f.Files, size+f.Bytes, compared+f.Compared, hashed+f.Hashed
			if f.Files > 0 && slices.Contains(fetchedSourceTypes, p.SourceType) {
				fetched = true
			} else if f.Files > 0 {
				inPlace = true
			}
		}
		appends = appends || readsFiles(p) && p.Strategy == strategyAppend && !lookedForContent(p)
	}
	// A file of a source that is not on this machine was fetched for it.
	did := "read"
	switch {
	case fetched && inPlace:
		did = "fetched or read where they are"
	case fetched:
		did = "fetched"
	}
	const cannot = "it cannot show a header that lacks a column or a value that does not fit: scoot preview PIPELINE does.\n"
	var said string
	switch read {
	case 0:
		said = "No data file was fetched or opened: a plan lists data files, so " + cannot
	case 1:
		var why []string
		if compared > 0 {
			why = append(why, "to compare its columns")
		}
		if hashed > 0 {
			why = append(why, "to see whether it changed")
		}
		said = fmt.Sprintf("1 data file (%s) was %s %s: a plan reads no row into a table and opens no other file, so %s", numtext.Count(size, "byte"), did, strings.Join(why, " and "), cannot)
	default:
		var why []string
		if compared > 0 {
			why = append(why, numtext.Grouped(compared)+" to compare their columns")
		}
		switch {
		case hashed == 1:
			why = append(why, "1 to see whether it changed")
		case hashed > 1:
			why = append(why, numtext.Grouped(hashed)+" to see whether they changed")
		}
		said = fmt.Sprintf("%s (%s) were %s: %s. A plan reads no row into a table and opens no other file, so %s",
			numtext.Count(read, "data file"), numtext.Count(size, "byte"), did, strings.Join(why, ", "), cannot)
	}
	if appends {
		said += "A plan does not look for loaded content under a new name: a run of an append pipeline warns of it.\n"
	}
	return said
}

// lookedForContent says a plan looked for loaded content under a new name in
// an append pipeline's files: it does once after the source moved, when every
// matching file is hashed.
func lookedForContent(p engine.PipelinePlan) bool {
	return p.Block != nil && p.Block.Code == engine.BlockLoadedFileRenamed ||
		slices.ContainsFunc(p.Warnings, func(w engine.Warning) bool { return w.Code == engine.WarnRootMoved })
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
		switch {
		case reason != engine.FileGroupReadAgain:
		case count[reason] == 1:
			words[i] = "1 read again with its group"
		default:
			words[i] = numtext.Grouped(count[reason]) + " read again with their group"
		}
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
	fmt.Fprintf(b, "    files: %s listed, %s matched%s%s\n", numtext.Count(files.Listed, "name"), matched, hiddenFiles(files), filesLeft(files))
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
