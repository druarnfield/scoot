package state

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/project"
)

// Recorded is a pipeline run as the state schema holds it, read for status.
type Recorded struct {
	RunID    string
	Pipeline string
	// Target is the three-part name the pipeline run recorded.
	Target string
	// Outcome is the recorded outcome, except that a running row whose run
	// is dead reads as interrupted.
	Outcome    string
	StartedAt  time.Time
	FinishedAt *time.Time
	// The change summary.
	RowsExtracted, RowsInserted, RowsDeleted, GroupsReplaced *int64
	// Error is the failure of a failed pipeline run; nil otherwise.
	Error *engine.PipelineError
	// LastSuccessAt is when the pipeline last succeeded in the environment;
	// only Latest fills it.
	LastSuccessAt *time.Time
	engine.RecordedValues
}

// RecordedRun is a run's row, read for status.
type RecordedRun struct {
	RunID string
	// Outcome is the recorded outcome, except that a running run that is
	// dead reads as interrupted.
	Outcome    string
	RunKey     *string
	Selectors  []string
	Excludes   []string
	StartedAt  time.Time
	FinishedAt *time.Time
	// EngineVersion is the engine that made the run.
	EngineVersion string
	FullRefresh   bool
	// Reread says that the run was asked for a reread.
	Reread bool
	// Sweep says that the run was asked for a sweep.
	Sweep bool
	// InvokedBy is the SQL Server login and the client host name.
	InvokedBy string
}

// outcome is a row's outcome as status shows it: running rows of a dead run,
// aliased r, read as interrupted. Nothing is written.
func outcome(column string) string {
	return fmt.Sprintf("CASE WHEN %[1]s = %[2]s AND %[3]s THEN %[4]s ELSE %[1]s END",
		column, lit(OutcomeRunning), dead, lit(string(engine.OutcomeInterrupted)))
}

// recordedColumns are the columns read for a Recorded, pr being the pipeline
// run and r its run.
var recordedColumns = "pr.run_id, pr.pipeline, pr.target, " + outcome("pr.outcome") +
	", pr.started_at, pr.finished_at, pr.rows_extracted, pr.rows_inserted, pr.rows_deleted, pr.groups_replaced, pr.error_number, pr.error_message, pr.error_code" +
	", pr.strategy, pr.group_by, pr.discarded, pr.extract_ms, pr.check_ms, pr.load_ms, pr.apply_ms, pr.skip_reason, pr.definition_change" +
	", pr.declaration_fingerprint, pr.source, pr.source_kind, pr.source_object, pr.total_rows" +
	", pr.read_from, pr.read_to, pr.read_reason, pr.late_rows, pr.furthest_late" +
	", pr." + strings.Join(sweepColumns, ", pr.") +
	", pr.file_pattern, pr.files_listed, pr.files_matched, pr.files_read, pr.files_left_out, pr.rows_dropped" +
	", pr.files_changed, pr.files_group_read_again, pr.files_settling, pr.files_reread"

// readRecorded reads a row that starts with recordedColumns.
func readRecorded(row []any) (Recorded, error) {
	rec := Recorded{
		RunID: strings.TrimSpace(mssql.String(row[0])), Pipeline: mssql.String(row[1]), Target: mssql.String(row[2]),
		Outcome: mssql.String(row[3]), StartedAt: mssql.Time(row[4]), FinishedAt: optionalTime(row[5]),
		RowsExtracted: optionalInt(row[6]), RowsInserted: optionalInt(row[7]), RowsDeleted: optionalInt(row[8]), GroupsReplaced: optionalInt(row[9]),
	}
	if rec.Outcome == string(engine.OutcomeFailed) {
		rec.Error = &engine.PipelineError{Code: engine.PipelineErrorCode(mssql.String(row[12])), Message: mssql.String(row[11])}
		if !mssql.Null(row[10]) {
			n := int(mssql.Int(row[10]))
			rec.Error.SQLErrorNumber = &n
		}
	}
	groupBy, err := list(row[14])
	if err != nil {
		return Recorded{}, fmt.Errorf("%s.pipeline_runs holds a group_by that is not a JSON list for %s in run %s: %w", Schema, rec.Pipeline, rec.RunID, err)
	}
	rec.RecordedValues = engine.RecordedValues{
		Strategy: optionalString(row[13]), GroupBy: groupBy, Discarded: optionalBool(row[15]),
		ExtractMS: optionalInt(row[16]), CheckMS: optionalInt(row[17]), LoadMS: optionalInt(row[18]), ApplyMS: optionalInt(row[19]),
		SkipReason: optionalString(row[20]), DefinitionChange: optionalString(row[21]),
		DeclarationFingerprint: optionalString(row[22]),
		Source:                 optionalString(row[23]), SourceKind: optionalString(row[24]), SourceObject: optionalString(row[25]),
		TotalRows: optionalInt(row[26]),
		ReadFrom:  optionalString(row[27]), ReadTo: optionalString(row[28]),
		LateRows: optionalInt(row[30]), FurthestLate: optionalFloat(row[31]),
	}
	if reason := optionalString(row[29]); reason != nil {
		rec.ReadReason = (*engine.ReadReason)(reason)
	}
	rec.Sweep = readSweep(row[32:38])
	rec.FilePattern = optionalString(row[38])
	rec.FilesListed, rec.FilesMatched, rec.FilesRead = optionalInt(row[39]), optionalInt(row[40]), optionalInt(row[41])
	rec.FilesLeftOut, rec.RowsDropped = optionalInt(row[42]), optionalInt(row[43])
	rec.FilesChanged, rec.FilesGroupReadAgain = optionalInt(row[44]), optionalInt(row[45])
	rec.FilesSettling, rec.FilesReread = optionalInt(row[46]), optionalInt(row[47])
	rec.NotRecorded = notRecorded(rec)
	return rec, nil
}

// readSweep reads sweepColumns: nil where no comparison was made, which is
// where the rows compared are empty.
func readSweep(row []any) *engine.RunSweep {
	if mssql.Null(row[0]) {
		return nil
	}
	count := func(v any) int64 {
		if mssql.Null(v) {
			return 0
		}
		return mssql.Int(v)
	}
	return &engine.RunSweep{
		Compared: count(row[0]), Missing: count(row[1]), Different: count(row[2]), NotAtSource: count(row[3]),
		Ranges: int(count(row[4])), MS: count(row[5]),
	}
}

// notRecorded names the fields of a pipeline run that are empty because the
// engine that made it was too old to record them. The columns a migration
// adds are empty for every earlier row, so each value recorded since the
// first migration has an entry here. It says when the value applies, which
// is when today's engine always records it: empty is then "not recorded", and
// otherwise "does not apply".
func notRecorded(rec Recorded) []string {
	fields := []string{}
	// A merge that succeeded has decided what it reads; one that did not may
	// have ended before. One that went on from its watermark has a value at
	// each end. No engine before these columns could merge. The late rows have
	// no entry: they apply to a read from below the watermark, and the record
	// does not say whether there was an overlap. Nor has what a sweep found: no
	// engine before its columns could sweep, and every one since records it
	// whenever a comparison is made and the pipeline run succeeds, so an empty
	// one is never "not recorded".
	merged := rec.Outcome == string(engine.OutcomeSucceeded) && rec.Strategy != nil && *rec.Strategy == project.StrategyMerge
	fromRecord := rec.ReadReason != nil && *rec.ReadReason == engine.ReadFromRecord
	for _, value := range []struct {
		field   string
		empty   bool
		applies bool
	}{
		{"declaration_fingerprint", rec.DeclarationFingerprint == nil, true},
		{"source", rec.Source == nil, true},
		{"source_kind", rec.SourceKind == nil, true},
		{"source_object", rec.SourceObject == nil, true},
		// A pipeline that reads data files records an empty source object and
		// its file pattern. No engine before the pattern's column could read a
		// data file, so its counts have no entry: every engine since records
		// each as far as the pipeline run gets.
		{"file_pattern", rec.FilePattern == nil, rec.SourceKind != nil && project.IsFileSource(*rec.SourceKind)},
		// Recorded with the files read, so empty beside them is a record made
		// before the two columns. files_reread and files_settling have no
		// entry: migration 5 was still open when they were added, so no
		// engine that was released recorded files without them.
		{"files_changed", rec.FilesChanged == nil, rec.FilesRead != nil},
		{"files_group_read_again", rec.FilesGroupReadAgain == nil, rec.FilesRead != nil},
		{"total_rows", rec.TotalRows == nil, rec.Outcome == string(engine.OutcomeSucceeded)},
		{"read_from", rec.ReadFrom == nil, fromRecord},
		{"read_to", rec.ReadTo == nil, fromRecord && rec.Outcome == string(engine.OutcomeSucceeded)},
		{"read_reason", rec.ReadReason == nil, merged},
	} {
		if value.applies && value.empty {
			fields = append(fields, value.field)
		}
	}
	return fields
}

// Latest reads the latest pipeline run of each pipeline of the project in
// the environment, by pipeline name, with when each last succeeded there.
// It writes nothing, and it tests each running row's run lock: a row whose
// run is dead reads as interrupted.
//
// Which pipeline runs those are is found first, from the index by pipeline
// alone, and only then are their rows read. Going to the table for a row while
// holding the index's would deadlock with the pipeline run that is recording
// its outcome there.
func Latest(ctx context.Context, r mssql.Executor, project, environment string) (map[string]Recorded, error) {
	of := fmt.Sprintf("r.project = %s AND r.environment = %s", lit(project), lit(environment))
	rows, err := r.Query(ctx, fmt.Sprintf(`WITH ours AS (
	SELECT pr.pipeline, MAX(pr.started_at) AS started_at, MAX(CASE WHEN pr.outcome = %[2]s THEN pr.finished_at END) AS succeeded_at
	FROM _scoot.pipeline_runs AS pr JOIN _scoot.runs AS r ON r.run_id = pr.run_id
	WHERE %[1]s GROUP BY pr.pipeline
), latest AS (
	SELECT ours.pipeline, ours.succeeded_at, (
		SELECT MAX(pr.run_id) FROM _scoot.pipeline_runs AS pr JOIN _scoot.runs AS r ON r.run_id = pr.run_id
		WHERE pr.pipeline = ours.pipeline AND pr.started_at = ours.started_at AND %[1]s) AS run_id
	FROM ours
)
SELECT %[3]s, latest.succeeded_at
FROM latest JOIN _scoot.pipeline_runs AS pr ON pr.run_id = latest.run_id AND pr.pipeline = latest.pipeline JOIN _scoot.runs AS r ON r.run_id = pr.run_id`,
		of, lit(string(engine.OutcomeSucceeded)), recordedColumns))
	if err != nil {
		return nil, err
	}
	found := map[string]Recorded{}
	for _, row := range rows {
		rec, err := readRecorded(row)
		if err != nil {
			return nil, err
		}
		rec.LastSuccessAt = optionalTime(row[len(row)-1])
		found[rec.Pipeline] = rec
	}
	return found, nil
}

// ReadRun reads one run of the project in the environment and its pipeline
// runs in name order; nil when there is no such run. It writes nothing, and
// it tests the run's lock: a running run that is dead, and its running
// pipeline runs, read as interrupted.
func ReadRun(ctx context.Context, r mssql.Executor, project, environment, runID string) (*RecordedRun, []Recorded, error) {
	of := fmt.Sprintf("r.run_id = %s AND r.project = %s AND r.environment = %s", lit(runID), lit(project), lit(environment))
	rows, err := r.Query(ctx, fmt.Sprintf("SELECT r.run_id, %s, r.run_key, r.selectors, r.excludes, r.started_at, r.finished_at, r.engine_version, r.full_refresh, r.invoked_by, r.reread, r.sweep FROM _scoot.runs AS r WHERE %s",
		outcome("r.outcome"), of))
	if err != nil || len(rows) == 0 {
		return nil, nil, err
	}
	row := rows[0]
	run := &RecordedRun{
		RunID: strings.TrimSpace(mssql.String(row[0])), Outcome: mssql.String(row[1]),
		StartedAt: mssql.Time(row[5]), FinishedAt: optionalTime(row[6]),
		RunKey:        optionalString(row[2]),
		EngineVersion: mssql.String(row[7]), FullRefresh: mssql.Bool(row[8]), InvokedBy: mssql.String(row[9]),
		Reread: mssql.Bool(row[10]), Sweep: mssql.Bool(row[11]),
	}
	if run.Selectors, err = list(row[3]); err == nil {
		run.Excludes, err = list(row[4])
	}
	if err != nil {
		return nil, nil, fmt.Errorf("%s.runs holds selectors that are not a JSON list for run %s: %w", Schema, runID, err)
	}

	rows, err = r.Query(ctx, fmt.Sprintf(`SELECT %s
FROM _scoot.pipeline_runs AS pr JOIN _scoot.runs AS r ON r.run_id = pr.run_id
WHERE %s ORDER BY pr.pipeline`, recordedColumns, of))
	if err != nil {
		return nil, nil, err
	}
	var pipelines []Recorded
	for _, row := range rows {
		rec, err := readRecorded(row)
		if err != nil {
			return nil, nil, err
		}
		pipelines = append(pipelines, rec)
	}
	return run, pipelines, nil
}

func list(v any) ([]string, error) {
	out := []string{}
	if mssql.Null(v) {
		return out, nil
	}
	if err := json.Unmarshal([]byte(mssql.String(v)), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []string{}
	}
	return out, nil
}

func optionalTime(v any) *time.Time {
	if mssql.Null(v) {
		return nil
	}
	t := mssql.Time(v)
	return &t
}

func optionalString(v any) *string {
	if mssql.Null(v) {
		return nil
	}
	s := mssql.String(v)
	return &s
}

func optionalBool(v any) *bool {
	if mssql.Null(v) {
		return nil
	}
	b := mssql.Bool(v)
	return &b
}

func optionalFloat(v any) *float64 {
	if mssql.Null(v) {
		return nil
	}
	n := mssql.Float(v)
	return &n
}

func optionalInt(v any) *int64 {
	if mssql.Null(v) {
		return nil
	}
	n := mssql.Int(v)
	return &n
}
