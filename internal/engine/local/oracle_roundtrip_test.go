package local_test

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The round trip of every mapped Oracle type, cell by cell. The probe tables
// and the comparison are those of the spikes type-round-trip and
// generated-query-round-trip: each server renders its own side of a cell as
// text, so a value is never judged by the path that moved it.
//
// Dates before 1582-10-15 are in every date column: one that arrives as a
// date is relabelled to the date Oracle prints (ADR 0003), and one read as
// the text Oracle printed has it already.

// probe is one column of a probe table.
type probe struct {
	name, typ string
	// kind picks how each server renders the column as text.
	kind string
	// target is the type the column must land as.
	target string
	// values are Oracle SQL expressions: row i+1 holds values[i], and every
	// later row NULL.
	values []string
	// since is the first Oracle major version that has the type.
	since int
}

const bigCLOB = "TO_CLOB('a😀') || RPAD(TO_CLOB('é'), 20000, TO_CLOB('ab€é')) || TO_CLOB('end')"

var mainProbes = []probe{
	{name: "VC_B", typ: "VARCHAR2(20 BYTE)", kind: "str", target: "nvarchar(20)",
		values: []string{"'a'", "'é€😀'", "RPAD('x', 20, 'x')", "' sp '", "'t' || CHR(9) || 'n' || CHR(10)"}},
	{name: "VC_C", typ: "VARCHAR2(5 CHAR)", kind: "str", target: "nvarchar(5)", values: []string{"'ééééé'", "'€€€€€'", "'a😀'"}},
	{name: "VC_4K", typ: "VARCHAR2(4000 BYTE)", kind: "str", target: "nvarchar(4000)",
		values: []string{"RPAD('x', 4000, 'x')", "RPAD('é', 4000, 'é')"}},
	{name: "NVC", typ: "NVARCHAR2(10)", kind: "str", target: "nvarchar(10)", values: []string{"N'Ωé€'", "RPAD(N'€', 10, N'€')", "N'a😀'"}},
	{name: "CH", typ: "CHAR(10 BYTE)", kind: "chr", target: "nchar(10)", values: []string{"'a'", "'é'", "RPAD('x', 10, 'x')"}},
	{name: "CH_C", typ: "CHAR(5 CHAR)", kind: "chr", target: "nchar(5)", values: []string{"'€'", "'abcde'"}},
	{name: "NCH", typ: "NCHAR(5)", kind: "chr", target: "nchar(5)", values: []string{"N'ab'", "N'Ωé€€€'"}},
	{name: "CL", typ: "CLOB", kind: "lob", target: "nvarchar(max)", values: []string{"TO_CLOB('short é')", bigCLOB}},
	{name: "NCL", typ: "NCLOB", kind: "lob", target: "nvarchar(max)",
		values: []string{"TO_NCLOB(N'Ω€')", "TO_NCLOB(RPAD(N'Ω', 3000, N'€é'))"}},
	{name: "XML", typ: "XMLTYPE", kind: "xml", target: "nvarchar(max)",
		values: []string{`XMLTYPE('<a x="1">é &amp; €</a>')`, "XMLTYPE('<r><b/>  <c>1</c></r>')"}},
	{name: "JS", typ: "JSON", kind: "json", target: "nvarchar(max)",
		values: []string{`JSON('{"a":1,"b":[1,2.50,"é"]}')`, "JSON('[]')", `JSON('{"big":12345678901234567890.123}')`}},
	{name: "I10", typ: "NUMBER(10)", kind: "num", target: "bigint", values: []string{"9999999999", "-9999999999", "0", "1"}},
	{name: "I18", typ: "NUMBER(18)", kind: "num", target: "bigint", values: []string{"999999999999999999", "-999999999999999999"}},
	{name: "I19", typ: "NUMBER(19)", kind: "num", target: "decimal(19,0)", values: []string{"9999999999999999999", "-9999999999999999999"}},
	{name: "I38", typ: "NUMBER(38)", kind: "num", target: "decimal(38,0)",
		values: []string{"99999999999999999999999999999999999999", "-99999999999999999999999999999999999999"}},
	{name: "INTG", typ: "INTEGER", kind: "num", target: "decimal(38,0)", values: []string{"99999999999999999999999999999999999999", "-1", "0"}},
	{name: "N9_2", typ: "NUMBER(9,2)", kind: "num", target: "decimal(9,2)", values: []string{"9999999.99", "-9999999.99", "0.01", "-0.01"}},
	{name: "N38_38", typ: "NUMBER(38,38)", kind: "num", target: "decimal(38,38)",
		values: []string{"0.99999999999999999999999999999999999999", "-0.00000000000000000000000000000000000001"}},
	{name: "N3_5", typ: "NUMBER(3,5)", kind: "num", target: "decimal(5,5)", values: []string{"0.00999", "-0.00001"}},
	{name: "NNEG", typ: "NUMBER(10,-2)", kind: "num", target: "bigint", values: []string{"999999999900", "-123456789012"}},
	{name: "NNEG_W", typ: "NUMBER(20,-2)", kind: "num", target: "decimal(22,0)", values: []string{"9999999999999999999900", "-149"}},
	{name: "NSTAR", typ: "NUMBER(*,3)", kind: "num", target: "decimal(38,3)",
		values: []string{"12345678901234567890123456789012345.678", "-0.001"}},
	// No precision: past 10 decimal places a value rounds half up, and 28
	// integer digits fit.
	{name: "N", typ: "NUMBER", kind: "num10", target: "decimal(38,10)",
		values: []string{"1.5", "0.00000000005", "-0.00000000005", "1234567890123456789012345678.12345678915", "1/3", "-42"}},
	{name: "BF", typ: "BINARY_FLOAT", kind: "bf", target: "real",
		values: []string{"1.1f", "3.40282347E+38f", "1.40129846E-45f", "-0f", "-1.17549435E-38f"}},
	// The smallest normal double. A subnormal one (the spike's 4.9E-324) is
	// not here: an extract of up to 1,000 rows is written as INSERT
	// statements, and SQL Server reads a subnormal literal as 0. The bulk
	// path, over 1,000 rows, carries it exactly. That is the write path's,
	// whatever the source.
	{name: "BD", typ: "BINARY_DOUBLE", kind: "bd", target: "float",
		values: []string{"1.1d", "1.7976931348623157E+308d", "2.2250738585072014E-308d", "-0d", "0.1d"}},
	{name: "D", typ: "DATE", kind: "ts", target: "datetime2(0)", values: []string{
		"TO_DATE('2020-02-29 12:34:56', 'YYYY-MM-DD HH24:MI:SS')", "TO_DATE('9999-12-31 23:59:59', 'YYYY-MM-DD HH24:MI:SS')",
		"TO_DATE('1582-10-15', 'YYYY-MM-DD')", "TO_DATE('1753-01-01', 'YYYY-MM-DD')",
		"TO_DATE('0001-01-01 13:14:15', 'YYYY-MM-DD HH24:MI:SS')", "TO_DATE('1582-10-04 23:59:59', 'YYYY-MM-DD HH24:MI:SS')"}},
	{name: "T0", typ: "TIMESTAMP(0)", kind: "ts", target: "datetime2(0)",
		values: []string{"TIMESTAMP '9999-12-31 23:59:59'", "TIMESTAMP '2020-01-01 00:00:00'", "TIMESTAMP '0100-03-01 00:00:00'"}},
	{name: "T3", typ: "TIMESTAMP(3)", kind: "ts", target: "datetime2(3)",
		values: []string{"TIMESTAMP '2020-01-01 12:00:00.999'", "TIMESTAMP '1600-02-29 00:00:00.001'", "TIMESTAMP '1000-01-01 00:00:00.001'"}},
	{name: "T6", typ: "TIMESTAMP(6)", kind: "ts", target: "datetime2(6)", values: []string{
		"TIMESTAMP '9999-12-31 23:59:59.999999'", "TIMESTAMP '1582-10-15 00:00:00.000001'", "TIMESTAMP '2020-06-15 01:02:03.123456'",
		"TIMESTAMP '0001-01-01 00:00:00.000001'", "TIMESTAMP '1500-03-01 12:00:00.999999'", "TIMESTAMP '0400-02-29 00:00:00'"}},
	// Seven to nine digits are read as text and cut, not rounded, to
	// microseconds; they keep their full range.
	{name: "T7", typ: "TIMESTAMP(7)", kind: "ts", target: "datetime2(6)", values: []string{
		"TIMESTAMP '2020-06-15 01:02:03.1234567'", "TIMESTAMP '9999-12-31 23:59:59.9999999'", "TIMESTAMP '0001-01-01 00:00:00.0000001'",
		"TIMESTAMP '1500-03-01 00:00:00.1234567'", "TIMESTAMP '2020-06-15 01:02:03.9999999'"}},
	{name: "T9", typ: "TIMESTAMP(9)", kind: "ts", target: "datetime2(6)", values: []string{
		"TIMESTAMP '2020-06-15 01:02:03.123456789'", "TIMESTAMP '9999-12-31 23:59:59.999999999'", "TIMESTAMP '0001-01-01 00:00:00'",
		"TIMESTAMP '1582-10-04 23:59:59.999999999'", "TIMESTAMP '2020-06-15 01:02:03.000000050'"}},
	{name: "TL", typ: "TIMESTAMP(6) WITH LOCAL TIME ZONE", kind: "tsltz", target: "datetimeoffset(6)", values: []string{
		"TIMESTAMP '2020-01-02 03:04:05.123456 +05:00'", "TIMESTAMP '9999-12-31 23:59:59.999999 +00:00'",
		"TIMESTAMP '1582-10-15 00:00:00 +00:00'", "TIMESTAMP '1753-01-01 12:00:00 -08:00'",
		"TIMESTAMP '0001-01-01 00:00:00 +00:00'", "TIMESTAMP '1500-03-01 12:00:00.999999 +00:00'", "TIMESTAMP '1000-01-01 03:00:00 +05:00'"}},
	{name: "TL0", typ: "TIMESTAMP(0) WITH LOCAL TIME ZONE", kind: "tsltz", target: "datetimeoffset(6)",
		values: []string{"TIMESTAMP '2020-01-02 03:04:05 -11:00'"}},
	{name: "TL7", typ: "TIMESTAMP(7) WITH LOCAL TIME ZONE", kind: "tsltz", target: "datetimeoffset(6)", values: []string{
		"FROM_TZ(TIMESTAMP '2020-06-15 01:02:03.1234567', '+00:00')", "FROM_TZ(TIMESTAMP '9999-12-31 23:59:59.9999999', '+00:00')",
		"FROM_TZ(TIMESTAMP '1500-03-01 00:00:00.1234567', '+00:00')", "FROM_TZ(TIMESTAMP '0001-01-01 00:00:00', '+00:00')"}},
	{name: "TL9", typ: "TIMESTAMP(9) WITH LOCAL TIME ZONE", kind: "tsltz", target: "datetimeoffset(6)", values: []string{
		"FROM_TZ(TIMESTAMP '2020-06-15 01:02:03.123456789', '+00:00')", "FROM_TZ(TIMESTAMP '9999-12-31 23:59:59.999999999', '+00:00')",
		"FROM_TZ(TIMESTAMP '1500-03-01 00:00:00.123456789', '+00:00')", "TIMESTAMP '2020-01-02 03:04:05.999999999 +05:00'"}},
	{name: "BL", typ: "BLOB", kind: "blob", target: "varbinary(max)", values: []string{
		"HEXTORAW('00FF')", "TO_BLOB(HEXTORAW(RPAD('DEADBEEF', 4000, '0123456789ABCDEF')))", "EMPTY_BLOB()"}},
	{name: "R", typ: "RAW(16)", kind: "raw", target: "varbinary(16)", values: []string{"HEXTORAW('00112233445566778899AABBCCDDEEFF')", "HEXTORAW('00')"}},
	// Filled from each row's own ROWID after the insert.
	{name: "RID", typ: "ROWID", kind: "rowid", target: "varchar(18)"},
	{name: "B", typ: "BOOLEAN", kind: "bool", target: "bit", values: []string{"TRUE", "FALSE"}, since: 23},
}

var floatValues = []string{"1.5", "1/3", "-1E125", "1E-130", "0.1", "3.14159265358979323846264338327950288", "12345678901234567890123456789"}

// FLOAT at every precision arrives as exact text and lands as the double
// Oracle's own TO_BINARY_DOUBLE gives.
var floatProbes = []probe{
	{name: "F", typ: "FLOAT", kind: "flt", target: "float", values: floatValues},
	{name: "F1", typ: "FLOAT(1)", kind: "flt", target: "float", values: floatValues},
	{name: "F10", typ: "FLOAT(10)", kind: "flt", target: "float", values: floatValues},
	{name: "F38", typ: "FLOAT(38)", kind: "flt", target: "float", values: floatValues},
	{name: "F39", typ: "FLOAT(39)", kind: "flt", target: "float", values: floatValues},
	{name: "F126", typ: "FLOAT(126)", kind: "flt", target: "float", values: floatValues},
	{name: "DP", typ: "DOUBLE PRECISION", kind: "flt", target: "float", values: floatValues},
	{name: "RL", typ: "REAL", kind: "flt", target: "float", values: floatValues},
}

// How Oracle renders each kind as text; %[1]s is the column.
const (
	oraLOB = "CASE WHEN %[1]s IS NULL THEN NULL ELSE DBMS_LOB.GETLENGTH(%[1]s) || ':' || " +
		"RAWTOHEX(STANDARD_HASH(TO_CHAR(DBMS_LOB.SUBSTR(%[1]s, 1000, 1)), 'SHA256')) || ':' || " +
		"RAWTOHEX(STANDARD_HASH(TO_CHAR(DBMS_LOB.SUBSTR(%[1]s, 1000, GREATEST(DBMS_LOB.GETLENGTH(%[1]s) - 999, 1))), 'SHA256')) END"
	oraBLOB = "CASE WHEN %[1]s IS NULL THEN NULL ELSE DBMS_LOB.GETLENGTH(%[1]s) || ':' || " +
		"RAWTOHEX(STANDARD_HASH(DBMS_LOB.SUBSTR(%[1]s, 2000, 1), 'SHA256')) || ':' || " +
		"RAWTOHEX(STANDARD_HASH(DBMS_LOB.SUBSTR(%[1]s, 2000, GREATEST(DBMS_LOB.GETLENGTH(%[1]s) - 1999, 1)), 'SHA256')) END"
)

var oracleKind = map[string]string{
	// STANDARD_HASH(NULL) is the hash of the empty string, hence the CASE.
	"str": "CASE WHEN %[1]s IS NOT NULL THEN RAWTOHEX(STANDARD_HASH(TO_CHAR(%[1]s), 'SHA256')) END",
	// A CHAR is compared without its padding, which is checked on its own.
	"chr":  "CASE WHEN %[1]s IS NOT NULL THEN RAWTOHEX(STANDARD_HASH(RTRIM(TO_CHAR(%[1]s)), 'SHA256')) END",
	"lob":  oraLOB,
	"xml":  strings.ReplaceAll(oraLOB, "%[1]s", "XMLSERIALIZE(CONTENT %[1]s AS CLOB NO INDENT)"),
	"json": strings.ReplaceAll(oraLOB, "%[1]s", "JSON_SERIALIZE(%[1]s RETURNING CLOB)"),
	"num":  "TO_CHAR(%[1]s, 'TM9')",
	// Oracle's ROUND rounds half away from zero.
	"num10": "TO_CHAR(ROUND(%[1]s, 10), 'TM9')",
	"bf":    "RAWTOHEX(UTL_RAW.CAST_FROM_BINARY_FLOAT(%[1]s))",
	"bd":    "RAWTOHEX(UTL_RAW.CAST_FROM_BINARY_DOUBLE(%[1]s))",
	// FLOAT is a decimal NUMBER; the nearest double, as Oracle converts it.
	"flt":   "RAWTOHEX(UTL_RAW.CAST_FROM_BINARY_DOUBLE(TO_BINARY_DOUBLE(%[1]s)))",
	"ts":    "TO_CHAR(CAST(%[1]s AS TIMESTAMP(9)), 'SYYYY-MM-DD HH24:MI:SS.FF9')",
	"tsltz": "TO_CHAR(SYS_EXTRACT_UTC(CAST(%[1]s AS TIMESTAMP(9) WITH TIME ZONE)), 'SYYYY-MM-DD HH24:MI:SS.FF9')",
	"raw":   "RAWTOHEX(%[1]s)",
	"blob":  oraBLOB,
	"rowid": "ROWIDTOCHAR(%[1]s)",
	"bool":  "CASE WHEN %[1]s THEN '1' WHEN NOT %[1]s THEN '0' END",
}

// How SQL Server renders the target column as the same text.
const (
	msUTF8 = "CONVERT(varchar(max), %s COLLATE Latin1_General_100_BIN2_UTF8)"
	msSHA  = "CONVERT(varchar(64), HASHBYTES('SHA2_256', %s), 2)"
)

var (
	msLOB = "CASE WHEN %[1]s IS NULL THEN NULL ELSE CONCAT(DATALENGTH(%[1]s) / 2, ':', " +
		fmt.Sprintf(msSHA, fmt.Sprintf(msUTF8, "SUBSTRING(%[1]s, 1, 1000)")) + ", ':', " +
		fmt.Sprintf(msSHA, fmt.Sprintf(msUTF8, "SUBSTRING(%[1]s, CASE WHEN DATALENGTH(%[1]s) / 2 > 999 THEN DATALENGTH(%[1]s) / 2 - 999 ELSE 1 END, 1000)")) +
		") END"
	msBLOB = "CASE WHEN %[1]s IS NULL THEN NULL ELSE CONCAT(DATALENGTH(%[1]s), ':', " +
		fmt.Sprintf(msSHA, "SUBSTRING(%[1]s, 1, 2000)") + ", ':', " +
		fmt.Sprintf(msSHA, "SUBSTRING(%[1]s, CASE WHEN DATALENGTH(%[1]s) > 1999 THEN DATALENGTH(%[1]s) - 1999 ELSE 1 END, 2000)") +
		") END"
	mssqlKind = map[string]string{
		"str":   fmt.Sprintf(msSHA, fmt.Sprintf(msUTF8, "%[1]s")),
		"chr":   fmt.Sprintf(msSHA, fmt.Sprintf(msUTF8, "RTRIM(%[1]s)")),
		"lob":   msLOB,
		"xml":   msLOB,
		"json":  msLOB,
		"num":   "CONVERT(varchar(100), %[1]s)",
		"num10": "CONVERT(varchar(100), %[1]s)",
		"bf":    "CONVERT(varchar(20), CAST(%[1]s AS binary(4)), 2)",
		"bd":    "CONVERT(varchar(20), CAST(%[1]s AS binary(8)), 2)",
		"flt":   "CONVERT(varchar(20), CAST(%[1]s AS binary(8)), 2)",
		"ts":    "CONVERT(varchar(40), %[1]s, 121)",
		"tsltz": "CONVERT(varchar(40), CAST(SWITCHOFFSET(%[1]s, '+00:00') AS datetime2(7)), 121)",
		"raw":   "CONVERT(varchar(max), %[1]s, 2)",
		"blob":  msBLOB,
		"rowid": "%[1]s",
		"bool":  "CONVERT(varchar(1), %[1]s)",
	}
)

var (
	numberText    = regexp.MustCompile(`^(-?)(\d*)(?:\.(\d*))?$`)
	timestampText = regexp.MustCompile(`^(-?\d{4}-\d\d-\d\d \d\d:\d\d:\d\d)(?:\.(\d+))?$`)
)

// canonical makes the two servers' spellings of one value the same text:
// a number without padding zeros, a timestamp cut to microseconds, anything
// else trimmed and upper-cased. nil stays nil.
func canonical(kind string, v any) any {
	if v == nil {
		return nil
	}
	s := strings.TrimSpace(fmt.Sprint(v))
	switch kind {
	case "num", "num10":
		m := numberText.FindStringSubmatch(s)
		if m == nil {
			return "unparseable:" + s
		}
		whole, fraction := strings.TrimLeft(m[2], "0"), strings.TrimRight(m[3], "0")
		if whole == "" {
			whole = "0"
		}
		if fraction != "" {
			whole += "." + fraction
		}
		if whole == "0" {
			return "0"
		}
		return m[1] + whole
	case "ts", "tsltz":
		m := timestampText.FindStringSubmatch(s)
		if m == nil {
			return "unparseable:" + s
		}
		// Scoot carries microseconds: what Oracle holds past them is cut.
		return m[1] + "." + (m[2] + "000000")[:6]
	}
	return strings.ToUpper(s)
}

// probeTable creates a probe table and fills it: an ID, then the probes the
// server has, one row per value and a last row all NULL. It returns the
// table and the probes it holds.
func probeTable(t *testing.T, o *testdb.OracleFixture, name string, probes []probe) (string, []probe) {
	t.Helper()
	var held []probe
	rows := 0
	for _, p := range probes {
		if p.since > o.Version() {
			continue
		}
		held = append(held, p)
		rows = max(rows, len(p.values))
	}
	defs, names := make([]string, len(held)), make([]string, len(held))
	for i, p := range held {
		defs[i], names[i] = p.name+" "+p.typ, p.name
	}
	table := o.CreateTable(name, "ID NUMBER(4) NOT NULL, "+strings.Join(defs, ", "))
	for row := 0; row <= rows; row++ {
		values := make([]string, len(held))
		for i, p := range held {
			values[i] = "NULL"
			if row < len(p.values) {
				values[i] = p.values[row]
			}
		}
		o.Exec(fmt.Sprintf("INSERT INTO %s (ID, %s) VALUES (%d, %s)", table, strings.Join(names, ", "), row+1, strings.Join(values, ", ")))
	}
	return table, held
}

// cells renders every probe cell of a table as text, by row ID and column.
func cells(rows [][]any, probes []probe) map[string]any {
	out := map[string]any{}
	for _, row := range rows {
		for i, p := range probes {
			out[fmt.Sprintf("%s row %v", p.name, row[0])] = canonical(p.kind, row[i+1])
		}
	}
	return out
}

// compareCells checks the target holds, cell by cell, what the Oracle table
// (or the table holding its truth) holds.
func compareCells(t *testing.T, f *testdb.Fixture, o *testdb.OracleFixture, truthTable, target string, probes []probe) {
	t.Helper()
	oracleSide, mssqlSide := make([]string, len(probes)), make([]string, len(probes))
	for i, p := range probes {
		oracleSide[i] = fmt.Sprintf(oracleKind[p.kind], p.name) + " AS " + p.name
		mssqlSide[i] = fmt.Sprintf(mssqlKind[p.kind], "["+p.name+"]") + " AS [" + p.name + "]"
	}
	want := cells(o.Query("SELECT ID, "+strings.Join(oracleSide, ", ")+" FROM "+truthTable), probes)
	got := cells(f.Query("SELECT CAST(ID AS int) AS ID, "+strings.Join(mssqlSide, ", ")+" FROM "+f.Table(target)), probes)
	if len(want) == 0 || len(got) != len(want) {
		t.Fatalf("%s holds %d cells and %s %d", truthTable, len(want), target, len(got))
	}
	for cell, value := range want {
		if got[cell] != value {
			t.Errorf("%s, %s: the target holds %v, Oracle holds %v", target, cell, got[cell], value)
		}
	}

	// The target's definition is the mapping table's.
	wantColumns := []string{"ID bigint NULL"}
	for _, p := range probes {
		wantColumns = append(wantColumns, p.name+" "+p.target+" NULL")
	}
	if gotColumns := targetColumns(t, f, target); !reflect.DeepEqual(gotColumns, wantColumns) {
		t.Errorf("%s columns:\n got %q\nwant %q", target, gotColumns, wantColumns)
	}
}

func TestEveryMappedOracleTypeRoundTripsCellByCell(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)

	main, mainHeld := probeTable(t, o, "RT", mainProbes)
	o.Exec("UPDATE " + main + " SET RID = ROWID WHERE ID < 6")
	floats, floatsHeld := probeTable(t, o, "FLT", floatProbes)

	// A LONG and a LONG RAW each need a table of their own, and cannot be
	// passed to a function: TO_LOB copies them for the truth side.
	long := o.CreateTable("LNG", "ID NUMBER(4) NOT NULL, L LONG")
	longRaw := o.CreateTable("LRAW", "ID NUMBER(4) NOT NULL, LR LONG RAW")
	for i, v := range []string{"'long é€ text'", "'" + strings.Repeat("long", 900) + "'", "NULL"} {
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, %s)", long, i+1, v))
	}
	for i, v := range []string{"HEXTORAW('CAFE')", "HEXTORAW('" + strings.Repeat("AB", 1500) + "')", "NULL"} {
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, %s)", longRaw, i+1, v))
	}
	longTruth, longRawTruth := o.Table("LNG_T"), o.Table("LRAW_T")
	o.DDL("CREATE TABLE " + longTruth + " AS SELECT ID, TO_LOB(L) AS L FROM " + long)
	o.Dropping("TABLE " + longTruth + " PURGE")
	o.DDL("CREATE TABLE " + longRawTruth + " AS SELECT ID, TO_LOB(LR) AS LR FROM " + longRaw)
	o.Dropping("TABLE " + longRawTruth + " PURGE")

	dir, vars := oracleProject(t, f, o, map[string]string{
		"rt":   oraclePipeline(f, main, "rt"),
		"flt":  oraclePipeline(f, floats, "flt"),
		"lng":  oraclePipeline(f, long, "lng"),
		"lraw": oraclePipeline(f, longRaw, "lraw"),
	})
	result, err := oracleRun(t, vars, dir)
	everySucceeded(t, result, err)

	compareCells(t, f, o, main, "rt", mainHeld)
	compareCells(t, f, o, floats, "flt", floatsHeld)
	compareCells(t, f, o, longTruth, "lng", []probe{{name: "L", kind: "lob", target: "nvarchar(max)"}})
	compareCells(t, f, o, longRawTruth, "lraw", []probe{{name: "LR", kind: "blob", target: "varbinary(max)"}})

	// A local-time-zone timestamp is always at +00:00.
	for _, column := range []string{"TL", "TL0", "TL7", "TL9"} {
		if n := mssql.Int(one(t, f, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE DATEPART(tz, [%s]) <> 0", f.Table("rt"), column))); n != 0 {
			t.Errorf("%s: %d values are not at +00:00", column, n)
		}
	}
	// A CHAR(n BYTE) holding multi-byte text gains trailing spaces up to n
	// characters: Oracle padded 'é' to 10 bytes, 9 characters.
	if n := mssql.Int(one(t, f, "SELECT DATALENGTH(CH) / 2 FROM "+f.Table("rt")+" WHERE ID = 2")); n != 10 {
		t.Errorf("CH, row 2: %d characters, want 10", n)
	}
	if rows := o.Query("SELECT LENGTH(CH) FROM " + main + " WHERE ID = 2"); len(rows) != 1 || fmt.Sprint(rows[0][0]) != "9" {
		t.Errorf("Oracle's CH, row 2: %v characters, want 9", rows)
	}
}
