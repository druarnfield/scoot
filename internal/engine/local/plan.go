package local

import (
	"context"
	"fmt"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/pipelinerun"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/state"
)

// Plan says what a run would do to each selected pipeline's target, from
// metadata only: the source's column metadata, the live target and the
// state schema's record of it. It reads no source row and never writes. An
// SSAS source gives column metadata only at the head of a statement's
// response, so the pipeline's statement is sent, with the first chunk value
// if it is chunked, and its rows left unread. Its values statement, if it has
// one, is run to its end first, because its rows are the chunk values; they
// are the only source rows read.
// Each pipeline is decided by the function a run decides with.
func (e *Engine) Plan(ctx context.Context, req engine.PlanRequest) (result engine.PlanResult, err error) {
	// Nothing leaves the engine with a password in it.
	c := e.newCall()
	defer func() {
		r := c.redactor()
		result, err = engine.Redact(r, result), r.Error(err)
	}()
	defer cancelled(ctx, &result, &err)
	defer c.recovered(&err)
	if err := ctx.Err(); err != nil {
		return engine.PlanResult{}, err
	}
	prep, err := e.prepare(c, req.ProjectDir, req.Environment, req.Select, req.Exclude, withSources)
	if err != nil {
		return engine.PlanResult{}, err
	}
	if err := refuseOptions(req, prep); err != nil {
		return engine.PlanResult{}, err
	}
	db, instance, err := e.connect(ctx, prep)
	if err != nil {
		return engine.PlanResult{}, err
	}
	defer db.Close()
	defer instance.Close()

	records := state.WithLockWait(instance, prep.lockWait())
	// A missing state schema holds no records; plan never creates or
	// migrates one.
	version, stateExists, err := state.ReadVersion(ctx, records)
	switch {
	case err != nil:
		return engine.PlanResult{}, unreadable(prep.envName, err, "the state schema's version could not be read")
	case version > state.Version:
		return engine.PlanResult{}, state.Newer(version)
	case stateExists && version < state.Version:
		return engine.PlanResult{}, state.Older(version)
	}

	// A missing state schema holds no earlier run: a run key skips nothing.
	var earlier map[string]plan.EarlierSuccess
	if stateExists {
		if earlier, err = succeededUnder(ctx, records, prep, req.RunKey); err != nil {
			return engine.PlanResult{}, err
		}
	}

	// Each source is tried once, however many pipelines read it: one that
	// cannot be reached blocks its pipelines and the rest are planned, and a
	// refused login is one bad login. A connection serves the pipelines of
	// its source one after another for as long as it can; one that is spent
	// is replaced for the next.
	type attempt struct {
		conn        *extract.Connection
		unreachable string
	}
	sources := map[string]attempt{}
	defer func() {
		for _, source := range sources {
			source.conn.Close()
		}
	}()
	var inputs []plan.Input
	now := e.now()
	for _, pipeline := range prep.pipelines {
		// A pipeline the run would skip is not looked at, and its source is
		// not tried for it.
		if e, found := earlier[pipeline.Name]; found {
			inputs = append(inputs, skipInput(prep, pipeline, e))
			continue
		}
		src := prep.project.Source(pipeline.File.Source)
		source, tried := sources[src.Name]
		if !tried || source.conn != nil && source.conn.Spent() {
			// What the connection before it still holds is released here.
			source.conn.Close()
			source = attempt{}
			source.conn, err = extract.Connect(ctx, db, src, prep.lookup, extract.ConnectOptions{})
			if err != nil {
				source.unreachable = err.Error()
			}
			sources[src.Name] = source
		}
		if err := ctx.Err(); err != nil {
			return engine.PlanResult{}, err
		}
		target := targetOf(pipeline, prep.settings.Database)
		facts, err := pipelinerun.Inspect(ctx, pipelinerun.Subject{
			Environment: instance, LockWait: prep.lockWait(), Project: prep.project.File.Name, StateSchemaExists: stateExists,
			Pipeline: pipeline, Source: src, Connection: source.conn, Unreachable: source.unreachable,
			Target: target, CreateSchemas: prep.settings.CreateSchemas, FullRefresh: req.FullRefresh, Reread: req.Reread, RereadFrom: req.RereadFrom,
			Sweep: req.Sweep, ColumnsOnly: true, Now: now,
		})
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return engine.PlanResult{}, ctxErr
			}
			return engine.PlanResult{}, unreadable(prep.envName, err, "what is at %s could not be read", target)
		}
		inputs = append(inputs, facts.Input)
		if facts.LoginRefused != "" {
			// Asked for a new connection in place of a lost one: the
			// pipelines after this one do not ask again.
			source.conn.Close()
			sources[src.Name] = attempt{unreachable: facts.LoginRefused}
		}
	}

	return plan.Result(plan.Header{
		Project: prep.project.File.Name, Environment: prep.envName,
		FullRefresh: req.FullRefresh, Reread: req.Reread, RereadFrom: req.RereadFrom, Sweep: req.Sweep, RunKey: req.RunKey, StateSchemaExists: stateExists,
	}, inputs), nil
}

// unreadable is the engine error for an environment that connected and then
// could not be read from.
func unreadable(envName string, err error, format string, args ...any) error {
	return engine.Errorf(engine.CodeEnvironmentUnreachable, "the environment %s could not be read: %s: %v", envName, fmt.Sprintf(format, args...), err)
}
