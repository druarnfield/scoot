package state

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// OutcomeRunning is the outcome of a run or a pipeline run that has not
// recorded another. Only the state schema holds it.
const OutcomeRunning = "running"

// RunLock names a run's lock: held for as long as the run's process lives.
func RunLock(runID string) string { return "scoot:run:" + runID }

// TargetLock names a target's lock, from the target's three-part name
// lower-cased, hashed to fit a lock name.
func TargetLock(targetKey string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(targetKey)))
	return "scoot:target:" + hex.EncodeToString(sum[:])
}

// invokedBy is who is connected, as the records hold it: the SQL Server login
// and the client's host name.
const invokedBy = "SUSER_SNAME() + N'@' + HOST_NAME()"

// Run is a run as it is recorded when it starts.
type Run struct {
	ID            string
	Project       string
	Environment   string
	EngineVersion string
	Selectors     []string
	Excludes      []string
	FullRefresh   bool
	Reread        bool
	// Sweep says a sweep was asked for.
	Sweep bool
	// RunKey is empty when none was given.
	RunKey string
}

// StartRun inserts the run's row, running, and returns when SQL Server says
// it started. A row the run already has is left as it is: a retry after a
// lost reply finds the first try's row and reads its time.
func StartRun(ctx context.Context, r mssql.Executor, run Run) (time.Time, error) {
	_, err := r.Exec(ctx, fmt.Sprintf(`INSERT INTO _scoot.runs
	(run_id, project, environment, engine_version, selectors, excludes, full_refresh, reread, sweep, run_key, invoked_by, started_at, outcome)
SELECT %[1]s, %s, %s, %s, %s, %s, %s, %s, %s, %s, `+invokedBy+`, SYSUTCDATETIME(), %s
WHERE NOT EXISTS (SELECT 1 FROM _scoot.runs WITH (UPDLOCK, HOLDLOCK) WHERE run_id = %[1]s)`,
		lit(run.ID), lit(run.Project), lit(run.Environment), lit(run.EngineVersion),
		lit(jsonList(run.Selectors)), lit(jsonList(run.Excludes)), bit(run.FullRefresh), bit(run.Reread), bit(run.Sweep), nullable(run.RunKey), lit(OutcomeRunning)))
	if err != nil {
		return time.Time{}, err
	}
	return runTime(ctx, r, "started_at", run.ID)
}

// FinishRun closes the run's row with its outcome and returns when SQL
// Server says it finished.
func FinishRun(ctx context.Context, r mssql.Executor, runID string, outcome engine.Outcome) (time.Time, error) {
	_, err := r.Exec(ctx, fmt.Sprintf("UPDATE _scoot.runs SET outcome = %s, finished_at = SYSUTCDATETIME() WHERE run_id = %s",
		lit(string(outcome)), lit(runID)))
	if err != nil {
		return time.Time{}, err
	}
	return runTime(ctx, r, "finished_at", runID)
}

func runTime(ctx context.Context, r mssql.Executor, column, runID string) (time.Time, error) {
	rows, err := r.Query(ctx, fmt.Sprintf("SELECT %s FROM _scoot.runs WHERE run_id = %s", column, lit(runID)))
	if err != nil {
		return time.Time{}, err
	}
	if len(rows) != 1 {
		return time.Time{}, &mssql.Error{Text: "the run's row is not in " + Schema + ".runs"}
	}
	return mssql.Time(rows[0][0]), nil
}

// PipelineRun is a pipeline run as it is recorded when it starts.
type PipelineRun struct {
	RunID    string
	Pipeline string
	// Target is the target as one three-part name.
	Target   string
	Strategy string
	// GroupBy is the grouping columns, in the extract's spelling; nil when
	// the strategy has none.
	GroupBy []string
	Declaration
}

// Declaration is what a pipeline run records of the pipeline it was made
// from. All of it is known before the source is reached, so every pipeline
// run records it, whatever becomes of it.
type Declaration struct {
	// Fingerprint is the fingerprint of the declaration.
	Fingerprint string
	// Source and SourceKind are the source's name and source kind.
	Source, SourceKind string
	// SourceObject is the source object as declared, or SourceObjectQuery.
	// It is empty for a pipeline that reads data files, which has none.
	SourceObject string
	// FilePattern is the file pattern as a pipeline that reads data files
	// declares it; empty for any other pipeline.
	FilePattern string
}

// SourceObjectQuery is recorded in the place of a source object for a
// pipeline that reads a query: scoot does not parse one to find its tables.
const SourceObjectQuery = "a query"

// declarationColumns are the columns of a Declaration, and values what goes
// in them.
const declarationColumns = "declaration_fingerprint, source, source_kind, source_object, file_pattern"

func (d Declaration) values() string {
	object := nullable(d.SourceObject)
	if d.FilePattern != "" {
		// Empty, and not missing: status tells a pipeline with no source
		// object from one whose engine was too old to record it.
		object = lit("")
	}
	return fmt.Sprintf("%s, %s, %s, %s, %s", nullable(d.Fingerprint), nullable(d.Source), nullable(d.SourceKind), object, nullable(d.FilePattern))
}

// FileCounts are what the listing of a pipeline that reads data files found:
// the names its source listed, those that match the file pattern, and the
// matching files the pipeline run leaves out of its file set.
type FileCounts struct {
	Listed, Matched, LeftOut int64
}

// FilesListed records what a pipeline run's listing found. Like Read it is a
// statement of its own, sent once the file set is decided and before a file
// is read, so that a pipeline run keeps the counts however it ends.
func FilesListed(ctx context.Context, r mssql.Executor, runID, pipeline string, c FileCounts) error {
	_, err := r.Exec(ctx, fmt.Sprintf(`UPDATE _scoot.pipeline_runs SET files_listed = %d, files_matched = %d, files_left_out = %d
WHERE run_id = %s AND pipeline = %s AND outcome = %s`,
		c.Listed, c.Matched, c.LeftOut, lit(runID), lit(pipeline), lit(OutcomeRunning)))
	return err
}

// FilesRead is what a pipeline run that read data files and succeeded
// records of them: how many it read, how many of those were changed files
// and loaded files read again with their group, and the rows its declared
// rules dropped.
type FilesRead struct {
	Read, Changed, GroupReadAgain, RowsDropped int64
	// Reread says loaded files were read for a reread, which are none of the
	// three: not new, not known to have changed, and in no group. Changed and
	// GroupReadAgain are then recorded empty, so that no file is called what
	// it is not.
	Reread bool
}

func (f *FilesRead) sets() string {
	if f == nil {
		return "files_read = NULL, files_changed = NULL, files_group_read_again = NULL, rows_dropped = NULL"
	}
	if f.Reread {
		return fmt.Sprintf("files_read = %d, files_changed = NULL, files_group_read_again = NULL, rows_dropped = %d", f.Read, f.RowsDropped)
	}
	return fmt.Sprintf("files_read = %d, files_changed = %d, files_group_read_again = %d, rows_dropped = %d",
		f.Read, f.Changed, f.GroupReadAgain, f.RowsDropped)
}

// StartPipelineRun inserts the pipeline run's row, running. A row the
// pipeline run already has is left as it is, as StartRun leaves the run's.
func StartPipelineRun(ctx context.Context, r mssql.Executor, p PipelineRun) error {
	_, err := r.Exec(ctx, fmt.Sprintf(`INSERT INTO _scoot.pipeline_runs (run_id, pipeline, target, strategy, group_by, started_at, outcome, `+declarationColumns+`)
SELECT %s, %s, %s, %s, %s, SYSUTCDATETIME(), %s, %s
WHERE NOT EXISTS (%s)`,
		lit(p.RunID), lit(p.Pipeline), lit(p.Target), lit(p.Strategy), columnList(p.GroupBy), lit(OutcomeRunning),
		p.values(), pipelineRunRow(p)))
	return err
}

// pipelineRunRow selects a pipeline run's row, holding its key until the
// statement's transaction ends so that two inserts of it cannot both find it
// missing.
func pipelineRunRow(p PipelineRun) string {
	return fmt.Sprintf("SELECT 1 FROM _scoot.pipeline_runs WITH (UPDLOCK, HOLDLOCK) WHERE run_id = %s AND pipeline = %s",
		lit(p.RunID), lit(p.Pipeline))
}

// SkipPipelineRun inserts the row of a pipeline the run skipped: it started
// and finished at once, and the reason says why.
func SkipPipelineRun(ctx context.Context, r mssql.Executor, p PipelineRun, reason string) error {
	_, err := r.Exec(ctx, fmt.Sprintf(`INSERT INTO _scoot.pipeline_runs (run_id, pipeline, target, strategy, group_by, started_at, finished_at, outcome, skip_reason, `+declarationColumns+`)
SELECT %s, %s, %s, %s, %s, now.at, now.at, %s, %s, %s FROM (SELECT SYSUTCDATETIME() AS at) AS now
WHERE NOT EXISTS (%s)`,
		lit(p.RunID), lit(p.Pipeline), lit(p.Target), lit(p.Strategy), columnList(p.GroupBy),
		lit(string(engine.OutcomeSkipped)), lit(reason), p.values(), pipelineRunRow(p)))
	return err
}

// Skip marks a pipeline run that had started as skipped, with the reason:
// one the run decided to skip only once it had looked at the target. A row
// that has recorded an outcome is left as it is.
func Skip(ctx context.Context, r mssql.Executor, runID, pipeline, reason string) error {
	_, err := r.Exec(ctx, fmt.Sprintf(`UPDATE _scoot.pipeline_runs SET outcome = %s, finished_at = SYSUTCDATETIME(), skip_reason = %s
WHERE run_id = %s AND pipeline = %s AND outcome = %s`,
		lit(string(engine.OutcomeSkipped)), lit(reason), lit(runID), lit(pipeline), lit(OutcomeRunning)))
	return err
}

// Earlier is a pipeline run that succeeded in an earlier run.
type Earlier struct {
	RunID string
	// At is when the pipeline run finished.
	At time.Time
}

// SucceededUnder reads which pipelines have already succeeded in a run of
// the project and environment under the run key, by pipeline name: for each
// the earliest such pipeline run. The key is compared exactly, whatever the
// database's collation: case, accents and trailing spaces all count. It is
// also compared by the collation, which is what lets SQL Server look it up in
// the index. It writes nothing.
func SucceededUnder(ctx context.Context, r mssql.Executor, project, environment, runKey string) (map[string]Earlier, error) {
	rows, err := r.Query(ctx, fmt.Sprintf(`SELECT pr.pipeline, pr.run_id, pr.finished_at
FROM _scoot.pipeline_runs AS pr JOIN _scoot.runs AS r ON r.run_id = pr.run_id
WHERE r.project = %[1]s AND r.environment = %[2]s AND pr.outcome = %[4]s
	AND %[3]s
ORDER BY pr.finished_at DESC, pr.run_id DESC`,
		lit(project), lit(environment), exactly("r.run_key", runKey), lit(string(engine.OutcomeSucceeded))))
	if err != nil {
		return nil, err
	}
	// Latest first, so the earliest is the one left standing.
	found := map[string]Earlier{}
	for _, row := range rows {
		found[mssql.String(row[0])] = Earlier{RunID: mssql.String(row[1]), At: mssql.Time(row[2])}
	}
	return found, nil
}

// Read records where the read of a merge's pipeline run starts, nil when
// every row is read, and why. It is a statement of its own, sent once that is
// decided and before a row is read, so that a pipeline run keeps both however
// it ends.
func Read(ctx context.Context, r mssql.Executor, runID, pipeline string, from *string, reason engine.ReadReason) error {
	_, err := r.Exec(ctx, fmt.Sprintf(`UPDATE _scoot.pipeline_runs SET read_from = %s, read_reason = %s
WHERE run_id = %s AND pipeline = %s AND outcome = %s`,
		optional(from), lit(string(reason)), lit(runID), lit(pipeline), lit(OutcomeRunning)))
	return err
}

// Stages are the durations of a pipeline run's stages, in milliseconds; nil
// for a stage that did not finish.
type Stages struct {
	ExtractMS, CheckMS, LoadMS, ApplyMS *int64
}

func (s Stages) sets() string {
	return fmt.Sprintf("extract_ms = %s, check_ms = %s, load_ms = %s, apply_ms = %s",
		number(s.ExtractMS), number(s.CheckMS), number(s.LoadMS), number(s.ApplyMS))
}

// Success is what a pipeline run that succeeded records.
type Success struct {
	// Discarded says the target's rows were discarded.
	Discarded bool
	Stages    Stages
	// The change summary.
	RowsExtracted, RowsInserted, RowsDeleted int64
	GroupsReplaced                           *int64
	// TotalRows is how many rows the target holds after the change; nil when
	// it could not be worked out.
	TotalRows *int64
	// ReadTo is the watermark the pipeline run records; nil when it records
	// none, or one with no value.
	ReadTo *string
	// LateRows is how many rows arrived below the recorded watermark, nil when
	// they were not counted, and FurthestLate how far below it the furthest
	// was, nil when there was none.
	LateRows     *int64
	FurthestLate *float64
	// Sweep is what the pipeline run's sweep compared and found; nil when no
	// comparison was made.
	Sweep *engine.RunSweep
	// GroupBy is the grouping columns in the extract's spelling, which was
	// not known when the row was inserted; nil when the strategy has none.
	GroupBy []string
	// DefinitionChange is a short text of what was applied; empty when
	// nothing changed.
	DefinitionChange string
	// Files is what a pipeline that reads data files read; nil for any other
	// pipeline.
	Files *FilesRead
}

// Succeed writes a pipeline run's final update. It is run inside the control
// transaction, so it commits with the change to the target or not at all.
func Succeed(ctx context.Context, r mssql.Executor, runID, pipeline string, s Success) error {
	_, err := r.Exec(ctx, fmt.Sprintf(`UPDATE _scoot.pipeline_runs SET outcome = %s, finished_at = SYSUTCDATETIME(), discarded = %s, %s,
	rows_extracted = %d, rows_inserted = %d, rows_deleted = %d, groups_replaced = %s, total_rows = %s, group_by = %s, definition_change = %s, read_to = %s,
	late_rows = %s, furthest_late = %s, %s, %s
WHERE run_id = %s AND pipeline = %s`,
		lit(string(engine.OutcomeSucceeded)), bit(s.Discarded), s.Stages.sets(),
		s.RowsExtracted, s.RowsInserted, s.RowsDeleted, number(s.GroupsReplaced), number(s.TotalRows), columnList(s.GroupBy), nullable(s.DefinitionChange), optional(s.ReadTo),
		number(s.LateRows), float(s.FurthestLate), sweepSets(s.Sweep), s.Files.sets(),
		lit(runID), lit(pipeline)))
	return err
}

// sweepColumns are the columns of what a sweep compared and found.
var sweepColumns = []string{"sweep_compared", "sweep_missing", "sweep_different", "sweep_not_at_source", "sweep_ranges", "sweep_ms"}

// sweepSets sets them: all of them, or none where no comparison was made.
func sweepSets(s *engine.RunSweep) string {
	values := make([]string, len(sweepColumns))
	for i := range values {
		values[i] = "NULL"
	}
	if s != nil {
		for i, n := range []int64{s.Compared, s.Missing, s.Different, s.NotAtSource, int64(s.Ranges), s.MS} {
			values[i] = fmt.Sprint(n)
		}
	}
	sets := make([]string, len(sweepColumns))
	for i, column := range sweepColumns {
		sets[i] = column + " = " + values[i]
	}
	return strings.Join(sets, ", ")
}

// Fail marks a pipeline run failed with its error: the error's code, the
// SQL Server number when there is one, and the first error's text, or what
// the error gives to be recorded in its place: no value from a data file is
// written to scoot's records. It is a
// statement of its own, sent after the control transaction rolled back, and
// it leaves a row that has recorded an outcome as it is.
func Fail(ctx context.Context, r mssql.Executor, runID, pipeline string, stages Stages, failure engine.PipelineError) error {
	number := "NULL"
	if failure.SQLErrorNumber != nil {
		number = fmt.Sprint(*failure.SQLErrorNumber)
	}
	if failure.Recorded != "" {
		failure.Message = failure.Recorded
	}
	_, err := r.Exec(ctx, fmt.Sprintf(`UPDATE _scoot.pipeline_runs SET outcome = %s, finished_at = SYSUTCDATETIME(), %s,
	error_code = %s, error_number = %s, error_message = %s
WHERE run_id = %s AND pipeline = %s AND outcome = %s`,
		lit(string(engine.OutcomeFailed)), stages.sets(), lit(string(failure.Code)), number, lit(failure.Message), lit(runID), lit(pipeline), lit(OutcomeRunning)))
	return err
}

// Target is a managed target's row: what makes the target managed.
type Target struct {
	Project string
	// Target is the three-part name, lower-cased.
	Target string
	// Pipeline is the pipeline that owns it now.
	Pipeline string
	// Strategy and GroupBy are those of its last successful pipeline run.
	Strategy string
	GroupBy  []string
	// Key is the merge key of that pipeline run, in the extract's spelling;
	// nil unless it was a merge.
	Key []string
}

// RecordTarget writes a managed target's row after a successful pipeline
// run: it inserts the row on a first run and updates it on a later one. It
// is run inside the control transaction.
func RecordTarget(ctx context.Context, r mssql.Executor, t Target, runID string) error {
	_, err := r.Exec(ctx, fmt.Sprintf(`UPDATE _scoot.targets SET pipeline = %[3]s, strategy = %[4]s, group_by = %[5]s, merge_key = %[7]s,
	last_success_run_id = %[6]s, last_success_at = SYSUTCDATETIME()
WHERE project = %[1]s AND target = %[2]s;
IF @@ROWCOUNT = 0
	INSERT INTO _scoot.targets (project, target, pipeline, strategy, group_by, merge_key, created_run_id, last_success_run_id, created_at, last_success_at)
	VALUES (%[1]s, %[2]s, %[3]s, %[4]s, %[5]s, %[7]s, %[6]s, %[6]s, SYSUTCDATETIME(), SYSUTCDATETIME())`,
		lit(t.Project), lit(strings.ToLower(t.Target)), lit(t.Pipeline), lit(t.Strategy), columnList(t.GroupBy), lit(runID), columnList(t.Key)))
	return err
}

// ReadTarget reads a managed target's row, or nil when the target is not a
// managed target.
func ReadTarget(ctx context.Context, r mssql.Executor, project, target string) (*Target, error) {
	return readTarget(ctx, r, project, target, "")
}

// readTarget is ReadTarget with a table hint.
func readTarget(ctx context.Context, r mssql.Executor, project, target, hint string) (*Target, error) {
	rows, err := r.Query(ctx, fmt.Sprintf("SELECT pipeline, strategy, group_by, merge_key FROM _scoot.targets%s WHERE project = %s AND target = %s",
		hint,
		lit(project), lit(strings.ToLower(target))))
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	t := &Target{Project: project, Target: strings.ToLower(target), Pipeline: mssql.String(rows[0][0]), Strategy: mssql.String(rows[0][1])}
	if !mssql.Null(rows[0][2]) {
		if err := json.Unmarshal([]byte(mssql.String(rows[0][2])), &t.GroupBy); err != nil {
			return nil, fmt.Errorf("%s.targets holds a group_by that is not a JSON list for %s: %w", Schema, target, err)
		}
	}
	if !mssql.Null(rows[0][3]) {
		if err := json.Unmarshal([]byte(mssql.String(rows[0][3])), &t.Key); err != nil {
			return nil, fmt.Errorf("%s.targets holds a merge_key that is not a JSON list for %s: %w", Schema, target, err)
		}
	}
	return t, nil
}

// Targets reads every managed target of a project, in name order. It reads
// only what names them: who owns each and what it is.
func Targets(ctx context.Context, r mssql.Executor, project string) ([]Target, error) {
	rows, err := r.Query(ctx, fmt.Sprintf("SELECT target, pipeline, strategy FROM _scoot.targets WHERE project = %s ORDER BY target", lit(project)))
	if err != nil {
		return nil, err
	}
	var out []Target
	for _, row := range rows {
		out = append(out, Target{Project: project, Target: mssql.String(row[0]), Pipeline: mssql.String(row[1]), Strategy: mssql.String(row[2])})
	}
	return out, nil
}

func lit(s string) string { return sqltext.NString(s) }

func nullable(s string) string {
	if s == "" {
		return "NULL"
	}
	return lit(s)
}

// optional writes a string that may be missing.
func optional(s *string) string {
	if s == nil {
		return "NULL"
	}
	return lit(*s)
}

func bit(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func number(n *int64) string {
	if n == nil {
		return "NULL"
	}
	return fmt.Sprint(*n)
}

// float writes a float so that SQL Server reads the same one: with an
// exponent, without which it would be an exact number first.
func float(v *float64) string {
	if v == nil {
		return "NULL"
	}
	return strconv.FormatFloat(*v, 'e', -1, 64)
}

// jsonList writes a list as a JSON array; an empty one is [].
func jsonList(list []string) string {
	if list == nil {
		list = []string{}
	}
	text, _ := json.Marshal(list)
	return string(text)
}

func columnList(columns []string) string {
	if columns == nil {
		return "NULL"
	}
	return lit(jsonList(columns))
}

// RecordedOutcome reads a pipeline run's outcome as it is committed. It is
// how a commit that returned an error is resolved: the read waits, for at
// most wait, behind a transaction that still holds the row, so it sees the
// row as that transaction left it. It reads under a lock whatever the
// database's snapshot setting, so it never sees the row as it was before a
// commit still in doubt.
func RecordedOutcome(ctx context.Context, r mssql.Executor, runID, pipeline string, wait time.Duration) (string, error) {
	rows, err := r.Query(ctx, limited(wait, fmt.Sprintf(
		"SELECT outcome FROM _scoot.pipeline_runs WITH (READCOMMITTEDLOCK) WHERE run_id = %s AND pipeline = %s",
		lit(runID), lit(pipeline))))
	if err != nil {
		return "", err
	}
	if len(rows) != 1 || len(rows[0]) != 1 {
		return "", fmt.Errorf("%s.pipeline_runs holds %d rows for the pipeline run of %s in run %s", Schema, len(rows), pipeline, runID)
	}
	return mssql.String(rows[0][0]), nil
}

// Interrupt marks a pipeline run interrupted, if it is still running: the
// run was cancelled before the pipeline run recorded another outcome. It is
// a statement of its own, sent after the control transaction rolled back.
func Interrupt(ctx context.Context, r mssql.Executor, runID, pipeline string, stages Stages) error {
	_, err := r.Exec(ctx, fmt.Sprintf(`UPDATE _scoot.pipeline_runs SET outcome = %s, finished_at = SYSUTCDATETIME(), %s
WHERE run_id = %s AND pipeline = %s AND outcome = %s`,
		lit(string(engine.OutcomeInterrupted)), stages.sets(), lit(runID), lit(pipeline), lit(OutcomeRunning)))
	return err
}
