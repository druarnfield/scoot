package plan

import (
	"fmt"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/project"
)

// Group replace over data files (ADR 0022; file sources spec #394, section
// 15). A run replaces the rows of whole groups, so it reads every matching
// file of each group a new or a changed file is in. File.Group says which
// that is, and nothing here knows how it was made.

// changed says a matching file's bytes are no longer those that were loaded.
// One that was not hashed is told by its listing.
func (l LoadedFile) changed(f File) bool {
	if f.SHA256 == "" {
		return l.moved(f)
	}
	return l.SHA256 != f.SHA256
}

// groupsReadAgain are the groups of files a group replace pipeline reads: of
// each matching file that is not a loaded file, or is a changed one, and has
// settled, and under a reread of each that has settled. It is nil under any
// other strategy, and where a run replaces every row whatever its group.
func (in Input) groupsReadAgain() map[string]bool {
	files := in.Source.Files
	if in.Strategy != project.StrategyGroupReplace || in.replacesEveryRow() || files == nil || len(files.List) == 0 {
		return nil
	}
	again := map[string]bool{}
	for _, file := range files.Matching {
		loaded, known := files.List[file.Name]
		switch {
		case files.waits(file), in.Reread && files.Settling(file):
		case in.Reread, !known, loaded.changed(file):
			again[file.Group] = true
		}
	}
	return again
}

// GroupsFiles says the decision needs the group of each matching file and of
// each loaded file that no longer matches: a group replace pipeline reads
// some group again, and the target has loaded files. Whoever gathers the
// facts then fills each File.Group and Files.Gone. It is asked once the files
// of FilesToHash are hashed.
func (in Input) GroupsFiles() bool { return len(in.groupsReadAgain()) > 0 }

// againFor is why a loaded file that has not changed is read with its group.
func againFor(loaded LoadedFile) engine.FileReason {
	if loaded.Accepted {
		return engine.FileAccepted
	}
	return engine.FileGroupReadAgain
}

// leaveGroups puts in the file set the loaded files that no longer match and
// whose group is read again, in the order of their names.
func (s *FileSet) leaveGroups(files *Files, again map[string]bool) {
	for _, file := range files.Gone {
		if again[file.Group] {
			s.Gone = append(s.Gone, file.Name)
			s.GoneRows += files.List[file.Name].Rows
		}
	}
	slices.Sort(s.Gone)
}

// goneWarning is what plan and run say before the group of a loaded file that
// no longer matches is replaced without it; nothing when there is none. The
// rows it gave are not all deleted where the pipeline groups by a column of
// the data as well: those of a group the run does not read stay.
func (s *FileSet) goneWarning(in Input) []engine.Warning {
	if len(s.Gone) == 0 {
		return nil
	}
	files, again, gave, records := "1 loaded file no longer matches", "its group is read again without it", "it gave", "its record leaves"
	if len(s.Gone) > 1 {
		files = numtext.Count(len(s.Gone), "loaded file") + " no longer match"
		again, gave, records = "their groups are read again without them", "they gave", "their records leave"
	}
	return []engine.Warning{{Code: engine.WarnLoadedFilesGone, Message: fmt.Sprintf(
		"%s %s, and %s: %s; of the %s %s, those in a group this run replaces are deleted from %s and will not come back, and %s the list of loaded files",
		files, in.Source.Files.Pattern, again, shown(s.Gone), numtext.Count(s.GoneRows, "row"), gave, in.Target.Name, records)}}
}

// GaveRows says a data file is a loaded file whose bytes, as they were
// loaded, may have rows in the target: it gave some, or it was accepted, and
// stands for rows scoot did not count.
func (f *Files) GaveRows(name string) bool {
	loaded, known := f.List[name]
	return known && (loaded.Rows > 0 || loaded.Accepted)
}

// MayBeEmptied are the changed files a plan looks into for a row: of those a
// group replace reads, the ones that were hashed and gave rows before. Under
// a full refresh every row goes, so there is none. It is asked only of a
// pipeline that groups by more than the file's name gives.
func (in Input) MayBeEmptied() []string {
	files := in.Source.Files
	if files == nil || files.Unhashed != "" || in.Strategy != project.StrategyGroupReplace || in.replacesEveryRow() {
		return nil
	}
	var names []string
	for _, file := range in.FileSet().Read {
		if file.Reason == engine.FileChanged && file.SHA256 != "" && files.GaveRows(file.Name) {
			names = append(names, file.Name)
		}
	}
	return names
}

// LoadedFilesEmpty is what plan and run say of loaded files that gave rows and
// hold none now, where the pipeline groups by a column its files' names do
// not give; nothing when there is none. A run replaces the groups its files
// hold, and nothing says which groups those rows are in.
func (in Input) LoadedFilesEmpty(names []string) []engine.Warning {
	if len(names) == 0 {
		return nil
	}
	files, its := "1 loaded file holds", "its"
	if len(names) > 1 {
		files, its = numtext.Count(len(names), "loaded file")+" hold", "their"
	}
	// A full refresh fails on an empty extract, as a full pipeline does.
	refresh := "--full-refresh takes them out where a matching file still holds a row, and fails on an empty extract where none does"
	if in.Protected {
		refresh = "--full-refresh takes them out, once protected is taken out of the pipeline, where a matching file still holds a row: it fails on an empty extract where none does"
	}
	return []engine.Warning{{Code: engine.WarnLoadedFilesEmpty, Message: fmt.Sprintf(
		"%s no row now: %s; %s groups by %s, and not every one of those comes from the file's name, so scoot cannot tell which groups the rows of %s old bytes are in: they may remain in %s, and %s",
		files, shown(names), in.Pipeline, strings.Join(in.GroupBy, ", "), its, in.Target.Name, refresh)}}
}
