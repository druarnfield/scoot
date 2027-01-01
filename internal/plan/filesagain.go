package plan

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/project"
)

// A pipeline that reads data files when it is asked to read them again, and
// when its declaration or its list of loaded files is not what the last run
// left (file sources spec #394, sections 14 and 15).

// replacesEveryRow says a run replaces every row of the target, and with them
// the list of loaded files: a full pipeline, a full refresh, and a run into a
// target that was dropped.
func (in Input) replacesEveryRow() bool {
	return in.Strategy == project.StrategyFull || in.FullRefresh && !in.Protected || in.targetDropped()
}

// targetDropped says the target's table is not there and its list of loaded
// files holds a file that a run loaded: the table was dropped, and the rows
// the list speaks of went with it. A run then loads the target from every
// matching file, as a database pipeline's first run reads every row. A list
// of accepted files alone is no sign of it: a file may be accepted before
// anything is loaded.
func (in Input) targetDropped() bool {
	files := in.Source.Files
	if files == nil || in.Target.TableExists {
		return false
	}
	for _, loaded := range files.List {
		if !loaded.Accepted {
			return true
		}
	}
	return false
}

// droppedTarget is what plan and run say before a run loads a dropped target
// again from every matching file, with the loaded files that no longer match
// and so cannot be read again.
func (in Input) droppedTarget() []engine.Warning {
	if !in.targetDropped() {
		return nil
	}
	files := in.Source.Files
	gone, loaded, rows := []string{}, 0, int64(0)
	matching := map[string]bool{}
	for _, file := range files.Matching {
		matching[file.Name] = true
	}
	for name, file := range files.List {
		if file.Accepted {
			continue
		}
		loaded++
		if !matching[name] {
			gone = append(gone, name)
			rows += file.Rows
		}
	}
	slices.Sort(gone)
	message := fmt.Sprintf(
		"%s is not there, and its list of loaded files says %s loaded into it: the table was dropped and their rows went with it, so a run reads every matching file, loaded or accepted, and the files it reads become the list",
		in.Target.Name, wasOrWere(loaded, "data file"))
	switch {
	case len(gone) == 1:
		message += fmt.Sprintf("; 1 of them no longer matches %s, and the %s it gave will not come back: %s", files.Pattern, numtext.Count(rows, "row"), gone[0])
	case len(gone) > 1:
		message += fmt.Sprintf("; %s of them no longer match %s, and the %s they gave will not come back: %s", numtext.Grouped(len(gone)), files.Pattern, numtext.Count(rows, "row"), shown(gone))
	}
	return []engine.Warning{{Code: engine.WarnLoadedFilesWithoutTarget, Message: message}}
}

// wasOrWere is a count of things with the verb that agrees with it.
func wasOrWere(n int, thing string) string {
	if n == 1 {
		return "1 " + thing + " was"
	}
	return numtext.Count(n, thing) + " were"
}

// readsAgain says a run is a reread of data files: it reads every matching
// file and discards nothing, so the list keeps the files that are gone.
// RefuseReread has refused one of an append.
func (in Input) readsAgain() bool {
	return in.Reread && !in.replacesEveryRow() && in.Strategy != project.StrategyAppend
}

// holdsRows says the target is scoot's and has rows, or may have.
func (in Input) holdsRows() bool {
	t := in.Target
	return t.Managed && t.TableExists && (t.Rows == nil || *t.Rows > 0)
}

// rereadFiles is what a run says of a reread of data files that it makes.
func (in Input) rereadFiles(set *FileSet) string {
	says := "this run reads the 1 matching file, whether it is loaded or not"
	if n := len(set.Read); n > 1 {
		says = fmt.Sprintf("this run reads each of the %s, those already loaded too", numtext.Count(n, "matching file"))
	}
	if set.Settling > 0 {
		says += ", without " + numtext.Grouped(set.Settling) + " still settling"
	}
	if in.Strategy == project.StrategyGroupReplace {
		return says + ", and replaces each group they hold whole"
	}
	return says + "; a row it reads again replaces the row of its key"
}

// listMissing is what plan and run say where the target has rows and no list
// of loaded files, and a run reads every matching file for it. An append
// stops instead, and a run that reads every one anyway loses nothing by it.
func (in Input) listMissing(set *FileSet) []engine.Warning {
	if in.Source.Files.List != nil || in.readsEveryFile() || !in.holdsRows() {
		return nil
	}
	becomes := "each row replaces the row of its key"
	if in.Strategy == project.StrategyGroupReplace {
		becomes = "each group they hold is replaced whole"
	}
	reads := "the 1 matching file"
	if n := len(set.Read); n > 1 {
		reads = "each of the " + numtext.Count(n, "matching file")
	}
	return []engine.Warning{{Code: engine.WarnLoadedFilesMissing, Message: fmt.Sprintf(
		"%s has %s and no list of loaded files, so scoot cannot tell which data files they came from: this run reads %s, %s, and the files become the list",
		in.Target.Name, held(in.Target), reads, becomes)}}
}

// goneForGood is what plan and run say before a full refresh loses the rows
// of the loaded files that no longer match. Under append, merge and group
// replace every other run keeps them. A full pipeline loses them on each of
// its runs, and the option changes nothing there.
func (in Input) goneForGood(d Decision) []engine.Warning {
	if d.Action != engine.ActionDiscardAndReload {
		return nil
	}
	files := in.Source.Files
	gone := maps.Clone(files.List)
	for _, file := range files.Matching {
		delete(gone, file.Name)
	}
	if len(gone) == 0 {
		return nil
	}
	var rows int64
	for _, file := range gone {
		rows += file.Rows
	}
	what, gave, records := "1 loaded file no longer matches", "it gave", "its record leaves"
	if len(gone) > 1 {
		what, gave, records = numtext.Count(len(gone), "loaded file")+" no longer match", "they gave", "their records leave"
	}
	return []engine.Warning{{Code: engine.WarnLoadedFilesGone, Message: fmt.Sprintf(
		"%s %s: %s; a full refresh discards every row of %s and loads the files that match now, so the %s %s will not come back, and %s the list of loaded files",
		what, files.Pattern, shown(slices.Sorted(maps.Keys(gone))), in.Target.Name, numtext.Count(rows, "row"), gave, records)}}
}

// noSweep is why a sweep has no effect on a pipeline that reads data files,
// and what to use in its place.
func (in Input) noSweep() string {
	use := "to read every matching file again use --reread"
	switch in.Strategy {
	case project.StrategyFull:
		use = "each run of a full pipeline reads every matching file, as --reread has others do"
	case project.StrategyAppend:
		use = "--reread would load an append pipeline's rows twice, so to load every matching file again use --full-refresh"
	}
	return in.Pipeline + " reads data files, and finds a changed one by its content; " + use
}

// FilesSource is where a pipeline's data files are and how it reads them: the
// source's kind, its address down to the root, and the hash of how a file is
// read. The record beside a target's list of loaded files holds one.
type FilesSource struct {
	Kind, Host, Root, Reading string
}

// place is the source's address and kind, as a message gives them.
func (s FilesSource) place() string {
	at := s.Root
	if s.Host != "" {
		at = s.Host + "/" + strings.TrimPrefix(s.Root, "/")
	}
	return at + " (" + s.Kind + ")"
}

// sourceMoved says the list holds files that were read from another kind,
// host or root than the source has now. The source's name says nothing.
func (f *Files) sourceMoved() bool {
	if f.Recorded == nil || len(f.List) == 0 {
		return false
	}
	was, now := *f.Recorded, f.Now
	was.Reading, now.Reading = "", ""
	return was != now
}

// RecordsAnew says the record beside the list no longer says where the files
// are and how they are read. Every run that succeeds then writes it, one with
// nothing to read too: what it warned of is said once.
func (f *Files) RecordsAnew() bool { return f.Recorded != nil && *f.Recorded != f.Now }

// notRead is how many loaded files a run leaves with the rows they gave: those
// it does not read, whether they match or not, less those whose rows go.
func (s *FileSet) notRead(list map[string]LoadedFile) int {
	n := len(list) - len(s.Gone)
	for _, file := range s.Read {
		if _, known := list[file.Name]; known {
			n--
		}
	}
	return n
}

// loadAgain names the option that has a pipeline read every matching file
// again. An append is refused a reread.
func (in Input) loadAgain() string {
	if in.Strategy == project.StrategyAppend {
		return "--reread would load an append pipeline's rows twice, so run with --full-refresh"
	}
	return "run with --reread"
}

// settingsChanged is what plan and run say where the source is not where the
// loaded files were read from, or they were read another way. It is nothing
// where a run replaces every row, and the list with them.
func (in Input) settingsChanged(set *FileSet) []engine.Warning {
	files := in.Source.Files
	if in.replacesEveryRow() || files.Recorded == nil {
		return nil
	}
	var out []engine.Warning
	if files.sourceMoved() {
		does := "every matching file was hashed, whatever its size and time, and one with the name and the bytes of a loaded file is still a loaded file"
		if in.Reread {
			does = "this run reads every matching file"
		}
		out = append(out, engine.Warning{Code: engine.WarnRootMoved, Message: fmt.Sprintf(
			"the source %s is at %s now, and the loaded files of %s were read from %s: %s",
			in.Source.Name, files.Now.place(), in.Target.Name, files.Recorded.place(), does)})
	}
	// Under a reread the files not read are those that are gone, or are still
	// settling: another reread would do no more for them.
	if n := set.notRead(files.List); n > 0 && !in.Reread && files.Recorded.Reading != files.Now.Reading {
		keep := "1 loaded file this run does not read keeps the rows it was read with"
		if n > 1 {
			keep = numtext.Count(n, "loaded file") + " this run does not read keep the rows they were read with"
		}
		out = append(out, engine.Warning{Code: engine.WarnReadingChanged, Message: fmt.Sprintf(
			"how %s reads its data files changed after files were loaded into %s: its format, the format's block or columns; %s: %s to read every matching file the new way",
			in.Pipeline, in.Target.Name, keep, in.loadAgain())})
	}
	return out
}

// columnsLacked is what plan and run say where a run adds a column and leaves
// loaded files out: their rows are NULL there. A new column is no reason to
// read them again (ADR 0022).
func (in Input) columnsLacked(d Decision) []engine.Warning {
	n := d.Files.notRead(in.Source.Files.List)
	if !d.Action.InPlace() || in.Reread || n == 0 {
		return nil
	}
	var added []string
	for _, c := range d.Changes {
		if c.Change == engine.ChangeColumnAdded {
			added = append(added, c.Column)
		}
	}
	if added == nil {
		return nil
	}
	return []engine.Warning{{Code: engine.WarnLoadedFilesLackColumn, Message: fmt.Sprintf(
		"%s new in %s, and the rows of %s this run does not read stay NULL there: %s to fill them from every matching file",
		list(added, "is", "are"), in.Target.Name, numtext.Count(n, "loaded file"), in.loadAgain())}}
}

// renamedFile is a matching file that is not in the list, or is new again
// (newAgain), and has the bytes of a loaded file, and that file's name.
type renamedFile struct {
	name, loaded string
}

// renamed are the matching files an append would load a second time after the
// source moved: each has the content of a loaded file under another name. A
// loaded file with no rows is passed over, unless it is an accepted one,
// which may stand for rows the target holds.
func (in Input) renamed() []renamedFile {
	files := in.Source.Files
	if in.Strategy != project.StrategyAppend || in.readsEveryFile() || !files.sourceMoved() {
		return nil
	}
	name := map[string]string{}
	for _, loaded := range slices.Sorted(maps.Keys(files.List)) {
		file := files.List[loaded]
		if _, first := name[file.SHA256]; !first && (file.Rows > 0 || file.Accepted) {
			name[file.SHA256] = loaded
		}
	}
	var out []renamedFile
	for _, file := range files.Matching {
		loaded, same := name[file.SHA256]
		if _, known := files.List[file.Name]; same && (!known || in.newAgain(file)) && file.SHA256 != "" {
			out = append(out, renamedFile{file.Name, loaded})
		}
	}
	return out
}

// renamedFiles blocks an append for the files renamed gives.
func (in Input) renamedFiles(renamed []renamedFile) Decision {
	names := make([]string, len(renamed))
	for i, file := range renamed {
		names[i] = file.name + " (loaded as " + file.loaded + ")"
	}
	has, their, it, was := "1 matching file on the source %s has the content of a loaded file under another name", "its", "it", "it was"
	if len(renamed) > 1 {
		has = numtext.Count(len(renamed), "matching file") + " on the source %s have the content of loaded files under other names"
		their, it, was = "their", "them", "each was"
	}
	files := in.Source.Files
	return blocked(engine.BlockLoadedFileRenamed,
		has+", after the source moved from %s to %s: %s; an append would load %s rows into %s a second time, so nothing is loaded: "+
			"give %s back the name %s loaded under, or record %s with `scoot files accept %s --file NAME`; "+
			"where %s rows are to be loaded as well, leave %s out with except for one run, which records where the source is now",
		in.Source.Name, files.Recorded.place(), files.Now.place(), shown(names), their, in.Target.Name,
		it, was, it, in.Pipeline, their, it)
}
