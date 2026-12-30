package local

import (
	"fmt"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/pipelinerun"
	"github.com/druarnfield/scoot/internal/project"
)

var levelRank = map[engine.Level]int{
	engine.LevelDebug: 0, engine.LevelInfo: 1, engine.LevelWarn: 2, engine.LevelError: 3,
}

// call is one operation's events: they are filtered by the minimum level,
// redacted, and sent to the sink one at a time, whichever goroutine sends
// them.
type call struct {
	sink engine.Sink
	min  engine.Level

	mu     sync.Mutex
	redact engine.Redactor
}

func (e *Engine) newCall() *call {
	min := e.opts.MinLevel
	if _, known := levelRank[min]; !known {
		min = engine.LevelInfo
	}
	return &call{sink: e.opts.Sink, min: min}
}

// setRedactor redacts the values of the project's secrets from
// everything the call sends or returns from here on.
func (c *call) setRedactor(p *project.Project, lookup project.Lookup) {
	var values []string
	for _, name := range p.SecretEnvVars() {
		if v, ok := lookup(name); ok {
			values = append(values, v)
		}
	}
	r := engine.NewRedactor(values...)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.redact = r
}

func (c *call) redactor() engine.Redactor {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.redact
}

// enabled says an event of the level would be sent.
func (c *call) enabled(level engine.Level) bool {
	return c.sink != nil && levelRank[level] >= levelRank[c.min]
}

// emit sends an event to the sink when it is at or above the minimum level.
// A stage event that arrives without words is given them here.
func (c *call) emit(ev engine.Event) {
	if !c.enabled(ev.Level) {
		return
	}
	if ev.Message == "" && ev.Stage != nil && ev.DurationMS != nil {
		switch {
		case ev.Event == engine.EventStageFinished && ev.Rows != nil:
			ev.Message = fmt.Sprintf("%s finished: %s in %s", *ev.Stage, numtext.Count(*ev.Rows, "row"), duration(*ev.DurationMS))
		case ev.Event == engine.EventStageProgress && ev.Rows != nil:
			ev.Message = fmt.Sprintf("%s running: %s so far after %s", *ev.Stage, numtext.Count(*ev.Rows, "row"), duration(*ev.DurationMS))
		case ev.Event == engine.EventStageProgress:
			ev.Message = fmt.Sprintf("%s running after %s", *ev.Stage, duration(*ev.DurationMS))
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sink.Event(c.redact.Event(ev))
}

// recovered turns a panic in an operation into the engine error `internal`.
// The stack trace goes out as a debug-level event.
func (c *call) recovered(err *error) {
	r := recover()
	if r == nil {
		return
	}
	c.emit(engine.Event{
		Event: engine.EventLog, Level: engine.LevelDebug,
		Message: fmt.Sprintf("panic: %v\n%s", r, debug.Stack()),
	})
	*err = engine.Errorf(engine.CodeInternal, "internal error: %v", r)
}

// leftOut says how many rows a pipeline run extracted and did not insert, and
// why, or nothing where it inserted them all.
func leftOut(pr engine.PipelineResult, applied pipelinerun.Applied) string {
	if pr.RowsExtracted == nil || pr.RowsInserted == nil || *pr.RowsExtracted <= *pr.RowsInserted {
		return ""
	}
	newest := applied.Newest
	rows := numtext.Count(*pr.RowsExtracted-*pr.RowsInserted, "row")
	switch older := *pr.RowsExtracted - *pr.RowsInserted - applied.NewerInTarget; {
	case applied.NewerInTarget > 0 && older > 0:
		// A merge over data files: the older rows of a key within the
		// extract, and apart from them the rows the target has a newer one of.
		return fmt.Sprintf("; left out %s of a key that has a newer one, and %s whose key has a newer row in %s",
			numtext.Count(older, "row"), numtext.Count(applied.NewerInTarget, "row"), pr.Target)
	case applied.NewerInTarget > 0:
		return fmt.Sprintf("; left out %s whose key has a newer row in %s", rows, pr.Target)
	case pr.Sweep != nil && newest:
		// And the older versions of a key, where the newest row is kept.
		return fmt.Sprintf("; left out %s the target already holds or of a key that has a newer one", rows)
	case pr.Sweep != nil:
		// A range of a sweep brings in the rows between those it found.
		return fmt.Sprintf("; left out %s the target already holds", rows)
	}
	// Otherwise only a merge that keeps the newest row of a key inserts fewer.
	return fmt.Sprintf("; left out %s of a key that has a newer one", rows)
}

// readNothing says why a pipeline run that succeeded had an empty file set:
// every matching file is loaded already or still settling, or none matches.
func readNothing(files *pipelinerun.FilesApplied) string {
	switch {
	case files != nil && files.Settling > 0:
		return numtext.NoSettledFile(int64(files.Loaded), int64(files.Settling))
	case files == nil || files.Loaded == 0:
		return "no data file matches, which no_files allows"
	case files.Loaded == 1:
		return "no new data file: the 1 matching file is loaded already"
	}
	return "no new data file: the " + numtext.Count(files.Loaded, "matching file") + " are loaded already"
}

// filesRead says how many data files a pipeline run that succeeded read, new
// ones and changed ones apart, and how many matching files it left out as
// loaded and as still settling; nothing for a pipeline that reads none, and
// for a run that read none, whose closing line has said so.
func filesRead(applied pipelinerun.Applied) string {
	files := applied.Files
	if files == nil || applied.ReadNothing {
		return ""
	}
	settling := ""
	if files.Settling > 0 {
		settling = ", " + numtext.Grouped(files.Settling) + " left as still settling"
	}
	if files.Changed == 0 && files.Loaded == 0 && files.GroupReadAgain == 0 && files.Accepted == 0 && files.Reread == 0 {
		return "; from " + numtext.Count(files.New, "data file") + settling
	}
	said := "; " + numtext.Count(files.New, "new data file")
	if files.Changed > 0 {
		said += ", " + numtext.Grouped(files.Changed) + " changed"
	}
	if files.GroupReadAgain > 0 {
		said += ", " + numtext.Grouped(files.GroupReadAgain) + " read again with "
		if files.GroupReadAgain == 1 {
			said += "its group"
		} else {
			said += "their group"
		}
	}
	if files.Reread > 0 {
		said += ", " + numtext.Grouped(files.Reread) + " reread"
	}
	if files.Accepted > 0 {
		said += ", " + numtext.Grouped(files.Accepted) + " accepted"
	}
	return said + ", " + numtext.Grouped(files.Loaded) + " left out as loaded" + settling
}

// changedReadAgain warns in the closing line of a merge over data files that
// read a changed file again and does not keep the newest row of each key: the
// later read won (ADR 0022). The run's warning line of the code
// changed_file_read_again names the files.
func changedReadAgain(applied pipelinerun.Applied) string {
	files := applied.Files
	switch {
	case files == nil || files.Changed == 0 || applied.Newest || applied.Action != engine.ActionMerge:
		return ""
	case files.Changed == 1:
		return "; warning: a changed file was read again and the later read won, so its rows replaced those of their keys, newer ones too"
	}
	return "; warning: " + numtext.Count(files.Changed, "changed file") + " were read again and the later read won, so their rows replaced those of their keys, newer ones too"
}

// pipelineFinished is the outcome event of one pipeline run.
func pipelineFinished(runID string, pr engine.PipelineResult, applied pipelinerun.Applied, took time.Duration) engine.Event {
	ms := took.Milliseconds()
	ev := engine.Event{
		Event: engine.EventPipelineFinished, Level: engine.LevelInfo,
		RunID: &runID, Pipeline: &pr.Pipeline, Outcome: pr.Outcome, DurationMS: &ms, Error: pr.Error,
	}
	switch {
	case pr.Skip != nil:
		ev.Message = fmt.Sprintf("skipped: %s", pr.Skip.Message)
	case pr.Outcome != nil && *pr.Outcome == engine.OutcomeInterrupted:
		ev.Level = engine.LevelWarn
		ev.Message = fmt.Sprintf("interrupted after %s: %s is as it was", duration(ms), pr.Target)
	case pr.Error != nil:
		ev.Level = engine.LevelError
		ev.Message = fmt.Sprintf("failed: %s: %s", pr.Error.Code, pr.Error.Message)
	case pr.RowsInserted == nil:
		ev.Message = fmt.Sprintf("succeeded in %s", duration(ms))
	case applied.ReadNothing:
		ev.Rows = pr.RowsInserted
		ev.Message = fmt.Sprintf("succeeded: %s, and %s is as it was in %s", readNothing(applied.Files), pr.Target, duration(ms))
	case applied.Unchanged:
		ev.Rows = pr.RowsInserted
		ev.Message = fmt.Sprintf("succeeded: the extract is empty, %s is unchanged in %s", pr.Target, duration(ms))
	case applied.Action == engine.ActionInsert:
		ev.Rows = pr.RowsInserted
		ev.Message = fmt.Sprintf("succeeded: inserted %s into %s in %s", numtext.Count(*pr.RowsInserted, "row"), pr.Target, duration(ms))
		if applied.DefinitionChange != "" {
			ev.Message += "; " + applied.DefinitionChange
		}
	case pr.RowsDeleted != nil && applied.Action == engine.ActionDiscardAndReload:
		ev.Rows = pr.RowsInserted
		ev.Message = fmt.Sprintf("succeeded: full refresh: discarded the %s of %s and loaded %s in %s", numtext.Count(*pr.RowsDeleted, "row"), pr.Target, numtext.Count(*pr.RowsInserted, "row"), duration(ms))
		if applied.DefinitionChange != "" {
			ev.Message += "; the table was replaced, its definition changed"
		}
	case pr.RowsDeleted != nil && applied.Action == engine.ActionTruncateAndSwitch:
		ev.Rows = pr.RowsInserted
		ev.Message = fmt.Sprintf("succeeded: replaced the %s of %s with %s in %s", numtext.Count(*pr.RowsDeleted, "row"), pr.Target, numtext.Count(*pr.RowsInserted, "row"), duration(ms))
	case pr.RowsDeleted != nil && applied.Action == engine.ActionReplaceTable:
		ev.Rows = pr.RowsInserted
		ev.Message = fmt.Sprintf("succeeded: replaced the table %s, which held %s, with %s in %s; its definition changed", pr.Target, numtext.Count(*pr.RowsDeleted, "row"), numtext.Count(*pr.RowsInserted, "row"), duration(ms))
	case applied.Action == engine.ActionReplaceGroups:
		ev.Rows = pr.RowsInserted
		ev.Message = fmt.Sprintf("succeeded: replaced %s in %s: deleted %s, inserted %s in %s",
			numtext.Count(*pr.GroupsReplaced, "group"), pr.Target, numtext.Count(*pr.RowsDeleted, "row"), numtext.Count(*pr.RowsInserted, "row"), duration(ms))
		if applied.DefinitionChange != "" {
			ev.Message += "; " + applied.DefinitionChange
		}
	case applied.Action == engine.ActionMerge:
		// A target row that someone else gave a key already there is deleted
		// with it, so more rows may go than come.
		ev.Rows = pr.RowsInserted
		ev.Message = fmt.Sprintf("succeeded: merged %s into %s: replaced %s, added %s in %s",
			numtext.Count(*pr.RowsInserted, "row"), pr.Target, numtext.Count(*pr.RowsDeleted, "row"),
			numtext.Grouped(max(*pr.RowsInserted-*pr.RowsDeleted, 0)), duration(ms))
		if applied.DefinitionChange != "" {
			ev.Message += "; " + applied.DefinitionChange
		}
	case *pr.RowsInserted == 0:
		ev.Rows = pr.RowsInserted
		ev.Message = fmt.Sprintf("succeeded: created %s empty in %s", pr.Target, duration(ms))
	default:
		ev.Rows = pr.RowsInserted
		ev.Message = fmt.Sprintf("succeeded: created %s with %s in %s", pr.Target, numtext.Count(*pr.RowsInserted, "row"), duration(ms))
	}
	ev.Message += leftOut(pr, applied)
	ev.Message += filesRead(applied)
	ev.Message += changedReadAgain(applied)
	if pr.Sweep != nil && pr.Outcome != nil && *pr.Outcome == engine.OutcomeSucceeded {
		ev.Message += "; " + sweepText(*pr.Sweep)
	}
	if pr.Watermark != nil && pr.Outcome != nil && *pr.Outcome == engine.OutcomeSucceeded {
		ev.Message += "; " + watermarkText(*pr.Watermark)
	}
	return ev
}

// sweepText is what a pipeline run that succeeded says of its sweep: the rows
// it compared, how long the key read and the comparison took, and what it
// found.
func sweepText(s engine.RunSweep) string {
	text := fmt.Sprintf("the sweep compared %s in %s: ", numtext.Count(s.Compared, "row"), duration(s.MS))
	if s.Missing == 0 && s.Different == 0 {
		return text + "nothing is missing or different"
	}
	return text + fmt.Sprintf("%s missing, %s different, read again in %s", numtext.Grouped(s.Missing), numtext.Grouped(s.Different), numtext.Count(s.Ranges, "range"))
}

// watermarkText is what a pipeline run that succeeded says of its watermark:
// what it recorded, how late its rows were, and the rows every run will read
// again.
func watermarkText(w engine.RunWatermark) string {
	text := "no row has given a watermark on " + w.Column + " yet"
	if w.Value != nil {
		text = "the watermark on " + w.Column + " is " + numtext.Watermark(*w.Value)
	}
	if n := w.LateRows; n != nil && *n > 0 {
		text += fmt.Sprintf("; %s arrived below the watermark", numtext.Count(*n, "row"))
		// A rowversion has no furthest.
		if by := w.FurthestLate; by != nil && w.Recorded != nil {
			text += ", the furthest by " + numtext.Behind(*by, *w.Recorded)
		}
	}
	var again []string
	var rows int64
	if n := w.RowsWithoutValue; n != nil && *n > 0 {
		rows += *n
		again = append(again, numtext.Grouped(*n)+" with no value there")
	}
	if n := w.RowsAhead; n != nil && *n > 0 {
		rows += *n
		again = append(again, numtext.Grouped(*n)+" dated more than a day ahead")
	}
	if rows > 0 {
		text += fmt.Sprintf("; %s will be read again on every run: %s", numtext.Count(rows, "row"), strings.Join(again, ", "))
	}
	return text
}

// recap is a failed pipeline said again, just before the closing line. Its
// words are not those of the outcome line: where the two sit together they
// would read as one line printed twice.
func recap(runID string, pr engine.PipelineResult) engine.Event {
	return engine.Event{
		Event: engine.EventLog, Level: engine.LevelError, RunID: &runID, Pipeline: &pr.Pipeline, Error: pr.Error,
		Message: fmt.Sprintf("failed in this run: %s: %s", pr.Error.Code, pr.Error.Message),
	}
}

// closingLine is the last thing a run says: the run id, the outcome word,
// the duration and the counts, leaving out a zero count other than
// succeeded.
func closingLine(r engine.RunResult) string {
	counts := []string{fmt.Sprintf("%d succeeded", r.Counts.Succeeded)}
	for _, c := range []struct {
		n    int
		word string
	}{
		{r.Counts.Failed, "failed"}, {r.Counts.Skipped, "skipped"},
		{r.Counts.Interrupted, "interrupted"}, {r.Counts.NotStarted, "not started"},
	} {
		if c.n > 0 {
			counts = append(counts, fmt.Sprintf("%d %s", c.n, c.word))
		}
	}
	return fmt.Sprintf("run %s %s in %s: %s", r.RunID, r.Outcome, duration(r.DurationMS), strings.Join(counts, ", "))
}

// duration is a duration in words: 12 ms, 1.2 s, 3 m 05 s.
func duration(ms int64) string {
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
