package plan

import (
	"fmt"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
)

// Sweep is what a sweep that was asked for does to one pipeline.
type Sweep struct {
	// Compares says the run compares the key and the watermark column of every
	// source row with the target before its ordinary read, and reads again the
	// rows below the start of that read that are missing or different.
	Compares bool
	// NoEffect is why the sweep has no effect on the pipeline, which then runs
	// as on any run; empty when it compares.
	NoEffect string
}

// Result is the sweep as a plan's result says it.
func (s *Sweep) Result() *engine.PlanSweep {
	if s == nil {
		return nil
	}
	out := &engine.PlanSweep{Compares: s.Compares}
	if !s.Compares {
		out.NoEffect = &s.NoEffect
	}
	return out
}

// Says is what a run says of the sweep of a pipeline before it reads a row.
func (s *Sweep) Says(in Input, w *Watermark) string {
	if !s.Compares {
		return fmt.Sprintf("--sweep has no effect on %s: %s", in.Pipeline, s.NoEffect)
	}
	return fmt.Sprintf("sweeps: compares the key and %s of every row of %s with %s, and reads again those below the start of the read that are missing or differ",
		w.Column.Name, in.Source.Object, in.Target.Name)
}

// RefuseSweep is why a run asked for a sweep is refused as a whole, before it
// starts and before anything is recorded; nil when it may start. A sweep
// discards nothing, so it cannot go with a full refresh, and beside a reread
// its comparison would be wasted. rereadFrom is empty when no value was given.
func RefuseSweep(fullRefresh, reread bool, rereadFrom string) error {
	refused := func(other, why string) error {
		return engine.Errorf(engine.CodeSweepRefused, "--sweep and %s do not go together: %s; give one of them", other, why)
	}
	switch {
	case fullRefresh:
		return refused("--full-refresh", "a sweep discards nothing, and a full refresh discards the rows of every target")
	case reread:
		return refused("--reread", "a reread reads every row, so there is nothing to compare first")
	case rereadFrom != "":
		return refused("--reread-from", "a sweep finds by itself which rows to read again, and a reread from a value reads every row from that value on")
	}
	return nil
}

// sweep fills Decision.Sweep once it is decided what the run does. What can
// be swept is a merge that declares a watermark, which the project's files
// say; this engine compares one that reads a table and keeps every row of a
// key. A run of such a pipeline that reads every row anyway has nothing to
// compare. No pipeline is blocked because of a sweep: where it has no effect
// the pipeline runs as on any run. RefuseSweep has let the run through, so it
// is no full refresh and no reread.
func (d *Decision) sweep(in Input) {
	if !in.Sweep || d.Block != nil || d.Skip != nil {
		return
	}
	noEffect := func(format string, args ...any) {
		d.Sweep = &Sweep{NoEffect: fmt.Sprintf(format, args...)}
	}
	w := d.Watermark
	switch {
	case in.Strategy == project.StrategyFull:
		noEffect("%s is a full pipeline, and each of its runs reads every row", in.Pipeline)
	case in.Strategy != project.StrategyMerge:
		noEffect("%s is %s, which has no key and no watermark to compare its rows by", in.Pipeline, strategyWords[in.Strategy])
	case w == nil && in.Source.Type == project.SourceSSAS:
		noEffect("%s reads an SSAS source, where no pipeline can declare a watermark, and each of its runs reads every row", in.Pipeline)
	case w == nil:
		noEffect("%s declares no watermark, and each of its runs reads every row", in.Pipeline)
	case in.Source.Query:
		noEffect("%s reads %s, and a sweep compares only a pipeline that reads a table", in.Pipeline, in.Source.Object)
	case in.Newest:
		noEffect("%s declares duplicate_keys: newest, and a sweep does not compare such a pipeline: a range it reads again could bring back an older version of a row", in.Pipeline)
	case d.FirstRun:
		noEffect("this is the first run into %s, which reads every row", in.Target.Name)
	case w.From == nil:
		noEffect("%s, so this run reads every row", d.readsAll)
	default:
		d.Sweep = &Sweep{Compares: true}
	}
}
