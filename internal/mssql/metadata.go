package mssql

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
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
// order, through any executor. A column of an alias type is given as its
// system type; a column of a CLR type (hierarchyid, geography, geometry, or
// one of the database's own) keeps that type's name.
func Columns(ctx context.Context, r Executor, object source.SQLServerObject) ([]source.Column, error) {
	sys := "sys"
	if db := object.Database(); db != "" {
		sys = sqltext.Bracket(db) + ".sys"
	}
	rows, err := r.Query(ctx, fmt.Sprintf(`SELECT c.name, COALESCE(st.name, ut.name) AS type_name, CAST(c.max_length AS int) AS max_length,
	CAST(c.precision AS int) AS precision, CAST(c.scale AS int) AS scale, c.is_nullable, c.collation_name
FROM %[1]s.columns c
JOIN %[1]s.types ut ON ut.user_type_id = c.user_type_id
LEFT JOIN %[1]s.types st ON st.user_type_id = c.system_type_id AND st.system_type_id = c.system_type_id
WHERE c.object_id = OBJECT_ID(%[2]s)
ORDER BY c.column_id`, sys, sqltext.NString(object.Quoted())))
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, &ErrNoSuchObject{Object: object.Quoted()}
	}
	columns := make([]source.Column, len(rows))
	for i, row := range rows {
		columns[i] = column(String(row[0]), String(row[1]), int(Int(row[2])), int(Int(row[3])), int(Int(row[4])), Bool(row[5]), String(row[6]))
	}
	return columns, nil
}

// column is one column as SQL Server's metadata describes it, sys.columns
// and the description of a result set alike: maxLength is in bytes, and -1
// is max.
func column(name, typ string, maxLength, precision, scale int, nullable bool, collation string) source.Column {
	c := source.Column{Name: name, Type: typ, Precision: precision, Scale: scale, Nullable: nullable, Collation: collation}
	switch strings.ToLower(typ) {
	case "nchar", "nvarchar":
		if maxLength > 0 {
			maxLength /= 2
		}
		c.Length = maxLength
	case "char", "varchar", "binary", "varbinary":
		c.Length = maxLength
	}
	return c
}

// ErrNoResult is the error for a query that returns no result set.
var ErrNoResult = errors.New("the query returns no result set: it must be one statement that returns rows")

// QueryColumns reads the columns of a query's result from
// sp_describe_first_result_set, in the result's order, as Columns gives a
// table's: the query is described, never run, and no row is read. A query
// the source rejects gives the source's error.
func (s *Server) QueryColumns(ctx context.Context, tsql string) ([]source.Column, error) {
	rows, err := s.Query(ctx, "EXEC sys.sp_describe_first_result_set @tsql = "+sqltext.NString(tsql)+", @params = NULL, @browse_information_mode = 0")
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
		if Null(row[2]) || String(row[2]) == "" {
			return nil, fmt.Errorf("column %d has no name: give it one with AS", i+1)
		}
		// A system type is named with its length or precision, as
		// varchar(12) and decimal(18,4); a CLR type has only its own name.
		typ, _, _ := strings.Cut(String(row[5]), "(")
		if typ == "" {
			typ = String(row[13])
		}
		columns[i] = column(String(row[2]), typ, int(Int(row[6])), int(Int(row[7])), int(Int(row[8])), Bool(row[3]), String(row[9]))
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
func ReadTarget(ctx context.Context, r Executor, database, schema, table string) (Target, error) {
	rows, err := r.Query(ctx, fmt.Sprintf(`SELECT DB_ID(%[1]s) AS id, CAST(DATABASEPROPERTYEX(%[1]s, 'Collation') AS nvarchar(128)) AS collation,
	CAST(COLLATIONPROPERTY(CAST(DATABASEPROPERTYEX(%[1]s, 'Collation') AS nvarchar(128)), 'CodePage') AS int) AS code_page`, sqltext.NString(database)))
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
		sqltext.Bracket(database), sqltext.NString(schema), sqltext.NString(sqltext.Bracket(database)+"."+sqltext.Bracket(schema)+"."+sqltext.Bracket(table))))
	if err != nil {
		return Target{}, err
	}
	target.SchemaExists, target.TableExists = Int(rows[0][0]) > 0, !Null(rows[0][1])
	return target, nil
}

// TableRows is a table's row count from table metadata: no row is read.
func TableRows(ctx context.Context, r Executor, database, schema, table string) (int64, error) {
	rows, err := r.Query(ctx, fmt.Sprintf(
		"SELECT COALESCE(SUM(p.rows), 0) AS n FROM %s.sys.partitions p WHERE p.object_id = OBJECT_ID(%s) AND p.index_id IN (0, 1)",
		sqltext.Bracket(database), sqltext.NString(sqltext.Bracket(database)+"."+sqltext.Bracket(schema)+"."+sqltext.Bracket(table))))
	if err != nil {
		return 0, err
	}
	return Int(rows[0][0]), nil
}

// collationName is what a collation's name is made of.
var collationName = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

// CodePage asks the server which code points of U+0000 to U+FFFF the code
// page of a collation holds: those that come back unchanged, under a binary
// comparison, from a cast to varchar in that collation. The surrogates are
// not characters and are left out. It is one query, and its answer is kept:
// a later call for the same collation asks nothing.
//
// A table built into scoot is the wrong source: the server maps some
// unassigned bytes its own way.
func (s *Server) CodePage(ctx context.Context, collation string) ([]int, error) {
	if !collationName.MatchString(collation) {
		return nil, fmt.Errorf("%q is not a collation's name", collation)
	}
	key := strings.ToLower(collation)
	s.mu.Lock()
	held, ok := s.codePages[key]
	s.mu.Unlock()
	if ok {
		return held, nil
	}
	rows, err := s.Query(ctx, fmt.Sprintf(`WITH n AS (
	SELECT TOP (65536) CAST(ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) - 1 AS int) AS i
	FROM sys.all_columns a CROSS JOIN sys.all_columns b)
SELECT i FROM (SELECT i, CAST(NCHAR(i) COLLATE %s AS varchar(8)) AS v FROM n WHERE i NOT BETWEEN 55296 AND 57343) t
WHERE CAST(v AS nvarchar(8)) COLLATE Latin1_General_100_BIN2 = NCHAR(i) AND DATALENGTH(v) > 0
ORDER BY i`, collation))
	if err != nil {
		return nil, err
	}
	held = make([]int, len(rows))
	for i, row := range rows {
		held[i] = int(Int(row[0]))
	}
	s.mu.Lock()
	if s.codePages == nil {
		s.codePages = map[string][]int{}
	}
	s.codePages[key] = held
	s.mu.Unlock()
	return held, nil
}

// ClusteredIndex reads a table's clustered index from sys.indexes: nil for
// a heap. No row of the table is read.
func ClusteredIndex(ctx context.Context, r Executor, database, schema, table string) (*definition.Index, error) {
	// Index 1 is the clustered index, rowstore (type 1) or columnstore
	// (type 5), whose columns are no key.
	rows, err := r.Query(ctx, fmt.Sprintf(`SELECT i.name, CAST(i.type AS int) AS type, i.is_unique, i.is_primary_key, i.is_unique_constraint,
	c.name AS column_name, ic.is_descending_key
FROM %[1]s.sys.indexes i
LEFT JOIN %[1]s.sys.index_columns ic ON ic.object_id = i.object_id AND ic.index_id = i.index_id AND ic.key_ordinal > 0
LEFT JOIN %[1]s.sys.columns c ON c.object_id = ic.object_id AND c.column_id = ic.column_id
WHERE i.object_id = OBJECT_ID(%[2]s) AND i.index_id = 1
ORDER BY ic.key_ordinal`, sqltext.Bracket(database), sqltext.NString(sqltext.Bracket(database)+"."+sqltext.Bracket(schema)+"."+sqltext.Bracket(table))))
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	first := rows[0]
	index := &definition.Index{Name: String(first[0]), Constraint: Bool(first[3]) || Bool(first[4])}
	index.Plain = Int(first[1]) == 1 && !Bool(first[2]) && !index.Constraint
	for _, row := range rows {
		if Null(row[5]) {
			continue
		}
		index.Columns = append(index.Columns, String(row[5]))
		if Bool(row[6]) {
			index.Plain = false
		}
	}
	return index, nil
}
