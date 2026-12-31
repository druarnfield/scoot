package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
)

// planCommand is `scoot plan`: what a run would do to each target, worked
// out from metadata. Its result goes to stdout, as text or as one JSON
// document; when the engine could not plan, stdout stays empty.
func (a App) planCommand(ctx context.Context, args []string) (int, error) {
	projectDir, environment, rereadFrom, format := ".", "", "", formatText
	selectors, excludes := []string{}, []string{}
	var key runKey
	var fullRefresh, reread, sweep bool
	var env envFile
	var log logOptions
	err := a.parse(log.add(env.add(key.add(flags{
		"--project-dir": &projectDir, "--environment": &environment, "-e": &environment, "--format": &format,
		"--select": &selectors, "--exclude": &excludes, "--full-refresh": &fullRefresh, "--reread": &reread, "--reread-from": &rereadFrom,
		"--sweep": &sweep,
	}))), "plan", args)
	if err == nil {
		err = key.check()
	}
	if err == nil {
		err = a.applyLog(log)
	}
	if err != nil {
		return 0, err
	}
	if format != formatText && format != formatJSON {
		return 0, usageError(fmt.Sprintf("--format is %s or %s, found %q", formatText, formatJSON, format))
	}
	if err := a.useEnvFile(env, projectDir, log); err != nil {
		return 0, err
	}
	a.warnOfXMLATrace()
	opts := a.engineOptions()
	if environment == "" {
		environment, _ = opts.LookupEnv(EnvEnvironment)
	}

	result, err := a.Engine(opts).Plan(ctx, engine.PlanRequest{
		ProjectDir: projectDir, Environment: environment, Select: selectors, Exclude: excludes,
		FullRefresh: fullRefresh, Reread: reread, RereadFrom: rereadFrom, Sweep: sweep, RunKey: string(key),
	})
	if err != nil {
		return 0, err
	}

	var out string
	if format == formatJSON {
		doc, err := engine.Document(result)
		if err != nil {
			return 0, err
		}
		out = string(doc) + "\n"
	} else {
		out = planText(result)
	}
	if _, err := io.WriteString(a.Stdout, out); err != nil {
		return 0, err
	}
	if result.Summary.Blocked > 0 {
		return ExitProblem, nil
	}
	return ExitOK, nil
}

// actionText is how the plan table writes each action: the ones that
// replace or create a table in capitals.
var actionText = map[engine.Action]string{
	engine.ActionTruncateAndSwitch: "truncate and switch",
	engine.ActionReplaceTable:      "REPLACE TABLE",
	engine.ActionCreateTable:       "CREATE TABLE",
	engine.ActionInsert:            "insert",
	engine.ActionReplaceGroups:     "replace groups",
	engine.ActionDiscardAndReload:  "DISCARD AND RELOAD",
	engine.ActionMerge:             "merge",
}

// sourceTypeSSAS is the source_type of a pipeline that reads an SSAS source.
const sourceTypeSSAS = "ssas"

// fileSourceTypes are the source_type of a pipeline that reads data files,
// and fetchedSourceTypes those of them whose data files are not on scoot's
// machine: they are fetched, where a local file is read where it is.
var (
	fileSourceTypes    = []string{"local", "sftp", "ftp", "s3"}
	fetchedSourceTypes = []string{"sftp", "ftp", "s3"}
)

// readsFiles says a plan's pipeline reads data files. One whose source could
// not be listed has no files, and reads them all the same.
func readsFiles(p engine.PipelinePlan) bool {
	return p.Files != nil || slices.Contains(fileSourceTypes, p.SourceType)
}

// valuesStatementsRun says which pipelines' values statements the plan ran to
// their end, as the header's exception to "no source rows were read"; empty
// when it ran none.
func valuesStatementsRun(pipelines []engine.PipelinePlan) string {
	var names []string
	for _, p := range pipelines {
		if p.ValuesStatementRan {
			names = append(names, p.Pipeline)
		}
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return "the values statement of " + names[0] + ": it was run to its end"
	}
	last := len(names) - 1
	return "the values statements of " + strings.Join(names[:last], ", ") + " and " + names[last] + ": each was run to its end"
}

// planText is the text form of a Plan result: a header, one line per
// pipeline, the details of the marked pipelines, and a one-line summary. It
// adds no fact to the result.
func planText(result engine.PlanResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "scoot plan   project %s   environment %s   %s selected", result.Project, result.Environment,
		numtext.Count(result.Summary.Selected, "pipeline"))
	if result.FullRefresh {
		b.WriteString("   --full-refresh")
	}
	switch {
	case result.RereadFrom != nil:
		b.WriteString("   --reread-from " + oneLine(*result.RereadFrom))
	case result.Reread:
		b.WriteString("   --reread")
	}
	if result.Sweep {
		b.WriteString("   --sweep")
	}
	if result.RunKey != nil {
		fmt.Fprintf(&b, "   run key %q", *result.RunKey)
	}
	// A file pipeline's promise is its own: a plan lists its data files and
	// opens none.
	files := slices.ContainsFunc(result.Pipelines, readsFiles)
	// The rows of a values statement are source rows, and a plan that ran
	// one read them: it says of which pipelines, and that it read no other.
	read := "Metadata only: no source rows were read"
	if ran := valuesStatementsRun(result.Pipelines); ran != "" {
		read = "Metadata only, but for " + ran + ", and no other source row was read"
		if files {
			read = "Metadata only, but for " + ran + ", no other source row was read"
		}
	}
	if files {
		read += ", no row of a data file was read into a table, and nothing was written"
	}
	b.WriteString("\n" + read + ".")
	// Plan stops at an SSAS statement's schema block, and a permission
	// error can come after it.
	if slices.ContainsFunc(result.Pipelines, func(p engine.PipelinePlan) bool { return p.SourceType == sourceTypeSSAS }) {
		b.WriteString(" A clean plan does not prove the account may read the rows.")
	}
	b.WriteString("\n")
	if files {
		b.WriteString(planFilesRead(result.Pipelines))
	}
	if !result.StateSchemaExists {
		b.WriteString("The state schema _scoot does not exist: the first run creates it, and until then no target is a managed target.\n")
	}
	b.WriteString("\n")

	rows := [][]string{{" ", "PIPELINE", "STRATEGY", "TARGET", "ACTION", "DEFINITION", "NOTES"}}
	for _, p := range result.Pipelines {
		rows = append(rows, []string{planMark(p), p.Pipeline, spaced(p.Strategy), p.Target, planAction(p), planDefinition(p), planNotes(p)})
	}
	writeTable(&b, rows)

	planNoSweep(&b, result.Pipelines)

	var marked []engine.PipelinePlan
	for _, p := range result.Pipelines {
		if planMark(p) != " " {
			marked = append(marked, p)
		}
	}
	if len(marked) > 0 {
		b.WriteString("\nDetails (only pipelines marked ! or x)\n")
		for _, p := range marked {
			b.WriteString("\n")
			planDetails(&b, p)
		}
	}

	s := result.Summary
	fmt.Fprintf(&b, "\nPlan: %d would run, %d blocked, %d skipped, %s.\n", s.WouldRun, s.Blocked, s.Skipped, numtext.Count(s.Warnings, "warning"))
	return b.String()
}

// planMark is a pipeline's mark: x when it is blocked, ! when there is
// something to review, blank when it would run with nothing to review.
func planMark(p engine.PipelinePlan) string {
	switch {
	case p.Outcome == engine.PlanBlocked:
		return "x"
	case p.Outcome == engine.PlanSkipped, p.FirstRun, p.CreatesSchema, p.GrantsLost,
		len(p.DefinitionChanges) > 0, len(p.Warnings) > 0,
		p.Action != nil && (*p.Action == engine.ActionReplaceTable || *p.Action == engine.ActionDiscardAndReload):
		return "!"
	}
	return " "
}

func planAction(p engine.PipelinePlan) string {
	switch {
	case p.Outcome == engine.PlanBlocked:
		return "BLOCKED"
	case p.Outcome == engine.PlanSkipped:
		return "SKIPPED"
	case p.Action == nil:
		return "-"
	}
	if text, known := actionText[*p.Action]; known {
		return text
	}
	return spaced(string(*p.Action))
}

// planDefinition is the definition column: new, a count of changes,
// unchanged, or - when the definition could not be derived or compared, or
// was not looked at because the pipeline is skipped.
func planDefinition(p engine.PipelinePlan) string {
	switch {
	case len(p.DefinitionChanges) > 0:
		return numtext.Count(len(p.DefinitionChanges), "change")
	case p.FirstRun:
		return "new"
	case p.Outcome == engine.PlanBlocked, p.Outcome == engine.PlanSkipped:
		return "-"
	}
	return "unchanged"
}

func planNotes(p engine.PipelinePlan) string {
	var notes []string
	if p.Block != nil {
		notes = append(notes, spaced(string(p.Block.Code)))
	}
	if p.Skip != nil {
		notes = append(notes, spaced(string(p.Skip.Code)))
	}
	// What a merge would do that its action does not say. Only a merge
	// pipeline has a key.
	if len(p.Key) > 0 && p.Outcome == engine.PlanWouldRun {
		reads := planReads(p.Watermark)
		if p.Sweep != nil && p.Sweep.Compares && p.Watermark != nil {
			reads += "; sweeps: compares the key and " + p.Watermark.Column + " of every row, and reads those below that are missing or differ"
		}
		notes = append(notes, "one row for each "+strings.Join(p.Key, ", "))
		if p.Files == nil {
			// A merge over data files reads files, which their own note counts.
			notes = append(notes, reads)
		}
	}
	if p.Files != nil && p.Outcome == engine.PlanWouldRun {
		notes = append(notes, planFilesNote(*p.Files))
	}
	if p.CreatesSchema {
		notes = append(notes, "creates schema")
	}
	if p.Action != nil && *p.Action == engine.ActionDiscardAndReload && p.TargetRows != nil {
		notes = append(notes, numtext.Count(*p.TargetRows, "row")+" discarded")
	}
	if p.GrantsLost {
		notes = append(notes, "grants lost")
	}
	if len(p.Warnings) > 0 {
		notes = append(notes, numtext.Count(len(p.Warnings), "warning"))
	}
	return strings.Join(notes, "; ")
}

// planNoSweep lists the pipelines a sweep that was asked for has no effect
// on, each with why.
func planNoSweep(b *strings.Builder, pipelines []engine.PipelinePlan) {
	var rows [][]string
	for _, p := range pipelines {
		if p.Sweep != nil && !p.Sweep.Compares && p.Sweep.NoEffect != nil {
			rows = append(rows, []string{" ", p.Pipeline, oneLine(*p.Sweep.NoEffect)})
		}
	}
	if len(rows) == 0 {
		return
	}
	fmt.Fprintf(b, "\n--sweep has no effect on %s, which %s as on any run\n", numtext.Count(len(rows), "pipeline"), map[bool]string{true: "runs", false: "run"}[len(rows) == 1])
	writeTable(b, rows)
}

// planReads says what the read of a merge covers.
func planReads(w *engine.PlanWatermark) string {
	switch {
	case w == nil:
		return "reads every row"
	case w.ReadsFrom == nil:
		return "reads every row, then keeps a watermark on " + w.Column
	}
	reads := "reads " + w.Column + " from " + numtext.Watermark(*w.ReadsFrom) + " on"
	switch {
	case w.Recorded == nil:
	case w.Reason == engine.ReadReread:
		// From the value that was given: no overlap was taken off it.
		reads += " (a reread; the watermark is " + numtext.Watermark(*w.Recorded) + ")"
	case w.Overlap != nil:
		reads += " (the watermark " + numtext.Watermark(*w.Recorded) + " less " + *w.Overlap + ")"
	}
	return reads
}

// planDetails writes what there is to review of one marked pipeline.
func planDetails(b *strings.Builder, p engine.PipelinePlan) {
	head := planMark(p) + " " + p.Pipeline
	switch {
	case p.Block != nil:
		fmt.Fprintf(b, "%s   %s: %s\n", head, p.Block.Code, oneLine(p.Block.Message))
	case p.Skip != nil:
		fmt.Fprintf(b, "%s   skipped (%s): %s\n", head, p.Skip.Code, oneLine(p.Skip.Message))
	case p.FirstRun && p.CreatesSchema:
		fmt.Fprintf(b, "%s   first run: creates the schema and the table %s\n", head, p.Target)
	case p.FirstRun:
		fmt.Fprintf(b, "%s   first run: creates the table %s\n", head, p.Target)
	case p.Action != nil && *p.Action == engine.ActionReplaceTable:
		fmt.Fprintf(b, "%s   replaces the table %s: its definition changed; %s\n", head, p.Target, planLost(p))
	case p.Action != nil && *p.Action == engine.ActionDiscardAndReload && p.GrantsLost:
		fmt.Fprintf(b, "%s   discards and reloads %s, replacing the table: its definition changed; %s\n", head, p.Target, planLost(p))
	case p.Action != nil && *p.Action == engine.ActionDiscardAndReload:
		fmt.Fprintf(b, "%s   discards and reloads %s: %s\n", head, p.Target, planLost(p))
	case len(p.DefinitionChanges) > 0:
		fmt.Fprintf(b, "%s   %s in the definition of %s\n", head, numtext.Count(len(p.DefinitionChanges), "change"), p.Target)
	default:
		fmt.Fprintf(b, "%s\n", head)
	}
	if len(p.GroupBy) > 0 {
		fmt.Fprintf(b, "    grouped by %s\n", strings.Join(p.GroupBy, ", "))
	}
	if len(p.Key) > 0 {
		fmt.Fprintf(b, "    one row for each %s\n", strings.Join(p.Key, ", "))
	}
	if p.FirstRun && len(p.ClusteredIndex) > 0 {
		fmt.Fprintf(b, "    clustered index on %s\n", strings.Join(p.ClusteredIndex, ", "))
	}
	if p.Files != nil {
		planFiles(b, *p.Files)
	}
	var rows [][]string
	for _, c := range p.Definition {
		typ := c.Type
		if !c.Nullable {
			typ += " NOT NULL"
		}
		rows = append(rows, []string{"    +", c.Column, typ})
	}
	rows = append(rows, planChanges(p)...)
	// A warning about a column goes on the column's line, when it has one.
	// A later run lists only the columns it changes, so the others' warnings
	// follow the lines, as a warning about no column does.
	var unplaced []engine.Warning
	for _, w := range p.Warnings {
		placed := false
		for i, row := range rows {
			if w.Column != nil && row[1] == *w.Column {
				rows[i], placed = append(row, "warning: "+oneLine(w.Message)), true
				break
			}
		}
		if !placed {
			unplaced = append(unplaced, w)
		}
	}
	writeTable(b, rows)
	// An action that changes the target in place touches nothing of it when
	// the extract is empty, a change to its definition included.
	if p.Action != nil && p.Action.InPlace() && len(p.DefinitionChanges) > 0 {
		b.WriteString("    made by a run that extracts rows: an empty extract leaves the target as it is, and the change waits\n")
	}
	for _, w := range unplaced {
		fmt.Fprintf(b, "    warning: %s\n", oneLine(w.Message))
	}
}

// planLost says what replacing a table loses: its rows, and the grants made
// directly on it.
func planLost(p engine.PipelinePlan) string {
	var lost []string
	if p.TargetRows != nil {
		verb := " are discarded"
		if *p.TargetRows == 1 {
			verb = " is discarded"
		}
		lost = append(lost, "its "+numtext.Count(*p.TargetRows, "row")+verb)
	}
	if p.GrantsLost {
		lost = append(lost, "grants made directly on it are lost")
	}
	return strings.Join(lost, " and ")
}

// planChanges is one row per definition change: + for an added column, -
// for a removed one, ~ for a changed one with its old and new types.
func planChanges(p engine.PipelinePlan) [][]string {
	inPlace := p.Action != nil && p.Action.InPlace()
	written := func(side *engine.DefinitionSide) string {
		if side == nil || side.Type == nil {
			return "-"
		}
		if side.Nullable != nil && !*side.Nullable {
			return *side.Type + " NOT NULL"
		}
		return *side.Type
	}
	var rows [][]string
	for _, c := range p.DefinitionChanges {
		if c.Column == nil {
			if c.Change == engine.ChangeClusteredIndexChanged {
				rows = append(rows, planIndexChange(c, inPlace))
			}
			continue
		}
		switch c.Change {
		case engine.ChangeColumnAdded:
			row := []string{"    +", *c.Column, written(c.To)}
			if inPlace {
				row = append(row, "added in place: existing rows hold NULL")
			}
			rows = append(rows, row)
		case engine.ChangeColumnRemoved:
			rows = append(rows, []string{"    -", *c.Column, written(c.From)})
		default:
			rows = append(rows, []string{"    ~", *c.Column, written(c.From) + " -> " + written(c.To)})
		}
	}
	return rows
}

// planIndexChange is the row of a change to the clustered index: the key
// added, removed, or the one key replaced by the other.
func planIndexChange(c engine.DefinitionChange, inPlace bool) []string {
	key := func(side *engine.DefinitionSide) string {
		if side == nil {
			return ""
		}
		return strings.Join(side.ClusteredIndex, ", ")
	}
	var row []string
	how := "rebuilt in place"
	switch {
	case c.From == nil:
		row, how = []string{"    +", "clustered index", key(c.To)}, "built in place"
	case c.To == nil:
		row, how = []string{"    -", "clustered index", key(c.From)}, "dropped in place"
	default:
		row = []string{"    ~", "clustered index", key(c.From) + " -> " + key(c.To)}
	}
	if inPlace {
		row = append(row, how)
	}
	return row
}

// writeTable writes rows in columns padded to their widest cell, with no
// trailing spaces.
func writeTable(b *strings.Builder, rows [][]string) {
	var widths []int
	for _, row := range rows {
		for i, cell := range row {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			if n := len([]rune(cell)); n > widths[i] {
				widths[i] = n
			}
		}
	}
	for _, row := range rows {
		var line strings.Builder
		for i, cell := range row {
			if i > 0 {
				// The mark stands one space from the name; the rest two.
				sep := "  "
				if i == 1 {
					sep = " "
				}
				line.WriteString(sep)
			}
			line.WriteString(cell + strings.Repeat(" ", widths[i]-len([]rune(cell))))
		}
		b.WriteString(strings.TrimRight(line.String(), " ") + "\n")
	}
}

// spaced writes a code in words: group_replace is "group replace".
func spaced(code string) string { return strings.ReplaceAll(code, "_", " ") }
