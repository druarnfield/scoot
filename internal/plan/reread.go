package plan

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/project"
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
	return "run with --reread, which passes over that record, reads every row again, discards nothing and records what the next run needs"
}

// reread fills Decision.Reread once it is decided what the run does.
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
