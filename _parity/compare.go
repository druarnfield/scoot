package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The one difference of declared types that was decided (#123, acceptance bar
// 1): scoot keeps Tabular's fixed decimal as it is. The other is a column that
// declares none, which the fork types from its cells.
const (
	scootDecimal = "DECIMAL(19,4)"
	forkDecimal  = "DECIMAL(38,10)"
)

// compare says where the two reads disagree, one line each; none is a pass.
func compare(ctx context.Context, dir string, fork *forkRead, scoot *scootRead) ([]string, error) {
	forkColumns, err := describe(ctx, fork.DB)
	if err != nil {
		return nil, err
	}
	scootColumns, err := describe(ctx, scoot.DB.DB)
	if err != nil {
		return nil, err
	}
	if !sameNames(forkColumns, scootColumns) {
		// Nothing below means anything between different columns.
		return []string{fmt.Sprintf("columns: %s from the fork and %s from scoot", names(forkColumns), names(scootColumns))}, nil
	}

	var disagreements []string
	for i, f := range forkColumns {
		s := scootColumns[i]
		undeclared := scoot.columns[i].Type == ""
		if f.typ != s.typ && !undeclared && (f.typ != forkDecimal || s.typ != scootDecimal) {
			disagreements = append(disagreements, fmt.Sprintf("types: %s is %s from the fork and %s from scoot", s.name, f.typ, s.typ))
		}
	}
	rows, err := compareRows(ctx, dir, fork, scoot, scootColumns)
	return append(disagreements, rows...), err
}

// compareRows casts the fork's rows to scoot's types and counts the rows of
// each side that the other does not have as often.
func compareRows(ctx context.Context, dir string, fork *forkRead, scoot *scootRead, to []described) ([]string, error) {
	// The fork's table goes to scoot's DuckDB through a file.
	file := filepath.Join(dir, "fork.duckdb")
	defer os.Remove(file)
	for _, statement := range []string{"ATTACH " + literal(file) + " AS file", "CREATE TABLE file.rows AS FROM rows", "DETACH file"} {
		if _, err := fork.ExecContext(ctx, statement); err != nil {
			return nil, fmt.Errorf("compare: %w", err)
		}
	}
	if _, err := scoot.ExecContext(ctx, "ATTACH "+literal(file)+" AS fork (READ_ONLY)"); err != nil {
		return nil, fmt.Errorf("compare: %w", err)
	}

	columns, casts := make([]string, len(to)), make([]string, len(to))
	for i := range to {
		columns[i] = column(i)
		casts[i] = fmt.Sprintf("CAST(%[1]s AS %[2]s) AS %[1]s", column(i), to[i].typ)
	}
	list := strings.Join(columns, ", ")
	// A row counts once for the fork and once against for scoot; what does
	// not come to nothing is what one side has and the other has not.
	statement := fmt.Sprintf(`CREATE TEMP TABLE differing AS
		SELECT %[1]s, sum(side) AS side FROM (
			SELECT %[2]s, 1 AS side FROM fork.rows AS f(%[1]s)
			UNION ALL SELECT %[1]s, -1 FROM rows AS s(%[1]s)
		) GROUP BY %[1]s HAVING sum(side) <> 0`, list, strings.Join(casts, ", "))
	if _, err := scoot.ExecContext(ctx, statement); err != nil {
		return nil, fmt.Errorf("compare: %w", err)
	}

	var forkRows, scootRows, forkOnly, scootOnly int64
	err := scoot.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM fork.rows), (SELECT count(*) FROM rows),
		(SELECT coalesce(sum(side), 0)::BIGINT FROM differing WHERE side > 0),
		(SELECT coalesce(-sum(side), 0)::BIGINT FROM differing WHERE side < 0)`).Scan(&forkRows, &scootRows, &forkOnly, &scootOnly)
	if err != nil {
		return nil, fmt.Errorf("compare: %w", err)
	}
	if forkRows == scootRows && forkOnly == 0 && scootOnly == 0 {
		return nil, nil
	}
	lines := []string{fmt.Sprintf("rows: %d from the fork and %d from scoot; %d of the fork's not in scoot's, %d of scoot's not in the fork's",
		forkRows, scootRows, forkOnly, scootOnly)}
	samples, err := sample(ctx, scoot, list)
	return append(lines, samples...), err
}

// column is what the comparison calls a column in both tables.
func column(i int) string { return fmt.Sprintf("c%d", i+1) }

// sample is a few of the differing rows, the likest beside each other.
func sample(ctx context.Context, scoot *scootRead, list string) ([]string, error) {
	rows, err := scoot.QueryContext(ctx, fmt.Sprintf(
		`SELECT if(side > 0, 'only the fork: ', 'only scoot: ') || CAST(row(%[1]s) AS VARCHAR) FROM differing ORDER BY %[1]s LIMIT 6`, list))
	if err != nil {
		return nil, fmt.Errorf("compare: %w", err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	return lines, rows.Err()
}

// described is a column of a table "rows".
type described struct{ name, typ string }

func describe(ctx context.Context, db *sql.DB) ([]described, error) {
	rows, err := db.QueryContext(ctx, "SELECT column_name, data_type FROM duckdb_columns() WHERE table_name = 'rows' ORDER BY column_index")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var columns []described
	for rows.Next() {
		var c described
		if err := rows.Scan(&c.name, &c.typ); err != nil {
			return nil, err
		}
		columns = append(columns, c)
	}
	return columns, rows.Err()
}

func sameNames(a, b []described) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].name != b[i].name {
			return false
		}
	}
	return true
}

func names(columns []described) string {
	out := make([]string, len(columns))
	for i, c := range columns {
		out[i] = c.name
	}
	return strings.Join(out, ", ")
}
