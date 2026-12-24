package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
)

// statusHistoryText is the text form of a Status result with one pipeline's
// history: the header, where the pipeline began to fail if it is failing,
// then one row per pipeline run, newest first, with beneath it what
// status --run shows of it. Times are UTC.
func statusHistoryText(result engine.StatusResult) string {
	h := result.History
	var b strings.Builder
	b.WriteString(statusHeader(result, numtext.Count(len(h.PipelineRuns), "pipeline run")))
	fmt.Fprintf(&b, "Pipeline %s   target %s\n", h.Pipeline, h.Target)
	if !h.InProject {
		b.WriteString("The project no longer has this pipeline: this is what its records hold.\n")
	}
	if h.Failure != nil {
		b.WriteString("\n" + failureText(*h.Failure))
	}
	if len(h.PipelineRuns) == 0 {
		if result.StateSchemaExists {
			b.WriteString("It has never run in this environment.\n")
		}
		return b.String()
	}

	b.WriteString("\nPipeline runs, newest first\n")
	rows := [][]string{{"STARTED (UTC)", "OUTCOME", "DURATION", "ROWS IN", "RUN"}}
	for _, p := range h.PipelineRuns {
		took, in := tookAndRowsIn(p)
		rows = append(rows, []string{clock(p.StartedAt), statusOutcome(p), took, in, *p.RunID})
	}
	lines := columns(rows)
	b.WriteString(lines[0])
	for i, p := range h.PipelineRuns {
		b.WriteString(lines[i+1])
		if p.Target != h.Target {
			b.WriteString("    target: " + p.Target + "\n")
		}
		for _, line := range beneathPipelineRun(p) {
			b.WriteString("    " + line + "\n")
		}
	}
	return b.String()
}

// failureText is the last success, the first failure after it, and whether
// the declaration changed between them.
func failureText(f engine.HistoryFailure) string {
	point := func(p engine.HistoryPoint) string { return clock(&p.StartedAt) + "   run " + p.RunID + "\n" }
	if f.LastSuccess == nil {
		return "First failure   " + point(f.FirstFailure) + "No success of this pipeline is recorded.\n"
	}
	declaration := "The declaration did not change between the two."
	switch {
	case slices.Contains(f.NotRecorded, "declaration_changed"):
		declaration = "Whether the declaration changed between the two is not known: the fingerprint of the declaration was not recorded, because an older engine made one of them or both."
	case f.DeclarationChanged != nil && *f.DeclarationChanged:
		declaration = "The declaration changed between the two."
	}
	return "Last success             " + point(*f.LastSuccess) + "First failure after it   " + point(f.FirstFailure) + declaration + "\n"
}
