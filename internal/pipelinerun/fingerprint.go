package pipelinerun

// PROTOTYPE (#260): throwaway. A fingerprint for each group of the extract,
// compared with those recorded, so that only new and changed groups are
// written.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/state"
)

// errOtherRows says the target held rows of the changed groups that the
// fingerprints did not know of.
var errOtherRows = errors.New("the target's rows of the changed groups are not those scoot loaded")

// fingerprints is what a run knows of its groups. table is a DuckDB table
// with a row for each group of the extract: the grouping columns, its
// recorded form (group_key, rows, hash), and same.
type fingerprints struct {
	table, id string
	columns   []string
	groupBy   []string
	// all says every group is written, and why says why, when it is not a
	// first run or a full refresh.
	all bool
	why string
	// upgraded says the record was in an older format and is written anew.
	upgraded bool
	recorded int64
	result   *engine.Fingerprints
	// held are the rows the target should hold of the changed groups.
	held int64
}

// pinned is a column's value as text, in a form scoot fixes itself: only
// what the SQL standard or arithmetic settles is left to DuckDB. NULL is n,
// which no other value is written as, and text carries its length, so no two
// rows are written alike.
func pinned(name, duckType string) string {
	q := sqltext.DuckName(name)
	var text string
	switch {
	case duckType == "BOOLEAN":
		text = "CASE WHEN " + q + " THEN '1' ELSE '0' END"
	case duckType == "FLOAT" || duckType == "DOUBLE":
		text = "CAST(CAST(" + q + " + 0 AS BIT) AS VARCHAR)" // + 0 makes -0 a 0
	case duckType == "DATE":
		text = "CAST(datediff('day', DATE '1970-01-01', " + q + ") AS VARCHAR)"
	case strings.HasPrefix(duckType, "TIME"):
		text = "CAST(epoch_us(" + q + ") AS VARCHAR)"
	case duckType == "BLOB":
		text = "hex(" + q + ")"
	case duckType == "VARCHAR":
		text = "strlen(" + q + ") || ':' || " + q
	default: // whole numbers, decimals at their scale, uuid
		text = "CAST(" + q + " AS VARCHAR)"
	}
	return "coalesce(" + text + ", 'n')"
}

// hashing is one way of hashing: format 1 is MD5, and format 2, which only
// the prototype's tests write, SHA-256 cut to 128 bits. The hash of a group
// is the sum of its rows' hashes, each half apart and modulo 2^64: a sum
// ignores the order of the rows, and unlike XOR counts one that is there
// twice.
type hashing struct{ row, key, combined string }

func hashingOf(format int64, row, key, suffix string) hashing {
	half := func(column string) string {
		return "lpad(to_hex((coalesce(sum(" + column + suffix + "), 0) % 18446744073709551616::HUGEINT)::UBIGINT), 16, '0')"
	}
	h := hashing{combined: "unhex(" + half("a") + " || " + half("b") + ")"}
	if format == 1 {
		h.row = fmt.Sprintf("md5_number_upper(%[1]s) AS a%[2]s, md5_number_lower(%[1]s) AS b%[2]s", row, suffix)
		h.key = "unhex(md5(" + key + "))"
		return h
	}
	h.row = fmt.Sprintf("('0x' || substr(sha256(%[1]s), 1, 16))::UBIGINT AS a%[2]s, ('0x' || substr(sha256(%[1]s), 17, 16))::UBIGINT AS b%[2]s", row, suffix)
	h.key = "unhex(substr(sha256(" + key + "), 1, 32))"
	return h
}

// fingerprint hashes the checked extract and compares it with what is
// recorded for the target.
func (r *run) fingerprint(ctx context.Context, stage string, def definition.Definition, decision plan.Decision, target plan.Target) (*fingerprints, error) {
	if !r.Pipeline.File.Fingerprints {
		return nil, nil
	}
	f := &fingerprints{table: "fp_" + r.Name, id: state.FingerprintTarget(r.Project, r.Target.Key()), groupBy: r.groupBy(def), result: &engine.Fingerprints{}}
	f.all, f.why = decision.Fingerprints.All, decision.Fingerprints.Why
	types := map[string]string{}
	rows, err := r.DB.QueryContext(ctx, "SELECT column_name, data_type FROM duckdb_columns() WHERE table_name = ?", stage)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var name, typ string
		if err := rows.Scan(&name, &typ); err != nil {
			return nil, err
		}
		types[name] = typ
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	// In name order, so that a source that only moves its columns about
	// changes nothing.
	f.columns = def.Names()
	slices.SortFunc(f.columns, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	text := func(names []string) string {
		out := make([]string, len(names))
		for i, name := range names {
			out[i] = pinned(name, types[name])
		}
		return "concat_ws('|', " + strings.Join(out, ", ") + ")"
	}
	groups := make([]string, len(f.groupBy))
	for i, name := range f.groupBy {
		groups[i] = sqltext.DuckName(name)
	}
	list, by := "", ""
	keyText := "''"
	if len(groups) > 0 {
		list = strings.Join(groups, ", ") + ", "
		by = " GROUP BY " + strings.Join(groups, ", ")
		sorted := slices.Clone(f.groupBy)
		slices.SortFunc(sorted, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
		keyText = text(sorted)
	}
	recorded := target.Fingerprints
	now := hashingOf(state.FingerprintFormat, "scoot_text", keyText, "_new")
	inner, outer := now.row, now.key+" AS group_key, count(*) AS rows, "+now.combined+" AS hash"
	compareKey, compareHash := "group_key", "hash"
	if !f.all && recorded.Format != state.FingerprintFormat {
		// Compared the old way and recorded the new way: hashed twice, once.
		was := hashingOf(recorded.Format, "scoot_text", keyText, "_old")
		inner += ", " + was.row
		outer += ", " + was.key + " AS old_key, " + was.combined + " AS old_hash"
		compareKey, compareHash, f.upgraded = "old_key", "old_hash", true
	}
	started := time.Now()
	fp, old, raw := sqltext.DuckName(f.table), sqltext.DuckName(f.table+"_old"), sqltext.DuckName(f.table+"_raw")
	if _, err := execStaged(ctx, r.DB, "CREATE OR REPLACE TABLE "+raw+" AS SELECT "+list+outer+
		" FROM (SELECT "+list+inner+" FROM (SELECT "+list+text(f.columns)+" AS scoot_text FROM "+sqltext.DuckName(stage)+"))"+by); err != nil {
		return nil, fmt.Errorf("hashing the extract: %w", err)
	}
	f.result.HashMS, started = time.Since(started).Milliseconds(), time.Now()

	same, wasRows, vanished := "false", "0", "0"
	join := ""
	if !f.all {
		if f.groupBy == nil {
			if _, err := execStaged(ctx, r.DB, fmt.Sprintf("CREATE OR REPLACE TABLE %s AS SELECT unhex(md5('')) AS group_key, %d::BIGINT AS rows, unhex(%s) AS hash",
				old, recorded.Rows, sqltext.String(recorded.Hash))); err != nil {
				return nil, err
			}
			join = " LEFT JOIN " + old + " AS o ON true"
		} else {
			n, err := r.Environment.StageFrom(ctx, r.DB, f.table+"_old", "SELECT group_key, rows, hash FROM _scoot.fingerprints WHERE target_id = 0x"+f.id)
			if err != nil {
				return nil, fmt.Errorf("reading the recorded fingerprints: %w", err)
			}
			if n != recorded.Groups {
				f.all, f.why = true, fmt.Sprintf("%d fingerprints are there and the record says %d", n, recorded.Groups)
				r.warn("%s writes everything it reads this time: %s", r.Pipeline.Name, f.why)
			}
			f.recorded = n
			join = " LEFT JOIN " + old + " AS o ON o.group_key = n." + compareKey
			vanished = "(SELECT count(*) FROM " + old + " AS o WHERE NOT EXISTS (SELECT 1 FROM " + raw + " AS n WHERE n." + compareKey + " = o.group_key))"
		}
		if !f.all {
			same, wasRows = "coalesce(o.rows = n.rows AND o.hash = n."+compareHash+", false)", "coalesce(o.rows, 0)"
		}
	}
	f.result.ReadMS, started = time.Since(started).Milliseconds(), time.Now()
	if _, err := execStaged(ctx, r.DB, "CREATE OR REPLACE TABLE "+fp+" AS SELECT n.*, "+same+" AS same, "+wasRows+" AS was_rows FROM "+raw+" AS n"+join); err != nil {
		return nil, fmt.Errorf("comparing the fingerprints: %w", err)
	}
	if err := r.DB.QueryRowContext(ctx, "SELECT count(*), count(*) FILTER (WHERE same), coalesce(sum(rows) FILTER (WHERE same), 0)::BIGINT, coalesce(sum(was_rows) FILTER (WHERE NOT same), 0)::BIGINT, "+
		vanished+" FROM "+fp).Scan(&f.result.Groups, &f.result.Unchanged, &f.result.RowsUnchanged, &f.held, &f.result.Vanished); err != nil {
		return nil, err
	}
	f.result.CompareMS = time.Since(started).Milliseconds()
	return f, nil
}

// drop drops the run's DuckDB tables, best effort.
func (f *fingerprints) drop(ctx context.Context, r *run) {
	if f == nil {
		return
	}
	for _, suffix := range []string{"", "_old", "_raw"} {
		_, _ = r.DB.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS "+sqltext.DuckName(f.table+suffix))
	}
}

// of is the part of the extract whose groups are, or are not, the same.
func (f *fingerprints) of(stage string, same bool) string {
	if f.groupBy == nil {
		return sqltext.DuckName(stage) + " WHERE (SELECT same FROM " + sqltext.DuckName(f.table) + ") = " + fmt.Sprint(same)
	}
	on := make([]string, len(f.groupBy))
	for i, name := range f.groupBy {
		q := sqltext.DuckName(name)
		on[i] = "f." + q + " IS NOT DISTINCT FROM s." + q
	}
	return sqltext.DuckName(stage) + " AS s WHERE EXISTS (SELECT 1 FROM " + sqltext.DuckName(f.table) + " AS f WHERE f.same = " + fmt.Sprint(same) + " AND " + strings.Join(on, " AND ") + ")"
}

// wait loads the fingerprints that are new into the table they wait in,
// outside the control transaction.
func (f *fingerprints) wait(ctx context.Context, r *run) error {
	if f == nil || f.groupBy == nil {
		return nil
	}
	started := time.Now()
	where, n := " WHERE NOT same", f.result.Groups-f.result.Unchanged
	if f.whole() {
		where, n = "", f.result.Groups
	}
	if err := state.MakeFingerprintStage(ctx, r.Environment, f.id); err != nil {
		return err
	}
	_, err := r.Environment.Load(ctx, r.DB, mssql.Load{
		Database: r.Environment.Database(), Schema: state.Schema, Table: state.FingerprintStage(f.id), Columns: []string{"group_key", "rows", "hash"},
		Query: "SELECT group_key, rows, hash FROM " + sqltext.DuckName(f.table) + where, Rows: n, Connections: r.LoadConnections,
	})
	f.result.WaitMS += time.Since(started).Milliseconds()
	return err
}

// whole says every recorded fingerprint is replaced. A vanished group's goes
// too: under an old format it could not be written in the new one, and after
// a doubt it is not to be trusted. If the group returns it counts as new.
func (f *fingerprints) whole() bool { return f.all || f.upgraded }

// record is the target's record. holds is the target's rows after the
// change, worked out and not read: reading table metadata here, after the
// transaction's own DDL, deadlocked with other pipelines doing the same.
func (f *fingerprints) record(ctx context.Context, r *run, holds int64) (*state.Fingerprints, error) {
	if f == nil {
		return nil, nil
	}
	doc := &state.Fingerprints{Columns: f.columns, TargetRows: holds}
	if f.groupBy == nil {
		err := r.DB.QueryRowContext(ctx, "SELECT rows, lower(hex(hash)) FROM "+sqltext.DuckName(f.table)).Scan(&doc.Rows, &doc.Hash)
		return doc, err
	}
	doc.Groups = f.result.Groups
	if !f.whole() {
		doc.Groups += f.result.Vanished
	}
	return doc, nil
}
