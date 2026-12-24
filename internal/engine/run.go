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
	Sweep       bool     `json:"sweep"` // PROTOTYPE (#257)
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
	// Watermark is the watermark the pipeline run kept. PROTOTYPE (#252).
	Watermark *Watermark `json:"watermark,omitempty"`
}

// Watermark is where an extract began and where the next one does.
// PROTOTYPE (#252).
type Watermark struct {
	Column string `json:"column"`
	// After is the watermark the extract is read past; nil when it is read
	// whole. To is the one the run recorded, nil in a plan.
	After *string `json:"after"`
	To    *string `json:"to,omitempty"`
	// From is where the extract starts, itself included: the watermark less
	// the overlap. Only merge has it. Overlap is as declared. Always is how
	// many rows of the extract no watermark ever passes. PROTOTYPE (#258).
	From    *string `json:"from,omitempty"`
	Overlap string  `json:"overlap,omitempty"`
	Always  int64   `json:"always,omitempty"`
	// Late is how many rows arrived below the watermark since the last run,
	// and LatestBy how far below it the furthest was. Sweep is what a sweep
	// found, and in a plan says there will be one. PROTOTYPE (#257).
	Late     int64  `json:"late,omitempty"`
	LatestBy string `json:"latest_by,omitempty"`
	Sweep    *Sweep `json:"sweep,omitempty"`
}

// Sweep is what a sweep found. PROTOTYPE (#257).
type Sweep struct {
	Compared int64 `json:"compared"`
	Missing  int64 `json:"missing"`
	Changed  int64 `json:"changed"`
	// Gone is the target's rows whose key the source no longer has.
	Gone   int64 `json:"gone"`
	Ranges int   `json:"ranges"`
	TookMS int64 `json:"took_ms"`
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
	// PROTOTYPE (#252).
	BlockInvalidWatermark  PipelineErrorCode = "invalid_watermark"
	BlockWatermarkMissing  PipelineErrorCode = "watermark_missing"
	BlockWatermarkChanged  PipelineErrorCode = "watermark_changed"
	BlockWatermarkUnusable PipelineErrorCode = "watermark_unusable"
	// PROTOTYPE (#258).
	BlockInvalidKey PipelineErrorCode = "invalid_key"
	// BlockSweep: PROTOTYPE (#257).
	BlockSweep      PipelineErrorCode = "sweep_not_possible"
	BlockKeyChanged PipelineErrorCode = "key_changed"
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
)

// Action is what a run does to a target, from a closed set.
type Action string

const (
	ActionTruncateAndSwitch Action = "truncate_and_switch"
	ActionReplaceTable      Action = "replace_table"
	ActionCreateTable       Action = "create_table"
	ActionInsert            Action = "insert"
	ActionReplaceGroups     Action = "replace_groups"
	// ActionMerge: PROTOTYPE (#258).
	ActionMerge            Action = "merge"
	ActionDiscardAndReload Action = "discard_and_reload"
)
