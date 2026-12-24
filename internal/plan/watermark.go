package plan

// PROTOTYPE (#252): throwaway. What a decision says of a watermark.

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/state"
)

// Watermark is the watermark a run keeps.
type Watermark struct {
	Column source.Column
	Family string
	// After is the watermark the extract is read past; nil when the extract
	// is read whole.
	After *string
	// From is, under merge, where the extract starts, itself included: After
	// less the overlap. nil when the extract is read whole. PROTOTYPE (#258).
	From    *string
	Overlap string
	// Sweep says every row's key and watermark are compared first. PROTOTYPE (#257).
	Sweep bool
}

// watermarkColumn finds the declared column among the source's.
func watermarkColumn(in Input) (*Watermark, *Block) {
	for _, c := range in.Source.Columns {
		if !strings.EqualFold(c.Name, in.Watermark) {
			continue
		}
		family, ok := source.WatermarkFamily(in.Source.Type == project.SourceOracle, c)
		if !ok {
			return nil, blocked(engine.BlockInvalidWatermark,
				"the watermark of %s is the column %s, which is %s: a watermark is of a whole or exact number, a date, a date and time, or a rowversion",
				in.Pipeline, c.Name, c.Type).Block
		}
		return &Watermark{Column: c, Family: family}, nil
	}
	return nil, blocked(engine.BlockInvalidWatermark, "the watermark of %s is the column %s, which is not in the extract of %s",
		in.Pipeline, in.Watermark, in.Source.Object).Block
}

// watermarkGuard stops an ordinary run whose watermark is missing or unfit:
// carrying on could load rows twice, or miss some (#248, rule 5).
func watermarkGuard(in Input, w *Watermark) *Block {
	was := in.Target.Watermark
	switch {
	case in.Target.WatermarkProblem != "":
		return blocked(engine.BlockWatermarkUnusable, "the watermark recorded for %s cannot be used: %s; %s",
			in.Target.Name, in.Target.WatermarkProblem, fullRefresh(in)).Block
	case was == nil:
		return blocked(engine.BlockWatermarkMissing,
			"%s declares the watermark %s, and none is recorded for %s, so scoot cannot tell which rows it already holds; %s",
			in.Pipeline, w.Column.Name, in.Target.Name, fullRefresh(in)).Block
	case !strings.EqualFold(was.Column, w.Column.Name) || was.Family != w.Family:
		return blocked(engine.BlockWatermarkChanged,
			"the watermark of %s is %s (%s), and the rows %s holds were loaded by %s (%s); %s",
			in.Pipeline, w.Column.Name, w.Family, in.Target.Name, was.Column, was.Family, fullRefresh(in)).Block
	}
	return nil
}

// decideWatermark adds the watermark to a decision that would run.
func decideWatermark(in Input, _ definition.Definition, d Decision) Decision {
	if in.Sweep && d.Block == nil && d.Skip == nil && (in.Strategy != project.StrategyMerge || in.Watermark == "" || in.FullRefresh) { // PROTOTYPE (#257)
		why := "is " + in.Strategy
		switch {
		case in.FullRefresh:
			why = "is asked for a full refresh, which reads every row already"
		case in.Strategy == project.StrategyMerge:
			why = "declares no watermark, so every run reads every row already"
		}
		return Decision{Block: blocked(engine.BlockSweep, "a sweep is for a merge with a watermark, and %s %s", in.Pipeline, why).Block, Changes: d.Changes}
	}
	if in.Watermark == "" || d.Block != nil || d.Skip != nil {
		return d
	}
	w, block := watermarkColumn(in)
	if block == nil && in.Strategy == project.StrategyMerge { // PROTOTYPE (#258)
		block = mergeWatermark(in, w, &d)
	}
	if block == nil && d.Action == engine.ActionInsert {
		if block = watermarkGuard(in, w); block == nil {
			was := in.Target.Watermark
			w.After = was.Value
			if was.Source != in.Source.Name || was.Reads != in.Reads {
				d.Warnings = append(d.Warnings, engine.Warning{Code: engine.WarnWatermarkSourceChanged, Message: fmt.Sprintf(
					"what %s reads has changed since its watermark was recorded (it read %s from %s); only rows whose %s is past the watermark are read, so a row the change brings in below it is never loaded",
					in.Pipeline, was.Reads, was.Source, w.Column.Name)})
			}
		}
	}
	if block != nil {
		return Decision{Block: block, Changes: d.Changes}
	}
	w.Sweep = in.Sweep && w.From != nil // with no start, every row is read already
	d.Watermark = w
	return d
}

// recordedWatermark keeps the state package's type out of Target's doc.
type recordedWatermark = state.Watermark
