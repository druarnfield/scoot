package engine

// PlanRequest is what Plan takes: the fields Run takes, so a plan previews
// exactly the matching run.
type PlanRequest struct {
	ProjectDir string `json:"project_dir"`
	// Environment names the environment; empty means the project's default.
	Environment string `json:"environment"`
	// Select and Exclude are selectors: an exact pipeline name or tag:<tag>.
	Select      []string `json:"select"`
	Exclude     []string `json:"exclude"`
	FullRefresh bool     `json:"full_refresh"`
	// Reread asks for every row to be read again and none to be discarded. It
	// is refused, with reread_refused, with FullRefresh and when an append
	// pipeline is selected.
	Reread bool `json:"reread"`
	// RereadFrom asks for a reread that starts at a value of the watermark
	// column, itself included, and discards nothing. It is written as a
	// message shows a watermark, and is empty when none was given. It takes one
	// selected pipeline, a merge with a watermark, and is refused, with
	// reread_refused, for any other selection and with FullRefresh or Reread.
	RereadFrom string `json:"reread_from"`
	// Sweep asks each selected merge with a watermark to compare the key and
	// the watermark column of every source row with its target first, and to
	// read again what is missing or different, however old. It has no effect
	// on any other pipeline, which runs as on any run. It is refused, with
	// sweep_refused, with FullRefresh, Reread or RereadFrom.
	Sweep bool `json:"sweep"`
	// RunKey is empty when none was given.
	RunKey string `json:"run_key"`
}

// PlanResult is what a run would do to each selected pipeline's target. It
// is the `plan --format json` document. No source row was read to make it,
// but for those of an SSAS pipeline's values statement.
type PlanResult struct {
	Project     string `json:"project"`
	Environment string `json:"environment"`
	FullRefresh bool   `json:"full_refresh"`
	// Reread says that a reread was asked for, of every row or from a value,
	// and RereadFrom is that value as it was given; nil when there is none.
	Reread     bool    `json:"reread"`
	RereadFrom *string `json:"reread_from"`
	// Sweep says that a sweep was asked for. Each pipeline's Sweep says
	// whether the run would compare anything of it.
	Sweep  bool    `json:"sweep"`
	RunKey *string `json:"run_key"`
	// StateSchemaExists is false when the environment has no state schema
	// yet: the first run creates it, and until then no target is managed.
	StateSchemaExists bool        `json:"state_schema_exists"`
	Summary           PlanSummary `json:"summary"`
	// Pipelines has one entry per selected pipeline, in name order.
	Pipelines []PipelinePlan `json:"pipelines"`
}

// PlanSummary counts a plan's pipelines by outcome, and its warnings.
type PlanSummary struct {
	Selected int `json:"selected"`
	WouldRun int `json:"would_run"`
	Blocked  int `json:"blocked"`
	Skipped  int `json:"skipped"`
	Warnings int `json:"warnings"`
}

// PipelinePlan is one pipeline's part of a plan.
type PipelinePlan struct {
	Pipeline string `json:"pipeline"`
	// Source is the name of the source the pipeline reads.
	Source string `json:"source"`
	// SourceType is that source's type, as a source file writes it:
	// sqlserver, oracle, ssas or local.
	SourceType string `json:"source_type"`
	// Target is the target as one three-part name.
	Target   string `json:"target"`
	Strategy string `json:"strategy"`
	// GroupBy is the grouping columns, in the extract's spelling where the
	// extract's columns are known; empty when the strategy has none.
	GroupBy []string `json:"group_by"`
	// Key is a merge pipeline's key, the columns that identify one row,
	// spelled as GroupBy is; empty under any other strategy.
	Key []string `json:"key"`
	// ClusteredIndex is the declared key columns in key order; nil for a
	// heap.
	ClusteredIndex []string    `json:"clustered_index" list:"null_when_none"`
	Outcome        PlanOutcome `json:"outcome"`
	// Action is nil when the pipeline is skipped or blocked, and when it
	// would run and change nothing, because its file set is empty: each
	// matching file is loaded or still settling, or none matches and it
	// declares no_files: ok.
	Action *Action `json:"action"`
	// FirstRun says the run would create the target.
	FirstRun bool `json:"first_run"`
	// GrantsLost says the run would replace a table that exists, losing the
	// grants made directly on it.
	GrantsLost bool `json:"grants_lost"`
	// CreatesSchema says the run would create the target's schema.
	CreatesSchema bool `json:"creates_schema"`
	// TargetRows is the target's current row count, from table metadata;
	// nil when there is no managed target to count.
	TargetRows *int64 `json:"target_rows"`
	// Definition is the whole target definition on a first run, one entry
	// per column in the extract's order; nil otherwise.
	Definition []DefinitionColumn `json:"definition" list:"null_when_none"`
	// DefinitionChanges is empty on a first run.
	DefinitionChanges []DefinitionChange `json:"definition_changes"`
	Warnings          []Warning          `json:"warnings"`
	Block             *Block             `json:"block"`
	Skip              *Skip              `json:"skip"`
	// Watermark is where a merge pipeline with a watermark would start to
	// read; nil when it declares none, and when the pipeline is skipped or
	// blocked.
	Watermark *PlanWatermark `json:"watermark"`
	// Sweep is what a sweep that was asked for would do to the pipeline; nil
	// when none was, and when the pipeline is skipped or blocked.
	Sweep *PlanSweep `json:"sweep"`
	// Files is what a pipeline that reads data files found when it listed
	// them; nil for any other source, when the pipeline is skipped, and
	// when its source could not be listed.
	Files *PlanFiles `json:"files"`
	// ValuesStatementRan says this plan ran the pipeline's values statement
	// to its end for its chunk values: the one read of source rows a plan
	// makes. False when the pipeline has none, when it is skipped, when its
	// source could not be reached, when the statement failed, and when scoot
	// refused it at its columns, with no row of it read.
	ValuesStatementRan bool `json:"values_statement_ran"`
}

// PlanFiles is the listing a plan made for a pipeline that reads data
// files, and the file set a run would read.
type PlanFiles struct {
	// Listed is how many names the source listed, and Matched how many of
	// them match the file pattern.
	Listed  int64 `json:"listed"`
	Matched int64 `json:"matched"`
	// Hidden is how many names fit the file pattern and are passed over,
	// since no wildcard matches a name or folder that starts with . or ~$.
	// They are not among the matched. Settling and Loaded are the matching
	// files a run would leave out: still within their settling time, and
	// already loaded.
	Hidden   int64 `json:"hidden"`
	Settling int64 `json:"settling"`
	Loaded   int64 `json:"loaded"`
	// Fetched is what the plan fetched to decide.
	Fetched PlanFetched `json:"fetched"`
	// FileSet is every data file a run would read, in the order of their
	// names. One whose name fits in more than one way, which blocks the
	// pipeline, is matched and not here.
	FileSet []PlanFile `json:"file_set"`
}

// PlanFetched counts the data files a plan fetched, or read in place, and
// why. A file read for both reasons is in both counts and once in Files.
type PlanFetched struct {
	Files int64 `json:"files"`
	Bytes int64 `json:"bytes"`
	// Compared is how many files had their footers read to compare their
	// columns, and Hashed how many loaded files were read to see whether
	// their bytes changed.
	Compared int64 `json:"compared"`
	Hashed   int64 `json:"hashed"`
}

// PlanFile is one data file of a file set.
type PlanFile struct {
	// Name is the file's name under its source's root.
	Name string `json:"name"`
	// Reason is why a run would read it.
	Reason FileReason `json:"reason"`
	// NameParts are the values of the file pattern's name parts, by name.
	NameParts map[string]string `json:"name_parts"`
}

// FileReason is why a data file is in a file set, from a closed set.
type FileReason string

const (
	// FileNew is a matching file that is not a loaded file, or under append a
	// changed one that a run loaded with no rows.
	FileNew FileReason = "new"
	// FileChanged is a loaded file whose bytes are no longer those that were
	// loaded.
	FileChanged FileReason = "changed"
	// FileGroupReadAgain is a loaded file that has not changed, read because
	// a group replace pipeline reads its group again: a file of the same
	// group is new or changed.
	FileGroupReadAgain FileReason = "group_read_again"
	// FileAccepted is an accepted file, read because the run passes over the
	// list of loaded files, or reads the file's group again.
	FileAccepted FileReason = "accepted"
	// FileReread is a loaded file, changed or not, that a reread reads.
	FileReread FileReason = "reread"
)

// PlanSweep is what a sweep would do to one pipeline.
type PlanSweep struct {
	// Compares says the run would compare the key and the watermark column of
	// every source row with the target, and read again those below the start
	// of its ordinary read that are missing or different.
	Compares bool `json:"compares"`
	// NoEffect is why the sweep has no effect on the pipeline, which runs as on
	// any run; nil when it compares.
	NoEffect *string `json:"no_effect"`
}

// PlanWatermark is where the read of a pipeline with a watermark starts, and
// why. A value is a string: a number in full, a date and time with six
// decimals, a rowversion in hexadecimal.
type PlanWatermark struct {
	// Column is the watermark column, as the source spells it.
	Column string `json:"column"`
	// Recorded is the value recorded for the target; nil when there is none
	// of this column, and under a full refresh or a reread of every row, which
	// pass over it.
	Recorded *string `json:"recorded"`
	// Overlap is how far below the recorded value the read starts, as the
	// pipeline declares it: "2 hours", or "100" for a number. Nil when it
	// declares none.
	Overlap *string `json:"overlap"`
	// ReadsFrom is the value the read starts from, itself included and the
	// overlap already taken off; nil when every row is read. Under a reread
	// from a value it is that value, with no overlap taken off.
	ReadsFrom *string    `json:"reads_from"`
	Reason    ReadReason `json:"reason"`
}

// ReadReason is why a read starts where it does, from a closed set.
type ReadReason string

const (
	// ReadFromRecord: from the recorded watermark. After every other reason
	// every row is read.
	ReadFromRecord ReadReason = "record"
	ReadFirstRun   ReadReason = "first_run"
	// ReadFullRefresh: the target's rows are discarded, and its watermark
	// with them.
	ReadFullRefresh ReadReason = "full_refresh"
	// ReadReread: a reread was asked for. It reads from the value it was given,
	// or every row where it was given none and passed over the recorded
	// watermark or a damaged one. A reread that would have read every row
	// anyway has the reason it would have had.
	ReadReread ReadReason = "reread"
	// ReadWatermarkMissing: none is recorded, for instance because it was
	// just declared.
	ReadWatermarkMissing ReadReason = "watermark_missing"
	// ReadWatermarkChanged: the one recorded is of another column, of another
	// type family, or a value the column's type can no longer hold.
	ReadWatermarkChanged ReadReason = "watermark_changed"
	// ReadColumnAdded: the extract has a column the target lacks, and the rows
	// below the watermark are read so that they get its value too.
	ReadColumnAdded ReadReason = "column_added"
	// ReadNoValueRecorded: no row extracted so far had a value that could be
	// the watermark.
	ReadNoValueRecorded ReadReason = "no_value_recorded"
	// ReadNoWatermark: the merge reads a table or a query and declares no
	// watermark. No plan or run result
	// says it, since neither has a watermark then; a pipeline run records it.
	ReadNoWatermark ReadReason = "no_watermark"
	// ReadNewFiles: the merge reads data files, and read those that are new
	// or changed since its list of loaded files was written; none, when
	// there was none. A list with no file in it is a list. A merge over data
	// files that made its target, was a full refresh, was asked for a reread
	// or found no list records that reason instead.
	ReadNewFiles ReadReason = "new_files"
	// ReadLoadedFilesMissing: the merge reads data files and found no list of
	// loaded files, so every matching file was new to it, whether the target
	// had rows or not.
	ReadLoadedFilesMissing ReadReason = "loaded_files_missing"
)

// PlanOutcome is what a plan says of a pipeline, from a closed set.
type PlanOutcome string

const (
	PlanWouldRun PlanOutcome = "would_run"
	PlanSkipped  PlanOutcome = "skipped"
	PlanBlocked  PlanOutcome = "blocked"
)

// DefinitionColumn is one column of a target definition. Type is the type as
// the DDL writes it, a carried collation included.
type DefinitionColumn struct {
	Column   string `json:"column"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
}

// DefinitionChange is one difference between the derived definition and the
// live table. A column change fills Column and the type and nullability of
// each side that has the column; an index change leaves Column nil and fills
// only the sides' clustered index.
type DefinitionChange struct {
	Change DefinitionChangeCode `json:"change"`
	Column *string              `json:"column"`
	From   *DefinitionSide      `json:"from"`
	To     *DefinitionSide      `json:"to"`
}

// DefinitionSide is one side of a definition change.
type DefinitionSide struct {
	Type           *string  `json:"type"`
	Nullable       *bool    `json:"nullable"`
	ClusteredIndex []string `json:"clustered_index" list:"null_when_none"`
}

// DefinitionChangeCode is a code from the closed set of the differences
// between two definitions: the derived one and the live table's, which is a
// definition change, or two entries of a target's definition history.
type DefinitionChangeCode string

const (
	ChangeColumnAdded           DefinitionChangeCode = "column_added"
	ChangeColumnRemoved         DefinitionChangeCode = "column_removed"
	ChangeTypeChanged           DefinitionChangeCode = "type_changed"
	ChangeNullabilityChanged    DefinitionChangeCode = "nullability_changed"
	ChangeClusteredIndexChanged DefinitionChangeCode = "clustered_index_changed"
	// ChangeSourceTypeChanged: the column's source type changed and nothing
	// else of it did. Only a target's definition history has it: the target
	// itself is the same, so it is no definition change and no plan has it.
	ChangeSourceTypeChanged DefinitionChangeCode = "source_type_changed"
)

// Warning is something in a plan to review that stops nothing. Column is nil
// when it concerns the whole pipeline.
type Warning struct {
	Code    WarningCode `json:"code"`
	Column  *string     `json:"column"`
	Message string      `json:"message"`
}

// WarningCode is a code from the closed set of plan warning codes.
type WarningCode string

const (
	WarnUnknownStringLength WarningCode = "unknown_string_length"
	WarnUnconstrainedNumber WarningCode = "unconstrained_number"
	// WarnUndeclaredType: an SSAS column, an MDX measure, whose type the
	// server does not declare, lands as float.
	WarnUndeclaredType WarningCode = "undeclared_type"
	// WarnReadsEveryRow: a merge with a watermark reads every row, because
	// the recorded watermark is missing or not of the declared column, or
	// because a column is added.
	WarnReadsEveryRow WarningCode = "reads_every_row"
	// WarnSourceChanged: a merge reads on from a watermark that was recorded
	// from another source, table or query, so the rows the change brings in
	// below it are not read.
	WarnSourceChanged WarningCode = "source_changed"
	// WarnSameContentLoaded is a data file an append loaded under a new name
	// whose content a loaded file already has. Only a run gives it: a plan
	// does not look for loaded content under a new name.
	WarnSameContentLoaded WarningCode = "same_content_loaded"
	// WarnAcceptedFilesRead: accepted files are read, though an operator
	// recorded them as loaded, because the run reads every matching file, or
	// reads their group again.
	WarnAcceptedFilesRead WarningCode = "accepted_files_read"
	// WarnChangedFileReadAgain: a merge that does not keep the newest row of
	// each key reads a changed file again, and the later read wins.
	WarnChangedFileReadAgain WarningCode = "changed_file_read_again"
	// WarnLoadedFilesGone: loaded files no longer match, and their group is
	// read again without them or a full refresh loads the target anew, so
	// rows they gave leave the target.
	WarnLoadedFilesGone WarningCode = "loaded_files_gone"
	// WarnFileNameCase: names were listed that fit the file pattern only
	// when case is ignored. They are not read: a name's case counts.
	WarnFileNameCase WarningCode = "file_name_case"
	// WarnFilePatternBackslash: the file pattern holds a backslash, and
	// listed names would fit it with each backslash read as /. A folder is
	// written with / on every machine.
	WarnFilePatternBackslash WarningCode = "file_pattern_backslash"
	// WarnHeldWhileSettling: a loaded file is still settling, and the group
	// it is in, or the whole target where a run replaces every row, is not
	// read until it has settled.
	WarnHeldWhileSettling WarningCode = "held_while_settling"
	// WarnLoadedFilesEmpty: loaded files that gave rows hold none now, and a
	// group replace that groups by a column of the data cannot tell which
	// groups those rows are in, so they may remain in the target.
	WarnLoadedFilesEmpty WarningCode = "loaded_files_empty"
	// WarnLoadedFilesMissing: the target has rows and no list of loaded
	// files, so a merge or a group replace reads every matching file. Under
	// append the same is a block.
	WarnLoadedFilesMissing WarningCode = "loaded_files_missing"
	// WarnLoadedFilesWithoutTarget: the target's table is not there and its
	// list holds files a run loaded, so the table was dropped: a run loads
	// it again from every matching file, and the rows of a loaded file that
	// no longer matches do not come back.
	WarnLoadedFilesWithoutTarget WarningCode = "loaded_files_without_target"
	// WarnLoadedFilesLackColumn: a column is added to the target, and the
	// rows of the loaded files the run does not read stay NULL there.
	WarnLoadedFilesLackColumn WarningCode = "loaded_files_lack_column"
	// WarnRootMoved: the source's kind, host or root is not the one the
	// loaded files were read from, so every matching file is hashed once.
	WarnRootMoved WarningCode = "root_moved"
	// WarnReadingChanged: the pipeline's format, its block or its columns are
	// not those the loaded files were read with, and the rows of those the
	// run does not read stay as they were read.
	WarnReadingChanged WarningCode = "reading_changed"
	// WarnSettledForNoEffect: the pipeline declares settled_for on an s3
	// source, whose listing holds only finished objects, so the wait only
	// delays the load.
	WarnSettledForNoEffect WarningCode = "settled_for_no_effect"
)

// Block says why a pipeline cannot run. Its code is one of the block codes.
type Block struct {
	Code    PipelineErrorCode `json:"code"`
	Message string            `json:"message"`
}
