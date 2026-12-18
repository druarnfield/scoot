package oracle

import (
	"context"
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/source"
)

// Stage reads a table's rows into a new DuckDB table through the generated
// SELECT, as one stream and one statement, and returns how many it read.
// Each column is staged in the form its target type takes. The rows so far
// are counted into the context's counter (duck.CountRows).
func (d *Database) Stage(ctx context.Context, duckTable string, object source.OracleObject, columns []source.Column) (int64, error) {
	items := make([]string, len(columns))
	for i, c := range columns {
		items[i] = stageExpression(c) + " AS " + quoteDuck(c.Name)
	}
	return await(ctx, d, func() (n int64, err error) {
		err = d.db.QueryRowContext(ctx,
			fmt.Sprintf("CREATE TABLE %s AS SELECT %s FROM oracle_query('%s', ?) WHERE %s",
				quoteDuck(duckTable), strings.Join(items, ", "), d.name, duck.RowCounter),
			source.OracleSelect(object, columns)).Scan(&n)
		return n, err
	})
}

// stageExpression is what DuckDB makes of a column the generated SELECT
// returns: the column as it arrived, or the DuckDB half of its read
// expression.
func stageExpression(c source.Column) string {
	q := quoteDuck(c.Name)
	switch c.Type {
	case "FLOAT":
		// Arrives as exact text.
		return "CAST(" + q + " AS DOUBLE)"
	case "JSON":
		return "CAST(" + q + " AS VARCHAR)"
	}
	digits, local, ok := source.OracleTimestamp(c.Type)
	if !ok {
		return q
	}
	if digits > 6 {
		// Arrives as the text Oracle printed, a space or a minus sign
		// before the year: cut, not rounded, to microseconds. A year before
		// 1 and a day the Gregorian calendar lacks are not timestamps SQL
		// Server can hold, and fail the read naming the column.
		unloadable := func(why string) string {
			return "error(" + literal("the column "+c.Name+" holds ") + " || trim(" + q + ") || " + literal(", "+why) + ")"
		}
		q = fmt.Sprintf("CASE WHEN %[1]s IS NULL THEN NULL WHEN %[1]s LIKE '-%%' THEN %[2]s ELSE COALESCE(TRY_CAST(substr(ltrim(%[1]s), 1, 26) AS TIMESTAMP), %[3]s) END",
			q, unloadable("a date before year 1, which SQL Server cannot hold"), unloadable("which is not a date SQL Server can hold"))
	}
	if local {
		// Read as the UTC wall clock; put at +00:00.
		q = "timezone('UTC', " + q + ")"
	}
	return q
}

func quoteDuck(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
