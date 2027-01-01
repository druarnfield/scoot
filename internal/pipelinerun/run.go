package pipelinerun

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/sqltext"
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
	// FullRefresh says the run is a full refresh: the target's rows are
	// discarded and the current extract loaded, whatever the strategy.
	FullRefresh bool
	// Reread says the run is a reread: every row is read again, whatever is
	// recorded, and none is discarded.
	Reread bool
	// RereadFrom is the value a reread starts from, as it was given; empty when
	// none was. Such a run is no Reread: it has not read every key of the
	// source.
	RereadFrom string
	// Sweep says a sweep was asked for: a merge that reads on from a
	// recorded watermark first compares the key and the watermark column of
	// every source row with its target.
	Sweep bool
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
	// Recorded reads the pipeline run's recorded outcome on a fresh
	// connection, waiting at most wait for a transaction that holds the
	// row. It is how a commit that returned an error is resolved.
	Recorded func(ctx context.Context, wait time.Duration) (string, error)
	// Succeeded reads whether the pipeline has succeeded under the run's
	// run key by now, in this run's project and environment; nil when the
	// run has no key. It is called once the target's lock is held: a run
	// that loaded the pipeline under the same key has committed by then,
	// or cannot start. Its error is the one the statement gave.
	Succeeded func(ctx context.Context) (*plan.EarlierSuccess, error)
	// Refused, when set, is shared by the pipeline runs of one run: a
	// source that refused the login to one of them is not connected to
	// again, and the pipeline run fails with the error the first one had.
	Refused *RefusedLogins
	// Now is the run's clock, taken once for all its pipelines: what a
	// settling time is counted back from.
	Now time.Time
	// StagePoints is for the crash-safety tests only; it holds nothing in a
	// released build.
	StagePoints engine.StagePoints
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
	// ReadNothing says the file set was empty, where that is no failure: the
	// target was left exactly as it was, or was not created.
	ReadNothing bool
	// DefinitionChange is a short text of the definition change applied;
	// empty when there was none.
	DefinitionChange string
	// Newest says the merge kept the newest row of each key, and left the
	// older versions out.
	Newest bool
	// NewerInTarget is how many of the rows left out those are of which the
	// target holds a newer row of their key: only a merge over data files
	// that keeps the newest row leaves any out for that.
	NewerInTarget int64
	// Files counts the data files read and left out; nil for a pipeline that
	// reads none.
	Files *FilesApplied
}

// run is one pipeline run in flight.
type run struct {
	Request
	result  engine.PipelineResult
	applied Applied
	// made are the tables of the pipeline run that may exist beside its
	// target: each was created, or its creation was sent, and it has been
	// neither dropped nor moved since.
	made []definition.Table
	// points is what the crash-safety tests' build keeps between stage
	// points; nothing in a released build.
	points stagePointState //nolint:unused // read only in a build with the stage points
	// limit is what aheadLimit gives, once it has been asked.
	limit time.Time
	// files counts the data files read to their end. The extract counts
	// them from a goroutine of its own, and with them the rows its rules
	// dropped.
	files   atomic.Int64
	dropped atomic.Int64
}

// interruptedDropLimit bounds the best-effort drop of the load table of a
// pipeline run that was cancelled, so a cancelled run stops in time. What
// is left, the next run of the pipeline drops.
const interruptedDropLimit = 1500 * time.Millisecond

// failedDropLimit bounds the same drop when nothing was cancelled.
const failedDropLimit = 30 * time.Second

// How long that drop waits for the target's lock: long enough for SQL Server
// to end a control transaction whose connection was lost.
const (
	interruptedDropLockWait = 500 * time.Millisecond
	failedDropLockWait      = 5 * time.Second
)

// failure is why a pipeline run failed.
type failure struct {
	code engine.PipelineErrorCode
	msg  string
	// number is the SQL Server error number, or zero.
	number int
	// recorded is the message as scoot's records keep it, where msg holds
	// values of rows; empty where msg is what is kept.
	recorded string
	// outOfMemory says the cause was DuckDB running out of memory.
	outOfMemory bool
}

func fail(code engine.PipelineErrorCode, format string, args ...any) *failure {
	return &failure{code: code, msg: fmt.Sprintf(format, args...)}
}

// failWith is a failure whose cause is an error from a statement: the
// message ends with its text and carries its SQL Server number.
func failWith(code engine.PipelineErrorCode, err error, format string, args ...any) *failure {
	f := &failure{code: code, msg: fmt.Sprintf(format, args...) + ": " + err.Error()}
	var kept interface {
		error
		Recorded() string
	}
	if errors.As(err, &kept) {
		// The words around it, such as the data file's name and the cell, are
		// kept. Where they do not hold its text as it stands, they may hold
		// the values in another form, and it is recorded alone.
		recorded := strings.Replace(err.Error(), kept.Error(), kept.Recorded(), 1)
		if recorded == err.Error() {
			recorded = kept.Recorded()
		}
		f.recorded = fmt.Sprintf(format, args...) + ": " + recorded
	}
	var sqlErr *mssql.Error
	if errors.As(err, &sqlErr) {
		f.number = sqlErr.Number
	}
	f.outOfMemory = duck.OutOfMemory(err)
	return f
}

// failOver is the failure of a check that rows of the extract, or of the
// source, do not pass: its message shows values of them, and scoot's records
// get the report's other text.
func failOver(rows definition.Report) *failure {
	return &failure{code: engine.FailCheckFailed, msg: rows.Message, recorded: rows.Recorded}
}

// Run runs the four stages of one pipeline run: extract, check, load, apply.
// Only apply touches the target, in one transaction with the pipeline run's
// final update and the target's row. On failure the target is untouched and
// the result carries the error; the caller marks the row failed. A pipeline
// the decision skips comes back with outcome skipped and the reason, its
// target untouched and no stage run; the caller marks the row skipped.
//
// Cancelling the context stops the pipeline run: what is in flight is
// cancelled, the control transaction rolled back and the load table dropped
// on a best-effort basis. The result's outcome is then interrupted, with no
// error; the caller marks the row.
//
// A commit that returned an error is resolved by reading the row again
// (Request.Recorded). When that fails too the pipeline run fails with
// outcome_unknown, cancelled or not, and the caller leaves the row as it
// is: running, unless the commit landed.
func Run(ctx context.Context, req Request) (engine.PipelineResult, Applied) {
	r := &run{Request: req, result: engine.PipelineResult{
		Pipeline: req.Pipeline.Name,
		Target:   req.Target.String(),
		Strategy: req.Pipeline.File.Strategy,
		Key:      append([]string{}, req.Pipeline.File.Key...),
	}}
	// A statement of this pipeline run says so.
	if req.Emit != nil {
		ctx = duck.WithTrace(ctx, func(statement string) {
			req.Emit(engine.Event{
				Event: engine.EventLog, Level: engine.LevelDebug, RunID: &r.RunID, Pipeline: &r.Pipeline.Name, Message: statement,
			})
		})
	}
	outcome := engine.OutcomeSucceeded
	f := r.stages(ctx)
	// The control transaction has ended. Whatever is left of the tables the
	// pipeline run made goes now.
	r.dropMade(ctx)
	if f != nil {
		outcome = engine.OutcomeFailed
		r.applied = Applied{}
		if ctx.Err() != nil && f.code != engine.FailOutcomeUnknown {
			// A statement that failed under a cancelled context was stopped,
			// not refused.
			outcome = engine.OutcomeInterrupted
		} else {
			r.result.Error = &engine.PipelineError{Code: f.code, Message: f.msg, Recorded: f.recorded, OutOfMemory: f.outOfMemory}
			if f.number != 0 {
				r.result.Error.SQLErrorNumber = &f.number
			}
		}
	} else if r.result.Skip != nil {
		outcome = engine.OutcomeSkipped
		r.applied = Applied{}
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
	// A state schema that has moved ends the pipeline run before it reads
	// anything. This read is not the control transaction's: a lock taken
	// there would hold a migration up for the whole extract.
	if err := state.CheckVersion(ctx, r.Environment, r.LockWait); err != nil {
		return r.versionFailure(err)
	}

	// The run key is read again now the lock is held. The run read it when
	// it started, and another run under the same key may have loaded this
	// pipeline since: without this an append would load twice under one key.
	var succeeded *plan.EarlierSuccess
	if r.Succeeded != nil {
		if succeeded, err = r.Succeeded(ctx); err != nil {
			return r.recordsFailure(err, "could not read whether %s has already succeeded under the run key", r.Pipeline.Name)
		}
	}

	// The source is connected to afresh for each pipeline run, so a source
	// that came back during a long run is used; one that refused the login
	// is the exception. A pipeline that has already
	// succeeded under the run key reads nothing of it.
	var (
		conn        *extract.Connection
		unreachable string
	)
	progress := extract.Progress{ChunkFinished: r.chunkFinished, Retried: r.retried, FileFinished: r.fileFinished, FilesFetched: func(fetched extract.Fetched) {
		r.filesFetched(fetched)
		// Only a process killed here is of use to a test: an error has
		// nowhere to go, and the extract goes on.
		_ = r.reached(ctx, filesFetched, nil)
	}}
	if succeeded == nil {
		conn, unreachable = r.connectSource(ctx, progress)
	}
	defer func() { r.closeSource(ctx, conn) }()

	// What the run would do, decided as plan decides it: from the same
	// facts, by the same function.
	facts, err := Inspect(ctx, Subject{
		Environment: r.Environment, LockWait: r.LockWait, Project: r.Project, StateSchemaExists: true,
		Pipeline: r.Pipeline, Source: r.Source, Connection: conn, Unreachable: unreachable,
		Target: target, CreateSchemas: r.CreateSchemas, FullRefresh: r.FullRefresh, Reread: r.Reread, RereadFrom: r.RereadFrom,
		Sweep: r.Sweep, Succeeded: succeeded, Progress: progress, Now: r.Now,
	})
	if err != nil {
		return r.recordsFailure(err, "could not read what is at %s", target)
	}
	if facts.LoginRefused != "" {
		r.Refused.remember(r.Source.Name, facts.LoginRefused)
	}
	decision := plan.Decide(facts.Input)
	// What the listing of a pipeline that reads data files found is recorded
	// before anything is done about it, so that it stays however this ends.
	if files := facts.Input.Source.Files; files != nil {
		set := facts.Input.FileSet()
		counts := state.FileCounts{Listed: int64(files.Listed), Matched: int64(files.Matched), LeftOut: int64(set.Loaded + set.Settling), Settling: int64(set.Settling)}
		if err := state.FilesListed(ctx, state.WithLockWait(r.Environment, r.LockWait), r.RunID, r.Pipeline.Name, counts); err != nil {
			return r.recordsFailure(err, "could not record the data files %s lists", r.Pipeline.Name)
		}
	}
	if decision.Block != nil {
		// What a blocked decision warns of says why it is blocked.
		for _, w := range decision.Warnings {
			r.warnOf(w.Code, "%s", w.Message)
		}
		return fail(decision.Block.Code, "%s", decision.Block.Message)
	}
	if decision.Skip != nil {
		// Decided under the target's lock, from what is there now; nothing
		// is read or written past this point.
		r.result.Skip = &engine.Skip{Code: decision.Skip.Code, Message: decision.Skip.Message}
		return nil
	}
	if decision.ReadsNothing {
		r.sayDecided(facts.Input, decision)
		// A merge records why it read what it read, also when that is
		// nothing.
		if f := r.recordRead(ctx, facts.Input, decision); f != nil {
			return f
		}
		return r.readNothing(ctx, control, facts, decision.Files)
	}
	if set := decision.Files; set != nil {
		if err := facts.ReadFiles(set.Names()); err != nil {
			return fail(engine.FailExtractFailed, "the file set of %s could not be read as it was decided: %v", r.Pipeline.Name, err)
		}
	}
	def := *decision.Definition
	// The key in the extract's spelling, from here on; empty unless the
	// pipeline is a merge.
	key := def.Spelled(r.result.Key)
	r.result.Key = key
	// A merge over data files that fails on a repeated key names the files
	// the rows came from, so the extract keeps which file each row is of.
	var marks *fileMarks
	if set := decision.Files; set != nil && len(key) > 0 {
		var err error
		if marks, err = facts.markFiles(def, len(set.Read), facts.Input.Newest); err != nil {
			return fail(engine.FailExtractFailed, "the extract of %s could not be told to keep each row's data file: %v", r.Pipeline.Name, err)
		}
	}
	// A full refresh of a pipeline of any other strategy takes the swap
	// a full pipeline takes: the table is replaced when its definition
	// changed, which is when the grants on it are lost, and kept otherwise.
	swap := decision.Action
	if decision.Action == engine.ActionDiscardAndReload {
		swap = engine.ActionTruncateAndSwitch
		if decision.GrantsLost {
			swap = engine.ActionReplaceTable
		}
	}

	// Whatever holds the load table's name is a leftover: the lock covers
	// it. So is a key table, which a sweep that was killed left.
	load := definition.LoadTable(target)
	if facts.Input.Target.SchemaExists {
		if _, err := r.Environment.Exec(ctx, definition.DropTable(load)); err != nil {
			return failWith(engine.FailLoadFailed, err, "could not drop the leftover load table %s", load)
		}
		keys := definition.KeyTable(target)
		if _, err := r.Environment.Exec(ctx, definition.DropTable(keys)); err != nil {
			return failWith(engine.FailLoadFailed, err, "could not drop the leftover key table %s", keys)
		}
	}

	// Extract: the source's rows are read into DuckDB as one stream, through
	// the generated SELECT or the author's query, as written or inside one.
	stage := "stage_" + r.Name
	defer func() {
		// Best effort: the stage table goes with the DuckDB if this fails.
		_, _ = r.DB.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS "+sqltext.DuckName(stage))
	}()
	r.sayDecided(facts.Input, decision)
	// Recorded before a row is read, so that it stays however this ends.
	if f := r.recordRead(ctx, facts.Input, decision); f != nil {
		return f
	}
	if w := decision.Watermark; w != nil {
		r.result.Watermark = &engine.RunWatermark{PlanWatermark: *w.Result()}
		if start := w.Start(); start != nil {
			if err := facts.StartAt(*start); err != nil {
				return failWith(engine.FailExtractFailed, err, "the read of %s could not be started at the watermark", facts.Input.Source.Object)
			}
		}
	}
	// A sweep compares every key first, and the read takes in what it found.
	// Its time is the extract's.
	started := time.Now()
	var swept *swept
	if decision.Sweep != nil && decision.Sweep.Compares {
		var f *failure
		if swept, f = r.sweep(ctx, control, &facts, decision.Watermark, def, key, progress); f != nil {
			return f
		}
	}
	var extracted atomic.Int64
	stop := r.progress(engine.StageExtract, started, &extracted)
	rows, err := facts.Extract(duck.CountRows(ctx, &extracted), stage)
	stop()
	if err != nil {
		r.extractFailed(err)
		return failWith(engine.FailExtractFailed, err, "reading %s from the source %s failed", facts.Input.Source.Object, r.Source.Name)
	}
	r.result.RowsExtracted = &rows
	var filesRead []extract.HashedFile
	if decision.Files != nil {
		filesRead = facts.FilesRead()
		if f := r.settled(facts.Input.Source.Files, filesRead); f != nil {
			return f
		}
		if marks != nil {
			marks.stage, marks.rows, marks.read = stage, rows, filesRead
		}
		r.warnOfSameContent(facts.Input.Source.Files, decision.Files, filesRead)
		r.warnOfEmptied(facts.Input, decision, filesRead)
	}
	if err := r.reached(ctx, afterStaging, control); err != nil {
		return fail(engine.FailExtractFailed, "%v", err)
	}
	r.result.ExtractMS = r.finished(engine.StageExtract, started, rows)
	if rows == 0 && r.Pipeline.File.Strategy == project.StrategyFull && !r.Pipeline.File.AllowEmpty {
		return fail(engine.FailEmptyExtract, "the extract is empty and %s is a full pipeline: set allow_empty: true if an empty target is right", r.Pipeline.Name)
	}
	// A full refresh is held to the rule full is: an empty extract never
	// empties a target that has not said an empty target is right, and
	// only a full pipeline can say so.
	if rows == 0 && decision.Action == engine.ActionDiscardAndReload {
		held := "the rows"
		if n := facts.Input.Target.Rows; n != nil {
			held = "the " + numtext.Count(*n, "row")
		}
		return fail(engine.FailEmptyExtract,
			"the extract is empty, and the full refresh of %s would discard %s of %s and load nothing: a full refresh fails on an empty extract as a full pipeline does",
			r.Pipeline.Name, held, target)
	}

	// Which rows a range of a sweep brought in from below the start of the
	// read is told from the extract as it was read: the check converts each
	// column with a declared type, which can round it.
	if err := swept.mark(ctx, r, stage); err != nil {
		return fail(engine.FailExtractFailed, "the rows of the extract could not be compared with the start of the read: %v", err)
	}
	// So is the watermark, which is taken from the other rows alone.
	watermark, err := r.takeWatermark(ctx, stage, decision.Watermark, swept)
	if err != nil {
		return fail(engine.FailExtractFailed, "the watermark could not be taken from the extract: %v", err)
	}
	// So is what tells the newest row of a key.
	newest, err := r.newestBy(ctx, stage, def, decision.NewestBy())
	if err != nil {
		return fail(engine.FailExtractFailed, "the rows of the extract could not be put in the order of their watermark: %v", err)
	}
	// And so is which rows are below the recorded watermark.
	late, err := r.rowsBelow(ctx, stage, def, decision.Watermark, swept != nil)
	if err != nil {
		return fail(engine.FailExtractFailed, "the rows of the extract could not be compared with the recorded watermark: %v", err)
	}

	// Check: the staged extract against the target definition, in DuckDB.
	// Each column with a declared type is converted to it on the way. A
	// violation fails the pipeline run here, before anything is sent.
	started = time.Now()
	doesNotFit := func(violations []definition.Violation) definition.Report {
		return definition.CheckFailed(r.Target.String(), violations)
	}
	if f := r.check(ctx, stage, def, key, newest, facts.Input.Target, doesNotFit); f != nil {
		return f
	}
	r.result.CheckMS = r.finished(engine.StageCheck, started, rows)

	// An empty extract leaves a managed target that is changed in place
	// exactly as it is, but for the groups of data files that hold no row now
	// (deleteEmptied): there is no load table and nothing to move. A first
	// run always makes the load table, which becomes the empty target.
	// A full pipeline allowed an empty extract empties its target.
	moves := rows > 0 || !decision.Action.InPlace()
	// What the load table holds and which extract column fills each of its
	// columns. A whole-table switch needs the load table laid out as the
	// target is: the target's column order and its spelling of each name.
	// Rows inserted into a target that exists are moved by column name, so
	// the load table takes the target's spelling of each name it has.
	loadDef, extractNames := def, def.Names()
	live := definition.Definition{Columns: facts.Input.Target.Columns}
	switch {
	case swap == engine.ActionTruncateAndSwitch:
		loadDef, extractNames = definition.InOrderOf(live, def)
	case swap.InPlace():
		loadDef = definition.SpelledAs(live, def)
	}
	// A load table that becomes the target, or is switched into it, is
	// given the declared clustered index once it is filled. One whose rows
	// are inserted into the target stays a heap: the insert sorts them into
	// the target's index.
	var loadKey []string
	if !decision.Action.InPlace() {
		loadKey = loadDef.Spelled(decision.ClusteredIndex)
	}

	// Load: fill the load table, a bare heap, over several connections. It
	// then holds a row for each row extracted, less the older versions a merge
	// was asked to leave out.
	loadedRows := rows
	// The rows a merge over data files left out because the target holds a
	// newer row of their key.
	var newerInTarget int64
	started = time.Now()
	if moves {
		var loaded atomic.Int64
		stop = r.progress(engine.StageLoad, started, &loaded)
		filled, from := newest.ranked(loadDef, extractNames)
		filled, from = late.loaded(filled, from)
		filled, from = swept.loaded(filled, from)
		f := r.load(duck.CountRows(ctx, &loaded), filling{table: load, called: "the load table", def: filled, from: from}, stage, rows, decision.CreatesSchema)
		if f == nil {
			// What a range brought in that the target already holds goes first.
			var held int64
			held, f = swept.dropHeld(ctx, r, load, filled, filled.Spelled(key))
			loadedRows -= held
		}
		if f == nil {
			// And what is older than the source's newest row of its key.
			var older int64
			older, f = swept.dropOlder(ctx, r, load, filled.Spelled(key))
			loadedRows -= older
		}
		if f == nil && newest != nil {
			f = r.oneWayForEachKey(ctx, filling{table: load, called: "the load table", def: filled}, filled.Spelled(key), r.twoWaysInExtract)
		}
		if f == nil && newest != nil {
			var older int64
			older, f = r.keepNewest(ctx, filling{table: load, called: "the load table", def: filled}, filled.Spelled(key), newest)
			loadedRows -= older
		}
		if f == nil && len(key) > 0 {
			says := r.repeatedInExtract(newest.watermark())
			if marks != nil {
				marks.def, marks.from = loadDef, extractNames
				says = r.repeatedInFiles(ctx, marks)
			}
			f = r.oneRowForEachKey(ctx, filling{table: load, called: "the load table", def: loadDef}, loadDef.Spelled(key), says)
		}
		if f == nil && newest != nil && decision.AgedBy != nil && decision.Action == engine.ActionMerge {
			// A merge over data files leaves out what the target has a newer
			// row of, before the keys that are left are compared with its.
			newerInTarget, f = r.dropOlderThanTarget(ctx, load, loadDef, loadDef.Spelled(key), newest)
			loadedRows -= newerInTarget
		}
		if f == nil && decision.Action == engine.ActionMerge {
			f = r.noUnlikeKey(ctx, control, load, loadDef, loadDef.Spelled(key))
		}
		if f == nil {
			f = r.countLate(ctx, control, load, loadDef, loadDef.Spelled(key), late)
		}
		if f == nil {
			f = r.buildIndex(ctx, load, loadKey)
		}
		stop()
		if f != nil {
			return f
		}
		if err := r.reached(ctx, afterLoad, control); err != nil {
			return fail(engine.FailLoadFailed, "%v", err)
		}
	}
	r.result.LoadMS = r.finished(engine.StageLoad, started, rows)

	recorded := r.lastDefinition(ctx)

	// Apply: the target is changed, and the pipeline run's final update and
	// the target's row are written, in one commit. Until it, a reader of
	// the target sees the rows it held before.
	started = time.Now()
	r.applied = Applied{Action: decision.Action, Unchanged: !moves, Newest: newest != nil, NewerInTarget: newerInTarget, Files: filesApplied(facts.Input.Source.Files, decision.Files)}
	stop = r.progress(engine.StageApply, started, nil)
	defer stop()
	// First of all, and also when no row moves, since the records are
	// written then too: from here to the commit no migration can start.
	if err := state.HoldVersion(ctx, control, r.LockWait); err != nil {
		return r.versionFailure(err)
	}
	// The change summary: a group replace pipeline counts its groups, on a
	// first run and with an empty extract too.
	// The rows inserted are those of the load table.
	change := changed{inserted: loadedRows}
	groupBy := r.groupBy(def)
	if groupBy != nil {
		change.groups = new(int64)
	}
	// A file that gave no row brings no group to replace, so the groups its
	// name gives are deleted here, whether or not any row moves.
	emptied, err := r.deleteEmptied(ctx, control, facts, decision, loadDef.Spelled(groupBy), filesRead)
	if err != nil {
		control.Rollback()
		return r.applyFailure(err, "could not delete from %s the rows of the data files that hold none now", target)
	}
	if moves {
		if err := r.apply(ctx, control, decision, swap, facts.Input.Target.ClusteredIndex, load, loadDef, loadDef.Spelled(groupBy), loadDef.Spelled(key), &change); err != nil {
			control.Rollback()
			if swap == engine.ActionCreateTable {
				return r.createFailure(err)
			}
			return r.applyFailure(err, "could not change %s", target)
		}
	}
	change.deleted += emptied
	r.applied.Unchanged = !moves && emptied == 0
	applyMS := time.Since(started).Milliseconds()
	// A first run, an append and a group replace discard nothing: a
	// replaced group's rows are deleted, which the summary counts. A later
	// full run and a full refresh discard what the target held, counted
	// from table metadata before the run.
	discards := swap == engine.ActionTruncateAndSwitch || swap == engine.ActionReplaceTable
	if discards && facts.Input.Target.Rows != nil {
		change.deleted = *facts.Input.Target.Rows
	}
	var readTo *string
	if watermark != nil {
		readTo = watermark.Value
	}
	lateCount, furthestLate := late.recorded()
	err = state.Succeed(ctx, control, r.RunID, r.Pipeline.Name, state.Success{
		Discarded:     discards,
		Stages:        state.Stages{ExtractMS: r.result.ExtractMS, CheckMS: r.result.CheckMS, LoadMS: r.result.LoadMS, ApplyMS: &applyMS},
		RowsExtracted: rows, RowsInserted: change.inserted, RowsDeleted: change.deleted, GroupsReplaced: change.groups, GroupBy: groupBy,
		TotalRows:        totalRows(swap, facts.Input.Target.Rows, change.deleted, change.inserted),
		DefinitionChange: r.applied.DefinitionChange,
		ReadTo:           readTo, LateRows: lateCount, FurthestLate: furthestLate,
		Sweep: r.result.Sweep, Files: r.filesRead(),
	})
	if err == nil {
		managed := state.Target{
			Project: r.Project, Target: target.Key(), Pipeline: r.Pipeline.Name,
			Strategy: r.Pipeline.File.Strategy, GroupBy: groupBy,
		}
		if len(key) > 0 {
			managed.Key = key
		}
		err = state.RecordTarget(ctx, control, managed, r.RunID)
	}
	if err == nil {
		err = state.ReplaceLoadState(ctx, control, r.Project, target.Key(), r.Pipeline.Name, r.RunID, watermark, r.filesSource(facts.Address))
	}
	if err == nil && decision.Files != nil {
		err = state.RecordLoadedFiles(ctx, control, r.Project, target.Key(), r.Pipeline.Name, r.RunID, filesLoaded(decision.Files, filesRead))
	}
	if err == nil {
		now := definitionAfter(facts.Input.Target, decision, swap, loadDef, moves)
		if recorded != nil {
			now.KeepSourceTypes(*recorded, def.Names()[:facts.Input.Source.FromTarget])
		}
		err = r.recordDefinition(ctx, control, recorded, now)
	}
	if f := r.commit(ctx, control, err); f != nil {
		return f
	}
	stop()
	// Every way but the swap by TRUNCATE and SWITCH dropped or renamed the
	// load table in the commit.
	if !moves || swap != engine.ActionTruncateAndSwitch {
		r.gone(load)
	}
	// The change summary is the result's once it is committed.
	r.result.RowsInserted, r.result.RowsDeleted, r.result.GroupsReplaced = &change.inserted, &change.deleted, change.groups
	r.result.ApplyMS = &applyMS
	if watermark != nil {
		r.result.Watermark.Value = watermark.Value
		r.result.Watermark.LateRows, r.result.Watermark.FurthestLate = lateCount, furthestLate
	}
	r.warnOfLateRows(late)
	r.emit(engine.StageApply, applyMS, change.inserted)
	return nil
}

// commit commits the control transaction, unless what was to be recorded in
// it failed with an error: then, and when the commit does not land, it is
// rolled back and the pipeline run fails.
func (r *run) commit(ctx context.Context, control *mssql.Tx, err error) *failure {
	if err == nil {
		err = r.reached(ctx, beforeCommit, control)
	}
	if err == nil {
		// A run that was cancelled sends no COMMIT: it rolls back.
		err = ctx.Err()
	}
	if err == nil {
		err = control.Commit(ctx)
		if err == nil {
			if injected := r.reached(ctx, afterCommit, control); injected != nil {
				err = &mssql.CommitError{Err: injected}
			}
		}
		// A COMMIT that was sent and answered with an error may have landed
		// all the same: the pipeline run's row, which commits with the
		// change to the target or not at all, says which.
		var sent *mssql.CommitError
		if errors.As(err, &sent) {
			return r.resolve(ctx, sent.Err)
		}
	}
	if err != nil {
		control.Rollback()
		return r.applyFailure(err, "could not record the pipeline run with the change to %s", r.Target)
	}
	return nil
}

// sayDecided logs what the decision has to say before a row is read: where a
// merge starts to read, and a warning when that is not where the author would
// expect it.
func (r *run) sayDecided(in plan.Input, decision plan.Decision) {
	for _, w := range decision.Warnings {
		r.warnOf(w.Code, "%s", w.Message)
	}
	if decision.Reread != "" {
		r.say(engine.LevelInfo, "%s", decision.Reread)
	}
	if decision.Sweep != nil {
		r.say(engine.LevelInfo, "%s", decision.Sweep.Says(in, decision.Watermark))
	}
}

// readNothing ends a pipeline run whose file set is empty where that is no
// failure: it succeeds, and records that. The target, its row and its load
// state stay as they are, and none is created, but for two things of a list
// that is there: the listing of a loaded file that moved while its bytes did
// not, and the record beside the list where the source moved or its files are
// read another way, so that the run's warning is given once.
func (r *run) readNothing(ctx context.Context, control *mssql.Tx, facts Facts, set *plan.FileSet) *failure {
	held, files := facts.Input.Target.Rows, facts.Input.Source.Files
	if err := state.HoldVersion(ctx, control, r.LockWait); err != nil {
		return r.versionFailure(err)
	}
	r.applied = Applied{ReadNothing: true}
	if set != nil {
		r.applied.Files = &FilesApplied{Loaded: set.Loaded, Settling: set.Settling}
	}
	var none int64
	err := state.Succeed(ctx, control, r.RunID, r.Pipeline.Name, state.Success{TotalRows: held, Files: r.filesRead()})
	if err == nil && set != nil && len(set.Relisted) > 0 {
		err = state.RecordLoadedFiles(ctx, control, r.Project, r.Target.Key(), r.Pipeline.Name, r.RunID, filesLoaded(set, nil))
	}
	if err == nil && files != nil && files.RecordsAnew() {
		err = state.ReplaceFilesSource(ctx, control, r.Project, r.Target.Key(), r.Pipeline.Name, r.RunID, *r.filesSource(facts.Address))
	}
	if f := r.commit(ctx, control, err); f != nil {
		return f
	}
	r.result.RowsExtracted, r.result.RowsInserted, r.result.RowsDeleted = &none, &none, &none
	return nil
}

// recordRead records, for a merge, where its read starts and why. It is
// written outside the control transaction, so that it stays however the
// pipeline run ends.
func (r *run) recordRead(ctx context.Context, in plan.Input, decision plan.Decision) *failure {
	if r.Pipeline.File.Strategy != project.StrategyMerge {
		return nil
	}
	var from *string
	reason := engine.ReadNoWatermark
	switch w := decision.Watermark; {
	case w != nil:
		from, reason = w.From, w.Reason
	case decision.Files == nil:
	case decision.FirstRun:
		reason = engine.ReadFirstRun
	case r.FullRefresh:
		reason = engine.ReadFullRefresh
	case r.Reread:
		// Every matching file is read for it, loaded ones too.
		reason = engine.ReadReread
	case in.Source.Files.List == nil:
		reason = engine.ReadLoadedFilesMissing
	default:
		reason = engine.ReadNewFiles
	}
	if err := state.Read(ctx, state.WithLockWait(r.Environment, r.LockWait), r.RunID, r.Pipeline.Name, from, reason); err != nil {
		return r.recordsFailure(err, "could not record what %s reads", r.Pipeline.Name)
	}
	return nil
}

// FilesApplied counts the data files of a pipeline run that succeeded, as
// its closing line gives them.
type FilesApplied struct {
	// New and Changed are the files read, by why, and Loaded the matching
	// files left out as loaded files.
	New, Changed, Loaded int
	// Settling are the matching files left for a later run, since they are
	// still within their settling time.
	Settling int
	// GroupReadAgain are the loaded files read again with their group, and
	// Accepted those of them that were accepted files.
	GroupReadAgain, Accepted int
	// Reread are the loaded files a reread read.
	Reread int
}

func filesApplied(files *plan.Files, set *plan.FileSet) *FilesApplied {
	if files == nil || set == nil {
		return nil
	}
	out := &FilesApplied{Loaded: set.Loaded, Settling: set.Settling}
	for _, file := range set.Read {
		switch {
		case file.Reason == engine.FileChanged:
			out.Changed++
		case file.Reason == engine.FileGroupReadAgain:
			out.GroupReadAgain++
		case file.Reason == engine.FileReread:
			out.Reread++
		case file.Reason == engine.FileAccepted && !set.Replaces:
			out.Accepted++
		default:
			out.New++
		}
	}
	return out
}

// filesLoaded is what a successful pipeline run changes in the list of loaded
// files: the files it read, and the listing of those whose listing alone
// moved.
func filesLoaded(set *plan.FileSet, read []extract.HashedFile) state.FilesLoaded {
	out := state.FilesLoaded{Replace: set.Replaces, Gone: set.Gone}
	for _, file := range read {
		out.Read = append(out.Read, state.LoadedFile{
			Name: file.Name, Size: file.Size, Modified: file.Modified, ETag: file.ETag, SHA256: file.SHA256, Rows: file.Rows,
		})
	}
	for _, file := range set.Relisted {
		out.Listed = append(out.Listed, state.LoadedFile{Name: file.Name, Size: file.Size, Modified: file.Modified, ETag: file.ETag})
	}
	return out
}

// filesSource is the record beside the list of loaded files: where the data
// files are and how the pipeline reads them; nil for a pipeline that reads
// none.
func (r *run) filesSource(address *extract.Address) *state.FilesSource {
	if address == nil {
		return nil
	}
	return FilesSource(*address, r.Pipeline)
}

// settled fails a pipeline run that read a file which was modified between
// the listing and the read, and so has not gone unmodified for the settling
// time: what was read may be a part of it. The bytes a file was read from
// have the modified time of FilesRead, whatever the listing said.
//
// It finds a local file only, whose modified time is read again just before
// its bytes are. A fetched file never reaches it changed: the extract lists a
// source's files again once they are fetched and fails on any whose size or
// modified time differs from the first listing (ADR 0020), so the time in
// FilesRead is the time the file was decided on, and it holds here by that.
// The one rule for a fetched file is that comparison, with or without a
// settling time.
func (r *run) settled(files *plan.Files, read []extract.HashedFile) *failure {
	for _, file := range read {
		if files.Settling(plan.File{Name: file.Name, Modified: file.Modified}) {
			return fail(engine.FailExtractFailed,
				"the data file %s was modified after it was listed, at %s, and settled_for: %s has a run leave it until it has gone unmodified that long; nothing is loaded: run again once it has settled",
				file.Name, file.Modified.UTC().Format("2006-01-02 15:04:05 UTC"), r.Pipeline.File.SettledFor)
		}
	}
	return nil
}

// warnOfSameContent warns of each data file an append read under a new name
// whose bytes are those of a loaded file: it is a new file and is loaded
// (ADR 0021), and its rows may be in the target twice, and of each that has
// the content of another file the same run read. A file with no rows is
// passed over.
func (r *run) warnOfSameContent(files *plan.Files, set *plan.FileSet, read []extract.HashedFile) {
	if r.Pipeline.File.Strategy != project.StrategyAppend {
		return
	}
	// Where the run's files become the whole list there is no loaded file
	// to compare with, and its own files are compared all the same.
	var names []string
	if !set.Replaces {
		names = slices.Sorted(maps.Keys(files.List))
	}
	// first is the first file of this run that had each content.
	first := map[string]string{}
	for _, file := range read {
		if file.Rows == 0 {
			continue
		}
		for _, name := range names {
			if name != file.Name && files.List[name].SHA256 == file.SHA256 {
				r.warnOf(engine.WarnSameContentLoaded,
					"the data file %s has the same content as the loaded file %s: it is a new file and its %s are loaded, so %s may hold them twice",
					file.Name, name, numtext.Count(file.Rows, "row"), r.Target)
				break
			}
		}
		// Two new files of one run load twice as surely: the list is not
		// asked for it.
		if other, twice := first[file.SHA256]; twice {
			r.warnOf(engine.WarnSameContentLoaded,
				"the data file %s has the same content as the data file %s, which this run reads as well: both are new files and the %s of each are loaded, so %s holds them twice",
				file.Name, other, numtext.Count(file.Rows, "row"), r.Target)
			continue
		}
		first[file.SHA256] = file.Name
	}
}

// rereadWait is how long the re-read of a pipeline run's row waits for a
// control transaction the server has not ended yet; shorter when the run
// was cancelled.
const (
	rereadWait            = 30 * time.Second
	interruptedRereadWait = time.Second
)

// resolve finds out what became of a commit that returned an error, by
// reading the pipeline run's row again on a fresh connection. It returns
// nil when the row says succeeded: the commit landed. A row still running
// means it did not, and the pipeline run fails as any failed apply does.
// When the row cannot be read the outcome is unknown: nothing is dropped
// and the caller writes nothing, so the row stays as it is.
func (r *run) resolve(ctx context.Context, commitErr error) *failure {
	read, wait := ctx, rereadWait
	if ctx.Err() != nil {
		var cancel context.CancelFunc
		read, cancel = mssql.AfterStop(ctx, interruptedDropLimit)
		defer cancel()
		wait = interruptedRereadWait
	}
	outcome, err := "", errors.New("this pipeline run has no way to read it")
	if r.Recorded != nil {
		outcome, err = r.Recorded(read, wait)
	}
	switch {
	case err != nil:
		// Whatever is left of the load table, the next run of the pipeline
		// drops: a drop now would wait behind a transaction still in doubt.
		r.made = nil
		return fail(engine.FailOutcomeUnknown,
			"the commit of the change to %s returned an error (%v) and the pipeline run's row could not be read again (%v): outcome unknown, check `status`",
			r.Target, commitErr, err)
	case outcome == string(engine.OutcomeSucceeded):
		r.warn("the commit of the change to %s returned an error, and the pipeline run's row says it landed: %v", r.Target, commitErr)
		return nil
	default:
		return r.applyFailure(commitErr, "the commit of the change to %s did not land", r.Target)
	}
}

// changed is what a pipeline run changed in its target, counted.
type changed struct {
	// inserted is the rows of the load table, which are the rows the target
	// gained. It is not the rows extracted, which is what the source gave.
	inserted int64
	// deleted is the rows removed: those of replaced groups or replaced by
	// their key, and all the target held where the run discarded them.
	deleted int64
	// groups is the groups present in the extract; nil unless the strategy
	// is group replace.
	groups *int64
}

// totalRows is how many rows the target holds after the change: those just
// loaded where they are all it holds, and otherwise those it held before,
// less the deleted and plus the inserted. It is worked out because reading
// table metadata in the control transaction, after its own DDL, deadlocks
// with other pipeline runs.
//
// before was read once the target's lock was held, and SQL Server gives it as
// approximate: it may be fewer than the rows deleted, and the target holds at
// least the rows inserted. It is nil when it was not read, and so is the total
// then.
func totalRows(how engine.Action, before *int64, deleted, inserted int64) *int64 {
	if !how.InPlace() {
		return &inserted
	}
	if before == nil {
		return nil
	}
	total := max(*before-deleted, 0) + inserted
	return &total
}

// applyFailure is a failure inside the control transaction: lock_timeout
// when a statement waited longer than the lock wait for a lock another
// session holds, apply_failed for anything else.
func (r *run) applyFailure(err error, format string, args ...any) *failure {
	if mssql.LockTimedOut(err) {
		what := fmt.Sprintf(format, args...)
		return failWith(engine.FailLockTimeout, err,
			"%s: another session held a lock for longer than the %s scoot waits (the environment's lock_wait_seconds), and scoot never kills a reader",
			what, seconds(r.LockWait))
	}
	return failWith(engine.FailApplyFailed, err, format, args...)
}

// createFailure is applyFailure where the change was to make the target. Nobody
// reads a table that is not there yet, so a wait that ran out was for something
// else (#283): the load table, which gets the target's name; another run's
// TRUNCATE and SWITCH, which sp_rename waits for whatever table of the database
// they are on; or SQL Server itself, which compiles sp_rename once for each
// database and for one session of the whole server at a time, so that first
// runs in many databases queue there for about half a second each.
func (r *run) createFailure(err error) *failure {
	if mssql.LockTimedOut(err) {
		return failWith(engine.FailLockTimeout, err,
			"could not create %s: another session held a lock for longer than the %s scoot waits (the environment's lock_wait_seconds). "+
				"For a new table that is a session using the load table, one changing any table of the database, as another run's swap does, "+
				"or many first runs in other databases of the server, which SQL Server lets through one at a time. Run it again",
			r.Target, seconds(r.LockWait))
	}
	return r.applyFailure(err, "could not change %s", r.Target)
}

// versionFailure is a check of the state schema's version that did not pass.
// Neither check is made after the target was touched.
func (r *run) versionFailure(err error) *failure {
	var engErr *engine.Error
	if errors.As(err, &engErr) && engErr.Code == engine.CodeStateSchemaNewer {
		return fail(engine.FailStateSchemaNewer, "%s: nothing was changed in %s, run a newer engine", engErr.Message, r.Target)
	}
	return r.recordsFailure(err, "could not check the state schema's version")
}

// recordsFailure is a read of scoot's records that failed before the target
// was touched, and the words say what could not be read: lock_timeout when it
// waited too long for whoever holds them, as a migration does, apply_failed
// for anything else. The error itself says who that may be, and for how long.
func (r *run) recordsFailure(err error, format string, args ...any) *failure {
	code := engine.FailApplyFailed
	if mssql.LockTimedOut(err) {
		code = engine.FailLockTimeout
	}
	return failWith(code, err, "%s, and nothing was changed in %s", fmt.Sprintf(format, args...), r.Target)
}

func seconds(d time.Duration) string {
	if d == time.Second {
		return "1 second"
	}
	return fmt.Sprintf("%d seconds", int64(d/time.Second))
}

// apply changes the target inside the control transaction, as the decision
// says. Any error leaves the transaction dead: nothing of it commits.
//
// how is the way the load table reaches the target: the decision's action,
// or for a full refresh the swap of full it takes. live is the target's
// clustered index as it is. def is the load table's definition, and groupBy
// and key are the grouping columns and the merge key as it spells them.
func (r *run) apply(ctx context.Context, control *mssql.Tx, decision plan.Decision, how engine.Action, live *definition.Index, load definition.Table, def definition.Definition, groupBy, key []string, change *changed) error {
	target := r.Target
	if groupBy != nil {
		// The groups present in the extract, counted where they are matched:
		// the server decides what one group is.
		counted, err := control.Query(ctx, definition.CountGroups(load, groupBy))
		if err != nil {
			return err
		}
		if len(counted) != 1 || len(counted[0]) != 1 {
			return fmt.Errorf("counting the groups of %s gave no count", load)
		}
		*change.groups = mssql.Int(counted[0][0])
	}
	var swap []string
	switch how {
	case engine.ActionCreateTable:
		// A first run: the load table becomes the target.
		swap = []string{definition.RenameTable(load, target.Name)}
	case engine.ActionTruncateAndSwitch:
		// The definition unchanged: the table keeps its identity, and
		// so its grants and the views over it. The emptied load table goes
		// after the commit: TRUNCATE can leave this transaction a shared
		// lock that every DROP TABLE in the database wants to itself, so a
		// drop here deadlocks with another run's (#281).
		swap = []string{definition.TruncateTable(target), definition.SwitchTable(load, target)}
	case engine.ActionReplaceTable:
		// A definition change: the load table replaces the table.
		swap = []string{definition.DropTable(target), definition.RenameTable(load, target.Name)}
		r.applied.DefinitionChange = definition.Summary(decision.Changes)
	}
	if swap != nil {
		for _, statement := range swap {
			if _, err := control.Exec(ctx, statement); err != nil {
				return err
			}
		}
		return nil
	}
	// A column the extract gained is added to the table first, at the end:
	// the rows it holds are given NULL.
	var applied []string
	for _, c := range decision.Changes {
		if c.Change != engine.ChangeColumnAdded {
			continue
		}
		if _, err := control.Exec(ctx, definition.AddColumn(target, *c.To)); err != nil {
			return err
		}
		applied = append(applied, fmt.Sprintf("added column %s %s", c.Column, c.To.Type))
	}
	// A changed or removed clustered index is rebuilt on the target itself,
	// just before the move and in its commit: the index that is there goes,
	// and the declared one, which may name a column just added, is built.
	for _, c := range decision.Changes {
		if c.Change != engine.ChangeClusteredIndexChanged {
			continue
		}
		if live != nil {
			if _, err := control.Exec(ctx, definition.DropClusteredIndex(target, *live)); err != nil {
				return err
			}
		}
		if decision.ClusteredIndex != nil {
			if _, err := control.Exec(ctx, definition.CreateClusteredIndex(target, def.Spelled(decision.ClusteredIndex))); err != nil {
				return err
			}
		}
		applied = append(applied, definition.Summary([]definition.Change{c}))
	}
	r.applied.DefinitionChange = strings.Join(applied, "; ")
	// Group replace: the target's rows of every group present in the load
	// table go first, in the commit that brings their replacements.
	// Merge: so do the rows whose key the load table holds.
	var gone string
	switch decision.Action {
	case engine.ActionReplaceGroups:
		gone = definition.DeleteGroups(target, load, groupBy)
	case engine.ActionMerge:
		gone = definition.DeleteKeys(target, load, key)
	}
	if gone != "" {
		deleted, err := control.Exec(ctx, gone)
		if err != nil {
			return err
		}
		change.deleted = deleted
	}
	// Every row of the load table is added to the target, which sorts them
	// into its own index. The load table goes in the same commit.
	if _, err := control.Exec(ctx, definition.InsertFrom(target, load, def)); err != nil {
		return err
	}
	_, err := control.Exec(ctx, definition.DropTable(load))
	return err
}

// check is the check before writing. The extract is tested where it is
// staged; the only thing asked of the server is what the target database's
// default code page holds, once, when an overridden char or varchar column
// is to be tested against it.
//
// says words what the rows offend.
func (r *run) check(ctx context.Context, stage string, def definition.Definition, key []string, newest *newestRow, target plan.Target, says func([]definition.Violation) definition.Report) *failure {
	var page *definition.CodePage
	if def.NeedsCodePage() {
		holds, err := r.Environment.CodePage(ctx, target.Collation)
		if err != nil {
			return failWith(engine.FailCheckFailed, err,
				"the check before writing could not be made: the server did not say which characters code page %d, the default of the database %s, holds",
				target.CodePage, r.Target.Database)
		}
		page = &definition.CodePage{Number: target.CodePage, Database: r.Target.Database, Collation: target.Collation, Holds: holds}
	}
	violations, err := Check(ctx, r.DB, stage, def, key, newest.watermark(), page, newest.farAhead()...)
	if err != nil {
		return fail(engine.FailCheckFailed, "the check before writing could not be made: %v", err)
	}
	if len(violations) > 0 {
		return failOver(says(violations))
	}
	return nil
}

// filling is a table a pipeline run fills beside its target, on the target's
// instance: the load table, or another of the same sort.
type filling struct {
	table definition.Table
	// called is what a message calls it: the load table.
	called string
	// def is its definition, and from the column of the staged table that
	// fills each of its columns.
	def  definition.Definition
	from []string
}

// load creates such a table and fills it, each of its columns from the staged
// column named for it: one scan of the staged table, written over the load's
// connections, each one atomic bulk copy (mssql.Server.Load). A load that
// fails or is cancelled leaves only the table, which is dropped.
func (r *run) load(ctx context.Context, to filling, stage string, rows int64, createSchema bool) *failure {
	table := to.table
	if createSchema {
		if _, err := r.Environment.Exec(ctx, definition.CreateSchema(table.Database, table.Schema)); err != nil {
			return failWith(engine.FailLoadFailed, err, "could not create the schema %s.%s", table.Database, table.Schema)
		}
	}
	r.made = append(r.made, table)
	if _, err := r.Environment.Exec(ctx, definition.CreateTable(table, to.def)); err != nil {
		return failWith(engine.FailLoadFailed, err, "could not create %s %s", to.called, table)
	}

	quoted := make([]string, len(to.from))
	for i, name := range to.from {
		quoted[i] = sqltext.DuckName(name)
	}
	_, err := r.Environment.Load(ctx, r.DB, mssql.Load{
		Database: table.Database, Schema: table.Schema, Table: table.Name, Columns: to.def.Names(),
		Query: fmt.Sprintf("SELECT %s FROM %s", strings.Join(quoted, ", "), sqltext.DuckName(stage)),
		Rows:  rows, Connections: r.LoadConnections,
	})
	if err != nil {
		return failWith(engine.FailLoadFailed, err, "the load into %s failed", table)
	}
	return nil
}

// gone says a table the pipeline run made is no longer there to drop.
func (r *run) gone(table definition.Table) {
	r.made = slices.DeleteFunc(r.made, func(made definition.Table) bool { return made == table })
}

// repeated words the failure of a table that has one key on more than one
// row: keys are some of the total such keys.
type repeated func(def definition.Definition, key []string, total int64, keys []definition.RepeatedKey) definition.Report

// repeatedInExtract is that for the load table, whose rows are the extract's.
// newestBy is the watermark column when only the newest row of each key is
// left, and empty otherwise: what is left of one key is then a tie.
func (r *run) repeatedInExtract(newestBy string) repeated {
	return func(def definition.Definition, key []string, total int64, keys []definition.RepeatedKey) definition.Report {
		if newestBy != "" {
			return definition.KeysTied(r.Target.String(), def, key, newestBy, total, keys)
		}
		return definition.KeysRepeated(r.Target.String(), def, key, total, keys)
	}
}

// oneRowForEachKey fails a merge of which a filled table has one key on more
// than one row. The server is asked, and not DuckDB, because only the server
// compares as the target's collation does: a1 and A1 may be one key there.
// Run drops the table once the control transaction has ended.
func (r *run) oneRowForEachKey(ctx context.Context, in filling, key []string, says repeated) *failure {
	rows, err := r.Environment.Query(ctx, definition.RepeatedKeys(in.table, in.def, key, shownValues))
	if err != nil {
		return failWith(engine.FailLoadFailed, err, "could not test %s %s for one key on more than one row", in.called, in.table)
	}
	if len(rows) == 0 {
		return nil
	}
	found := make([]definition.RepeatedKey, len(rows))
	for i, row := range rows {
		found[i].Rows = mssql.Int(row[1])
		for _, value := range row[2:] {
			found[i].Values = append(found[i].Values, mssql.String(value))
		}
	}
	return failOver(says(in.def, key, mssql.Int(rows[0][0]), found))
}

// noUnlikeKey fails a merge that would replace a row of the target whose key
// only compares as equal to the extract's, as a1 and A1 may: they may be two
// rows, and one would be lost. The target is read in the control transaction,
// under the target's lock and the lock wait, and is not touched.
//
// A reread was asked for by someone and has read every key of the source, so
// it may replace such a row, and says which. That the source holds both keys
// was ruled out before: by oneRowForEachKey, and where only the newest row of
// a key was kept by oneWayForEachKey.
func (r *run) noUnlikeKey(ctx context.Context, control *mssql.Tx, load definition.Table, def definition.Definition, key []string) *failure {
	total, unlike, f := r.unlikeKeys(ctx, control, definition.UnlikeKeys(r.Target, load, def, key, shownValues), key)
	switch {
	case f != nil || total == 0:
		return f
	case r.Reread:
		r.warn("%s", definition.KeysReplaced(r.Target.String(), def, key, total, unlike))
		return nil
	}
	return failOver(definition.KeysUnlike(r.Target.String(), def, key, total, unlike))
}

// twoWays words the failure of a table that holds one key in two ways: keys
// are some of the total such keys.
type twoWays func(def definition.Definition, key []string, total int64, keys []definition.TwoWays) definition.Report

// twoWaysInExtract is that for the load table, whose rows are the extract's.
func (r *run) twoWaysInExtract(def definition.Definition, key []string, total int64, keys []definition.TwoWays) definition.Report {
	return definition.KeysWrittenInTwoWays(r.Target.String(), def, key, total, keys)
}

// oneWayForEachKey fails a merge that keeps the newest row of each key, of
// which a filled table has one key in two ways that only compare as equal:
// they may be two rows, and the older would be dropped. It is asked before
// keepNewest, after which nothing shows that the source holds both.
func (r *run) oneWayForEachKey(ctx context.Context, in filling, key []string, says twoWays) *failure {
	query := definition.KeysInTwoWays(in.table, in.def, key, shownValues)
	if query == "" {
		return nil
	}
	rows, err := r.Environment.Query(ctx, query)
	if err != nil {
		return failWith(engine.FailLoadFailed, err, "could not test %s %s for one key written in two ways", in.called, in.table)
	}
	if len(rows) == 0 {
		return nil
	}
	keys := make([]definition.TwoWays, len(rows))
	for i, row := range rows {
		values := texts(row[1:])
		keys[i] = definition.TwoWays{One: values[:len(key)], Other: values[len(key):]}
	}
	return failOver(says(in.def, key, mssql.Int(rows[0][0]), keys))
}

// unlikeKeys runs a query of keys that only compare as equal, and returns how
// many there are and those it shows. An empty query finds none.
func (r *run) unlikeKeys(ctx context.Context, control *mssql.Tx, query string, key []string) (int64, []definition.UnlikeKey, *failure) {
	if query == "" {
		return 0, nil, nil
	}
	rows, err := control.Query(ctx, query)
	if err != nil {
		return 0, nil, r.applyFailure(err, "could not compare the keys of the extract with those %s holds", r.Target)
	}
	if len(rows) == 0 {
		return 0, nil, nil
	}
	unlike := make([]definition.UnlikeKey, len(rows))
	for i, row := range rows {
		values := texts(row[1:])
		unlike[i] = definition.UnlikeKey{Loaded: values[:len(key)], Held: values[len(key):]}
	}
	return mssql.Int(rows[0][0]), unlike, nil
}

// texts is the values of a row of a result as text.
func texts(row []any) []string {
	values := make([]string, len(row))
	for i, value := range row {
		values[i] = mssql.String(value)
	}
	return values
}

// buildIndex builds the clustered index on the filled load table, on a
// connection of the pool and outside the control transaction, so the swap
// that follows has no index to build. With no key the load table stays a
// heap.
func (r *run) buildIndex(ctx context.Context, load definition.Table, key []string) *failure {
	if key == nil {
		return nil
	}
	if _, err := r.Environment.Exec(ctx, definition.CreateClusteredIndex(load, key)); err != nil {
		return failWith(engine.FailLoadFailed, err, "could not build the clustered index on the load table %s", load)
	}
	return nil
}

// dropMade drops the tables the pipeline run made that may still be there,
// once the control transaction has ended: what a failed pipeline run left, or
// the load table a swap by SWITCH emptied. It is best effort: a failure is a
// warning, and the next run of the pipeline drops the leftover. It runs
// whatever became of the pipeline run's context, for a shorter time when that
// was cancelled.
//
// The target's lock went with the control transaction and is taken again for
// the drop. Whoever holds it by now is another run of the target, and the
// tables' names are that run's. After a cancel it may also be this pipeline
// run's own control transaction: a statement of it whose cancel the server
// did not confirm had its connection closed, and the server holds the lock
// until it has rolled the transaction back. The warning then names both.
func (r *run) dropMade(ctx context.Context) {
	if len(r.made) == 0 {
		return
	}
	made := r.made
	r.made = nil
	limit, lockWait := failedDropLimit, failedDropLockWait
	holder := fmt.Sprintf("another run holds the lock on %s", r.Target)
	if ctx.Err() != nil {
		limit, lockWait = interruptedDropLimit, interruptedDropLockWait
		holder = fmt.Sprintf("the lock on %s is still held, by this run's own transaction while SQL Server rolls it back or by another run", r.Target)
	}
	// A stopped run whose limit has come asks the server nothing more.
	if gaveUp := mssql.StopGaveUp(ctx); gaveUp != nil {
		for _, table := range made {
			r.warn("%s %s was not dropped, because %v; the next run of the pipeline drops it", r.called(table), table, gaveUp)
		}
		return
	}
	// After a cancel the drop does not last past the limit of the stop as a
	// whole; a run that was not cancelled has no such limit.
	ctx, cancel := mssql.AfterStop(ctx, limit)
	defer cancel()
	dropWait := limit - 500*time.Millisecond
	granted, err := r.dropLocked(ctx, made, lockWait, dropWait)
	if err != nil && ctx.Err() == nil && !mssql.LockTimedOut(err) {
		// Once more, as for a write of the records: the pool's connection may
		// have died unseen. After a wait for a lock it would only wait again.
		granted, err = r.dropLocked(ctx, made, lockWait, dropWait)
	}
	for _, table := range made {
		called := r.called(table)
		switch {
		case err != nil:
			r.warn("%s %s could not be dropped; the next run of the pipeline drops it: %v", called, table, err)
		case !granted:
			r.warn("%s %s was not dropped, because %s; the next run of the pipeline drops it", called, table, holder)
		}
	}
}

// called is what a warning calls a table the pipeline run made.
func (r *run) called(table definition.Table) string {
	if table != definition.LoadTable(r.Target) {
		return "the key table"
	}
	return "the load table"
}

// dropLocked drops tables in a transaction that holds the target's lock, and
// reports whether the lock was granted within lockWait. The drop waits up to
// dropWait for whoever holds a table.
func (r *run) dropLocked(ctx context.Context, tables []definition.Table, lockWait, dropWait time.Duration) (granted bool, err error) {
	tx, err := r.Environment.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if granted, err = tx.Lock(ctx, state.TargetLock(r.Target.Key()), lockWait); err != nil || !granted {
		return false, err
	}
	if err := tx.SetLockTimeout(ctx, dropWait); err != nil {
		return true, err
	}
	for _, table := range tables {
		if _, err := tx.Exec(ctx, definition.DropTable(table)); err != nil {
			return true, err
		}
	}
	return true, tx.Commit(ctx)
}

// groupBy is the pipeline's grouping columns in the extract's spelling, or
// nil when its strategy has none.
func (r *run) groupBy(def definition.Definition) []string {
	if r.Pipeline.File.Strategy != project.StrategyGroupReplace {
		return nil
	}
	return append([]string{}, def.Spelled(r.Pipeline.File.GroupBy)...)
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

// chunkFinished reports one chunk of a chunked extract that finished: one
// log line for each, with its chunk value, its rows and its seconds.
func (r *run) chunkFinished(chunk extract.Chunk) {
	if r.Emit == nil {
		return
	}
	ms := chunk.Took.Milliseconds()
	r.Emit(engine.Event{
		Event: engine.EventChunkFinished, Level: engine.LevelInfo,
		RunID: &r.RunID, Pipeline: &r.Pipeline.Name, Rows: &chunk.Rows, DurationMS: &ms,
		Message: fmt.Sprintf("chunk %s finished: %s in %.1f s", chunk.Value, numtext.Count(chunk.Rows, "row"), chunk.Took.Seconds()),
	})
}

// fileFinished reports one data file that was read to its end: one log line
// for each, with its name, its rows, its bytes, its seconds and the rows its
// rules dropped, in all and by each rule. It counts the file as read. The
// count of each rule is logged and never recorded: a rule's name can hold
// the author's drop_rows text, and scoot's records hold no text from a sheet.
func (r *run) fileFinished(file extract.FileRead) {
	r.files.Add(1)
	var dropped int64
	var byRule map[string]int64
	var said []string
	for _, d := range file.Dropped {
		if byRule == nil {
			byRule = map[string]int64{}
		}
		dropped += d.Rows
		// A text listed twice in drop_rows is one rule by its name.
		byRule[d.Rule] += d.Rows
		if d.Rows > 0 {
			said = append(said, fmt.Sprintf("%d by %s", d.Rows, d.Rule))
		}
	}
	r.dropped.Add(dropped)
	if r.Emit == nil {
		return
	}
	ms := file.Took.Milliseconds()
	message := fmt.Sprintf("file %s finished: %s, %s in %.1f s", file.Name, numtext.Count(file.Rows, "row"), numtext.Count(file.Bytes, "byte"), file.Took.Seconds())
	if dropped > 0 {
		message += fmt.Sprintf("; %s dropped (%s)", numtext.Count(dropped, "row"), strings.Join(said, ", "))
	}
	r.Emit(engine.Event{
		Event: engine.EventFileFinished, Level: engine.LevelInfo,
		RunID: &r.RunID, Pipeline: &r.Pipeline.Name, File: &file.Name, Rows: &file.Rows, Bytes: &file.Bytes, DurationMS: &ms,
		RowsDropped: &dropped, Dropped: byRule,
		Message: message,
	})
}

// filesFetched reports the fetch of a file set, once it is whole: one log
// line, with how many data files, their bytes and its seconds.
func (r *run) filesFetched(fetched extract.Fetched) {
	if r.Emit == nil {
		return
	}
	ms := fetched.Took.Milliseconds()
	r.Emit(engine.Event{
		Event: engine.EventFilesFetched, Level: engine.LevelInfo,
		RunID: &r.RunID, Pipeline: &r.Pipeline.Name, Files: &fetched.Files, Bytes: &fetched.Bytes, DurationMS: &ms,
		Message: fmt.Sprintf("fetched %s, %s in %.1f s", numtext.Count(fetched.Files, "file"), numtext.Count(fetched.Bytes, "byte"), fetched.Took.Seconds()),
	})
}

// filesRead is what a pipeline that reads data files records of them when it
// succeeds; nil for any other pipeline.
func (r *run) filesRead() *state.FilesRead {
	if !r.Pipeline.ReadsFiles() {
		return nil
	}
	read := &state.FilesRead{Read: r.files.Load(), RowsDropped: r.dropped.Load()}
	// As the closing line counts them, but that an accepted file it counts
	// apart is one read again with its group.
	if files := r.applied.Files; files != nil {
		read.Changed = int64(files.Changed)
		read.GroupReadAgain = int64(files.GroupReadAgain + files.Accepted)
		if r.Reread && files.Reread+files.Accepted > 0 {
			// Read for the reread, loaded or accepted, and in no group.
			read.GroupReadAgain = int64(files.GroupReadAgain)
			read.Reread = int64(files.Reread + files.Accepted)
		}
	}
	return read
}

// extractFailed takes note of why an extract failed, for the pipeline runs
// after this one. A source that refused the login of a new connection, made
// for a fetch whose first was lost, is not asked again in the run.
func (r *run) extractFailed(err error) {
	if said, refused := extract.LoginRefusal(err); refused {
		r.Refused.remember(r.Source.Name, said)
	}
}

// retried reports a failed attempt at an extract, or at a chunk of it, that is
// tried again: a warning, when it fails, with its own cause.
func (r *run) retried(retry extract.Retry) {
	if r.Emit == nil {
		return
	}
	of := "the extract"
	switch {
	case retry.Chunk != nil:
		of = "chunk " + *retry.Chunk
	case retry.File != "":
		of = "the data file " + retry.File
	}
	r.Emit(engine.Event{
		Event: engine.EventAttemptRetried, Level: engine.LevelWarn,
		RunID: &r.RunID, Pipeline: &r.Pipeline.Name,
		Message: fmt.Sprintf("attempt %d of %d at %s failed and is tried again on a new connection: %v", retry.Attempt, retry.Of, of, retry.Err),
	})
}

func (r *run) warn(format string, args ...any) { r.say(engine.LevelWarn, format, args...) }

// warnOf is a warning with a code from the closed set of warning codes.
func (r *run) warnOf(code engine.WarningCode, format string, args ...any) {
	if r.Emit == nil {
		return
	}
	r.Emit(engine.Event{
		Event: engine.EventLog, Level: engine.LevelWarn, Code: &code,
		RunID: &r.RunID, Pipeline: &r.Pipeline.Name, Message: fmt.Sprintf(format, args...),
	})
}

// say sends one log line of the pipeline run.
func (r *run) say(level engine.Level, format string, args ...any) {
	if r.Emit == nil {
		return
	}
	r.Emit(engine.Event{
		Event: engine.EventLog, Level: level,
		RunID: &r.RunID, Pipeline: &r.Pipeline.Name, Message: fmt.Sprintf(format, args...),
	})
}
