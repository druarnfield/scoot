package local

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
)

var levelRank = map[engine.Level]int{
	engine.LevelDebug: 0, engine.LevelInfo: 1, engine.LevelWarn: 2, engine.LevelError: 3,
}

// emit sends an event to the sink when it is at or above the minimum level.
// A stage event that arrives without words is given them here. Run calls it
// from one goroutine, in order.
func (e *Engine) emit(ev engine.Event) {
	if e.opts.Sink == nil {
		return
	}
	min := e.opts.MinLevel
	if min == "" {
		min = engine.LevelInfo
	}
	if levelRank[ev.Level] < levelRank[min] {
		return
	}
	if ev.Message == "" && ev.Event == engine.EventStageFinished && ev.Stage != nil && ev.Rows != nil && ev.DurationMS != nil {
		ev.Message = fmt.Sprintf("%s finished: %s in %s", *ev.Stage, rows(*ev.Rows), duration(*ev.DurationMS))
	}
	e.opts.Sink.Event(ev)
}

// pipelineFinished is the outcome event of one pipeline run.
func pipelineFinished(runID string, pr engine.PipelineResult, action engine.Action, took time.Duration) engine.Event {
	ms := took.Milliseconds()
	ev := engine.Event{
		Event: engine.EventPipelineFinished, Level: engine.LevelInfo,
		RunID: &runID, Pipeline: &pr.Pipeline, Outcome: pr.Outcome, DurationMS: &ms, Error: pr.Error,
	}
	switch {
	case pr.Error != nil:
		ev.Level = engine.LevelError
		ev.Message = fmt.Sprintf("failed: %s: %s", pr.Error.Code, pr.Error.Message)
	case pr.RowsInserted != nil && pr.RowsDeleted != nil && action == engine.ActionTruncateAndSwitch:
		ev.Rows = pr.RowsInserted
		ev.Message = fmt.Sprintf("succeeded: replaced the %s of %s with %s in %s", rows(*pr.RowsDeleted), pr.Target, rows(*pr.RowsInserted), duration(ms))
	case pr.RowsInserted != nil && pr.RowsDeleted != nil && action == engine.ActionReplaceTable:
		ev.Rows = pr.RowsInserted
		ev.Message = fmt.Sprintf("succeeded: replaced the table %s, which held %s, with %s in %s; its definition changed", pr.Target, rows(*pr.RowsDeleted), rows(*pr.RowsInserted), duration(ms))
	case pr.RowsInserted != nil && *pr.RowsInserted == 0:
		ev.Rows = pr.RowsInserted
		ev.Message = fmt.Sprintf("succeeded: created %s empty in %s", pr.Target, duration(ms))
	case pr.RowsInserted != nil:
		ev.Rows = pr.RowsInserted
		ev.Message = fmt.Sprintf("succeeded: created %s with %s in %s", pr.Target, rows(*pr.RowsInserted), duration(ms))
	default:
		ev.Message = fmt.Sprintf("succeeded in %s", duration(ms))
	}
	return ev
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

// rows is a row count in words: 1 row, 1,234,567 rows.
func rows(n int64) string {
	if n == 1 {
		return "1 row"
	}
	return thousands(n) + " rows"
}

// thousands writes a number with thousands separators.
func thousands(n int64) string {
	digits := strconv.FormatInt(n, 10)
	sign := ""
	if n < 0 {
		sign, digits = "-", digits[1:]
	}
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return sign + b.String()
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

// count is a number and its noun: 1 pipeline, 3 pipelines.
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%s %ss", thousands(int64(n)), noun)
}
