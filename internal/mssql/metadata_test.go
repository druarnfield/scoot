package mssql_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestTableColumnsReadsSysColumnsInColumnOrder(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	f.Exec("CREATE TABLE " + f.Table("src") + ` (
		id int NOT NULL, big bigint NULL, name nvarchar(40) COLLATE Latin1_General_CI_AS NULL,
		notes nvarchar(max) COLLATE Latin1_General_CI_AS NULL, amount decimal(18,4) NOT NULL,
		at datetime2(3) NULL, flag bit NULL)`)

	object, err := source.ParseSQLServerObject(testdb.Database() + "." + f.Table("src"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := mssql.Columns(ctx, f.Server(), object)
	if err != nil {
		t.Fatal(err)
	}
	want := []source.Column{
		{Name: "id", Type: "int", Precision: 10},
		{Name: "big", Type: "bigint", Precision: 19, Nullable: true},
		{Name: "name", Type: "nvarchar", Length: 40, Nullable: true, Collation: "Latin1_General_CI_AS"},
		{Name: "notes", Type: "nvarchar", Length: -1, Nullable: true, Collation: "Latin1_General_CI_AS"},
		{Name: "amount", Type: "decimal", Precision: 18, Scale: 4},
		{Name: "at", Type: "datetime2", Precision: 23, Scale: 3, Nullable: true},
		{Name: "flag", Type: "bit", Precision: 1, Nullable: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("columns:\n got %+v\nwant %+v", got, want)
	}

	missing, _ := source.ParseSQLServerObject(f.Table("no_such_table"))
	_, err = mssql.Columns(ctx, f.Server(), missing)
	var none *mssql.ErrNoSuchObject
	if !errors.As(err, &none) {
		t.Errorf("a missing table gave %v, want ErrNoSuchObject", err)
	}
}

// Every type's name arrives as sys.types has it: a CLR type keeps its own
// name, an alias type gives its system type, and a string's length is in
// characters.
func TestTableColumnsNamesEveryKindOfType(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	alias := "code_" + f.Schema
	f.Exec("CREATE TYPE " + f.Table(alias) + " FROM varchar(12) NOT NULL")
	t.Cleanup(func() {
		f.Exec("DROP TABLE IF EXISTS " + f.Table("src"))
		f.Exec("DROP TYPE " + f.Table(alias))
	})
	f.Exec("CREATE TABLE " + f.Table("src") + ` (
		node hierarchyid NULL, place geography NULL, shape geometry NULL, anything sql_variant NULL,
		moment datetimeoffset(3) NULL, code ` + f.Table(alias) + `, name sysname NULL,
		c char(4500) COLLATE Greek_CI_AS NULL, v varchar(max) COLLATE Greek_CI_AS NULL, body text COLLATE Greek_CI_AS NULL,
		n nchar(7) NULL, b binary(8) NULL, vb varbinary(max) NULL, stamp rowversion,
		t7 time NULL, d7 datetime2 NULL, f float(24) NULL, g float NULL, x xml NULL)`)

	object, err := source.ParseSQLServerObject(f.Table("src"))
	if err != nil {
		t.Fatal(err)
	}
	columns, err := mssql.Columns(ctx, f.Server(), object)
	if err != nil {
		t.Fatal(err)
	}
	type shape struct {
		name, typ string
		length    int
		scale     int
		collation string
	}
	var got []shape
	for _, c := range columns {
		got = append(got, shape{c.Name, c.Type, c.Length, c.Scale, c.Collation})
	}
	const cp1252 = "SQL_Latin1_General_CP1_CI_AS"
	want := []shape{
		{"node", "hierarchyid", 0, 0, ""}, {"place", "geography", 0, 0, ""}, {"shape", "geometry", 0, 0, ""},
		{"anything", "sql_variant", 0, 0, ""}, {"moment", "datetimeoffset", 0, 3, ""},
		{"code", "varchar", 12, 0, cp1252}, {"name", "nvarchar", 128, 0, cp1252},
		{"c", "char", 4500, 0, "Greek_CI_AS"}, {"v", "varchar", -1, 0, "Greek_CI_AS"}, {"body", "text", 0, 0, "Greek_CI_AS"},
		{"n", "nchar", 7, 0, cp1252}, {"b", "binary", 8, 0, ""}, {"vb", "varbinary", -1, 0, ""}, {"stamp", "timestamp", 0, 0, ""},
		{"t7", "time", 0, 7, ""}, {"d7", "datetime2", 0, 7, ""}, {"f", "real", 0, 0, ""}, {"g", "float", 0, 0, ""}, {"x", "xml", 0, 0, ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("columns:\n got %+v\nwant %+v", got, want)
	}
}

func TestReadTargetSaysWhatExists(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	f.Exec("CREATE TABLE " + f.Table("there") + " (id int)")

	// A database of another default collation, in a multi-byte code page.
	japanese := testdb.Database() + "_" + f.Schema + "_jp"
	f.Exec("CREATE DATABASE " + sqltext.Bracket(japanese) + " COLLATE Japanese_CI_AS")
	t.Cleanup(func() {
		f.Exec(fmt.Sprintf("ALTER DATABASE %[1]s SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE %[1]s", sqltext.Bracket(japanese)))
	})

	// The test database has the server's default collation.
	here := func(t mssql.Target) mssql.Target {
		t.DatabaseExists, t.Collation, t.CodePage = true, "SQL_Latin1_General_CP1_CI_AS", 1252
		return t
	}
	cases := []struct {
		database, schema, table string
		want                    mssql.Target
	}{
		{testdb.Database(), f.Schema, "there", here(mssql.Target{SchemaExists: true, TableExists: true})},
		{testdb.Database(), f.Schema, "absent", here(mssql.Target{SchemaExists: true})},
		{testdb.Database(), f.Schema + "_none", "there", here(mssql.Target{})},
		{japanese, "dbo", "there", mssql.Target{DatabaseExists: true, SchemaExists: true, Collation: "Japanese_CI_AS", CodePage: 932}},
		{"scoot_no_such_database", f.Schema, "there", mssql.Target{}},
	}
	for _, c := range cases {
		got, err := mssql.ReadTarget(ctx, f.Server(), c.database, c.schema, c.table)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s.%s.%s = %+v, want %+v", c.database, c.schema, c.table, got, c.want)
		}
	}
}

func TestBulkInsertWritesAStagedQueryIntoATable(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int, name nvarchar(20))")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'één'), (2, N'二'), (3, NULL)")
	f.Exec("CREATE TABLE " + f.Table("dst") + " (id int NULL, name nvarchar(20) NULL)")

	stage := "stage_" + f.Schema
	n, err := f.Server().StageByScan(ctx, stage, "SELECT [id], [name] FROM "+f.Table("src"))
	if err != nil || n != 3 {
		t.Fatalf("Stage: %d rows, %v; want 3", n, err)
	}
	if err := f.Server().InvalidateCache(ctx); err != nil {
		t.Fatal(err)
	}
	n, err = f.Server().BulkInsert(ctx, testdb.Database(), f.Schema, "dst", []string{"id", "name"},
		`SELECT "id", "name" FROM "`+stage+`" WHERE rowid < 2`, 2)
	if err != nil || n != 2 {
		t.Fatalf("BulkInsert: %d rows, %v; want 2", n, err)
	}
	rows := f.Query("SELECT id, name FROM " + f.Table("dst") + " ORDER BY id")
	if len(rows) != 2 || mssql.String(rows[0][1]) != "één" || mssql.String(rows[1][1]) != "二" {
		t.Errorf("rows = %v", rows)
	}
}
