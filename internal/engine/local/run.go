package local

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/pipelinerun"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/state"
)

// recordLimit bounds the state writes of a run that was cancelled. With the
// time a cancelled pipeline run takes to stop, it keeps Run's return within
// about 5 seconds of the cancellation when the server answers; whatever is
// not recorded by then stays running for the next run to mark interrupted.
const recordLimit = 1500 * time.Millisecond

// stopLimit is the limit of a stop as a whole, counted from the cancel
// (#511). Each piece of what a cancelled run still does has a limit of its
// own, and on a server that says nothing their sum passed 10 seconds, which
// is when Airflow and `docker stop` kill what they asked to stop. At the
// limit the run closes the connection under a rollback that was not
// answered, and gives up what is left: the drop of the load table and its
// own records, which a later run sees to.
//
// 7 seconds: past the 5.5 that the pieces come to when the server answers
// each at the last moment, so that no such stop loses its record to the
// limit, and 3 seconds short of the kill, for the process to end in.
const stopLimit = 7 * time.Second

// Run runs the selected pipelines against one environment, one at a time in
// name order. A failed pipeline run never stops the others.
//
// Cancelling the context is the only way to stop a run: the pipeline run in
// flight is stopped and recorded as interrupted, no further pipeline is
// started, and the run is recorded and returned as interrupted, with no
// error.
func (e *Engine) Run(ctx context.Context, req engine.RunRequest) (result engine.RunResult, err error) {
	// Nothing leaves the engine with a password in it.
	c := e.newCall()
	defer func() {
		r := c.redactor()
		result, err = engine.Redact(r, result), r.Error(err)
	}()
	// A run that panicked returns no result. A result with a run id beside
	// an error says the run has logged the error and its closing line
	// itself, and after a panic it has logged neither.
	defer func() {
		var engErr *engine.Error
		if errors.As(err, &engErr) && engErr.Code == engine.CodeInternal {
			result = engine.RunResult{}
		}
	}()
	defer c.recovered(&err)
	if err := ctx.Err(); err != nil {
		return engine.RunResult{}, err
	}

	// From its cancel on, the run has stopLimit for all it still does.
	ctx, unlimited := mssql.WithStopLimit(ctx, stopLimit)
	defer unlimited()

	// The run id exists before scoot connects to anything.
	began, now := time.Now(), e.now()
	runID, err := newRunID(began)
	if err != nil {
		return engine.RunResult{}, err
	}
	prep, err := e.prepare(c, req.ProjectDir, req.Environment, req.Select, req.Exclude, withSources)
	if err != nil {
		return engine.RunResult{}, err
	}
	if err := refuseOptions(engine.PlanRequest(req), prep); err != nil {
		return engine.RunResult{}, err
	}
	// Every statement of the run is a debug event.
	if c.enabled(engine.LevelDebug) {
		ctx = duck.WithTrace(ctx, func(statement string) {
			c.emit(engine.Event{Event: engine.EventLog, Level: engine.LevelDebug, RunID: &runID, Message: statement})
		})
	}
	p, envName, settings, pipelines, lookup := prep.project, prep.envName, prep.settings, prep.pipelines, prep.lookup

	result = engine.RunResult{
		RunID: runID, Project: p.File.Name, Environment: envName, FullRefresh: req.FullRefresh, Reread: req.Reread || req.RereadFrom != "",
		Sweep: req.Sweep, Pipelines: []engine.PipelineResult{},
	}
	if req.RunKey != "" {
		result.RunKey = &req.RunKey
	}
	if req.RereadFrom != "" {
		result.RereadFrom = &req.RereadFrom
	}
	for _, pipeline := range pipelines {
		result.Pipelines = append(result.Pipelines, engine.PipelineResult{
			Pipeline: pipeline.Name, Target: targetOf(pipeline, settings.Database).String(), Strategy: pipeline.File.Strategy,
			Key: append([]string{}, pipeline.File.Key...),
		})
	}
	// finish counts the pipelines, words the closing line and emits it.
	finish := func(outcome engine.Outcome, startedAt, finishedAt time.Time) {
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
		result.Outcome = outcome
		result.StartedAt, result.FinishedAt = rfc3339(startedAt), rfc3339(finishedAt)
		result.DurationMS = finishedAt.Sub(startedAt).Milliseconds()
		level := engine.LevelInfo
		switch outcome {
		case engine.OutcomeFailed:
			level = engine.LevelError
		case engine.OutcomeInterrupted:
			level = engine.LevelWarn
		}
		c.emit(engine.Event{
			Event: engine.EventRunFinished, Level: level, RunID: &runID,
			Outcome: &result.Outcome, DurationMS: &result.DurationMS, Counts: &result.Counts,
			Message: closingLine(result),
		})
	}
	// early is how the run ends when it cannot start: with the error, or,
	// when that came of the run being cancelled, as an interrupted run that
	// started no pipeline. Its record, if one was written, is left for the
	// next run to mark interrupted.
	early := func(err error) (engine.RunResult, error) {
		if ctx.Err() == nil {
			return engine.RunResult{}, err
		}
		finish(engine.OutcomeInterrupted, began, time.Now())
		return result, nil
	}

	db, instance, err := e.connect(ctx, prep)
	if err != nil {
		return early(err)
	}
	// What the run opened is closed when it ends, last opened first. A
	// cancelled run does not wait for that: closing a DuckDB whose
	// connections were cut off mid-statement has been seen to take tens of
	// seconds, and a cancelled run has about 5 to return in. Its run lock is
	// then released a moment after Run returns, or when the process ends.
	tidy := []func(){func() { db.Close() }}
	defer func() {
		closeAll := func() {
			for i := len(tidy) - 1; i >= 0; i-- {
				tidy[i]()
			}
		}
		if ctx.Err() != nil {
			go closeAll()
			return
		}
		closeAll()
	}()
	lockWait := prep.lockWait()
	st := &stateWriter{instance: instance, config: instanceConfig(prep.settings), lockWait: lockWait}
	tidy = append(tidy, st.close)

	migrating := time.Now()
	found, err := migrate(ctx, instance, lockWait)
	if err != nil {
		return early(err)
	}
	migratedIn := time.Since(migrating)

	// A row still running whose run lock is free belongs to a run that died
	// before recording its outcome: it is marked interrupted.
	marked, err := state.MarkDeadRunsInterrupted(ctx, st.records(), p.File.Name, envName)
	if err != nil {
		return early(unwritable(err, "could not mark the dead runs of %s in %s as interrupted", p.File.Name, envName))
	}

	// The run lock: taken in a transaction that does nothing else, and held
	// until the run is over. A run whose lock is free is a dead run.
	runLock, err := instance.Begin(ctx)
	if err != nil {
		return early(unwritable(err, "could not open the run lock's transaction"))
	}
	tidy = append(tidy, runLock.Rollback)
	if granted, err := runLock.Lock(ctx, state.RunLock(runID), 0); err != nil || !granted {
		return early(unwritable(err, "could not take the run lock"))
	}

	// What already succeeded under the run key is read once, before the run
	// records anything of its own.
	earlier, err := succeededUnder(ctx, st.records(), prep, req.RunKey)
	if err != nil {
		return early(err)
	}

	run := state.Run{
		ID: runID, Project: p.File.Name, Environment: envName, EngineVersion: e.version,
		Selectors: req.Select, Excludes: req.Exclude, FullRefresh: req.FullRefresh, Reread: result.Reread, Sweep: req.Sweep, RunKey: req.RunKey,
	}
	var startedAt time.Time
	err = st.write(ctx, func(instance mssql.Executor) (err error) {
		startedAt, err = state.StartRun(ctx, instance, run)
		return err
	}, "could not record the run in %s.runs", state.Schema)
	if err != nil {
		return early(err)
	}
	result.StartedAt = rfc3339(startedAt)
	c.emit(engine.Event{
		Event: engine.EventRunStarted, Level: engine.LevelInfo, RunID: &runID,
		Message: fmt.Sprintf("run %s started: project %s, environment %s, %s", runID, p.File.Name, envName, numtext.Count(len(pipelines), "pipeline")),
	})
	// A state schema that was missing, version 0, was created: nothing was
	// migrated.
	if found > 0 && found < state.Version {
		c.emit(engine.Event{
			Event: engine.EventLog, Level: engine.LevelInfo, RunID: &runID,
			Message: fmt.Sprintf("migrated the state schema from version %d to version %d in %s", found, state.Version, duration(migratedIn.Milliseconds())),
		})
	}
	if marked.Runs > 0 || marked.PipelineRuns > 0 {
		c.emit(engine.Event{
			Event: engine.EventLog, Level: engine.LevelWarn, RunID: &runID,
			Message: fmt.Sprintf("marked %s and %s as interrupted: their process ended without recording an outcome",
				numtext.Count(marked.Runs, "earlier run"), numtext.Count(marked.PipelineRuns, "pipeline run")),
		})
	}

	// Once the run is cancelled its records are written under a context of
	// their own, which lasts only as long as a cancelled run may take, and
	// not past the limit of the stop as a whole.
	var (
		recording context.Context
		release   = func() {}
	)
	defer func() { release() }()
	live := func() context.Context {
		if ctx.Err() == nil {
			return ctx
		}
		if recording == nil {
			recording, release = mssql.AfterStop(ctx, recordLimit)
		}
		return recording
	}
	// unrecorded says a record of the cancelled run could not be written.
	unrecorded := func(err error) {
		c.emit(engine.Event{
			Event: engine.EventLog, Level: engine.LevelWarn, RunID: &runID,
			Message: fmt.Sprintf("%v; the row stays running until the next run marks it interrupted", err),
		})
	}

	var stopped error
	// A login a source refuses is tried once in the run.
	refused := &pipelinerun.RefusedLogins{}
	for i, pipeline := range pipelines {
		// A cancelled run starts no further pipeline and writes no row for
		// one.
		if ctx.Err() != nil {
			break
		}
		// A run whose lock is gone would look dead to every other run.
		if err := runLock.Alive(ctx); err != nil {
			if ctx.Err() == nil {
				stopped = unwritable(err, "the run lock's connection is gone")
			}
			break
		}
		target := targetOf(pipeline, settings.Database)
		row := state.PipelineRun{
			RunID: runID, Pipeline: pipeline.Name, Target: target.String(),
			Strategy: pipeline.File.Strategy, GroupBy: declaredGroupBy(pipeline),
			Declaration: declarationOf(p, pipeline),
		}
		if skip := skipped(prep, pipeline, earlier); skip != nil {
			// The reason goes into the state row: redacted first.
			pr := engine.Redact(c.redactor(), result.Pipelines[i])
			outcome := engine.OutcomeSkipped
			pr.Outcome, pr.Skip = &outcome, engine.Redact(c.redactor(), skip)
			err := st.write(ctx, func(instance mssql.Executor) error {
				return state.SkipPipelineRun(ctx, instance, row, pr.Skip.Message)
			}, "could not record the skipped pipeline run of %s in %s.pipeline_runs", pipeline.Name, state.Schema)
			if err != nil {
				if ctx.Err() == nil {
					stopped = err
				}
				break
			}
			result.Pipelines[i] = pr
			c.emit(pipelineFinished(runID, pr, pipelinerun.Applied{}, 0))
			continue
		}
		err := st.write(ctx, func(instance mssql.Executor) error {
			return state.StartPipelineRun(ctx, instance, row)
		}, "could not record the pipeline run of %s in %s.pipeline_runs", pipeline.Name, state.Schema)
		if err != nil {
			if ctx.Err() == nil {
				stopped = err
			}
			break
		}
		name := pipeline.Name
		c.emit(engine.Event{
			Event: engine.EventPipelineStarted, Level: engine.LevelInfo, RunID: &runID, Pipeline: &name,
			Message: fmt.Sprintf("started: %s into %s", pipeline.File.Strategy, target),
		})
		started := time.Now()
		// With a run key, the pipeline run reads it again under its
		// target's lock: another run under the key may have loaded the
		// pipeline since this one started.
		var succeeded func(context.Context) (*plan.EarlierSuccess, error)
		if req.RunKey != "" {
			succeeded = func(ctx context.Context) (*plan.EarlierSuccess, error) {
				found, err := state.SucceededUnder(ctx, st.records(), p.File.Name, envName, req.RunKey)
				e, ok := found[pipeline.Name]
				if err != nil || !ok {
					return nil, err
				}
				return &plan.EarlierSuccess{RunKey: req.RunKey, RunID: e.RunID, At: e.At}, nil
			}
		}
		// The rows of an encrypted workbook are never written to disk: its
		// pipeline run has a DuckDB of its own, with no temp directory.
		into, limit := db, ""
		if pipeline.WorkbookPasswordVar() != "" {
			inMemory, err := startUpInMemory(ctx, e.opts)
			if err != nil {
				stopped = err
				break
			}
			into = inMemory
			if limit, err = inMemory.MemoryLimit(ctx); err != nil {
				limit = "DuckDB's"
			}
			c.emit(engine.Event{
				Event: engine.EventLog, Level: engine.LevelInfo, RunID: &runID, Pipeline: &name,
				Message: inMemoryOnly(ctx, inMemory, pipeline.Name),
			})
		}
		pr, applied := pipelinerun.Run(ctx, pipelinerun.Request{
			DB: into, Environment: st.instance, Project: p.File.Name, RunID: runID,
			Pipeline: pipeline, Source: p.Source(pipeline.File.Source), LookupEnv: lookup,
			Target: target, CreateSchemas: settings.CreateSchemas, FullRefresh: req.FullRefresh, Reread: req.Reread, RereadFrom: req.RereadFrom,
			Sweep: req.Sweep, LoadConnections: settings.LoadConnections,
			LockWait: lockWait,
			Name:     fmt.Sprintf("p%d", i), Emit: c.emit, ProgressEvery: e.progressEvery,
			Recorded: func(ctx context.Context, wait time.Duration) (string, error) {
				return st.recorded(ctx, runID, pipeline.Name, wait)
			},
			Succeeded:   succeeded,
			Refused:     refused,
			StagePoints: e.opts.StagePoints,
			Now:         now,
		})
		if into != db {
			into.Close()
			pr.Error = outOfMemory(pr.Error, pipeline.Name, limit)
		}
		// The failure's message goes into the state row: redacted first.
		pr = engine.Redact(c.redactor(), pr)
		stages := state.Stages{ExtractMS: pr.ExtractMS, CheckMS: pr.CheckMS, LoadMS: pr.LoadMS, ApplyMS: pr.ApplyMS}
		switch {
		case *pr.Outcome == engine.OutcomeInterrupted:
			// The control transaction has rolled back; the pipeline run is
			// marked by a statement of its own, in the time there is.
			rec := live()
			err := st.write(rec, func(instance mssql.Executor) error {
				return state.Interrupt(rec, instance, runID, pipeline.Name, stages)
			}, "could not record %s as interrupted in %s.pipeline_runs", pipeline.Name, state.Schema)
			if err != nil {
				unrecorded(err)
			}
		case pr.Error != nil && pr.Error.Code == engine.FailOutcomeUnknown:
			// The commit returned an error and the row could not be read:
			// it says running, or succeeded if the commit landed, and scoot
			// does not know which. It is left as it is.
		case pr.Error != nil:
			// The control transaction has rolled back; the failure is
			// recorded by a statement of its own.
			rec := live()
			err := st.write(rec, func(instance mssql.Executor) error {
				return state.Fail(rec, instance, runID, pipeline.Name, stages, *pr.Error)
			}, "could not record the failure of %s in %s.pipeline_runs", pipeline.Name, state.Schema)
			switch {
			case err == nil:
			case ctx.Err() != nil:
				unrecorded(err)
			default:
				stopped = err
			}
		case pr.Skip != nil:
			// Skipped once its target had been looked at: the row that
			// says it started now says why it went no further.
			rec := live()
			err := st.write(rec, func(instance mssql.Executor) error {
				return state.Skip(rec, instance, runID, pipeline.Name, pr.Skip.Message)
			}, "could not record the skipped pipeline run of %s in %s.pipeline_runs", pipeline.Name, state.Schema)
			switch {
			case err == nil:
			case ctx.Err() != nil:
				unrecorded(err)
			default:
				stopped = err
			}
		}
		// Every later pipeline would fail the same way, whether or not this
		// failure could be recorded.
		if pr.Error != nil && pr.Error.Code == engine.FailStateSchemaNewer && ctx.Err() == nil {
			stopped = engine.Errorf(engine.CodeStateSchemaNewer, "the run stopped at %s: %s", pipeline.Name, pr.Error.Message)
		}
		result.Pipelines[i] = pr
		c.emit(pipelineFinished(runID, pr, applied, time.Since(started)))
		if stopped != nil {
			break
		}
	}

	outcome := engine.OutcomeSucceeded
	for _, pr := range result.Pipelines {
		if pr.Outcome != nil && *pr.Outcome == engine.OutcomeFailed {
			outcome = engine.OutcomeFailed
		}
	}
	if stopped != nil {
		outcome = engine.OutcomeFailed
	}
	// A run cancelled before it recorded its outcome is interrupted, however
	// far it got.
	interrupted := ctx.Err() != nil
	if interrupted {
		outcome = engine.OutcomeInterrupted
	}
	var finishedAt time.Time
	rec := live()
	if stopped != nil {
		// The state schema is already known to be unwritable, or newer than
		// this engine: one try, on the connection scoot has, in case it is
		// another table that failed or changed.
		finishedAt, err = state.FinishRun(rec, st.records(), runID, outcome)
	} else {
		err = st.write(rec, func(instance mssql.Executor) (err error) {
			finishedAt, err = state.FinishRun(rec, instance, runID, outcome)
			return err
		}, "could not close the run's record in %s.runs", state.Schema)
		switch {
		case err == nil:
		case interrupted || ctx.Err() != nil:
			outcome = engine.OutcomeInterrupted
			unrecorded(err)
		default:
			stopped = err
		}
	}
	if err != nil {
		// SQL Server could not say when: this process's clock says how
		// long the run took.
		finishedAt = startedAt.Add(time.Since(began))
	}

	// The run's record is closed and says how long it took. Pruning is no
	// part of that, and nothing that becomes of it changes the outcome.
	if stopped == nil && ctx.Err() == nil && settings.RetentionDays > 0 {
		level, message := e.prune(ctx, st, p.File.Name, envName, settings.RetentionDays)
		if message != "" {
			c.emit(engine.Event{Event: engine.EventLog, Level: level, RunID: &runID, Message: message})
		}
	}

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
	finish(outcome, startedAt, finishedAt)
	if stopped != nil {
		return result, stopped
	}
	return result, nil
}

// refuseOptions refuses a sweep or a reread as a whole, before anything is
// connected to and before a run is recorded; it returns nil for what may start.
func refuseOptions(req engine.PlanRequest, prep *prepared) error {
	switch {
	case req.Sweep:
		return plan.RefuseSweep(req.FullRefresh, req.Reread, req.RereadFrom)
	case req.RereadFrom != "":
		return plan.RefuseRereadFrom(req.Reread, req.FullRefresh, prep.pipelines)
	case req.Reread:
		return plan.RefuseReread(req.FullRefresh, prep.pipelines)
	}
	return nil
}

// succeededUnder reads the pipelines that already succeeded under the run
// key in this project and environment; none when there is no key.
func succeededUnder(ctx context.Context, instance mssql.Executor, prep *prepared, runKey string) (map[string]plan.EarlierSuccess, error) {
	if runKey == "" {
		return nil, nil
	}
	found, err := state.SucceededUnder(ctx, instance, prep.project.File.Name, prep.envName, runKey)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, unreadable(prep.envName, err, "the earlier runs under the run key could not be read from %s", state.Schema)
	}
	earlier := map[string]plan.EarlierSuccess{}
	for pipeline, e := range found {
		earlier[pipeline] = plan.EarlierSuccess{RunKey: runKey, RunID: e.RunID, At: e.At}
	}
	return earlier, nil
}

// skipped is why a run skips a pipeline that already succeeded under its run
// key, or nil when it runs. The decision is the one plan shows.
func skipped(prep *prepared, pipeline *project.Pipeline, earlier map[string]plan.EarlierSuccess) *engine.Skip {
	e, found := earlier[pipeline.Name]
	if !found {
		return nil
	}
	d := plan.Decide(skipInput(prep, pipeline, e))
	if d.Skip == nil {
		return nil
	}
	return &engine.Skip{Code: d.Skip.Code, Message: d.Skip.Message}
}

// skipInput is what a decision about a pipeline that already succeeded under
// the run key is made from: nothing of its source or target is read.
func skipInput(prep *prepared, pipeline *project.Pipeline, e plan.EarlierSuccess) plan.Input {
	// With an earlier success Inspect reads nothing, so it cannot fail.
	facts, _ := pipelinerun.Inspect(context.Background(), pipelinerun.Subject{
		Project: prep.project.File.Name, Pipeline: pipeline, Source: prep.project.Source(pipeline.File.Source),
		Target: targetOf(pipeline, prep.settings.Database), CreateSchemas: prep.settings.CreateSchemas, Succeeded: &e,
	})
	return facts.Input
}

// stateWriter writes the run's records to the state schema. A write that
// fails is tried once more on a fresh connection to the environment, unless
// it waited too long for a lock. When it cannot be made the state schema is
// unwritable and the run stops.
type stateWriter struct {
	config mssql.Config
	// instance is the connection in use: the first one, or the latest
	// reconnect. Pipeline runs use it too.
	instance *mssql.Server
	// lockWait is the environment's lock wait.
	lockWait time.Duration
	// replaced are the connections before it. They stay open until the run
	// is over: the first one holds the run lock.
	replaced []*mssql.Server
}

// write runs one state write. The words say what could not be written.
func (w *stateWriter) write(ctx context.Context, do func(mssql.Executor) error, format string, args ...any) error {
	// A stopped run whose limit has come asks the server nothing more.
	if err := mssql.StopGaveUp(ctx); err != nil {
		return unwritable(err, format, args...)
	}
	first := do(w.records())
	if first == nil {
		return nil
	}
	// A fresh connection would only wait for the same lock again.
	if ctx.Err() != nil || mssql.LockTimedOut(first) {
		return unwritable(first, format, args...)
	}
	if _, err := w.reconnect(ctx); err != nil {
		return unwritable(first, format+", and reconnecting to the environment failed (%v)", append(args, err)...)
	}
	if err := do(w.records()); err != nil {
		return unwritable(err, format+", on a fresh connection either", args...)
	}
	return nil
}

// records is the connection in use, for a statement on scoot's records.
func (w *stateWriter) records() mssql.Executor { return state.WithLockWait(w.instance, w.lockWait) }

// recorded reads a pipeline run's recorded outcome on a fresh connection to
// the environment: the one it was written on may be the one that failed.
// The fresh connection is the one in use from then on.
func (w *stateWriter) recorded(ctx context.Context, runID, pipeline string, wait time.Duration) (string, error) {
	fresh, err := w.reconnect(ctx)
	if err != nil {
		return "", fmt.Errorf("reconnecting to the environment failed: %w", err)
	}
	return state.RecordedOutcome(ctx, fresh, runID, pipeline, wait)
}

// reconnect opens a fresh connection to the environment and makes it the
// one in use. The one before it stays open: see replaced.
func (w *stateWriter) reconnect(ctx context.Context) (*mssql.Server, error) {
	fresh, err := mssql.Connect(ctx, w.config)
	if err != nil {
		return nil, err
	}
	w.replaced = append(w.replaced, w.instance)
	w.instance = fresh
	return fresh, nil
}

func (w *stateWriter) close() {
	w.instance.Close()
	for _, old := range w.replaced {
		old.Close()
	}
}

// prepared is what an operation on a project's pipelines works from: the valid
// project, the chosen environment with its connection values resolved, and
// the selected pipelines in name order.
type prepared struct {
	project   *project.Project
	envName   string
	settings  project.ResolvedEnvironment
	pipelines []*project.Pipeline
	lookup    project.Lookup
	// sources says the operation reads the selected pipelines' sources, as
	// plan and run do and status does not.
	sources bool
}

// lockWait is how long the environment has scoot wait for another session.
func (p *prepared) lockWait() time.Duration {
	return time.Duration(p.settings.LockWaitSeconds) * time.Second
}

// Whether an operation reads the selected pipelines' sources.
const (
	withSources    = true
	withoutSources = false
)

// prepare does everything an operation does before connecting: the same
// validation as validate, the engine version, the environment, the
// selection, and the variables of the chosen environment and, when the
// operation reads sources, of the sources the selected pipelines use, and
// no others. From the moment the project is read, c redacts the values of
// its secrets.
func (e *Engine) prepare(c *call, projectDir, environment string, selectors, excludes []string, sources bool) (*prepared, error) {
	return e.prepareWith(c, projectDir, environment, func(p *project.Project) ([]*project.Pipeline, error) { return p.Select(selectors, excludes) }, sources)
}

// prepareWith is prepare with a selection of the operation's own.
func (e *Engine) prepareWith(c *call, projectDir, environment string, selection func(*project.Project) ([]*project.Pipeline, error), sources bool) (*prepared, error) {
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
	pipelines, err := selection(p)
	if err != nil {
		return nil, err
	}

	// The sources the selected pipelines use, each once, when they are read.
	var used []*project.Source
	needed := env.NeededEnvVars(lookup)
	for _, pipeline := range pipelines {
		if src := p.Source(pipeline.File.Source); sources && src != nil && !slices.Contains(used, src) {
			used = append(used, src)
		}
		if sources {
			// A selected pipeline's own secret, the password of an encrypted
			// workbook, is refused unset here, before anything is read.
			needed = append(needed, pipeline.EnvVars()...)
		}
	}
	for _, src := range used {
		needed = append(needed, src.NeededEnvVars(lookup)...)
	}
	if err := missingVariables(e.opts, needed); err != nil {
		return nil, err
	}
	settings, problems := env.Resolve(lookup)
	// The sources the selected pipelines use are read now too: a value that
	// cannot be read is a problem of the project, not a source that is down.
	for _, src := range used {
		problems = append(problems, src.ResolveProblems(lookup)...)
	}
	if len(problems) == 0 {
		// Only now is a default database given by a variable known.
		problems = p.SharedTargets(env, settings.Database)
	}
	if len(problems) > 0 {
		return nil, invalidProject(problems)
	}
	return &prepared{project: p, envName: envName, settings: settings, pipelines: pipelines, lookup: lookup, sources: sources}, nil
}

// connect opens the call's DuckDB and connects to the environment's
// instance. The caller closes both.
func (e *Engine) connect(ctx context.Context, prep *prepared) (*duck.DB, *mssql.Server, error) {
	db, err := startUp(ctx, e.opts)
	if err != nil {
		return nil, nil, err
	}
	instance, err := mssql.Connect(ctx, instanceConfig(prep.settings))
	if err != nil {
		db.Close()
		return nil, nil, engine.Errorf(engine.CodeEnvironmentUnreachable, "the environment %s could not be connected to: %v", prep.envName, err)
	}
	return db, instance, nil
}

func instanceConfig(s project.ResolvedEnvironment) mssql.Config {
	return mssql.Config{
		Host: s.Host, Port: s.Port, Database: s.Database,
		Authentication: s.Authentication, User: s.User, Password: s.Password,
		TrustServerCertificate: s.TrustServerCertificate, HostNameInCertificate: s.HostNameInCertificate,
		Encrypt: s.Encrypt, Certificate: s.Certificate, ServerCertificate: s.ServerCertificate, TLSMin: s.TLSMin,
	}
}

// migrate creates or migrates the state schema, in one transaction that
// waits at most lockWait for a lock. It gives the version it found, as
// state.Migrate does.
func migrate(ctx context.Context, instance *mssql.Server, lockWait time.Duration) (found int64, err error) {
	tx, err := instance.Begin(ctx)
	if err != nil {
		return 0, unwritable(err, "could not open a transaction to migrate the state schema")
	}
	defer tx.Rollback()
	if found, err = state.Migrate(ctx, tx, lockWait); err != nil {
		var engErr *engine.Error
		if errors.As(err, &engErr) {
			return 0, err
		}
		return 0, unwritable(err, "could not create or migrate the state schema, and nothing was changed")
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, unwritable(err, "could not commit the state schema's migration")
	}
	return found, nil
}

func unwritable(err error, format string, args ...any) error {
	msg := fmt.Sprintf(format, args...)
	if err != nil {
		msg += ": " + err.Error()
	}
	return engine.Errorf(engine.CodeStateUnwritable, "%s", msg)
}

func invalidProject(problems []engine.Problem) error {
	return &engine.Error{
		Code:     engine.CodeInvalidProject,
		Message:  fmt.Sprintf("the project is not valid: %s", numtext.Count(len(problems), "problem")),
		Problems: problems,
	}
}

// engineMatches refuses to run a project written for another engine version,
// naming both. A dev build compares nothing.
func (e *Engine) engineMatches(p *project.Project) error {
	if _, differs := p.EngineProblem(e.version); !differs {
		return nil
	}
	return engine.Errorf(engine.CodeEngineVersionMismatch, "%s", engine.VersionsDiffer(p.File.Engine, "engine "+e.version))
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

// declarationOf is what a pipeline run records of its pipeline: the
// fingerprint of its declaration and the source it reads.
func declarationOf(p *project.Project, pipeline *project.Pipeline) state.Declaration {
	d := state.Declaration{
		Fingerprint: pipeline.DeclarationFingerprint(),
		Source:      pipeline.File.Source, SourceKind: p.Source(pipeline.File.Source).Type,
	}
	switch {
	case pipeline.ReadsFiles():
		// It has no source object, and is never recorded as a query.
		d.FilePattern = pipeline.File.Files
	case pipeline.ReadsQuery():
		d.SourceObject = state.SourceObjectQuery
	case pipeline.File.Table != "":
		d.SourceObject = pipeline.File.Table
	default:
		panic(fmt.Sprintf("local: the pipeline %s gives neither a table nor a query", pipeline.Name))
	}
	return d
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
