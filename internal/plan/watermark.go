package plan

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// Watermark is where a merge with a watermark starts to read.
type Watermark struct {
	// Column is the source's column, and SourceType its type as a watermark
	// records it.
	Column     source.Column
	Family     source.Family
	SourceType string
	// Record is the recorded watermark the run goes on from; nil when there is
	// none for this column, and under a full refresh.
	Record *source.Watermark
	// Overlap is how far below the recorded value the read starts, as the
	// pipeline declares it; the zero Overlap is none.
	Overlap source.Overlap
	// From is the value the read starts from, itself included; nil when every
	// row is read.
	From   *string
	Reason engine.ReadReason
}

// Result is the watermark as a plan's result says it.
func (w *Watermark) Result() *engine.PlanWatermark {
	if w == nil {
		return nil
	}
	out := &engine.PlanWatermark{Column: w.Column.Name, ReadsFrom: w.From, Reason: w.Reason}
	if w.Record != nil {
		out.Recorded = w.Record.Value
	}
	if w.Overlap != (source.Overlap{}) {
		overlap := w.Overlap.String()
		out.Overlap = &overlap
	}
	return out
}

// watermarkColumn finds the column a merge pipeline declares as its
// watermark, or blocks it: one that is not in the extract, or whose type
// cannot carry a watermark. It is the same on a first run as on any other. An
// override of the column does not count: the value is the source's.
func watermarkColumn(in Input, src Source, def definition.Definition) (*Watermark, Decision) {
	if in.Strategy != project.StrategyMerge || in.Watermark == "" {
		return nil, Decision{}
	}
	at := def.Find(in.Watermark)
	if at < 0 {
		return nil, blocked(engine.BlockInvalidWatermark,
			"the watermark of %s cannot be used: column %s is not in the extract of %s", in.Pipeline, in.Watermark, src.Object)
	}
	// A definition has the extract's columns, in the extract's order.
	w := &Watermark{Column: src.Columns[at], SourceType: def.Columns[at].SourceType}
	switch src.Type {
	case project.SourceOracle:
		w.Family = source.OracleWatermark(w.Column)
	case project.SourceSSAS:
		// Refused by validate: no statement can be given a filter.
	default:
		w.Family = source.SQLServerWatermark(w.Column)
	}
	if w.Family == "" {
		return nil, blocked(engine.BlockInvalidWatermark,
			"the watermark of %s cannot be used: column %s is %s; name a column that holds a whole or exact number, a date, a date and time without a time zone, or a rowversion",
			in.Pipeline, w.Column.Name, w.SourceType)
	}
	w.Overlap = in.Overlap
	return w, misfitOverlap(in, w)
}

// misfitOverlap blocks a pipeline whose overlap cannot be taken off its
// watermark, on a first run as on any other.
func misfitOverlap(in Input, w *Watermark) Decision {
	if w.Overlap == (source.Overlap{}) || w.Overlap.Fits(w.Family) {
		return Decision{}
	}
	fits := "give a whole number of minutes, hours or days, such as 2 hours"
	switch w.Family {
	case source.FamilyNumber:
		fits = "give a whole number alone, such as 100"
	case source.FamilyRowversion:
		fits = "a rowversion takes no overlap, so take overlap out"
	}
	return blocked(engine.BlockInvalidWatermark, "the overlap of %s cannot be used: it is %s, and the watermark column %s is %s; %s",
		in.Pipeline, w.Overlap, w.Column.Name, w.SourceType, fits)
}

// less is a recorded value less the overlap.
func (w *Watermark) less(in Input, value string) *string {
	below := source.SQLServerLess
	if in.Source.Type == project.SourceOracle {
		below = source.OracleLess
	}
	from := below(w.Column, value, w.Overlap)
	return &from
}

// startAt decides where the read of a pipeline with a watermark starts, once
// it is decided that it runs. Only a recorded watermark that is not of the
// declared column, or is not there, is a surprise worth a warning: reading a
// row again loads nothing twice, so it stops nothing.
func (d *Decision) startAt(in Input, w *Watermark) {
	if w == nil || d.Block != nil || d.Skip != nil {
		return
	}
	d.Watermark = w
	t := in.Target
	var why string
	switch was := t.Watermark; {
	case d.FirstRun:
		w.Reason = engine.ReadFirstRun
	case d.Action == engine.ActionDiscardAndReload:
		w.Reason = engine.ReadFullRefresh
	case t.WatermarkProblem != "":
		w.Reason = engine.ReadWatermarkMissing
		why = fmt.Sprintf("the watermark recorded for %s cannot be read: %s", t.Name, t.WatermarkProblem)
	case was == nil:
		w.Reason = engine.ReadWatermarkMissing
		why = fmt.Sprintf("no watermark is recorded for %s", t.Name)
	case !strings.EqualFold(was.Column, w.Column.Name) || was.Family != w.Family:
		w.Reason = engine.ReadWatermarkChanged
		why = fmt.Sprintf("the watermark recorded for %s is of %s (%s), and the pipeline declares %s (%s)", t.Name, was.Column, was.Family, w.Column.Name, w.Family)
	case was.Value == nil:
		w.Reason, w.Record = engine.ReadNoValueRecorded, was
	default:
		w.Reason, w.Record, w.From = engine.ReadFromRecord, was, w.less(in, *was.Value)
	}
	if why != "" {
		d.Warnings = append(d.Warnings, engine.Warning{Code: engine.WarnReadsEveryRow, Message: fmt.Sprintf(
			"%s: this run reads every row of %s once and records a watermark on %s; a row it reads again replaces itself",
			why, in.Source.Object, w.Column.Name)})
	}
}
