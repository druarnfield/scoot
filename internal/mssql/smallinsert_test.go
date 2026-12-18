package mssql_test

import (
	"context"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A handful of rows must land exactly as a million do. The extension writes
// a small insert as INSERT ... VALUES statements unless told otherwise, and
// T-SQL literals cannot carry every value: these are the values a literal
// loses or changes.
func TestAnInsertOfAFewRowsWritesEveryValueExactly(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	f.Exec("CREATE TABLE " + f.Table("exact") + " (id int NULL, d float NULL, r real NULL, s nvarchar(20) NULL)")
	if err := f.Server().InvalidateCache(ctx); err != nil {
		t.Fatal(err)
	}
	n, err := f.Server().BulkInsert(ctx, testdb.Database(), f.Schema, "exact", []string{"id", "d", "r", "s"}, `SELECT * FROM (VALUES
		(1, 4.9406564584124654e-324::DOUBLE, 1e-45::FLOAT, 'a\' || chr(10) || 'b'),
		(2, 0.1::DOUBLE, 0.1::FLOAT, 'a\' || chr(13) || chr(10) || 'b'),
		(3, '-0.0'::DOUBLE, '-0.0'::FLOAT, 'a' || chr(0) || 'b'),
		(4, 1.7976931348623157e308::DOUBLE, 3.4028235e38::FLOAT, 'it''s'),
		(5, 2.2250738585072014e-308::DOUBLE, 1.17549435e-38::FLOAT, '\'),
		(6, 2.2250738585072009e-308::DOUBLE, 1.17549421e-38::FLOAT, NULL)) AS v(id, d, r, s)`, 6)
	if err != nil || n != 6 {
		t.Fatalf("BulkInsert: %d rows, %v; want 6", n, err)
	}
	// Each value's own bytes, so nothing between the server and the test
	// can round them.
	want := [][3]string{
		{"0000000000000001", "00000001", "61005C000A006200"},
		{"3FB999999999999A", "3DCCCCCD", "61005C000D000A006200"},
		{"8000000000000000", "80000000", "610000006200"},
		{"7FEFFFFFFFFFFFFF", "7F7FFFFF", "6900740027007300"},
		{"0010000000000000", "00800000", "5C00"},
		{"000FFFFFFFFFFFFF", "007FFFFF", "NULL"},
	}
	rows := f.Query(`SELECT CONVERT(varchar(16), CAST(d AS binary(8)), 2) AS d, CONVERT(varchar(8), CAST(r AS binary(4)), 2) AS r,
		COALESCE(CONVERT(varchar(80), CAST(s AS varbinary(40)), 2), 'NULL') AS s FROM ` + f.Table("exact") + " ORDER BY id")
	if len(rows) != len(want) {
		t.Fatalf("%d rows, want %d", len(rows), len(want))
	}
	for i, row := range rows {
		got := [3]string{mssql.String(row[0]), mssql.String(row[1]), mssql.String(row[2])}
		if got != want[i] {
			t.Errorf("row %d landed as float %s, real %s, string %s; want %s, %s, %s", i+1, got[0], got[1], got[2], want[i][0], want[i][1], want[i][2])
		}
	}
}

// The extension's threshold for the bulk path cannot be lower than one row,
// so a single row needs its own care to land exactly.
func TestAnInsertOfOneRowWritesEveryValueExactly(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	f.Exec("CREATE TABLE " + f.Table("one") + " (d float NULL, r real NULL, s nvarchar(20) NULL)")
	if err := f.Server().InvalidateCache(ctx); err != nil {
		t.Fatal(err)
	}
	n, err := f.Server().BulkInsert(ctx, testdb.Database(), f.Schema, "one", []string{"d", "r", "s"},
		`SELECT 4.9406564584124654e-324::DOUBLE AS d, '-0.0'::FLOAT AS r, 'a\' || chr(10) || 'b' AS s`, 1)
	if err != nil || n != 1 {
		t.Fatalf("BulkInsert: %d rows, %v; want 1", n, err)
	}
	rows := f.Query(`SELECT CONVERT(varchar(16), CAST(d AS binary(8)), 2) AS d, CONVERT(varchar(8), CAST(r AS binary(4)), 2) AS r,
		CONVERT(varchar(80), CAST(s AS varbinary(40)), 2) AS s FROM ` + f.Table("one"))
	if len(rows) != 1 {
		t.Fatalf("%d rows landed, want 1", len(rows))
	}
	got := [3]string{mssql.String(rows[0][0]), mssql.String(rows[0][1]), mssql.String(rows[0][2])}
	if want := [3]string{"0000000000000001", "80000000", "61005C000A006200"}; got != want {
		t.Errorf("the row landed as %v, want %v", got, want)
	}
}
