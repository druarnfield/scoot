package recordproto

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/mssql"
)

// CheckResult is the result of one declared check. Measured and Bound are a
// count or a date as text, never a cell of the data.
type CheckResult struct {
	Kind, Columns, OnFailure, Outcome, Measured, Bound string
}

// Success is everything a pipeline run that succeeded records.
type Success struct {
	Project, Target, Pipeline, RunID string
	Strategy, GroupBy, Key           string // GroupBy and Key are JSON lists
	Rows, TargetRows                 int64
	Declaration                      string
	Source, SourceKind, SourceObject string
	FreshAt                          string
	Checks                           []CheckResult
	LoadState                        map[string]any // what this run vouches for
	Definition                       string         // empty when it has not changed
	DefinitionFormat                 int
}

// WriteRunRecord is the run record's part. A failed run sends the checks and
// the freshness too, but after its rollback and in a transaction of its own.
func WriteRunRecord(ctx context.Context, r mssql.Executor, s Success) error {
	_, err := r.Exec(ctx, fmt.Sprintf(`UPDATE _scoot.pipeline_runs SET outcome = N'succeeded', finished_at = SYSUTCDATETIME(), rows_extracted = %d, rows_inserted = %[1]d, target_rows = %d, declaration_hash = %s, source = %s, source_kind = %s, source_object = %s, fresh_at = %s WHERE run_id = %s AND pipeline = %s`,
		s.Rows, s.TargetRows, opt(s.Declaration), opt(s.Source), opt(s.SourceKind), opt(s.SourceObject), opt(s.FreshAt), lit(s.RunID), lit(s.Pipeline)))
	if err != nil {
		return err
	}
	return WriteChecks(ctx, r, s)
}

func WriteChecks(ctx context.Context, r mssql.Executor, s Success) error {
	if len(s.Checks) == 0 {
		return nil
	}
	var values []string
	for i, c := range s.Checks {
		values = append(values, fmt.Sprintf("(%s, %s, %d, %s, %s, %s, %s, %s, %s)", lit(s.RunID), lit(s.Pipeline), i+1, lit(c.Kind), opt(c.Columns), lit(c.OnFailure), lit(c.Outcome), opt(c.Measured), opt(c.Bound)))
	}
	_, err := r.Exec(ctx, "INSERT INTO _scoot.check_results (run_id, pipeline, ordinal, check_kind, columns, on_failure, outcome, measured, bound) VALUES "+strings.Join(values, ", "))
	return err
}

// Commit writes all three kinds of record in the control transaction, after
// the gate. It does not commit.
func Commit(ctx context.Context, r mssql.Executor, e Engine, s Success) error {
	if err := WriteRunRecord(ctx, r, s); err != nil {
		return err
	}
	_, err := r.Exec(ctx, fmt.Sprintf(`UPDATE _scoot.targets SET pipeline = %[3]s, strategy = %[4]s, group_by = %[5]s, key_columns = %[6]s, last_success_run_id = %[7]s, last_success_at = SYSUTCDATETIME() WHERE project = %[1]s AND target = %[2]s; IF @@ROWCOUNT = 0 INSERT INTO _scoot.targets (project, target, pipeline, strategy, group_by, key_columns, created_run_id, last_success_run_id, created_at, last_success_at) VALUES (%[1]s, %[2]s, %[3]s, %[4]s, %[5]s, %[6]s, %[7]s, %[7]s, SYSUTCDATETIME(), SYSUTCDATETIME())`,
		lit(s.Project), lower(s.Target), lit(s.Pipeline), lit(s.Strategy), opt(s.GroupBy), opt(s.Key), lit(s.RunID)))
	if err != nil {
		return err
	}
	if s.Definition != "" {
		_, err := r.Exec(ctx, fmt.Sprintf(`INSERT INTO _scoot.definition_history (project, target, entry, format, document, run_id, recorded_at) SELECT %[1]s, %[2]s, COALESCE(MAX(entry), 0) + 1, %[3]d, %[4]s, %[5]s, SYSUTCDATETIME() FROM _scoot.definition_history WHERE project = %[1]s AND target = %[2]s`,
			lit(s.Project), lower(s.Target), s.DefinitionFormat, lit(s.Definition), lit(s.RunID)))
		if err != nil {
			return err
		}
	}
	return ReplaceLoadState(ctx, r, e, s)
}

// ReplaceLoadState leaves the target with exactly the kinds the run vouches
// for (#248, rule 7). A kind that stays keeps its id, so the rows of a kind
// with a table of its own stay too.
func ReplaceLoadState(ctx context.Context, r mssql.Executor, e Engine, s Success) error {
	of := fmt.Sprintf("project = %s AND target = %s", lit(s.Project), lower(s.Target))
	var kinds, quoted []string
	for kind := range s.LoadState {
		kinds = append(kinds, kind)
	}
	slices.Sort(kinds)
	for _, kind := range kinds {
		quoted = append(quoted, lit(kind))
	}
	gone := of
	if quoted != nil {
		gone += " AND kind NOT IN (" + strings.Join(quoted, ", ") + ")"
	}
	if _, err := r.Exec(ctx, fmt.Sprintf(`DELETE f FROM _scoot.fingerprints f JOIN _scoot.load_state s ON s.load_state_id = f.load_state_id WHERE %s; DELETE FROM _scoot.load_state WHERE %[1]s`, gone)); err != nil {
		return err
	}
	for _, kind := range kinds {
		doc := lit(string(must(s.LoadState[kind])))
		if _, err := r.Exec(ctx, fmt.Sprintf(`UPDATE _scoot.load_state SET format = %[3]d, document = %[4]s, pipeline = %[5]s, run_id = %[6]s, written_at = SYSUTCDATETIME() WHERE %[1]s AND kind = %[2]s; IF @@ROWCOUNT = 0 INSERT INTO _scoot.load_state (project, target, kind, format, document, pipeline, run_id, written_at) VALUES (%[7]s, %[8]s, %[2]s, %[3]d, %[4]s, %[5]s, %[6]s, SYSUTCDATETIME())`,
			of, lit(kind), e.Formats[kind], doc, lit(s.Pipeline), lit(s.RunID), lit(s.Project), lower(s.Target))); err != nil {
			return err
		}
	}
	return nil
}
