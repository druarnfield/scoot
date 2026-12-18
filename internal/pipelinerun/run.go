package pipelinerun

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/state"
)

// Request is everything one pipeline run needs.
type Request struct {
	// DB is the run's DuckDB, where the extract is staged.
	DB *duck.DB
	// Environment is the instance the target is on.
	Environment *mssql.Server
	// Project is the project's name and RunID the run's id: together with
	// the pipeline's name they find the pipeline run's row, which the caller
	// has already inserted.
	Project string
	RunID   string
	// Pipeline is the pipeline and Source the source it reads.
	Pipeline *project.Pipeline
	Source   *project.Source
	// LookupEnv resolves the source's connection values.
	LookupEnv project.Lookup
	// Target is the target, its database filled in.
	Target definition.Table
	// CreateSchemas, LoadConnections and LockWait are the environment's
	// settings. LockWait is how long the control transaction waits for a
	// lock a reader holds before the pipeline run fails.
	CreateSchemas   bool
	LoadConnections int
	LockWait        time.Duration
	// Name is a name no other pipeline run of this run has: lower-case
	// letters, digits and underscores. It names the source connection and
	// the staged extract.
	Name string
	// Emit receives the pipeline run's events. It may be called from
	// several goroutines, never before Run is called or after it returns.
	Emit func(engine.Event)
	// ProgressEvery is how often a running stage reports its rows so far;
	// zero means DefaultProgressEvery.
	ProgressEvery time.Duration
}

// DefaultProgressEvery is how often a running stage reports its progress:
// a stage shorter than this reports none.
const DefaultProgressEvery = 60 * time.Second

// Applied is what a pipeline run that succeeded did to its target, beyond
// the change summary of its result: what its closing log line is worded
// from.
type Applied struct {
	// Action is the action taken; empty when the pipeline run failed.
	Action engine.Action
	// Unchanged says the extract was empty and the target, a managed target
	// already, was left exactly as it was.
	Unchanged bool
	// DefinitionChange is a short text of the definition change applied;
	// empty when there was none.
	DefinitionChange string
}

// run is one pipeline run in flight.
type run struct {
	Request
	result  engine.PipelineResult
	applied Applied
	// loadMade says the load table may exist: it was created, or its
	// creation was sent, and it has been neither dropped nor moved since.
	loadMade bool
}

// interruptedDropLimit bounds the best-effort drop of the load table of a
// pipeline run that was cancelled, so a cancelled run stops in time. What
// is left, the next run of the pipeline drops.
const interruptedDropLimit = 1500 * time.Millisecond

// failedDropLimit bounds the same drop after a failure.
const failedDropLimit = 30 * time.Second

// failure is why a pipeline run failed.
type failure struct {
	code engine.PipelineErrorCode
	msg  string
	// number is the SQL Server error number, or zero.
	number int
}

func fail(code engine.PipelineErrorCode, format string, args ...any) *failure {
	return &failure{code: code, msg: fmt.Sprintf(format, args...)}
}

// failWith is a failure whose cause is an error from a statement: the
// message ends with its text and carries its SQL Server number.
func failWith(code engine.PipelineErrorCode, err error, format string, args ...any) *failure {
	f := &failure{code: code, msg: fmt.Sprintf(format, args...) + ": " + err.Error()}
	var sqlErr *mssql.Error
	if errors.As(err, &sqlErr) {
		f.number = sqlErr.Number
	}
	return f
}

// Run runs the four stages of one pipeline run: extract, check, load, apply.
// Only apply touches the target, in one transaction with the pipeline run's
// final update and the target's row. On failure the target is untouched and
// the result carries the error; the caller marks the row failed.
//
// Cancelling the context stops the pipeline run: what is in flight is
// cancelled, the control transaction rolled back and the load table dropped
// on a best-effort basis. The result's outcome is then interrupted, with no
// error; the caller marks the row.
func Run(ctx context.Context, req Request) (engine.PipelineResult, Applied) {
	r := &run{Request: req, result: engine.PipelineResult{
		Pipeline: req.Pipeline.Name,
		Target:   req.Target.String(),
		Strategy: req.Pipeline.File.Strategy,
	}}
	// A statement of this pipeline run says so.
	if req.Emit != nil {
		ctx = mssql.WithTrace(ctx, func(statement string) {
			req.Emit(engine.Event{
				Event: engine.EventLog, Level: engine.LevelDebug, RunID: &r.RunID, Pipeline: &r.Pipeline.Name, Message: statement,
			})
		})
	}
	outcome := engine.OutcomeSucceeded
	if f := r.stages(ctx); f != nil {
		// The control transaction has rolled back. Whatever is left of the
		// load table goes now.
		r.dropLoadTable(ctx, definition.LoadTable(req.Target))
		outcome = engine.OutcomeFailed
		r.applied = Applied{}
		if ctx.Err() != nil {
			// A statement that failed under a cancelled context was stopped,
			// not refused.
			outcome = engine.OutcomeInterrupted
		} else {
			r.result.Error = &engine.PipelineError{Code: f.code, Message: f.msg}
			if f.number != 0 {
				r.result.Error.SQLErrorNumber = &f.number
			}
		}
	}
	r.result.Outcome = &outcome
	return r.result, r.applied
}

func (r *run) stages(ctx context.Context) *failure {
	target := r.Target

	// The control transaction: it takes the target's lock without waiting,
	// holds it while other connections load, and at the end changes the
	// target and writes the final state in one commit.
	control, err := r.Environment.Begin(ctx)
	if err != nil {
		return failWith(engine.FailApplyFailed, err, "could not open the control transaction")
	}
	defer control.Rollback()
	granted, err := control.Lock(ctx, state.TargetLock(target.Key()), 0)
	if err != nil {
		return failWith(engine.FailApplyFailed, err, "could not take the lock on %s", target)
	}
	if !granted {
		return fail(engine.FailTargetLockHeld, "another run holds the lock on %s", target)
	}
	// A reader is never killed: the control transaction waits this long for
	// one, and then the pipeline run fails.
	if err := control.SetLockTimeout(ctx, r.LockWait); err != nil {
		return failWith(engine.FailApplyFailed, err, "could not set the lock wait of the control transaction")
	}

	// The source is connected to afresh for each pipeline run, so a source
	// that came back during a long run is used.
	conn := ConnectSource(ctx, r.DB, "src_"+r.Name, r.Source, r.LookupEnv)
	defer func() {
		// A cancelled pipeline run does not wait for its source to detach.
		if ctx.Err() != nil {
			release := r.DB.Hold()
			go func() {
				defer release()
				conn.Close()
			}()
			return
		}
		conn.Close()
	}()

	// What the run would do, decided as plan decides it: from the same
	// facts, by the same function.
	facts, err := Inspect(ctx, Subject{
		Environment: r.Environment, Project: r.Project, StateSchemaExists: true,
		Pipeline: r.Pipeline, Source: r.Source, Connection: conn,
		Target: target, CreateSchemas: r.CreateSchemas,
	})
	if err != nil {
		return failWith(engine.FailApplyFailed, err, "could not read what is at %s", target)
	}
	decision := plan.Decide(facts.Input)
	if decision.Block != nil {
		return fail(decision.Block.Code, "%s", decision.Block.Message)
	}
	src, object, columns, def := conn.Server, facts.Object, facts.Columns, *decision.Definition
	switch decision.Action {
	case engine.ActionCreateTable, engine.ActionInsert:
	default:
		return fail(engine.FailApplyFailed, "%s is a managed target, and this engine does not yet run a later run of a %s pipeline", target, r.Pipeline.File.Strategy)
	}

	// Whatever holds the load table's name is a leftover: the lock covers
	// it.
	load := definition.LoadTable(target)
	if facts.Input.Target.SchemaExists {
		if _, err := r.Environment.Exec(ctx, definition.DropTable(load)); err != nil {
			return failWith(engine.FailLoadFailed, err, "could not drop the leftover load table %s", load)
		}
	}

	// Extract: the source's rows are read into DuckDB through the generated
	// SELECT, as one stream.
	stage := "stage_" + r.Name
	defer r.DB.ExecContext(context.WithoutCancel(ctx), `DROP TABLE IF EXISTS "`+stage+`"`)
	started := time.Now()
	var extracted atomic.Int64
	stop := r.progress(engine.StageExtract, started, &extracted)
	rows, err := src.Stage(duck.CountRows(ctx, &extracted), stage, source.SQLServerSelect(object, columns))
	stop()
	if err != nil {
		return failWith(engine.FailExtractFailed, err, "reading %s from the source %s failed", r.Pipeline.File.Table, r.Source.Name)
	}
	r.result.RowsExtracted = &rows
	r.result.ExtractMS = r.finished(engine.StageExtract, started, rows)
	if rows == 0 && r.Pipeline.File.Strategy == project.StrategyFull && !r.Pipeline.File.AllowEmpty {
		return fail(engine.FailEmptyExtract, "the extract is empty and %s is a full pipeline: set allow_empty: true if an empty target is right", r.Pipeline.Name)
	}

	// Check: the staged extract against the target definition. Nothing is
	// checked yet for the types this engine carries.
	started = time.Now()
	r.result.CheckMS = r.finished(engine.StageCheck, started, rows)

	// An empty extract under append leaves a managed target exactly as it
	// is: there is no load table and nothing to move. A first run always
	// makes the load table, which becomes the empty target.
	moves := rows > 0 || decision.Action == engine.ActionCreateTable

	// Load: fill the load table, a bare heap, over several connections.
	started = time.Now()
	if moves {
		var loaded atomic.Int64
		stop = r.progress(engine.StageLoad, started, &loaded)
		f := r.load(duck.CountRows(ctx, &loaded), load, def, stage, rows, decision.CreatesSchema)
		stop()
		if f != nil {
			return f
		}
	}
	r.result.LoadMS = r.finished(engine.StageLoad, started, rows)

	// Apply: the target is changed, and the pipeline run's final update and
	// the target's row are written, in one commit.
	started = time.Now()
	r.applied = Applied{Action: decision.Action, Unchanged: !moves}
	stop = r.progress(engine.StageApply, started, nil)
	defer stop()
	if moves {
		if err := r.apply(ctx, control, decision, load, def); err != nil {
			control.Rollback()
			r.dropLoadTable(ctx, load)
			return r.applyFailure(err, "could not change %s", target)
		}
	}
	applyMS := time.Since(started).Milliseconds()
	var zero int64
	r.result.RowsInserted, r.result.RowsDeleted = &rows, &zero
	err = state.Succeed(ctx, control, r.RunID, r.Pipeline.Name, state.Success{
		// Neither a first run nor an append discards anything.
		Discarded:     false,
		Stages:        state.Stages{ExtractMS: r.result.ExtractMS, CheckMS: r.result.CheckMS, LoadMS: r.result.LoadMS, ApplyMS: &applyMS},
		RowsExtracted: rows, RowsInserted: rows, RowsDeleted: 0,
		DefinitionChange: r.applied.DefinitionChange,
	})
	if err == nil {
		err = state.RecordTarget(ctx, control, state.Target{
			Project: r.Project, Target: target.Key(), Pipeline: r.Pipeline.Name,
			Strategy: r.Pipeline.File.Strategy, GroupBy: r.groupBy(def),
		}, r.RunID)
	}
	if err == nil {
		err = control.Commit(ctx)
	}
	if err != nil {
		control.Rollback()
		if moves {
			r.dropLoadTable(ctx, load)
		}
		return r.applyFailure(err, "could not record the pipeline run with the change to %s", target)
	}
	stop()
	r.loadMade = false
	r.result.ApplyMS = &applyMS
	r.emit(engine.StageApply, applyMS, rows)
	// The catalog must forget the load table, and the table it knew under
	// the load table's name.
	if err := r.Environment.InvalidateCache(ctx); err != nil {
		r.warn("the catalog cache could not be invalidated after the commit: %v", err)
	}
	return nil
}

// applyFailure is a failure inside the control transaction: lock_timeout
// when a statement waited longer than the lock wait for a lock another
// session holds, apply_failed for anything else.
func (r *run) applyFailure(err error, format string, args ...any) *failure {
	var sqlErr *mssql.Error
	if errors.As(err, &sqlErr) && sqlErr.Number == mssql.LockTimeoutNumber {
		what := fmt.Sprintf(format, args...)
		return failWith(engine.FailLockTimeout, err,
			"%s: another session held a lock for longer than the %s scoot waits (the environment's lock_wait_seconds), and scoot never kills a reader",
			what, seconds(r.LockWait))
	}
	return failWith(engine.FailApplyFailed, err, format, args...)
}

func seconds(d time.Duration) string {
	if d == time.Second {
		return "1 second"
	}
	return fmt.Sprintf("%d seconds", int64(d/time.Second))
}

// apply changes the target inside the control transaction, as the decision
// says. Any error leaves the transaction dead: nothing of it commits.
func (r *run) apply(ctx context.Context, control *mssql.Tx, decision plan.Decision, load definition.Table, def definition.Definition) error {
	target := r.Target
	if decision.Action == engine.ActionCreateTable {
		// A first run: the load table becomes the target.
		_, err := control.Exec(ctx, definition.RenameTable(load, target.Name))
		return err
	}
	// A column the extract gained is added to the table first, at the end:
	// the rows it holds are given NULL.
	var added []string
	for _, c := range decision.Changes {
		if c.Change != engine.ChangeColumnAdded {
			continue
		}
		if _, err := control.Exec(ctx, definition.AddColumn(target, *c.To)); err != nil {
			return err
		}
		added = append(added, fmt.Sprintf("added column %s %s", c.Column, c.To.Type))
	}
	r.applied.DefinitionChange = strings.Join(added, "; ")
	// Append: every row of the load table is added to the target, which
	// sorts them into its own index. The load table goes in the same commit.
	if _, err := control.Exec(ctx, definition.InsertFrom(target, load, def)); err != nil {
		return err
	}
	_, err := control.Exec(ctx, definition.DropTable(load))
	return err
}

// load creates the load table and fills it: the staged extract is cut into
// equal slices, each one atomic bulk insert on a connection of its own. A
// failed slice cancels the others and the load table is dropped.
func (r *run) load(ctx context.Context, load definition.Table, def definition.Definition, stage string, rows int64, createSchema bool) *failure {
	if createSchema {
		if _, err := r.Environment.Exec(ctx, definition.CreateSchema(load.Database, load.Schema)); err != nil {
			return failWith(engine.FailLoadFailed, err, "could not create the schema %s.%s", load.Database, load.Schema)
		}
	}
	r.loadMade = true
	if _, err := r.Environment.Exec(ctx, definition.CreateTable(load, def)); err != nil {
		return failWith(engine.FailLoadFailed, err, "could not create the load table %s", load)
	}
	// The catalog has not seen the table just made.
	if err := r.Environment.InvalidateCache(ctx); err != nil {
		r.dropLoadTable(ctx, load)
		return failWith(engine.FailLoadFailed, err, "could not refresh the catalog for the load table %s", load)
	}

	names := def.Names()
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	}
	slices := cut(rows, r.LoadConnections)
	sliceCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		first error
	)
	for _, s := range slices {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// The rows so far are counted as they are read from the stage.
			query := fmt.Sprintf(`SELECT %s FROM "%s" WHERE rowid >= %d AND rowid < %d AND %s`, strings.Join(quoted, ", "), stage, s.from, s.to, duck.RowCounter)
			_, err := r.Environment.BulkInsert(sliceCtx, load.Database, load.Schema, load.Name, names, query)
			if err != nil {
				mu.Lock()
				if first == nil {
					first = err
				}
				mu.Unlock()
				// One failed slice fails the load: stop the others.
				cancel()
			}
		}()
	}
	wg.Wait()
	if first != nil {
		r.dropLoadTable(ctx, load)
		return failWith(engine.FailLoadFailed, first, "a slice of the load into %s failed", load)
	}
	return nil
}

// dropLoadTable drops the load table, if there may be one, on a best-effort
// basis: a failure is a warning, and the next run of the pipeline drops the
// leftover. It runs whatever became of the pipeline run's context, for a
// shorter time when that was cancelled.
func (r *run) dropLoadTable(ctx context.Context, load definition.Table) {
	if !r.loadMade {
		return
	}
	r.loadMade = false
	limit := failedDropLimit
	if ctx.Err() != nil {
		limit = interruptedDropLimit
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), limit)
	defer cancel()
	// The drop waits for whoever holds the table, and the extension cannot
	// stop a statement that is waiting: SQL Server gives the wait up itself,
	// a little before the limit.
	drop := fmt.Sprintf("SET LOCK_TIMEOUT %d; %s", (limit - 500*time.Millisecond).Milliseconds(), definition.DropTable(load))
	if _, err := r.Environment.Exec(ctx, drop); err != nil {
		r.warn("the load table %s could not be dropped; the next run of the pipeline drops it: %v", load, err)
	}
	r.Environment.InvalidateCache(ctx)
}

// groupBy is the pipeline's grouping columns in the extract's spelling, or
// nil when its strategy has none.
func (r *run) groupBy(def definition.Definition) []string {
	if r.Pipeline.File.Strategy != project.StrategyGroupReplace {
		return nil
	}
	out := []string{}
	for _, written := range r.Pipeline.File.GroupBy {
		name := written
		for _, c := range def.Columns {
			if strings.EqualFold(c.Name, written) {
				name = c.Name
			}
		}
		out = append(out, name)
	}
	return out
}

// progress reports a running stage every ProgressEvery until stop is
// called: how long it has run and, when n is given, the rows so far. stop
// returns once no more report can be sent, and may be called again.
func (r *run) progress(stage engine.Stage, started time.Time, n *atomic.Int64) (stop func()) {
	if r.Emit == nil {
		return func() {}
	}
	every := r.ProgressEvery
	if every <= 0 {
		every = DefaultProgressEvery
	}
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				ms := time.Since(started).Milliseconds()
				ev := engine.Event{
					Event: engine.EventStageProgress, Level: engine.LevelInfo,
					RunID: &r.RunID, Pipeline: &r.Pipeline.Name, Stage: &stage, DurationMS: &ms,
				}
				if n != nil {
					rows := n.Load()
					ev.Rows = &rows
				}
				r.Emit(ev)
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(done)
			wg.Wait()
		})
	}
}

// finished reports a stage that finished and returns its duration.
func (r *run) finished(stage engine.Stage, started time.Time, rows int64) *int64 {
	ms := time.Since(started).Milliseconds()
	r.emit(stage, ms, rows)
	return &ms
}

func (r *run) emit(stage engine.Stage, ms, rows int64) {
	if r.Emit == nil {
		return
	}
	r.Emit(engine.Event{
		Event: engine.EventStageFinished, Level: engine.LevelInfo,
		RunID: &r.RunID, Pipeline: &r.Pipeline.Name, Stage: &stage, Rows: &rows, DurationMS: &ms,
	})
}

func (r *run) warn(format string, args ...any) {
	if r.Emit == nil {
		return
	}
	r.Emit(engine.Event{
		Event: engine.EventLog, Level: engine.LevelWarn,
		RunID: &r.RunID, Pipeline: &r.Pipeline.Name, Message: fmt.Sprintf(format, args...),
	})
}
