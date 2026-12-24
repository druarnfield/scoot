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
	Failure *HistoryFailure `json:"failure"`
	// PipelineRuns are its pipeline runs, newest first, up to the request's
	// Limit; empty when it has never run. LastSuccessAt is nil in each.
	PipelineRuns []PipelineStatus `json:"pipeline_runs"`
}

// HistoryFailure is the first failed pipeline run after a pipeline's last
// success, whatever the limit hides. An interrupted pipeline run is not a
// failed one.
type HistoryFailure struct {
	// LastSuccess is nil when no pipeline run that succeeded is recorded.
	LastSuccess  *HistoryPoint `json:"last_success"`
	FirstFailure HistoryPoint  `json:"first_failure"`
	// DeclarationChanged says whether the fingerprint of the declaration
	// differs between the two; nil when there is no last success, and where
	// NotRecorded names it.
	DeclarationChanged *bool `json:"declaration_changed"`
	// NotRecorded names the fields above that are nil because the engine that
	// made one of the two was too old to record what they need.
	NotRecorded []string `json:"not_recorded"`
}

// HistoryPoint is one pipeline run a history points to. Its time is UTC, RFC
// 3339.
type HistoryPoint struct {
	RunID     string `json:"run_id"`
	StartedAt string `json:"started_at"`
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
	// sqlserver or ssas) of the source, and SourceObject is the source object
	// as the pipeline declared it, or "a query".
	Source       *string `json:"source"`
	SourceKind   *string `json:"source_kind"`
	SourceObject *string `json:"source_object"`
	// TotalRows is how many rows the target held after the pipeline run,
	// worked out from a count that SQL Server gives as approximate; nil unless
	// the pipeline run succeeded.
	TotalRows *int64 `json:"total_rows"`
	// NotRecorded names the fields above that are nil because the engine that
	// made the pipeline run was too old to record them, and not because they
	// do not apply.
	NotRecorded []string `json:"not_recorded"`
}

// OutcomeRunning is the outcome status shows for a run or pipeline run that
// is still going. Only Status returns it: a run never records it as how it
// ended.
const OutcomeRunning Outcome = "running"
