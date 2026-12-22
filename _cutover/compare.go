// Package cutover is the parity harness of the Go drivers' cutovers (#209,
// change 2): the same pipelines through two images, and the targets compared.
// README.md says how it is run and what passes.
package cutover

import (
	"fmt"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// ended is how one side's pipeline run ended.
type ended struct {
	// Outcome is the pipeline run's outcome, and Code its failure code.
	Outcome, Code string
	// Number is the failure's sql_error_number.
	Number *int
	// Summary is the change summary of a pipeline run that succeeded.
	Summary string
}

func (e ended) String() string {
	if e.Code == "" {
		return e.Outcome
	}
	return e.Outcome + " (" + e.Code + ")"
}

func (e ended) number() string {
	if e.Number == nil {
		return "null"
	}
	return fmt.Sprint(*e.Number)
}

// server is a SQL Server the targets are on.
type server interface {
	Exec(tsql string)
	Query(tsql string) [][]any
}

// endDifferences is bar (a): the same outcome, and on failure the same code.
// The error number and the change summary are part of the contract too, so
// they are held as well; the message is not.
func endDifferences(before, after ended) []string {
	if before.Outcome != after.Outcome || before.Code != after.Code {
		return []string{fmt.Sprintf("outcome: before %s, after %s", before, after)}
	}
	var out []string
	if before.number() != after.number() {
		out = append(out, fmt.Sprintf("sql_error_number: before %s, after %s", before.number(), after.number()))
	}
	if before.Summary != after.Summary {
		out = append(out, fmt.Sprintf("change summary: before %s, after %s", before.Summary, after.Summary))
	}
	return out
}

// definition is a table as the server's catalog describes it, a line for
// each column, index and constraint; nil when there is no such table.
func definition(on server, table string) []string {
	id := "OBJECT_ID(" + sqltext.NString(table) + ")"
	var lines []string
	// A constraint's name can be the server's own invention, so its kind and
	// not its name is compared.
	for _, row := range on.Query(`SELECT line FROM (
SELECT 1 AS part, N'' AS name, column_id AS place,
	CONCAT(N'column ', ROW_NUMBER() OVER (ORDER BY column_id), N': ', name, N' ', TYPE_NAME(user_type_id),
	N' length ', max_length, N' precision ', precision, N' scale ', scale,
	CASE WHEN is_nullable = 1 THEN N' NULL' ELSE N' NOT NULL' END, N' COLLATE ' + collation_name,
	CASE WHEN is_identity = 1 THEN N' identity' END, CASE WHEN is_computed = 1 THEN N' computed' END) AS line
FROM sys.columns WHERE object_id = ` + id + `
UNION ALL
SELECT 2, i.name, x.index_column_id,
	CONCAT(N'index ', i.name, N': ', i.type_desc COLLATE DATABASE_DEFAULT, CASE WHEN i.is_unique = 1 THEN N' unique' END,
	CASE WHEN i.is_primary_key = 1 THEN N' primary key' END, N' on ', x.index_column_id, N' ', c.name, CASE WHEN x.is_descending_key = 1 THEN N' DESC' END,
	CASE WHEN x.is_included_column = 1 THEN N' included' END, N' where ' + i.filter_definition)
FROM sys.indexes i JOIN sys.index_columns x ON x.object_id = i.object_id AND x.index_id = i.index_id
JOIN sys.columns c ON c.object_id = x.object_id AND c.column_id = x.column_id
WHERE i.object_id = ` + id + `
UNION ALL
SELECT 3, N'', 0, CONCAT(N'constraint: ', type_desc COLLATE DATABASE_DEFAULT) FROM sys.objects WHERE parent_object_id = ` + id + `
) d ORDER BY part, name, place, line`) {
		lines = append(lines, mssql.String(row[0]))
	}
	return lines
}

// definitionDifferences is bar (b): the two tables are the same column for
// column, with their indexes and constraints. Two missing tables are the
// same.
func definitionDifferences(on server, before, after string) []string {
	b, a := definition(on, before), definition(on, after)
	switch {
	case b == nil && a == nil:
		return nil
	case a == nil:
		return []string{"target: only before has a target"}
	case b == nil:
		return []string{"target: only after has a target"}
	}
	var out []string
	for _, line := range b {
		if !slices.Contains(a, line) {
			out = append(out, "definition: only before has "+line)
		}
	}
	for _, line := range a {
		if !slices.Contains(b, line) {
			out = append(out, "definition: only after has "+line)
		}
	}
	return out
}

// rowDifferences is bar (c): every row is in both tables equally often. It
// takes two tables of one definition. A value is compared by the hash of its
// own bytes, on the server, so no collation, padding rule or driver decides
// what is equal.
func rowDifferences(on server, before, after string) []string {
	var columns, hashes []string
	for _, row := range on.Query("SELECT name FROM sys.columns WHERE object_id = OBJECT_ID(" + sqltext.NString(before) + ") ORDER BY column_id") {
		name := mssql.String(row[0])
		columns = append(columns, name)
		hashes = append(hashes, fmt.Sprintf("HASHBYTES('SHA2_256', CAST(%s AS varbinary(max))) AS h%d", sqltext.Bracket(name), len(hashes)))
	}
	if columns == nil {
		return nil
	}
	both := fmt.Sprintf("(SELECT 1 AS side, %[1]s FROM %[2]s UNION ALL SELECT -1, %[1]s FROM %[3]s) b", strings.Join(hashes, ", "), before, after)
	// uneven counts the distinct values of some columns that are not in both
	// tables equally often.
	uneven := func(group string) int64 {
		return mssql.Int(on.Query("SELECT COUNT_BIG(*) AS n FROM (SELECT SUM(side) AS n FROM " + both + " GROUP BY " + group + " HAVING SUM(side) <> 0) u")[0][0])
	}
	keys := make([]string, len(columns))
	for i := range keys {
		keys[i] = fmt.Sprintf("h%d", i)
	}
	rows := uneven(strings.Join(keys, ", "))
	if rows == 0 {
		return nil
	}
	count := func(table string) int64 {
		return mssql.Int(on.Query("SELECT COUNT_BIG(*) AS n FROM " + table)[0][0])
	}
	var differ []string
	for i, column := range columns {
		if n := uneven(keys[i]); n > 0 {
			differ = append(differ, fmt.Sprintf("%s (%d values)", column, n))
		}
	}
	where := "each column holds the same values, in other rows"
	if differ != nil {
		where = "in " + strings.Join(differ, ", ")
	}
	return []string{fmt.Sprintf("rows: %d rows before, %d after; %d distinct rows are not in both equally often: %s", count(before), count(after), rows, where)}
}
