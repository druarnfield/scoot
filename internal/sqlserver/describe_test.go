package sqlserver_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqlserver"
	"github.com/druarnfield/scoot/internal/testdb"
)

// connected is a SQL Server source of the test's own: one connection to the
// test database through go-mssqldb.
func connected(t *testing.T) *sqlserver.Source {
	t.Helper()
	db, err := duck.Open(context.Background(), duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	cfg := testdb.Target(t)
	src, err := sqlserver.Connect(context.Background(), db, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(src.Close)
	return src
}

// A query's columns are described as a table's are: the same names for the
// types, lengths in characters, the collation of each string.
func TestQueryColumnsDescribesAQuerysResultAsATablesColumnsAre(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	src := connected(t)
	alias := "code_" + f.Schema
	f.Exec("CREATE TYPE " + f.Table(alias) + " FROM varchar(12) NOT NULL")
	t.Cleanup(func() {
		f.Exec("DROP TABLE IF EXISTS " + f.Table("src"))
		f.Exec("DROP TYPE " + f.Table(alias))
	})
	f.Exec("CREATE TABLE " + f.Table("src") + ` (
		id int NOT NULL, name nvarchar(40) COLLATE Latin1_General_CI_AS NULL, notes nvarchar(max) NULL,
		amount decimal(18,4) NOT NULL, at datetime2(3) NULL, d7 datetime2 NULL, t7 time NULL,
		c char(10) COLLATE Greek_CI_AS NULL, v varchar(max) COLLATE Greek_CI_AS NULL, body text COLLATE Greek_CI_AS NULL,
		code ` + f.Table(alias) + `, b binary(8) NULL, vb varbinary(max) NULL, stamp rowversion,
		moment datetimeoffset(3) NULL, node hierarchyid NULL, place geography NULL, anything sql_variant NULL,
		f float(24) NULL, x xml NULL)`)

	got, err := src.QueryColumns(ctx, `SELECT s.id AS [Order Id], s.name, s.notes, s.amount, s.at, s.d7, s.t7, s.c, s.v, s.body,
	s.code, s.b, s.vb, s.stamp, s.moment, s.node, s.place, s.anything, s.f, s.x,
	CAST(s.amount AS decimal(9,2)) AS rounded, N'it''s' AS quoted, NULL AS nothing
FROM `+f.Table("src")+` AS s`)
	if err != nil {
		t.Fatal(err)
	}
	type shape struct {
		name, typ        string
		length           int
		precision, scale int
		collation        string
	}
	var shapes []shape
	for _, c := range got {
		shapes = append(shapes, shape{c.Name, c.Type, c.Length, c.Precision, c.Scale, c.Collation})
	}
	const cp1252 = "SQL_Latin1_General_CP1_CI_AS"
	want := []shape{
		{"Order Id", "int", 0, 10, 0, ""}, {"name", "nvarchar", 40, 0, 0, "Latin1_General_CI_AS"}, {"notes", "nvarchar", -1, 0, 0, cp1252},
		{"amount", "decimal", 0, 18, 4, ""}, {"at", "datetime2", 0, 23, 3, ""}, {"d7", "datetime2", 0, 27, 7, ""}, {"t7", "time", 0, 16, 7, ""},
		{"c", "char", 10, 0, 0, "Greek_CI_AS"}, {"v", "varchar", -1, 0, 0, "Greek_CI_AS"}, {"body", "text", 0, 0, 0, "Greek_CI_AS"},
		{"code", "varchar", 12, 0, 0, cp1252}, {"b", "binary", 8, 0, 0, ""}, {"vb", "varbinary", -1, 0, 0, ""}, {"stamp", "timestamp", 0, 0, 0, ""},
		{"moment", "datetimeoffset", 0, 30, 3, ""}, {"node", "hierarchyid", 0, 0, 0, ""}, {"place", "geography", 0, 0, 0, ""},
		{"anything", "sql_variant", 0, 0, 0, ""}, {"f", "real", 0, 24, 0, ""}, {"x", "xml", 0, 0, 0, ""},
		{"rounded", "decimal", 0, 9, 2, ""}, {"quoted", "nvarchar", 4, 0, 0, cp1252}, {"nothing", "int", 0, 10, 0, ""},
	}
	if !reflect.DeepEqual(shapes, want) {
		t.Errorf("columns:\n got %+v\nwant %+v", shapes, want)
	}

	// The same columns read from sys.columns say the same.
	f.Exec("CREATE VIEW " + f.Table("src_view") + " AS SELECT id, name, notes, amount, at, d7, t7, c, v, body, code, b, vb, moment, node, place, anything, f, x FROM " + f.Table("src"))
	t.Cleanup(func() { f.Exec("DROP VIEW IF EXISTS " + f.Table("src_view")) })
	object, _ := source.ParseSQLServerObject(f.Table("src_view"))
	fromTable, err := src.TableColumns(ctx, object)
	if err != nil {
		t.Fatal(err)
	}
	fromQuery, err := src.QueryColumns(ctx, "SELECT * FROM "+f.Table("src_view"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromQuery, fromTable) {
		t.Errorf("a query's columns differ from the table's:\nquery %+v\ntable %+v", fromQuery, fromTable)
	}
}

// What the source says of a query it rejects is the error, number and all.
func TestQueryColumnsGivesTheSourcesErrorForAQueryItRejects(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	src := connected(t)

	_, err := src.QueryColumns(ctx, "SELECT id FROM "+f.Table("no_such_table"))
	var refused *mssql.Error
	if !errors.As(err, &refused) || !strings.Contains(err.Error(), "Invalid object name '"+f.Table("no_such_table")+"'") {
		t.Errorf("a missing table gave %v, want the source's error", err)
	}
	_, err = src.QueryColumns(ctx, "SELECT id FROM WHERE")
	if !errors.As(err, &refused) || !strings.Contains(err.Error(), "Incorrect syntax") {
		t.Errorf("a syntax error gave %v, want the source's error", err)
	}

	// A statement with no result has no columns to describe.
	f.Exec("CREATE TABLE " + f.Table("t") + " (id int)")
	_, err = src.QueryColumns(ctx, "DELETE FROM "+f.Table("t"))
	if err == nil || !strings.Contains(err.Error(), "returns no result") {
		t.Errorf("a statement with no result gave %v", err)
	}
	// A column with no name cannot be a target column.
	_, err = src.QueryColumns(ctx, "SELECT 1, 2 AS two")
	if err == nil || !strings.Contains(err.Error(), "column 1 has no name") {
		t.Errorf("an unnamed column gave %v", err)
	}
}

// SQL Server takes no WITH, no outer ORDER BY and nothing but one SELECT as
// the source of a SELECT, which a query read past a watermark is. Each is
// refused with what to do; an ORDER BY that says which rows there are, and a
// comment at the end, are no hindrance.
func TestAQueryThatCannotBeTheSourceOfASelectIsRefusedWithWhatToDo(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	src := connected(t)
	const with, orderBy = "write the WITH as a subquery", "take the ORDER BY out"
	for query, want := range map[string]string{
		"WITH a AS (SELECT 1 AS id) SELECT id FROM a":              with,
		"-- all\n;WITH a AS (SELECT 1 AS id) SELECT id FROM a":     with,
		"WITH a AS (SELECT 1 AS id) SELECT id FROM a ORDER BY id":  with,
		"SELECT 1 AS id ORDER BY id":                               orderBy,
		"SELECT 1 AS id ORDER BY id;":                              orderBy,
		"SELECT 1 AS id;":                                          "Incorrect syntax near ';'",
		"SELECT 1 AS id OPTION (MAXDOP 1)":                         "no semicolon at its end",
		"SET NOCOUNT ON; SELECT 1 AS id":                           "must be one SELECT",
		"SELECT TOP 5 object_id AS id FROM sys.objects ORDER BY 1": "",
		"SELECT 1 AS [a ] b] -- newest last":                       "",
	} {
		query = strings.ReplaceAll(query, "[a ] b]", "[a ]] b]")
		columns, err := src.QueryColumns(context.Background(), query)
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		problem, err := src.CheckQueryFrom(context.Background(), query, columns)
		if err != nil {
			t.Errorf("%s: %v", query, err)
		}
		if (problem == "") != (want == "") || !strings.Contains(problem, want) || strings.Contains(problem, "\n") {
			t.Errorf("%s: refused with %q, want it to say %q", query, problem, want)
		}
	}
	// Anything but a refusal of the statement is an error and no verdict on it.
	// Another session holds the table, so the server has no answer to give: a
	// check it has answered before the driver looks at the context is a
	// verdict, cancelled or not.
	f.Exec("CREATE TABLE " + f.Table("held") + " (id int)")
	other, err := f.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Rollback()
	if _, err := other.Exec(context.Background(), "ALTER TABLE "+f.Table("held")+" ADD more int"); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if problem, err := src.CheckQueryFrom(cancelled, "SELECT id FROM "+f.Table("held"), []source.Column{{Name: "id", Type: "int"}}); problem != "" || !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled check gives %q, %v", problem, err)
	}
}
