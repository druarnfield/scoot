package local

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/state"
)

// Status reads each selected pipeline's latest pipeline run from the state
// schema, with its last success, or one run's, or lists the recent runs, or
// shows one pipeline's history. It never writes: a running row whose run lock
// is free is shown interrupted, as the next run will mark it, and left as it
// is. A missing state schema holds no records.
func (e *Engine) Status(ctx context.Context, req engine.StatusRequest) (result engine.StatusResult, err error) {
	// Nothing leaves the engine with a password in it.
	c := e.newCall()
	defer func() {
		r := c.redactor()
		result, err = engine.Redact(r, result), r.Error(err)
	}()
	defer cancelled(ctx, &result, &err)
	defer c.recovered(&err)
	if err := ctx.Err(); err != nil {
		return engine.StatusResult{}, err
	}
	prep, err := e.prepareWith(c, req.ProjectDir, req.Environment, func(p *project.Project) ([]*project.Pipeline, error) {
		if req.History != "" {
			// The pipeline may have left the project, and been its last.
			return p.Pipelines, nil
		}
		return p.Select(req.Select, req.Exclude)
	}, withoutSources)
	if err != nil {
		return engine.StatusResult{}, err
	}
	db, instance, err := e.connect(ctx, prep)
	if err != nil {
		return engine.StatusResult{}, err
	}
	defer db.Close()
	defer instance.Close()

	records := state.WithLockWait(instance, prep.lockWait())
	version, stateExists, err := state.ReadVersion(ctx, records)
	switch {
	case err != nil:
		return engine.StatusResult{}, unreadable(prep.envName, err, "the state schema's version could not be read")
	case version > state.Version:
		return engine.StatusResult{}, state.Newer(version)
	case stateExists && version < state.Version:
		return engine.StatusResult{}, state.Older(version)
	}
	projectName := prep.project.File.Name
	result = engine.StatusResult{
		Project: projectName, Environment: prep.envName, StateSchemaExists: stateExists,
		Pipelines: []engine.PipelineStatus{}, Runs: []engine.ListedRun{},
	}

	limit := req.Limit
	if limit == 0 {
		limit = engine.DefaultStatusLimit
	}
	if req.Runs {
		if stateExists {
			if result.Runs, err = recentRuns(ctx, records, projectName, prep.envName, limit); err != nil {
				return engine.StatusResult{}, err
			}
		}
		return result, nil
	}

	if req.History != "" {
		if result.History, err = onePipeline(ctx, records, prep, stateExists, req.History, limit); err != nil {
			return engine.StatusResult{}, err
		}
		return result, nil
	}

	if req.RunID != "" {
		unknown := func(why string) error {
			return engine.Errorf(engine.CodeUnknownRun, "there is no run %s of the project %s in the environment %s%s", req.RunID, projectName, prep.envName, why)
		}
		if !stateExists {
			return engine.StatusResult{}, unknown(fmt.Sprintf(": there is no state schema %s, which the first run creates", state.Schema))
		}
		run, recorded, err := state.ReadRun(ctx, records, projectName, prep.envName, req.RunID)
		if err != nil {
			return engine.StatusResult{}, unreadable(prep.envName, err, "the run %s could not be read", req.RunID)
		}
		if run == nil {
			return engine.StatusResult{}, unknown("")
		}
		result.Run = &engine.StatusRun{
			RunID: run.RunID, Outcome: engine.Outcome(run.Outcome), RunKey: run.RunKey,
			Select: run.Selectors, Exclude: run.Excludes,
			StartedAt: rfc3339(run.StartedAt), FinishedAt: optionalRFC3339(run.FinishedAt),
			EngineVersion: run.EngineVersion, FullRefresh: run.FullRefresh, Reread: run.Reread, Sweep: run.Sweep, InvokedBy: run.InvokedBy,
		}
		// --select and --exclude filter the run's pipelines too; a
		// pipeline no longer in the project is shown unless they are given.
		filtered := len(req.Select) > 0 || len(req.Exclude) > 0
		for _, rec := range recorded {
			if filtered && !slices.ContainsFunc(prep.pipelines, func(p *project.Pipeline) bool { return p.Name == rec.Pipeline }) {
				continue
			}
			result.Pipelines = append(result.Pipelines, pipelineStatus(rec.Pipeline, rec.Target, &rec))
		}
		return result, nil
	}

	var latest map[string]state.Recorded
	if stateExists {
		if latest, err = state.Latest(ctx, records, projectName, prep.envName); err != nil {
			return engine.StatusResult{}, unreadable(prep.envName, err, "the pipeline runs could not be read")
		}
	}
	for _, pipeline := range prep.pipelines {
		var rec *state.Recorded
		if found, ok := latest[pipeline.Name]; ok {
			rec = &found
		}
		result.Pipelines = append(result.Pipelines, pipelineStatus(pipeline.Name, targetOf(pipeline, prep.settings.Database).String(), rec))
	}
	return result, nil
}

// pipelineStatus is a pipeline's entry: from its recorded pipeline run, or
// never run when there is none.
func pipelineStatus(pipeline, target string, rec *state.Recorded) engine.PipelineStatus {
	if rec == nil {
		return engine.PipelineStatus{Pipeline: pipeline, Target: target, RecordedValues: engine.RecordedValues{GroupBy: []string{}, NotRecorded: []string{}}}
	}
	outcome := engine.Outcome(rec.Outcome)
	runID, started := rec.RunID, rfc3339(rec.StartedAt)
	s := engine.PipelineStatus{
		Pipeline: pipeline, Target: rec.Target, Outcome: &outcome, RunID: &runID, StartedAt: &started,
		RowsExtracted: rec.RowsExtracted, RowsInserted: rec.RowsInserted, RowsDeleted: rec.RowsDeleted, GroupsReplaced: rec.GroupsReplaced,
		Error: rec.Error, LastSuccessAt: optionalRFC3339(rec.LastSuccessAt),
		RecordedValues: rec.RecordedValues,
	}
	if rec.FinishedAt != nil {
		ms := rec.FinishedAt.Sub(rec.StartedAt).Milliseconds()
		s.DurationMS = &ms
	}
	return s
}

func optionalRFC3339(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := rfc3339(*t)
	return &s
}
