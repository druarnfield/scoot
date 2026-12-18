package local

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/pipelinerun"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/state"
)

// Run runs the selected pipelines against one environment, one at a time in
// name order. A failed pipeline run never stops the others.
func (e *Engine) Run(ctx context.Context, req engine.RunRequest) (result engine.RunResult, err error) {
	// Nothing leaves the engine with a password in it.
	c := e.newCall()
	defer func() {
		r := c.redactor()
		result, err = engine.Redact(r, result), r.Error(err)
	}()
	defer c.recovered(&err)
	if err := ctx.Err(); err != nil {
		return engine.RunResult{}, err
	}

	// The run id exists before scoot connects to anything.
	runID, err := newRunID(time.Now())
	if err != nil {
		return engine.RunResult{}, err
	}
	job, err := e.prepare(c, req.ProjectDir, req.Environment, req.Select, req.Exclude)
	if err != nil {
		return engine.RunResult{}, err
	}
	// Every statement of the run is a debug event.
	if c.enabled(engine.LevelDebug) {
		ctx = mssql.WithTrace(ctx, func(statement string) {
			c.emit(engine.Event{Event: engine.EventLog, Level: engine.LevelDebug, RunID: &runID, Message: statement})
		})
	}
	p, envName, settings, pipelines, lookup := job.project, job.envName, job.settings, job.pipelines, job.lookup
	db, instance, err := e.connect(ctx, job)
	if err != nil {
		return engine.RunResult{}, err
	}
	defer db.Close()
	st := &stateWriter{db: db, instance: instance, config: instanceConfig(job.settings)}
	defer st.close()

	if err := migrate(ctx, instance); err != nil {
		return engine.RunResult{}, err
	}

	// The run lock: taken in a transaction that does nothing else, and held
	// until the run is over. A run whose lock is free is a dead run.
	runLock, err := instance.Begin(ctx)
	if err != nil {
		return engine.RunResult{}, unwritable(err, "could not open the run lock's transaction")
	}
	defer runLock.Rollback()
	if granted, err := runLock.Lock(ctx, state.RunLock(runID), 0); err != nil || !granted {
		return engine.RunResult{}, unwritable(err, "could not take the run lock")
	}

	// What already succeeded under the run key is read once, before the run
	// records anything of its own.
	earlier, err := succeededUnder(ctx, instance, job, req.RunKey)
	if err != nil {
		return engine.RunResult{}, err
	}

	run := state.Run{
		ID: runID, Project: p.File.Name, Environment: envName, EngineVersion: e.version,
		Selectors: req.Select, Excludes: req.Exclude, FullRefresh: req.FullRefresh, RunKey: req.RunKey,
	}
	began := time.Now()
	var startedAt time.Time
	err = st.write(ctx, func(instance *mssql.Server) (err error) {
		startedAt, err = state.StartRun(ctx, instance, run)
		return err
	}, "could not record the run in %s.runs", state.Schema)
	if err != nil {
		return engine.RunResult{}, err
	}

	result = engine.RunResult{
		RunID: runID, Project: p.File.Name, Environment: envName, FullRefresh: req.FullRefresh,
		StartedAt: rfc3339(startedAt), Pipelines: []engine.PipelineResult{},
	}
	if req.RunKey != "" {
		result.RunKey = &req.RunKey
	}
	for _, pipeline := range pipelines {
		result.Pipelines = append(result.Pipelines, engine.PipelineResult{
			Pipeline: pipeline.Name, Target: targetOf(pipeline, settings.Database).String(), Strategy: pipeline.File.Strategy,
		})
	}
	c.emit(engine.Event{
		Event: engine.EventRunStarted, Level: engine.LevelInfo, RunID: &runID,
		Message: fmt.Sprintf("run %s started: project %s, environment %s, %s", runID, p.File.Name, envName, count(len(pipelines), "pipeline")),
	})

	var stopped error
	for i, pipeline := range pipelines {
		// A run whose lock is gone would look dead to every other run.
		if err := runLock.Alive(ctx); err != nil {
			stopped = unwritable(err, "the run lock's connection is gone")
			break
		}
		target := targetOf(pipeline, settings.Database)
		if skip := skipped(job, pipeline, earlier); skip != nil {
			// The reason goes into the state row: redacted first.
			pr := engine.Redact(c.redactor(), result.Pipelines[i])
			outcome := engine.OutcomeSkipped
			pr.Outcome, pr.Skip = &outcome, engine.Redact(c.redactor(), skip)
			err := st.write(ctx, func(instance *mssql.Server) error {
				return state.SkipPipelineRun(ctx, instance, state.PipelineRun{
					RunID: runID, Pipeline: pipeline.Name, Project: p.File.Name, Target: target.String(),
					Strategy: pipeline.File.Strategy, GroupBy: declaredGroupBy(pipeline),
				}, pr.Skip.Message)
			}, "could not record the skipped pipeline run of %s in %s.pipeline_runs", pipeline.Name, state.Schema)
			if err != nil {
				stopped = err
				break
			}
			result.Pipelines[i] = pr
			c.emit(pipelineFinished(runID, pr, pipelinerun.Applied{}, 0))
			continue
		}
		err := st.write(ctx, func(instance *mssql.Server) error {
			return state.StartPipelineRun(ctx, instance, state.PipelineRun{
				RunID: runID, Pipeline: pipeline.Name, Project: p.File.Name, Target: target.String(),
				Strategy: pipeline.File.Strategy, GroupBy: declaredGroupBy(pipeline),
			})
		}, "could not record the pipeline run of %s in %s.pipeline_runs", pipeline.Name, state.Schema)
		if err != nil {
			stopped = err
			break
		}
		name := pipeline.Name
		c.emit(engine.Event{
			Event: engine.EventPipelineStarted, Level: engine.LevelInfo, RunID: &runID, Pipeline: &name,
			Message: fmt.Sprintf("started: %s into %s", pipeline.File.Strategy, target),
		})
		started := time.Now()
		pr, applied := pipelinerun.Run(ctx, pipelinerun.Request{
			DB: db, Environment: st.instance, Project: p.File.Name, RunID: runID,
			Pipeline: pipeline, Source: p.Source(pipeline.File.Source), LookupEnv: lookup,
			Target: target, CreateSchemas: settings.CreateSchemas, FullRefresh: req.FullRefresh,
			LoadConnections: settings.LoadConnections,
			LockWait:        time.Duration(settings.LockWaitSeconds) * time.Second,
			Name:            fmt.Sprintf("p%d", i), Emit: c.emit, ProgressEvery: e.progressEvery,
		})
		// The failure's message goes into the state row: redacted first.
		pr = engine.Redact(c.redactor(), pr)
		if pr.Error != nil {
			// The control transaction has rolled back; the failure is
			// recorded by a statement of its own.
			stopped = st.write(ctx, func(instance *mssql.Server) error {
				return state.Fail(ctx, instance, runID, pipeline.Name,
					state.Stages{ExtractMS: pr.ExtractMS, CheckMS: pr.CheckMS, LoadMS: pr.LoadMS, ApplyMS: pr.ApplyMS},
					pr.Error.SQLErrorNumber, pr.Error.Message)
			}, "could not record the failure of %s in %s.pipeline_runs", pipeline.Name, state.Schema)
		}
		if pr.Skip != nil {
			// Skipped once its target had been looked at: the row that
			// says it started now says why it went no further.
			stopped = st.write(ctx, func(instance *mssql.Server) error {
				return state.Skip(ctx, instance, runID, pipeline.Name, pr.Skip.Message)
			}, "could not record the skipped pipeline run of %s in %s.pipeline_runs", pipeline.Name, state.Schema)
		}
		result.Pipelines[i] = pr
		c.emit(pipelineFinished(runID, pr, applied, time.Since(started)))
		if stopped != nil {
			break
		}
	}

	for _, pr := range result.Pipelines {
		switch {
		case pr.Outcome == nil:
			result.Counts.NotStarted++
		case *pr.Outcome == engine.OutcomeSucceeded:
			result.Counts.Succeeded++
		case *pr.Outcome == engine.OutcomeFailed:
			result.Counts.Failed++
		case *pr.Outcome == engine.OutcomeSkipped:
			result.Counts.Skipped++
		case *pr.Outcome == engine.OutcomeInterrupted:
			result.Counts.Interrupted++
		}
	}
	result.Outcome = engine.OutcomeSucceeded
	if result.Counts.Failed > 0 || stopped != nil {
		result.Outcome = engine.OutcomeFailed
	}
	var finishedAt time.Time
	if stopped != nil {
		// The state schema is already known to be unwritable: one try, on
		// the connection scoot has, in case it was one table that failed.
		finishedAt, err = state.FinishRun(ctx, st.instance, runID, result.Outcome)
	} else {
		err = st.write(ctx, func(instance *mssql.Server) (err error) {
			finishedAt, err = state.FinishRun(ctx, instance, runID, result.Outcome)
			return err
		}, "could not close the run's record in %s.runs", state.Schema)
		stopped = err
	}
	if err != nil {
		// SQL Server could not say when: this process's clock says how
		// long the run took.
		finishedAt = startedAt.Add(time.Since(began))
	}
	result.FinishedAt = rfc3339(finishedAt)
	result.DurationMS = finishedAt.Sub(startedAt).Milliseconds()

	// A run that stopped early says why before its last lines; the caller
	// gets the same error with the result so far.
	if stopped != nil {
		c.emit(engine.Event{Event: engine.EventLog, Level: engine.LevelError, RunID: &runID, Message: stopped.Error()})
	}
	// The recap: each failed pipeline on one line with its error, so the end
	// of a long log says what to look at.
	for _, pr := range result.Pipelines {
		if pr.Error != nil {
			c.emit(recap(runID, pr))
		}
	}
	level := engine.LevelInfo
	if result.Outcome != engine.OutcomeSucceeded {
		level = engine.LevelError
	}
	c.emit(engine.Event{
		Event: engine.EventRunFinished, Level: level, RunID: &runID,
		Outcome: &result.Outcome, DurationMS: &result.DurationMS, Counts: &result.Counts,
		Message: closingLine(result),
	})
	if stopped != nil {
		return result, stopped
	}
	return result, nil
}

// succeededUnder reads the pipelines that already succeeded under the run
// key in this project and environment; none when there is no key.
func succeededUnder(ctx context.Context, instance mssql.Runner, j *job, runKey string) (map[string]plan.EarlierSuccess, error) {
	if runKey == "" {
		return nil, nil
	}
	found, err := state.SucceededUnder(ctx, instance, j.project.File.Name, j.envName, runKey)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, unreadable(j.envName, err, "the earlier runs under the run key could not be read from %s", state.Schema)
	}
	earlier := map[string]plan.EarlierSuccess{}
	for pipeline, e := range found {
		earlier[pipeline] = plan.EarlierSuccess{RunKey: runKey, RunID: e.RunID, At: e.At}
	}
	return earlier, nil
}

// skipped is why a run skips a pipeline that already succeeded under its run
// key, or nil when it runs. The decision is the one plan shows.
func skipped(j *job, pipeline *project.Pipeline, earlier map[string]plan.EarlierSuccess) *engine.Skip {
	e, found := earlier[pipeline.Name]
	if !found {
		return nil
	}
	d := plan.Decide(skipInput(j, pipeline, e))
	if d.Skip == nil {
		return nil
	}
	return &engine.Skip{Code: d.Skip.Code, Message: d.Skip.Message}
}

// skipInput is what a decision about a pipeline that already succeeded under
// the run key is made from: nothing of its source or target is read.
func skipInput(j *job, pipeline *project.Pipeline, e plan.EarlierSuccess) plan.Input {
	// With an earlier success Inspect reads nothing, so it cannot fail.
	facts, _ := pipelinerun.Inspect(context.Background(), pipelinerun.Subject{
		Project: j.project.File.Name, Pipeline: pipeline, Source: j.project.Source(pipeline.File.Source),
		Target: targetOf(pipeline, j.settings.Database), CreateSchemas: j.settings.CreateSchemas, Succeeded: &e,
	})
	return facts.Input
}

// stateWriter writes the run's records to the state schema. A write that
// fails is tried once more on a fresh connection to the environment; when
// that fails too the state schema is unwritable and the run stops.
type stateWriter struct {
	db     *duck.DB
	config mssql.Config
	// instance is the connection in use: the first one, or the latest
	// reconnect. Pipeline runs use it too.
	instance *mssql.Server
	// replaced are the connections before it. They stay open until the run
	// is over: the first one holds the run lock.
	replaced []*mssql.Server
}

// write runs one state write. The words say what could not be written.
func (w *stateWriter) write(ctx context.Context, do func(*mssql.Server) error, format string, args ...any) error {
	first := do(w.instance)
	if first == nil {
		return nil
	}
	if ctx.Err() != nil {
		return unwritable(first, format, args...)
	}
	fresh, err := mssql.Connect(ctx, w.db, fmt.Sprintf("environment_r%d", len(w.replaced)+1), w.config)
	if err != nil {
		return unwritable(first, format+", and reconnecting to the environment failed (%v)", append(args, err)...)
	}
	w.replaced = append(w.replaced, w.instance)
	w.instance = fresh
	if err := do(fresh); err != nil {
		return unwritable(err, format+", on a fresh connection either", args...)
	}
	return nil
}

func (w *stateWriter) close() {
	w.instance.Close()
	for _, old := range w.replaced {
		old.Close()
	}
}

// job is what an operation on a project's pipelines works from: the valid
// project, the chosen environment with its connection values resolved, and
// the selected pipelines in name order.
type job struct {
	project   *project.Project
	envName   string
	settings  project.ResolvedEnvironment
	pipelines []*project.Pipeline
	lookup    project.Lookup
}

// prepare does everything plan and run do before connecting: the same
// validation as validate, the engine version, the environment, the
// selection, and the variables of the chosen environment and of the sources
// the selected pipelines use, and no others. From the moment the project is
// read, c redacts the values of its password variables.
func (e *Engine) prepare(c *call, projectDir, environment string, selectors, excludes []string) (*job, error) {
	loaded, err := project.Load(projectDir)
	if err != nil {
		return nil, err
	}
	if len(loaded.Problems) > 0 {
		return nil, invalidProject(loaded.Problems)
	}
	p := loaded.Project
	lookup := e.lookup()
	c.setRedactor(p, lookup)
	if err := e.engineMatches(p); err != nil {
		return nil, err
	}
	envName, env, err := p.Environment(environment)
	if err != nil {
		return nil, err
	}
	pipelines, err := p.Select(selectors, excludes)
	if err != nil {
		return nil, err
	}

	needed := env.EnvVars()
	for _, pipeline := range pipelines {
		if src := p.Source(pipeline.File.Source); src != nil {
			needed = append(needed, src.EnvVars()...)
		}
	}
	if missing := project.MissingEnvVars(lookup, needed); len(missing) > 0 {
		noun := "the environment variable"
		if len(missing) > 1 {
			noun = "the environment variables"
		}
		return nil, &engine.Error{
			Code:     engine.CodeMissingEnvVar,
			Message:  fmt.Sprintf("%s %s must be set and not empty", noun, strings.Join(missing, ", ")),
			Problems: []engine.Problem{},
		}
	}
	settings, problems := env.Resolve(lookup)
	if len(problems) > 0 {
		return nil, invalidProject(problems)
	}
	return &job{project: p, envName: envName, settings: settings, pipelines: pipelines, lookup: lookup}, nil
}

// connect opens the call's DuckDB, with the source extensions the selected
// pipelines need, and connects to the environment's instance. The caller
// closes both.
func (e *Engine) connect(ctx context.Context, j *job) (*duck.DB, *mssql.Server, error) {
	var sourceExtensions []string
	for _, pipeline := range j.pipelines {
		if src := j.project.Source(pipeline.File.Source); src != nil && src.Type == project.SourceOracle && !slices.Contains(sourceExtensions, "oracle_scanner") {
			sourceExtensions = append(sourceExtensions, "oracle_scanner")
		}
	}
	db, err := startUp(ctx, e.opts, sourceExtensions...)
	if err != nil {
		return nil, nil, err
	}
	instance, err := mssql.Connect(ctx, db, "environment", instanceConfig(j.settings))
	if err != nil {
		db.Close()
		return nil, nil, &engine.Error{
			Code:     engine.CodeEnvironmentUnreachable,
			Message:  fmt.Sprintf("the environment %s could not be connected to: %v", j.envName, err),
			Problems: []engine.Problem{},
		}
	}
	return db, instance, nil
}

func instanceConfig(s project.ResolvedEnvironment) mssql.Config {
	return mssql.Config{
		Host: s.Host, Port: s.Port, Database: s.Database, User: s.User, Password: s.Password,
		TrustServerCertificate: s.TrustServerCertificate, HostNameInCertificate: s.HostNameInCertificate,
	}
}

// migrate creates or migrates the state schema, in one transaction.
func migrate(ctx context.Context, instance *mssql.Server) error {
	tx, err := instance.Begin(ctx)
	if err != nil {
		return unwritable(err, "could not open a transaction to migrate the state schema")
	}
	defer tx.Rollback()
	if err := state.Migrate(ctx, tx); err != nil {
		var engErr *engine.Error
		if errors.As(err, &engErr) {
			return err
		}
		return unwritable(err, "could not create or migrate the state schema")
	}
	if err := tx.Commit(ctx); err != nil {
		return unwritable(err, "could not commit the state schema's migration")
	}
	return nil
}

func unwritable(err error, format string, args ...any) error {
	msg := fmt.Sprintf(format, args...)
	if err != nil {
		msg += ": " + err.Error()
	}
	return &engine.Error{Code: engine.CodeStateUnwritable, Message: msg, Problems: []engine.Problem{}}
}

func invalidProject(problems []engine.Problem) error {
	return &engine.Error{
		Code:     engine.CodeInvalidProject,
		Message:  fmt.Sprintf("the project is not valid: %s", count(len(problems), "problem")),
		Problems: problems,
	}
}

// engineMatches refuses to run a project written for another engine version,
// naming both. A dev build compares nothing.
func (e *Engine) engineMatches(p *project.Project) error {
	if _, differs := p.EngineProblem(e.version); !differs {
		return nil
	}
	return &engine.Error{
		Code: engine.CodeEngineVersionMismatch,
		Message: fmt.Sprintf("the project is written for engine %s and this is engine %s; they must be equal exactly",
			p.File.Engine, e.version),
		Problems: []engine.Problem{},
	}
}

func (e *Engine) lookup() project.Lookup {
	if e.opts.LookupEnv == nil {
		return func(string) (string, bool) { return "", false }
	}
	return e.opts.LookupEnv
}

// targetOf is a pipeline's target with the environment's default database
// filled in for a two-part name.
func targetOf(pipeline *project.Pipeline, defaultDatabase string) definition.Table {
	// The project is valid, so the target parses.
	t, _ := project.ParseTarget(pipeline.File.Target)
	if t.Database == "" {
		t.Database = defaultDatabase
	}
	return definition.Table{Database: t.Database, Schema: t.Schema, Name: t.Table}
}

// declaredGroupBy is the grouping columns as the pipeline declares them, or
// nil when its strategy has none.
func declaredGroupBy(pipeline *project.Pipeline) []string {
	if pipeline.File.Strategy != project.StrategyGroupReplace {
		return nil
	}
	return append([]string{}, pipeline.File.GroupBy...)
}

// newRunID makes a version 7 UUID: 48 bits of Unix milliseconds, then
// random bits, so run ids sort by when they were made.
func newRunID(now time.Time) (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[6:]); err != nil {
		return "", fmt.Errorf("make a run id: %w", err)
	}
	ms := uint64(now.UnixMilli())
	b[0], b[1], b[2], b[3], b[4], b[5] = byte(ms>>40), byte(ms>>32), byte(ms>>24), byte(ms>>16), byte(ms>>8), byte(ms)
	b[6] = b[6]&0x0f | 0x70 // version 7
	b[8] = b[8]&0x3f | 0x80 // the RFC 9562 variant
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}

func rfc3339(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z07:00") }
