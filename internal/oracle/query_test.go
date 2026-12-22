package oracle_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/testdb"
)

// every is a table with a column of each Oracle type XE 21c has that a
// query can select.
const every = `ID NUMBER(4) NOT NULL, VC VARCHAR2(20 BYTE), NVC NVARCHAR2(10), CH CHAR(10), NCH NCHAR(5), CL CLOB, NCL NCLOB, JS JSON,
	I18 NUMBER(18), I19 NUMBER(19), INTG INTEGER, N9_2 NUMBER(9,2), NNEG NUMBER(10,-2), NSTAR NUMBER(*,3), N NUMBER, N3_5 NUMBER(3,5),
	F FLOAT, F10 FLOAT(10), BF BINARY_FLOAT, BD BINARY_DOUBLE, D DATE, T0 TIMESTAMP(0), T6 TIMESTAMP, T9 TIMESTAMP(9),
	TL TIMESTAMP WITH LOCAL TIME ZONE, TL9 TIMESTAMP(9) WITH LOCAL TIME ZONE, TZ TIMESTAMP WITH TIME ZONE,
	IYM INTERVAL YEAR TO MONTH, IDS INTERVAL DAY TO SECOND, BL BLOB, R RAW(16), RID ROWID, "Mixed Case" VARCHAR2(3)`

// A query's columns are its result's names, in order, each with the DuckDB
// type it arrives as and nothing else. This settles two of the spec's "not
// run": a TIMESTAMP WITH LOCAL TIME ZONE selected as it is arrives as
// TIMESTAMP WITH TIME ZONE, and an INTERVAL, of either kind, as INTERVAL.
func TestQueryColumnsGivesEachResultColumnsDuckDBType(t *testing.T) {
	t.Parallel()
	o := testdb.NewOracle(t)
	table := o.CreateTable("EVERY", every)

	got, err := connected(t).QueryColumns(context.Background(),
		"SELECT t.*, COUNT(*) OVER () AS ROWS_IN_ALL, ID * 2 AS DOUBLED, UPPER(VC) || 'x' AS SHOUTED, SYSTIMESTAMP AS NOW_TZ FROM "+table+" t")
	if err != nil {
		t.Fatal(err)
	}
	want := [][2]string{
		{"ID", "BIGINT"}, {"VC", "VARCHAR"}, {"NVC", "VARCHAR"}, {"CH", "VARCHAR"}, {"NCH", "VARCHAR"}, {"CL", "VARCHAR"}, {"NCL", "VARCHAR"}, {"JS", "JSON"},
		{"I18", "BIGINT"}, {"I19", "DECIMAL(19,0)"}, {"INTG", "DECIMAL(38,0)"}, {"N9_2", "DECIMAL(9,2)"}, {"NNEG", "BIGINT"}, {"NSTAR", "DECIMAL(38,3)"},
		{"N", "DECIMAL(38,10)"}, {"N3_5", "DECIMAL(5,5)"},
		{"F", "VARCHAR"}, {"F10", "VARCHAR"}, {"BF", "FLOAT"}, {"BD", "DOUBLE"}, {"D", "TIMESTAMP"}, {"T0", "TIMESTAMP"}, {"T6", "TIMESTAMP"}, {"T9", "TIMESTAMP_NS"},
		{"TL", "TIMESTAMP WITH TIME ZONE"}, {"TL9", "TIMESTAMP WITH TIME ZONE"}, {"TZ", "VARCHAR"},
		{"IYM", "INTERVAL"}, {"IDS", "INTERVAL"}, {"BL", "BLOB"}, {"R", "BLOB"}, {"RID", "VARCHAR"}, {"Mixed Case", "VARCHAR"},
		{"ROWS_IN_ALL", "DECIMAL(38,10)"}, {"DOUBLED", "DECIMAL(38,10)"}, {"SHOUTED", "VARCHAR"}, {"NOW_TZ", "VARCHAR"},
	}
	var cols []source.Column
	for _, w := range want {
		cols = append(cols, source.Column{Name: w[0], Type: w[1], Nullable: true})
	}
	if len(got) != len(cols) {
		t.Fatalf("%d columns, want %d: %+v", len(got), len(cols), got)
	}
	for i := range cols {
		if !reflect.DeepEqual(got[i], cols[i]) {
			t.Errorf("column %d:\n got %+v\nwant %+v", i, got[i], cols[i])
		}
	}
}

// Describing a query reads none of its rows: one that fails on its first
// row is described all the same. A WITH query, a trailing ORDER BY and a
// trailing comment are all described.
func TestQueryColumnsReadsNoRow(t *testing.T) {
	t.Parallel()
	o := testdb.NewOracle(t)
	ctx := context.Background()
	table := o.CreateTable("ROWS", "ID NUMBER(4)")
	o.Exec("INSERT INTO " + table + " VALUES (7)")

	d := connected(t)
	got, err := d.QueryColumns(ctx, "SELECT ID, 1 / (ID - ID) AS RATIO FROM "+table)
	if err != nil {
		t.Fatal(err)
	}
	want := []source.Column{{Name: "ID", Type: "BIGINT", Nullable: true}, {Name: "RATIO", Type: "DECIMAL(38,10)", Nullable: true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("columns:\n got %+v\nwant %+v", got, want)
	}

	got, err = d.QueryColumns(ctx, "WITH r AS (SELECT ID FROM "+table+")\nSELECT ID AS \"n\" FROM r ORDER BY ID -- newest last")
	if want := []source.Column{{Name: "n", Type: "BIGINT", Nullable: true}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("a WITH query ending in a comment: %+v, %v", got, err)
	}
}

// What Oracle or the extension says of a query that cannot be described is
// the error, without DuckDB's echo of the statement around it.
func TestQueryColumnsOfAQueryThatCannotBeDescribedSaysWhy(t *testing.T) {
	t.Parallel()
	o := testdb.NewOracle(t)
	ctx := context.Background()
	table := o.CreateTable("X", "ID NUMBER(4), X XMLTYPE")
	d := connected(t)
	for query, says := range map[string]string{
		"SELECT ID FROM " + o.Table("NO_SUCH_TABLE"):      "ORA-00942",
		"SELECT NO_SUCH_COLUMN FROM " + table:             "ORA-00904",
		"SELECT X FROM " + table:                          `Oracle column "X" cannot be read`,
		"SELECT ID, ID FROM " + table:                     "ORA-00918",
		"UPDATE " + table + " SET ID = 1":                 "SELECT or WITH",
		"-- all of it\n/* really */ DELETE FROM " + table: "SELECT or WITH",
		"SELECT ID FROM " + table + ";\n":                 "semicolon",
	} {
		_, err := d.QueryColumns(ctx, query)
		if err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s\n gave %v, want an error saying %q", query, err, says)
			continue
		}
		if strings.Contains(err.Error(), "LINE 1") || strings.Contains(err.Error(), "oracle_query(") || strings.Contains(err.Error(), "1 = 0") {
			t.Errorf("%s\n the error echoes scoot's own statement: %v", query, err)
		}
	}
}
