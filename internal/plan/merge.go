package plan

// PROTOTYPE (#258): throwaway. What a decision says of merge.

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// invalidKey blocks a merge pipeline whose key cannot be matched.
func invalidKey(in Input, def definition.Definition) Decision {
	if in.Strategy != project.StrategyMerge {
		return Decision{}
	}
	var problems []string
	for _, written := range in.Key {
		switch at := def.Find(written); {
		case at < 0:
			problems = append(problems, "column "+written+" is not in the extract of "+in.Source.Object)
		case def.Columns[at].Max():
			problems = append(problems, fmt.Sprintf("column %s lands as %s, and a max type cannot be matched", def.Columns[at].Name, def.Columns[at].Type))
		}
	}
	if problems == nil {
		return Decision{}
	}
	return blocked(engine.BlockInvalidKey, "the key of %s cannot be used: %s", in.Pipeline, strings.Join(problems, "; "))
}

// mergeWatermark says where a merge starts to read. Unlike append it is never
// stopped by a watermark that is missing or unfit: reading every row again
// loads none twice, so it reads them all, says why, and records a new one.
func mergeWatermark(in Input, w *Watermark, d *Decision) *Block {
	length, number, _ := project.ParseOverlap(in.Overlap)
	switch w.Overlap = in.Overlap; {
	case in.Overlap == "":
	case w.Family == source.WatermarkNumber && number == "", w.Family == source.WatermarkDatetime && number != "", w.Family == source.WatermarkRowversion:
		return blocked(engine.BlockInvalidWatermark,
			"the overlap of %s is %s, and its watermark %s is a %s: a number takes a number, a date a length of time, and a rowversion no overlap",
			in.Pipeline, in.Overlap, w.Column.Name, w.Family).Block
	}
	if d.Action != engine.ActionMerge {
		return nil
	}
	was, why := in.Target.Watermark, ""
	switch {
	case in.Target.WatermarkProblem != "":
		why = "the watermark recorded for " + in.Target.Name + " cannot be used: " + in.Target.WatermarkProblem
	case was == nil:
		why = "no watermark is recorded for " + in.Target.Name
	case !strings.EqualFold(was.Column, w.Column.Name) || was.Family != w.Family:
		why = fmt.Sprintf("the watermark is now %s (%s) and was %s (%s)", w.Column.Name, w.Family, was.Column, was.Family)
	default:
		var added []string
		for _, c := range d.Changes {
			if c.Change == engine.ChangeColumnAdded {
				added = append(added, c.Column)
			}
		}
		if added != nil {
			why = "the rows " + in.Target.Name + " holds have no value in the new " + strings.Join(added, ", ")
		}
	}
	if why != "" {
		d.Warnings = append(d.Warnings, engine.Warning{Code: engine.WarnReadsEverything, Message: why +
			": this run reads every row of the source and merges them, which loads none twice and leaves rows deleted at the source"})
		return nil
	}
	if was.Value == nil {
		return nil
	}
	from, err := source.Less(w.Family, *was.Value, length, number)
	if err != nil {
		return blocked(engine.BlockWatermarkUnusable, "the overlap of %s cannot be taken from its watermark: %v", in.Pipeline, err).Block
	}
	w.After, w.From = was.Value, &from
	if was.Source != in.Source.Name || was.Reads != in.Reads {
		d.Warnings = append(d.Warnings, engine.Warning{Code: engine.WarnWatermarkSourceChanged, Message: fmt.Sprintf(
			"what %s reads has changed since its watermark was recorded (it read %s from %s); only rows whose %s is at or past %s are read, so a row the change brings in below it is not loaded until it next changes",
			in.Pipeline, was.Reads, was.Source, w.Column.Name, from)})
	}
	return nil
}
