package pipelinerun

// PROTOTYPE (#259): throwaway.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/state"
)

// window tests the periods of the extract and returns what the run records:
// the newest period loaded that has begun by today.
func (r *run) window(ctx context.Context, stage string, w *plan.Window) (*state.Window, *failure) {
	if w == nil {
		return nil, nil
	}
	period, name := w.Declared.Period, w.Column.Name
	keeps := &state.Window{Column: name, Period: period, Written: w.Written, Newest: w.Newest, Source: r.Source.Name, Reads: reads(r.Pipeline)}
	r.result.Window = w.Result()
	rows, err := r.DB.QueryContext(ctx, source.PeriodValuesSQL(w.Family, name, stage))
	if err != nil {
		return nil, fail(engine.FailCheckFailed, "the periods of the extract could not be read: %v", err)
	}
	defer rows.Close()
	var bad, outside []string
	first, now := "", time.Now()
	later := map[string]bool{}
	written := ""
	for rows.Next() {
		var value *string
		var n int64
		if err := rows.Scan(&value, &n); err != nil {
			return nil, fail(engine.FailCheckFailed, "the periods of the extract could not be read: %v", err)
		}
		if value == nil {
			continue // read on every run, and replaced as a group of its own
		}
		p, how, ok := source.ParsePeriod(period, w.Family, *value)
		switch {
		case !ok:
			bad = append(bad, fmt.Sprintf("'%s' (%s)", *value, numtext.Count(n, "row")))
			continue
		case written != "" && written != how:
			return nil, fail(engine.FailCheckFailed, "%s writes its %ss in two ways, '%s' among them: one filter cannot find them all", name, period, *value)
		case w.From != nil && source.PeriodLess(period, p, *w.From),
			w.AllChunks > 0 && !slices.ContainsFunc(w.Chunks, func(c plan.WindowChunk) bool { return c.Period == p }):
			outside = append(outside, *value)
		}
		written = how
		if first == "" || source.PeriodLess(period, p, first) {
			first = p
		}
		if !source.Begun(period, p, now) {
			later[p] = true
			continue
		}
		if keeps.Newest == nil || source.PeriodLess(period, *keeps.Newest, p) {
			keeps.Newest = &p
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fail(engine.FailCheckFailed, "the periods of the extract could not be read: %v", err)
	}
	switch {
	case bad != nil:
		more := ""
		if len(bad) > shownValues {
			bad, more = bad[:shownValues], " and more"
		}
		return nil, fail(engine.FailCheckFailed, "%s holds values that are not a %s: %s%s; the window cannot tell when to read them again", name, period, strings.Join(bad, ", "), more)
	case outside != nil:
		return nil, fail(engine.FailCheckFailed, "the extract holds rows of %s, a period that was not asked for: only part of it may have been read, and replacing it could lose rows", outside[0])
	}
	if keeps.Newest == nil && first != "" {
		// Every period is still to begin: count from the first of them.
		keeps.Newest = &first
	}
	if written != "" {
		keeps.Written = written
		if w.Written == "" {
			w.Written = written // read whole: known only now
		}
	}
	if keeps.Newest != nil {
		shown := source.ShowPeriod(period, *keeps.Newest)
		r.result.Window.Recorded = &shown
	}
	r.result.Window.NotBegun = len(later)
	if r.result.RowsExtracted != nil && *r.result.RowsExtracted == 0 && w.From != nil && w.Declared.Vanished == project.VanishedRemove {
		return nil, fail(engine.FailEmptyExtract, "the extract is empty, though %s was loaded before and is in the window: with vanished: remove, everything %s holds from %s on would go",
			*r.result.Window.Newest, r.Target, *r.result.Window.From)
	}
	return keeps, nil
}

// vanished deals with the groups of the periods this run read that the source
// no longer has. It runs once the groups the extract holds are deleted.
func (r *run) vanished(ctx context.Context, control *mssql.Tx, d plan.Decision, groupBy []string, change *changed) error {
	w := d.Window
	if w == nil || d.Action != engine.ActionReplaceGroups {
		return nil
	}
	at := d.Definition.Find(w.Column.Name)
	column := d.Definition.Columns[at]
	bare, _, _ := strings.Cut(column.Type, "(")
	if family, _ := source.PeriodFamily(false, source.Column{Type: bare}); family != w.Family {
		return nil // an override writes the target's periods otherwise: not built
	}
	name := sqltext.Bracket(column.Name)
	period := w.Declared.Period
	where := ""
	switch {
	case w.AllChunks > 0:
		// Only the periods asked for are known to be gone.
		var each []string
		for _, c := range w.Chunks {
			each = append(each, name+" = "+periodLiteral(w, period, c.Period))
			if w.Family == "date" {
				next, err := source.WindowStart(period, c.Period, 0)
				if err != nil {
					return err
				}
				each[len(each)-1] = fmt.Sprintf("(%s >= '%s' AND %s < '%s')", name, c.Period, name, next)
			}
		}
		where = " WHERE " + strings.Join(each, " OR ")
	case w.From != nil:
		where = source.SQLServerFrom(source.Column{Name: column.Name, Nullable: true}, period, w.Written, *w.From)
	}
	names := make([]string, len(groupBy))
	for i, g := range groupBy {
		names[i] = sqltext.Bracket(g)
	}
	counted, err := control.Query(ctx, "SELECT COUNT_BIG(*), ISNULL(SUM(n), 0) FROM (SELECT COUNT_BIG(*) AS n FROM "+r.Target.Quoted()+where+" GROUP BY "+strings.Join(names, ", ")+") AS k")
	if err != nil {
		return err
	}
	groups, rows := mssql.Int(counted[0][0]), mssql.Int(counted[0][1])
	if groups == 0 {
		return nil
	}
	what := fmt.Sprintf("%s with %s in the periods read that the source no longer has", numtext.Count(groups, "group"), numtext.Count(rows, "row"))
	if w.Declared.Vanished != project.VanishedRemove {
		r.warn("%s still holds %s; group replace leaves them", r.Target, what)
		return nil
	}
	if _, err := control.Exec(ctx, "DELETE FROM "+r.Target.Quoted()+where); err != nil {
		return err
	}
	change.deleted += rows
	r.warn("removed from %s: %s", r.Target, what)
	return nil
}

func periodLiteral(w *plan.Window, period, p string) string {
	written := w.Written
	if written == "" { // read whole: as the chunks' column writes them
		written = map[string]string{"date": source.WrittenDate, "whole": source.WrittenCompact, "text": source.WrittenDashed}[w.Family]
		if period == source.PeriodNumber {
			written = source.WrittenNumber
		}
	}
	return source.WritePeriod(period, written, p, func(d string) string { return "'" + d + "'" })
}
