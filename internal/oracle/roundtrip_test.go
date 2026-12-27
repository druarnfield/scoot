package oracle_test

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"

	go_ora "github.com/sijms/go-ora/v3"

	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The round trip of every mapped type (Go drivers spec #209, changes 3 and
// 4): a value goes into Oracle, comes back as the bytes the server sends,
// through go-ora's raw sink and scoot's decoders into a DuckDB table, and is
// held against Oracle's own answer, which is the same value printed by
// Oracle as text in the same query. Where Oracle cannot print a value (a
// LONG, a binary float's last bit, text past 4,000 bytes) it is held
// against the literal that went in.
//
// It runs on XE 21 in CI. By hand on the code-page Oracle, whose character
// set is not UTF-8 and whose release has BOOLEAN:
//
//	make test-one-codepage RUN='^TestRoundTrip' PKG=./internal/oracle

// server is a go-ora connection of the test's own, as scoot will set one up:
// the session at +00:00, LOBs read inline, no SERVER LOCATION.
type server struct {
	t    *testing.T
	conn *go_ora.Connection
	fix  *testdb.OracleFixture
	// repeats counts the values the server did not send again.
	repeats int
}

func connectServer(t *testing.T) *server {
	t.Helper()
	fix := testdb.NewOracle(t) // skips without the Oracle test database
	cfg, _ := testdb.Oracle()
	conn, err := go_ora.NewConnection(go_ora.BuildUrl(cfg.Host, cfg.Port, cfg.ServiceName, cfg.User, cfg.Password,
		map[string]string{"FAST LOGIN": "FALSE", "PREFETCH_ROWS": "25000"}), nil)
	if err == nil {
		err = conn.Open()
	}
	if err != nil {
		t.Fatalf("connect to the Oracle test database through go-ora: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	s := &server{t: t, conn: conn, fix: fix}
	s.exec("ALTER SESSION SET TIME_ZONE = '+00:00'")
	return s
}

func (s *server) exec(statement string) {
	s.t.Helper()
	if _, err := s.conn.ExecContext(context.Background(), statement, nil); err != nil {
		s.t.Fatalf("%s\n%v", statement, err)
	}
}

// counting passes a result to the decoder and counts its repeats.
type counting struct {
	*oracle.Decoder
	repeats *int
}

func (c counting) RawRepeat(col int) error {
	*c.repeats++
	return c.Decoder.RawRepeat(col)
}

// read decodes a query's rows into a DuckDB table. The columns are learnt
// first, from the query with no rows, as scoot learns them.
func (s *server) read(query string) (*landed, error) {
	s.t.Helper()
	ctx := context.Background()
	described, err := s.conn.QueryContext(ctx, "SELECT * FROM ("+query+") WHERE 1 = 0", nil)
	if err != nil {
		s.t.Fatalf("describe %s\n%v", query, err)
	}
	columns := described.(*go_ora.DataSet).RawColumns()
	_ = described.Close()
	return land(s.t, columns, s.conn, func(sink go_ora.RawSink) error {
		s.conn.SetRawSink(counting{sink.(*oracle.Decoder), &s.repeats})
		defer s.conn.SetRawSink(nil)
		rs, err := s.conn.QueryContext(ctx, query, nil)
		if err != nil {
			return err
		}
		defer rs.Close()
		return s.conn.DrainRawContext(ctx, rs.(*go_ora.DataSet))
	})
}

func (s *server) mustRead(query string) *landed {
	s.t.Helper()
	l, err := s.read(query)
	if err != nil {
		s.t.Fatalf("%s\n%v", query, err)
	}
	return l
}

// probe is one column of the round trip: an Oracle type and the values put
// in it, as Oracle expressions.
type probe struct {
	name, typ string
	values    []string
	// oracle prints the column in Oracle, "{}" standing for it: Oracle's
	// own answer. got prints the decoded column in DuckDB the same way, and
	// want, when set, rewrites Oracle's answer ("{}") in DuckDB into that
	// form, where the two print one value differently.
	oracle, got, want string
	// literal holds the values wanted, as got prints them, for a type
	// Oracle cannot print exactly.
	literal []string
	// since is the first release that has the type.
	since int
}

// hexOf is Oracle's own answer for text: its UTF-8 bytes in hex. The text is
// short enough for a RAW.
const (
	hexOfText = "RAWTOHEX(UTL_I18N.STRING_TO_RAW({}, 'AL32UTF8'))"
	// A NUMBER as Oracle prints it in full, and as DuckDB reads that: Oracle
	// writes no zero before a point.
	numberText = "TO_CHAR({}, 'TM9')"
	zeroFirst  = `regexp_replace({}, '^(-?)\.', '\10.')`
	// A date with a signed year and the second's six digits, and the same
	// of a decoded timestamp or its companion.
	dateText      = "LTRIM(TO_CHAR({}, 'SYYYY-MM-DD HH24:MI:SS'))"
	timestampText = "LTRIM(TO_CHAR({}, 'SYYYY-MM-DD HH24:MI:SS.FF6'))"
	utcText       = "LTRIM(TO_CHAR(SYS_EXTRACT_UTC({}), 'SYYYY-MM-DD HH24:MI:SS.FF6'))"
	dateGot       = "COALESCE(strftime({}, '%Y-%m-%d %H:%M:%S'), {}__PRINTED)"
	timestampGot  = "COALESCE(strftime({}, '%Y-%m-%d %H:%M:%S.%f'), CASE WHEN contains({}__PRINTED, '.') THEN {}__PRINTED ELSE {}__PRINTED || '.000000' END)"
	utcGot        = "COALESCE(strftime({}, '%Y-%m-%d %H:%M:%S.%f'), CASE WHEN contains({}__PRINTED, '.') THEN replace({}__PRINTED, ' +00:00', '') ELSE replace({}__PRINTED, ' +00:00', '.000000') END)"
	// A zoned timestamp as scoot lands it today: nine digits when the
	// fraction is not zero, then the offset.
	zonedText = "TO_CHAR({}, 'YYYY-MM-DD HH24:MI:SS') || CASE WHEN TO_CHAR({}, 'FF9') <> '000000000' THEN TO_CHAR({}, '.FF9') END || TO_CHAR({}, 'TZH:TZM')"
)

func fromUTC(timestamp string) string {
	return "FROM_TZ(TIMESTAMP '" + timestamp + "', '+00:00')"
}

var dates = []string{
	"DATE '2020-01-02'", "TO_DATE('1999-12-31 23:59:59', 'YYYY-MM-DD HH24:MI:SS')", "DATE '0001-01-01'", "DATE '9999-12-31'",
	// Either side of the days Oracle's calendar leaves out.
	"DATE '1582-10-04'", "DATE '1582-10-15'",
	// A leap day of the Julian calendar alone, one of both, and 44 BC.
	"DATE '1500-02-29'", "DATE '0100-02-29'", "DATE '1600-02-29'", "DATE '-0044-03-15'",
}

var timestamps = []string{
	"2020-01-02 03:04:05.123456789", "2020-01-02 03:04:05", "1999-12-31 23:59:59.999999999", "0001-01-01 00:00:00.000001",
	"9999-12-31 23:59:59.999999", "1582-10-04 23:59:59.5", "1582-10-15 00:00:00", "1500-02-29 12:00:00.123456789",
	"0400-02-29 12:00:00", "1000-02-29 00:00:00.000000001",
}

func each(values []string, wrap func(string) string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = wrap(v)
	}
	return out
}

// mapped is every mapped type that Oracle can print.
var mapped = []probe{
	{name: "D", typ: "DATE", values: dates, oracle: dateText, got: dateGot},
	{name: "TS", typ: "TIMESTAMP(9)", values: append(each(timestamps, func(v string) string { return "TIMESTAMP '" + v + "'" }), "TIMESTAMP '-0044-03-15 12:00:00.5'"),
		oracle: timestampText, got: timestampGot},
	{name: "TS0", typ: "TIMESTAMP(0)", values: []string{"TIMESTAMP '2020-01-02 03:04:05'", "TIMESTAMP '1300-02-29 00:00:00'"}, oracle: timestampText, got: timestampGot},
	{name: "TS6", typ: "TIMESTAMP", values: []string{"TIMESTAMP '2020-01-02 03:04:05.000001'", "TIMESTAMP '2020-01-02 03:04:05.1'"}, oracle: timestampText, got: timestampGot},
	{name: "TL", typ: "TIMESTAMP WITH LOCAL TIME ZONE", values: append(each(timestamps[:6], fromUTC), "TIMESTAMP '2020-06-01 12:00:00 +05:30'", fromUTC("1500-02-29 12:00:00.25"), fromUTC("0200-02-29 00:00:00")),
		oracle: utcText, got: utcGot},
	{name: "TL9", typ: "TIMESTAMP(9) WITH LOCAL TIME ZONE", values: each(timestamps, fromUTC), oracle: utcText, got: utcGot},
	{name: "TZ", typ: "TIMESTAMP WITH TIME ZONE", values: []string{
		"TIMESTAMP '2020-01-02 03:04:05.123456 +05:00'", "TIMESTAMP '2020-01-02 03:04:05 -05:30'", "TIMESTAMP '2020-01-01 00:30:00 +14:00'",
		"TIMESTAMP '2020-12-31 23:30:00 -12:00'", "TIMESTAMP '2020-02-29 12:00:00.000000001 +00:00'", "TIMESTAMP '0001-01-01 00:00:00 +00:00'",
		"TIMESTAMP '9999-12-31 23:59:59.999999 +00:00'",
		// Around the days Oracle's calendar leaves out, at an offset: Oracle prints what it was given.
		"TIMESTAMP '1582-10-15 00:30:00 +01:00'", "TIMESTAMP '1582-10-04 23:30:00 -01:00'", "TIMESTAMP '1500-03-01 00:30:00 +01:00'",
	}, oracle: zonedText, got: "{}"},

	{name: "N", typ: "NUMBER", values: []string{"0", "1", "-1", "0.5", "-0.5", "1/3", "-2/3", "123456789012345678901234567890", "1E30", "1E-30", "99999999999999999999999999999999999999", "0.00000000005", "-100", "12345.678"},
		oracle: numberText, got: "{}", want: zeroFirst},
	{name: "N10", typ: "NUMBER(10)", values: []string{"0", "1", "-1", "9999999999", "-9999999999", "100", "1000000"}, oracle: numberText, got: "CAST({} AS VARCHAR)"},
	{name: "N18", typ: "NUMBER(18)", values: []string{"999999999999999999", "-999999999999999999", "100000000000000000", "42"}, oracle: numberText, got: "CAST({} AS VARCHAR)"},
	{name: "N19", typ: "NUMBER(19)", values: []string{"9999999999999999999", "-9999999999999999999", "42", "0"}, oracle: numberText, got: "{}"},
	{name: "N38", typ: "NUMBER(38)", values: []string{"99999999999999999999999999999999999999", "-99999999999999999999999999999999999999", "1E37", "7"}, oracle: numberText, got: "{}"},
	{name: "I", typ: "INTEGER", values: []string{"1", "-12345678901234567890"}, oracle: numberText, got: "{}"},
	{name: "N9_2", typ: "NUMBER(9,2)", values: []string{"0", "1", "-1", "1234567.89", "-1234567.89", "0.01", "-0.5", "100", "10.1"},
		oracle: numberText, got: "CAST({} AS VARCHAR)", want: "CAST(CAST({} AS DECIMAL(9,2)) AS VARCHAR)"},
	{name: "N18_18", typ: "NUMBER(18,18)", values: []string{"0.999999999999999999", "-0.000000000000000001", "0.1", "0"},
		oracle: numberText, got: "CAST({} AS VARCHAR)", want: "CAST(CAST({} AS DECIMAL(18,18)) AS VARCHAR)"},
	{name: "N3_5", typ: "NUMBER(3,5)", values: []string{"0.00999", "-0.00001", "0.001"},
		oracle: numberText, got: "CAST({} AS VARCHAR)", want: "CAST(CAST({} AS DECIMAL(5,5)) AS VARCHAR)"},
	{name: "N38_38", typ: "NUMBER(38,38)", values: []string{"0.1", "0.99999999999999999999999999999999999999", "-0.00000000000000000000000000000000000001"}, oracle: numberText, got: "{}", want: zeroFirst},
	{name: "N10_M2", typ: "NUMBER(10,-2)", values: []string{"100", "-999999999900", "12345", "0"}, oracle: numberText, got: "CAST({} AS VARCHAR)"},
	{name: "N20_M2", typ: "NUMBER(20,-2)", values: []string{"9999999999999999999900", "-100", "0"}, oracle: numberText, got: "{}"},
	{name: "NS_3", typ: "NUMBER(*,3)", values: []string{"1", "0.001", "-12345678901234567890.123", "100"}, oracle: numberText, got: "{}", want: zeroFirst},
	{name: "F", typ: "FLOAT", values: []string{"0", "1", "-1", "0.5", "1/3", "1E-40", "123456789012345678901234567890", "-0.000001", "2.5E10"}, oracle: numberText, got: "{}", want: zeroFirst},
	{name: "F10", typ: "FLOAT(10)", values: []string{"1/3", "123456789", "-0.5", "1E20"}, oracle: numberText, got: "{}", want: zeroFirst},

	{name: "BF", typ: "BINARY_FLOAT", values: []string{"1.5", "-2.25", "0", "0.1", "BINARY_FLOAT_INFINITY", "-BINARY_FLOAT_INFINITY", "BINARY_FLOAT_NAN", "3.4028235E38F", "1.4E-45F"},
		got: "CAST(CAST({} AS FLOAT) AS VARCHAR)", literal: []string{"1.5", "-2.25", "0.0", "0.1", "inf", "-inf", "nan", "3.4028235e+38", "1e-45"}},
	{name: "BD", typ: "BINARY_DOUBLE", values: []string{"1.5", "-2.25", "0", "0.1", "BINARY_DOUBLE_INFINITY", "-BINARY_DOUBLE_INFINITY", "BINARY_DOUBLE_NAN", "1.7976931348623157E308D", "4.9E-324D"},
		got: "CAST({} AS VARCHAR)", literal: []string{"1.5", "-2.25", "0.0", "0.1", "inf", "-inf", "nan", "1.7976931348623157e+308", "5e-324"}},

	{name: "V", typ: "VARCHAR2(200)", values: []string{"'plain'", "'naïve café'", `UNISTR('\20AC and \D83D\DE00')`, "' spaces '", "RPAD('x', 200, 'y')", "'it''s'"}, oracle: hexOfText, got: "hex({})"},
	{name: "C", typ: "CHAR(10)", values: []string{"'ab'", "'naïve'", "'full width'"}, oracle: hexOfText, got: "hex({})"},
	// CHAR(n BYTE) holding multi-byte text: the trailing spaces are the value's.
	{name: "CB", typ: "CHAR(12 BYTE)", values: []string{"'ünï'", "'a'", "'éééééé'"}, oracle: hexOfText, got: "hex({})"},
	{name: "NV", typ: "NVARCHAR2(100)", values: []string{"N'plain'", `UNISTR('\03A9\00E9\20AC')`, `UNISTR('a\D83D\DE00\03A9')`, "RPAD(N'€', 100, N'€')"}, oracle: hexOfText, got: "hex({})"},
	{name: "NC", typ: "NCHAR(5)", values: []string{"N'ab'", `UNISTR('\03A9\00E9\20AC\20AC\20AC')`, `UNISTR('\D83D\DE00')`}, oracle: hexOfText, got: "hex({})"},
	{name: "CL", typ: "CLOB", values: []string{"TO_CLOB('plain')", "TO_CLOB('naïve café')", `TO_CLOB(UNISTR('\D83D\DE00 emoji \D83D\DE00'))`, "EMPTY_CLOB()"},
		oracle: "RAWTOHEX(UTL_I18N.STRING_TO_RAW(TO_CHAR(SUBSTR({}, 1, 400)), 'AL32UTF8'))", got: "hex({})"},
	{name: "NCL", typ: "NCLOB", values: []string{"TO_NCLOB('plain')", `TO_NCLOB(UNISTR('\03A9 \D83D\DE00 emoji \D83D\DE00'))`, "EMPTY_CLOB()"},
		oracle: "RAWTOHEX(UTL_I18N.STRING_TO_RAW(TO_NCHAR(SUBSTR({}, 1, 400)), 'AL32UTF8'))", got: "hex({})"},
	{name: "R", typ: "RAW(100)", values: []string{"HEXTORAW('00')", "HEXTORAW('CAFE')", "HEXTORAW(RPAD('FF', 200, '00'))"}, oracle: "RAWTOHEX({})", got: "hex({})"},
	{name: "BL", typ: "BLOB", values: []string{"HEXTORAW('00')", "HEXTORAW('CAFEF00D')", "EMPTY_BLOB()"}, oracle: "RAWTOHEX(DBMS_LOB.SUBSTR({}, 2000, 1))", got: "hex({})"},
	{name: "OK", typ: "BOOLEAN", values: []string{"TRUE", "FALSE"}, got: "CAST({} AS VARCHAR)", literal: []string{"true", "false"}, since: 23},
}

func fill(template, name string) string { return strings.ReplaceAll(template, "{}", name) }

// build makes a table of the probes and fills it: row i holds each probe's
// i-th value, or a NULL past its last, and a last row holds NULLs alone.
// Each row is there copies times, one after another by ID, so that the
// server has values not to send again.
func (s *server) build(name string, probes []probe, copies int) (table string, rows int) {
	s.t.Helper()
	columns := []string{"ID NUMBER(9)"}
	for _, p := range probes {
		columns = append(columns, p.name+" "+p.typ)
		rows = max(rows, len(p.values))
	}
	rows++
	table = s.fix.CreateTable(name, strings.Join(columns, ", "))
	for i := 0; i < rows; i++ {
		values := make([]string, len(probes))
		for c, p := range probes {
			values[c] = "NULL"
			if i < len(p.values) {
				values[c] = p.values[i]
			}
		}
		for copy := 0; copy < copies; copy++ {
			s.exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, %s)", table, i*copies+copy, strings.Join(values, ", ")))
		}
	}
	return table, rows
}

// compare reads the probes' columns, each beside Oracle's own answer for
// it, and reports every value that is not that answer.
func (s *server) compare(table string, probes []probe, rows, copies int) *landed {
	s.t.Helper()
	list := []string{"ID"}
	for _, p := range probes {
		list = append(list, p.name)
		if p.oracle != "" {
			list = append(list, fill(p.oracle, p.name)+" AS "+p.name+"_O")
		}
	}
	l := s.mustRead("SELECT " + strings.Join(list, ", ") + " FROM " + table + " ORDER BY ID")
	if got := l.text("SELECT count(*) FROM " + tableName); got[0] != fmt.Sprint(rows*copies) {
		s.t.Fatalf("%s rows landed, want %d", got[0], rows*copies)
	}
	for _, p := range probes {
		got := fill(p.got, p.name)
		if p.oracle == "" {
			var want []string
			for i := 0; i < rows; i++ {
				v := "NULL"
				if i < len(p.literal) {
					v = p.literal[i]
				}
				for copy := 0; copy < copies; copy++ {
					want = append(want, v)
				}
			}
			same(s.t, p.name+" ("+p.typ+")", l.text("SELECT "+got+" FROM "+tableName+" ORDER BY ID"), want)
			continue
		}
		want := p.name + "_O"
		if p.want != "" {
			want = fill(p.want, want)
		}
		for _, differs := range l.text(fmt.Sprintf("SELECT ID, %[1]s, %[2]s FROM %[3]s WHERE %[1]s IS DISTINCT FROM %[2]s ORDER BY ID", got, want, tableName)) {
			s.t.Errorf("%s (%s): row, decoded, Oracle's answer: %s", p.name, p.typ, differs)
		}
		// The answer itself must be there: a NULL only where a NULL went in.
		answers := 0
		for _, v := range p.values {
			if !strings.HasPrefix(v, "EMPTY_") {
				answers += copies
			}
		}
		if got := l.text(fmt.Sprintf("SELECT count(%s), count(%s) FROM %s", got, want, tableName)); got[0] != fmt.Sprintf("%d | %d", answers, answers) {
			s.t.Errorf("%s (%s): %s values decoded and answered, want %d of each", p.name, p.typ, got[0], answers)
		}
	}
	return l
}

func (s *server) version() int { return s.fix.Version() }

func (s *server) since(probes []probe) []probe {
	var out []probe
	for _, p := range probes {
		if s.version() >= p.since {
			out = append(out, p)
		}
	}
	return out
}

func TestRoundTripOfEveryMappedType(t *testing.T) {
	t.Parallel()
	s := connectServer(t)
	probes := s.since(mapped)
	table, rows := s.build("EVERY", probes, 1)
	l := s.compare(table, probes, rows, 1)

	// The dates the target cannot hold are in the companion column, shown
	// as the check before writing shows them, and nowhere else.
	same(t, "the companions of D", l.text("SELECT D__PRINTED FROM "+tableName+" WHERE D__PRINTED IS NOT NULL ORDER BY ID"),
		[]string{"1500-02-29 00:00:00", "0100-02-29 00:00:00", "-0044-03-15 00:00:00"})
	same(t, "the companions of TS", l.text("SELECT TS__PRINTED FROM "+tableName+" WHERE TS__PRINTED IS NOT NULL ORDER BY ID"),
		[]string{"1500-02-29 12:00:00.123456", "1000-02-29 00:00:00", "-0044-03-15 12:00:00.500000"})
	same(t, "the companions of TL", l.text("SELECT TL__PRINTED FROM "+tableName+" WHERE TL__PRINTED IS NOT NULL ORDER BY ID"),
		[]string{"1500-02-29 12:00:00.250000 +00:00", "0200-02-29 00:00:00 +00:00"})
	same(t, "no value beside a companion", l.text("SELECT count(*) FROM "+tableName+" WHERE (D IS NOT NULL AND D__PRINTED IS NOT NULL) OR (TS IS NOT NULL AND TS__PRINTED IS NOT NULL) OR (TL9 IS NOT NULL AND TL9__PRINTED IS NOT NULL)"),
		[]string{"0"})

	// A zoned timestamp is today's text.
	same(t, "TZ", l.text("SELECT TZ FROM "+tableName+" WHERE ID < 2 ORDER BY ID"),
		[]string{"2020-01-02 03:04:05.123456000+05:00", "2020-01-02 03:04:05-05:30"})

	// CHAR(n BYTE) holding multi-byte text keeps its trailing spaces, which
	// fill the bytes the text leaves.
	if s.utf8() {
		same(t, "CB", l.text("SELECT CB || '|' FROM "+tableName+" WHERE ID < 3 ORDER BY ID"), []string{"ünï       |", "a           |", "éééééé|"})
	}
	same(t, "types", l.text("SELECT string_agg(column_name || ' ' || data_type, ', ' ORDER BY ordinal_position) FROM information_schema.columns WHERE table_name = '"+tableName+"' AND column_name IN ('D', 'TS', 'TL', 'TZ', 'N', 'N10', 'N18', 'N19', 'N9_2', 'N3_5', 'N10_M2', 'F', 'BF', 'BD', 'V', 'CB', 'NC', 'CL', 'NCL', 'R', 'BL')"),
		[]string{"D TIMESTAMP, TS TIMESTAMP, TL TIMESTAMP, TZ VARCHAR, N VARCHAR, N10 BIGINT, N18 BIGINT, N19 VARCHAR, N9_2 DECIMAL(9,2), N3_5 DECIMAL(5,5), N10_M2 BIGINT, F VARCHAR, BF DOUBLE, BD DOUBLE, V VARCHAR, CB VARCHAR, NC VARCHAR, CL VARCHAR, NCL VARCHAR, R BLOB, BL BLOB"})
}

// utf8 says whether the database character set is AL32UTF8.
func (s *server) utf8() bool {
	s.t.Helper()
	l := s.mustRead("SELECT VALUE FROM NLS_DATABASE_PARAMETERS WHERE PARAMETER = 'NLS_CHARACTERSET'")
	return l.text("SELECT VALUE FROM " + tableName)[0] == "AL32UTF8"
}

// A value the server does not send again because the row before had it:
// every mapped type, each row three times over.
func TestRoundTripOfValuesTheServerDoesNotResend(t *testing.T) {
	t.Parallel()
	s := connectServer(t)
	probes := s.since(mapped)
	table, rows := s.build("REPEATS", probes, 3)
	s.repeats = 0
	s.compare(table, probes, rows, 3)
	if s.repeats == 0 {
		t.Error("the server sent every value again: the test read no repeated value")
	}
}

// LONG and LONG RAW, which Oracle prints through no function, and of which a
// table holds one.
func TestRoundTripOfLongAndLongRaw(t *testing.T) {
	t.Parallel()
	s := connectServer(t)
	text := strings.Repeat("long text ", 3000)
	long := s.fix.CreateTable("LONGS", "ID NUMBER(9), L LONG")
	s.exec("INSERT INTO " + long + " VALUES (1, 'short')")
	s.exec("DECLARE v VARCHAR2(32767) := RPAD('long text ', 30000, 'long text '); BEGIN INSERT INTO " + long + " VALUES (2, v); END;")
	s.exec("INSERT INTO " + long + " VALUES (3, NULL)")
	l := s.mustRead("SELECT ID, L FROM " + long + " ORDER BY ID")
	same(t, "LONG", l.text("SELECT CASE WHEN L = ? THEN 'the long text' ELSE L END FROM "+tableName+" ORDER BY ID", text), []string{"short", "the long text", "NULL"})

	raw := s.fix.CreateTable("LONGRAWS", "ID NUMBER(9), LR LONG RAW")
	s.exec("INSERT INTO " + raw + " VALUES (1, HEXTORAW('CAFE'))")
	s.exec("INSERT INTO " + raw + " VALUES (2, HEXTORAW(RPAD('AB', 3000, 'AB')))")
	s.exec("INSERT INTO " + raw + " VALUES (3, NULL)")
	l = s.mustRead("SELECT ID, LR FROM " + raw + " ORDER BY ID")
	same(t, "LONG RAW", l.text("SELECT hex(LR) FROM "+tableName+" ORDER BY ID"), []string{"CAFE", strings.Repeat("AB", 1500), "NULL"})
	same(t, "types", l.types(), []string{"ID BIGINT", "LR BLOB"})
}

// A long CLOB, NCLOB and BLOB arrive complete in the row.
func TestRoundTripOfLongLOBs(t *testing.T) {
	t.Parallel()
	s := connectServer(t)
	table := s.fix.CreateTable("LOBS", "ID NUMBER(9), CL CLOB, NCL NCLOB, BL BLOB")
	// The CLOB is 80,001 characters every database character set has, the
	// NCLOB 40,001, its emoji two UTF-16 code units each, and the BLOB
	// 100,000 bytes written 2,000 at a time.
	s.exec(`DECLARE b BLOB; BEGIN
		DBMS_LOB.CREATETEMPORARY(b, TRUE);
		FOR i IN 1 .. 50 LOOP DBMS_LOB.WRITEAPPEND(b, 2000, HEXTORAW(RPAD('00FF10', 4000, '00FF10'))); END LOOP;
		INSERT INTO ` + table + ` VALUES (1, RPAD(TO_CLOB('x'), 80001, TO_CLOB('é!')), RPAD(TO_NCLOB('x'), 80001, TO_NCLOB(UNISTR('\D83D\DE00'))), b);
		INSERT INTO ` + table + ` VALUES (2, RPAD(TO_CLOB('plain '), 30000, TO_CLOB('plain ')), NULL, NULL);
	END;`)
	text, national := "x"+strings.Repeat("é!", 40000), "x"+strings.Repeat("😀", 40000)
	bytes := strings.Repeat(strings.Repeat("00FF10", 667)[:4000], 50)
	sum := func(s string) string { h := md5.Sum([]byte(s)); return hex.EncodeToString(h[:]) }
	l := s.mustRead("SELECT ID, CL, NCL, BL, LENGTH(CL) AS UNITS FROM " + table + " ORDER BY ID")
	same(t, "long LOBs", l.text("SELECT md5(CL), length(CL), UNITS, md5(NCL), length(NCL), md5(hex(BL)), octet_length(BL) FROM "+tableName+" ORDER BY ID"), []string{
		sum(text) + " | 80001 | 80001 | " + sum(national) + " | 40001 | " + sum(bytes) + " | 100000",
		sum(strings.Repeat("plain ", 5000)) + " | 30000 | 30000 | NULL | NULL | NULL | NULL",
	})
}

// Every day from 0001-01-01 to 1600-01-01, as a DATE, a TIMESTAMP and a
// TIMESTAMP WITH LOCAL TIME ZONE selected as it is: each is the date Oracle
// prints, bar the twelve 29 Februaries of the Julian calendar alone, which
// are companion text.
func TestRoundTripOfEveryDayBefore1600(t *testing.T) {
	t.Parallel()
	s := connectServer(t)
	l := s.mustRead(`SELECT D, CAST(D AS TIMESTAMP) T, CAST(FROM_TZ(CAST(D AS TIMESTAMP), '+00:00') AS TIMESTAMP WITH LOCAL TIME ZONE) TL, TO_CHAR(D, 'YYYY-MM-DD') D_O
		FROM (SELECT DATE '0001-01-01' + (LEVEL - 1) AS D FROM DUAL CONNECT BY DATE '0001-01-01' + (LEVEL - 1) <= DATE '1600-01-01')`)
	same(t, "days", l.text("SELECT count(*), count(DISTINCT D_O), min(D_O), max(D_O) FROM "+tableName), []string{"584025 | 584025 | 0001-01-01 | 1600-01-01"})
	for _, col := range []string{"D", "T", "TL"} {
		same(t, col+": days that are not the day Oracle prints", l.text(fmt.Sprintf(
			"SELECT D_O FROM %s WHERE %s IS DISTINCT FROM CAST(D_O || ' 00:00:00' AS TIMESTAMP) AND %s__PRINTED IS NULL LIMIT 5", tableName, col, col)), nil)
		same(t, col+": the companions", l.text(fmt.Sprintf(
			"SELECT string_agg(substr(%[1]s__PRINTED, 1, 4), ' ' ORDER BY D_O), count(*) FILTER (WHERE substr(%[1]s__PRINTED, 1, 19) <> D_O || ' 00:00:00' OR %[1]s IS NOT NULL) FROM %[2]s WHERE %[1]s__PRINTED IS NOT NULL", col, tableName)),
			[]string{"0100 0200 0300 0500 0600 0700 0900 1000 1100 1300 1400 1500 | 0"})
	}
}

// The edges of NUMBER that Oracle prints with an exponent, so held against
// the literal.
func TestRoundTripOfTheEdgesOfNumber(t *testing.T) {
	t.Parallel()
	s := connectServer(t)
	l := s.mustRead(`SELECT 1E-130 AS TINY, -1E-130 AS MINUS_TINY, 9.9999999999999999999999999999999999999E125 AS HUGE, CAST(1E-130 AS FLOAT) AS F, 0 AS ZERO, COUNT(*) AS ROWS_COUNTED FROM DUAL`)
	same(t, "edges", l.text("SELECT * FROM "+tableName), []string{
		"0." + strings.Repeat("0", 129) + "1 | -0." + strings.Repeat("0", 129) + "1 | " + strings.Repeat("9", 38) + strings.Repeat("0", 88) + " | 0." + strings.Repeat("0", 129) + "1 | 0 | 1",
	})
}

// What a decoder refuses, sent by the server: the error names the column
// and the row.
func TestRoundTripRefusesWhatNoTargetHolds(t *testing.T) {
	t.Parallel()
	s := connectServer(t)
	utf8 := s.utf8()
	halfPair := s.fix.CreateTable("HALF", "ID NUMBER(9), CL CLOB, NCL NCLOB")
	s.exec("INSERT INTO " + halfPair + ` VALUES (1, TO_CLOB('whole'), TO_NCLOB('whole'))`)
	s.exec("INSERT INTO " + halfPair + ` VALUES (2, RPAD(TO_CLOB('x'), 4, TO_CLOB(UNISTR('\D83D\DE00'))), RPAD(TO_NCLOB('x'), 4, TO_NCLOB(UNISTR('\D83D\DE00'))))`)
	cases := []struct {
		name, query, column string
		row                 int64
		is                  error
	}{
		{"infinity", "SELECT 1 AS ONE, UTL_RAW.CAST_TO_NUMBER(HEXTORAW('FF65')) AS AMOUNT FROM DUAL", "AMOUNT", 1, oracle.ErrInfinity},
		{"minus infinity", "SELECT CAST(UTL_RAW.CAST_TO_NUMBER(HEXTORAW('00')) AS FLOAT) AS AMOUNT FROM DUAL", "AMOUNT", 1, oracle.ErrInfinity},
		{"a CLOB ending on half a surrogate pair", "SELECT ID, CL FROM " + halfPair + " ORDER BY ID", "CL", 2, oracle.ErrSurrogate},
		{"an NCLOB ending on half a surrogate pair", "SELECT ID, NCL FROM " + halfPair + " ORDER BY ID", "NCL", 2, oracle.ErrSurrogate},
		{"a region name", "SELECT TIMESTAMP '2020-01-02 03:04:05 +01:00' AS SEEN FROM DUAL UNION ALL SELECT TIMESTAMP '2020-07-02 03:04:05 Europe/London' FROM DUAL", "SEEN", 2, oracle.ErrRegion},
		{"a region name that is UTC", "SELECT TIMESTAMP '2020-07-02 03:04:05 UTC' AS SEEN FROM DUAL", "SEEN", 1, oracle.ErrRegion},
	}
	for _, c := range cases {
		if c.column == "CL" && !utf8 {
			// A CLOB of a single-byte character set holds no pair to halve.
			continue
		}
		_, err := s.read(c.query)
		var refused *oracle.DecodeError
		if !errors.As(err, &refused) {
			t.Errorf("%s: got %v, want the value refused", c.name, err)
			continue
		}
		if refused.Column != c.column || refused.Row != c.row || !errors.Is(err, c.is) {
			t.Errorf("%s: refused column %q row %d as %v, want %s, %d, %v", c.name, refused.Column, refused.Row, refused.Err, c.column, c.row, c.is)
		}
	}
	// The connection is of use for nothing after a read that failed: scoot
	// closes it.
}

// Every high byte of a database character set that is not UTF-8, in a
// VARCHAR2 and a CHAR: the text go-ora's converter for it gives is the text
// Oracle converts the byte to. Only the code-page Oracle runs it.
func TestRoundTripOfEveryHighByteOfACodePage(t *testing.T) {
	t.Parallel()
	s := connectServer(t)
	if s.utf8() {
		t.Skip("the database character set is AL32UTF8: its text is taken as it is")
	}
	l := s.mustRead(`SELECT B, V, C, ` + fill(hexOfText, "V") + ` AS V_O, ` + fill(hexOfText, "C") + ` AS C_O
		FROM (SELECT LEVEL + 127 AS B, CHR(LEVEL + 127) AS V, CAST(CHR(LEVEL + 127) AS CHAR(2)) AS C FROM DUAL CONNECT BY LEVEL <= 128)`)
	same(t, "bytes", l.text("SELECT count(*), count(DISTINCT V), count(V_O) FROM "+tableName), []string{"128 | 128 | 128"})
	same(t, "bytes that are not the text Oracle converts them to",
		l.text("SELECT B, hex(V), V_O, hex(C), C_O FROM "+tableName+" WHERE hex(V) IS DISTINCT FROM V_O OR hex(C) IS DISTINCT FROM C_O ORDER BY B"), nil)
}
