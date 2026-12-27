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

// onePipeline is Status's view of one pipeline: its newest pipeline runs in the
// environment, at most limit of them, and the definition history and load
// state of its target. The pipeline is one of the project's, or one that has
// left it and still has records.
func onePipeline(ctx context.Context, records mssql.Executor, prep *prepared, stateExists bool, name string, limit int) (*engine.PipelineHistory, error) {
	h := &engine.PipelineHistory{Pipeline: name, PipelineRuns: []engine.PipelineStatus{}, DefinitionHistory: []engine.DefinitionEntry{}}
	if i := slices.IndexFunc(prep.project.Pipelines, func(p *project.Pipeline) bool { return p.Name == name }); i >= 0 {
		h.InProject = true
		h.Target = targetOf(prep.project.Pipelines[i], prep.settings.Database).String()
	}

	var recorded state.PipelineRuns
	if stateExists {
		var err error
		if recorded, err = state.ReadPipelineRuns(ctx, records, prep.project.File.Name, prep.envName, name, limit); err != nil {
			return nil, unreadable(prep.envName, err, "the pipeline runs of %s could not be read", name)
		}
	}
	if len(recorded.Newest) == 0 && !h.InProject {
		why := ""
		if !stateExists {
			why = fmt.Sprintf(": there is no state schema %s, which the first run creates", state.Schema)
		}
		return nil, engine.Errorf(engine.CodeUnknownPipeline, "there is no pipeline %q: the project %s has no file for it, and the environment %s has no record of it%s",
			name, prep.project.File.Name, prep.envName, why)
	}
	if len(recorded.Newest) > 0 {
		h.Target = recorded.Newest[0].Target
	}
	if stateExists {
		// The history is the target's: a renamed pipeline that has not run yet
		// finds what it had under its old name.
		entries, err := state.ReadDefinitionHistory(ctx, records, prep.project.File.Name, h.Target, 0)
		if err != nil {
			return nil, unreadable(prep.envName, err, "the definition history of %s could not be read", h.Target)
		}
		h.DefinitionHistory = definitionHistory(entries)

		loaded, err := state.ReadLoaded(ctx, records, prep.project.File.Name, h.Target)
		if err != nil {
			return nil, unreadable(prep.envName, err, "the load state of %s could not be read", h.Target)
		}
		h.LoadState, h.LoadedFiles = loadState(loaded), loadedFiles(loaded)
	}
	for _, rec := range recorded.Newest {
		h.PipelineRuns = append(h.PipelineRuns, pipelineStatus(rec.Pipeline, rec.Target, &rec))
	}
	if recorded.FirstFailure != nil {
		h.Failure = failureOf(recorded.LastSuccess, recorded.FirstFailure)
	}
	return h, nil
}

// loadState is the load state as status shows it: nil when nothing is recorded.
func loadState(l state.Loaded) *engine.LoadState {
	if len(l.Key) == 0 && l.Watermark == nil && l.Damage == "" && !l.Held {
		return nil
	}
	s := &engine.LoadState{Key: append([]string{}, l.Key...), BeingWritten: l.Held}
	if w := l.Watermark; w != nil {
		s.Watermark = &engine.RecordedWatermark{Column: w.Column, Value: w.Value, RunID: w.RunID, WrittenAt: rfc3339(w.WrittenAt)}
	}
	if l.Damage != "" {
		s.Damaged = &l.Damage
	}
	return s
}

// loadedFiles is the list of loaded files as status sums it up: nil when the
// target has none, or it was not read.
func loadedFiles(l state.Loaded) *engine.LoadedFilesSummary {
	if l.List == nil {
		return nil
	}
	s := &engine.LoadedFilesSummary{Files: l.List.Files, Accepted: l.List.Accepted}
	if f := l.List.Newest; f != nil {
		s.Newest = &engine.NewestLoadedFile{FileName: f.Name, LoadedAt: rfc3339(f.LoadedAt)}
		if f.RunID != "" {
			s.Newest.RunID = &f.RunID
		}
	}
	return s
}

// failureOf is the first failure after the last success, which is nil when
// none is recorded, and whether the declaration changed between them.
func failureOf(success, failure *state.Recorded) *engine.FailingSince {
	of := func(rec *state.Recorded) engine.PipelineRunRef {
		return engine.PipelineRunRef{RunID: rec.RunID, StartedAt: rfc3339(rec.StartedAt)}
	}
	f := &engine.FailingSince{FirstFailure: of(failure), NotRecorded: []string{}}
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
