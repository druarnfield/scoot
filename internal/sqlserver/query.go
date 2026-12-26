package sqlserver

import (
	"context"
	"errors"
	"fmt"
	"regexp"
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
func QueryColumns(ctx context.Context, r mssql.Querier, tsql string) ([]source.Column, error) {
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

// The SQL Server errors that say why a statement is not taken: a WITH that
// does not open one, an ORDER BY that only orders, and the one that comes with
// every error of a statement that cannot be described.
const (
	errWithInside    = 319
	errOrderByInside = 1033
	errCannotCompile = 11501
)

// opensWithWITH says a query's first word is WITH, after any space, comments
// and semicolons: of a query that opens ;WITH, as many do, the server says no
// more than that a semicolon is in the wrong place.
var opensWithWITH = regexp.MustCompile(`(?is)^(?:\s|;|--[^\n]*\n|/\*.*?\*/)*WITH\b`)

// CheckQueryFrom says why SQL Server does not take a query as the source of a
// SELECT, which one read past a watermark is sent as (ADR 0016), with what to
// do about it; empty when it does. The query is one QueryColumns described, so
// it has no error of its own. No row is read. An error that is no refusal of
// the statement is returned as one.
func CheckQueryFrom(ctx context.Context, r mssql.Querier, tsql string, columns []source.Column) (problem string, err error) {
	seen := map[string]bool{}
	for _, c := range columns {
		name := strings.ToLower(c.Name)
		if seen[name] {
			// No target takes two columns of one name, and plan refuses them by
			// their names, whether the query is wrapped or not.
			return "", nil
		}
		seen[name] = true
	}
	_, err = QueryColumns(ctx, r, source.SQLServerQueryFrom(tsql, columns, nil))
	var refused *mssql.Error
	if !errors.As(err, &refused) || !refused.Has(errCannotCompile) {
		return "", err
	}
	const as = "SQL Server does not take the query as the source of a SELECT, which is how scoot reads a query on from a watermark: "
	switch {
	case refused.Has(errWithInside), opensWithWITH.MatchString(tsql):
		return as + "it has a WITH; write the WITH as a subquery, or put it in a view at the source and read that", nil
	case refused.Has(errOrderByInside):
		return as + "it has an ORDER BY at its end; take the ORDER BY out, since the order of an extract's rows means nothing to the target", nil
	}
	first, _, _ := strings.Cut(refused.Text, "\n")
	return as + first + "; it must be one SELECT, with no OPTION and no semicolon at its end, whose columns can be selected by name", nil
}
