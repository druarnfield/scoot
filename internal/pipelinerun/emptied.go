package pipelinerun

import (
	"context"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
)

// Data files a group replace reads that give no row (file sources spec #394,
// section 15). The groups a run replaces are those present in the extract,
// and such a file brings none: the rows its old bytes gave would stay.

// emptiedBatch is how many groups one statement deletes.
const emptiedBatch = 500

// namesEveryGroup says every grouping column of the pipeline comes from the
// file's name, so that the name of a file says which one group its rows are
// in, whatever it holds.
func namesEveryGroup(p *project.Pipeline) bool {
	return len(groupedByName(p)) == len(p.File.GroupBy)
}

// deleteEmptied deletes from the target, in the control transaction, the
// groups of the files read that gave no row, and says how many rows went. The
// groups of every other file are in the load table, which replaces them. It
// does nothing where the file's name does not give the whole of a group, and
// where the target is not changed group by group. groupBy is the grouping
// columns as the target spells them.
func (r *run) deleteEmptied(ctx context.Context, control *mssql.Tx, facts Facts, decision plan.Decision, groupBy []string, read []extract.HashedFile) (int64, error) {
	if decision.Files == nil || decision.Action != engine.ActionReplaceGroups || !namesEveryGroup(r.Pipeline) {
		return 0, nil
	}
	for _, c := range decision.Changes {
		if c.Change == engine.ChangeColumnAdded && slices.ContainsFunc(groupBy, func(name string) bool { return strings.EqualFold(name, c.Column) }) {
			return 0, nil // the target lacks the column, and so any row with a value of it
		}
	}
	named := groupedByName(r.Pipeline)
	columns := make([]definition.GroupValue, len(named))
	for i, c := range named {
		columns[i] = definition.GroupValue{Name: groupBy[i], Type: c.typ, Text: c.text}
	}
	var groups [][]string
	for _, file := range read {
		if file.Rows > 0 {
			continue
		}
		// Its name was read when it was listed, or the run would be blocked.
		if values, ok := facts.valuesOf(file.Name, named); ok {
			groups = append(groups, values)
		}
	}
	var deleted int64
	for batch := range slices.Chunk(groups, emptiedBatch) {
		n, err := control.Exec(ctx, definition.DeleteGroupsOf(r.Target, columns, facts.Input.Target.Collation, batch))
		if err != nil {
			return 0, err
		}
		deleted += n
	}
	return deleted, nil
}

// findEmpty has a plan find the changed files that hold no row now, where a
// group replace cannot take the rows of their old bytes out. Their bytes were
// read already, to see whether they changed. A file that cannot be read as
// far as its first row is passed over: a run fails on it and says why.
func (f *Facts) findEmpty(ctx context.Context, p *project.Pipeline) error {
	if p.File.Strategy != project.StrategyGroupReplace || namesEveryGroup(p) {
		return nil
	}
	for _, name := range f.Input.MayBeEmptied() {
		holds, err := f.query.HoldsRow(ctx, name)
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if err == nil && !holds {
			f.Input.Source.Files.Empty = append(f.Input.Source.Files.Empty, name)
		}
	}
	return nil
}

// warnOfEmptied warns of the files read that gave rows before and gave none
// now, where deleteEmptied cannot take those rows out.
func (r *run) warnOfEmptied(in plan.Input, decision plan.Decision, read []extract.HashedFile) {
	if decision.Action != engine.ActionReplaceGroups || namesEveryGroup(r.Pipeline) {
		return
	}
	var names []string
	for _, file := range read {
		if file.Rows == 0 && in.Source.Files.GaveRows(file.Name) {
			names = append(names, file.Name)
		}
	}
	for _, w := range in.LoadedFilesEmpty(names) {
		r.warnOf(w.Code, "%s", w.Message)
	}
}
