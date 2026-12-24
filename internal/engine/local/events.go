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

// setRedactor redacts the values of the project's password variables from
// everything the call sends or returns from here on.
func (c *call) setRedactor(p *project.Project, lookup project.Lookup) {
	var values []string
	for _, name := range p.PasswordEnvVars() {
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
	case applied.Action == engine.ActionMerge: // PROTOTYPE (#258)
		ev.Rows = pr.RowsInserted
		ev.Message = fmt.Sprintf("succeeded: merged %s into %s: replaced %s, added %s in %s",
			numtext.Count(*pr.RowsInserted, "row"), pr.Target, numtext.Count(*pr.RowsDeleted, "row"), numtext.Count(max(0, *pr.RowsInserted-*pr.RowsDeleted), "row"), duration(ms))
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
	if w := pr.Watermark; w != nil && pr.Error == nil && pr.RowsInserted != nil { // PROTOTYPE (#252)
		to := "none yet"
		if w.To != nil {
			to = *w.To
		}
		ev.Message += "; the watermark on " + w.Column + " is " + to
		if s := w.Sweep; s != nil { // PROTOTYPE (#257)
			ev.Message += fmt.Sprintf("; the sweep compared %s in %s: %d missing, %d different, read again in %s", numtext.Count(s.Compared, "row"), duration(s.TookMS), s.Missing, s.Changed, numtext.Count(int64(s.Ranges), "range"))
		}
		if w.Late > 0 {
			ev.Message += fmt.Sprintf("; %s arrived below the watermark, the furthest by %s", numtext.Count(w.Late, "row"), w.LatestBy)
		}
		if w.Always > 0 { // PROTOTYPE (#258)
			ev.Message += fmt.Sprintf("; %s with no %s, or one in the future, will be read again on every run", numtext.Count(w.Always, "row"), w.Column)
		}
	}
	return ev
}

// recap is a failed pipeline said again, just before the closing line.
func recap(runID string, pr engine.PipelineResult) engine.Event {
	return engine.Event{
		Event: engine.EventLog, Level: engine.LevelError, RunID: &runID, Pipeline: &pr.Pipeline, Error: pr.Error,
		Message: fmt.Sprintf("failed: %s: %s", pr.Error.Code, pr.Error.Message),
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
