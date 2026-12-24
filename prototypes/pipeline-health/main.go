package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/numtext"
)

type FreshCheck struct {
	Passed     bool     `json:"passed"`
	NotFresh   []string `json:"not_fresh"`
	NotChecked []string `json:"not_checked"`
}

// StatusDoc is `status`: today's document with health in each entry.
type StatusDoc struct {
	Project           string          `json:"project"`
	Environment       string          `json:"environment"`
	StateSchemaExists bool            `json:"state_schema_exists"`
	ReadAt            string          `json:"read_at"`
	Run               *struct{}       `json:"run"`
	FreshCheck        *FreshCheck     `json:"fresh_check"`
	Pipelines         []PipelineEntry `json:"pipelines"`
}

type RunEntry struct {
	RunID         string   `json:"run_id"`
	Outcome       string   `json:"outcome"`
	RunKey        *string  `json:"run_key"`
	Select        []string `json:"select"`
	StartedAt     string   `json:"started_at"`
	DurationMS    *int64   `json:"duration_ms"`
	EngineVersion string   `json:"engine_version"`
	InvokedBy     string   `json:"invoked_by"`
	FullRefresh   bool     `json:"full_refresh"`
	Succeeded     int      `json:"pipelines_succeeded"`
	Failed        int      `json:"pipelines_failed"`
}

type RunsDoc struct {
	Project     string     `json:"project"`
	Environment string     `json:"environment"`
	Runs        []RunEntry `json:"runs"` // newest first
}

type PastRun struct {
	RunID              string            `json:"run_id"`
	Outcome            string            `json:"outcome"`
	StartedAt          string            `json:"started_at"`
	DurationMS         *int64            `json:"duration_ms"`
	StagesMS           map[string]*int64 `json:"stages_ms"`
	RowsExtracted      *int64            `json:"rows_extracted"`
	RowsInserted       *int64            `json:"rows_inserted"`
	FreshAt            *string           `json:"fresh_at"`
	ReadFrom           *string           `json:"read_from"`
	ReadTo             *string           `json:"read_to"`
	EngineVersion      string            `json:"engine_version"`
	DeclarationChanged bool              `json:"declaration_changed"` // since the pipeline run before
	DefinitionChange   *string           `json:"definition_change"`
	ErrorCode          *string           `json:"error_code"`
	ErrorMessage       *string           `json:"error_message"`
}

type PipelineDoc struct {
	Project           string              `json:"project"`
	Environment       string              `json:"environment"`
	Pipeline          PipelineEntry       `json:"pipeline"`
	LoadState         []LoadState         `json:"load_state"`
	DefinitionHistory []DefinitionChanged `json:"definition_history"`
	Runs              []PastRun           `json:"runs"` // newest first
}

func opt(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (h *History) statusDoc(sel []string, check bool, within time.Duration) (StatusDoc, error) {
	d := StatusDoc{Project: "sales", Environment: "prod", StateSchemaExists: true, ReadAt: rfc(now), Pipelines: []PipelineEntry{}}
	for _, p := range h.Pipelines {
		if len(sel) > 0 && !contains(sel, p.Name) {
			continue
		}
		d.Pipelines = append(d.Pipelines, h.entry(p, within))
	}
	if check {
		c := &FreshCheck{NotFresh: []string{}, NotChecked: []string{}}
		for _, p := range d.Pipelines {
			switch {
			case p.Health.Freshness.LimitSeconds == nil:
				c.NotChecked = append(c.NotChecked, p.Pipeline)
			case p.Health.Freshness.Verdict != "fresh":
				c.NotFresh = append(c.NotFresh, p.Pipeline)
			}
		}
		if len(c.NotChecked) > 0 {
			return d, fmt.Errorf("--check-fresh: no limit is declared for %s; declare freshness.within, leave them out with --exclude, or give --fresh-within", strings.Join(c.NotChecked, ", "))
		}
		c.Passed = len(c.NotFresh) == 0
		d.FreshCheck = c
	}
	return d, nil
}

func (h *History) runsDoc(n int) RunsDoc {
	d := RunsDoc{Project: "sales", Environment: "prod", Runs: []RunEntry{}}
	for i := len(h.Runs) - 1; i >= 0 && len(d.Runs) < n; i-- {
		r := h.Runs[i]
		e := RunEntry{RunID: r.ID, Outcome: r.Outcome, RunKey: opt(r.Key), Select: r.Select, StartedAt: rfc(r.Started), EngineVersion: r.EngineVersion, InvokedBy: r.InvokedBy, FullRefresh: r.FullRefresh}
		if r.Finished != nil {
			e.DurationMS = p64(r.Finished.Sub(r.Started).Milliseconds())
		}
		for _, pr := range h.PipelineRuns {
			if pr.Run == r && pr.Outcome == "succeeded" {
				e.Succeeded++
			} else if pr.Run == r && pr.Outcome == "failed" {
				e.Failed++
			}
		}
		d.Runs = append(d.Runs, e)
	}
	return d
}

func (h *History) pipelineDoc(name string, n int) (PipelineDoc, error) {
	d := PipelineDoc{Project: "sales", Environment: "prod", LoadState: []LoadState{}, DefinitionHistory: []DefinitionChanged{}, Runs: []PastRun{}}
	for _, p := range h.Pipelines {
		if p.Name != name {
			continue
		}
		d.Pipeline = h.entry(p, 0)
		d.LoadState = append(d.LoadState, p.LoadState...)
		for _, e := range h.Definitions[name] {
			if !e.MoreDetailOnly {
				d.DefinitionHistory = append(d.DefinitionHistory, DefinitionChanged{rfc(e.At), opt(e.RunID), e.Changes})
			}
		}
		all := h.of(name)
		for i := len(all) - 1; i >= 0 && len(d.Runs) < n; i-- {
			pr := all[i]
			r := PastRun{RunID: pr.Run.ID, Outcome: pr.Outcome, StartedAt: rfc(pr.Started), DurationMS: pr.durationMS(), StagesMS: map[string]*int64{},
				RowsExtracted: pr.Extracted, RowsInserted: pr.Inserted, FreshAt: opt(pr.FreshAt), ReadFrom: opt(pr.ReadFrom), ReadTo: opt(pr.ReadTo), EngineVersion: pr.Run.EngineVersion,
				DeclarationChanged: i > 0 && all[i-1].DeclarationHash != pr.DeclarationHash, DefinitionChange: opt(pr.DefinitionChange),
				ErrorCode: opt(pr.ErrorCode), ErrorMessage: opt(pr.ErrorMessage)}
			for s, name := range stageNames {
				r.StagesMS[name] = pr.StageMS[s]
			}
			d.Runs = append(d.Runs, r)
		}
		return d, nil
	}
	return d, fmt.Errorf("the project has no pipeline %s", name)
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if x == y {
			return true
		}
	}
	return false
}

func main() {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	layout := fs.String("layout", "c", "a: notes under each row; b: a HEALTH column; c: what needs a look first")
	runs := fs.Bool("runs", false, "recent runs")
	pipeline := fs.String("pipeline", "", "one pipeline over time")
	limit := fs.Int("limit", 10, "rows of --runs and --pipeline")
	sel := fs.String("select", "", "pipeline names, comma separated")
	check := fs.Bool("check-fresh", false, "exit 1 unless every pipeline shown is fresh enough")
	within := fs.Duration("fresh-within", 0, "the limit, in place of the declared ones")
	format := fs.String("format", "text", "text or json")
	usual := fs.Bool("usual", false, "compare the rules for what is usual")
	ui := fs.Bool("ui-data", false, "every document the dev UI page reads")
	fs.Parse(os.Args[1:])

	h := madeUp()
	fail := func(err error) {
		if err != nil {
			fmt.Fprintln(os.Stderr, "ERROR", err)
			os.Exit(2)
		}
	}
	show := func(doc any, text string) {
		if *format == "json" {
			b, err := json.MarshalIndent(doc, "", "  ")
			fail(err)
			text = string(b) + "\n"
		}
		fmt.Print(text)
	}
	switch {
	case *usual:
		fmt.Print(usualTable())
	case *ui:
		d, _ := h.statusDoc(nil, false, 0)
		one := map[string]PipelineDoc{}
		for _, p := range h.Pipelines {
			one[p.Name], _ = h.pipelineDoc(p.Name, 45)
		}
		*format = "json"
		show(map[string]any{"status": d, "runs": h.runsDoc(20), "pipelines": one}, "")
	case *runs:
		d := h.runsDoc(*limit)
		show(d, runsText(d))
	case *pipeline != "":
		d, err := h.pipelineDoc(*pipeline, *limit)
		fail(err)
		show(d, pipelineText(d))
	default:
		var names []string
		if *sel != "" {
			names = strings.Split(*sel, ",")
		}
		d, err := h.statusDoc(names, *check, *within)
		fail(err)
		show(d, statusText(d, *layout))
		if d.FreshCheck != nil && !d.FreshCheck.Passed {
			os.Exit(1)
		}
	}
	_ = numtext.Grouped[int]
}
