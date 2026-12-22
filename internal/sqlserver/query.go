package sqlserver

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// ErrNoResult is the error for a query that returns no result set.
var ErrNoResult = errors.New("the query returns no result set: it must be one statement that returns rows")

// QueryColumns reads the columns of a query's result from
// sp_describe_first_result_set, in the result's order, as mssql.Columns gives a
// table's: the query is described, never run, and no row is read. A query
// the source rejects gives the source's error.
func QueryColumns(ctx context.Context, r mssql.Executor, tsql string) ([]source.Column, error) {
	rows, err := r.Query(ctx, "EXEC sys.sp_describe_first_result_set @tsql = "+sqltext.NString(tsql)+", @params = NULL, @browse_information_mode = 0")
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNoResult
	}
	// The procedure's columns, by position: 2 name, 3 is_nullable,
	// 5 system_type_name, 6 max_length, 7 precision, 8 scale,
	// 9 collation_name, 13 user_type_name.
	columns := make([]source.Column, len(rows))
	for i, row := range rows {
		if len(row) < 14 {
			return nil, fmt.Errorf("sp_describe_first_result_set returned %d columns, fewer than the 14 read", len(row))
		}
		if mssql.Null(row[2]) || mssql.String(row[2]) == "" {
			return nil, fmt.Errorf("column %d has no name: give it one with AS", i+1)
		}
		// A system type is named with its length or precision, as
		// varchar(12) and decimal(18,4); a CLR type has only its own name.
		typ, _, _ := strings.Cut(mssql.String(row[5]), "(")
		if typ == "" {
			typ = mssql.String(row[13])
		}
		columns[i] = mssql.ColumnOf(mssql.String(row[2]), typ, int(mssql.Int(row[6])), int(mssql.Int(row[7])), int(mssql.Int(row[8])), mssql.Bool(row[3]), mssql.String(row[9]))
	}
	return columns, nil
}
