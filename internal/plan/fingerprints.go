package plan

// PROTOTYPE (#260): throwaway. Whether recorded fingerprints can be used.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
)

// decideFingerprints says whether a run may leave unchanged groups alone.
// Any doubt has every group written, which is always right, and says why. No
// doubt stops a run.
func decideFingerprints(in Input, def definition.Definition, d Decision) Decision {
	if !in.Fingerprints || d.Block != nil || d.Skip != nil {
		return d
	}
	f := &engine.PlannedFingerprints{}
	d.Fingerprints = f
	was := in.Target.Fingerprints
	if was != nil {
		f.Recorded = was.Groups
	}
	if d.Action != engine.ActionReplaceGroups && d.Action != engine.ActionTruncateAndSwitch {
		f.All = true
		return d
	}
	doubt := false
	switch {
	case in.Target.FingerprintsProblem != "":
		f.Why, doubt = "the recorded fingerprints cannot be used: "+in.Target.FingerprintsProblem, true
	case was == nil:
		f.Why = "no fingerprints are recorded for the target"
	case (was.Hash == "") != (in.Strategy == project.StrategyGroupReplace):
		f.Why = "the recorded fingerprints are of another strategy"
	case !sameSet(was.Columns, def.Names()):
		added := slices.DeleteFunc(def.Names(), func(n string) bool {
			return slices.ContainsFunc(was.Columns, func(w string) bool { return strings.EqualFold(n, w) })
		})
		f.Why = "the columns changed (new: " + strings.Join(added, ", ") + ")"
	case in.Target.Rows != nil && *in.Target.Rows != was.TargetRows:
		f.Why, doubt = fmt.Sprintf("the target holds %d rows and held %d when scoot last loaded it, so something else has written to it", *in.Target.Rows, was.TargetRows), true
	default:
		return d
	}
	f.All = true
	if doubt {
		d.Warnings = append(d.Warnings, engine.Warning{Code: engine.WarnFingerprintsUnusable, Message: fmt.Sprintf(
			"%s writes everything it reads this time: %s", in.Pipeline, f.Why)})
	}
	return d
}
