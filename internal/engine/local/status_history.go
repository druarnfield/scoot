package local

import (
	"context"
	"fmt"
	"slices"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/state"
)

// history is Status's view of one pipeline: its newest pipeline runs in the
// environment, at most limit of them or the default number when limit is
// zero, and the definition history of its target. The pipeline is one of the
// project's, or one that has left it and still has records.
func history(ctx context.Context, instance *mssql.Server, prep *prepared, stateExists bool, name string, limit int) (*engine.PipelineHistory, error) {
	if limit == 0 {
		limit = engine.DefaultStatusLimit
	}
	h := &engine.PipelineHistory{Pipeline: name, PipelineRuns: []engine.PipelineStatus{}, DefinitionHistory: []engine.DefinitionEntry{}}
	if i := slices.IndexFunc(prep.project.Pipelines, func(p *project.Pipeline) bool { return p.Name == name }); i >= 0 {
		h.InProject = true
		h.Target = targetOf(prep.project.Pipelines[i], prep.settings.Database).String()
	}

	var recorded state.History
	if stateExists {
		var err error
		if recorded, err = state.ReadHistory(ctx, instance, prep.project.File.Name, prep.envName, name, limit); err != nil {
			return nil, unreadable(prep.envName, err, "the pipeline runs of %s could not be read", name)
		}
	}
	if len(recorded.PipelineRuns) == 0 && !h.InProject {
		why := ""
		if !stateExists {
			why = fmt.Sprintf(": there is no state schema %s, which the first run creates", state.Schema)
		}
		return nil, engine.Errorf(engine.CodeUnknownPipeline, "there is no pipeline %q: the project %s has no file for it, and the environment %s has no record of it%s",
			name, prep.project.File.Name, prep.envName, why)
	}
	if len(recorded.PipelineRuns) > 0 {
		h.Target = recorded.PipelineRuns[0].Target
	}
	if stateExists {
		// The history is the target's: a renamed pipeline that has not run yet
		// finds what it had under its old name.
		entries, err := state.ReadDefinitionHistory(ctx, instance, prep.project.File.Name, h.Target, 0)
		if err != nil {
			return nil, unreadable(prep.envName, err, "the definition history of %s could not be read", h.Target)
		}
		h.DefinitionHistory = definitionHistory(entries)
	}
	for _, rec := range recorded.PipelineRuns {
		h.PipelineRuns = append(h.PipelineRuns, pipelineStatus(rec.Pipeline, rec.Target, &rec))
	}
	if recorded.FirstFailure != nil {
		h.Failure = failureOf(recorded.LastSuccess, recorded.FirstFailure)
	}
	return h, nil
}

// failureOf is the first failure after the last success, which is nil when
// none is recorded, and whether the declaration changed between them.
func failureOf(success, failure *state.Recorded) *engine.HistoryFailure {
	of := func(rec *state.Recorded) engine.HistoryPoint {
		return engine.HistoryPoint{RunID: rec.RunID, StartedAt: rfc3339(rec.StartedAt)}
	}
	f := &engine.HistoryFailure{FirstFailure: of(failure), NotRecorded: []string{}}
	if success == nil {
		return f
	}
	last := of(success)
	f.LastSuccess = &last
	if success.DeclarationFingerprint == nil || failure.DeclarationFingerprint == nil {
		f.NotRecorded = append(f.NotRecorded, "declaration_changed")
		return f
	}
	changed := *success.DeclarationFingerprint != *failure.DeclarationFingerprint
	f.DeclarationChanged = &changed
	return f
}
