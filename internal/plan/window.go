package plan

// PROTOTYPE (#259): throwaway. What a decision says of a window.

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// Window is the window a run reads.
type Window struct {
	Declared *project.Window
	Column   source.Column
	Family   string
	// Newest is the recorded period counted back from, From the first period
	// read and Written how the column writes it. When the extract is read
	// whole they are nil, and Whole says why.
	Newest, From *string
	Written      string
	Whole        string
	Chunks       []WindowChunk
	AllChunks    int
}

// WindowChunk is one chunk a window reads: its value and its period.
type WindowChunk struct{ Value, Period string }

// recorded is where the window begins by what is recorded, or why everything
// is read. Reading everything is always safe under group replace: nothing is
// loaded twice and nothing missed. So nothing here stops a run, where a
// watermark would (#248, rule 5).
func recorded(in Input) (from, whole string) {
	w, was := in.Window, in.Target.Window
	switch {
	case !in.Target.TableExists:
		return "", "this is a first run"
	case in.FullRefresh:
		return "", "this is a full refresh"
	case in.Target.WindowProblem != "":
		return "", "the recorded period cannot be used: " + in.Target.WindowProblem
	case was == nil:
		return "", "no newest period is recorded for the target"
	case !strings.EqualFold(was.Column, w.Column):
		return "", fmt.Sprintf("the recorded period is of the column %s", was.Column)
	case (was.Period == source.PeriodNumber) != (w.Period == source.PeriodNumber):
		return "", fmt.Sprintf("the recorded period is a %s", was.Period)
	case was.Newest == nil:
		return "", "no run has loaded a period yet"
	}
	from, err := source.WindowStart(w.Period, *was.Newest, w.Length)
	if err != nil {
		return "", "the recorded period cannot be read: " + err.Error()
	}
	return from, ""
}

// PickChunks picks the chunks a window reads. Every chunk value has to be a
// period.
func PickChunks(in Input, typ string, values []string) (keep []bool, picked []WindowChunk, err error) {
	from, _ := recorded(in)
	family := map[string]string{project.ChunkText: "text", project.ChunkInteger: "whole", project.ChunkDate: "date"}[typ]
	keep = make([]bool, len(values))
	for i, v := range values {
		period, _, ok := source.ParsePeriod(in.Window.Period, family, v)
		if !ok {
			return nil, nil, fmt.Errorf("the pipeline has a window, which picks chunks by their period, and the chunk value %s is not a %s", v, in.Window.Period)
		}
		if from == "" || !source.PeriodLess(in.Window.Period, period, from) {
			keep[i], picked = true, append(picked, WindowChunk{v, period})
		}
	}
	if picked == nil {
		return nil, nil, fmt.Errorf("none of the %d chunk values is in the window, which begins at %s", len(values), source.ShowPeriod(in.Window.Period, from))
	}
	return keep, picked, nil
}

// decideWindow adds the window to a decision that would run.
func decideWindow(in Input, d Decision) Decision {
	if in.Window == nil || d.Block != nil || d.Skip != nil {
		return d
	}
	w := &Window{Declared: in.Window, Chunks: in.Source.WindowChunks, AllChunks: in.Source.AllChunks}
	found, ok := false, false
	for _, c := range in.Source.Columns {
		if strings.EqualFold(c.Name, in.Window.Column) {
			found, w.Column = true, c
			w.Family, ok = source.PeriodFamily(in.Source.Type == project.SourceOracle, c)
			ok = ok && (w.Family != "date" || in.Window.Period != source.PeriodNumber)
		}
	}
	switch {
	case !found:
		return Decision{Changes: d.Changes, Block: blocked(engine.BlockInvalidWindow, "the window of %s is on the column %s, which is not in the extract of %s",
			in.Pipeline, in.Window.Column, in.Source.Object).Block}
	case !ok:
		return Decision{Changes: d.Changes, Block: blocked(engine.BlockInvalidWindow, "the window of %s counts in %ss, and its column %s is %s, which cannot hold one",
			in.Pipeline, in.Window.Period, w.Column.Name, w.Column.Type).Block}
	}
	from, whole := recorded(in)
	was := in.Target.Window
	if whole == "" && in.Source.Type != project.SourceSSAS && writtenFamily(was.Written) != "" && writtenFamily(was.Written) != w.Family {
		// Only the filter needs to know how a period is written: chunks are
		// picked by the period itself.
		whole = fmt.Sprintf("the recorded period was a %s, and %s is now a %s", writtenFamily(was.Written), w.Column.Name, w.Family)
	}
	w.Whole = whole
	if whole == "" {
		w.From, w.Newest, w.Written = &from, was.Newest, was.Written
		if was.Source != in.Source.Name || was.Reads != in.Reads {
			d.Warnings = append(d.Warnings, engine.Warning{Code: engine.WarnWindowSourceChanged, Message: fmt.Sprintf(
				"what %s reads has changed since its newest period was recorded (it read %s from %s); only periods from %s on are read, so the change does not reach the periods before it",
				in.Pipeline, was.Reads, was.Source, source.ShowPeriod(in.Window.Period, from))})
		}
	} else if d.Action == engine.ActionReplaceGroups {
		d.Warnings = append(d.Warnings, engine.Warning{Code: engine.WarnWindowReadWhole, Message: fmt.Sprintf(
			"%s reads every period this time and not a window of %d: %s", in.Pipeline, in.Window.Length, whole)})
	}
	d.Window = w
	return d
}

func writtenFamily(written string) string {
	switch written {
	case source.WrittenDate:
		return "date"
	case source.WrittenCompact:
		return "whole"
	case source.WrittenDigits, source.WrittenDashed:
		return "text"
	}
	return "" // a plain number is written the same in either
}

// Result is the window as a result and a plan say it.
func (w *Window) Result() *engine.Window {
	if w == nil {
		return nil
	}
	out := &engine.Window{Column: w.Column.Name, Period: w.Declared.Period, Length: w.Declared.Length, OfChunks: w.AllChunks}
	for _, c := range w.Chunks {
		out.Chunks = append(out.Chunks, c.Value)
	}
	if w.From == nil {
		out.Whole = &w.Whole
		return out
	}
	newest, from := source.ShowPeriod(w.Declared.Period, *w.Newest), source.ShowPeriod(w.Declared.Period, *w.From)
	out.Newest, out.From = &newest, &from
	return out
}
