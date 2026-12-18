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

// DefaultProgressEvery is how often a running stage reports its progress:
// a stage shorter than this reports none.
const DefaultProgressEvery = 60 * time.Second

// run is one pipeline run in flight.
type run struct {
	Request
	result engine.PipelineResult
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
func Run(ctx context.Context, req Request) engine.PipelineResult {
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
	return r.result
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

	// The source is connected to afresh for each pipeline run.
	if r.Source.SQLServer == nil || r.Pipeline.File.Table == "" {
		return fail(engine.BlockSourceMetadataFailed,
			"this engine reads only a SQL Server source's table; an Oracle source, a query and a query_file are not built yet")
	}
	cfg, problems := r.Source.SQLServer.ResolveAt(r.Source.Path, r.LookupEnv)
	if len(problems) > 0 {
		return fail(engine.BlockSourceUnreachable, "the source %s cannot be connected to: %s", r.Source.Name, problems[0].Message)
	}
	src, err := mssql.Connect(ctx, r.DB, "src_"+r.Name, mssql.Config{
		Host: cfg.Host, Port: cfg.Port, Database: cfg.Database, User: cfg.User, Password: cfg.Password,
		TrustServerCertificate: cfg.TrustServerCertificate, HostNameInCertificate: cfg.HostNameInCertificate,
	})
	if err != nil {
		return failWith(engine.BlockSourceUnreachable, err, "the source %s could not be connected to", r.Source.Name)
	}
	defer src.Close()

	// What the run would do, decided as plan decides it.
	object, err := source.ParseSQLServerObject(r.Pipeline.File.Table)
	if err != nil {
		return fail(engine.BlockSourceMetadataFailed, "%v", err)
	}
	columns, err := src.TableColumns(ctx, object)
	if err != nil {
		return failWith(engine.BlockSourceMetadataFailed, err, "the columns of %s could not be read from the source %s", r.Pipeline.File.Table, r.Source.Name)
	}
	def, err := definition.FromSQLServerTable(columns)
	if err != nil {
		return fail(engine.BlockRefusedType, "%s has %v", r.Pipeline.File.Table, err)
	}
	there, err := mssql.ReadTarget(ctx, r.Environment, target.Database, target.Schema, target.Name)
	if err != nil {
		return failWith(engine.FailApplyFailed, err, "could not read what is at %s", target)
	}
	managed, err := state.ReadTarget(ctx, r.Environment, r.Project, target.Key())
	if err != nil {
		return failWith(engine.FailApplyFailed, err, "could not read the record of %s", target)
	}
	decision := plan.Decide(plan.Input{
		Strategy:      r.Pipeline.File.Strategy,
		CreateSchemas: r.CreateSchemas,
		Target: plan.Target{
			Name: target.String(), DatabaseExists: there.DatabaseExists, SchemaExists: there.SchemaExists,
			TableExists: there.TableExists, Managed: managed != nil,
		},
	})
	if decision.Block != nil {
		return fail(decision.Block.Code, "%s", decision.Block.Message)
	}
	if decision.Action != engine.ActionCreateTable {
		return fail(engine.FailApplyFailed, "%s already exists as a managed target, and this engine runs only a first run: a later run is not built yet", target)
	}

	// Whatever holds the load table's name is a leftover: the lock covers
	// it.
	load := definition.LoadTable(target)
	if there.SchemaExists {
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
	f := r.load(duck.CountRows(ctx, &loaded), load, def, stage, rows, decision.CreatesSchema)
	stop()
	if f != nil {
		return f
	}
	r.result.LoadMS = r.finished(engine.StageLoad, started, rows)

	// Apply: the load table becomes the target, and the pipeline run's
	// final update and the target's row are written, in one commit.
	started = time.Now()
	stop = r.progress(engine.StageApply, started, nil)
	defer stop()
	if _, err := control.Exec(ctx, definition.RenameTable(load, target.Name)); err != nil {
		r.dropLoadTable(ctx, load)
		return failWith(engine.FailApplyFailed, err, "could not rename the load table to %s", target)
	}
	applyMS := time.Since(started).Milliseconds()
	var zero int64
	r.result.RowsInserted, r.result.RowsDeleted = &rows, &zero
	err = state.Succeed(ctx, control, r.RunID, r.Pipeline.Name, state.Success{
		// A first run has nothing to discard.
		Discarded:     false,
		Stages:        state.Stages{ExtractMS: r.result.ExtractMS, CheckMS: r.result.CheckMS, LoadMS: r.result.LoadMS, ApplyMS: &applyMS},
		RowsExtracted: rows, RowsInserted: rows, RowsDeleted: 0,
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

// load creates the load table and fills it: the staged extract is cut into
// equal slices, each one atomic bulk insert on a connection of its own. A
// failed slice cancels the others and the load table is dropped.
func (r *run) load(ctx context.Context, load definition.Table, def definition.Definition, stage string, rows int64, createSchema bool) *failure {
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
	quoted := make([]string, len(names))
	for i, name := range names {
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
