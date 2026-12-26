package pipelinerun

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// stagedDB is the DuckDB a staged extract is in.
type stagedDB interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// shownValues is the most distinct offending values one violation carries.
const shownValues = 5

// Check is the check before writing: it tests a staged extract against the
// target definition, in DuckDB, and returns every violation, in the
// definition's column order. First each column holding Oracle dates is
// tested for a date the target cannot hold, which its companion column
// holds as text, and one staged as the text Oracle printed is parsed, in
// place. Then each column with a declared type is converted to it, in
// place, so what is loaded is already what the target column holds. A
// column holding an Oracle date with no Gregorian label, or a value that
// does not convert, is left as it was staged, and only its NULLs are tested
// further. key is the columns of a merge key, none of which may be NULL, and
// is empty under any other strategy. newestBy is the watermark column of a
// merge that keeps the newest row of each key, in which no NULL may be, and is
// empty otherwise. page is what the target
// database's default code page holds; it may be nil when the definition
// needs none. found is what tests made before this one, of the extract as the
// source gave it, found; each is returned with its column's others. Nothing is
// sent anywhere.
func Check(ctx context.Context, db stagedDB, stage string, def definition.Definition, key []string, newestBy string, page *definition.CodePage, found ...definition.Violation) ([]definition.Violation, error) {
	// Oracle's dates first: every later test is of the date Oracle prints.
	dates := def.OracleDates()
	tests := make([]definition.Check, len(dates))
	for i, d := range dates {
		tests[i] = d.Check
	}
	undated, err := offended(ctx, db, stage, tests)
	if err != nil {
		return nil, err
	}
	unconverted := map[string]bool{}
	for _, v := range undated {
		unconverted[v.Check.Column] = true
	}
	for _, d := range dates {
		if unconverted[d.Check.Column] || d.Using == "" {
			continue
		}
		_, err := execStaged(ctx, db, fmt.Sprintf(`ALTER TABLE %s ALTER COLUMN %s SET DATA TYPE %s USING %s`,
			sqltext.DuckName(stage), sqltext.DuckName(d.Check.Column), d.Type, d.Using))
		if err != nil {
			return nil, fmt.Errorf("reading the dates of column %s: %w", d.Check.Column, err)
		}
	}
	// Then every conversion, on the extract as staged.
	var declared []definition.Check
	for _, c := range def.Conversions() {
		if !unconverted[c.Column] {
			declared = append(declared, c)
		}
	}
	conversions, err := offended(ctx, db, stage, declared)
	if err != nil {
		return nil, err
	}
	for _, v := range conversions {
		unconverted[v.Check.Column] = true
	}
	for _, c := range def.Columns {
		if c.Declared == nil || unconverted[c.Name] {
			continue
		}
		// A narrower numeric precision or scale rounds here.
		_, err := execStaged(ctx, db, fmt.Sprintf(`ALTER TABLE %s ALTER COLUMN %s SET DATA TYPE %s`,
			sqltext.DuckName(stage), sqltext.DuckName(c.Name), c.Declared.DuckDB()))
		if err != nil {
			return nil, fmt.Errorf("converting column %s to %s: %w", c.Name, c.Type, err)
		}
	}
	// Then everything else, in one pass over the converted extract.
	nulls := append(def.KeyNulls(key), def.WatermarkNulls(newestBy)...)
	var checks []definition.Check
	for _, c := range append(def.Checks(page), nulls...) {
		switch c.Kind {
		case definition.CheckNull, definition.CheckKeyNull, definition.CheckWatermarkNull:
			checks = append(checks, c)
		default:
			if !unconverted[c.Column] {
				checks = append(checks, c)
			}
		}
	}
	rest, err := offended(ctx, db, stage, checks)
	if err != nil {
		return nil, err
	}
	var out []definition.Violation
	for _, c := range def.Columns {
		for _, made := range [][]definition.Violation{undated, conversions, rest, found} {
			for _, v := range made {
				if v.Check.Column == c.Name {
					out = append(out, v)
				}
			}
		}
	}
	return out, nil
}

// offended runs the given tests in one aggregate pass over the staged
// extract and returns those that rows offend, each with its offending
// values.
func offended(ctx context.Context, db stagedDB, stage string, checks []definition.Check) ([]definition.Violation, error) {
	if len(checks) == 0 {
		return nil, nil
	}
	counts := make([]string, len(checks))
	for i, c := range checks {
		counts[i] = "count(*) FILTER (WHERE " + c.Offends + ")"
	}
	rows, err := queryStaged(ctx, db, "SELECT "+strings.Join(counts, ", ")+" FROM "+sqltext.DuckName(stage))
	if err != nil {
		return nil, err
	}
	counted := make([]int64, len(checks))
	into := make([]any, len(checks))
	for i := range counted {
		into[i] = &counted[i]
	}
	for rows.Next() {
		if err := rows.Scan(into...); err != nil {
			rows.Close()
			return nil, err
		}
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []definition.Violation
	for i, c := range checks {
		if counted[i] == 0 {
			continue
		}
		v := definition.Violation{Check: c, Rows: counted[i]}
		if c.Shows != "" {
			if v.Values, v.More, err = offendingValues(ctx, db, stage, c); err != nil {
				return nil, err
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// offendingValues are the first distinct values that offend a test, in
// order, and whether there are more than are returned.
func offendingValues(ctx context.Context, db stagedDB, stage string, c definition.Check) ([]string, bool, error) {
	rows, err := queryStaged(ctx, db, fmt.Sprintf("SELECT DISTINCT %s AS v FROM %s WHERE %s ORDER BY v LIMIT %d",
		c.Shows, sqltext.DuckName(stage), c.Offends, shownValues+1))
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var values []string
	for rows.Next() {
		var v sql.NullString
		if err := rows.Scan(&v); err != nil {
			return nil, false, err
		}
		values = append(values, v.String)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if len(values) > shownValues {
		return values[:shownValues], true, nil
	}
	return values, false, nil
}

// execStaged and queryStaged run one DuckDB statement over the staged
// extract, traced as every statement of a pipeline run is.
func execStaged(ctx context.Context, db stagedDB, statement string) (sql.Result, error) {
	duck.Trace(ctx, statement)
	return db.ExecContext(ctx, statement)
}

func queryStaged(ctx context.Context, db stagedDB, statement string) (*sql.Rows, error) {
	duck.Trace(ctx, statement)
	return db.QueryContext(ctx, statement)
}
