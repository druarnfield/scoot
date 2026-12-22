package oracle_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A cancel while rows are arriving returns promptly, with an error that is
// the cancel, however many rows the statement still has to send.
func TestACancelDuringAFetchReturnsPromptly(t *testing.T) {
	t.Parallel()
	d := connected(t)
	// Rows from the first moment, and far more of them than arrive in the
	// half second before the cancel.
	const endless = `SELECT LEVEL AS N, RPAD('x', 200, 'x') AS PAD FROM DUAL CONNECT BY LEVEL <= 200000000`
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	columns, err := d.QueryColumns(ctx, endless)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(500*time.Millisecond, cancel)
	started := time.Now()
	_, err = d.StageQuery(ctx, "endless", endless, columns)
	if took := time.Since(started); took > 3*time.Second {
		t.Errorf("returned %s after starting, want within 3s", took)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want one that is context.Canceled", err)
	}
	var e *oracle.Error
	if !errors.As(err, &e) {
		t.Errorf("error is %T, want *oracle.Error", err)
	}
}

// No error text holds a password, a statement or a cell value: what Oracle
// refuses, what scoot refuses and what the driver cannot do all say the
// server's code and message, the server and the column, and no more. The
// server's message is passed on as it is (spec #209), and from 23ai Oracle
// itself quotes a name or a value in two of its messages: those two are
// held to this on the releases before it.
func TestNoOracleErrorTextHoldsAPasswordAStatementOrACellValue(t *testing.T) {
	t.Parallel()
	o := testdb.NewOracle(t)
	ctx := context.Background()
	const secret = "Zq7-hidden-Pw9"
	holdsNone := func(t *testing.T, err error, hidden ...string) {
		t.Helper()
		if err == nil {
			t.Fatal("no error")
		}
		cfg, _ := testdb.Oracle()
		for _, text := range append(hidden, cfg.Password, "SELECT", "select ") {
			if text != "" && strings.Contains(err.Error(), text) {
				t.Errorf("the error holds %q: %v", text, err)
			}
		}
	}

	t.Run("a refused login", func(t *testing.T) {
		_, err := connect(t, func(c *oracle.Config) { c.Password = secret })
		holdsNone(t, err, secret)
		if !oracle.LoginRefused(err) {
			t.Errorf("not a refused login: %v", err)
		}
	})
	t.Run("a server that is not there", func(t *testing.T) {
		_, err := connect(t, func(c *oracle.Config) { c.Password, c.Port = secret, 1 })
		holdsNone(t, err, secret)
	})

	table := o.CreateTable("HIDDEN", "ID NUMBER(4), WIDE NUMBER, WORD VARCHAR2(40)")
	o.Exec("INSERT INTO " + table + " VALUES (1, 98765432109876543210987654321098765, 'cell-value-9431')")
	d := connected(t)

	t.Run("a statement Oracle refuses", func(t *testing.T) {
		query := "SELECT ID, 'literal-5512' AS L FROM " + table + "_NOT_THERE WHERE WORD = 'literal-5512'"
		_, err := d.QueryColumns(ctx, query)
		holdsNone(t, err, "literal-5512", "1 = 0")
		if o.Version() < 23 {
			// From 23ai Oracle's own ORA-00942 names the table it did not find;
			// scoot passes the server's message on as it is.
			holdsNone(t, err, "_NOT_THERE")
		}
		if err != nil && !strings.Contains(err.Error(), "ORA-00942") {
			t.Errorf("the error does not carry Oracle's code: %v", err)
		}
	})
	t.Run("a value Oracle cannot convert", func(t *testing.T) {
		query := "SELECT ID, TO_NUMBER(WORD) AS N FROM " + table
		columns, err := d.QueryColumns(ctx, query)
		if err != nil {
			t.Fatal(err)
		}
		_, err = d.StageQuery(ctx, "converted", query, columns)
		if o.Version() < 23 {
			// From 23ai Oracle's own ORA-01722 quotes the value; scoot passes the
			// server's message on as it is.
			holdsNone(t, err, "cell-value-9431")
		}
		holdsNone(t, err, "TO_NUMBER", "HIDDEN")
	})
	t.Run("a NUMBER that does not fit", func(t *testing.T) {
		columns := []source.Column{{Name: "ID", Type: "NUMBER", Precision: 4}, {Name: "WIDE", Type: "NUMBER"}}
		object, err := source.ParseOracleObject(table)
		if err != nil {
			t.Fatal(err)
		}
		_, err = d.Stage(ctx, "wide", object, columns)
		holdsNone(t, err, "98765432109876543210987654321098765", "9876543210", "HIDDEN")
		if err != nil && !strings.Contains(err.Error(), "WIDE") {
			t.Errorf("the error does not name the column: %v", err)
		}
	})
}

// The wrap of a query is run: with a LOB, a row id or JSON in its result, a
// query is read through an outer SELECT of scoot's. An empty LOB lands as
// empty and a NULL one as NULL, a NULL row id as NULL, and the hidden
// columns that tell them apart are not in the result.
func TestAWrappedQueryLandsAnEmptyLOBAsEmptyAndANullRowIDAsNull(t *testing.T) {
	t.Parallel()
	o := testdb.NewOracle(t)
	ctx := context.Background()
	table := o.CreateTable("WRAPPED", "ID NUMBER(4), CL CLOB, NCL NCLOB, BL BLOB, RID ROWID")
	o.Exec("INSERT INTO " + table + " VALUES (1, EMPTY_CLOB(), EMPTY_CLOB(), EMPTY_BLOB(), NULL)")
	o.Exec("INSERT INTO " + table + " VALUES (2, NULL, NULL, NULL, NULL)")
	o.Exec("INSERT INTO " + table + " VALUES (3, 'text', N'ñ', HEXTORAW('00FF'), 'AAAAAAAAAAAAAAAAAB')")
	d := connected(t)
	// A comment on the last line, as an author may write one.
	query := "SELECT ID, CL, NCL, BL, RID FROM " + table + " -- every row"
	columns, err := d.QueryColumns(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := d.StageQuery(ctx, "wrapped", query, columns)
	if err != nil {
		t.Fatal(err)
	}
	if rows != 3 {
		t.Errorf("staged %d rows, want 3", rows)
	}
	l := &landed{t: t, db: duckOf(d)}
	same(t, "the staged rows", l.text(`SELECT ID, CL IS NULL, length(CL), NCL IS NULL, NCL, BL IS NULL, octet_length(BL), RID FROM wrapped ORDER BY ID`), []string{
		"1 | false | 0 | false |  | false | 0 | NULL",
		"2 | true | NULL | true | NULL | true | NULL | NULL",
		"3 | false | 4 | false | ñ | false | 2 | AAAAAAAAAAAAAAAAAB",
	})
	same(t, "the staged columns", l.text(`SELECT column_name FROM (DESCRIBE wrapped)`), []string{"ID", "CL", "NCL", "BL", "RID"})
}

// A TIMESTAMP WITH LOCAL TIME ZONE that a query selects as it is, in a
// database whose DBTIMEZONE names a region: the server sends such a value
// on the database's own clock, which a region's rules move about. It is
// held against Oracle's own answer, SYS_EXTRACT_UTC of the same value,
// across both sides of a clock change and back to year 1.
//
// The test databases keep DBTIMEZONE at an offset, where this passes
// whatever the decoder does, so it says so and skips there. It was run by
// hand against an XE 21 whose pluggable database was set to a region.
func TestALocalTimeZoneTimestampSelectedAsItIsUnderARegionNamedDBTimeZone(t *testing.T) {
	t.Parallel()
	o := testdb.NewOracle(t)
	ctx := context.Background()
	d := connected(t)
	zone, err := d.Query(ctx, "SELECT DBTIMEZONE AS Z FROM DUAL")
	if err != nil {
		t.Fatal(err)
	}
	if name, _ := zone[0][0].(string); !strings.Contains(name, "/") {
		t.Skipf("DBTIMEZONE is %v, not a region", zone[0][0])
	}
	table := o.CreateTable("LOCAL", "ID NUMBER(4), TL TIMESTAMP WITH LOCAL TIME ZONE")
	for i, at := range []string{
		"2024-01-15 12:00:00.000001 +00:00", "2024-07-15 12:00:00.5 +00:00",
		"2024-03-31 00:59:59 +00:00", "2024-03-31 01:00:00 +00:00", "2024-03-31 01:30:00 +00:00",
		"2024-10-27 00:30:00 +00:00", "2024-10-27 01:30:00 +00:00", "2024-03-10 09:59:59 +00:00", "2024-11-03 08:30:00 +00:00",
		"1970-01-01 00:00:00 +00:00", "1900-01-01 00:00:00 +00:00", "1883-11-18 12:00:00 +00:00", "1582-10-15 00:00:00 +00:00",
		"1582-10-04 23:59:59 +00:00", "1000-01-01 00:00:00 +00:00", "0001-01-03 00:00:00 +00:00", "9999-12-30 00:00:00 +00:00",
		"2024-06-01 12:00:00 +05:30", "2024-12-01 12:00:00 -08:00",
	} {
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, TIMESTAMP '%s')", table, i+1, at))
	}
	o.Exec("INSERT INTO " + table + " VALUES (99, NULL)")
	query := "SELECT ID, TL, TO_CHAR(SYS_EXTRACT_UTC(TL), 'YYYY-MM-DD HH24:MI:SS.FF6') AS ORACLES FROM " + table
	columns, err := d.QueryColumns(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.StageQuery(ctx, "local", query, columns); err != nil {
		t.Fatal(err)
	}
	l := &landed{t: t, db: duckOf(d)}
	same(t, "the staged rows", l.text(`SELECT count(*), count(TL) FROM local`), []string{"20 | 19"})
	same(t, "the values that are not Oracle's own answer at UTC",
		l.text(`SELECT ID, strftime(timezone('UTC', TL), '%Y-%m-%d %H:%M:%S.%f'), ORACLES FROM local
			WHERE strftime(timezone('UTC', TL), '%Y-%m-%d %H:%M:%S.%f') IS DISTINCT FROM ORACLES ORDER BY ID`), nil)
}

// Invalid bytes in a UTF-8 database: a VARCHAR2 or a CLOB can hold bytes
// that are no character, put there by a client that lied about its
// character set. The read fails, naming the column and not the bytes, and
// stages nothing: scoot does not replace or drop them.
func TestBytesThatAreNoUTF8TextFailTheReadNamingTheColumn(t *testing.T) {
	t.Parallel()
	o := testdb.NewOracle(t)
	ctx := context.Background()
	d := connected(t)
	charset, err := d.Query(ctx, "SELECT VALUE AS V FROM NLS_DATABASE_PARAMETERS WHERE PARAMETER = 'NLS_CHARACTERSET'")
	if err != nil {
		t.Fatal(err)
	}
	if charset[0][0] != "AL32UTF8" {
		t.Skipf("the database's character set is %v: every byte is a character there", charset[0][0])
	}
	table := o.CreateTable("BROKEN", "ID NUMBER(4), V VARCHAR2(10), C CLOB")
	o.Exec("INSERT INTO " + table + " VALUES (1, 'fine', 'fine')")
	o.Exec("INSERT INTO " + table + " VALUES (2, UTL_RAW.CAST_TO_VARCHAR2(HEXTORAW('41C32842')), 'fine')")
	for column, query := range map[string]string{
		"V": "SELECT ID, V FROM " + table + " ORDER BY ID",
		"W": "SELECT ID, UTL_RAW.CAST_TO_VARCHAR2(HEXTORAW('41FF42')) AS W FROM " + table,
	} {
		columns, err := d.QueryColumns(ctx, query)
		if err != nil {
			t.Fatal(err)
		}
		_, err = d.StageQuery(ctx, "broken_"+column, query, columns)
		if err == nil {
			t.Errorf("column %s: the read succeeded", column)
			continue
		}
		for _, want := range []string{"column " + column, "not valid UTF-8"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("column %s: the error does not say %q: %v", column, want, err)
			}
		}
		if strings.Contains(err.Error(), "A\xc3") || strings.Contains(err.Error(), "41C3") || strings.Contains(err.Error(), "SELECT") {
			t.Errorf("column %s: the error holds the bytes or the statement: %v", column, err)
		}
	}
}
