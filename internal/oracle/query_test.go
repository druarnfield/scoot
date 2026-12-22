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
// type it is staged as and nothing else: the type the extension gave, from
// what go-ora reports. A TIMESTAMP(9) is a TIMESTAMP, since go-ora does not
// report the digits. An interval, of either kind, has no DuckDB type: it
// keeps its Oracle name, under which the definition refuses it.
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
		{"F", "VARCHAR"}, {"F10", "VARCHAR"}, {"BF", "FLOAT"}, {"BD", "DOUBLE"}, {"D", "TIMESTAMP"}, {"T0", "TIMESTAMP"}, {"T6", "TIMESTAMP"}, {"T9", "TIMESTAMP"},
		{"TL", "TIMESTAMP WITH TIME ZONE"}, {"TL9", "TIMESTAMP WITH TIME ZONE"}, {"TZ", "VARCHAR"},
		{"IYM", "INTERVAL YEAR TO MONTH"}, {"IDS", "INTERVAL DAY TO SECOND"}, {"BL", "BLOB"}, {"R", "BLOB"}, {"RID", "VARCHAR"}, {"Mixed Case", "VARCHAR"},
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

// What Oracle says of a query that cannot be described is the error,
// without the statement scoot wrapped it in.
func TestQueryColumnsOfAQueryThatCannotBeDescribedSaysWhy(t *testing.T) {
	t.Parallel()
	o := testdb.NewOracle(t)
	ctx := context.Background()
	table := o.CreateTable("X", "ID NUMBER(4), X XMLTYPE")
	d := connected(t)
	for query, says := range map[string]string{
		"SELECT ID FROM " + o.Table("NO_SUCH_TABLE"):      "ORA-00942",
		"SELECT NO_SUCH_COLUMN FROM " + table:             "ORA-00904",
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

// A row id lands in the 18 characters of the extended form, as the
// extension landed it, and a NULL one as NULL. Oracle prints a row id that
// names no data object in the restricted form; it is the same block, row
// and file, so it lands as the extended form of them: here each row's own
// row id, with its object taken out, lands as the row id does but for the
// object's six digits.
func TestARowIDOfAQueryLandsInTheExtendedForm(t *testing.T) {
	t.Parallel()
	o := testdb.NewOracle(t)
	ctx := context.Background()
	table := o.CreateTable("RIDS", "ID NUMBER(4), RID ROWID, U UROWID, BARE ROWID")
	o.Exec("INSERT INTO " + table + " SELECT LEVEL, NULL, NULL, NULL FROM DUAL CONNECT BY LEVEL <= 300")
	o.Exec("UPDATE " + table + " SET RID = ROWID, U = ROWID, BARE = DBMS_ROWID.ROWID_TO_RESTRICTED(ROWID, 0) WHERE ID < 300")
	o.Exec("INSERT INTO " + table + " VALUES (301, 'AAAAAAAAAAAAAAAAAB', 'AAAAAAAAAAAAAAAAAB', 'AAAAAAAAAAAAAAAAAB')")
	d := connected(t)
	query := "SELECT ID, RID, U, BARE, ROWIDTOCHAR(RID) AS PRINTED FROM " + table
	columns, err := d.QueryColumns(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.StageQuery(ctx, "rids", query, columns); err != nil {
		t.Fatal(err)
	}
	l := &landed{t: t, db: duckOf(d)}
	same(t, "the row ids that are not as Oracle prints them, or whose bare form is not theirs without the object",
		l.text(`SELECT ID FROM rids WHERE ID < 300 AND (RID IS DISTINCT FROM PRINTED OR U IS DISTINCT FROM PRINTED OR BARE IS DISTINCT FROM 'AAAAAA' || substr(PRINTED, 7) OR length(RID) <> 18) ORDER BY ID`), nil)
	same(t, "a NULL row id, and one written by hand", l.text(`SELECT ID, RID, U, BARE FROM rids WHERE ID >= 300 ORDER BY ID`),
		[]string{"300 | NULL | NULL | NULL", "301 | AAAAAAAAAAAAAAAAAB | AAAAAAAAAAAAAAAAAB | AAAAAAAAAAAAAAAAAB"})
}
