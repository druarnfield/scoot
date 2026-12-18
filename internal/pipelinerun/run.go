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
	// CreateSchemas and LoadConnections are the environment's settings.
	CreateSchemas   bool
	LoadConnections int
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

// Outcome is how one pipeline run ended.
type Outcome struct {
	// Result is the pipeline's entry in the run result.
	Result engine.PipelineResult
	// Action is what the run did to the target; empty when it failed before
	// deciding.
	Action engine.Action
}

// DefaultProgressEvery is how often a running stage reports its progress:
// a stage shorter than this reports none.
const DefaultProgressEvery = 60 * time.Second

// run is one pipeline run in flight.
type run struct {
	Request
	result engine.PipelineResult
	action engine.Action
}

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
func Run(ctx context.Context, req Request) Outcome {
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
		outcome = engine.OutcomeFailed
		r.result.Error = &engine.PipelineError{Code: f.code, Message: f.msg}
		if f.number != 0 {
			r.result.Error.SQLErrorNumber = &f.number
		}
	}
	r.result.Outcome = &outcome
	return Outcome{Result: r.result, Action: r.action}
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

	// The source is connected to afresh for each pipeline run, so a source
	// that came back during a long run is used.
	conn := ConnectSource(ctx, r.DB, "src_"+r.Name, r.Source, r.LookupEnv)
	defer conn.Close()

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
	r.action = decision.Action
	var swap func(load definition.Table) []string
	switch decision.Action {
	case engine.ActionCreateTable:
		swap = func(load definition.Table) []string {
			return []string{definition.RenameTable(load, target.Name)}
		}
	case engine.ActionTruncateAndSwitch:
		// The table keeps its identity, and so its grants and the views
		// over it. The switch needs the load table laid out as the target
		// is: the target's column order and its spelling of each name.
		swap = func(load definition.Table) []string {
			return []string{definition.TruncateTable(target), definition.SwitchTable(load, target), definition.DropTable(load)}
		}
	case engine.ActionReplaceTable:
		swap = func(load definition.Table) []string {
			return []string{definition.DropTable(target), definition.RenameTable(load, target.Name)}
		}
	default:
		return fail(engine.FailApplyFailed, "%s is a managed target and the pipeline is %s: this engine runs a later run only of a full pipeline", target, r.Pipeline.File.Strategy)
	}
	// What the load table holds and which extract column fills each of its
	// columns.
	loadDef, extractNames := def, def.Names()
	if decision.Action == engine.ActionTruncateAndSwitch {
		loadDef, extractNames = definition.InOrderOf(*decision.Live, def)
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

	// Load: fill the load table, a bare heap, over several connections.
	started = time.Now()
	var loaded atomic.Int64
	stop = r.progress(engine.StageLoad, started, &loaded)
	f := r.load(duck.CountRows(ctx, &loaded), load, loadDef, extractNames, stage, rows, decision.CreatesSchema)
	stop()
	if f != nil {
		return f
	}
	r.result.LoadMS = r.finished(engine.StageLoad, started, rows)

	// Apply: the load table's rows become the target's, and the pipeline
	// run's final update and the target's row are written, in one commit.
	// Until it, a reader of the target sees the rows it held before.
	started = time.Now()
	stop = r.progress(engine.StageApply, started, nil)
	defer stop()
	for _, statement := range swap(load) {
		if _, err := control.Exec(ctx, statement); err != nil {
			control.Rollback()
			r.dropLoadTable(ctx, load)
			return failWith(engine.FailApplyFailed, err, "could not move the load table's rows into %s", target)
		}
	}
	applyMS := time.Since(started).Milliseconds()
	// A first run has nothing to discard; any other full run discards what
	// the target held, counted from table metadata before the run.
	var deleted int64
	if decision.TargetRows != nil {
		deleted = *decision.TargetRows
	}
	r.result.RowsInserted, r.result.RowsDeleted = &rows, &deleted
	err = state.Succeed(ctx, control, r.RunID, r.Pipeline.Name, state.Success{
		Discarded:     !decision.FirstRun,
		Stages:        state.Stages{ExtractMS: r.result.ExtractMS, CheckMS: r.result.CheckMS, LoadMS: r.result.LoadMS, ApplyMS: &applyMS},
		RowsExtracted: rows, RowsInserted: rows, RowsDeleted: deleted,
		DefinitionChange: definition.Summary(decision.Changes),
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
		r.dropLoadTable(ctx, load)
		return failWith(engine.FailApplyFailed, err, "could not record the pipeline run with the change to %s", target)
	}
	stop()
	r.result.ApplyMS = &applyMS
	r.emit(engine.StageApply, applyMS, rows)
	// The catalog must forget the table it knew under the load table's name.
	if err := r.Environment.InvalidateCache(ctx); err != nil {
		r.warn("the catalog cache could not be invalidated after the commit: %v", err)
	}
	return nil
}

// load creates the load table and fills it, each of its columns from the
// extract column named for it: the staged extract is cut into
// equal slices, each one atomic bulk insert on a connection of its own. A
// failed slice cancels the others and the load table is dropped.
func (r *run) load(ctx context.Context, load definition.Table, def definition.Definition, extractNames []string, stage string, rows int64, createSchema bool) *failure {
	if createSchema {
		if _, err := r.Environment.Exec(ctx, definition.CreateSchema(load.Database, load.Schema)); err != nil {
			return failWith(engine.FailLoadFailed, err, "could not create the schema %s.%s", load.Database, load.Schema)
		}
	}
	if _, err := r.Environment.Exec(ctx, definition.CreateTable(load, def)); err != nil {
		return failWith(engine.FailLoadFailed, err, "could not create the load table %s", load)
	}
	// The catalog has not seen the table just made.
	if err := r.Environment.InvalidateCache(ctx); err != nil {
		r.dropLoadTable(ctx, load)
		return failWith(engine.FailLoadFailed, err, "could not refresh the catalog for the load table %s", load)
	}

	names := def.Names()
	quoted := make([]string, len(extractNames))
	for i, name := range extractNames {
		quoted[i] = `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	}
	slices := cut(rows, r.LoadConnections)
	ctx, cancel := context.WithCancel(ctx)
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
			_, err := r.Environment.BulkInsert(ctx, load.Database, load.Schema, load.Name, names, query)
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
		r.dropLoadTable(context.WithoutCancel(ctx), load)
		return failWith(engine.FailLoadFailed, first, "a slice of the load into %s failed", load)
	}
	return nil
}

// dropLoadTable drops the load table on a best-effort basis: a failure is a
// warning, and the next run of the pipeline drops the leftover.
func (r *run) dropLoadTable(ctx context.Context, load definition.Table) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if _, err := r.Environment.Exec(ctx, definition.DropTable(load)); err != nil {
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
