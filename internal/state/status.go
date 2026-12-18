package state

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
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
	", pr.started_at, pr.finished_at, pr.rows_extracted, pr.rows_inserted, pr.rows_deleted, pr.groups_replaced, pr.error_number, pr.error_message"

func readRecorded(row []any) Recorded {
	rec := Recorded{
		RunID: strings.TrimSpace(mssql.String(row[0])), Pipeline: mssql.String(row[1]), Target: mssql.String(row[2]),
		Outcome: mssql.String(row[3]), StartedAt: mssql.Time(row[4]), FinishedAt: optionalTime(row[5]),
		RowsExtracted: optionalInt(row[6]), RowsInserted: optionalInt(row[7]), RowsDeleted: optionalInt(row[8]), GroupsReplaced: optionalInt(row[9]),
	}
	if rec.Outcome == string(engine.OutcomeFailed) {
		code, message := splitError(mssql.String(row[11]))
		rec.Error = &engine.PipelineError{Code: code, Message: message}
		if !mssql.Null(row[10]) {
			n := int(mssql.Int(row[10]))
			rec.Error.SQLErrorNumber = &n
		}
	}
	return rec
}

// Latest reads the latest pipeline run of each pipeline of the project in
// the environment, by pipeline name, with when each last succeeded there.
// It writes nothing, and it tests each running row's run lock: a row whose
// run is dead reads as interrupted.
func Latest(ctx context.Context, r mssql.Runner, project, environment string) (map[string]Recorded, error) {
	rows, err := r.Query(ctx, fmt.Sprintf(`WITH ours AS (
	SELECT pr.*, ROW_NUMBER() OVER (PARTITION BY pr.pipeline ORDER BY pr.started_at DESC, pr.run_id DESC) AS latest
	FROM _scoot.pipeline_runs AS pr JOIN _scoot.runs AS r ON r.run_id = pr.run_id
	WHERE r.project = %[1]s AND r.environment = %[2]s
), succeeded AS (
	SELECT pipeline, MAX(finished_at) AS at FROM ours WHERE outcome = %[3]s GROUP BY pipeline
)
SELECT %[4]s, s.at
FROM ours AS pr JOIN _scoot.runs AS r ON r.run_id = pr.run_id LEFT JOIN succeeded AS s ON s.pipeline = pr.pipeline
WHERE pr.latest = 1`, lit(project), lit(environment), lit(string(engine.OutcomeSucceeded)), recordedColumns))
	if err != nil {
		return nil, err
	}
	found := map[string]Recorded{}
	for _, row := range rows {
		rec := readRecorded(row)
		rec.LastSuccessAt = optionalTime(row[12])
		found[rec.Pipeline] = rec
	}
	return found, nil
}

// ReadRun reads one run of the project in the environment and its pipeline
// runs in name order; nil when there is no such run. It writes nothing, and
// it tests the run's lock: a running run that is dead, and its running
// pipeline runs, read as interrupted.
func ReadRun(ctx context.Context, r mssql.Runner, project, environment, runID string) (*RecordedRun, []Recorded, error) {
	of := fmt.Sprintf("r.run_id = %s AND r.project = %s AND r.environment = %s", lit(runID), lit(project), lit(environment))
	rows, err := r.Query(ctx, fmt.Sprintf("SELECT r.run_id, %s, r.run_key, r.selectors, r.excludes, r.started_at, r.finished_at FROM _scoot.runs AS r WHERE %s",
		outcome("r.outcome"), of))
	if err != nil || len(rows) == 0 {
		return nil, nil, err
	}
	row := rows[0]
	run := &RecordedRun{
		RunID: strings.TrimSpace(mssql.String(row[0])), Outcome: mssql.String(row[1]),
		StartedAt: mssql.Time(row[5]), FinishedAt: optionalTime(row[6]),
	}
	if !mssql.Null(row[2]) {
		key := mssql.String(row[2])
		run.RunKey = &key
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
		pipelines = append(pipelines, readRecorded(row))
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

func optionalInt(v any) *int64 {
	if mssql.Null(v) {
		return nil
	}
	n := mssql.Int(v)
	return &n
}

// errorText is how a pipeline run's error is recorded in error_message: its
// code, then its message, so status can give both back.
func errorText(code engine.PipelineErrorCode, message string) string {
	return string(code) + ": " + message
}

var recordedCode = regexp.MustCompile(`^([a-z][a-z_]*): `)

// splitError reads a recorded error_message back into its code and message.
// A message recorded without a code is an apply_failed: "any other failure".
func splitError(text string) (engine.PipelineErrorCode, string) {
	if m := recordedCode.FindStringSubmatch(text); m != nil {
		return engine.PipelineErrorCode(m[1]), text[len(m[0]):]
	}
	return engine.FailApplyFailed, text
}
