package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/numtext"
)

func clock(at *string) string {
	if at == nil {
		return "-"
	}
	t, _ := time.Parse(time.RFC3339, *at)
	return t.UTC().Format("2006-01-02 15:04:05")
}

func orDash[T any](v *T, show func(T) string) string {
	if v == nil {
		return "-"
	}
	return show(*v)
}

func row(p PipelineEntry) []string {
	outcome := "never run"
	if p.Outcome != nil {
		outcome = string(*p.Outcome)
	}
	return []string{p.Pipeline, outcome, clock(p.StartedAt), orDash(p.DurationMS, elapsed), orDash(p.RowsInserted, numtext.Grouped[int64]), clock(p.LastSuccessAt)}
}

var head = []string{"PIPELINE", "OUTCOME", "STARTED (UTC)", "DURATION", "ROWS IN", "LAST SUCCESS (UTC)"}

// notes are the lines under a row: today's error line, then the findings.
func notes(p PipelineEntry) string {
	s := ""
	if p.Error != nil {
		s += fmt.Sprintf("    %s: %s\n", p.Error.Code, p.Error.Message)
	}
	for _, f := range p.Health.Findings {
		if f.Code != "never_run" { // the row says it
			s += "    " + f.Message + "\n"
		}
	}
	return s
}

func statusText(d StatusDoc, layout string) string {
	var b strings.Builder
	look := 0
	for _, p := range d.Pipelines {
		if len(p.Health.Findings) > 0 {
			look++
		}
	}
	fmt.Fprintf(&b, "scoot status   project %s   environment %s   %s, %d to look at\n", d.Project, d.Environment, numtext.Count(len(d.Pipelines), "pipeline"), look)
	if c := d.FreshCheck; c != nil {
		if c.Passed {
			b.WriteString("Fresh enough: yes\n")
		} else {
			fmt.Fprintf(&b, "Fresh enough: no: %s\n", strings.Join(c.NotFresh, ", "))
		}
	}
	b.WriteString("\n")
	rows := [][]string{append([]string{}, head...)}
	if layout == "b" {
		rows[0] = append(rows[0], "HEALTH")
	}
	for _, p := range d.Pipelines {
		r := row(p)
		if layout == "b" {
			codes := []string{}
			for _, f := range p.Health.Findings {
				if f.Code == "failing" {
					f.Code = fmt.Sprintf("failing x%d", p.Health.Failures.InARow)
				}
				codes = append(codes, f.Code)
			}
			if len(codes) == 0 {
				codes = []string{"ok"}
			}
			r = append(r, strings.Join(codes, ", "))
		}
		rows = append(rows, r)
	}
	lines := columns(rows)
	if layout != "c" {
		b.WriteString(lines[0])
		for i, p := range d.Pipelines {
			b.WriteString(lines[i+1])
			if layout == "a" {
				b.WriteString(notes(p))
			} else if p.Error != nil {
				fmt.Fprintf(&b, "    %s: %s\n", p.Error.Code, p.Error.Message)
			}
		}
		return b.String()
	}
	for _, want := range []bool{true, false} {
		title, n := "To look at", look
		if !want {
			title, n = "Nothing to report", len(d.Pipelines)-look
		}
		if n == 0 {
			continue
		}
		fmt.Fprintf(&b, "%s (%d)\n%s", title, n, lines[0])
		for i, p := range d.Pipelines {
			if len(p.Health.Findings) > 0 == want {
				b.WriteString(lines[i+1] + notes(p))
			}
		}
		if want && look < len(d.Pipelines) {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func runsText(d RunsDoc) string {
	rows := [][]string{{"RUN", "OUTCOME", "STARTED (UTC)", "DURATION", "PIPELINES", "SELECTED", "RUN KEY"}}
	for _, r := range d.Runs {
		of := fmt.Sprintf("%d ok", r.Succeeded)
		if r.Failed > 0 {
			of += fmt.Sprintf(", %d failed", r.Failed)
		}
		rows = append(rows, []string{r.RunID, r.Outcome, clock(&r.StartedAt), orDash(r.DurationMS, elapsed), of, strings.Join(r.Select, " "), orDash(r.RunKey, func(s string) string { return s })})
	}
	return fmt.Sprintf("scoot status --runs   project %s   environment %s   the latest %d\n\n%s", d.Project, d.Environment, len(d.Runs), strings.Join(columns(rows), ""))
}

func pipelineText(d PipelineDoc) string {
	var b strings.Builder
	p, h := d.Pipeline, d.Pipeline.Health
	fmt.Fprintf(&b, "scoot status --pipeline %s   project %s   environment %s\nTarget %s   last success %s\n\n", p.Pipeline, d.Project, d.Environment, p.Target, clock(p.LastSuccessAt))
	if n := notes(p); n != "" {
		b.WriteString("To look at\n" + n + "\n")
	}
	b.WriteString("Health\n")
	f := h.Freshness
	fresh := "never loaded"
	switch {
	case f.AgeSeconds != nil && f.MeasuredBy == "data":
		fresh = fmt.Sprintf("newest %s %s (read as %s), %s old", *f.Column, *f.NewestValue, *f.TimeZone, ago(*f.AgeSeconds))
	case f.AgeSeconds != nil:
		fresh = fmt.Sprintf("last loaded %s ago; no freshness column is declared", ago(*f.AgeSeconds))
	case f.NewestValue != nil:
		fresh = fmt.Sprintf("newest %s %s is in the future", *f.Column, *f.NewestValue)
	}
	if f.LimitSeconds != nil {
		fresh += fmt.Sprintf("; limit %s from the %s: %s", ago(*f.LimitSeconds), *f.LimitFrom, f.Verdict)
	} else {
		fresh += "; no limit"
	}
	say := func(c Compared, show func(int64) string) string {
		switch c.Verdict {
		case "not_compared":
			return "not compared: the latest pipeline run did not succeed"
		case "too_little_history":
			n := 0
			if c.Usual != nil {
				n = c.Usual.Runs
			}
			return fmt.Sprintf("%s; too little history to say what is usual (%d of the %d earlier successes it takes)", show(*c.Actual), n, c.RunsNeeded)
		}
		return fmt.Sprintf("%s; usually %s, over the last %d successes: %s", show(*c.Actual), span(c.Usual, show), c.Usual.Runs, c.Verdict)
	}
	b.WriteString(strings.Join(columns([][]string{
		{"  freshness", fresh},
		{"  duration", say(h.Duration, elapsed)},
		{"  rows read", say(h.Rows, numtext.Grouped[int64])},
	}), ""))
	if len(d.LoadState) > 0 {
		b.WriteString("\nLoad state\n")
		for _, l := range d.LoadState {
			fmt.Fprintf(&b, "  %s   %s = %s   written %s by run %s\n", l.Kind, l.Column, l.Value, clock(&l.WrittenAt), l.WrittenBy)
		}
	}
	if len(d.DefinitionHistory) > 0 {
		b.WriteString("\nTarget definition\n")
		for i := len(d.DefinitionHistory) - 1; i >= 0; i-- {
			e := d.DefinitionHistory[i]
			fmt.Fprintf(&b, "  %s   %s\n", clock(&e.At), strings.Join(e.Changes, "; "))
		}
	}
	fmt.Fprintf(&b, "\nPipeline runs, the latest %d\n", len(d.Runs))
	rows := [][]string{{"STARTED (UTC)", "OUTCOME", "DURATION", "ROWS READ", "NEWEST DATA", "ENGINE", "RUN", "NOTE"}}
	for _, r := range d.Runs {
		note := []string{}
		if r.DeclarationChanged {
			note = append(note, "declaration changed")
		}
		if r.DefinitionChange != nil {
			note = append(note, "definition changed")
		}
		if r.ErrorCode != nil {
			note = append(note, *r.ErrorCode)
		}
		rows = append(rows, []string{clock(&r.StartedAt), r.Outcome, orDash(r.DurationMS, elapsed), orDash(r.RowsExtracted, numtext.Grouped[int64]), orDash(r.FreshAt, func(s string) string { return s }), r.EngineVersion, r.RunID, strings.Join(note, ", ")})
	}
	b.WriteString(strings.Join(columns(rows), ""))
	return b.String()
}

func columns(rows [][]string) []string {
	var widths []int
	for _, r := range rows {
		for i, c := range r {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], len([]rune(c)))
		}
	}
	var lines []string
	for _, r := range rows {
		var l strings.Builder
		for i, c := range r {
			if i > 0 {
				l.WriteString("  ")
			}
			l.WriteString(c + strings.Repeat(" ", widths[i]-len([]rune(c))))
		}
		lines = append(lines, strings.TrimRight(l.String(), " ")+"\n")
	}
	return lines
}
