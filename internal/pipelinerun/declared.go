package pipelinerun

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// PROTOTYPE (#262): declared checks on the staged extract.

// fewestPastRuns is how many past runs a usual row count needs.
const fewestPastRuns = 3

// declaredChecks makes every declared check, whatever the others found, on
// the extract as scoot's own check left it: converted to the target's types.
// It fills the result's Checks, logs each check that failed, and returns the
// failure when one of them stops the run.
func (r *run) declaredChecks(ctx context.Context, stage string, def definition.Definition, rows int64) *failure {
	declared := r.Pipeline.File.Checks
	if len(declared) == 0 {
		return nil
	}
	count := func(query string) (int64, error) {
		found, err := queryStaged(ctx, r.DB, query)
		if err != nil {
			return 0, err
		}
		defer found.Close()
		var n int64
		for found.Next() {
			if err := found.Scan(&n); err != nil {
				return 0, err
			}
		}
		return n, found.Err()
	}
	zero, table := int64(0), sqltext.DuckName(stage)
	var out []engine.CheckResult
	var stopping []string
	add := func(c engine.CheckResult, examples string) {
		if c.Outcome == "" {
			c.Outcome = engine.CheckPassed
			if c.Low != nil && *c.Measured < *c.Low || c.High != nil && *c.Measured > *c.High {
				c.Outcome = engine.CheckFailed
			}
		}
		out = append(out, c)
		if c.Outcome != engine.CheckFailed {
			return
		}
		level := engine.LevelWarn
		if c.OnFailure == project.OnFailureStop {
			level = engine.LevelError
			stopping = append(stopping, c.Name()+": "+c.Words())
			if examples == "" {
				return // the pipeline run's error says it all
			}
		}
		r.Emit(engine.Event{
			Event: engine.EventLog, Level: level, RunID: &r.RunID, Pipeline: &r.Pipeline.Name,
			Message: "declared check " + c.Name() + ": " + c.Words() + examples,
		})
	}
	for _, d := range declared {
		onFailure := project.OnFailureStop
		if d.OnFailure != "" {
			onFailure = d.OnFailure
		}
		switch {
		case d.MinRows > 0:
			low := int64(d.MinRows)
			add(engine.CheckResult{Check: "min_rows", Columns: []string{}, OnFailure: onFailure, Measured: &rows, Low: &low}, "")
		case d.UsualRows > 0:
			c := engine.CheckResult{Check: "usual_rows", Columns: []string{}, OnFailure: project.OnFailureWarn, Outcome: engine.CheckNotMade, Measured: &rows}
			var past []int64
			if !r.FullRefresh || r.Pipeline.File.Strategy == project.StrategyFull {
				var err error
				if past, err = r.PastRows(ctx); err != nil {
					r.warn("the row counts of past runs could not be read, and usual_rows was not compared: %v", err)
				}
			}
			slices.Sort(past)
			// The middle one: one odd run does not move it.
			if len(past) >= fewestPastRuns && past[len(past)/2] > 0 {
				usual := float64(past[len(past)/2])
				low, high := int64(usual*(1-float64(d.UsualRows)/100)), int64(usual*(1+float64(d.UsualRows)/100))
				low = max(low, 0)
				c.Low, c.High, c.Outcome = &low, &high, ""
			}
			add(c, "")
		case d.NotNull != nil:
			for _, column := range def.Spelled(d.NotNull) {
				n, err := count(fmt.Sprintf("SELECT count(*) FROM %s WHERE %s IS NULL", table, sqltext.DuckName(column)))
				if err != nil {
					return fail(engine.FailDeclaredCheck, "the declared check not_null (%s) could not be made: %v", column, err)
				}
				add(engine.CheckResult{Check: "not_null", Columns: []string{column}, OnFailure: onFailure, Measured: &n, High: &zero}, "")
			}
		case d.Unique != nil:
			columns := def.Spelled(d.Unique)
			quoted := make([]string, len(columns))
			for i, column := range columns {
				quoted[i] = sqltext.DuckName(column)
			}
			// GROUP BY takes two NULLs as one value, as a unique index of SQL
			// Server does.
			key := strings.Join(quoted, ", ")
			repeated := fmt.Sprintf("FROM %s GROUP BY %s HAVING count(*) > 1", table, key)
			n, err := count("SELECT count(*) FROM (SELECT 1 " + repeated + ")")
			if err != nil {
				return fail(engine.FailDeclaredCheck, "the declared check unique (%s) could not be made: %v", strings.Join(columns, ", "), err)
			}
			examples := ""
			if n > 0 {
				examples = r.repeatedKeys(ctx, quoted, repeated, n)
			}
			add(engine.CheckResult{Check: "unique", Columns: columns, OnFailure: onFailure, Measured: &n, High: &zero}, examples)
		}
	}
	r.result.Checks = out
	if stopping == nil {
		return nil
	}
	return fail(engine.FailDeclaredCheck, "the extract failed %s declared to stop the run, and nothing was written to %s: %s",
		numtext.Count(len(stopping), "check"), r.Target, strings.Join(stopping, "; "))
}

// repeatedKeys are a few of the keys on more than one row, for the log
// only: no record holds a value from a cell.
func (r *run) repeatedKeys(ctx context.Context, quoted []string, repeated string, n int64) string {
	parts := make([]string, len(quoted))
	for i, column := range quoted {
		parts[i] = "coalesce(left(CAST(" + column + " AS VARCHAR), 60), 'NULL')"
	}
	found, err := queryStaged(ctx, r.DB, fmt.Sprintf("SELECT concat_ws(', ', %s) || ' (' || count(*) || ' rows)' %s ORDER BY count(*) DESC, 1 LIMIT %d",
		strings.Join(parts, ", "), repeated, shownValues))
	if err != nil {
		return ""
	}
	defer found.Close()
	var shown []string
	for found.Next() {
		var v string
		if found.Scan(&v) != nil {
			return ""
		}
		shown = append(shown, v)
	}
	if n > shownValues {
		shown = append(shown, "…")
	}
	return ": " + strings.Join(shown, "; ")
}
