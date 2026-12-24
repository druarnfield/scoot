package local

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/state"
)

// pruneLimit is how long a run may prune. What is left waits for the next
// run.
const pruneLimit = 60 * time.Second

// errPruning says another run holds the prune lock.
var errPruning = errors.New("another run is pruning")

// prune deletes what the run record holds of the project in the environment
// from before the retention period, and gives the line that says how it went,
// empty when there was nothing to do. A failure is a warning: the run is over
// and recorded, and the next one tries again.
func (e *Engine) prune(ctx context.Context, st *stateWriter, project, environment string, days int) (engine.Level, string) {
	limited, cancel := context.WithTimeout(ctx, e.pruneFor)
	defer cancel()
	pruned, err := pruneRunRecord(limited, st, project, environment, days)

	did := ""
	if pruned != (state.Pruned{}) {
		did = fmt.Sprintf("pruned %s and %s from more than %s ago",
			numtext.Count(pruned.PipelineRuns, "pipeline run"), numtext.Count(pruned.Runs, "run"), numtext.Count(days, "day"))
	}
	// Whatever a statement said when it was cut off, this is why.
	why := ""
	switch {
	case err == nil:
		return engine.LevelInfo, did
	case errors.Is(err, errPruning):
		return engine.LevelInfo, "this run did not prune, because another run was pruning in the same database: a later run will"
	case ctx.Err() != nil:
		why = "pruning stopped because the run was cancelled"
	case limited.Err() != nil:
		why = fmt.Sprintf("pruning stopped after %s", numtext.Count(int64(e.pruneFor/time.Second), "second"))
	default:
		message := fmt.Sprintf("could not prune what is older than the retention period of %s, which changes nothing else about this run: %v", numtext.Count(days, "day"), err)
		if did != "" {
			message += "; before that scoot " + did
		}
		return engine.LevelWarn, message
	}
	if did != "" {
		why = did + "; " + why
	}
	return engine.LevelInfo, why + "; the next run prunes the rest"
}

// pruneRunRecord prunes until nothing is left to prune, and counts what it
// deleted, also when it returns an error: errPruning when another run is at
// it, and it then prunes nothing.
func pruneRunRecord(ctx context.Context, st *stateWriter, project, environment string, days int) (total state.Pruned, err error) {
	// The lock is held in a transaction that does nothing else.
	alone, err := st.instance.Begin(ctx)
	if err != nil {
		return total, err
	}
	defer alone.Rollback()
	granted, err := alone.Lock(ctx, state.PruneLock, 0)
	if err != nil {
		return total, err
	}
	if !granted {
		return total, errPruning
	}
	for {
		batches, more, err := state.FindPrunable(ctx, st.instance, project, environment, days)
		if err != nil {
			return total, err
		}
		before := total
		for _, batch := range batches {
			pruned, err := pruneOne(ctx, st, batch)
			if err != nil {
				return total, err
			}
			total.Runs += pruned.Runs
			total.PipelineRuns += pruned.PipelineRuns
		}
		// Rows found again after they were deleted would be found for ever.
		if !more || total == before {
			return total, nil
		}
	}
}

// pruneOne deletes one batch in a transaction of its own.
func pruneOne(ctx context.Context, st *stateWriter, batch state.PruneBatch) (state.Pruned, error) {
	tx, err := st.instance.Begin(ctx)
	if err != nil {
		return state.Pruned{}, err
	}
	defer tx.Rollback()
	pruned, err := state.Prune(ctx, tx, batch)
	if err != nil {
		return state.Pruned{}, err
	}
	return pruned, tx.Commit(ctx)
}
