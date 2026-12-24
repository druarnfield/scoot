package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
)

// The knobs. None is configurable in what is proposed.
const (
	usualOver     = 35              // compare with at most this many earlier successes
	usualNeeds    = 5               // and say nothing with fewer
	usualAlike    = 5               // an odd run counts only once this many are alike
	slack         = 1.5             // outside low/slack .. high*slack is unusual
	ignoreSlower  = 1 * time.Minute // a duration this close to the usual is never unusual
	definitionNew = 7 * 24 * time.Hour
)

// Usual is the range of the earlier successes compared with.
type Usual struct {
	Runs int   `json:"runs"`
	Low  int64 `json:"low"` // of the runs that count as usual
	High int64 `json:"high"`
}

// Compared is one figure against the usual. Verdict: usual, high, low,
// too_little_history, or not_compared (nothing to compare).
type Compared struct {
	Verdict string `json:"verdict"`
	Actual  *int64 `json:"actual"`
	Usual   *Usual `json:"usual"`
	// RunsNeeded is how many earlier successes a comparison takes.
	RunsNeeded int `json:"runs_needed"`
}

type StageCompared struct {
	Stage string `json:"stage"`
	Compared
}

type Failures struct {
	InARow         int                   `json:"in_a_row"`
	Interrupted    int                   `json:"interrupted"`
	FirstRunID     string                `json:"first_run_id"`
	FirstStartedAt string                `json:"first_started_at"`
	FirstError     *engine.PipelineError `json:"first_error"`
	SameErrorCode  bool                  `json:"same_error_code"`
	// Between the last success and the first failure. Null when it never
	// succeeded or the record is too old to say.
	DeclarationChanged *bool   `json:"declaration_changed"`
	EngineBefore       *string `json:"engine_version_before"`
	EngineAfter        *string `json:"engine_version_after"`
}

// Freshness: verdict is fresh, stale, no_limit, or unknown (never loaded, or
// the newest value is ahead of the clock).
type Freshness struct {
	Verdict string `json:"verdict"`
	// MeasuredBy is data (the declared column's newest value) or
	// last_success (no column declared).
	MeasuredBy   string  `json:"measured_by"`
	Column       *string `json:"column"`
	NewestValue  *string `json:"newest_value"` // as found
	TimeZone     *string `json:"time_zone"`    // it was read in
	NewestAt     *string `json:"newest_at"`    // UTC
	AgeSeconds   *int64  `json:"age_seconds"`
	LimitSeconds *int64  `json:"limit_seconds"`
	LimitFrom    *string `json:"limit_from"` // declaration or caller
}

type Overdue struct {
	SinceLastStartSeconds int64 `json:"since_last_start_seconds"`
	UsualLongestSeconds   int64 `json:"usual_longest_seconds"`
}

type DefinitionChanged struct {
	At      string   `json:"at"`
	RunID   *string  `json:"run_id"`
	Changes []string `json:"changes"`
}

type Finding struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Health is the one new field of a pipeline's entry in the status document.
type Health struct {
	Findings          []Finding          `json:"findings"`
	Failures          *Failures          `json:"failures"`
	Freshness         Freshness          `json:"freshness"`
	Duration          Compared           `json:"duration_ms"`
	Stages            []StageCompared    `json:"stages_ms"`
	Rows              Compared           `json:"rows_extracted"`
	Overdue           *Overdue           `json:"overdue"`
	DefinitionChanged *DefinitionChanged `json:"definition_changed"`
}

type PipelineEntry struct {
	engine.PipelineStatus
	Health Health `json:"health"`
}

func (h *History) of(name string) (out []*PipelineRun) {
	for _, pr := range h.PipelineRuns {
		if pr.Pipeline == name && pr.Outcome != "skipped" {
			out = append(out, pr)
		}
	}
	return out
}

func rfc(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }
func str(s string) *string   { return &s }

func (pr *PipelineRun) durationMS() *int64 {
	if pr.Finished == nil {
		return nil
	}
	return p64(pr.Finished.Sub(pr.Started).Milliseconds())
}

// compare puts a figure against the range of the earlier ones.
func compare(actual *int64, earlier []int64) Compared {
	c := Compared{Verdict: "not_compared", Actual: actual, RunsNeeded: usualNeeds}
	past := make([]float64, len(earlier))
	for i, n := range earlier {
		past[i] = float64(n)
	}
	earlier = nil
	for _, x := range accepted(past, usualOver, usualAlike) {
		earlier = append(earlier, int64(x))
	}
	if len(earlier) > 0 {
		c.Usual = &Usual{Runs: len(earlier), Low: slices.Min(earlier), High: slices.Max(earlier)}
	}
	switch {
	case actual == nil:
	case len(earlier) < usualNeeds:
		c.Verdict = "too_little_history"
	case float64(*actual) > float64(c.Usual.High)*slack:
		c.Verdict = "high"
	case float64(*actual) < float64(c.Usual.Low)/slack:
		c.Verdict = "low"
	default:
		c.Verdict = "usual"
	}
	return c
}

// comparable leaves out what is not an ordinary run: a full refresh, a
// reread and a run under another strategy.
func comparable(a, b *PipelineRun) bool {
	return b.Outcome == "succeeded" && b.Strategy == a.Strategy && b.Run.FullRefresh == a.Run.FullRefresh && b.Run.Reread == a.Run.Reread
}

func (h *History) entry(p Pipeline, callerLimit time.Duration) PipelineEntry {
	all := h.of(p.Name)
	e := PipelineEntry{PipelineStatus: engine.PipelineStatus{Pipeline: p.Name, Target: p.Target}, Health: Health{Findings: []Finding{}, Stages: []StageCompared{}}}
	hl := &e.Health
	find := func(code, format string, args ...any) {
		hl.Findings = append(hl.Findings, Finding{code, fmt.Sprintf(format, args...)})
	}
	var latest, success *PipelineRun
	for _, pr := range all {
		latest = pr
		if pr.Outcome == "succeeded" {
			success = pr
		}
	}
	hl.Duration, hl.Rows = compare(nil, nil), compare(nil, nil)
	hl.Freshness = freshness(p, all, success, callerLimit)
	if latest == nil {
		find("never_run", "never run in this environment")
		return e
	}
	outcome := engine.Outcome(latest.Outcome)
	e.Outcome, e.RunID, e.StartedAt = &outcome, &latest.Run.ID, str(rfc(latest.Started))
	e.DurationMS, e.RowsExtracted, e.RowsInserted, e.RowsDeleted = latest.durationMS(), latest.Extracted, latest.Inserted, latest.Deleted
	if latest.ErrorCode != "" {
		e.Error = &engine.PipelineError{Code: engine.PipelineErrorCode(latest.ErrorCode), Message: latest.ErrorMessage}
	}
	if success != nil {
		e.LastSuccessAt = str(rfc(*success.Finished))
	}

	// Failures in a row: back from the newest ended pipeline run to the last success.
	var failed []*PipelineRun
	for i := len(all) - 1; i >= 0 && all[i].Outcome != "succeeded"; i-- {
		if all[i].Outcome != "running" {
			failed = append(failed, all[i])
		}
	}
	if len(failed) > 0 {
		first := failed[len(failed)-1]
		f := &Failures{InARow: len(failed), FirstRunID: first.Run.ID, FirstStartedAt: rfc(first.Started), SameErrorCode: true}
		for _, pr := range failed {
			if pr.Outcome == "interrupted" {
				f.Interrupted++
			}
			f.SameErrorCode = f.SameErrorCode && pr.ErrorCode == first.ErrorCode
		}
		if first.ErrorCode != "" {
			f.FirstError = &engine.PipelineError{Code: engine.PipelineErrorCode(first.ErrorCode), Message: first.ErrorMessage}
		}
		msg := fmt.Sprintf("%s in a row since %s", numtext.Count(f.InARow, "failure"), day(first.Started))
		if success == nil {
			msg += "; it has never succeeded"
		} else {
			changed := success.DeclarationHash != first.DeclarationHash
			f.DeclarationChanged, f.EngineBefore, f.EngineAfter = &changed, &success.Run.EngineVersion, &first.Run.EngineVersion
			if changed {
				msg += "; the declaration changed just before the first"
			} else {
				msg += "; the declaration had not changed"
			}
			if *f.EngineBefore != *f.EngineAfter {
				msg += fmt.Sprintf(", but the engine went from %s to %s", *f.EngineBefore, *f.EngineAfter)
			}
		}
		hl.Failures = f
		find("failing", "%s", msg)
	}

	// Freshness.
	switch fr := hl.Freshness; {
	case fr.Verdict == "stale" && fr.MeasuredBy == "data":
		find("stale", "the newest %s is %s, %s ago; the limit is %s", *fr.Column, *fr.NewestValue, ago(*fr.AgeSeconds), ago(*fr.LimitSeconds))
	case fr.Verdict == "stale":
		find("stale", "last loaded %s ago; the limit is %s", ago(*fr.AgeSeconds), ago(*fr.LimitSeconds))
	case fr.Verdict == "unknown" && fr.NewestValue != nil:
		find("freshness_unknown", "the newest %s is %s, which is in the future: it cannot say how fresh the data is", *fr.Column, *fr.NewestValue)
	}

	// Duration and rows against the usual, for the latest pipeline run.
	var ms, rows []int64
	stage := [4][]int64{}
	for _, pr := range all {
		if pr != latest && comparable(latest, pr) {
			ms, rows = append(ms, *pr.durationMS()), append(rows, *pr.Extracted)
			for i := range stage {
				stage[i] = append(stage[i], *pr.StageMS[i])
			}
		}
	}
	switch latest.Outcome {
	case "running":
		going := now.Sub(latest.Started).Milliseconds()
		hl.Duration = compare(&going, ms)
		if hl.Duration.Verdict == "low" { // it has not ended yet
			hl.Duration.Verdict = "usual"
		}
		if slower(hl.Duration) {
			find("running_long", "running for %s; it usually takes %s", elapsed(going), span(hl.Duration.Usual, elapsed))
		}
	case "succeeded":
		hl.Duration, hl.Rows = compare(latest.durationMS(), ms), compare(latest.Extracted, rows)
		worst, by := "", int64(0)
		for i, name := range stageNames {
			c := compare(latest.StageMS[i], stage[i])
			hl.Stages = append(hl.Stages, StageCompared{name, c})
			if c.Verdict == "high" && *c.Actual-c.Usual.High > by {
				by = *c.Actual - c.Usual.High
				worst = fmt.Sprintf("; %s took %s, usually %s", name, elapsed(*c.Actual), span(c.Usual, elapsed))
			}
		}
		if slower(hl.Duration) {
			find("slow", "took %s; it usually takes %s%s", elapsed(*hl.Duration.Actual), span(hl.Duration.Usual, elapsed), worst)
		}
		// Reading on from a watermark after failures, more rows is expected.
		caughtUp := len(all) > 1 && all[len(all)-2].Outcome != "succeeded" && latest.ReadFrom != ""
		if v := hl.Rows.Verdict; v == "low" || v == "high" && !caughtUp {
			find("rows_"+v, "read %s; it usually reads %s", numtext.Count(*hl.Rows.Actual, "row"), span(hl.Rows.Usual, numtext.Grouped[int64]))
		}
	}

	// Not run for longer than it ever goes: nothing else shows this.
	var gaps []int64
	for i := 1; i < len(all); i++ {
		gaps = append(gaps, int64(all[i].Started.Sub(all[i-1].Started).Seconds()))
	}
	since := int64(now.Sub(latest.Started).Seconds())
	if c := compare(&since, gaps); c.Verdict == "high" && latest.Outcome != "running" {
		hl.Overdue = &Overdue{since, c.Usual.High}
		find("overdue", "not run for %s; it usually runs at least every %s", ago(since), ago(c.Usual.High))
	}

	// The newest real change of the target definition, while it is news.
	for i, d := range h.Definitions[p.Name] {
		if i > 0 && !d.MoreDetailOnly && now.Sub(d.At) < definitionNew {
			hl.DefinitionChanged = &DefinitionChanged{rfc(d.At), &d.RunID, d.Changes}
			hl.Findings = slices.DeleteFunc(hl.Findings, func(f Finding) bool { return f.Code == "definition_changed" })
			find("definition_changed", "the target definition changed on %s: %s", day(d.At), strings.Join(d.Changes, "; "))
		}
	}
	return e
}

func slower(c Compared) bool {
	return c.Verdict == "high" && *c.Actual-c.Usual.High > ignoreSlower.Milliseconds()
}

// freshness answers "how old is what the target holds". Only successful
// pipeline runs count: a failed one may have measured rows it never loaded.
func freshness(p Pipeline, all []*PipelineRun, success *PipelineRun, caller time.Duration) Freshness {
	f := Freshness{Verdict: "unknown", MeasuredBy: "last_success"}
	limit, from := p.FreshWithin, "declaration"
	if caller > 0 {
		limit, from = caller, "caller"
	}
	if limit > 0 {
		f.LimitSeconds, f.LimitFrom = p64(int64(limit.Seconds())), &from
	}
	var at time.Time
	if p.FreshColumn != "" {
		f.MeasuredBy, f.Column = "data", &p.FreshColumn
		zone, loc := "UTC", time.UTC
		if p.FreshZone != "" {
			zone = p.FreshZone
			loc, _ = time.LoadLocation(zone)
		}
		f.TimeZone = &zone
		// The greatest measured since the rows were last discarded: a run
		// that read no rows measures nothing and changes nothing.
		newest := ""
		for _, pr := range all {
			if pr.Outcome != "succeeded" {
				continue
			}
			if pr.Discarded {
				newest = ""
			}
			newest = max(newest, pr.FreshAt)
		}
		if newest == "" {
			return f
		}
		f.NewestValue = &newest
		if p.FreshIsDate {
			// A date stands for its whole day, so it ages from the day's end.
			d, _ := time.ParseInLocation("2006-01-02", newest, loc)
			if d.After(now) {
				return f
			}
			at = d.AddDate(0, 0, 1)
			if at.After(now) {
				at = now
			}
		} else {
			at, _ = time.ParseInLocation("2006-01-02 15:04:05", newest, loc)
			if at.After(now.Add(5 * time.Minute)) {
				return f
			}
		}
	} else {
		if success == nil {
			return f
		}
		at = *success.Finished
	}
	age := max(0, now.Sub(at))
	f.NewestAt, f.AgeSeconds = str(rfc(at)), p64(int64(age.Seconds()))
	switch {
	case limit == 0:
		f.Verdict = "no_limit"
	case age > limit:
		f.Verdict = "stale"
	default:
		f.Verdict = "fresh"
	}
	return f
}

func span(u *Usual, show func(int64) string) string {
	if lo, hi := show(u.Low), show(u.High); lo != hi {
		return lo + " to " + hi
	}
	return show(u.High)
}

func day(t time.Time) string { return t.UTC().Format("2 Jan 15:04") }

func ago(s int64) string {
	h := float64(s) / 3600
	switch {
	case s < 5400:
		return fmt.Sprintf("%d m", s/60)
	case h < 72:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", h), ".0") + " h"
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", h/24), ".0") + " days"
}

func elapsed(ms int64) string {
	s := ms / 1000
	switch {
	case ms < 1000:
		return fmt.Sprintf("%d ms", ms)
	case ms < 60_000:
		return fmt.Sprintf("%.1f s", float64(ms)/1000)
	case s < 3600:
		return fmt.Sprintf("%d m %02d s", s/60, s%60)
	}
	return fmt.Sprintf("%d h %02d m %02d s", s/3600, s%3600/60, s%60)
}
