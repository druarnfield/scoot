package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
)

// statusCommand is `scoot status`: each selected pipeline's latest outcome,
// error and last success, one run's pipelines, the recent runs or one
// pipeline's history, read from the state schema. Its result goes to stdout,
// as text or as one JSON document; it exits 0 whatever outcomes it shows, and
// 2 with stdout empty when they could not be read.
func (a App) statusCommand(ctx context.Context, args []string) (int, error) {
	projectDir, environment, format, runID := ".", "", formatText, "\x00"
	selectors, excludes := []string{}, []string{}
	var env envFile
	var log logOptions
	var list statusList
	err := a.parse(log.add(env.add(list.add(flags{
		"--project-dir": &projectDir, "--environment": &environment, "-e": &environment, "--format": &format,
		"--select": &selectors, "--exclude": &excludes, "--run": &runID,
	}))), "status", args)
	if err == nil {
		err = a.applyLog(log)
	}
	if err != nil {
		return 0, err
	}
	if format != formatText && format != formatJSON {
		return 0, usageError(fmt.Sprintf("--format is %s or %s, found %q", formatText, formatJSON, format))
	}
	switch runID {
	case "\x00":
		runID = ""
	case "":
		return 0, usageError("--run takes a run id, found an empty one")
	}
	limit, err := list.check(runID, selectors, excludes)
	if err != nil {
		return 0, err
	}
	if err := a.useEnvFile(env, projectDir, log); err != nil {
		return 0, err
	}
	opts := a.engineOptions()
	if environment == "" {
		environment, _ = opts.LookupEnv(EnvEnvironment)
	}

	result, err := a.Engine(opts).Status(ctx, engine.StatusRequest{
		ProjectDir: projectDir, Environment: environment, Select: selectors, Exclude: excludes, RunID: runID,
		Runs: list.runs, History: list.history, Limit: limit,
	})
	if err != nil {
		return 0, err
	}

	var out string
	switch {
	case format == formatJSON:
		doc, err := engine.Document(result)
		if err != nil {
			return 0, err
		}
		out = string(doc) + "\n"
	case list.runs:
		out = statusRunsText(result)
	case result.History != nil:
		out = statusHistoryText(result)
	default:
		out = statusText(result)
	}
	if _, err := io.WriteString(a.Stdout, out); err != nil {
		return 0, err
	}
	return ExitOK, nil
}

// statusText is the text form of a Status result: a header, then one row per
// pipeline with its error on an indented line beneath a failed or
// interrupted one, and for one run the other values each pipeline run
// recorded beneath that. Times are UTC. It adds no fact to the result.
func statusText(result engine.StatusResult) string {
	var b strings.Builder
	b.WriteString(statusHeader(result, numtext.Count(len(result.Pipelines), "pipeline")))
	if run := result.Run; run != nil {
		fmt.Fprintf(&b, "Run %s   %s   started %s", run.RunID, run.Outcome, clock(&run.StartedAt))
		if run.FinishedAt != nil {
			fmt.Fprintf(&b, "   finished %s", clock(run.FinishedAt))
		}
		b.WriteString("\n")
		if run.RunKey != nil {
			fmt.Fprintf(&b, "Run key %q   ", *run.RunKey)
		} else {
			b.WriteString("No run key   ")
		}
		selected := "every pipeline"
		if len(run.Select) > 0 {
			selected = strings.Join(run.Select, " ")
		}
		fmt.Fprintf(&b, "selected %s", selected)
		if len(run.Exclude) > 0 {
			fmt.Fprintf(&b, "   excluded %s", strings.Join(run.Exclude, " "))
		}
		b.WriteString("\n")
		// A run is never two of them.
		refresh := "no full refresh"
		switch {
		case run.FullRefresh:
			refresh = "full refresh"
		case run.Reread:
			refresh = "reread"
		case run.Sweep:
			refresh = "sweep"
		}
		fmt.Fprintf(&b, "Engine version %s   %s   invoked by %s\n", run.EngineVersion, refresh, run.InvokedBy)
	}
	b.WriteString("\n")

	header := []string{"PIPELINE", "OUTCOME", "STARTED (UTC)", "DURATION", "ROWS IN"}
	if result.Run == nil {
		header = append(header, "LAST SUCCESS (UTC)")
	}
	rows := [][]string{header}
	for _, p := range result.Pipelines {
		took, in := tookAndRowsIn(p)
		row := []string{p.Pipeline, statusOutcome(p), clock(p.StartedAt), took, in}
		if result.Run == nil {
			row = append(row, clock(p.LastSuccessAt))
		}
		rows = append(rows, row)
	}
	lines := columns(rows)
	b.WriteString(lines[0])
	for i, p := range result.Pipelines {
		b.WriteString(lines[i+1])
		beneath := beneathPipelineRun(p)
		if result.Run == nil {
			beneath = statusError(p)
		}
		for _, line := range beneath {
			b.WriteString("    " + line + "\n")
		}
	}
	return b.String()
}

// statusHeader is the first line of every status, with what its view counts,
// and a line beneath when there is no state schema.
func statusHeader(result engine.StatusResult, count string) string {
	header := fmt.Sprintf("scoot status   project %s   environment %s   %s\n", result.Project, result.Environment, count)
	if !result.StateSchemaExists {
		header += "The state schema _scoot does not exist: no pipeline has run in this environment, and the first run creates it.\n"
	}
	return header
}

// tookAndRowsIn are a pipeline run's duration and rows in as a table shows
// them; - for what there is none of.
func tookAndRowsIn(p engine.PipelineStatus) (took, in string) {
	took, in = "-", "-"
	if p.DurationMS != nil {
		took = elapsed(*p.DurationMS)
	}
	if p.RowsInserted != nil {
		in = numtext.Grouped(*p.RowsInserted)
	}
	return took, in
}

func statusOutcome(p engine.PipelineStatus) string {
	if p.Outcome == nil {
		return "never run"
	}
	return string(*p.Outcome)
}

// beneathPipelineRun are the lines beneath a pipeline run where all it
// recorded is shown: its error, then its other values.
func beneathPipelineRun(p engine.PipelineStatus) []string {
	return append(statusError(p), recordedLines(p.RecordedValues)...)
}

// statusError is the line beneath a failed or interrupted pipeline run; none
// beneath any other.
func statusError(p engine.PipelineStatus) []string {
	switch {
	case p.Error != nil:
		return []string{fmt.Sprintf("%s: %s", p.Error.Code, oneLine(p.Error.Message))}
	case p.Outcome != nil && *p.Outcome == engine.OutcomeInterrupted:
		return []string{"interrupted: its run ended before it recorded another outcome"}
	}
	return nil
}

// sourceLine is what a pipeline run recorded of its source: its name, its
// source kind and what the pipeline reads of it. It is empty when the
// pipeline run recorded none.
func sourceLine(v engine.RecordedValues) string {
	if v.Source == nil || v.SourceKind == nil {
		return ""
	}
	switch {
	case v.FilePattern != nil:
		// A pipeline that reads data files has no source object.
		return fmt.Sprintf("%s (%s), files %s", *v.Source, *v.SourceKind, *v.FilePattern)
	case slices.Contains(v.NotRecorded, "file_pattern"):
		return fmt.Sprintf("%s (%s), files not recorded", *v.Source, *v.SourceKind)
	case v.SourceObject != nil:
		return fmt.Sprintf("%s (%s), %s", *v.Source, *v.SourceKind, *v.SourceObject)
	}
	return ""
}

// filesLine is what a pipeline run recorded of its data files, as far as it
// got: those that matched its file pattern, those it read and those it left
// out, and the rows its rules dropped when there were some. It is empty for
// a pipeline that reads none.
func filesLine(v engine.RecordedValues) string {
	if v.FilesMatched == nil {
		return ""
	}
	parts := []string{numtext.Grouped(*v.FilesMatched) + " matched"}
	if v.FilesRead != nil {
		parts = append(parts, numtext.Grouped(*v.FilesRead)+" read"+filesReadApart(v))
	}
	if v.FilesLeftOut != nil {
		left := numtext.Grouped(*v.FilesLeftOut) + " left out"
		if v.FilesSettling != nil && *v.FilesSettling > 0 {
			// The others were loaded files.
			left += " (" + numtext.Grouped(*v.FilesSettling) + " still settling)"
		}
		parts = append(parts, left)
	}
	line := strings.Join(parts, ", ")
	if v.RowsDropped != nil && *v.RowsDropped > 0 {
		line += "; " + numtext.Count(*v.RowsDropped, "row") + " dropped"
	}
	return line
}

// filesReadApart counts the files a pipeline run read by why, in brackets:
// new ones, changed ones, and those read again with their group when there
// are some. It is empty when none was read, and for a record made before the
// last two were counted.
func filesReadApart(v engine.RecordedValues) string {
	if *v.FilesRead == 0 || v.FilesChanged == nil || v.FilesGroupReadAgain == nil {
		return ""
	}
	changed, again := *v.FilesChanged, *v.FilesGroupReadAgain
	var reread int64
	if v.FilesReread != nil {
		reread = *v.FilesReread
	}
	said := " (" + numtext.Grouped(*v.FilesRead-changed-again-reread) + " new, " + numtext.Grouped(changed) + " changed"
	if again > 0 {
		group := "their group"
		if again == 1 {
			group = "its group"
		}
		said += ", " + numtext.Grouped(again) + " read again with " + group
	}
	if reread > 0 {
		said += ", " + numtext.Grouped(reread) + " read for the reread"
	}
	return said + ")"
}

// recordedLines are the other values a pipeline run recorded, one line for
// each that applies to it: "name: value". One that applies and that its
// engine was too old to record is "name: not recorded".
func recordedLines(v engine.RecordedValues) []string {
	var lines []string
	add := func(name, value string) { lines = append(lines, name+": "+oneLine(value)) }
	// notRecorded adds the line of a value the pipeline run's engine was too
	// old to record. field is its field in the JSON document.
	notRecorded := func(name, field string) {
		if slices.Contains(v.NotRecorded, field) {
			add(name, "not recorded")
		}
	}
	if v.SkipReason != nil {
		add("skip reason", *v.SkipReason)
	}
	if line := sourceLine(v); line != "" {
		add("source", line)
	} else {
		notRecorded("source", "source")
	}
	if line := filesLine(v); line != "" {
		add("files", line)
	}
	if v.Strategy != nil {
		strategy := *v.Strategy
		if len(v.GroupBy) > 0 {
			strategy += " by " + strings.Join(v.GroupBy, ", ")
		}
		add("strategy", strategy)
	}
	var stages []string
	for _, stage := range []struct {
		name engine.Stage
		ms   *int64
	}{
		{engine.StageExtract, v.ExtractMS}, {engine.StageCheck, v.CheckMS}, {engine.StageLoad, v.LoadMS}, {engine.StageApply, v.ApplyMS},
	} {
		if stage.ms != nil {
			stages = append(stages, string(stage.name)+" "+elapsed(*stage.ms))
		}
	}
	if len(stages) > 0 {
		add("stages", strings.Join(stages, ", "))
	}
	if v.Discarded != nil {
		discarded := "no"
		if *v.Discarded {
			discarded = "yes"
		}
		add("rows discarded", discarded)
	}
	// The read of a merge. With no value to start from, every row was read.
	switch {
	case v.ReadFrom != nil:
		add("read from", *v.ReadFrom)
	case slices.Contains(v.NotRecorded, "read_from"):
		add("read from", "not recorded")
	case v.ReadReason != nil:
		add("read from", "every row")
	}
	if v.ReadReason != nil {
		add("reason for the read", string(*v.ReadReason))
	} else {
		notRecorded("reason for the read", "read_reason")
	}
	if v.ReadTo != nil {
		add("watermark recorded", *v.ReadTo)
	} else {
		notRecorded("watermark recorded", "read_to")
	}
	if v.LateRows != nil {
		late := numtext.Grouped(*v.LateRows)
		if v.FurthestLate != nil && v.ReadFrom != nil {
			late += ", the furthest by " + numtext.Behind(*v.FurthestLate, *v.ReadFrom)
		}
		add("late rows", late)
	}
	if v.Sweep != nil {
		add("sweep", sweepText(*v.Sweep))
		add("rows the source no longer has", numtext.Grouped(v.Sweep.NotAtSource))
	}
	if v.TotalRows != nil {
		add("total rows", numtext.Grouped(*v.TotalRows))
	} else {
		notRecorded("total rows", "total_rows")
	}
	if v.DefinitionChange != nil {
		add("definition change", *v.DefinitionChange)
	}
	if v.DeclarationFingerprint != nil {
		add("fingerprint of the declaration", *v.DeclarationFingerprint)
	} else {
		notRecorded("fingerprint of the declaration", "declaration_fingerprint")
	}
	return lines
}

// sweepText is what a sweep compared and found, as the closing line of its
// pipeline run's log said it.
func sweepText(s engine.RunSweep) string {
	text := fmt.Sprintf("compared %s in %s: ", numtext.Count(s.Compared, "row"), elapsed(s.MS))
	if s.Missing == 0 && s.Different == 0 {
		return text + "nothing is missing or different"
	}
	return text + fmt.Sprintf("%s missing, %s different, read again in %s", numtext.Grouped(s.Missing), numtext.Grouped(s.Different), numtext.Count(s.Ranges, "range"))
}

// clock is an RFC 3339 time as the status table shows it, to the second;
// - when there is none.
func clock(at *string) string {
	if at == nil {
		return "-"
	}
	t, err := time.Parse(time.RFC3339, *at)
	if err != nil {
		return *at
	}
	return t.UTC().Format("2006-01-02 15:04:05")
}

// elapsed is a duration in words: 12 ms, 1.2 s, 3 m 05 s, 1 h 02 m 05 s.
func elapsed(ms int64) string {
	switch {
	case ms < 1000:
		return fmt.Sprintf("%d ms", ms)
	case ms < 60_000:
		return fmt.Sprintf("%.1f s", float64(ms)/1000)
	}
	s := ms / 1000
	if s < 3600 {
		return fmt.Sprintf("%d m %02d s", s/60, s%60)
	}
	return fmt.Sprintf("%d h %02d m %02d s", s/3600, s%3600/60, s%60)
}

// columns is rows in columns padded to their widest cell, two spaces apart,
// one line each, with no trailing spaces.
func columns(rows [][]string) []string {
	var widths []int
	for _, row := range rows {
		for i, cell := range row {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], len([]rune(cell)))
		}
	}
	var lines []string
	for _, row := range rows {
		var line strings.Builder
		for i, cell := range row {
			if i > 0 {
				line.WriteString("  ")
			}
			line.WriteString(cell + strings.Repeat(" ", widths[i]-len([]rune(cell))))
		}
		lines = append(lines, strings.TrimRight(line.String(), " ")+"\n")
	}
	return lines
}
