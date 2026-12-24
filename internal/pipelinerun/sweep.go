package pipelinerun

// PROTOTYPE (#257): throwaway. A sweep: the key and watermark of every row of
// the source are compared with the target's, and the rows that are missing or
// differ are read again, however old they are.

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// sweepRow numbers the source's rows below the start of the ordinary read, in
// the order of the watermark. The rest, which that read brings in, have 0.
const sweepRow = "scoot_row"

// maxRanges is the most ranges the source is asked for. What was found is
// read in ranges of the watermark, never by key: that suits a key of any type
// and uses the index the ordinary read uses. Ranges are joined, the nearest
// first, until there are this few.
const maxRanges = 200

// sweep is what the rest of the pipeline run needs of one.
type sweep struct {
	ranges []extract.Range
	// keys has the key and watermark of every source row, found the numbers
	// of those that are missing or differ.
	keys, found definition.Table
}

func beside(load definition.Table, suffix string) definition.Table {
	load.Name += suffix
	return load
}

func (r *run) dropSweep(ctx context.Context, load definition.Table) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), failedDropLimit)
	defer cancel()
	for _, t := range []definition.Table{beside(load, "_keys"), beside(load, "_found")} {
		if _, err := r.Environment.Exec(ctx, definition.DropTable(t)); err != nil {
			r.warn("the table %s could not be dropped: %v", t, err)
		}
	}
}

// sweep compares, in the target's database: its types and its collation
// decide what is equal, as they do when the rows are merged.
func (r *run) sweep(ctx context.Context, w *plan.Watermark, def, live definition.Definition, target plan.Target, load definition.Table) (*sweep, *failure) {
	started := time.Now()
	r.dropSweep(ctx, load) // leftovers
	failed := func(err error) (*sweep, *failure) {
		return nil, failWith(engine.FailExtractFailed, err, "the sweep of %s failed", r.Target)
	}
	key := r.key(def)
	mark := w.Column.Name
	only := key
	narrow := definition.Definition{DefaultCollation: def.DefaultCollation}
	inKey := false
	for _, name := range key {
		inKey = inKey || strings.EqualFold(name, mark)
	}
	if !inKey {
		only = append(append([]string(nil), key...), mark)
	}
	for _, name := range only {
		narrow.Columns = append(narrow.Columns, def.Columns[def.Find(name)])
	}

	// The narrow read, on a connection of its own: one carries one extract.
	conn, err := extract.Connect(ctx, r.DB, r.Source, r.LookupEnv, extract.ConnectOptions{})
	if err != nil {
		return failed(err)
	}
	defer conn.Close()
	q := queryOf(r.Pipeline)
	q.Only = only
	query, err := conn.Open(ctx, q, extract.Options{})
	if err != nil {
		return failed(err)
	}
	raw, stage, marks := "sweep_"+r.Name, "sweep_keys_"+r.Name, "sweep_marks_"+r.Name
	defer func() {
		for _, t := range []string{raw, stage, marks} {
			_, _ = r.DB.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS "+sqltext.DuckName(t))
		}
	}()
	rows, err := query.Extract(ctx, raw)
	if err != nil {
		return failed(err)
	}
	if f := r.noNullKeys(ctx, raw, key); f != nil {
		return nil, f
	}

	var typ string
	if err := r.DB.QueryRowContext(ctx, "SELECT data_type FROM duckdb_columns() WHERE table_name = ? AND column_name = ?", raw, mark).Scan(&typ); err != nil {
		return failed(err)
	}
	order, start := sqltext.DuckName(mark), fmt.Sprintf("CAST(%s AS %s)", sqltext.String(*w.From), typ)
	switch {
	case typ == "VARCHAR":
		order = "ltrim(" + order + ")"
	case w.Family == source.WatermarkRowversion:
		order, start = "hex("+order+")", sqltext.String(*w.From)
	}
	for _, statement := range []string{
		fmt.Sprintf("CREATE TABLE %s AS SELECT *, CAST(CASE WHEN %s < %s THEN row_number() OVER (ORDER BY %s NULLS LAST) ELSE 0 END AS BIGINT) AS %s FROM %s",
			sqltext.DuckName(stage), order, start, order, sweepRow, sqltext.DuckName(raw)),
		// The values as they were read: the check rounds an overridden column.
		fmt.Sprintf("CREATE TABLE %s AS SELECT %s, %s FROM %s WHERE %s > 0", sqltext.DuckName(marks), sweepRow, sqltext.DuckName(mark), sqltext.DuckName(stage), sweepRow),
	} {
		if _, err := r.DB.ExecContext(ctx, statement); err != nil {
			return failed(err)
		}
	}
	if f := r.check(ctx, stage, narrow, target); f != nil {
		return nil, f
	}
	narrow.Columns = append(narrow.Columns, definition.Column{Name: sweepRow, Type: "bigint"})
	names := narrow.Names()
	loadDef := definition.SpelledAs(live, narrow)
	keys, found := beside(load, "_keys"), beside(load, "_found")
	f := r.load(ctx, keys, loadDef, names, stage, rows, false)
	r.loadMade = false // dropSweep drops it
	if f != nil {
		return nil, f
	}
	key = loadDef.Spelled(key)
	// A key the source has twice, whatever its age: no ordinary run sees both.
	if _, f := r.oneRowPerKey(ctx, keys, key); f != nil {
		return nil, f
	}

	at := sqltext.Bracket(loadDef.Spelled([]string{mark})[0])
	on := matches("k", "t", key)
	if _, err := r.Environment.Exec(ctx, fmt.Sprintf(
		`SELECT k.%[1]s, CASE WHEN t.%[2]s IS NULL THEN 1 ELSE 0 END AS missing INTO %[3]s FROM %[4]s AS k LEFT JOIN %[5]s AS t ON %[6]s
WHERE k.%[1]s > 0 AND (t.%[2]s IS NULL OR t.%[7]s IS NULL OR t.%[7]s <> k.%[7]s)`,
		sweepRow, sqltext.Bracket(key[0]), found.Quoted(), keys.Quoted(), r.Target.Quoted(), on, at)); err != nil {
		return failed(err)
	}
	counts, err := r.Environment.Query(ctx, fmt.Sprintf(
		"SELECT COUNT_BIG(*), COALESCE(SUM(CAST(missing AS bigint)), 0), (SELECT COUNT_BIG(*) FROM %s AS t WHERE NOT EXISTS (SELECT 1 FROM %s AS k WHERE %s)) FROM %s",
		r.Target.Quoted(), keys.Quoted(), on, found.Quoted()))
	if err != nil {
		return failed(err)
	}
	all, missing, gone := mssql.Int(counts[0][0]), mssql.Int(counts[0][1]), mssql.Int(counts[0][2])
	out := &sweep{keys: keys, found: found}
	if all > 0 {
		var islands [][]any
		for gap := int64(1); ; gap *= 4 {
			islands, err = r.Environment.Query(ctx, fmt.Sprintf(
				`WITH g AS (SELECT %[1]s AS n, CASE WHEN %[1]s - LAG(%[1]s) OVER (ORDER BY %[1]s) <= %[2]d THEN 0 ELSE 1 END AS s FROM %[3]s),
h AS (SELECT n, SUM(s) OVER (ORDER BY n ROWS UNBOUNDED PRECEDING) AS i FROM g)
SELECT TOP (%[4]d) MIN(n), MAX(n) FROM h GROUP BY i ORDER BY 1`, sweepRow, gap, found.Quoted(), maxRanges+1))
			if err != nil {
				return failed(err)
			}
			if len(islands) <= maxRanges {
				break
			}
		}
		text := func(n int64) (s string, err error) {
			err = r.DB.QueryRowContext(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE %s = %d", source.WatermarkSQL(w.Family, mark, typ), sqltext.DuckName(marks), sweepRow, n)).Scan(&s)
			return s, err
		}
		for _, island := range islands {
			low, err := text(mssql.Int(island[0]))
			if err != nil {
				return failed(err)
			}
			high, err := text(mssql.Int(island[1]))
			if err != nil {
				return failed(err)
			}
			out.ranges = append(out.ranges, extract.Range{Low: low, High: high})
		}
	}
	r.swept = &engine.Sweep{Compared: rows, Missing: missing, Changed: all - missing, Gone: gone, Ranges: len(out.ranges), TookMS: time.Since(started).Milliseconds()}
	if gone > 0 {
		r.warn("%s holds %d rows whose key the source no longer has: they were deleted or purged there, or their key was changed; they stay", r.Target, gone)
	}
	return out, nil
}

// late looks at the filled load table beside the target, before the merge:
// which rows arrived below the watermark since the last run, and how far
// below. Under duplicate_keys: newest it first drops the rows that are not
// the newest of their key, which a range of a sweep can bring in alone.
func (r *run) late(ctx context.Context, w *plan.Watermark, swept *sweep, load definition.Table, def definition.Definition, key []string) (dropped int64, f *failure) {
	column := def.Columns[def.Find(w.Column.Name)]
	at := sqltext.Bracket(column.Name)
	r.result.Watermark.Sweep = r.swept
	if swept != nil && r.Pipeline.File.DuplicateKeys == project.DuplicatesNewest {
		var err error
		if dropped, err = r.Environment.Exec(ctx, fmt.Sprintf("DELETE l FROM %s AS l INNER JOIN %s AS k ON %s WHERE l.%s < k.%s",
			load.Quoted(), swept.keys.Quoted(), matches("l", "k", key), at, at)); err != nil {
			return 0, failWith(engine.FailLoadFailed, err, "could not drop the older versions in %s", load)
		}
	}
	if swept != nil && len(swept.ranges) > 0 {
		// A range brings in the rows between those that were found. They are
		// what the target holds already: merging them would only lengthen the
		// time the target is locked.
		between, err := r.Environment.Exec(ctx, fmt.Sprintf(
			"DELETE l FROM %s AS l INNER JOIN %s AS k ON %s AND l.%[4]s = k.%[4]s WHERE k.%[5]s > 0 AND NOT EXISTS (SELECT 1 FROM %[6]s AS f WHERE f.%[5]s = k.%[5]s)",
			load.Quoted(), swept.keys.Quoted(), matches("l", "k", key), at, sweepRow, swept.found.Quoted()))
		if err != nil {
			return 0, failWith(engine.FailLoadFailed, err, "could not drop the unchanged rows in %s", load)
		}
		dropped += between
	}
	if w.Family == source.WatermarkRowversion {
		return dropped, nil // its distance means nothing
	}
	after := *w.After
	lit, least := sqltext.NString(after), "CAST(MIN(l."+at+") AS nvarchar(60))"
	if w.Family == source.WatermarkDatetime {
		after = after[:min(len(after), 26)]
		lit = "CAST(" + sqltext.NString(after) + " AS datetime2(6))"
		least = "CONVERT(nvarchar(40), CAST(MIN(l." + at + ") AS datetime2(6)), 121)"
	}
	rows, err := r.Environment.Query(ctx, fmt.Sprintf(
		"SELECT COUNT_BIG(*), %s FROM %s AS l WHERE l.%s < CAST(%s AS %s) AND NOT EXISTS (SELECT 1 FROM %s AS t WHERE %s AND t.%s = l.%s)",
		least, load.Quoted(), at, lit, column.Type, r.Target.Quoted(), matches("l", "t", key), at, at))
	if err != nil {
		return 0, failWith(engine.FailLoadFailed, err, "could not look for late rows in %s", load)
	}
	n := mssql.Int(rows[0][0])
	if n == 0 {
		return dropped, nil
	}
	lowest := mssql.String(rows[0][1])
	length, number, _ := project.ParseOverlap(w.Overlap)
	near := false
	r.result.Watermark.Late = n
	if w.Family == source.WatermarkDatetime {
		const layout = "2006-01-02 15:04:05"
		a, errA := time.Parse(layout, after)
		b, errB := time.Parse(layout, lowest)
		if errA != nil || errB != nil {
			return 0, fail(engine.FailLoadFailed, "could not read how late a row is from %q and %q", after, lowest)
		}
		by := a.Sub(b)
		r.result.Watermark.LatestBy = strings.TrimSuffix(by.Round(time.Second).String(), "0s")
		near = length > 0 && by > length*3/4
	} else {
		a, okA := new(big.Rat).SetString(after)
		b, okB := new(big.Rat).SetString(lowest)
		if !okA || !okB {
			return 0, fail(engine.FailLoadFailed, "could not read how late a row is from %q and %q", after, lowest)
		}
		by := new(big.Rat).Sub(a, b)
		r.result.Watermark.LatestBy = strings.TrimSuffix(strings.TrimRight(by.FloatString(6), "0"), ".")
		if o, ok := new(big.Rat).SetString(number); ok {
			near = new(big.Rat).Mul(by, big.NewRat(4, 3)).Cmp(o) > 0
		}
	}
	if near && swept == nil {
		r.warn("a row arrived %s below the watermark, close to the overlap of %s: others may have been later still and missed; run with --sweep to look for them", r.result.Watermark.LatestBy, w.Overlap)
	}
	return dropped, nil
}

func matches(a, b string, key []string) string {
	on := make([]string, len(key))
	for i, name := range key {
		on[i] = a + "." + sqltext.Bracket(name) + " = " + b + "." + sqltext.Bracket(name)
	}
	return strings.Join(on, " AND ")
}
