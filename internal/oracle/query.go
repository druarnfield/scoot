package oracle

import (
	"context"
	"fmt"
	"slices"
	"strings"

	go_ora "github.com/sijms/go-ora/v3"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/source"
)

// QueryColumns describes a query its author wrote, in Oracle's own SQL: the
// result's column names, in order, each with the DuckDB type it is staged
// as, written as DuckDB writes it (VARCHAR, DECIMAL(38,10), TIMESTAMP WITH
// TIME ZONE). The type comes from the name, precision and scale go-ora
// reports, through the fixed table of definition.FromOracleResult, and is
// all that is known of a column: Oracle is not asked for lengths or a
// timestamp's digits. An interval selected as it is has no DuckDB type
// scoot stages: it is INTERVAL, which the definition refuses under that
// name (definition.FromOracleQuery). A column of any other type the table
// does not hold, an XMLTYPE selected as it is, cannot be read, and the
// query cannot be described.
//
// No row of the query is read. The driver learns a result's types by
// running its statement, so what it is given is the query as the source of
// a SELECT that can return no row; Oracle types that and evaluates nothing.
func (d *Database) QueryColumns(ctx context.Context, sql string) ([]source.Column, error) {
	// Inside another SELECT, Oracle's complaint about these two is not one
	// an author could act on.
	switch {
	case !isSelect(sql):
		return nil, &Error{Text: "an Oracle query must be one SELECT or WITH statement"}
	case strings.HasSuffix(strings.TrimSpace(sql), ";"):
		return nil, &Error{Text: "the query ends with a semicolon, which Oracle does not take in a statement sent to it: take it out"}
	}
	described, err := d.describe(ctx, sql)
	if err != nil {
		return nil, err
	}
	columns := make([]source.Column, len(described))
	for i, c := range described {
		mapped, err := definition.FromOracleResult([]definition.OracleResultColumn{c.reported()})
		switch {
		case err == nil:
			columns[i] = mapped[0]
		case strings.HasPrefix(c.TypeName, "INTERVAL"):
			columns[i] = source.Column{Name: c.Name, Type: "INTERVAL", Nullable: true}
		default:
			return nil, &Error{Text: fmt.Sprintf("Oracle column %q cannot be read: it is %s, which scoot reads only through an expression; cast the column or leave it out", c.Name, c.TypeName)}
		}
	}
	// DuckDB, where the extract is staged, tells names apart by their
	// letters alone.
	for i, c := range columns {
		for _, earlier := range columns[:i] {
			if strings.EqualFold(c.Name, earlier.Name) {
				return nil, &Error{Text: fmt.Sprintf("duplicate column name: the query's result has the columns %s and %s, which differ at most by case; name them apart in the query", earlier.Name, c.Name)}
			}
		}
	}
	d.mu.Lock()
	d.described.sql, d.described.columns = sql, described
	d.mu.Unlock()
	return columns, nil
}

// resultColumn is a result column as go-ora describes it, for a decoder and
// for the definition.
type resultColumn struct {
	go_ora.RawColumn
	// precision and scale are those go-ora reports to database/sql: both
	// the largest integer for a NUMBER that declares neither.
	precision, scale int64
}

// reported is the result column as the definition's table takes it.
func (c resultColumn) reported() definition.OracleResultColumn {
	return definition.OracleResultColumn{Name: c.Name, Type: c.TypeName, Precision: c.precision, Scale: c.scale}
}

// describe learns the result columns of a statement without reading a row
// of it. The line breaks keep a trailing -- comment of the statement to
// itself.
func (d *Database) describe(ctx context.Context, sql string) ([]resultColumn, error) {
	described := "SELECT * FROM (\n" + sql + "\n) WHERE 1 = 0"
	duck.Trace(ctx, described)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn == nil {
		return nil, &Error{Text: errClosed.Error(), Cause: errClosed}
	}
	defer d.cutWhenSilent(ctx)()
	rows, err := d.conn.QueryContext(ctx, described, nil)
	if err != nil {
		return nil, d.failed(ctx, err, reading)
	}
	defer rows.Close()
	set := rows.(*go_ora.DataSet)
	raw := set.RawColumns()
	out := make([]resultColumn, len(raw))
	for i, c := range raw {
		out[i].RawColumn = c
		out[i].precision, out[i].scale, _ = set.ColumnTypePrecisionScale(i)
	}
	return out, nil
}

// StageQuery reads a query's rows into a new DuckDB table, as one stream
// and one statement, and returns how many it read. The query is sent as
// written, unless its result has a LOB, a row id or a JSON column
// (source.OracleQuery). Each column is staged in the form its target type
// takes, given the columns QueryColumns described. The rows so far are
// counted into the context's counter (duck.CountRows).
func (d *Database) StageQuery(ctx context.Context, duckTable, sql string, columns []source.Column) (int64, error) {
	return d.stageQuery(ctx, duckTable, sql, nil, func(named []source.Column) string { return source.OracleQuery(sql, named) })
}

// CheckQueryFrom says why Oracle does not take a query as the source of a
// SELECT: never, since QueryColumns has already sent it as one.
func (d *Database) CheckQueryFrom(context.Context, string, []source.Column) (problem string, err error) {
	return "", nil
}

// StageQueryFrom is StageQuery for a query read past a watermark: it is the
// source of a SELECT of scoot's whatever its result has, from the start when
// one is given (source.OracleQueryFrom). It selects the columns given and no
// other, which may be some of the query's: a sweep reads the key and the
// watermark column alone.
func (d *Database) StageQueryFrom(ctx context.Context, duckTable, sql string, columns []source.Column, start *source.Start) (int64, error) {
	return d.stageQuery(ctx, duckTable, sql, source.Names(columns), func(named []source.Column) string {
		if start == nil {
			return source.OracleQueryFrom(sql, named, nil)
		}
		// The filter is written for the type the column has in Oracle: beside a
		// DATE, a timestamp would keep Oracle from the column's index. A NUMBER
		// staged as an unconstrained one is rounded as one is.
		from := *start
		from.Column.Unconstrained = strings.EqualFold(start.Column.Type, definition.UnconstrainedNumber)
		for _, c := range named {
			if c.Name == start.Column.Name {
				from.Column.Type = c.Type
			}
		}
		return source.OracleQueryFrom(sql, named, &from)
	})
}

// stageQuery reads a query's rows through the statement made for it from its
// result's columns, each Type the name go-ora reports. only, when set, names
// the columns of the result that the statement is made for.
func (d *Database) stageQuery(ctx context.Context, duckTable, sql string, only []string, statementOf func(named []source.Column) string) (int64, error) {
	d.mu.Lock()
	described := d.described.columns
	if d.described.sql != sql {
		described = nil
	}
	d.mu.Unlock()
	if described == nil {
		var err error
		if described, err = d.describe(ctx, sql); err != nil {
			return 0, err
		}
	}
	// The wrap is decided from the types go-ora names, which the DuckDB
	// types of columns no longer tell apart.
	var named []source.Column
	for _, c := range described {
		if only == nil || slices.Contains(only, c.Name) {
			named = append(named, source.Column{Name: c.Name, Type: c.TypeName})
		}
	}
	statement := statementOf(named)
	reads := make([]read, len(named))
	for i, flag := range source.OracleEmptyFlags(named) {
		reads[i] = read{
			name: named[i].Name, flag: flag,
			rowid: named[i].Type == "ROWID" || named[i].Type == "UROWID",
			// Read through SYS_EXTRACT_UTC, as a table's is.
			utc: named[i].Type == source.OracleLocalTimestamp,
		}
	}
	if statement == sql {
		// Sent as written: the result is the one already described.
		return d.stage(ctx, duckTable, statement, reads, described)
	}
	return d.stage(ctx, duckTable, statement, reads, nil)
}

// isSelect says a statement's first word, after any comments, is SELECT or
// WITH, or that it opens with a bracket as a bracketed SELECT does.
func isSelect(sql string) bool {
	for {
		sql = strings.TrimSpace(sql)
		switch {
		case strings.HasPrefix(sql, "--"):
			_, rest, found := strings.Cut(sql, "\n")
			if !found {
				return false
			}
			sql = rest
			continue
		case strings.HasPrefix(sql, "/*"):
			_, rest, found := strings.Cut(sql[2:], "*/")
			if !found {
				return false
			}
			sql = rest
			continue
		}
		break
	}
	if strings.HasPrefix(sql, "(") {
		return true
	}
	word := sql
	if i := strings.IndexFunc(sql, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') }); i >= 0 {
		word = sql[:i]
	}
	return strings.EqualFold(word, "SELECT") || strings.EqualFold(word, "WITH")
}
