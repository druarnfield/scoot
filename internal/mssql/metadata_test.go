package mssql_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/source"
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
	got, err := f.Server().TableColumns(ctx, object)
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
	_, err = f.Server().TableColumns(ctx, missing)
	var none *mssql.ErrNoSuchObject
	if !errors.As(err, &none) {
		t.Errorf("a missing table gave %v, want ErrNoSuchObject", err)
	}
}

func TestReadTargetSaysWhatExists(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	f.Exec("CREATE TABLE " + f.Table("there") + " (id int NOT NULL, [Full Name] nvarchar(40) NULL)")
	f.Exec("INSERT INTO " + f.Table("there") + " VALUES (1, N'a'), (2, N'b'), (3, NULL)")
	// The table as it stands, and its row count, from metadata.
	columns := []source.Column{
		{Name: "id", Type: "int", Precision: 10},
		{Name: "Full Name", Type: "nvarchar", Length: 40, Nullable: true, Collation: mssql.String(f.Query("SELECT CAST(DATABASEPROPERTYEX(DB_NAME(), 'Collation') AS nvarchar(128))")[0][0])},
	}

	cases := []struct {
		database, schema, table string
		want                    mssql.Target
	}{
		{testdb.Database(), f.Schema, "there", mssql.Target{DatabaseExists: true, SchemaExists: true, TableExists: true, Columns: columns, Rows: 3}},
		{testdb.Database(), f.Schema, "absent", mssql.Target{DatabaseExists: true, SchemaExists: true}},
		{testdb.Database(), f.Schema + "_none", "there", mssql.Target{DatabaseExists: true}},
		{"scoot_no_such_database", f.Schema, "there", mssql.Target{}},
	}
	for _, c := range cases {
		got, err := mssql.ReadTarget(ctx, f.Server(), c.database, c.schema, c.table)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, c.want) {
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
	n, err := f.Server().Stage(ctx, stage, "SELECT [id], [name] FROM "+f.Table("src"))
	if err != nil || n != 3 {
		t.Fatalf("Stage: %d rows, %v; want 3", n, err)
	}
	if err := f.Server().InvalidateCache(ctx); err != nil {
		t.Fatal(err)
	}
	n, err = f.Server().BulkInsert(ctx, testdb.Database(), f.Schema, "dst", []string{"id", "name"},
		`SELECT "id", "name" FROM "`+stage+`" WHERE rowid < 2`)
	if err != nil || n != 2 {
		t.Fatalf("BulkInsert: %d rows, %v; want 2", n, err)
	}
	rows := f.Query("SELECT id, name FROM " + f.Table("dst") + " ORDER BY id")
	if len(rows) != 2 || mssql.String(rows[0][1]) != "één" || mssql.String(rows[1][1]) != "二" {
		t.Errorf("rows = %v", rows)
	}
}
