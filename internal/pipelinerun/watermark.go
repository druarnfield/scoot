package pipelinerun

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// aheadAllowed is how far ahead of scoot's clock, in UTC, a date can be and
// still be the watermark: a day, so that a source that keeps local time needs
// no time zone. A date further ahead would hide every row before it. Nor does
// a merge that keeps the newest row of each key take such a row.
const aheadAllowed = 24 * time.Hour

// aheadLimit is the latest date that is not too far ahead, the same for the
// whole pipeline run: the rows the watermark passes over and the rows such a
// merge refuses are then the same ones.
func (r *run) aheadLimit() time.Time {
	if r.limit.IsZero() {
		r.limit = time.Now().UTC().Add(aheadAllowed)
	}
	return r.limit
}

// pastLimit is the DuckDB predicate for a date past the limit, of the value
// stagedValue gives.
func pastLimit(value string, limit time.Time) string {
	return value + " > TIMESTAMP " + sqltext.String(limit.Format(source.WatermarkTime))
}

// takeWatermark is the watermark this pipeline run records: the greatest
// value among the rows its ordinary read extracted, never the source's own
// greatest and never a clock, since scoot vouches only for rows it has seen.
// It is nil for a pipeline with no watermark. With no value that can be one,
// the value the read went on from stays. A row that only a range of a sweep
// brought in, which swept has marked, gives none: it is below the start of the
// ordinary read, and would move the watermark back where that read has no row.
//
// It counts into the result the rows no watermark is ever past, which every
// run reads again.
func (r *run) takeWatermark(ctx context.Context, stage string, from *plan.Watermark, swept *swept) (*source.Watermark, error) {
	if from == nil {
		return nil, nil
	}
	keeps := &source.Watermark{
		Column: from.Column.Name, Family: from.Family, SourceType: from.SourceType,
		Source: r.Source.Name, Reads: from.Reads,
	}
	greatest, withoutValue, ahead, err := greatestValue(ctx, r.DB, stage, from.Column, from.Family, r.aheadLimit(), swept.outsideRanges())
	if err != nil {
		return nil, err
	}
	r.result.Watermark.RowsWithoutValue, r.result.Watermark.RowsAhead = &withoutValue, &ahead
	switch {
	case greatest != nil:
		keeps.Value = greatest
	case from.Record != nil:
		// The value keeps the type it was read as.
		keeps.Value, keeps.SourceType = from.Record.Value, from.Record.SourceType
	}
	return keeps, nil
}

// greatestValue is the greatest value of a column of a staged extract that is
// not past the limit, written as a watermark's value is, and nil when no row
// has one; with how many rows have a NULL there, and how many a date past the
// limit. Only a date and time has a limit. among is the DuckDB predicate of the
// rows the greatest is taken from; the counts are of every row.
func greatestValue(ctx context.Context, db stagedDB, stage string, column source.Column, family source.Family, limit time.Time, among string) (greatest *string, withoutValue, ahead int64, err error) {
	value, err := stagedValue(ctx, db, stage, column, family)
	if err != nil {
		return nil, 0, 0, err
	}
	usable, past, written := "true", "false", "CAST(%s AS VARCHAR)"
	switch family {
	case source.FamilyDatetime:
		// A date before the year 1 is no target's, and fails the check.
		past = pastLimit("v", limit)
		usable = "v >= TIMESTAMP '0001-01-01' AND NOT " + past
		written = "strftime(%s, '%%Y-%%m-%%d %%H:%%M:%%S.%%f')"
	case source.FamilyRowversion:
		written = "hex(%s)"
	}
	rows, err := queryStaged(ctx, db, fmt.Sprintf(
		"SELECT %s, count(*) FILTER (WHERE missing), count(*) FILTER (WHERE %s) FROM (SELECT %s AS v, %s IS NULL AS missing, %s AS among FROM %s)",
		fmt.Sprintf(written, "max(v) FILTER (WHERE among AND "+usable+")"), past, value, sqltext.DuckName(column.Name), among, sqltext.DuckName(stage)))
	if err != nil {
		return nil, 0, 0, err
	}
	defer rows.Close()
	var found sql.NullString
	for rows.Next() {
		if err := rows.Scan(&found, &withoutValue, &ahead); err != nil {
			return nil, 0, 0, err
		}
	}
	if found.Valid {
		if family == source.FamilyNumber {
			found.String = withLeadingZero(found.String)
		}
		greatest = &found.String
	}
	return greatest, withoutValue, ahead, rows.Err()
}

// withLeadingZero is a number as DuckDB writes it, with the 0 before the point
// that it leaves out for a decimal whose digits are all decimal places: .50000
// from a decimal(5,5). A watermark's format has a digit there.
func withLeadingZero(number string) string {
	digits, negative := strings.CutPrefix(number, "-")
	if !strings.HasPrefix(digits, ".") {
		return number
	}
	if negative {
		return "-0" + digits
	}
	return "0" + digits
}

// stagedValue is the DuckDB expression of a watermark column's value in a
// staged extract, before the check converts anything: of a type whose order is
// the watermark's.
func stagedValue(ctx context.Context, db stagedDB, stage string, column source.Column, family source.Family) (string, error) {
	name := sqltext.DuckName(column.Name)
	asText, err := stagedAsText(ctx, db, stage, column.Name)
	switch {
	case err != nil:
		return "", err
	case family == source.FamilyNumber && asText:
		// A NUMBER whose digits no decimal is wide enough for.
		return fmt.Sprintf("TRY_CAST(%s AS DECIMAL(38,%d))", name, min(max(column.Scale, 0), 38)), nil
	case family == source.FamilyDatetime && asText:
		// A timestamp of seven to nine digits is the text Oracle printed, a
		// space or a sign first. It is cut to microseconds, as every other
		// date already is.
		return fmt.Sprintf("TRY_CAST(left(ltrim(%s), %d) AS TIMESTAMP)", name, len(source.WatermarkTime)), nil
	case family == source.FamilyDatetime:
		return "CAST(" + name + " AS TIMESTAMP)", nil
	}
	return name, nil
}

// stagedAsText says a column of a staged extract is held as text.
func stagedAsText(ctx context.Context, db stagedDB, stage, column string) (bool, error) {
	rows, err := queryStaged(ctx, db, "SELECT count(*) FROM duckdb_columns() WHERE table_name = "+sqltext.String(stage)+
		" AND column_name = "+sqltext.String(column)+" AND data_type = 'VARCHAR'")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	var n int64
	for rows.Next() {
		if err := rows.Scan(&n); err != nil {
			return false, err
		}
	}
	return n > 0, rows.Err()
}
