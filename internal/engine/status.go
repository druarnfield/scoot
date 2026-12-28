package engine

// StatusRequest is what Status takes.
type StatusRequest struct {
	ProjectDir string `json:"project_dir"`
	// Environment names the environment; empty means the project's default.
	Environment string `json:"environment"`
	// Select and Exclude filter which pipelines are shown, with the
	// selectors plan and run take.
	Select  []string `json:"select"`
	Exclude []string `json:"exclude"`
	// RunID, when not empty, shows that run's pipelines instead of each
	// pipeline's latest run.
	RunID string `json:"run_id"`
	// Runs asks for the project's recent runs in the environment, newest
	// first, instead of any pipeline's. It is a view of its own: Select,
	// Exclude and RunID do not apply to it, and the command line refuses
	// them with it.
	Runs bool `json:"runs"`
	// History, when not empty, names the one pipeline whose history to show.
	// It is a view of its own, as Runs is, and the command line refuses the
	// two together.
	History string `json:"history"`
	// Limit is the most entries Runs lists, or pipeline runs History shows;
	// zero means DefaultStatusLimit. It applies to no other view.
	Limit int `json:"limit"`
}

// DefaultStatusLimit is how many entries a list of Status has at most when
// its request sets no Limit.
const DefaultStatusLimit = 20

// StatusResult is what the state schema says about the project's pipelines.
// It is the `status --format json` document. Nothing was written to read it.
type StatusResult struct {
	Project     string `json:"project"`
	Environment string `json:"environment"`
	// StateSchemaExists is false when the environment has no state schema
	// yet: every pipeline has then never run.
	StateSchemaExists bool `json:"state_schema_exists"`
	// Run is the run asked for with RunID; nil otherwise.
	Run *StatusRun `json:"run"`
	// Pipelines has one entry per pipeline shown, in name order: each
	// selected pipeline's latest pipeline run, or under RunID that run's.
	// It is empty under Runs, which shows no pipeline, and under History.
	Pipelines []PipelineStatus `json:"pipelines"`
	// Runs is the recent runs asked for with Runs, newest first; empty when
	// they were not asked for.
	Runs []ListedRun `json:"runs"`
	// History is the history of the pipeline asked for with History; nil
	// when it was not asked for.
	History *PipelineHistory `json:"history"`
}

// PipelineHistory is one pipeline's history in the environment.
type PipelineHistory struct {
	Pipeline string `json:"pipeline"`
	// Target is the target as one three-part name: as the newest pipeline run
	// recorded it, or for a pipeline that never ran as the project declares
	// it now.
	Target string `json:"target"`
	// InProject is false for a pipeline that has left the project and is
	// shown from its records.
	InProject bool `json:"in_project"`
	// Failure is where the pipeline began to fail; nil when it has not failed
	// since it last succeeded.
	Failure *FailingSince `json:"failure"`
	// DefinitionHistory is the definition history of Target, newest first:
	// every entry, whatever the request's Limit. It is empty until a pipeline
	// run into the target has recorded one.
	DefinitionHistory []DefinitionEntry `json:"definition_history"`
	// LoadState is what is recorded about how the rows of Target were loaded;
	// nil when nothing is: no merge key, no watermark and no damaged record.
	LoadState *LoadState `json:"load_state"`
	// LoadedFiles sums up the list of loaded files of Target; nil when it has
	// no list, and when the load state is damaged or being written.
	LoadedFiles *LoadedFilesSummary `json:"loaded_files"`
	// PipelineRuns are its pipeline runs, newest first, up to the request's
	// Limit; empty when it has never run. LastSuccessAt is nil in each.
	PipelineRuns []PipelineStatus `json:"pipeline_runs"`
}

// LoadState is what is recorded about how a target's rows were loaded. It is
// true only while scoot is the target's only writer.
type LoadState struct {
	// Key is the merge key of the last successful pipeline run into the
	// target; empty when that was no merge.
	Key []string `json:"key"`
	// Watermark is nil when none is recorded, when the record is damaged and
	// while it is being written.
	Watermark *RecordedWatermark `json:"watermark"`
	// Damaged is why the record cannot be read; nil when it can.
	Damaged *string `json:"damaged"`
	// BeingWritten is true when a run held the record and had not committed it,
	// so that it was not read: Key is then empty, and Watermark and Damaged
	// nil. A database with READ_COMMITTED_SNAPSHOT on gives what was recorded
	// before that run instead.
	BeingWritten bool `json:"being_written"`
}

// LoadedFilesSummary is how many data files a target's rows came from, as its
// list of loaded files holds them.
type LoadedFilesSummary struct {
	// Files is how many loaded files there are, and Accepted how many of them
	// an operator accepted and scoot did not load.
	Files    int64 `json:"files"`
	Accepted int64 `json:"accepted"`
	// Newest is the file scoot loaded last, the last by name of those loaded
	// at the same moment; nil when it loaded none of those listed.
	Newest *NewestLoadedFile `json:"newest"`
}

// NewestLoadedFile is one loaded file: its name under the root, when it was
// loaded (UTC, RFC 3339) and by which run, which may no longer be in the run
// record; nil when the list names none.
type NewestLoadedFile struct {
	FileName string  `json:"file_name"`
	LoadedAt string  `json:"loaded_at"`
	RunID    *string `json:"run_id"`
}

// RecordedWatermark is the watermark recorded for a target.
type RecordedWatermark struct {
	// Column is the watermark column, as the source spells it.
	Column string `json:"column"`
	// Value is written as in a PlanWatermark; nil when a merge has found no
	// value to record yet.
	Value *string `json:"value"`
	// RunID is the run that wrote the record, which may no longer be in the
	// run record. WrittenAt is UTC, RFC 3339.
	RunID     string `json:"run_id"`
	WrittenAt string `json:"written_at"`
}

// FailingSince is the first failed pipeline run after a pipeline's last
// success, whatever the limit hides. An interrupted pipeline run is not a
// failed one.
type FailingSince struct {
	// LastSuccess is nil when no pipeline run that succeeded is recorded.
	LastSuccess  *PipelineRunRef `json:"last_success"`
	FirstFailure PipelineRunRef  `json:"first_failure"`
	// DeclarationChanged says whether the fingerprint of the declaration
	// differs between the two; nil when there is no last success, and where
	// NotRecorded names it.
	DeclarationChanged *bool `json:"declaration_changed"`
	// NotRecorded names the fields above that are nil because the engine that
	// made one of the two was too old to record what they need.
	NotRecorded []string `json:"not_recorded"`
}

// PipelineRunRef is one pipeline run a history points to. Its time is UTC, RFC
// 3339.
type PipelineRunRef struct {
	RunID     string `json:"run_id"`
	StartedAt string `json:"started_at"`
}

// DefinitionEntry is one entry of a target's definition history: the target
// definition as a pipeline run left it, recorded because it differed from the
// entry before.
type DefinitionEntry struct {
	// Entry numbers the target's entries from 1.
	Entry int64 `json:"entry"`
	// RunID is the run that recorded it, which may no longer be in the run
	// record. RecordedAt is UTC, RFC 3339.
	RunID      string `json:"run_id"`
	RecordedAt string `json:"recorded_at"`
	// Unreadable is why the entry cannot be read; nil when it can. Columns is
	// then empty.
	Unreadable *string `json:"unreadable"`
	// Columns are in the target's order.
	Columns []DefinitionEntryColumn `json:"columns"`
	// ClusteredIndex is the key columns in key order; nil for a heap.
	ClusteredIndex []string `json:"clustered_index"`
	// ComparedWith is the number of the entry Changes are the differences
	// from: the one before. It is nil where there is nothing to compare, and
	// the entry is then no change: the first, where the record begins, and
	// one that cannot be read or that follows one that cannot.
	ComparedWith *int64                  `json:"compared_with"`
	Changes      []DefinitionEntryChange `json:"changes"`
}

// DefinitionEntryColumn is one column of an entry. Type is as in a
// DefinitionColumn, but that a char or varchar column's always has its
// collation.
type DefinitionEntryColumn struct {
	Column   string `json:"column"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
	// SourceType is the type of the source's column, as the source writes it;
	// nil when the source declares none.
	SourceType *string `json:"source_type"`
}

// DefinitionEntryChange is one difference between an entry and the one before
// it. It is filled as a DefinitionChange is.
type DefinitionEntryChange struct {
	Change DefinitionChangeCode `json:"change"`
	Column *string              `json:"column"`
	From   *DefinitionEntrySide `json:"from"`
	To     *DefinitionEntrySide `json:"to"`
}

// DefinitionEntrySide is one side of such a difference.
type DefinitionEntrySide struct {
	Type           *string  `json:"type"`
	Nullable       *bool    `json:"nullable"`
	SourceType     *string  `json:"source_type"`
	ClusteredIndex []string `json:"clustered_index"`
}

// ListedRun is one run in the list of recent runs. Times are UTC, RFC 3339.
type ListedRun struct {
	RunID string `json:"run_id"`
	// Outcome is running while the run is alive; a run whose process has
	// gone without recording another outcome is interrupted.
	Outcome   Outcome `json:"outcome"`
	RunKey    *string `json:"run_key"`
	StartedAt string  `json:"started_at"`
	// DurationMS is nil until the run is recorded as finished.
	DurationMS *int64 `json:"duration_ms"`
}

// StatusRun is the header of the run asked for. Times are UTC, RFC 3339.
type StatusRun struct {
	RunID string `json:"run_id"`
	// Outcome is running while the run is alive; a run whose process has
	// gone without recording another outcome is interrupted.
	Outcome Outcome `json:"outcome"`
	RunKey  *string `json:"run_key"`
	// Select and Exclude are the run's selectors, as given.
	Select     []string `json:"select"`
	Exclude    []string `json:"exclude"`
	StartedAt  string   `json:"started_at"`
	FinishedAt *string  `json:"finished_at"`
	// EngineVersion is the engine that made the run.
	EngineVersion string `json:"engine_version"`
	FullRefresh   bool   `json:"full_refresh"`
	// Reread says that the run was asked for a reread, of every row or from a
	// value, which is then its pipeline run's ReadFrom. What that changed is
	// each pipeline run's ReadReason: a reread that had no effect on one is not
	// its reason.
	Reread bool `json:"reread"`
	// Sweep says that the run was asked for a sweep. What that found is each
	// pipeline run's Sweep, which is nil where the sweep had no effect. A run
	// made before a sweep could be asked for has false here, which is what
	// happened.
	Sweep bool `json:"sweep"`
	// InvokedBy is the SQL Server login and the client host name.
	InvokedBy string `json:"invoked_by"`
}

// PipelineStatus is one pipeline's latest pipeline run, or its run in the
// run asked for. Times are UTC, RFC 3339.
type PipelineStatus struct {
	Pipeline string `json:"pipeline"`
	// Target is the target as one three-part name: as the pipeline run
	// recorded it, or for a pipeline that never ran as the project declares
	// it now.
	Target string `json:"target"`
	// Outcome is nil for a pipeline that has never run, and running for a
	// pipeline run that is still going.
	Outcome    *Outcome `json:"outcome"`
	RunID      *string  `json:"run_id"`
	StartedAt  *string  `json:"started_at"`
	DurationMS *int64   `json:"duration_ms"`
	// The change summary.
	RowsExtracted  *int64 `json:"rows_extracted"`
	RowsInserted   *int64 `json:"rows_inserted"`
	RowsDeleted    *int64 `json:"rows_deleted"`
	GroupsReplaced *int64 `json:"groups_replaced"`
	// Error is the failure of a failed pipeline run; nil otherwise.
	Error *PipelineError `json:"error"`
	// LastSuccessAt is when the pipeline last succeeded in the environment;
	// nil when it never has, and always nil under RunID and in a history.
	LastSuccessAt *string `json:"last_success_at"`
	RecordedValues
}

// RecordedValues are what a pipeline run recorded besides its outcome, error
// and change summary. Its fields are fields of the document that holds it. A
// value is nil where it does not apply, as every one is for a pipeline that
// has never run, and where NotRecorded names it.
type RecordedValues struct {
	// Strategy is as the pipeline declared it for the pipeline run.
	Strategy *string `json:"strategy"`
	// GroupBy is the grouping columns, in the extract's spelling where the
	// pipeline run read its source; empty when the strategy has none.
	GroupBy []string `json:"group_by"`
	// Discarded says whether the rows the target held were discarded, by a
	// full run or a full refresh; nil unless the pipeline run succeeded.
	Discarded *bool `json:"discarded"`
	// One duration per stage; nil for a stage that did not finish.
	ExtractMS *int64 `json:"extract_ms"`
	CheckMS   *int64 `json:"check_ms"`
	LoadMS    *int64 `json:"load_ms"`
	ApplyMS   *int64 `json:"apply_ms"`
	// SkipReason is why a skipped pipeline run was skipped.
	SkipReason *string `json:"skip_reason"`
	// DefinitionChange is a short text of the definition change the pipeline
	// run made; nil when it made none.
	DefinitionChange *string `json:"definition_change"`
	// DeclarationFingerprint is the fingerprint of the declaration the
	// pipeline run was made from: 64 hexadecimal characters that differ when
	// the text of one of the pipeline's files did.
	DeclarationFingerprint *string `json:"declaration_fingerprint"`
	// Source and SourceKind are the name and the source kind (oracle,
	// sqlserver, ssas or local) of the source, and SourceObject is the source
	// object as the pipeline declared it, or "a query". It is empty for a
	// pipeline that reads data files, which has none.
	Source       *string `json:"source"`
	SourceKind   *string `json:"source_kind"`
	SourceObject *string `json:"source_object"`
	// FilePattern is the file pattern as a pipeline that reads data files
	// declared it. The counts are of the data files its source listed, those
	// that matched the pattern, those the pipeline run read and the matching
	// files it left out, and RowsDropped of the rows its declared rules
	// dropped. All are nil for any other pipeline; a count is nil too where
	// the pipeline run did not get as far.
	FilePattern  *string `json:"file_pattern"`
	FilesListed  *int64  `json:"files_listed"`
	FilesMatched *int64  `json:"files_matched"`
	FilesRead    *int64  `json:"files_read"`
	// FilesChanged and FilesGroupReadAgain are those of the files read that
	// were not new: changed ones, and loaded files read again with their
	// group, accepted ones among them. They are set where FilesRead is.
	FilesChanged        *int64 `json:"files_changed"`
	FilesGroupReadAgain *int64 `json:"files_group_read_again"`
	// FilesReread are those of the files read that were loaded files read
	// for a reread, which are not new, not known to have changed and in no
	// group; accepted files read for one are among them. Set where FilesRead
	// is.
	FilesReread  *int64 `json:"files_reread"`
	FilesLeftOut *int64 `json:"files_left_out"`
	// FilesSettling are those of the files left out that were still within
	// the settling time, or waited for one that was; the others were loaded
	// files. Set where FilesLeftOut is.
	FilesSettling *int64 `json:"files_settling"`
	RowsDropped   *int64 `json:"rows_dropped"`
	// TotalRows is how many rows the target held after the pipeline run,
	// worked out from a count that SQL Server gives as approximate; nil unless
	// the pipeline run succeeded.
	TotalRows *int64 `json:"total_rows"`
	// ReadFrom, ReadTo and ReadReason say what a merge read: the value it
	// started from, itself included, the watermark the pipeline run recorded,
	// and why it started there. Only the reason is there for every merge that
	// got as far as its read: ReadFrom is nil when every row was read, and
	// ReadTo unless the pipeline run succeeded with a watermark value. A value
	// is written as in a PlanWatermark.
	ReadFrom   *string     `json:"read_from"`
	ReadTo     *string     `json:"read_to"`
	ReadReason *ReadReason `json:"read_reason"`
	// LateRows and FurthestLate say how late the rows of a merge were, as in a
	// RunWatermark. FurthestLate is in seconds where ReadFrom is a date and
	// time, and nil for a rowversion.
	LateRows     *int64   `json:"late_rows"`
	FurthestLate *float64 `json:"furthest_late"`
	// Sweep is what the pipeline run's sweep compared and found, as in a
	// PipelineResult. It is nil where no comparison was made: the run was no
	// sweep, or the sweep had no effect on the pipeline. It is nil too unless
	// the pipeline run succeeded: one that did not has what it found in its log
	// only. NotRecorded never names it: no engine that could sweep left it
	// out.
	Sweep *RunSweep `json:"sweep"`
	// NotRecorded names the fields above that are nil because the engine that
	// made the pipeline run was too old to record them, and not because they
	// do not apply.
	NotRecorded []string `json:"not_recorded"`
}

// OutcomeRunning is the outcome status shows for a run or pipeline run that
// is still going. Only Status returns it: a run never records it as how it
// ended.
const OutcomeRunning Outcome = "running"
