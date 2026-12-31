package plan

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// Source is what is known of what a pipeline reads: its columns, or why
// there are none.
type Source struct {
	// Name is the source's name.
	Name string
	// Type is the source's type, as a source file writes it; empty is SQL
	// Server.
	Type string
	// Object is what the pipeline reads from it, as the pipeline writes it.
	Object string
	// Unreachable is the error of a source that could not be connected to;
	// empty when it connected.
	Unreachable string
	// MetadataError is the error of a source that connected and whose
	// metadata could not be read; empty when it was read.
	MetadataError string
	// InvalidChunkValues is why what an SSAS pipeline's values statement
	// returned cannot be its chunk values; empty when it can, and for a
	// pipeline with no values statement.
	InvalidChunkValues string
	// Unwrappable is why the source does not take the pipeline's query as the
	// source of a SELECT, which it is sent as when the pipeline declares a
	// watermark; empty when it does, and with no watermark.
	Unwrappable string
	// Query says the pipeline reads a query its author wrote; false for a
	// table, which scoot writes the SELECT of.
	Query bool
	// QuerySHA256 is the SHA-256 of that query's text; empty for a table.
	QuerySHA256 string
	// Columns are the extract's columns, in the extract's order.
	Columns []source.Column
	// Chunked says the pipeline reads its query in chunks.
	Chunked bool
	// ValuesStatementRan says the pipeline's values statement was run to its
	// end while the source was read: its rows are the source rows a plan
	// reads. False for chunk values that are listed, and for a statement
	// that failed, was refused at its columns or was never sent.
	ValuesStatementRan bool
	// NoRow says the query is an MDX statement with no row, in any of its
	// chunks. The server names the columns of an axis only when it has a
	// member, so the first FromTarget of Columns are the target's, which the
	// extract lacks. With no target to take them from there are none of those,
	// and Columns lacks some or all of the statement's.
	NoRow      bool
	FromTarget int
	// Files is what a pipeline that reads data files found when its source
	// listed them; nil for any other pipeline, and when the listing could
	// not be made. Columns are then the columns the pipeline declares.
	Files *Files
}

// Files is the listing of a pipeline that reads data files.
type Files struct {
	// Pattern is the file pattern as the pipeline declares it, and Parts are
	// the names of its name parts, in its order.
	Pattern string
	Parts   []string
	// From is how many columns the pipeline declares with from:. They stand
	// last in Source.Columns, after the name parts'.
	From int
	// Format is the format the pipeline declares, and Parquet what the
	// footers of a Parquet file set said; nil where none was read.
	Format  string
	Parquet *ParquetFiles
	// NoFilesOK says the pipeline declares no_files: ok.
	NoFilesOK bool
	// SettledBy is when a matching file must have been modified, or before,
	// to be read: the run's clock less the settling time the pipeline
	// declares. It is zero where the pipeline declares none.
	SettledBy time.Time
	// AgeUnknown is why the listing's times do not say how old a file is;
	// empty where they do. A pipeline with a SettledBy is then blocked.
	AgeUnknown string
	// Under is the part of the root that was listed, as a name under it
	// starts; empty for the root itself.
	Under string
	// Listed is how many names were listed there, and Matched how many of
	// them match. Hidden and LeftOut are those that fit the pattern and do
	// not match: hidden from its wildcards, and left out by except.
	Listed, Matched, Hidden, LeftOut int
	// WithSlashes is how many names on the source would fit the pattern with
	// each backslash in it read as /; 0 for a pattern with none.
	WithSlashes int
	// CaseOnly is how many listed names fit the pattern only when case is
	// ignored, and CaseOnlyNames the first of them: none matches.
	CaseOnly      int
	CaseOnlyNames []string
	// Matching are the matching files a name says one thing of, in the order
	// of their names. Which of them a run reads is the decision's: FileSet.
	Matching []File
	// Misnamed is how many of the matching names hold a name part whose text
	// does not fit its type, and NameMisfits what does not in the first of
	// them, in the order of the names.
	Misnamed    int
	NameMisfits []NameMisfit
	// Ambiguous is how many of the matching names fit the pattern in more
	// than one way, and Unclear the first of them; nil when there is none.
	Ambiguous int
	Unclear   *UnclearFile
	// List is the target's list of loaded files, by name; nil when the
	// target has none, which is not a list with no file in it.
	List map[string]LoadedFile
	// Recorded is where the loaded files were and how they were read, as the
	// record beside the list has it; nil when the target has no list. Now is
	// where the source is and how the pipeline reads it.
	Recorded *FilesSource
	Now      FilesSource
	// Gone are the loaded files that no longer match, each with its Group,
	// where a group replace pipeline reads some group again; one whose group
	// its name does not tell is not among them. Only its Name and Group are
	// filled.
	Gone []File
	// Empty are the changed files that hold no row now, in the order of their
	// names, where a plan looked: a group replace pipeline also groups by a
	// column of the data. A run does not look before it reads, and knows once
	// it has.
	Empty []string
	// Unhashed says why one of the files of FilesToHash could not be hashed;
	// empty when each was, and when none was asked.
	Unhashed string
}

// File is one matching file, as its listing gave it.
type File struct {
	Name string
	// NameParts are the texts the pattern's name parts take, in its order.
	NameParts []string
	// Size, Modified and ETag are its listing. ETag is an S3 object's.
	Size     int64
	Modified time.Time
	ETag     string
	// SHA256 is that of its bytes, where they were read to tell whether it is
	// a loaded file and has changed; empty for a file that was not hashed.
	SHA256 string
	// Group is what the file's name says of a group replace pipeline's
	// grouping columns, in a form that is the same for two files whose values
	// SQL Server takes as equal, and for no others. It is empty for every file
	// where no grouping column comes from the name, which makes them one
	// group, and where GroupsFiles says nobody needs it.
	Group string
}

// LoadedFile is what a target's list of loaded files holds of one data file:
// the listing when it was read, the SHA-256 of its bytes and its rows.
type LoadedFile struct {
	Size     int64
	Modified time.Time
	ETag     string
	SHA256   string
	Rows     int64
	// Accepted says an operator recorded it without scoot loading it.
	Accepted bool
}

// moved says a matching file's listing is no longer the one recorded, so
// that only its bytes say whether it changed (ADR 0021). The times are
// compared as the list keeps them.
func (l LoadedFile) moved(f File) bool {
	return l.Size != f.Size || l.ETag != f.ETag || !source.ListingTime(l.Modified).Equal(source.ListingTime(f.Modified))
}

// UnclearFile is a data file whose name fits the file pattern in more than
// one way, with two of them: each the texts the name parts take.
type UnclearFile struct {
	Name       string
	One, Other []string
}

// NameMisfit is the text of a name part in one data file's name that does not
// fit the part's type. Reason says why, as the rest of a sentence that starts
// with the text.
type NameMisfit struct {
	File, Part, Text, Type, Reason string
}

// readsFiles says the pipeline reads data files: its source is a file
// source.
func (s Source) readsFiles() bool { return project.IsFileSource(s.kind()) }

// kind is the source's kind by its name.
func (s Source) kind() string {
	switch {
	case s.Type == "":
		return project.SourceSQLServer
	case slices.Contains(project.SourceKinds, s.Type):
		return s.Type
	}
	panic(&project.UnnamedKindError{Switch: "the plan's source type", Kind: s.Type})
}

// Target is what is known of a pipeline's target before a run touches it.
type Target struct {
	// Name is the target as one three-part name.
	Name string
	// Table is the same table in its parts, for a statement a message gives.
	Table definition.Table
	// DatabaseExists, SchemaExists and TableExists say what the instance
	// holds.
	DatabaseExists, SchemaExists, TableExists bool
	// Managed says the state schema records the target as scoot's own.
	Managed bool
	// Columns are the live table's columns, each type as a definition
	// writes it; nil unless the table exists and is a managed target.
	Columns []definition.Column
	// Rows is the table's row count, from table metadata; nil unless the
	// table exists and is a managed target.
	Rows *int64
	// ClusteredIndex is the live table's clustered index; nil for a heap,
	// and unless the table exists and is a managed target.
	ClusteredIndex *definition.Index
	// Strategy and GroupBy are those of the target's last successful
	// pipeline run, as the state schema records them; empty unless the
	// target is managed.
	Strategy string
	GroupBy  []string
	// Key is the merge key of that pipeline run; nil unless it was a merge.
	Key []string
	// Watermark is the target's recorded watermark, nil when it has none.
	// LoadStateDamage is what of the target's load state this engine cannot
	// read, and why, whatever its kind; Watermark is then nil.
	Watermark       *source.Watermark
	LoadStateDamage string
	// Collation is the default collation of the target's database, which a
	// column override's char or varchar takes, and CodePage that
	// collation's code page; empty and zero when the database does not
	// exist.
	Collation string
	CodePage  int
}

// Input is what a decision is made from: the pipeline as its file declares
// it, the environment's settings, and what the source, the instance and the
// state schema say. Nothing in it is a source row.
type Input struct {
	// Pipeline is the pipeline's name.
	Pipeline string
	Strategy string
	// GroupBy and ClusteredIndex are the columns as the pipeline declares
	// them; nil when it declares none.
	GroupBy        []string
	ClusteredIndex []string
	// Key is a merge pipeline's key as it declares it: the columns that
	// identify one row. Nil under any other strategy.
	Key []string
	// Watermark is the column a merge pipeline reads on from, as it declares
	// it; empty when it declares none.
	Watermark string
	// Overlap is how far below the recorded watermark the read starts, as the
	// pipeline declares it; the zero Overlap is none.
	Overlap source.Overlap
	// Overrides are the pipeline's column overrides, in name order.
	Overrides []definition.Override
	// Rename is the target column name of a server column, by the server's
	// name for it; only an SSAS pipeline has any.
	Rename map[string]string
	// Protected says the pipeline declares that its target must never be
	// discarded.
	Protected bool
	// FullRefresh says the run is a full refresh: each target's rows are
	// discarded and the current extract loaded, whatever the strategy.
	FullRefresh bool
	// Reread says the run is a reread: a merge passes over its recorded
	// watermark and reads every row, and damaged load state stops nothing
	// that a second read of the rows clears. RefuseReread has let it through.
	Reread bool
	// RereadFrom is the value a reread starts from, as it was given; empty when
	// none was. Such a run is not a Reread: it does not see every row, so it
	// clears nothing that needs that. RefuseRereadFrom has let it through.
	RereadFrom string
	// Sweep says a sweep was asked for: a merge that reads on from a
	// recorded watermark first compares the key and the watermark column of
	// every source row with its target. It changes no other part of a
	// decision, and blocks nothing. RefuseSweep has let it through.
	Sweep bool
	// Newest says a merge pipeline declares duplicate_keys: newest.
	Newest bool
	// CreateSchemas is the environment's create_schemas.
	CreateSchemas bool
	Source        Source
	Target        Target
	// Succeeded is the pipeline's earlier success under the run's run key;
	// nil when the run has no key or the pipeline has not succeeded under
	// it. When it is set nothing else of the pipeline need be known.
	Succeeded *EarlierSuccess
}

// EarlierSuccess is a pipeline run that succeeded in an earlier run of the
// same project and environment under the same run key.
type EarlierSuccess struct {
	RunKey string
	// RunID is the earlier run and At when the pipeline run succeeded.
	RunID string
	At    time.Time
}

// Skip says why a run leaves a pipeline alone.
type Skip struct {
	Code    engine.SkipCode
	Message string
}

// Block says why a pipeline cannot run.
type Block struct {
	Code    engine.PipelineErrorCode
	Message string
}

// Decision is what a run would do to one target. Plan shows it and Run does
// it: nothing else decides an action, a block or a skip.
type Decision struct {
	// Action is empty when the pipeline is blocked or skipped, and when it
	// reads nothing.
	Action engine.Action
	// ReadsNothing says the file set is empty, and that this is no failure: a
	// run succeeds, changes nothing and creates no target.
	ReadsNothing bool
	// Files is the file set of a pipeline that reads data files, and what
	// becomes of its list of loaded files; nil for any other pipeline, and
	// when the pipeline is blocked or skipped before its target is decided.
	Files *FileSet
	// FirstRun says the run would create the target.
	FirstRun bool
	// CreatesSchema says the run would create the target's schema.
	CreatesSchema bool
	// Definition is the target definition derived from the source's
	// columns; nil when it could not be derived.
	Definition *definition.Definition
	// ClusteredIndex is the key of the clustered index the pipeline
	// declares, in the extract's spelling; nil when the target is a heap.
	ClusteredIndex []string
	// Changes are the differences between the derived definition and the
	// live table, whether the run applies them or is blocked by them; empty
	// on a first run. A change to the clustered index is the last one.
	Changes []definition.Change
	// GrantsLost says the run would replace a table that exists, losing the
	// grants made directly on it.
	GrantsLost bool
	// Watermark is where the read starts; nil when the pipeline declares no
	// watermark, and when it is blocked or skipped.
	Watermark *Watermark
	// AgedBy is the watermark of a merge over data files, which is only the
	// age of a row (ADR 0022): it starts no read and no value of it is
	// recorded, so it is never Watermark. Nil when the pipeline declares none.
	AgedBy *Watermark
	// Reread is what the run says of a reread: what is read for it, or that it
	// has no effect, and why. It is empty for any other run, and for a pipeline
	// that is blocked or skipped.
	Reread string
	// Sweep is what a sweep that was asked for does to the pipeline: nil when
	// none was, and for a pipeline that is blocked or skipped.
	Sweep *Sweep
	// readsAll is why a merge would read every row past its watermark without
	// being asked to.
	readsAll string
	// sourceChanged is how the warning of a changed source, table or query
	// begins: what changed, and where this run reads from. Empty when there is
	// no such warning.
	sourceChanged string
	// Warnings are what the run would do that is worth a look, beyond the
	// definition's own warnings.
	Warnings []engine.Warning
	Block    *Block
	// Skip is set when the run skips the pipeline: its target is left as it
	// is.
	Skip *Skip
}

// Decide turns what is known of a pipeline, its source and its target into
// the action a run takes, or the block that stops it.
func Decide(in Input) Decision {
	d := decide(in)
	if d.Block != nil && in.Source.NoRow {
		switch d.Block.Code {
		case engine.BlockInvalidGroupBy, engine.BlockInvalidKey, engine.BlockOverrideColumnMissing,
			engine.BlockRenameColumnMissing:
			// The column may well be there: what is missing is a row.
			is, run := noRow(in.Source)
			d.Block.Message = is + ", and an MDX result with no row does not name all of its columns: " + run + ". Until then " + d.Block.Message
		}
	}
	return d
}

// noRow says of an MDX query that it has no row, and what to do about it.
func noRow(src Source) (is, run string) {
	if src.Chunked {
		return "every chunk of " + src.Object + " is empty", "run it with a chunk value that has rows"
	}
	return src.Object + " returned no row", "run it once its statement returns a row"
}

// noColumn blocks a pipeline that nothing names a column of: its MDX statement
// has no row and no column, and there is no target to take them from.
func noColumn(in Input) Decision {
	if !in.Source.NoRow || len(in.Source.Columns) > 0 {
		return Decision{}
	}
	is, run := noRow(in.Source)
	return blocked(engine.BlockSourceMetadataFailed,
		"%s, and the server named no column of it: scoot has no target %s to take the columns from, and cannot create one with no column; %s", is, in.Target.Name, run)
}

// unread blocks a pipeline whose source could not be read as far as a
// decision needs: it could not be connected to, or what the pipeline reads
// of it could not be described.
func unread(in Input) Decision {
	src := in.Source
	switch {
	case src.Type == project.SourceSSAS && strings.HasSuffix(src.Unreachable, "."):
		// A message in whole sentences ends in advice of its own.
		return blocked(engine.BlockSourceUnreachable, "the source %s could not be connected to: %s", src.Name, src.Unreachable)
	case src.Unreachable != "" && src.readsFiles():
		// A folder is neither up nor down, and has no connection values.
		return blocked(engine.BlockSourceUnreachable, "the source %s could not be connected to: %s", src.Name, src.Unreachable)
	case src.Unreachable != "":
		return blocked(engine.BlockSourceUnreachable,
			"the source %s could not be connected to: %s; check its connection values and that it is up", src.Name, src.Unreachable)
	case src.MetadataError != "" && src.readsFiles():
		return blocked(engine.BlockSourceMetadataFailed, "%s could not be listed on the source %s: %s", src.Object, src.Name, src.MetadataError)
	case src.MetadataError != "":
		return blocked(engine.BlockSourceMetadataFailed,
			"the columns of %s could not be read from the source %s: %s", src.Object, src.Name, src.MetadataError)
	case src.InvalidChunkValues != "":
		return blocked(engine.BlockInvalidChunkValues,
			"the chunk values of %s could not be taken from its values statement on the source %s: %s", src.Object, src.Name, src.InvalidChunkValues)
	case src.Unwrappable != "":
		return blocked(engine.BlockInvalidWatermark, "the watermark of %s cannot be used with %s: %s", in.Pipeline, src.Object, src.Unwrappable)
	}
	return Decision{}
}

// Ageless says the pipeline declares a settling time and the listing does not
// say how old a file is. Nothing is then read of any file: no answer would be
// used.
func (f *Files) Ageless() bool { return !f.SettledBy.IsZero() && f.AgeUnknown != "" }

// unknownAges blocks a pipeline that declares a settling time on a source
// whose listing does not say how old a file is: a file still being written
// could not be told from a whole one, whichever way scoot guessed.
func unknownAges(in Input) Decision {
	return blocked(engine.BlockSettlingTimeUnknown,
		"the pipeline %s declares settled_for, and the age of a data file on the source %s cannot be told: %s; nothing is read: take settled_for out, and have each file uploaded under another name and renamed once it is whole",
		in.Pipeline, in.Source.Name, in.Source.Files.AgeUnknown)
}

// unclearFiles blocks a pipeline that reads data files for what its listing
// alone shows: ages it needs and cannot tell, a name that fits the file pattern in more than one way, one
// whose name part does not fit its type, or no name that matches it.
func unclearFiles(in Input) Decision {
	src := in.Source
	switch files := src.Files; {
	case files == nil:
		return Decision{}
	case files.Ageless():
		return unknownAges(in)
	case files.Unclear != nil:
		return ambiguousName(src.Name, *files)
	case files.Misnamed > 0:
		return invalidNamePart(src.Name, *files)
	case files.holdsUnlistable():
		return invalidFileName(src.Name, *files)
	case files.Matched == 0 && !files.NoFilesOK:
		return noMatchingFile(src.Name, *files)
	}
	return Decision{}
}

// FileSet is which matching files a run reads, decided from the target's
// list of loaded files and the strategy (file sources spec #394, sections 14
// and 15).
type FileSet struct {
	// Read are the data files a run reads, in the order of their names, each
	// with why.
	Read []PlannedFile
	// Loaded is how many matching files are left out as loaded files.
	Loaded int
	// Settling is how many matching files are left out as still within their
	// settling time.
	Settling int
	// Relisted are the loaded files left out whose listing has moved and
	// whose bytes have not: a run records their listing as it is now, and
	// loads nothing of them.
	Relisted []File
	// Compared is how many files of a Parquet file set had their footers
	// read to compare their columns, and ComparedBytes their size.
	Compared      int
	ComparedBytes int64
	// Hashed is how many matching files were read to tell whether they
	// changed, and HashedBytes their sizes together.
	Hashed      int
	HashedBytes int64
	// Replaces says a run's files become the whole list: every matching file
	// is read, or the target has no list yet.
	Replaces bool
	// Gone are the names of the loaded files that no longer match and whose
	// group is read again, and GoneRows the rows they gave: a run takes them
	// off the list in the commit that replaces the group.
	Gone     []string
	GoneRows int64
	// Held are the names of the loaded files still settling that hold their
	// group, or the whole target where a run replaces every row: a run that
	// read it now would replace it without the rows those files gave, so no
	// file of it is read until they have settled. HeldBack is how many other
	// files, new or changed, wait with them; Settling counts both.
	Held     []string
	HeldBack int
	// HeldTarget says it is the whole target that is held.
	HeldTarget bool
}

// PlannedFile is one data file of a file set, and why a run reads it.
type PlannedFile struct {
	File
	Reason engine.FileReason
}

// Names are the names of the data files a run reads.
func (s *FileSet) Names() []string {
	names := make([]string, len(s.Read))
	for i, file := range s.Read {
		names[i] = file.Name
	}
	return names
}

// read are the names of the files a run reads for one reason.
func (s *FileSet) read(reason engine.FileReason) []string {
	var names []string
	for _, file := range s.Read {
		if file.Reason == reason {
			names = append(names, file.Name)
		}
	}
	return names
}

// readsEveryFile says a run of the pipeline reads every matching file,
// whatever the list of loaded files holds: a full pipeline and a full
// refresh, which replace every row of the target, and a reread.
func (in Input) readsEveryFile() bool { return in.replacesEveryRow() || in.readsAgain() }

// Settling says a matching file is still within the settling time: it was
// modified after the last moment that lets a run read it. One dated ahead of
// the run's clock is.
func (f *Files) Settling(file File) bool {
	return !f.SettledBy.IsZero() && file.Modified.After(f.SettledBy)
}

// waits says a matching file is left for a later run as still settling,
// whatever its group. One listed as it was loaded waits for nothing: it is a
// loaded file, or its bytes say otherwise.
func (f *Files) waits(file File) bool {
	loaded, known := f.List[file.Name]
	return f.Settling(file) && (!known || loaded.moved(file))
}

// FilesToHash are the matching files only their bytes decide: each is the
// place in Source.Files.Matching of a file the list holds under a listing
// that has moved. Whoever gathers the facts hashes them, and gives each its
// SHA256. There is none where every matching file is read, and one still
// settling waits: its bytes may not all be there.
//
// After the source moved no listing is trusted once, so it is every matching
// file (ADR 0021): those the list does not hold too, which may be loaded
// files under another name, and those still settling, for the move is then
// recorded and no later run asks again.
func (in Input) FilesToHash() []int {
	files := in.Source.Files
	if files == nil || files.Ageless() || in.readsEveryFile() {
		return nil
	}
	var places []int
	for i, file := range files.Matching {
		loaded, known := files.List[file.Name]
		if files.sourceMoved() || known && loaded.moved(file) && !files.Settling(file) {
			places = append(places, i)
		}
	}
	return places
}

// FileSet decides the file set from the listing and the list of loaded files
// alone; nil for a pipeline with no listing. Decide gives the same one,
// unless something else blocks or skips the pipeline first.
func (in Input) FileSet() *FileSet {
	files := in.Source.Files
	if files == nil {
		return nil
	}
	every, again := in.readsEveryFile(), in.groupsReadAgain()
	set := &FileSet{Replaces: in.replacesEveryRow() || files.List == nil}
	// What a loaded file still settling holds is not read: its rows would
	// leave the target with the group, or with every row.
	held := in.heldGroups(again)
	if set.HeldTarget = in.holdsTarget(); set.HeldTarget {
		// A run reads nothing, and the list stays as it is.
		set.Replaces = false
	}
	if p := files.Parquet; p != nil {
		set.Compared, set.ComparedBytes = p.Compared, p.Bytes
	}
	for _, file := range files.Matching {
		if file.SHA256 != "" {
			set.Hashed++
			set.HashedBytes += file.Size
		}
		loaded, known := files.List[file.Name]
		switch {
		case set.HeldTarget || held[file.Group]:
			set.hold(files, file)
		case files.waits(file) || files.Settling(file) && (every || again[file.Group]):
			// One that is as it was loaded waits for nothing where no run
			// would read it: it is a loaded file, below.
			set.Settling++
		case every && loaded.Accepted:
			// Its acceptance ends with the run, which loads it.
			set.Read = append(set.Read, PlannedFile{File: file, Reason: engine.FileAccepted})
		case in.readsAgain() && (known || files.List == nil && in.holdsRows()):
			// With no list nothing says which files are new.
			set.Read = append(set.Read, PlannedFile{File: file, Reason: engine.FileReread})
		case every || !known || in.newAgain(file):
			// Under a full pipeline every file is read as a new one is: the
			// list says nothing of what a run does. An append reads one that
			// gave the target nothing so too.
			set.Read = append(set.Read, PlannedFile{File: file, Reason: engine.FileNew})
		case again[file.Group] && !loaded.changed(file):
			// The group replaces its rows in the target, this file's too.
			set.Read = append(set.Read, PlannedFile{File: file, Reason: againFor(loaded)})
		case loaded.changed(file):
			set.Read = append(set.Read, PlannedFile{File: file, Reason: engine.FileChanged})
		case loaded.moved(file):
			set.Loaded++
			set.Relisted = append(set.Relisted, file)
		default:
			set.Loaded++
		}
	}
	// A loaded file that no longer matches stays on the list while its group
	// is held.
	read := map[string]bool{}
	for group := range again {
		read[group] = !held[group]
	}
	set.leaveGroups(files, read)
	return set
}

// hold counts a matching file of a group, or of a target, that is held: the
// loaded file still settling that holds it, a loaded file that is as it was
// loaded, or a new or changed file, which waits with them.
func (s *FileSet) hold(files *Files, file File) {
	loaded, known := files.List[file.Name]
	switch {
	case known && files.Settling(file):
		s.Held = append(s.Held, file.Name)
		s.Settling++
	case known && !loaded.changed(file):
		s.Loaded++
		if loaded.moved(file) && !s.HeldTarget {
			s.Relisted = append(s.Relisted, file)
		}
	default:
		s.HeldBack++
		s.Settling++
	}
}

// holds says a matching file is a loaded file still settling: its bytes may
// not all be there, and the rows it gave are in the target.
func (f *Files) holds(file File) bool {
	_, known := f.List[file.Name]
	return known && f.Settling(file)
}

// heldGroups are the groups a group replace would read again and does not,
// since a loaded file of each is still settling (the owner's ruling on entry
// 1 of the calls of file sources spec #394): read now, the group would be
// replaced without the rows that file gave. Its other files wait with it.
func (in Input) heldGroups(again map[string]bool) map[string]bool {
	held := map[string]bool{}
	for _, file := range in.Source.Files.Matching {
		if again[file.Group] && in.Source.Files.holds(file) {
			held[file.Group] = true
		}
	}
	return held
}

// holdsTarget says a run that replaces every row of the target reads nothing,
// since a loaded file is still settling: the target would be without its
// rows until a later run. A target that was dropped has no row to lose.
func (in Input) holdsTarget() bool {
	if !in.replacesEveryRow() || in.targetDropped() {
		return false
	}
	return slices.ContainsFunc(in.Source.Files.Matching, in.Source.Files.holds)
}

// heldWarning is what plan and run say of the loaded files still settling
// that hold a group or the target; nothing when there is none.
func (s *FileSet) heldWarning(in Input) []engine.Warning {
	if len(s.Held) == 0 {
		return nil
	}
	files, gave, has := "1 loaded file of "+in.Pipeline+" is", "the file", "the file has"
	if len(s.Held) > 1 {
		files, gave, has = numtext.Count(len(s.Held), "loaded file")+" of "+in.Pipeline+" are", "the files", "the files have"
	}
	with := "it"
	if len(s.Held) > 1 {
		with = "them"
	}
	waits := ""
	switch {
	case s.HeldBack == 1:
		waits = "1 other file waits with " + with + ", and "
	case s.HeldBack > 1:
		waits = numtext.Count(s.HeldBack, "other file") + " wait with " + with + ", and "
	}
	group := "its group"
	if len(s.Held) > 1 {
		group = "the group of each"
	}
	held := fmt.Sprintf("a run that read %s now would replace the group in %s without the rows %s gave, so the group is held and no file of it is read: %sa run reads the group",
		group, in.Target.Name, gave, waits)
	if s.HeldTarget {
		held = fmt.Sprintf("a run now would replace every row of %s without the rows %s gave, so nothing is read: %sa run reads every matching file", in.Target.Name, gave, waits)
	}
	return []engine.Warning{{Code: engine.WarnHeldWhileSettling, Message: fmt.Sprintf(
		"%s still settling: %s; %s once %s gone unmodified for the settling time", files, shown(s.Held), held, has)}}
}

// shownFiles is how many data files a message names before it counts the rest.
const shownFiles = 10

// shown are the names of data files as a message gives them.
func shown(names []string) string {
	named := strings.Join(names[:min(len(names), shownFiles)], ", ")
	if more := len(names) - shownFiles; more > 0 {
		named += " and " + numtext.Grouped(more) + " more"
	}
	return named
}

// newAgain says an append loads a matching file as new though its name is in
// the list: its bytes are not those that were loaded, and its record says that
// scoot loaded it itself and it held no rows, so the target got nothing from
// it (the owner's ruling on issue #514). An accepted file is not one: it may
// stand for rows scoot did not count (GaveRows).
func (in Input) newAgain(file File) bool {
	loaded, known := in.Source.Files.List[file.Name]
	return in.Strategy == project.StrategyAppend && known && loaded.changed(file) && !in.Source.Files.GaveRows(file.Name)
}

// changedFiles is the block of an append whose loaded files changed. What it
// says of a file goes by the rows its record has. One with rows has them in
// the target. One with none is an accepted file (newAgain), and may have none
// there or rows scoot did not count, which the record cannot tell apart: it is
// told how to forget the file, for the case that the target holds none.
func (in Input) changedFiles(changed []string) Decision {
	var none, some []string
	for _, name := range changed {
		if in.Source.Files.List[name].Rows > 0 {
			some = append(some, name)
		} else {
			none = append(none, name)
		}
	}
	t := in.Target.Name
	count := "1 loaded file"
	if len(changed) > 1 {
		count = numtext.Count(len(changed), "loaded file")
	}
	head := fmt.Sprintf("%s changed on the source %s since scoot loaded %s", count, in.Source.Name, t)
	forget := fmt.Sprintf("if %s holds no rows of it, run `scoot files forget %s --file NAME`", t, in.Pipeline)
	if len(none) > 1 {
		forget = fmt.Sprintf("for each that %s holds no rows of, run `scoot files forget %s --file NAME`", t, in.Pipeline)
	}
	back := fmt.Sprintf("put back the bytes that were loaded, or run with --full-refresh to load %s again from the files that match now", t)
	switch {
	case len(none) == 0:
		its := "its rows are"
		if len(some) > 1 {
			its = "their rows are"
		}
		return blocked(engine.BlockChangedFile, "%s: %s; %s in the target and an append pipeline cannot take them back, so nothing is loaded: %s",
			head, shown(some), its, back)
	case len(some) == 0:
		from, then, otherwise := "it when it was accepted", "the next run loads it as new", "otherwise"
		if len(none) > 1 {
			// One forgotten is loaded only once the others are settled too.
			from, then, otherwise = "them when they were accepted", "a run loads it as new once no changed file blocks", "for any other"
		}
		return blocked(engine.BlockChangedFile, "%s: %s; scoot recorded no rows from %s, so nothing is loaded: %s and %s; %s %s",
			head, shown(none), from, forget, then, otherwise, back)
	}
	accepted := "it was"
	if len(none) > 1 {
		accepted = "they were"
	}
	other, them := "the other", "it"
	if len(some) > 1 {
		other, them = "the other "+numtext.Grouped(len(some)), "them"
	}
	return blocked(engine.BlockChangedFile,
		"%s, so nothing is loaded; scoot recorded no rows from %s of them when %s accepted: %s; %s and a run loads it as new once no changed file blocks; the rows of %s are in the target and an append pipeline cannot take them back: %s; for %s, and for any file not forgotten, %s",
		head, numtext.Grouped(len(none)), accepted, shown(none), forget, other, shown(some), them, back)
}

// files gives the decision made from the target its file set, where the
// pipeline reads data files, and blocks for what the list of loaded files
// shows: a loaded file that could not be hashed, a changed file under append
// and a target with rows and no list. With an empty file set there is nothing
// to read, and whatever the target is it stays. What blocks or skips every
// run of the pipeline does so to this one too.
func (in Input) files(d Decision) Decision {
	set := in.FileSet()
	if set == nil || d.Block != nil || d.Skip != nil {
		return d
	}
	files, t := in.Source.Files, in.Target
	renamed := in.renamed()
	switch changed := set.read(engine.FileChanged); {
	case files.Unhashed != "" && files.sourceMoved():
		return blocked(engine.FailExtractFailed,
			"a matching file of %s could not be read to see whether it is a loaded file, which every one is once after the source moved: %s", in.Pipeline, files.Unhashed)
	case files.Unhashed != "":
		return blocked(engine.FailExtractFailed,
			"a loaded file of %s whose listing has moved could not be read to see whether it changed: %s", in.Pipeline, files.Unhashed)
	case len(changed) > 0 && in.Strategy == project.StrategyAppend:
		return in.changedFiles(changed)
	case len(renamed) > 0:
		return in.renamedFiles(renamed)
	case len(changed) > 0 && in.Strategy == project.StrategyMerge:
		// A merge reads a changed file again whole: its rows replace those of
		// their keys (ADR 0022).
	case in.Strategy == project.StrategyGroupReplace:
		// A changed file is read again with its group, and with no list every
		// matching file is new: either way each group is read whole.
	case in.Strategy == project.StrategyAppend && files.List == nil && !in.readsEveryFile() && in.holdsRows():
		return blocked(engine.BlockLoadedFilesMissing,
			"%s has %s and no list of loaded files, so scoot cannot tell which data files they came from, and every matching file would load again: record those whose rows it holds with `scoot files accept %s --file NAME`, or run with --full-refresh to load it from the files that match now",
			t.Name, held(t), in.Pipeline)
	}
	if len(set.Read) == 0 {
		return Decision{ReadsNothing: true, Files: set, Warnings: slices.Concat(in.droppedTarget(), in.backslashed(), in.nameCase(), set.heldWarning(in), in.settingsChanged(set), in.settlesForNothing())}
	}
	d.Files = set
	d.Warnings = append(d.Warnings, in.backslashed()...)
	d.Warnings = append(d.Warnings, in.nameCase()...)
	d.Warnings = append(d.Warnings, set.heldWarning(in)...)
	d.Warnings = append(d.Warnings, in.droppedTarget()...)
	d.Warnings = append(d.Warnings, in.settingsChanged(set)...)
	d.Warnings = append(d.Warnings, in.settlesForNothing()...)
	d.Warnings = append(d.Warnings, in.columnsLacked(d)...)
	if changed := set.read(engine.FileChanged); len(changed) > 0 && in.Strategy == project.StrategyMerge && !in.Newest {
		count, its := "1 changed file is", "its"
		if len(changed) > 1 {
			count, its = numtext.Count(len(changed), "changed file")+" are", "their"
		}
		d.Warnings = append(d.Warnings, engine.Warning{Code: engine.WarnChangedFileReadAgain, Message: fmt.Sprintf(
			"%s read again whole: %s; the later read wins, so each of %s rows replaces the row %s holds of its key, a newer one too: declare a watermark and duplicate_keys: newest to keep the newest row of each key",
			count, shown(changed), its, t.Name)})
	}
	d.Warnings = append(d.Warnings, in.listMissing(set)...)
	d.Warnings = append(d.Warnings, set.goneWarning(in)...)
	d.Warnings = append(d.Warnings, in.goneForGood(d)...)
	if d.Action == engine.ActionReplaceGroups {
		d.Warnings = append(d.Warnings, in.LoadedFilesEmpty(files.Empty)...)
	}
	if accepted := set.read(engine.FileAccepted); len(accepted) > 0 {
		what := "reads every matching file"
		if in.groupsReadAgain() != nil {
			what = "reads a group of files again"
		}
		d.Warnings = append(d.Warnings, engine.Warning{Code: engine.WarnAcceptedFilesRead, Message: fmt.Sprintf(
			"a run that "+what+" reads %s too, recorded as loaded by an operator without scoot loading it: %s; one that cannot be read fails the run with the target untouched, and after a success none is an accepted file any more",
			numtext.Count(len(accepted), "accepted file"), shown(accepted))})
	}
	return d
}

// caseOnly are the names that fit but for their case, as a message gives
// them.
func (f *Files) caseOnly() string {
	said := strings.Join(f.CaseOnlyNames, ", ")
	if more := f.CaseOnly - len(f.CaseOnlyNames); more > 0 {
		said += ", and " + numtext.Grouped(more) + " more"
	}
	return said
}

// backslashed is what plan and run say of a file pattern that holds a
// backslash where files would fit it with each backslash read as /; nothing
// when none would, so that a name that truly holds a backslash draws no
// warning. A folder is written with / on every machine, and a pattern
// written as a Windows path matches nothing with no other word of why.
func (in Input) backslashed() []engine.Warning {
	files := in.Source.Files
	if files == nil || files.WithSlashes == 0 {
		return nil
	}
	return []engine.Warning{{Code: engine.WarnFilePatternBackslash, Message: fmt.Sprintf(
		"the file pattern %s of %s holds a backslash, and %s on the source %s would fit it with each backslash read as /: a folder is written with / on every machine, so write %s",
		files.Pattern, in.Pipeline, numtext.Count(files.WithSlashes, "file"), in.Source.Name, strings.ReplaceAll(files.Pattern, `\`, "/"))}}
}

// nameCase is what plan and run say of listed names that fit the file pattern
// only when case is ignored (the owner's ruling on entry 5 of the calls of
// file sources spec #394); nothing when there is none. A name's case counts,
// so none of them is read, and without this nothing would say so.
func (in Input) nameCase() []engine.Warning {
	files := in.Source.Files
	if files == nil || files.CaseOnly == 0 {
		return nil
	}
	names, are, rename := "1 name listed on the source "+in.Source.Name+" fits", "is", "rename the file, or write the pattern as it is named"
	if files.CaseOnly > 1 {
		names = numtext.Count(files.CaseOnly, "name") + " listed on the source " + in.Source.Name + " fit"
		are, rename = "are", "rename the files, or write the pattern as they are named"
	}
	return []engine.Warning{{Code: engine.WarnFileNameCase, Message: fmt.Sprintf(
		"%s %s only when case is ignored, and %s not read: %s; a name's case counts: %s", names, files.Pattern, are, files.caseOnly(), rename)}}
}

// settlesForNothing is what plan and run say of a settling time on an s3
// source (file sources spec #394, section 5). A bucket lists an object only
// once its upload is whole, so no listed object is half written, and the
// wait a settling time asks for keeps nothing out but finished files.
func (in Input) settlesForNothing() []engine.Warning {
	if in.Source.Type != project.SourceS3 || in.Source.Files.SettledBy.IsZero() {
		return nil
	}
	return []engine.Warning{{Code: engine.WarnSettledForNoEffect, Message: fmt.Sprintf(
		"on the s3 source %s, settled_for only delays the load: an object a bucket lists is finished, so %s waits for nothing a file could still become; remove settled_for from the pipeline to load each file on the first run that lists it",
		in.Source.Name, in.Pipeline)}}
}

// ambiguousName names the first data file whose name can be read in more than
// one way, and two of its readings.
func ambiguousName(source string, files Files) Decision {
	reading := func(texts []string) string {
		parts := make([]string, len(files.Parts))
		for i, name := range files.Parts {
			parts[i] = fmt.Sprintf("%s %q", name, texts[i])
		}
		return strings.Join(parts, " and ")
	}
	others := ""
	switch more := files.Ambiguous - 1; {
	case more == 1:
		others = ", as does 1 other data file"
	case more > 1:
		others = ", as do " + numtext.Count(more, "other data file")
	}
	return blocked(engine.BlockAmbiguousFileName,
		"the data file %s on the source %s fits %s in more than one way%s: %s, or %s; scoot picks neither: write a pattern that reads the name one way, or put a value in a folder's name",
		files.Unclear.Name, source, files.Pattern, others, reading(files.Unclear.One), reading(files.Unclear.Other))
}

// NameProblems are what a run of a pipeline that reads data files fails on
// for the names of its matching files alone, in the words of the block.
func NameProblems(source string, files Files) []string {
	var out []string
	if files.Unclear != nil {
		out = append(out, ambiguousName(source, files).Block.Message)
	}
	if files.Misnamed > 0 {
		out = append(out, invalidNamePart(source, files).Block.Message)
	}
	return out
}

// invalidNamePart names the first data files whose name parts do not fit their
// types, each with the text, and counts the others. Every matching file is
// held to it, a loaded file too: a file is never lost in silence for its name.
func invalidNamePart(source string, files Files) Decision {
	names, correct, leave := "the name of 1 matching file on the source "+source+" does not fit", "the name", "the file"
	if files.Misnamed > 1 {
		names = fmt.Sprintf("the names of %s on the source %s do not fit", numtext.Count(files.Misnamed, "matching file"), source)
		correct, leave = "the names", "the files"
	}
	var shown []string
	named, last := 0, ""
	for _, m := range files.NameMisfits {
		if m.File != last {
			named, last = named+1, m.File
		}
		shown = append(shown, fmt.Sprintf("%s, %s %q %s", m.File, m.Part, m.Text, m.Reason))
	}
	if more := files.Misnamed - named; more > 0 {
		shown = append(shown, "and "+numtext.Grouped(more)+" more")
	}
	return blocked(engine.BlockInvalidNamePart,
		"%s the types declared for the name parts of %s, so nothing is read: %s; correct %s or the entry of the name part under columns, or leave %s out with except",
		names, files.Pattern, strings.Join(shown, "; "), correct, leave)
}

// MaxFileName is the longest name of a data file the list of loaded files
// holds, in UTF-16 code units: the width of its column.
const MaxFileName = 450

// unlistable says which matching files have names the list of loaded files
// cannot hold as they are. A run that read one would fail at its commit, with
// every file of the set read and loaded for nothing, or would record it under
// another name and read it on every run.
func (f *Files) unlistable() (count int, said string) {
	names := make([]string, len(f.Matching))
	for i, file := range f.Matching {
		names[i] = file.Name
	}
	return Unlistable(names)
}

func (f *Files) holdsUnlistable() bool {
	count, _ := f.unlistable()
	return count > 0
}

// Unlistable says which names of data files the list of loaded files cannot
// hold as they are: how many, and the first of them, each with why.
func Unlistable(names []string) (count int, said string) {
	var refused []string
	for _, name := range names {
		switch units := len(utf16.Encode([]rune(name))); {
		case !utf8.ValidString(name):
			refused = append(refused, strconv.Quote(name)+" is not valid UTF-8, and SQL Server would keep it under another name")
		case units > MaxFileName:
			refused = append(refused, fmt.Sprintf("%q is %s characters long, and the list holds a name of %d at most", name, numtext.Grouped(units), MaxFileName))
		case strings.HasSuffix(name, " "):
			refused = append(refused, strconv.Quote(name)+" ends in a space, and SQL Server does not tell it from the name without one")
		}
	}
	said = strings.Join(refused[:min(len(refused), shownFiles)], "; ")
	if more := len(refused) - shownFiles; more > 0 {
		said += "; and " + numtext.Grouped(more) + " more"
	}
	return len(refused), said
}

// invalidFileName blocks a pipeline one of whose matching files has a name
// the list of loaded files cannot hold.
func invalidFileName(source string, files Files) Decision {
	count, said := files.unlistable()
	names, rename := "the name of 1 matching file", "rename the file, or leave it out with except"
	if count > 1 {
		names, rename = "the names of "+numtext.Count(count, "matching file"), "rename the files, or leave them out with except"
	}
	return blocked(engine.BlockInvalidFileName, "%s on the source %s cannot be kept in the list of loaded files, so nothing is read: %s; %s",
		names, source, said, rename)
}

// noMatchingFile says how many names were listed under what, and which of
// them fit the pattern and were passed over all the same.
func noMatchingFile(source string, files Files) Decision {
	under := "its root"
	if files.Under != "" {
		under = files.Under
	}
	var listed string
	switch files.Listed {
	case 0:
		listed = "no name was listed under " + under
	case 1:
		listed = "1 name was listed under " + under + ", and it does not match"
	default:
		listed = fmt.Sprintf("%s were listed under %s, and none matches", numtext.Count(files.Listed, "name"), under)
	}
	fit := func(n int) string {
		if n == 1 {
			return "1 that fits is"
		}
		return numtext.Grouped(n) + " that fit are"
	}
	if files.Hidden > 0 {
		listed += "; " + fit(files.Hidden) + " hidden: no wildcard or name part matches a name or folder that starts with . or ~$"
	}
	if files.LeftOut > 0 {
		listed += "; " + fit(files.LeftOut) + " left out by except"
	}
	if n := files.CaseOnly; n > 0 {
		fits := "1 name fits"
		if n > 1 {
			fits = numtext.Count(n, "name") + " fit"
		}
		listed += "; " + fits + " only when case is ignored: " + files.caseOnly()
	}
	return blocked(engine.BlockNoMatchingFile, "no data file matches %s on the source %s: %s", files.Pattern, source, listed)
}

// takeFromTarget makes each column of the definition that was taken from the
// target what it is there, unless a rename that is new names it otherwise.
func takeFromTarget(in Input, def definition.Definition) {
	live := definition.Definition{Columns: in.Target.Columns}
	for i := range in.Source.FromTarget {
		if at := live.Find(def.Columns[i].Name); at >= 0 {
			def.Columns[i].Type, def.Columns[i].Nullable = live.Columns[at].Type, live.Columns[at].Nullable
		}
	}
}

func decide(in Input) Decision {
	// A pipeline that already succeeded under the run key is skipped before
	// anything of it is read: a retry redoes only what did not succeed.
	if e := in.Succeeded; e != nil {
		return Decision{Skip: &Skip{Code: engine.SkipRunKey, Message: fmt.Sprintf(
			"already succeeded in run %s at %s under the run key %q", e.RunID, e.At.UTC().Format("2006-01-02T15:04:05Z"), e.RunKey)}}
	}
	// The source first: without its columns there is no definition.
	src := in.Source
	if d := unread(in); d.Block != nil {
		return d
	}
	if src.Type == project.SourceSSAS {
		// The server's names are met here alone: from here on a column has
		// its target column name.
		names, err := definition.NameSSASColumns(source.Names(src.Columns), in.Rename)
		if err != nil {
			return invalidSSASNames(src, err)
		}
		src.Columns = slices.Clone(src.Columns)
		for i, name := range names {
			src.Columns[i].Name = name
		}
	}
	if d := unclearFiles(in); d.Block != nil {
		// Why nothing matches, where a slash was meant.
		d.Warnings = append(d.Warnings, in.backslashed()...)
		return d
	}
	if d, stop := in.parquet(); stop {
		d.reread(in)
		d.sweep(in)
		return d
	}
	if d := noColumn(in); d.Block != nil {
		return d
	}
	var derive func([]source.Column) (definition.Definition, error)
	switch kind := src.kind(); kind {
	case project.SourceSQLServer:
		derive = definition.FromSQLServerTable
	case project.SourceOracle:
		derive = definition.FromOracleTable
		if src.Query {
			// A query's columns are the DuckDB types of its result.
			derive = definition.FromOracleQuery
		}
	case project.SourceSSAS:
		// A statement's columns are what its schema block declares.
		derive = definition.FromSSASStatement
	case project.SourceLocal, project.SourceSFTP, project.SourceFTP, project.SourceS3:
		// A data file's columns are what the pipeline declares, and a
		// Parquet file's what the file states.
		derive = definition.FromFileColumns
		if src.readsParquet() {
			derive = src.fromParquetColumns
		}
	default:
		panic(&project.UnnamedKindError{Switch: "the derivation of the target definition", Kind: kind})
	}
	def, err := derive(src.Columns)
	if err != nil {
		return in.refusedType(err)
	}
	takeFromTarget(in, def)
	// A SQL Server query's code-page strings cannot be cast on the source.
	// The check is of SQL Server types and collations, so it is made of no
	// other kind's.
	if src.Query && src.kind() == project.SourceSQLServer {
		if err := definition.CheckQueryStrings(src.Columns); err != nil {
			return blocked(engine.BlockCodePageStringInQuery, "%s returns %v", src.Object, err)
		}
	}
	if err := definition.CheckNames(def.Names()); err != nil {
		return blocked(engine.BlockInvalidColumnNames,
			"%s has column names no target can take: %v; name the columns apart, or shorten them, in a query", src.Object, err)
	}

	// A type refused above stays refused whatever an override declares for it.
	def, err = def.Override(in.Overrides)
	var missing *definition.MissingOverrideColumns
	switch {
	case errors.As(err, &missing):
		return blocked(engine.BlockOverrideColumnMissing,
			"the pipeline's columns names %s, which the extract of %s lacks, and columns does not rename: name each column as the extract does, or take its entry out",
			strings.Join(missing.Columns, ", "), src.Object)
	case err != nil:
		return blocked(engine.BlockOverrideColumnMissing, "the pipeline's columns cannot be applied to the extract of %s: %v", src.Object, err)
	}
	if d := in.untyped(def); d.Block != nil {
		return d
	}
	// The one refusal an override lifts, so it is asked after them.
	if err := def.CheckWidth(); err != nil {
		return blocked(engine.BlockRefusedType, "%s has %v", src.Object, err)
	}
	def.DefaultCollation = in.Target.Collation

	// Grouping columns are matched against the definition as overridden:
	// an override can make a column a max type, or stop it being one.
	d := invalidGroupBy(in, def)
	if d.Block == nil {
		d = invalidKey(in, def)
	}
	var watermark *Watermark
	if d.Block == nil {
		watermark, d = watermarkColumn(in, src, def)
	}
	// The clustered index likewise: it is refused on a first run as on any other.
	var key []string
	if d.Block == nil {
		key, err = definition.ClusteredIndex(def, in.ClusteredIndex)
		if err != nil {
			d = blocked(engine.BlockInvalidClusteredIndex,
				"the clustered_index of %s cannot be built: %v; name columns of the extract that are not max types, whose sizes together are at most %d bytes",
				in.Pipeline, err, definition.MaxKeyBytes)
		}
	}
	if d.Block == nil {
		d = in.files(decideTarget(in, def, key))
		if src.readsFiles() {
			d.agedBy(watermark)
		} else {
			d.startAt(in, watermark)
		}
		d.reread(in)
		d.sweep(in)
		d.ClusteredIndex = key
	}
	d.Definition = &def
	return d
}

// invalidSSASNames blocks an SSAS pipeline whose columns cannot be named: a
// rename key that matches no column, or columns that come to have one name.
func invalidSSASNames(src Source, err error) Decision {
	var missing *definition.MissingRenameColumns
	if errors.As(err, &missing) {
		return blocked(engine.BlockRenameColumnMissing,
			"the pipeline's rename names %s, which %s does not return: write each key as the server names the column, or take it out; the server's names are %s",
			strings.Join(missing.Columns, ", "), src.Object, strings.Join(source.Names(src.Columns), ", "))
	}
	return blocked(engine.BlockColumnNameCollision,
		"%s has columns that come to have the same name: %v; alias them apart in the statement, or give one another name under the pipeline's rename, by its server name",
		src.Object, err)
}

// invalidGroupBy blocks a group replace pipeline whose grouping columns
// cannot be matched: one that is not a column of the extract, or one that
// lands as a max type, which SQL Server cannot compare group by group. It
// is the same on a first run as on any other.
func invalidGroupBy(in Input, def definition.Definition) Decision {
	if in.Strategy != project.StrategyGroupReplace {
		return Decision{}
	}
	problems := unmatchable(in, def, in.GroupBy, "a grouping column")
	if problems == "" {
		return Decision{}
	}
	return blocked(engine.BlockInvalidGroupBy,
		"the group_by of %s cannot be used: %s; name columns of the extract that are not max types", in.Pipeline, problems)
}

// invalidKey blocks a merge pipeline whose key rows cannot be matched by, for
// the same two reasons, on a first run as on any other.
func invalidKey(in Input, def definition.Definition) Decision {
	if in.Strategy != project.StrategyMerge {
		return Decision{}
	}
	problems := unmatchable(in, def, in.Key, "a key column")
	if problems == "" {
		return Decision{}
	}
	return blocked(engine.BlockInvalidKey,
		"the key of %s cannot be used: %s; name columns of the extract that are not max types", in.Pipeline, problems)
}

// unmatchable says which of the declared columns SQL Server cannot match rows
// by: one that is not in the extract, and one that lands as a max type. Each
// was to be a what. It is empty when every column can be used.
func unmatchable(in Input, def definition.Definition, declared []string, what string) string {
	var missing, maxTyped []string
	for _, written := range declared {
		at := def.Find(written)
		switch {
		case at < 0:
			missing = append(missing, written)
		case def.Columns[at].Max():
			maxTyped = append(maxTyped, fmt.Sprintf("%s (%s)", def.Columns[at].Name, def.Columns[at].Type))
		}
	}
	var problems []string
	if missing != nil {
		problems = append(problems, fmt.Sprintf("%s not in the extract of %s", list(missing, "is", "are"), in.Source.Object))
	}
	if maxTyped != nil {
		problems = append(problems, fmt.Sprintf("%s a max type, which cannot be %s", list(maxTyped, "lands as", "land as"), what))
	}
	return strings.Join(problems, "; ")
}

// list is one or more columns and the verb that agrees with them.
func list(columns []string, one, many string) string {
	if len(columns) == 1 {
		return "column " + columns[0] + " " + one
	}
	return "columns " + strings.Join(columns, ", ") + " " + many
}

// multiByte are the code pages that hold some characters in more than one
// byte: there a char or varchar length is not a count of characters, so no
// column override may declare one.
var multiByte = map[int]bool{932: true, 936: true, 949: true, 950: true, 65001: true}

// codePageOverrides are the columns a column override declares as char or
// varchar, each with its type.
func codePageOverrides(def definition.Definition) []string {
	var out []string
	for _, c := range def.Columns {
		if c.Declared != nil && (c.Declared.Name == "char" || c.Declared.Name == "varchar") {
			out = append(out, fmt.Sprintf("%s (%s)", c.Name, c.Type))
		}
	}
	return out
}

// decideTarget is the part of a decision made from the target, given the
// definition the source's columns derive and the key of the clustered index
// the pipeline declares.
func decideTarget(in Input, def definition.Definition, key []string) Decision {
	t := in.Target
	switch {
	case !t.DatabaseExists:
		return blocked(engine.BlockMissingDatabase,
			"the database of %s does not exist, and scoot never creates one: create it, or correct the target", t.Name)
	case multiByte[t.CodePage] && len(codePageOverrides(def)) > 0:
		return blocked(engine.BlockMultiByteCodePageOverride,
			"the database of %s has the default collation %s, whose code page %d is multi-byte, and a column override declares char or varchar there: %s; declare nchar or nvarchar instead",
			t.Name, t.Collation, t.CodePage, strings.Join(codePageOverrides(def), ", "))
	case t.TableExists && !t.Managed:
		return blocked(engine.BlockTargetNotManaged,
			"%s exists and scoot has no record of creating it; scoot writes only to targets it created: drop or rename the table, or give the pipeline another target", t.Name)
	case !t.SchemaExists && !in.CreateSchemas:
		return blocked(engine.BlockMissingSchema,
			"the schema of %s does not exist and the environment's create_schemas is false: create the schema, or set create_schemas to true", t.Name)
	case !t.TableExists:
		// A first run is the same under every strategy.
		return Decision{Action: engine.ActionCreateTable, FirstRun: true, CreatesSchema: !t.SchemaExists}
	}
	// A full refresh discards the target's rows whatever its last successful
	// pipeline run recorded, so nothing of that record stops it. A protected
	// pipeline is never discarded: it is decided as any other run is, and
	// then skipped unless that run is blocked.
	discard := in.FullRefresh && !in.Protected
	d := later(in, def, key, discard)
	if in.FullRefresh && in.Protected && d.Block == nil {
		return Decision{Skip: &Skip{Code: engine.SkipProtected, Message: fmt.Sprintf(
			"%s is protected, and a full refresh would discard the %s of %s; take protected out of the pipeline to let a full refresh replace them",
			in.Pipeline, held(t), t.Name)}}
	}
	return d
}

// later decides a run into a managed target that exists. discard says the
// run is a full refresh that may discard the target's rows.
func later(in Input, def definition.Definition, key []string, discard bool) Decision {
	if !discard {
		if d := guard(in); d.Block != nil {
			return d
		}
	}
	// The clustered index is part of the definition: a change to it is the
	// last change, and a full refresh never switches into a table whose
	// index differs.
	changes := changes(in, def, key)
	if how, changesInPlace := inPlaceStrategies[in.Strategy]; changesInPlace {
		if discard {
			// The same swap as full: the table keeps its identity when its
			// definition is unchanged, and is replaced when it changed. Kept,
			// it is switched into, which takes one collation on both sides.
			if len(changes) == 0 {
				if d := collationChanged(in, true); d.Block != nil {
					return d
				}
			}
			return Decision{Action: engine.ActionDiscardAndReload, Changes: changes, GrantsLost: len(changes) > 0}
		}
		d := inPlace(in, changes, how.action, how.words)
		if d.Block == nil {
			if c := collationChanged(in, false); c.Block != nil {
				return c
			}
		}
		if d.Block == nil && in.Target.LoadStateDamage != "" && !passesOverDamage(in) {
			// Said last: a full refresh, which clears every block before
			// this one but a changed collation, clears the damage with it.
			return blocked(engine.BlockLoadStateDamaged, "%s; %s", damaged(in), repair(in))
		}
		return d
	}
	// A full pipeline applies any definition change by replacing the table,
	// a change to the clustered index included. It replaces every row, so
	// damaged load state stops nothing here, and its success clears it.
	if len(changes) > 0 {
		return Decision{Action: engine.ActionReplaceTable, Changes: changes, GrantsLost: true}
	}
	if d := collationChanged(in, true); d.Block != nil {
		return d
	}
	return Decision{Action: engine.ActionTruncateAndSwitch}
}

// shownColumns is how many columns a message names before it counts the rest.
const shownColumns = 5

// collationChanged blocks a run that keeps a table with an nchar or nvarchar
// column whose collation is not the default of its database, which the load
// table's column has, where the run needs the two alike. A run that switches
// its rows into the table needs that of every column. Any other needs it of
// the columns it matches the extract's rows with the target's by, because SQL
// Server does not compare the two. A run that replaces the table makes the
// column anew, and is not asked. A char or varchar column's collation is part
// of the definition, and never comes here changed.
func collationChanged(in Input, switches bool) Decision {
	t := in.Target
	columns := t.Columns
	if !switches {
		by := in.Key
		if in.Strategy == project.StrategyGroupReplace {
			by = in.GroupBy
		}
		live := definition.Definition{Columns: t.Columns}
		columns = nil
		for _, written := range by {
			if at := live.Find(written); at >= 0 {
				columns = append(columns, live.Columns[at])
			}
		}
	}
	var changed []definition.Column
	indexed, oneCollation := false, true
	for _, c := range columns {
		if c.Collation == "" || t.Collation == "" || strings.EqualFold(c.Collation, t.Collation) {
			continue
		}
		changed = append(changed, c)
		oneCollation = oneCollation && strings.EqualFold(c.Collation, changed[0].Collation)
		if t.ClusteredIndex != nil && slices.ContainsFunc(t.ClusteredIndex.Columns, func(name string) bool { return strings.EqualFold(name, c.Name) }) {
			indexed = true
		}
	}
	if changed == nil {
		return Decision{}
	}
	shown := changed[:min(len(changed), shownColumns)]
	more := len(changed) - len(shown)
	var names, has, alter []string
	for _, c := range shown {
		names, has = append(names, c.Name), append(has, c.Name+" has "+c.Collation)
		null := "NOT NULL"
		if c.Nullable {
			null = "NULL"
		}
		alter = append(alter, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s %s COLLATE %s %s", t.Table.Quoted(), sqltext.Bracket(c.Name), c.Type, t.Collation, null))
	}
	what, collations := "column "+names[0], strings.Join(has, ", ")
	if len(changed) > 1 {
		what = "columns " + strings.Join(names, ", ")
		if oneCollation {
			collations = "all have " + changed[0].Collation
		}
	}
	do := strings.Join(alter, "; ")
	if more > 0 {
		// One statement shows how; every one of them would bury the rest.
		what += fmt.Sprintf(" and %d more", more)
		do = fmt.Sprintf("%s, and the other %d in the same way, each with its own type and nullability", alter[0], len(changed)-1)
	}
	problem, reason := "the extract cannot be switched into "+t.Name+" because of "+what, "a switch takes one collation on both sides"
	if !switches {
		one, many := "a key column", "key columns"
		if in.Strategy == project.StrategyGroupReplace {
			one, many = "a grouping column", "grouping columns"
		}
		if len(changed) > 1 {
			one = many
		}
		problem, reason = "the rows of "+t.Name+" cannot be matched by "+what+", "+one, "SQL Server does not compare the two"
	}
	first, last := "", ""
	switch index := t.ClusteredIndex; {
	case indexed && switches:
		// Without its index, or with a unique one, the table differs from
		// its definition, and the run would replace it.
		first = definition.DropClusteredIndex(t.Table, *index) + "; then "
		last = "; then " + definition.CreateClusteredIndex(t.Table, index.Columns) +
			", the index as it was, not unique: a unique one or none is a change of the table's definition, and the run replaces the table and loses the grants made on it"
	case indexed:
		first = definition.DropClusteredIndex(t.Table, *index) + "; then "
		last = "; the next run builds the clustered index again as the pipeline declares it"
		if len(in.ClusteredIndex) == 0 {
			// The index was made by hand, or is declared no more: no run
			// makes it again.
			last = "; the next run leaves the table a heap, because the pipeline declares no clustered index"
		}
	}
	return blocked(engine.BlockCollationChanged,
		"%s: %s there, and the extract is loaded with the default collation of the database, %s, and %s; give the table that collation again: run %s%s%s",
		problem, collations, t.Collation, reason, first, do, last)
}

// held is the rows a target holds, in words: the count when it is known.
func held(t Target) string {
	if t.Rows == nil {
		return "rows"
	}
	return numtext.Count(*t.Rows, "row")
}

// fullRefresh is the way out of a block that only a full refresh clears:
// what to run and how many rows that discards. A protected pipeline is
// skipped by a full refresh, so its protection has to go first.
func fullRefresh(in Input) string {
	discards := "which discards the rows it holds"
	if in.Target.Rows != nil {
		discards = "which discards the " + numtext.Count(*in.Target.Rows, "row") + " it holds"
	}
	run := "run with --full-refresh to replace the table, " + discards + " and loads the current extract"
	if in.Protected {
		return fmt.Sprintf("%s is protected, and a full refresh skips a protected pipeline: take protected out of the pipeline, then %s", in.Pipeline, run)
	}
	return run
}

// guard stops a pipeline whose strategy, grouping columns or merge key differ
// from those of its target's last successful pipeline run: the rows the target
// holds were loaded under another rule, and only --full-refresh replaces
// them. The columns are compared as sets, ignoring case and order.
func guard(in Input) Decision {
	t := in.Target
	switch {
	case t.Strategy != in.Strategy:
		return blocked(engine.BlockStrategyChanged,
			"the strategy of %s is %s, and the last successful pipeline run into %s was %s; %s",
			in.Pipeline, in.Strategy, t.Name, t.Strategy, fullRefresh(in))
	case in.Strategy == project.StrategyGroupReplace && !sameSet(in.GroupBy, t.GroupBy):
		return blocked(engine.BlockGroupByChanged,
			"the grouping columns of %s are %s, and the last successful pipeline run into %s grouped by %s; %s",
			in.Pipeline, strings.Join(in.GroupBy, ", "), t.Name, strings.Join(t.GroupBy, ", "), fullRefresh(in))
	case in.Strategy == project.StrategyMerge && !sameSet(in.Key, t.Key):
		return blocked(engine.BlockKeyChanged,
			"the key of %s is %s, and the rows of %s were matched by %s; %s",
			in.Pipeline, strings.Join(in.Key, ", "), t.Name, strings.Join(t.Key, ", "), fullRefresh(in))
	}
	return Decision{}
}

// sameSet says two lists of column names hold the same names, ignoring case
// and order.
func sameSet(a, b []string) bool {
	set := func(list []string) map[string]bool {
		out := map[string]bool{}
		for _, name := range list {
			out[strings.ToLower(name)] = true
		}
		return out
	}
	x, y := set(a), set(b)
	if len(x) != len(y) {
		return false
	}
	for name := range x {
		if !y[name] {
			return false
		}
	}
	return true
}

// changes are the differences between the live table and what the pipeline
// now derives and declares: the columns' in the order Compare gives them,
// then the clustered index's.
func changes(in Input, def definition.Definition, key []string) []definition.Change {
	changes := definition.Compare(definition.Definition{Columns: in.Target.Columns}, def)
	if c := definition.CompareIndex(in.Target.ClusteredIndex, key); c != nil {
		changes = append(changes, *c)
	}
	return changes
}

// inPlaceStrategies are the strategies that change their target in place on a
// later run: the action each takes, and what a message calls a pipeline of
// it. A strategy that is not here replaces every row.
var inPlaceStrategies = map[string]struct {
	action engine.Action
	words  string
}{
	project.StrategyAppend:       {engine.ActionInsert, "an append pipeline"},
	project.StrategyGroupReplace: {engine.ActionReplaceGroups, "a group replace pipeline"},
	project.StrategyMerge:        {engine.ActionMerge, "a merge pipeline"},
}

// inPlace decides a later run of a strategy that changes its target in
// place, by its action and what a message calls it. A column the extract gained is added to
// the table, nullable, and a changed clustered index is rebuilt; any other
// definition change, a new column declared NOT NULL included, needs the
// table replaced, which only --full-refresh does.
func inPlace(in Input, changes []definition.Change, action engine.Action, words string) Decision {
	var needs []string
	for _, c := range changes {
		switch c.Change {
		case engine.ChangeColumnAdded:
			// The rows the table holds are given NULL in an added column.
			if !c.To.Nullable {
				needs = append(needs, fmt.Sprintf("column %s (%s) is new, and a column added in place is nullable", c.Column, c.To.Written()))
			}
		case engine.ChangeColumnRemoved:
			needs = append(needs, fmt.Sprintf("column %s (%s) was removed from the extract", c.Column, c.From.Written()))
		case engine.ChangeTypeChanged, engine.ChangeNullabilityChanged:
			needs = append(needs, fmt.Sprintf("column %s changed from %s to %s", c.Column, c.From.Written(), c.To.Written()))
		}
	}
	if needs == nil {
		return Decision{Action: action, Changes: changes}
	}
	d := blocked(engine.BlockDefinitionChangeNeedsFullRefresh,
		"the definition of %s changed in a way %s cannot apply in place: %s; %s",
		in.Target.Name, words, strings.Join(needs, "; "), fullRefresh(in))
	d.Changes = changes
	return d
}

func blocked(code engine.PipelineErrorCode, format string, args ...any) Decision {
	return Decision{Block: &Block{Code: code, Message: fmt.Sprintf(format, args...)}}
}
