package engine

// RunRequest is what Run takes. Plan takes the same fields.
type RunRequest struct {
	ProjectDir string `json:"project_dir"`
	// Environment names the environment; empty means the project's default.
	Environment string `json:"environment"`
	// Select and Exclude are selectors: an exact pipeline name or tag:<tag>.
	Select      []string `json:"select"`
	Exclude     []string `json:"exclude"`
	FullRefresh bool     `json:"full_refresh"`
	// Reread and RereadFrom are as in a PlanRequest.
	Reread     bool   `json:"reread"`
	RereadFrom string `json:"reread_from"`
	// Sweep is as in a PlanRequest.
	Sweep bool `json:"sweep"`
	// RunKey is empty when none was given.
	RunKey string `json:"run_key"`
}

// RunResult is what a run did. Times are UTC, RFC 3339.
type RunResult struct {
	RunID       string  `json:"run_id"`
	Project     string  `json:"project"`
	Environment string  `json:"environment"`
	RunKey      *string `json:"run_key"`
	FullRefresh bool    `json:"full_refresh"`
	// Reread and RereadFrom are as in a PlanResult.
	Reread     bool    `json:"reread"`
	RereadFrom *string `json:"reread_from"`
	// Sweep says that a sweep was asked for. Each pipeline run's Sweep says
	// whether it compared anything.
	Sweep bool `json:"sweep"`
	// Outcome is succeeded, failed or interrupted. A run is failed when any
	// pipeline run failed.
	Outcome    Outcome   `json:"outcome"`
	StartedAt  string    `json:"started_at"`
	FinishedAt string    `json:"finished_at"`
	DurationMS int64     `json:"duration_ms"`
	Counts     RunCounts `json:"counts"`
	// Pipelines has one entry per selected pipeline, in the order they ran,
	// including those never started.
	Pipelines []PipelineResult `json:"pipelines"`
}

// RunCounts counts a run's pipelines by how they ended.
type RunCounts struct {
	Succeeded   int `json:"succeeded"`
	Failed      int `json:"failed"`
	Skipped     int `json:"skipped"`
	Interrupted int `json:"interrupted"`
	NotStarted  int `json:"not_started"`
}

// PipelineResult is one pipeline's part of a run.
type PipelineResult struct {
	Pipeline string `json:"pipeline"`
	// Target is the target as one three-part name.
	Target   string `json:"target"`
	Strategy string `json:"strategy"`
	// Key is a merge pipeline's key, in the extract's spelling where the
	// pipeline run read its source; empty under any other strategy.
	Key []string `json:"key"`
	// Outcome is succeeded, failed, skipped or interrupted; nil for a
	// pipeline that was never started.
	Outcome *Outcome       `json:"outcome"`
	Skip    *Skip          `json:"skip"`
	Error   *PipelineError `json:"error"`
	// The change summary.
	RowsExtracted  *int64 `json:"rows_extracted"`
	RowsInserted   *int64 `json:"rows_inserted"`
	RowsDeleted    *int64 `json:"rows_deleted"`
	GroupsReplaced *int64 `json:"groups_replaced"`
	// One duration per stage; nil for a stage that did not finish.
	ExtractMS *int64 `json:"extract_ms"`
	CheckMS   *int64 `json:"check_ms"`
	LoadMS    *int64 `json:"load_ms"`
	ApplyMS   *int64 `json:"apply_ms"`
	// Watermark is where the read of a merge pipeline with a watermark
	// started and what the pipeline run recorded; nil when it declares none,
	// and when the pipeline run did not get as far as deciding it.
	Watermark *RunWatermark `json:"watermark"`
	// Sweep is what the pipeline run's sweep compared and found; nil where no
	// comparison was made: no sweep was asked for, the sweep had no effect on
	// the pipeline, or the pipeline run did not get as far.
	Sweep *RunSweep `json:"sweep"`
}

// RunSweep is what the sweep of one pipeline run compared and found.
type RunSweep struct {
	// Compared is the rows of the source whose key and watermark column were
	// read: every row the source query returns, or the newest of each key
	// where the merge keeps that one.
	Compared int64 `json:"compared"`
	// Missing is the rows below the start of the ordinary read whose key the
	// target does not hold, and Different those whose key it holds with
	// another value in the watermark column, or none.
	Missing   int64 `json:"missing"`
	Different int64 `json:"different"`
	// NotAtSource is the rows of the target whose key no row of the source has,
	// as the target compares keys and whatever their watermark value: they were
	// deleted or purged at the source, or their key was changed there. They
	// stay, and nothing acts on the count.
	NotAtSource int64 `json:"not_at_source"`
	// Ranges is how many ranges of the watermark column were read again to
	// bring those rows in; 0 when none was missing or different.
	Ranges int `json:"ranges"`
	// MS is how long the sweep took, the key read and the comparison together.
	// It is part of the extract stage's time.
	MS int64 `json:"ms"`
}

// RunWatermark is the watermark of one pipeline run: where its read started,
// as a plan says it, and what it found.
type RunWatermark struct {
	PlanWatermark
	// Value is the watermark the pipeline run recorded; nil unless it
	// succeeded, and when there is none yet.
	Value *string `json:"value"`
	// The rows no watermark is ever past, which every run therefore reads
	// again: those with a NULL in the column, and those dated more than a day
	// ahead. Nil until the extract finished.
	RowsWithoutValue *int64 `json:"rows_without_value"`
	RowsAhead        *int64 `json:"rows_ahead"`
	// LateRows is how many rows arrived with a value below the recorded
	// watermark, and FurthestLate how far below it the furthest was: seconds
	// for a date and time, and the difference for a number. Rows merely read
	// again are not late. LateRows is nil when they were not counted: unless
	// the read started an overlap below the recorded watermark, or a sweep
	// compared the pipeline, and the pipeline run succeeded. FurthestLate is
	// nil too when there was none, and for a rowversion.
	LateRows     *int64   `json:"late_rows"`
	FurthestLate *float64 `json:"furthest_late"`
}

// Outcome is how a run or a pipeline run ended, from a closed set. A run is
// never skipped.
type Outcome string

const (
	OutcomeSucceeded   Outcome = "succeeded"
	OutcomeFailed      Outcome = "failed"
	OutcomeSkipped     Outcome = "skipped"
	OutcomeInterrupted Outcome = "interrupted"
)

// Skip says why a pipeline was skipped.
type Skip struct {
	Code    SkipCode `json:"code"`
	Message string   `json:"message"`
}

// SkipCode is a code from the closed set of skip codes.
type SkipCode string

const (
	SkipProtected SkipCode = "protected"
	SkipRunKey    SkipCode = "run_key"
)

// PipelineError says why a pipeline run failed.
type PipelineError struct {
	Code    PipelineErrorCode `json:"code"`
	Message string            `json:"message"`
	// SQLErrorNumber is the SQL Server error number, when there is one.
	SQLErrorNumber *int `json:"sql_error_number"`
	// Recorded is the message as scoot's records keep it, where Message
	// holds values of rows, which scoot writes to none of them; empty where
	// Message is what is kept. It is no part of the run's document.
	Recorded string `json:"-"`
	// OutOfMemory says the cause was DuckDB running out of memory with
	// nowhere to spill, or no room there.
	OutOfMemory bool `json:"-"`
}

// PipelineErrorCode is a code from the closed set of pipeline error codes:
// every block code, and the codes of a failure while running.
type PipelineErrorCode string

// The block codes: what plan can see from metadata. A blocked pipeline fails
// before touching its target.
const (
	BlockTargetNotManaged                 PipelineErrorCode = "target_not_managed"
	BlockStrategyChanged                  PipelineErrorCode = "strategy_changed"
	BlockGroupByChanged                   PipelineErrorCode = "group_by_changed"
	BlockDefinitionChangeNeedsFullRefresh PipelineErrorCode = "definition_change_needs_full_refresh"
	BlockSourceUnreachable                PipelineErrorCode = "source_unreachable"
	BlockSourceMetadataFailed             PipelineErrorCode = "source_metadata_failed"
	BlockRefusedType                      PipelineErrorCode = "refused_type"
	BlockCodePageStringInQuery            PipelineErrorCode = "code_page_string_in_query"
	BlockMultiByteCodePageOverride        PipelineErrorCode = "multi_byte_code_page_override"
	BlockOverrideColumnMissing            PipelineErrorCode = "override_column_missing"
	BlockInvalidColumnNames               PipelineErrorCode = "invalid_column_names"
	BlockColumnNameCollision              PipelineErrorCode = "column_name_collision"
	BlockRenameColumnMissing              PipelineErrorCode = "rename_column_missing"
	BlockInvalidChunkValues               PipelineErrorCode = "invalid_chunk_values"
	BlockInvalidClusteredIndex            PipelineErrorCode = "invalid_clustered_index"
	BlockInvalidGroupBy                   PipelineErrorCode = "invalid_group_by"
	BlockMissingDatabase                  PipelineErrorCode = "missing_database"
	BlockMissingSchema                    PipelineErrorCode = "missing_schema"
	// BlockInvalidKey is a merge key that names a column rows cannot be
	// matched by, and BlockKeyChanged one that differs from the key the
	// target's rows were matched by.
	BlockInvalidKey PipelineErrorCode = "invalid_key"
	BlockKeyChanged PipelineErrorCode = "key_changed"
	// BlockCollationChanged is a column whose collation in the target is not
	// the one the load table's has: a key or grouping column, so the two
	// cannot be compared, or any column of a table the run switches into.
	BlockCollationChanged PipelineErrorCode = "collation_changed"
	// BlockInvalidWatermark is a watermark column that is missing from the
	// extract or of a type that cannot carry one, or a query that the source
	// does not take as the source of a SELECT, where it cannot be limited.
	BlockInvalidWatermark PipelineErrorCode = "invalid_watermark"
	// BlockLoadStateDamaged is load state of a kind or in a format this
	// engine does not know, or a document it cannot read.
	BlockLoadStateDamaged PipelineErrorCode = "load_state_damaged"
	// BlockRereadRefused is a reread from a value that would leave rows
	// unread without saying so, or whose value the watermark column cannot
	// hold.
	BlockRereadRefused PipelineErrorCode = "reread_refused"
	// BlockNoMatchingFile is a pipeline that reads data files none of which
	// matches its file pattern.
	BlockNoMatchingFile PipelineErrorCode = "no_matching_file"
	// BlockAmbiguousFileName is a data file whose name fits the file pattern
	// in more than one way, which give a name part different texts.
	BlockAmbiguousFileName PipelineErrorCode = "ambiguous_file_name"
	// BlockInvalidNamePart is a matching file whose name holds text for a
	// name part that does not fit the type the pipeline gives the part.
	BlockInvalidNamePart PipelineErrorCode = "invalid_name_part"
	// BlockInvalidFileName is a matching file whose name the list of loaded
	// files cannot hold: it is too long, ends in a space, or is not valid
	// UTF-8.
	BlockInvalidFileName PipelineErrorCode = "invalid_file_name"
	// BlockChangedFile is a loaded file whose bytes changed, under append:
	// the rows recorded of it are in the target and cannot be taken back, and
	// an accepted one with none recorded may have none there, so that
	// forgetting it is a way out. One that a run loaded with no rows is loaded
	// as new, and blocks nothing.
	BlockChangedFile PipelineErrorCode = "changed_file"
	// BlockLoadedFilesMissing is a target with rows and no list of loaded
	// files, under append.
	BlockLoadedFilesMissing PipelineErrorCode = "loaded_files_missing"
	// BlockLoadedFileRenamed is a matching file with the content of a loaded
	// file under another name, found under append after the source's kind,
	// host or root changed.
	BlockLoadedFileRenamed PipelineErrorCode = "loaded_file_renamed"
	// BlockFilesDiffer is a Parquet file set whose files do not agree on a
	// column the pipeline loads: one lacks it, or states another type.
	BlockFilesDiffer PipelineErrorCode = "files_differ"
	// BlockSettlingTimeUnknown is a pipeline with a settling time on a source
	// whose listing does not say how old a data file is.
	BlockSettlingTimeUnknown PipelineErrorCode = "settling_time_unknown"
)

// The codes of a failure while running.
const (
	FailTargetLockHeld PipelineErrorCode = "target_lock_held"
	FailExtractFailed  PipelineErrorCode = "extract_failed"
	FailEmptyExtract   PipelineErrorCode = "empty_extract"
	FailCheckFailed    PipelineErrorCode = "check_failed"
	FailLoadFailed     PipelineErrorCode = "load_failed"
	FailLockTimeout    PipelineErrorCode = "lock_timeout"
	FailApplyFailed    PipelineErrorCode = "apply_failed"
	FailOutcomeUnknown PipelineErrorCode = "outcome_unknown"
	// FailStateSchemaNewer is a state schema a newer engine migrated while
	// the run was going. It ends the run, with the engine error of the same
	// name.
	FailStateSchemaNewer PipelineErrorCode = "state_schema_newer"
)

// Action is what a run does to a target, from a closed set.
type Action string

const (
	ActionTruncateAndSwitch Action = "truncate_and_switch"
	ActionReplaceTable      Action = "replace_table"
	ActionCreateTable       Action = "create_table"
	ActionInsert            Action = "insert"
	ActionReplaceGroups     Action = "replace_groups"
	ActionDiscardAndReload  Action = "discard_and_reload"
	ActionMerge             Action = "merge"
)

// InPlace says the action changes a target that exists and keeps it: the
// rows of the load table are inserted into the table that is there, beside
// the rows that stay. An added column and a changed clustered index are then
// applied to that table, and an empty extract leaves it exactly as it is.
// Under every other action the load table becomes all the target holds.
//
// This is the one place that says so: an action added to the closed set is
// added here too, or it is taken for a swap.
func (a Action) InPlace() bool {
	return a == ActionInsert || a == ActionReplaceGroups || a == ActionMerge
}
