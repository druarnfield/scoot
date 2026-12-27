package plan

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// RefuseReread is why a run asked for a reread is refused as a whole, before
// it starts and before anything is recorded; nil when it may start. A reread
// discards nothing, so it cannot go with a full refresh, and under append it
// would load every row a second time.
func RefuseReread(fullRefresh bool, selected []*project.Pipeline) error {
	if fullRefresh {
		return engine.Errorf(engine.CodeRereadRefused,
			"--reread and --full-refresh do not go together: a reread discards nothing, and a full refresh discards the rows of every target; give one of them")
	}
	var appends []string
	for _, p := range selected {
		if p.File.Strategy == project.StrategyAppend {
			appends = append(appends, p.Name)
		}
	}
	switch len(appends) {
	case 0:
		return nil
	case 1:
		return engine.Errorf(engine.CodeRereadRefused,
			"--reread was refused and nothing was run: %s is an append pipeline, and reading its rows again would load them twice; leave it out with --exclude", appends[0])
	}
	return engine.Errorf(engine.CodeRereadRefused,
		"--reread was refused and nothing was run: %s are append pipelines, and reading their rows again would load them twice; leave them out with --exclude",
		strings.Join(appends, ", "))
}

// strategyWords are what a message calls a pipeline of each strategy that has
// no watermark to give a value of.
var strategyWords = map[string]string{
	project.StrategyFull:         "a full pipeline",
	project.StrategyGroupReplace: inPlaceStrategies[project.StrategyGroupReplace].words,
	project.StrategyAppend:       inPlaceStrategies[project.StrategyAppend].words,
}

// RefuseRereadFrom is RefuseReread for a reread from a value: the value is one
// of a watermark column, and so of one merge pipeline that declares one.
// reread says that a reread of every row was asked for too.
func RefuseRereadFrom(reread, fullRefresh bool, selected []*project.Pipeline) error {
	refused := func(format string, args ...any) error {
		return engine.Errorf(engine.CodeRereadRefused, format, args...)
	}
	switch {
	case fullRefresh:
		return refused("--reread-from and --full-refresh do not go together: a reread discards nothing, and a full refresh discards the rows of every target; give one of them")
	case reread:
		return refused("--reread and --reread-from do not go together: the first reads every row, and the second only those from a value on; give one of them")
	case len(selected) != 1:
		names := make([]string, len(selected))
		for i, p := range selected {
			names[i] = p.Name
		}
		return refused("--reread-from was refused and nothing was run: its value is of one pipeline's watermark column, and %d are selected (%s); name the one pipeline with --select",
			len(selected), strings.Join(names, ", "))
	}
	p := selected[0]
	switch {
	case p.File.Strategy != project.StrategyMerge:
		return refused("--reread-from was refused and nothing was run: %s is %s, and only a merge has a watermark column to read from; run it without --reread-from", p.Name, strategyWords[p.File.Strategy])
	case p.ReadsFiles():
		return refused("--reread-from was refused and nothing was run: %s reads data files, and its watermark is only the age of a row, so no read starts at a value of it; run it with --reread, which reads every matching file, or without the option", p.Name)
	case p.File.Watermark == "":
		return refused("--reread-from was refused and nothing was run: %s declares no watermark, so there is no column to read from and each of its runs reads every row; run it without --reread-from", p.Name)
	}
	return nil
}

// rereadFrom has the read start at the value a reread was given, in place of
// where startAt has it start, or blocks the pipeline where that would leave
// rows unread and nothing would say so. everything is why every row would be
// read without it, where that is not a first run.
func (d *Decision) rereadFrom(in Input, w *Watermark, everything string) {
	refuse := func(format string, args ...any) {
		*d = Decision{Changes: d.Changes, Block: &Block{Code: engine.BlockRereadRefused,
			Message: fmt.Sprintf("--reread-from %s was refused: ", in.RereadFrom) + fmt.Sprintf(format, args...)}}
	}
	if w.From == nil {
		if d.FirstRun {
			everything = "this is the first run into " + in.Target.Name
		}
		refuse("%s, so a run reads every row; one from a value on would record a new watermark and hide that the rows before it were never read; run without --reread-from", everything)
		return
	}
	starts := cut(in.Source, *w.Start())
	shown := numtext.Watermark(starts)
	value, fits := source.GivenValue(w.Column, w.Family, in.RereadFrom)
	switch {
	case !fits:
		refuse("%s is %s; give %s that it can hold, such as %s, where a run starts without the option",
			w.Column.Name, w.SourceType, source.GivenForm(w.Column, w.Family), shown)
		return
	case source.Past(w.Family, value, starts):
		where := "where a run starts without the option"
		if w.Overlap != (source.Overlap{}) {
			where += fmt.Sprintf(" (the watermark %s less %s)", numtext.Watermark(*w.Record.Value), w.Overlap)
		}
		refuse("%s is past %s, %s, and the rows between would be skipped; give %s or a value before it",
			numtext.Watermark(value), shown, where, shown)
		return
	}
	w.Reason, w.From = engine.ReadReread, &value
	if !source.Past(w.Family, starts, value) {
		d.Reread = fmt.Sprintf("--reread-from has no effect on what %s reads: a run starts at %s without it", in.Pipeline, shown)
		return
	}
	d.Reread = fmt.Sprintf("this run reads %s again from %s on, and would have started at %s; a row it reads again replaces itself",
		in.Source.Object, numtext.Watermark(value), shown)
}

// passesOverDamage says the run is a reread that damaged load state does not
// stop: one that reads every row and loads none twice.
func passesOverDamage(in Input) bool { return in.Reread && in.Strategy != project.StrategyAppend }

// damaged says what of the target's load state cannot be read.
func damaged(in Input) string {
	return fmt.Sprintf("the load state recorded for %s is damaged: %s", in.Target.Name, in.Target.LoadStateDamage)
}

// repair is the way out of damaged load state. An append has no other than a
// full refresh: read again, its rows would be loaded twice.
func repair(in Input) string {
	if in.Strategy == project.StrategyAppend {
		return fullRefresh(in)
	}
	every := "every row"
	if in.Source.readsFiles() {
		every = "every matching file"
	}
	return "run with --reread, which passes over that record, reads " + every + " again, discards nothing and records what the next run needs"
}

// reread fills Decision.Reread once it is decided what the run does. For a
// reread from a value rereadFrom has.
func (d *Decision) reread(in Input) {
	if !in.Reread || d.Block != nil || d.Skip != nil {
		return
	}
	noEffect := func(why string) {
		d.Reread = fmt.Sprintf("--reread has no effect on what %s reads: %s", in.Pipeline, why)
	}
	switch w := d.Watermark; {
	case d.FirstRun:
		noEffect("this is the first run into " + in.Target.Name + ", which reads every row")
	case in.Strategy == project.StrategyFull:
		noEffect(in.Pipeline + " is a full pipeline, and each of its runs reads every row")
	case d.ReadsNothing:
		why := "there is no data file to read"
		if in.Target.LoadStateDamage != "" {
			why += "; " + damaged(in) + ", and stays so until a run reads one"
		}
		noEffect(why)
	case in.Source.readsFiles() && in.Target.LoadStateDamage != "":
		d.Reread = damaged(in) + "; " + in.rereadFiles(d.Files) + ", and the run writes that record anew"
	case in.Source.readsFiles():
		d.Reread = in.rereadFiles(d.Files)
	case in.Target.LoadStateDamage != "":
		d.Reread = damaged(in) + "; this run passes over it, reads every row and clears it"
	case in.Strategy == project.StrategyGroupReplace:
		noEffect(in.Pipeline + " is a group replace pipeline, and each of its runs reads every row of " + in.Source.Object)
	case w == nil:
		noEffect(in.Pipeline + " declares no watermark, and each of its runs reads every row")
	case w.Reason == engine.ReadReread:
		d.Reread = fmt.Sprintf("this run reads every row of %s again, and not from the recorded watermark %s on; a row it reads again replaces itself",
			in.Source.Object, numtext.Watermark(*in.Target.Watermark.Value))
	default:
		noEffect(d.readsAll + ", so this run reads every row without it")
	}
}
