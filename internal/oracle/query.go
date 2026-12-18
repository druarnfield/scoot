package oracle

import (
	"context"
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// QueryColumns describes a query its author wrote, in Oracle's own SQL: the
// result's column names, in order, each with the DuckDB type it arrives as,
// written as DuckDB writes it (VARCHAR, DECIMAL(38,10), TIMESTAMP WITH TIME
// ZONE). That type is all that is known of a column: Oracle is not asked
// for lengths or precisions.
//
// No row of the query is read. The extension opens a cursor to learn a
// result's types, which would run the query, so what it is given is the
// query as the source of a SELECT that can return no row; Oracle types that
// and evaluates nothing.
func (d *Database) QueryColumns(ctx context.Context, sql string) ([]source.Column, error) {
	// Inside another SELECT, Oracle's complaint about these two is not one
	// an author could act on.
	switch {
	case !isSelect(sql):
		return nil, &Error{Text: "an Oracle query must be one SELECT or WITH statement"}
	case strings.HasSuffix(strings.TrimSpace(sql), ";"):
		return nil, &Error{Text: "the query ends with a semicolon, which Oracle does not take in a statement sent to it: take it out"}
	}
	// The line breaks keep a trailing -- comment of the query to itself.
	described := "SELECT * FROM (\n" + sql + "\n) WHERE 1 = 0"
	duck.Trace(ctx, described)
	return await(ctx, d, func() ([]source.Column, error) {
		rows, err := d.db.QueryContext(ctx,
			fmt.Sprintf("SELECT column_name, column_type FROM (DESCRIBE SELECT * FROM oracle_query('%s', ?))", d.name),
			described)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var columns []source.Column
		for rows.Next() {
			c := source.Column{Nullable: true}
			if err := rows.Scan(&c.Name, &c.Type); err != nil {
				return nil, err
			}
			columns = append(columns, c)
		}
		return columns, rows.Err()
	})
}

// StageQuery reads a query's rows into a new DuckDB table, as one stream
// and one statement, and returns how many it read. The query is sent as
// written and no read expression is applied on Oracle. Each column is
// staged in the form its target type takes, given the columns QueryColumns
// described. The rows so far are counted into the context's counter
// (duck.CountRows).
func (d *Database) StageQuery(ctx context.Context, duckTable, sql string, columns []source.Column) (int64, error) {
	items := make([]string, len(columns))
	for i, c := range columns {
		items[i] = stageQueryExpression(c) + " AS " + sqltext.DuckName(c.Name)
	}
	duck.Trace(ctx, sql)
	return await(ctx, d, func() (n int64, err error) {
		err = d.db.QueryRowContext(ctx,
			fmt.Sprintf("CREATE TABLE %s AS SELECT %s FROM oracle_query('%s', ?) WHERE %s",
				sqltext.DuckName(duckTable), strings.Join(items, ", "), d.name, duck.RowCounter),
			sql).Scan(&n)
		return n, err
	})
}

// stageQueryExpression is what DuckDB makes of a column a query returns:
// the column as it arrived, but for the two types no target type holds as
// they are.
func stageQueryExpression(c source.Column) string {
	q := sqltext.DuckName(c.Name)
	switch c.Type {
	case "TIMESTAMP_NS":
		// Cut, not rounded, to microseconds, before 1970 as after it.
		ns := "epoch_ns(" + q + ")"
		return fmt.Sprintf("CAST(make_timestamp_ns(%[1]s - ((%[1]s %% 1000) + 1000) %% 1000) AS TIMESTAMP)", ns)
	case "JSON":
		return "CAST(" + q + " AS VARCHAR)"
	}
	return q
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
