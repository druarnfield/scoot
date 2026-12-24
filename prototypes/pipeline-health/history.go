// PROTOTYPE (#261), throwaway, never to be merged: what `status` could say
// about the health of pipelines, over made-up history held in memory.
package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"time"
)

// now is the clock `status` would read from SQL Server (SYSUTCDATETIME), the
// clock that wrote started_at; not the clock of the machine scoot is on.
var now = time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)

// Run and PipelineRun hold only what the draft schema of #250 holds, with
// the read's start and end from #251.
type Run struct {
	ID, Outcome, Key, EngineVersion, InvokedBy string
	Select                                     []string
	Started                                    time.Time
	Finished                                   *time.Time
	FullRefresh, Reread                        bool
}

type PipelineRun struct {
	Run                          *Run
	Pipeline, Outcome, Strategy  string
	Started                      time.Time
	Finished                     *time.Time
	StageMS                      [4]*int64 // extract, check, load, apply
	Extracted, Inserted, Deleted *int64
	TargetRows                   *int64
	Discarded                    bool
	DeclarationHash              string
	FreshAt                      string // as found in the data; "" when not measured
	ReadFrom, ReadTo             string // "" when the whole source was read
	ErrorCode, ErrorMessage      string
	DefinitionChange             string
}

type DefinitionEntry struct {
	At             time.Time
	RunID          string
	Changes        []string
	MoreDetailOnly bool // #250, decision 4: not a change
}

// Pipeline is what the project files declare.
type Pipeline struct {
	Name, Target, Strategy string
	FreshColumn            string
	FreshIsDate            bool
	FreshZone              string
	FreshWithin            time.Duration
	LoadState              []LoadState
}

type LoadState struct {
	Kind      string `json:"kind"`
	Column    string `json:"column"`
	Value     string `json:"value"`
	WrittenBy string `json:"written_by_run"`
	WrittenAt string `json:"written_at"`
}

type History struct {
	Pipelines    []Pipeline
	Runs         []*Run
	PipelineRuns []*PipelineRun // oldest first
	Definitions  map[string][]DefinitionEntry
}

func p64(n int64) *int64 { return &n }

var stageNames = [4]string{"extract", "check", "load", "apply"}

func madeUp() *History {
	rng := rand.New(rand.NewSource(261))
	jit := func(base, spread float64) float64 { return base * (1 + spread*(2*rng.Float64()-1)) }
	h := &History{Definitions: map[string][]DefinitionEntry{}}
	day := 24 * time.Hour
	seq := 0
	id := func(t time.Time) string {
		seq++
		return fmt.Sprintf("%08x-%04x-7000-8000-%012x", t.UnixMilli()>>16, t.UnixMilli()&0xffff, seq)
	}
	h.Pipelines = []Pipeline{
		{Name: "dim_customer", Target: "dw.sales.dim_customer", Strategy: "full", FreshWithin: 26 * time.Hour},
		{Name: "dim_product", Target: "dw.sales.dim_product", Strategy: "full"},
		{Name: "dim_store", Target: "dw.sales.dim_store", Strategy: "full", FreshWithin: 26 * time.Hour},
		{Name: "events_web", Target: "dw.web.events", Strategy: "append", FreshColumn: "occurred_at", FreshWithin: 3 * time.Hour},
		{Name: "fact_budget", Target: "dw.finance.fact_budget", Strategy: "full"},
		{Name: "fact_invoices", Target: "dw.finance.fact_invoices", Strategy: "group_replace", FreshColumn: "invoice_date", FreshIsDate: true, FreshWithin: 26 * time.Hour},
		{Name: "fact_orders", Target: "dw.sales.fact_orders", Strategy: "append", FreshColumn: "ordered_at", FreshWithin: 26 * time.Hour},
		{Name: "fact_payments", Target: "dw.finance.fact_payments", Strategy: "append", FreshColumn: "paid_at", FreshZone: "America/New_York", FreshWithin: 26 * time.Hour},
		{Name: "fact_returns", Target: "dw.sales.fact_returns", Strategy: "full"},
		{Name: "fact_shipments", Target: "dw.sales.fact_shipments", Strategy: "full", FreshColumn: "delivered_on", FreshIsDate: true, FreshWithin: 48 * time.Hour},
		{Name: "fact_stock", Target: "dw.sales.fact_stock", Strategy: "full"},
		{Name: "fact_visits", Target: "dw.web.fact_visits", Strategy: "group_replace", FreshColumn: "visit_date", FreshIsDate: true, FreshWithin: 26 * time.Hour},
		{Name: "ref_regions", Target: "dw.ref.regions", Strategy: "full"},
	}
	strategy := map[string]string{}
	for _, p := range h.Pipelines {
		strategy[p.Name] = p.Strategy
	}
	type made struct {
		secs     float64 // whole pipeline run
		shares   [4]float64
		rows     float64
		fresh    string
		from, to string
		fail     string
		failMsg  string
		change   string
		hash     string
	}
	normal := [4]float64{.55, .02, .33, .10}
	add := func(r *Run, name string, at time.Time, m made) time.Time {
		pr := &PipelineRun{Run: r, Pipeline: name, Strategy: strategy[name], Started: at, Outcome: "succeeded",
			DeclarationHash: "a1", FreshAt: m.fresh, ReadFrom: m.from, ReadTo: m.to, DefinitionChange: m.change, Discarded: strategy[name] == "full"}
		if m.hash != "" {
			pr.DeclarationHash = m.hash
		}
		if m.shares == [4]float64{} {
			m.shares = normal
		}
		end := at.Add(time.Duration(m.secs*1000) * time.Millisecond)
		pr.Finished = &end
		if m.fail != "" {
			pr.Outcome, pr.ErrorCode, pr.ErrorMessage, pr.Discarded = "failed", m.fail, m.failMsg, false
			pr.StageMS[0] = p64(int64(m.secs * 1000))
			r.Outcome = "failed"
		} else {
			n := int64(math.Round(m.rows))
			pr.Extracted, pr.Inserted, pr.Deleted = p64(n), p64(n), p64(0)
			for i, s := range m.shares {
				pr.StageMS[i] = p64(int64(m.secs * 1000 * s))
			}
			pr.TargetRows = p64(n)
		}
		h.PipelineRuns = append(h.PipelineRuns, pr)
		return end
	}
	start := func(t time.Time, sel, key string) *Run {
		v := "0.3.0"
		if t.After(time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)) {
			v = "0.4.0"
		}
		r := &Run{ID: id(t), Outcome: "succeeded", Key: key, EngineVersion: v, InvokedBy: "etl@airflow-1", Select: []string{sel}, Started: t}
		h.Runs = append(h.Runs, r)
		return r
	}
	finish := func(r *Run, t time.Time) { t = t.Add(300 * time.Millisecond); r.Finished = &t }

	// The nightly run, 45 nights.
	for n := 44; n >= 0; n-- {
		t := time.Date(2026, 12, 24, 2, 0, 0, 0, time.UTC).Add(-time.Duration(n) * day)
		r := start(t, "tag:nightly", "nightly__"+t.Format("2006-01-02"))
		date := t.Add(-day).Format("2006-01-02")
		weekend := t.Add(-day).Weekday() == time.Saturday || t.Add(-day).Weekday() == time.Sunday
		dip := 1.0
		if weekend {
			dip = .35
		}
		age := float64(44 - n)
		at := t.Add(time.Second)
		at = add(r, "dim_customer", at, made{secs: jit(41, .1), rows: 48200 + 35*age})
		rows := 12400 + 2*age
		if n == 0 {
			rows = 3102
		}
		at = add(r, "dim_product", at, made{secs: jit(14, .1), rows: rows})
		if n >= 4 { // dropped from the schedule four nights ago
			at = add(r, "dim_store", at, made{secs: jit(3, .1), rows: 412})
		}
		m := made{secs: jit(540, .12), rows: jit(310000, .06), fresh: date}
		if n == 0 {
			m.secs, m.shares = 3130, [4]float64{.93, .003, .05, .017}
		}
		at = add(r, "fact_invoices", at, m)
		m = made{secs: jit(180, .15), rows: jit(84000*dip, .12), fresh: t.Add(-7 * time.Minute).Format("2006-01-02 15:04:05"),
			from: t.Add(-day - 7*time.Minute).Format("2006-01-02 15:04:05"), to: t.Add(-7 * time.Minute).Format("2006-01-02 15:04:05")}
		if n <= 2 {
			m = made{secs: jit(6, .2), fail: "extract_failed", hash: "b2", failMsg: "the source refused the query: ORA-00904: \"CHANNEL_CD\": invalid identifier"}
		}
		at = add(r, "fact_orders", at, m)
		m = made{secs: jit(75, .1), rows: jit(21000*dip, .1), fresh: t.Add(-5*time.Hour - 3*time.Minute).Format("2006-01-02 15:04:05")}
		if n <= 2 { // the source stopped getting rows: the load succeeds and reads none
			m.rows, m.fresh, m.secs = 0, "", 2.1
		}
		at = add(r, "fact_payments", at, m)
		m = made{secs: jit(66, .1), rows: 190000 + 800*age, fresh: "9999-12-31"}
		at = add(r, "fact_shipments", at, m)
		m = made{secs: jit(120, .1), rows: jit(230000, .03)}
		if n <= 4 {
			m = made{secs: jit(31, .1), fail: "check_failed", failMsg: "column qty_on_hand: 14 rows hold a value outside decimal(9,2)"}
		}
		at = add(r, "fact_stock", at, m)
		m = made{secs: jit(95, .1), rows: jit(64000*dip, .1), fresh: date}
		if n == 1 {
			m.change = "added referrer_kind nvarchar(40) NULL"
			h.Definitions["fact_visits"] = append(h.Definitions["fact_visits"], DefinitionEntry{At: at, RunID: r.ID, Changes: []string{"added referrer_kind nvarchar(40) NULL", "widened landing_page nvarchar(200) to nvarchar(400)"}})
		}
		at = add(r, "fact_visits", at, m)
		if n <= 2 {
			at = add(r, "ref_regions", at, made{secs: jit(1.1, .1), rows: 42})
		}
		finish(r, at)
	}
	// Monthly, by hand.
	for _, t := range []time.Time{
		time.Date(2026, 7, 2, 9, 5, 0, 0, time.UTC), time.Date(2026, 8, 4, 9, 40, 0, 0, time.UTC), time.Date(2026, 9, 2, 10, 1, 0, 0, time.UTC),
		time.Date(2026, 10, 2, 9, 12, 0, 0, time.UTC), time.Date(2026, 11, 3, 9, 30, 0, 0, time.UTC), time.Date(2026, 12, 2, 9, 20, 0, 0, time.UTC),
	} {
		r := start(t, "fact_budget", "")
		r.InvokedBy = "finance_ops@jump-2"
		finish(r, add(r, "fact_budget", t.Add(time.Second), made{secs: jit(8, .1), rows: jit(3600, .02)}))
	}
	// Hourly for three days; the last one is still going.
	for t := now.Add(-3*day + 15*time.Minute); t.Before(now.Add(-time.Hour)); t = t.Add(time.Hour) {
		r := start(t, "events_web", "hourly__"+t.Format("2006-01-02T15"))
		if t.Equal(now.Add(-105 * time.Minute)) {
			r.Outcome = "running"
			h.PipelineRuns = append(h.PipelineRuns, &PipelineRun{Run: r, Pipeline: "events_web", Strategy: "append", Started: t.Add(time.Second), Outcome: "running", DeclarationHash: "a1"})
			break
		}
		finish(r, add(r, "events_web", t.Add(time.Second), made{secs: jit(240, .2), rows: jit(9000, .4), fresh: t.Add(-40 * time.Second).Format("2006-01-02 15:04:05")}))
	}
	h.Definitions["fact_visits"] = append([]DefinitionEntry{
		{At: now.Add(-44 * day), Changes: []string{"first recorded: 11 columns"}},
		{At: now.Add(-4 * day), MoreDetailOnly: true, Changes: []string{"collations recorded"}},
	}, h.Definitions["fact_visits"]...)
	h.Definitions["fact_orders"] = []DefinitionEntry{{At: now.Add(-44 * day), Changes: []string{"first recorded: 17 columns"}}}

	sort.SliceStable(h.Runs, func(i, j int) bool { return h.Runs[i].Started.Before(h.Runs[j].Started) })
	sort.SliceStable(h.PipelineRuns, func(i, j int) bool { return h.PipelineRuns[i].Started.Before(h.PipelineRuns[j].Started) })
	for i := range h.Pipelines {
		if h.Pipelines[i].Name == "fact_orders" {
			var last *PipelineRun
			for _, pr := range h.PipelineRuns {
				if pr.Pipeline == "fact_orders" && pr.Outcome == "succeeded" {
					last = pr
				}
			}
			h.Pipelines[i].LoadState = []LoadState{{Kind: "watermark", Column: "ordered_at", Value: last.ReadTo, WrittenBy: last.Run.ID, WrittenAt: last.Finished.Format(time.RFC3339)}}
		}
	}
	return h
}
