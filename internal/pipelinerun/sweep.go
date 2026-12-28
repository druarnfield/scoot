package pipelinerun

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// mostRanges is the most ranges of the watermark column a sweep has the
// extract read again in its one statement. Where more places hold what was
// found, ranges are joined (#321, section 3). It is the prototype's number,
// and the measurement of #321, section 10 may change it.
const mostRanges = 200

// swept is the comparison of a sweep, once it is made: what it marks the rows
// of an extract by, and what it found. It is nil for a pipeline run that
// compares nothing.
type swept struct {
	from *plan.Watermark
	// below is a column of the key table, and of the staged extract and the
	// load table of a run that read a range. It holds the watermark column's
	// value, as the source has it, of a row below the start of the ordinary
	// read: a row with a value there is one the sweep compares.
	below string
	// ranges are the ranges of the watermark column that hold what was found.
	ranges []source.Range
	// typ is the type of below in the load table, once the staged extract of
	// a run that read a range has the column.
	typ string
	// newest is the key table of a merge that keeps the newest row of each
	// key, which then holds that row alone; nil for any other merge.
	newest *definition.Table
}

// belowStart is how the value of a watermark column that is below the start
// of the ordinary read is held: its type in DuckDB and in a table on the
// target's instance, and the start as DuckDB reads it.
type belowStart struct {
	value, staged, typ, start string
}

// belowStart reads how a staged table holds the watermark column, before the
// check converts anything: a column override can round the value.
func (r *run) belowStart(ctx context.Context, stage string, w *plan.Watermark) (belowStart, error) {
	value, err := stagedValue(ctx, r.DB, stage, w.Column, w.Family)
	if err != nil {
		return belowStart{}, err
	}
	b := belowStart{value: value, staged: "TIMESTAMP", typ: "datetime2(6)"}
	switch w.Family {
	case source.FamilyNumber:
		scale, err := stagedScale(ctx, r.DB, stage, value)
		if err != nil {
			return belowStart{}, err
		}
		b.staged, b.typ = "DECIMAL(38,"+scale+")", "decimal(38,"+scale+")"
	case source.FamilyRowversion:
		b.staged, b.typ = "BLOB", "binary(8)"
		b.start = "unhex(" + sqltext.String(*w.From) + ")"
		return b, nil
	}
	// A start the present type cannot hold is no value: nothing is below it.
	b.start = "TRY_CAST(" + sqltext.String(*w.From) + " AS " + b.staged + ")"
	return b, nil
}

// markBelow gives a staged table the column below, with the watermark
// column's value in each row where that is below the start of the ordinary
// read, and returns the column's type on the target's instance.
func (r *run) markBelow(ctx context.Context, stage string, w *plan.Watermark, below string) (string, error) {
	b, err := r.belowStart(ctx, stage, w)
	if err != nil {
		return "", err
	}
	table, column := sqltext.DuckName(stage), sqltext.DuckName(below)
	if _, err := execStaged(ctx, r.DB, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, b.staged)); err != nil {
		return "", err
	}
	if _, err := execStaged(ctx, r.DB, fmt.Sprintf("UPDATE %s SET %s = %s WHERE %[3]s < %s", table, column, b.value, b.start)); err != nil {
		return "", err
	}
	return b.typ, nil
}

// connectSource connects to the pipeline's source as a run does: with the
// retries, and not at all once the source has refused a login in this run.
// unreachable is why there is no connection.
func (r *run) connectSource(ctx context.Context, progress extract.Progress) (conn *extract.Connection, unreachable string) {
	if refusal, refused := r.Refused.of(r.Source.Name); refused {
		// The answer was no, earlier in this run: asking again is another
		// bad login.
		return nil, refusal
	}
	conn, err := extract.Connect(ctx, r.DB, r.Source, r.LookupEnv, extract.ConnectOptions{Retry: true, Progress: progress, Warn: r.warn})
	if err != nil {
		if errors.Is(err, extract.ErrLoginRefused) {
			r.Refused.remember(r.Source.Name, err.Error())
		}
		return nil, err.Error()
	}
	return conn, ""
}

// closeSource closes a connection to the source. A cancelled pipeline run
// does not wait for its source to detach.
func (r *run) closeSource(ctx context.Context, conn *extract.Connection) {
	if ctx.Err() != nil {
		release := r.DB.Hold()
		go func() {
			defer release()
			conn.Close()
		}()
		return
	}
	conn.Close()
}

// sweep compares the key and the watermark column of every source row with
// the target, before the ordinary read, and has that read take in the ranges
// of the watermark column that hold what is missing or different (#321,
// section 3): at most mostRanges of them, joined where there are more so that
// the fewest rows are read. The key read goes through a second connection,
// since one carries one extract. Its rows are converted and tested as the check does an
// extract, and sent to the key table, beside the load table, which is held to
// the rules a load table is: no NULL in a key, one row for each key as the
// target compares keys. The comparison is the server's, in the control
// transaction: it reads the target and changes nothing. Run drops the key
// table once the control transaction has ended.
//
// def is the target definition the run decided on and key the merge key in
// its spelling. target is what Inspect read of the target.
func (r *run) sweep(ctx context.Context, control *mssql.Tx, facts *Facts, w *plan.Watermark, def definition.Definition, key []string, progress extract.Progress) (*swept, *failure) {
	started := time.Now()
	read := facts.Input.Source.Object
	s := &swept{from: w, below: "scoot_swept"}
	for def.Find(s.below) >= 0 {
		s.below += "_"
	}

	// The key read: the key columns and the watermark column, and no other.
	conn, unreachable := r.connectSource(ctx, progress)
	if conn == nil {
		return nil, fail(engine.FailExtractFailed, "the sweep could not connect to the source %s a second time, for the read of every key: %s", r.Source.Name, unreachable)
	}
	defer r.closeSource(ctx, conn)
	query, err := conn.Open(ctx, queryOf(r.Pipeline), extract.Options{TimeLimit: r.Pipeline.OwnTimeLimit(), Progress: progress})
	if err != nil {
		return nil, failWith(engine.FailExtractFailed, err, "the sweep could not open %s for the read of every key", read)
	}
	defer query.Close()
	columns := append([]string{}, key...)
	if !slices.ContainsFunc(key, func(name string) bool { return strings.EqualFold(name, w.Column.Name) }) {
		columns = append(columns, w.Column.Name)
	}
	if err := query.ReadOnly(columns); err != nil {
		return nil, failWith(engine.FailExtractFailed, err, "the sweep could not read only the key and %s of %s", w.Column.Name, read)
	}
	stage := "keys_" + r.Name
	defer func() {
		// Best effort: the table goes with the DuckDB if this fails.
		_, _ = r.DB.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS "+sqltext.DuckName(stage))
	}()
	var extracted atomic.Int64
	stop := r.progress(engine.StageExtract, started, &extracted)
	defer stop()
	rows, err := query.Extract(duck.CountRows(ctx, &extracted), stage)
	if err != nil {
		return nil, failWith(engine.FailExtractFailed, err, "the sweep's read of the key and %s of every row of %s from the source %s failed", w.Column.Name, read, r.Source.Name)
	}

	// The key table has the columns that were read, as the target has them.
	narrow := definition.Definition{DefaultCollation: def.DefaultCollation}
	for _, c := range def.Columns {
		if slices.ContainsFunc(columns, func(name string) bool { return strings.EqualFold(name, c.Name) }) {
			narrow.Columns = append(narrow.Columns, c)
		}
	}
	// Which rows are below the start is told from the source's own value,
	// before the check converts it. So is which row of a key is the newest,
	// under duplicate_keys: newest, as for an extract.
	newest, err := r.newestBy(ctx, stage, narrow, w)
	if err != nil {
		return nil, fail(engine.FailExtractFailed, "the rows of the sweep's read of %s could not be put in the order of their watermark: %v", read, err)
	}
	typ, err := r.markBelow(ctx, stage, w, s.below)
	if err != nil {
		return nil, fail(engine.FailExtractFailed, "the rows of the sweep's read of %s could not be compared with the start of the read: %v", read, err)
	}
	says := func(violations []definition.Violation) definition.Report {
		return definition.SweepCheckFailed(r.Target.String(), read, violations)
	}
	if f := r.check(ctx, stage, narrow, key, newest, facts.Input.Target, says); f != nil {
		return nil, f
	}
	keys := definition.KeyTable(r.Target)
	held := definition.SpelledAs(definition.Definition{Columns: facts.Input.Target.Columns}, narrow)
	filled := held
	filled.Columns = append(append([]definition.Column{}, held.Columns...), definition.Column{Name: s.below, Type: typ, Nullable: true})
	to := filling{table: keys, called: "the key table", def: filled, from: append(narrow.Names(), s.below)}
	to.def, to.from = newest.ranked(to.def, to.from)
	if f := r.load(duck.CountRows(ctx, new(atomic.Int64)), to, stage, rows, false); f != nil {
		return nil, f
	}
	compared := rows
	if newest != nil {
		older, f := r.newestOfEachKey(ctx, to, held.Spelled(key), newest, read)
		if f != nil {
			return nil, f
		}
		compared -= older
		s.newest = &keys
	}
	repeatedAtSource := func(def definition.Definition, key []string, total int64, found []definition.RepeatedKey) definition.Report {
		if newest != nil {
			return definition.KeysTiedAtSource(r.Target.String(), read, def, key, newest.watermark(), total, found)
		}
		return definition.KeysRepeatedAtSource(r.Target.String(), read, def, key, total, found)
	}
	if f := r.oneRowForEachKey(ctx, filling{table: keys, called: "the key table", def: held}, held.Spelled(key), repeatedAtSource); f != nil {
		return nil, f
	}

	// The comparison, under the target's lock and the lock wait.
	watermark := held.Spelled([]string{w.Column.Name})[0]
	found, err := control.Query(ctx, definition.Found(r.Target, keys, held.Spelled(key), watermark, s.below, typ, mostRanges))
	if err != nil {
		return nil, r.applyFailure(err, "could not compare the keys of %s with those %s holds", read, r.Target)
	}
	result := &engine.RunSweep{Compared: compared}
	var inRanges int64
	for _, part := range found {
		s.ranges = append(s.ranges, source.Range{Low: written(w.Family, mssql.String(part[0])), High: written(w.Family, mssql.String(part[1]))})
		result.Missing += mssql.Int(part[3])
		result.Different += mssql.Int(part[2]) - mssql.Int(part[3])
		inRanges += mssql.Int(part[4])
	}
	var f *failure
	if result.NotAtSource, f = r.countNotAtSource(ctx, control, keys, held.Spelled(key)); f != nil {
		return nil, f
	}
	if len(s.ranges) > 0 {
		if err := facts.AlsoRead(s.ranges); err != nil {
			return nil, failWith(engine.FailExtractFailed, err, "the read of %s could not be given the ranges the sweep found", read)
		}
	}
	stop()
	result.Ranges, result.MS = len(s.ranges), time.Since(started).Milliseconds()
	r.result.Sweep = result
	said := fmt.Sprintf("the sweep compared %s of %s with %s", numtext.Count(compared, "row"), read, r.Target)
	if older := rows - compared; older > 0 {
		said = fmt.Sprintf("the sweep compared %s of %s, the newest of each key, with %s", numtext.Count(compared, "row"), read, r.Target)
	}
	foundRows := fmt.Sprintf("%s missing, %s different", numtext.Grouped(result.Missing), numtext.Grouped(result.Different))
	lowest, highest := source.Range{}, source.Range{}
	if len(s.ranges) > 0 {
		lowest, highest = s.ranges[0], s.ranges[len(s.ranges)-1]
	}
	switch len(s.ranges) {
	case 0:
		r.say(engine.LevelInfo, "%s and found nothing missing or different", said)
	case 1:
		r.say(engine.LevelInfo, "%s: %s; the read takes in %s from %s to %s as well", said, foundRows, w.Column.Name, lowest.Low, lowest.High)
	default:
		r.say(engine.LevelInfo, "%s: %s; the read takes in %s of %s as well, the lowest from %s and the highest to %s",
			said, foundRows, numtext.Count(int64(len(s.ranges)), "range"), w.Column.Name, lowest.Low, highest.High)
	}
	if most := definition.MostIsReadAgain(read, inRanges, compared, r.Pipeline.File.Protected); most != "" {
		r.say(engine.LevelInfo, "%s", most)
	}
	if n := result.NotAtSource; n > 0 {
		r.warn("%s", definition.RowsNotAtSource(r.Target.String(), n))
	}
	return s, nil
}

// newestOfEachKey leaves in the filled key table of a merge that keeps the
// newest row of each key that row alone, by merge's rules for a load table,
// and returns how many older versions went. One key written in two ways fails
// first, while the table holds both. Rows that tie for the newest all stay,
// and fail the test for one row for each key that follows.
func (r *run) newestOfEachKey(ctx context.Context, keys filling, key []string, newest *newestRow, read string) (int64, *failure) {
	twoWays := func(def definition.Definition, key []string, total int64, found []definition.TwoWays) definition.Report {
		return definition.KeysWrittenInTwoWaysAtSource(r.Target.String(), read, def, key, total, found)
	}
	if f := r.oneWayForEachKey(ctx, keys, key, twoWays); f != nil {
		return 0, f
	}
	return r.keepNewest(ctx, keys, key, newest)
}

// countNotAtSource counts the rows of the target whose key the filled key
// table does not hold, in the control transaction as the comparison is. The
// count only informs: nothing reads it back and no row is removed for it.
func (r *run) countNotAtSource(ctx context.Context, control *mssql.Tx, keys definition.Table, key []string) (int64, *failure) {
	rows, err := control.Query(ctx, definition.NotAtSource(r.Target, keys, key))
	if err != nil {
		return 0, r.applyFailure(err, "could not count the rows of %s whose key the source no longer has", r.Target)
	}
	return mssql.Int(rows[0][0]), nil
}

// written is a value the server printed, as a watermark's value is written.
func written(family source.Family, value string) string {
	if family == source.FamilyNumber {
		return withLeadingZero(value)
	}
	return value
}

// mark gives the staged extract of a run that read a range the column that
// says which of its rows are below the start of the ordinary read. A run that
// read no range has no such row. It is called before the check converts the
// extract, as rowsBelow is: a column override can round a value at the start
// to one below it.
func (s *swept) mark(ctx context.Context, r *run, stage string) (err error) {
	if s == nil || len(s.ranges) == 0 {
		return nil
	}
	s.typ, err = r.markBelow(ctx, stage, s.from, s.below)
	return err
}

// outsideRanges is the DuckDB predicate of the rows of a staged extract that
// the ordinary read brought in: those mark gave no value.
func (s *swept) outsideRanges() string {
	if s == nil || s.typ == "" {
		return "true"
	}
	return sqltext.DuckName(s.below) + " IS NULL"
}

// loaded is the load table's definition with that column, and the extract
// column that fills each of its columns. The column stays in the load table,
// which such a run never makes the target.
func (s *swept) loaded(def definition.Definition, extractNames []string) (definition.Definition, []string) {
	if s == nil || s.typ == "" {
		return def, extractNames
	}
	def.Columns = append(append([]definition.Column{}, def.Columns...), definition.Column{Name: s.below, Type: s.typ, Nullable: true})
	return def, append(append([]string{}, extractNames...), s.below)
}

// dropHeld deletes from the filled load table what a range brought in that
// the target already holds: each row below the start of the ordinary read
// whose key and watermark value the target has. A row at or past the start is
// never dropped. It returns how many rows went. The target is only read, on a
// connection of its own that waits for a lock as long as the control
// transaction does.
func (s *swept) dropHeld(ctx context.Context, r *run, load definition.Table, def definition.Definition, key []string) (int64, *failure) {
	if s == nil || s.typ == "" {
		return 0, nil
	}
	watermark := def.Spelled([]string{s.from.Column.Name})[0]
	dropped, err := func() (int64, error) {
		tx, err := r.Environment.Begin(ctx)
		if err != nil {
			return 0, err
		}
		defer tx.Rollback()
		if err := tx.SetLockTimeout(ctx, r.LockWait); err != nil {
			return 0, err
		}
		n, err := tx.Exec(ctx, definition.DeleteHeld(r.Target, load, key, watermark, s.below))
		if err != nil {
			return 0, err
		}
		return n, tx.Commit(ctx)
	}()
	if err != nil {
		return 0, failWith(engine.FailLoadFailed, err, "could not drop from the load table %s the rows %s already holds", load, r.Target)
	}
	return dropped, nil
}

// dropOlder deletes from the filled load table what a range brought in of the
// older versions of a key, under duplicate_keys: newest: each row below the
// start of the ordinary read that is older than the newest row the source has
// of its key, as the key table holds it. Merged, it would replace a newer row
// of the target, or be taken for the newest where the range holds no other.
// It returns how many rows went.
func (s *swept) dropOlder(ctx context.Context, r *run, load definition.Table, key []string) (int64, *failure) {
	if s == nil || s.typ == "" || s.newest == nil {
		return 0, nil
	}
	dropped, err := r.Environment.Exec(ctx, definition.DeleteOlder(load, *s.newest, key, s.below))
	if err != nil {
		return 0, failWith(engine.FailLoadFailed, err, "could not drop from the load table %s the rows older than the newest of their key", load)
	}
	return dropped, nil
}
