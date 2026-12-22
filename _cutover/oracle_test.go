package cutover

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

const (
	asPrinted    = "TO_CHAR(%s, 'SYYYY-MM-DD HH24:MI:SS.FF9')"
	asPrintedUTC = "TO_CHAR(SYS_EXTRACT_UTC(%s), 'SYYYY-MM-DD HH24:MI:SS.FF9')"
)

// oracleTypes is every type scoot carries from an Oracle table, at its ends.
// cast is what the docs tell the author of a query to write.
var oracleTypes = []cell{
	{name: "VC_B", typ: "VARCHAR2(20 BYTE)", values: []string{"'a'", "'é€'", "RPAD('x', 20, 'x')", "' sp '", "'t' || CHR(9) || 'n' || CHR(10)"}},
	{name: "VC_C", typ: "VARCHAR2(5 CHAR)", values: []string{"'ééééé'", "'€€€€€'"}},
	{name: "VC_4K", typ: "VARCHAR2(4000 BYTE)", values: []string{"RPAD('x', 4000, 'x')", "RPAD('é', 2000, 'é')"}},
	{name: "NVC", typ: "NVARCHAR2(10)", values: []string{"N'é€'", "UNISTR('\\03A9\\20AC')", "UNISTR('a\\D83D\\DE00')"}},
	{name: "CH", typ: "CHAR(10 BYTE)", values: []string{"'a'", "'é'", "RPAD('x', 10, 'x')"}},
	{name: "CH_C", typ: "CHAR(5 CHAR)", values: []string{"'€'", "'abcde'"}},
	{name: "NCH", typ: "NCHAR(5)", values: []string{"N'ab'", "UNISTR('\\03A9\\20AC')"}},
	{name: "XML", typ: "XMLTYPE", values: []string{`XMLTYPE('<a x="1">é &amp; €</a>')`, "XMLTYPE('<r><b/>  <c>1</c></r>')"}, cast: "XMLSERIALIZE(CONTENT %s AS CLOB NO INDENT)"},
	{name: "JS", typ: "JSON", values: []string{`JSON('{"a":1,"b":[1,2.50,"é"]}')`, "JSON('[]')", `JSON('{"big":12345678901234567890.123}')`}},
	{name: "I10", typ: "NUMBER(10)", values: []string{"9999999999", "-9999999999", "0", "1"}},
	{name: "I18", typ: "NUMBER(18)", values: []string{"999999999999999999", "-999999999999999999"}},
	{name: "I19", typ: "NUMBER(19)", values: []string{"9999999999999999999", "-9999999999999999999"}},
	{name: "I38", typ: "NUMBER(38)", values: []string{"99999999999999999999999999999999999999", "-99999999999999999999999999999999999999"}},
	{name: "INTG", typ: "INTEGER", values: []string{"99999999999999999999999999999999999999", "-1", "0"}},
	{name: "N9_2", typ: "NUMBER(9,2)", values: []string{"9999999.99", "-9999999.99", "0.01", "-0.01"}},
	{name: "N38_38", typ: "NUMBER(38,38)", values: []string{"0.99999999999999999999999999999999999999", "-0.00000000000000000000000000000000000001"}},
	{name: "N3_5", typ: "NUMBER(3,5)", values: []string{"0.00999", "-0.00001"}},
	{name: "NNEG", typ: "NUMBER(10,-2)", values: []string{"999999999900", "-123456789012"}},
	{name: "NNEG_W", typ: "NUMBER(20,-2)", values: []string{"9999999999999999999900", "-149"}},
	{name: "NSTAR", typ: "NUMBER(*,3)", values: []string{"12345678901234567890123456789012345.678", "-0.001"}},
	{name: "N", typ: "NUMBER", values: []string{"1.5", "0.00000000005", "-0.00000000005", "1234567890123456789012345678.12345678915", "1/3", "-42"}},
	{name: "F", typ: "FLOAT", values: []string{"1.5", "1/3", "-1E125", "1E-130", "0.1", "3.14159265358979323846264338327950288", "12345678901234567890123456789"}},
	{name: "F10", typ: "FLOAT(10)", values: []string{"1.5", "1/3", "-1E125", "1E-130", "0.1"}},
	{name: "BF", typ: "BINARY_FLOAT", values: []string{"1.1f", "3.40282347E+38f", "1.40129846E-45f", "-0f", "-1.17549435E-38f"}},
	{name: "BD", typ: "BINARY_DOUBLE", values: []string{"1.1d", "1.7976931348623157E+308d", "2.2250738585072014E-308d", "4.9E-324d", "-0d", "0.1d"}},
	{name: "D", typ: "DATE", values: []string{"TO_DATE('2020-02-29 12:34:56', 'YYYY-MM-DD HH24:MI:SS')", "TO_DATE('9999-12-31 23:59:59', 'YYYY-MM-DD HH24:MI:SS')"}},
	{name: "T0", typ: "TIMESTAMP(0)", values: []string{"TIMESTAMP '9999-12-31 23:59:59'", "TIMESTAMP '2020-01-01 00:00:00'"}},
	{name: "T3", typ: "TIMESTAMP(3)", values: []string{"TIMESTAMP '2020-01-01 12:00:00.999'", "TIMESTAMP '1600-02-29 00:00:00.001'"}},
	{name: "T6", typ: "TIMESTAMP(6)", values: []string{"TIMESTAMP '9999-12-31 23:59:59.999999'", "TIMESTAMP '2020-06-15 01:02:03.123456'"}},
	{name: "T7", typ: "TIMESTAMP(7)", values: []string{"TIMESTAMP '2020-06-15 01:02:03.1234567'", "TIMESTAMP '9999-12-31 23:59:59.9999999'"}, cast: asPrinted},
	{name: "T9", typ: "TIMESTAMP(9)", values: []string{"TIMESTAMP '2020-06-15 01:02:03.123456789'", "TIMESTAMP '9999-12-31 23:59:59.999999999'", "TIMESTAMP '0001-01-01 00:00:00'"}, cast: asPrinted},
	{name: "TL", typ: "TIMESTAMP(6) WITH LOCAL TIME ZONE", values: []string{"TIMESTAMP '2020-01-02 03:04:05.123456 +05:00'", "TIMESTAMP '9999-12-31 23:59:59.999999 +00:00'", "TIMESTAMP '1753-01-01 12:00:00 -08:00'"}},
	{name: "TL0", typ: "TIMESTAMP(0) WITH LOCAL TIME ZONE", values: []string{"TIMESTAMP '2020-01-02 03:04:05 -11:00'"}},
	{name: "TL9", typ: "TIMESTAMP(9) WITH LOCAL TIME ZONE", values: []string{"FROM_TZ(TIMESTAMP '2020-06-15 01:02:03.123456789', '+00:00')", "TIMESTAMP '2020-01-02 03:04:05.999999999 +05:00'"}, cast: asPrintedUTC},
	{name: "R", typ: "RAW(16)", values: []string{"HEXTORAW('00112233445566778899AABBCCDDEEFF')", "HEXTORAW('00')"}},
	{name: "RID", typ: "ROWID", values: []string{"'AAAAAAAAAAAAAAAAAB'"}},
}

var oracleLOBs = []cell{
	{name: "CL", typ: "CLOB", values: []string{"EMPTY_CLOB()", "TO_CLOB('short é')", "RPAD(TO_CLOB('é'), 4001, TO_CLOB('é'))",
		"RPAD(TO_CLOB('é'), 20000, TO_CLOB('ab€é')) || TO_CLOB('end')", "RPAD(TO_CLOB('x'), 400000, TO_CLOB('yz€'))"}},
	{name: "NCL", typ: "NCLOB", values: []string{"EMPTY_CLOB()", "TO_NCLOB(UNISTR('\\03A9\\20AC'))", "TO_NCLOB(RPAD(N'€', 1000, N'€é'))", "TO_NCLOB(UNISTR('a\\D83D\\DE00'))"}},
	{name: "BL", typ: "BLOB", values: []string{"EMPTY_BLOB()", "TO_BLOB(HEXTORAW('00FF'))", "TO_BLOB(HEXTORAW(RPAD('DEADBEEF', 4000, '0123456789ABCDEF')))"}},
}

// earlyDates are dates on both sides of 1582-10-15, as Oracle prints them.
var earlyDates = []string{
	"0001-01-01 00:00:00", "0001-01-01 13:14:15", "0100-03-01 00:00:00", "0400-02-29 00:00:00", "1000-01-01 00:00:00", "1500-03-01 00:00:00",
	"1582-10-04 23:59:59", "1582-10-15 00:00:00", "1582-10-16 00:00:00", "1600-02-29 00:00:00", "1752-12-31 00:00:00", "1753-01-01 00:00:00",
}

// oracleMatrix makes a table of the cells, with an all-NULL row last, and
// gives the query of every column as the docs tell its author to write it.
func oracleMatrix(o *testdb.OracleFixture, name string, cells []cell) (table, query string) {
	defs, selects, rows := []string{"ID NUMBER(4) NOT NULL"}, []string{"ID"}, 0
	for _, c := range cells {
		defs = append(defs, c.name+" "+c.typ)
		rows = max(rows, len(c.values))
		if c.cast == "" {
			selects = append(selects, c.name)
		} else {
			selects = append(selects, fmt.Sprintf(c.cast, c.name)+" AS "+c.name)
		}
	}
	table = o.CreateTable(name, strings.Join(defs, ", "))
	for row := 0; row <= rows; row++ {
		names, values := []string{"ID"}, []string{fmt.Sprint(row + 1)}
		for _, c := range cells {
			if row < len(c.values) {
				names, values = append(names, c.name), append(values, c.values[row])
			}
		}
		o.Exec("INSERT INTO " + table + " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(values, ", ") + ")")
	}
	return table, "SELECT " + strings.Join(selects, ", ") + " FROM " + table
}

// oracleDates makes a table that holds each date in a DATE, a TIMESTAMP(6),
// a TIMESTAMP(6) WITH LOCAL TIME ZONE and a TIMESTAMP(9).
func oracleDates(o *testdb.OracleFixture, name string, dates ...string) string {
	table := o.CreateTable(name, "ID NUMBER(4) NOT NULL, D DATE, TS TIMESTAMP(6), TL TIMESTAMP(6) WITH LOCAL TIME ZONE, T9 TIMESTAMP(9)")
	const form = "'SYYYY-MM-DD HH24:MI:SS'"
	for i, d := range dates {
		ts := fmt.Sprintf("TO_TIMESTAMP('%s', %s)", d, form)
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, TO_DATE('%s', %s), %s, FROM_TZ(%s, '+00:00'), %s)", table, i+1, d, form, ts, ts, ts))
	}
	return table
}

func oracleSource(t *testing.T) group {
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	reads := func(name, text string, fails engine.PipelineErrorCode) pipeline {
		return pipeline{name: name, source: "ora", query: text, fails: fails}
	}
	table := func(name, table string, fails engine.PipelineErrorCode) pipeline {
		return pipeline{name: name, source: "ora", table: table, fails: fails}
	}

	cells := oracleTypes
	if o.Version() >= 23 {
		cells = append(cells[:len(cells):len(cells)], cell{name: "B", typ: "BOOLEAN", values: []string{"TRUE", "FALSE"}})
	}
	types, typesQuery := oracleMatrix(o, "TYPES", cells)
	lobs, lobsQuery := oracleMatrix(o, "LOBS", oracleLOBs)
	pipelines := []pipeline{
		table("types_table", types, ""),
		reads("types_query", typesQuery, ""),
		// Every row 40 times over: a value the server need not send again.
		reads("types_copies", "SELECT q.* FROM ("+typesQuery+") q CROSS JOIN (SELECT LEVEL AS N FROM DUAL CONNECT BY LEVEL <= 40) c", ""),
		table("lobs_table", lobs, ""),
		{name: "lobs_query", source: "ora", query: lobsQuery, yaml: "columns:\n  CL: {type: nvarchar(max)}\n  NCL: {type: nvarchar(max)}\n"},
		reads("arithmetic_query", "SELECT COUNT(*) AS N, SUM(N9_2) AS S, AVG(I10) AS A, MAX(D) AS D, 1/3 AS THIRD, 'é' AS WORD, CAST(NULL AS VARCHAR2(3)) AS NOTHING FROM "+types, ""),
		reads("urowid_query", "SELECT ID, CAST(RID AS UROWID) AS U FROM "+types, ""),
		reads("no_rows_kept", "SELECT ID FROM "+types+" WHERE ID < 0", engine.FailEmptyExtract),
	}

	// A table holds one LONG or LONG RAW at most.
	long := o.CreateTable("LONGS", "ID NUMBER(4), L LONG")
	o.Exec("INSERT INTO " + long + " VALUES (1, 'long é')")
	o.Exec("INSERT INTO " + long + " VALUES (2, NULL)")
	longRaw := o.CreateTable("LONGRAWS", "ID NUMBER(4), L LONG RAW")
	o.Exec("INSERT INTO " + longRaw + " VALUES (1, HEXTORAW('00FF10'))")
	o.Exec("INSERT INTO " + longRaw + " VALUES (2, NULL)")
	pipelines = append(pipelines,
		table("long_table", long, ""), reads("long_query", "SELECT ID, L FROM "+long, ""),
		table("long_raw_table", longRaw, ""), reads("long_raw_query", "SELECT ID, L FROM "+longRaw, ""))

	// The high half of the database's own code page, a character a row,
	// where it has one. A byte the code page leaves out is left out here.
	charset := fmt.Sprint(o.Query("SELECT VALUE FROM NLS_DATABASE_PARAMETERS WHERE PARAMETER = 'NLS_CHARACTERSET'")[0][0])
	if charset != "AL32UTF8" {
		page := o.CreateTable("PAGE", "ID NUMBER(4), V VARCHAR2(3 BYTE), C CHAR(3 BYTE)")
		o.Exec("INSERT INTO " + page + " SELECT N, CHR(N), CHR(N) FROM (SELECT 127 + LEVEL AS N FROM DUAL CONNECT BY LEVEL <= 128) WHERE N NOT IN (129, 141, 143, 144, 157)")
		pipelines = append(pipelines, table("code_page_table", page, ""), reads("code_page_query", "SELECT ID, V, C FROM "+page, ""))
	}

	early := oracleDates(o, "EARLY", earlyDates...)
	pipelines = append(pipelines,
		table("early_dates_table", early, ""),
		reads("early_dates_query", "SELECT ID, D, TS, TL, "+fmt.Sprintf(asPrinted, "T9")+" AS T9 FROM "+early, ""),
		pipeline{name: "early_dates_declared", source: "ora", table: early, yaml: "columns:\n  D: {type: date}\n  TS: {type: datetime2(3)}\n"},
		pipeline{name: "early_dates_out_of_range", source: "ora", table: early, yaml: "columns:\n  D: {type: datetime}\n", fails: engine.FailCheckFailed})
	// Each column by itself, so that one that began to load is not hidden by
	// another that is still refused.
	for name, date := range map[string]string{"leap_day": "1500-02-29 00:00:00", "before_year_1": "-0044-03-15 12:34:56"} {
		dates := oracleDates(o, strings.ToUpper(name), date)
		for _, column := range []string{"D", "TS", "TL", "T9"} {
			view := o.Table(strings.ToUpper(name) + "_" + column)
			o.Admin("CREATE VIEW " + view + " AS SELECT ID, " + column + " FROM " + dates)
			o.Dropping("VIEW " + view)
			pipelines = append(pipelines, table(name+"_table_"+strings.ToLower(column), view, engine.FailCheckFailed))
			if column != "T9" {
				pipelines = append(pipelines, reads(name+"_query_"+strings.ToLower(column), "SELECT ID, "+column+" FROM "+dates, engine.FailCheckFailed))
			}
		}
	}

	stamps := o.CreateTable("STAMPS", "ID NUMBER(4), T9 TIMESTAMP(9), TL9 TIMESTAMP(9) WITH LOCAL TIME ZONE, TZ TIMESTAMP WITH TIME ZONE, EARLY TIMESTAMP WITH TIME ZONE, REGION TIMESTAMP WITH TIME ZONE")
	o.Exec("INSERT INTO " + stamps + " VALUES (1, TIMESTAMP '2024-02-29 13:45:10.123456789', TIMESTAMP '2024-03-05 12:34:56.123456789 +05:00'," +
		" TIMESTAMP '2020-01-02 03:04:05.123456 +05:00', TIMESTAMP '1582-10-15 00:30:00 +01:00', TIMESTAMP '2020-07-01 00:00:00 Europe/London')")
	o.Exec("INSERT INTO " + stamps + " (ID, T9, TZ, EARLY) VALUES (2, TIMESTAMP '1900-03-05 23:59:59.999999999', TIMESTAMP '2020-01-02 03:04:05 -03:30', TIMESTAMP '1500-03-01 00:30:00 +01:00')")
	o.Exec("INSERT INTO " + stamps + " (ID, TZ, EARLY) VALUES (3, TIMESTAMP '9999-12-31 23:59:59.999999 +00:00', TIMESTAMP '1582-10-04 23:30:00 -01:00')")
	o.Exec("INSERT INTO " + stamps + " (ID, EARLY) VALUES (4, TIMESTAMP '1500-06-01 12:00:00 +05:00')")
	far := o.CreateTable("FAR", "ID NUMBER(4), T9 TIMESTAMP(9)")
	o.Exec("INSERT INTO " + far + " VALUES (1, TIMESTAMP '1500-03-01 00:00:00.123456789')")
	o.Exec("INSERT INTO " + far + " VALUES (2, TIMESTAMP '9999-12-31 23:59:59.999999999')")
	odd := o.CreateTable("ODD", "ID NUMBER(4), WORD VARCHAR2(20 CHAR), AMOUNT NUMBER, IYM INTERVAL YEAR TO MONTH, IDS INTERVAL DAY TO SECOND, X XMLTYPE")
	o.Exec("INSERT INTO " + odd + " (ID, WORD, AMOUNT, IYM, IDS, X) VALUES (1, 'five€', 12345678901234567890123456789, INTERVAL '1-2' YEAR TO MONTH, INTERVAL '3 04:05:06.5' DAY TO SECOND, XMLTYPE('<a/>'))")
	pipelines = append(pipelines,
		reads("timestamp9_query", "SELECT ID, T9 FROM "+stamps, ""),
		reads("zoned_query", "SELECT ID, TZ FROM "+stamps, ""),
		reads("zoned_region_query", "SELECT ID, REGION FROM "+stamps+" WHERE ID = 1", engine.FailExtractFailed),
		pipeline{name: "far_timestamp9_query", source: "ora", query: "SELECT ID, T9 FROM " + far, exception: &timestamp9},
		pipeline{name: "local_timestamp9_query", source: "ora", query: "SELECT ID, TL9 FROM " + stamps + " WHERE ID = 1", exception: &localTimestamp9},
		pipeline{name: "early_zoned_query", source: "ora", query: "SELECT ID, EARLY AS TZ FROM " + stamps, exception: &earlyZoned},
		table("zoned_table", stamps, engine.BlockRefusedType),
		reads("interval_month_query", "SELECT ID, IYM FROM "+odd, engine.BlockRefusedType),
		reads("interval_second_query", "SELECT ID, IDS FROM "+odd, engine.BlockRefusedType),
		reads("xml_query", "SELECT ID, X FROM "+odd, engine.BlockSourceMetadataFailed),
		reads("past_29_digits", "SELECT ID, AMOUNT FROM "+odd, engine.FailExtractFailed),
		pipeline{name: "over_length", source: "ora", query: "SELECT ID, WORD FROM " + odd, yaml: "columns:\n  WORD: {type: nvarchar(4)}\n", fails: engine.FailCheckFailed},
		reads("bad_statement", "SELECT NO_SUCH_COLUMN FROM "+odd, engine.BlockSourceMetadataFailed),
		table("missing_table", o.Table("NO_SUCH"), engine.BlockSourceMetadataFailed))

	orders := o.CreateTable("ORDERS", "ID NUMBER(10) NOT NULL, REGION VARCHAR2(10 CHAR), AMOUNT NUMBER(9,2), PLACED DATE")
	for _, row := range []string{"1, 'north', 1.25, DATE '2024-01-01'", "2, 'south', 2.5, DATE '2024-01-02'", "3, NULL, 3.75, NULL", "4, 'north', NULL, DATE '2024-01-03'"} {
		o.Exec("INSERT INTO " + orders + " VALUES (" + row + ")")
	}
	pipelines = append(pipelines,
		pipeline{name: "orders_full", source: "ora", table: orders, yaml: "clustered_index: [ID]\n", again: true},
		pipeline{name: "orders_append", source: "ora", table: orders, yaml: "strategy: append\n", again: true},
		pipeline{name: "orders_group_replace", source: "ora", query: "SELECT ID, REGION, AMOUNT, PLACED FROM " + orders,
			yaml: "strategy: group_replace\ngroup_by: [REGION]\ncolumns:\n  REGION: {type: nvarchar(10)}\n", again: true})

	return group{
		name: "oracle", on: f, environment: "test", sources: map[string]string{"ora": o.SourceFile()}, vars: o.Env(), pipelines: pipelines,
		change: func() {
			o.Exec("UPDATE " + orders + " SET AMOUNT = 9.99 WHERE ID = 1")
			o.Exec("DELETE FROM " + orders + " WHERE REGION = 'south'")
			o.Exec("INSERT INTO " + orders + " VALUES (5, 'east', 5, DATE '2024-02-29')")
		},
	}
}
