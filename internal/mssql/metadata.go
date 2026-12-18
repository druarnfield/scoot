package mssql

import (
	"context"
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/source"
)

// ErrNoSuchObject is the error for a source object that does not exist or
// that the login cannot see.
type ErrNoSuchObject struct {
	Object string
}

func (e *ErrNoSuchObject) Error() string {
	return fmt.Sprintf("%s does not exist on the source, or the login cannot see it", e.Object)
}

// TableColumns reads a table's or view's columns from sys.columns, in column
// order.
func (s *Server) TableColumns(ctx context.Context, object source.SQLServerObject) ([]source.Column, error) {
	sys := "sys"
	if db := object.Database(); db != "" {
		sys = Quote(db) + ".sys"
	}
	columns, err := readColumns(ctx, s, sys, object.Quoted())
	if err != nil {
		return nil, err
	}
	if len(columns) == 0 {
		return nil, &ErrNoSuchObject{Object: object.Quoted()}
	}
	return columns, nil
}

// readColumns reads the columns of an object from the sys views of its
// database, in column order; none when there is no such object.
func readColumns(ctx context.Context, r Runner, sys, quotedObject string) ([]source.Column, error) {
	rows, err := r.Query(ctx, fmt.Sprintf(`SELECT c.name, t.name AS type_name, CAST(c.max_length AS int) AS max_length,
	CAST(c.precision AS int) AS precision, CAST(c.scale AS int) AS scale, c.is_nullable, c.collation_name
FROM %[1]s.columns c
JOIN %[1]s.types t ON t.system_type_id = c.system_type_id AND t.user_type_id = c.system_type_id
WHERE c.object_id = OBJECT_ID(%[2]s)
ORDER BY c.column_id`, sys, Literal(quotedObject)))
	if err != nil {
		return nil, err
	}
	columns := make([]source.Column, len(rows))
	for i, row := range rows {
		c := source.Column{
			Name: String(row[0]), Type: String(row[1]),
			Precision: int(Int(row[3])), Scale: int(Int(row[4])),
			Nullable: Bool(row[5]), Collation: String(row[6]),
		}
		// max_length is in bytes; -1 is max.
		length := int(Int(row[2]))
		switch strings.ToLower(c.Type) {
		case "nchar", "nvarchar":
			if length > 0 {
				length /= 2
			}
			c.Length = length
		case "char", "varchar", "binary", "varbinary":
			c.Length = length
		}
		columns[i] = c
	}
	return columns, nil
}

// Target is what the instance holds where a target would be.
type Target struct {
	DatabaseExists, SchemaExists, TableExists bool
	// Columns are the table's columns as it stands, in its own order, each
	// with its true nullability; nil when there is no table.
	Columns []source.Column
	// Rows is the table's row count from table metadata; zero when there is
	// no table.
	Rows int64
}

// ReadTarget reads whether a target's database, schema and table exist and,
// of a table that does, its columns and its row count. Everything is read
// from metadata: no row of the table is.
func ReadTarget(ctx context.Context, r Runner, database, schema, table string) (Target, error) {
	rows, err := r.Query(ctx, fmt.Sprintf("SELECT DB_ID(%s) AS id", Literal(database)))
	if err != nil {
		return Target{}, err
	}
	if len(rows) == 0 || Null(rows[0][0]) {
		return Target{}, nil
	}
	rows, err = r.Query(ctx, fmt.Sprintf(
		"SELECT (SELECT COUNT(*) FROM %s.sys.schemas WHERE name = %s) AS schemas, OBJECT_ID(%s) AS id",
		Quote(database), Literal(schema), Literal(Quote(database)+"."+Quote(schema)+"."+Quote(table))))
	if err != nil {
		return Target{}, err
	}
	target := Target{DatabaseExists: true, SchemaExists: Int(rows[0][0]) > 0, TableExists: !Null(rows[0][1])}
	if !target.TableExists {
		return target, nil
	}
	sys, quoted := Quote(database)+".sys", Quote(database)+"."+Quote(schema)+"."+Quote(table)
	if target.Columns, err = readColumns(ctx, r, sys, quoted); err != nil {
		return Target{}, err
	}
	// The heap or the clustered index holds the rows, in one or more
	// partitions.
	rows, err = r.Query(ctx, fmt.Sprintf(
		"SELECT CAST(COALESCE(SUM(p.rows), 0) AS bigint) AS row_count FROM %s.partitions p WHERE p.object_id = OBJECT_ID(%s) AND p.index_id IN (0, 1)",
		sys, Literal(quoted)))
	if err != nil {
		return Target{}, err
	}
	target.Rows = Int(rows[0][0])
	return target, nil
}
