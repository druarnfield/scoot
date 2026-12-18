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
	return Columns(ctx, s, object)
}

// Columns reads a table's or view's columns from sys.columns, in column
// order, through any runner. A column of an alias type is given as its
// system type; a column of a CLR type (hierarchyid, geography, geometry, or
// one of the database's own) keeps that type's name.
func Columns(ctx context.Context, r Runner, object source.SQLServerObject) ([]source.Column, error) {
	sys := "sys"
	if db := object.Database(); db != "" {
		sys = Quote(db) + ".sys"
	}
	rows, err := r.Query(ctx, fmt.Sprintf(`SELECT c.name, COALESCE(st.name, ut.name) AS type_name, CAST(c.max_length AS int) AS max_length,
	CAST(c.precision AS int) AS precision, CAST(c.scale AS int) AS scale, c.is_nullable, c.collation_name
FROM %[1]s.columns c
JOIN %[1]s.types ut ON ut.user_type_id = c.user_type_id
LEFT JOIN %[1]s.types st ON st.user_type_id = c.system_type_id AND st.system_type_id = c.system_type_id
WHERE c.object_id = OBJECT_ID(%[2]s)
ORDER BY c.column_id`, sys, Literal(object.Quoted())))
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, &ErrNoSuchObject{Object: object.Quoted()}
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
	// Collation is the database's default collation and CodePage that
	// collation's code page; empty and zero when the database does not
	// exist.
	Collation string
	CodePage  int
}

// ReadTarget reads whether a target's database, schema and table exist, and
// the database's default collation.
func ReadTarget(ctx context.Context, r Runner, database, schema, table string) (Target, error) {
	rows, err := r.Query(ctx, fmt.Sprintf(`SELECT DB_ID(%[1]s) AS id, CAST(DATABASEPROPERTYEX(%[1]s, 'Collation') AS nvarchar(128)) AS collation,
	CAST(COLLATIONPROPERTY(CAST(DATABASEPROPERTYEX(%[1]s, 'Collation') AS nvarchar(128)), 'CodePage') AS int) AS code_page`, Literal(database)))
	if err != nil {
		return Target{}, err
	}
	if len(rows) == 0 || Null(rows[0][0]) {
		return Target{}, nil
	}
	target := Target{DatabaseExists: true}
	if !Null(rows[0][1]) {
		target.Collation = String(rows[0][1])
	}
	if !Null(rows[0][2]) {
		target.CodePage = int(Int(rows[0][2]))
	}
	rows, err = r.Query(ctx, fmt.Sprintf(
		"SELECT (SELECT COUNT(*) FROM %s.sys.schemas WHERE name = %s) AS schemas, OBJECT_ID(%s) AS id",
		Quote(database), Literal(schema), Literal(Quote(database)+"."+Quote(schema)+"."+Quote(table))))
	if err != nil {
		return Target{}, err
	}
	target.SchemaExists, target.TableExists = Int(rows[0][0]) > 0, !Null(rows[0][1])
	return target, nil
}

// TableRows is a table's row count from table metadata: no row is read.
func TableRows(ctx context.Context, r Runner, database, schema, table string) (int64, error) {
	rows, err := r.Query(ctx, fmt.Sprintf(
		"SELECT COALESCE(SUM(p.rows), 0) AS n FROM %s.sys.partitions p WHERE p.object_id = OBJECT_ID(%s) AND p.index_id IN (0, 1)",
		Quote(database), Literal(Quote(database)+"."+Quote(schema)+"."+Quote(table))))
	if err != nil {
		return 0, err
	}
	return Int(rows[0][0]), nil
}
