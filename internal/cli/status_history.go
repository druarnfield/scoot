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
// then its target's load state and loaded files, its definition history and
// one row per pipeline run, both newest first, with beneath a pipeline run what status
// --run shows of it. Times are UTC.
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
		b.WriteString(targetRecordsText(*h))
		if len(h.DefinitionHistory) > 0 {
			b.WriteString("\n" + definitionHistoryText(h.DefinitionHistory))
		}
		return b.String()
	}

	b.WriteString(targetRecordsText(*h))
	b.WriteString("\n" + definitionHistoryText(h.DefinitionHistory))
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
func failureText(f engine.FailingSince) string {
	point := func(p engine.PipelineRunRef) string { return clock(&p.StartedAt) + "   run " + p.RunID + "\n" }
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

// targetRecordsText is what is recorded of the target's rows: its load state
// and its loaded files, each a block where there is something to say.
func targetRecordsText(h engine.PipelineHistory) string {
	var b strings.Builder
	if h.LoadState != nil {
		// A target with loaded files is read from data files: no watermark is
		// recorded for one, and none is missing.
		b.WriteString("\n" + loadStateText(*h.LoadState, h.LoadedFiles != nil))
	}
	if h.LoadedFiles != nil {
		b.WriteString("\n" + loadedFilesText(*h.LoadedFiles))
	}
	return b.String()
}

// loadedFilesText is how many data files the target's rows came from and the
// one loaded last.
func loadedFilesText(s engine.LoadedFilesSummary) string {
	count := "no loaded file"
	if s.Files > 0 {
		accepted := "none accepted"
		if s.Accepted > 0 {
			accepted = numtext.Grouped(s.Accepted) + " of them accepted"
		}
		count = numtext.Count(s.Files, "loaded file") + ", " + accepted
	}
	lines := []string{count}
	if f := s.Newest; f != nil {
		line := "newest loaded: " + oneLine(f.FileName) + ", " + clock(&f.LoadedAt)
		if f.RunID != nil {
			line += " by run " + *f.RunID
		}
		lines = append(lines, line)
	}
	return "Loaded files of the target\n    " + strings.Join(lines, "\n    ") + "\n"
}

// loadStateText is what is recorded of how the target's rows were loaded. A
// watermark is written as beneath the pipeline run that recorded it.
func loadStateText(s engine.LoadState, files bool) string {
	var lines []string
	if len(s.Key) > 0 {
		lines = append(lines, "key: "+keyText(s.Key))
	}
	switch w := s.Watermark; {
	case s.BeingWritten:
		lines = append(lines, "a run is writing it now: ask again when that run has ended")
	case s.Damaged != nil:
		lines = append(lines, "damaged: "+*s.Damaged)
	case w == nil && files:
	case w == nil:
		lines = append(lines, "no watermark is recorded")
	default:
		value := "no value yet"
		if w.Value != nil {
			value = *w.Value
		}
		lines = append(lines, "watermark column: "+w.Column, "watermark: "+value,
			"written "+clock(&w.WrittenAt)+" by run "+w.RunID)
	}
	return "Load state of the target\n    " + strings.Join(lines, "\n    ") + "\n"
}

// definitionHistoryText is one row per entry of the target's definition
// history, with beneath it what changed since the one before.
func definitionHistoryText(entries []engine.DefinitionEntry) string {
	if len(entries) == 0 {
		return "No definition of the target is recorded yet: the next successful pipeline run into it records the first.\n"
	}
	rows := [][]string{{"RECORDED (UTC)", "RUN"}}
	for _, e := range entries {
		rows = append(rows, []string{clock(&e.RecordedAt), e.RunID})
	}
	lines := columns(rows)
	var b strings.Builder
	b.WriteString("Target definition, newest first\n" + lines[0])
	for i, e := range entries {
		b.WriteString(lines[i+1])
		for _, line := range beneathEntry(e, i == len(entries)-1) {
			b.WriteString("    " + line + "\n")
		}
	}
	return b.String()
}

// beneathEntry is what changed in an entry, a line each, or why nothing is
// said to have. first says it is the target's first entry.
func beneathEntry(e engine.DefinitionEntry, first bool) []string {
	index := "no clustered index"
	if e.ClusteredIndex != nil {
		index = "a clustered index on " + keyText(e.ClusteredIndex)
	}
	held := numtext.Count(len(e.Columns), "column") + " and " + index
	switch {
	case e.Unreadable != nil:
		return []string{"this entry cannot be read: " + *e.Unreadable}
	case first:
		return []string{"the record begins here, with " + held}
	case e.ComparedWith == nil:
		return []string{"not compared, as the entry before cannot be read: " + held}
	case len(e.Changes) == 0:
		return []string{"the same as the entry before"}
	}
	var lines []string
	for _, c := range e.Changes {
		lines = append(lines, entryChangeText(c))
	}
	return lines
}

// entryChangeText is one change of an entry in words.
func entryChangeText(c engine.DefinitionEntryChange) string {
	if c.Column == nil {
		switch {
		case c.From == nil:
			return "added the clustered index on " + keyText(c.To.ClusteredIndex)
		case c.To == nil:
			return "removed the clustered index on " + keyText(c.From.ClusteredIndex)
		}
		return "changed the clustered index from " + keyText(c.From.ClusteredIndex) + " to " + keyText(c.To.ClusteredIndex)
	}
	switch c.Change {
	case engine.ChangeColumnAdded:
		return fmt.Sprintf("added column %s %s, source type %s", *c.Column, sideText(c.To), sourceTypeText(c.To))
	case engine.ChangeColumnRemoved:
		return fmt.Sprintf("removed column %s %s", *c.Column, sideText(c.From))
	}
	from, to := sourceTypeText(c.From), sourceTypeText(c.To)
	if c.Change == engine.ChangeSourceTypeChanged {
		return fmt.Sprintf("changed the source type of column %s from %s to %s", *c.Column, from, to)
	}
	text := fmt.Sprintf("changed column %s from %s to %s", *c.Column, sideText(c.From), sideText(c.To))
	if from != to {
		text += fmt.Sprintf(", and its source type from %s to %s", from, to)
	}
	return text
}

// sideText is a column's type as a definition writes it, NOT NULL included.
func sideText(s *engine.DefinitionEntrySide) string {
	if *s.Nullable {
		return *s.Type
	}
	return *s.Type + " NOT NULL"
}

func sourceTypeText(s *engine.DefinitionEntrySide) string {
	if s.SourceType == nil {
		return "not declared"
	}
	return *s.SourceType
}

func keyText(key []string) string {
	if len(key) == 0 {
		return "no key"
	}
	return strings.Join(key, ", ")
}
