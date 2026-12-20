package main

import "fmt"

// probe is one column of a probe table. values are Oracle SQL expressions:
// row i+1 holds values[i] and every later row NULL.
type probe struct {
	name, typ string
	values    []string
	// since is the first Oracle major version that has the type.
	since int
}

type tableSpec struct {
	name   string
	probes []probe
}

const bigCLOB = "TO_CLOB('a😀') || RPAD(TO_CLOB('é'), 20000, TO_CLOB('ab€é')) || TO_CLOB('end')"

// mainProbes are the cells of internal/engine/local/oracle_roundtrip_test.go,
// which are those of the spikes type-round-trip and
// generated-query-round-trip, with the UNISTR cells added: a literal with an
// emoji does not survive a statement sent to a database whose character set
// has none.
var mainProbes = []probe{
	{name: "VC_B", typ: "VARCHAR2(20 BYTE)", values: []string{"'a'", "'é€😀'", "RPAD('x', 20, 'x')", "' sp '", "'t' || CHR(9) || 'n' || CHR(10)"}},
	{name: "VC_C", typ: "VARCHAR2(5 CHAR)", values: []string{"'ééééé'", "'€€€€€'", "'a😀'"}},
	{name: "VC_4K", typ: "VARCHAR2(4000 BYTE)", values: []string{"RPAD('x', 4000, 'x')", "RPAD('é', 4000, 'é')"}},
	{name: "NVC", typ: "NVARCHAR2(10)", values: []string{"N'Ωé€'", "RPAD(N'€', 10, N'€')", "N'a😀'", `UNISTR('a\D83D\DE00\03A9')`}},
	{name: "CH", typ: "CHAR(10 BYTE)", values: []string{"'a'", "'é'", "RPAD('x', 10, 'x')"}},
	{name: "CH_C", typ: "CHAR(5 CHAR)", values: []string{"'€'", "'abcde'"}},
	{name: "NCH", typ: "NCHAR(5)", values: []string{"N'ab'", "N'Ωé€€€'", `UNISTR('\D83D\DE00')`}},
	{name: "CL", typ: "CLOB", values: []string{"TO_CLOB('short é')", bigCLOB}},
	{name: "NCL", typ: "NCLOB", values: []string{"TO_NCLOB(N'Ω€')", "TO_NCLOB(RPAD(N'Ω', 3000, N'€é'))"}},
	{name: "XML", typ: "XMLTYPE", values: []string{`XMLTYPE('<a x="1">é &amp; €</a>')`, "XMLTYPE('<r><b/>  <c>1</c></r>')"}},
	{name: "JS", typ: "JSON", since: 21, values: []string{`JSON('{"a":1,"b":[1,2.50,"é"]}')`, "JSON('[]')", `JSON('{"big":12345678901234567890.123}')`}},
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
	{name: "N", typ: "NUMBER", values: []string{"1.5", "0.00000000005", "-0.00000000005", "1234567890123456789012345678.12345678915", "1/3", "-42",
		"0.00000000015", "0.00000000025", "-0.00000000015", "0", "9999999999999999999999999999.99999999994"}},
	{name: "BF", typ: "BINARY_FLOAT", values: []string{"1.1f", "3.40282347E+38f", "1.40129846E-45f", "-0f", "-1.17549435E-38f",
		"BINARY_FLOAT_NAN", "BINARY_FLOAT_INFINITY", "-BINARY_FLOAT_INFINITY"}},
	{name: "BD", typ: "BINARY_DOUBLE", values: []string{"1.1d", "1.7976931348623157E+308d", "2.2250738585072014E-308d", "4.9E-324d", "-0d", "0.1d",
		"BINARY_DOUBLE_NAN", "BINARY_DOUBLE_INFINITY", "-BINARY_DOUBLE_INFINITY"}},
	{name: "D", typ: "DATE", values: []string{
		"TO_DATE('2020-02-29 12:34:56', 'YYYY-MM-DD HH24:MI:SS')", "TO_DATE('9999-12-31 23:59:59', 'YYYY-MM-DD HH24:MI:SS')",
		"TO_DATE('1582-10-15', 'YYYY-MM-DD')", "TO_DATE('1753-01-01', 'YYYY-MM-DD')",
		"TO_DATE('0001-01-01 13:14:15', 'YYYY-MM-DD HH24:MI:SS')", "TO_DATE('1582-10-04 23:59:59', 'YYYY-MM-DD HH24:MI:SS')"}},
	{name: "T0", typ: "TIMESTAMP(0)", values: []string{"TIMESTAMP '9999-12-31 23:59:59'", "TIMESTAMP '2020-01-01 00:00:00'", "TIMESTAMP '0100-03-01 00:00:00'"}},
	{name: "T3", typ: "TIMESTAMP(3)", values: []string{"TIMESTAMP '2020-01-01 12:00:00.999'", "TIMESTAMP '1600-02-29 00:00:00.001'", "TIMESTAMP '1000-01-01 00:00:00.001'"}},
	{name: "T6", typ: "TIMESTAMP(6)", values: []string{
		"TIMESTAMP '9999-12-31 23:59:59.999999'", "TIMESTAMP '1582-10-15 00:00:00.000001'", "TIMESTAMP '2020-06-15 01:02:03.123456'",
		"TIMESTAMP '0001-01-01 00:00:00.000001'", "TIMESTAMP '1500-03-01 12:00:00.999999'", "TIMESTAMP '0400-02-29 00:00:00'",
		"TIMESTAMP '1969-12-31 23:59:59.999999'"}},
	{name: "T7", typ: "TIMESTAMP(7)", values: []string{
		"TIMESTAMP '2020-06-15 01:02:03.1234567'", "TIMESTAMP '9999-12-31 23:59:59.9999999'", "TIMESTAMP '0001-01-01 00:00:00.0000001'",
		"TIMESTAMP '1500-03-01 00:00:00.1234567'", "TIMESTAMP '2020-06-15 01:02:03.9999999'", "TIMESTAMP '1969-12-31 23:59:59.9999999'"}},
	{name: "T9", typ: "TIMESTAMP(9)", values: []string{
		"TIMESTAMP '2020-06-15 01:02:03.123456789'", "TIMESTAMP '9999-12-31 23:59:59.999999999'", "TIMESTAMP '0001-01-01 00:00:00'",
		"TIMESTAMP '1582-10-04 23:59:59.999999999'", "TIMESTAMP '2020-06-15 01:02:03.000000050'", "TIMESTAMP '1969-12-31 23:59:59.999999999'",
		"TIMESTAMP '1600-01-01 00:00:00.000000999'"}},
	{name: "TL", typ: "TIMESTAMP(6) WITH LOCAL TIME ZONE", values: []string{
		"TIMESTAMP '2020-01-02 03:04:05.123456 +05:00'", "TIMESTAMP '9999-12-31 23:59:59.999999 +00:00'",
		"TIMESTAMP '1582-10-15 00:00:00 +00:00'", "TIMESTAMP '1753-01-01 12:00:00 -08:00'",
		"TIMESTAMP '0001-01-01 00:00:00 +00:00'", "TIMESTAMP '1500-03-01 12:00:00.999999 +00:00'", "TIMESTAMP '1000-01-01 03:00:00 +05:00'"}},
	{name: "TL0", typ: "TIMESTAMP(0) WITH LOCAL TIME ZONE", values: []string{"TIMESTAMP '2020-01-02 03:04:05 -11:00'"}},
	{name: "TL7", typ: "TIMESTAMP(7) WITH LOCAL TIME ZONE", values: []string{
		"FROM_TZ(TIMESTAMP '2020-06-15 01:02:03.1234567', '+00:00')", "FROM_TZ(TIMESTAMP '9999-12-31 23:59:59.9999999', '+00:00')",
		"FROM_TZ(TIMESTAMP '1500-03-01 00:00:00.1234567', '+00:00')", "FROM_TZ(TIMESTAMP '0001-01-01 00:00:00', '+00:00')"}},
	{name: "TL9", typ: "TIMESTAMP(9) WITH LOCAL TIME ZONE", values: []string{
		"FROM_TZ(TIMESTAMP '2020-06-15 01:02:03.123456789', '+00:00')", "FROM_TZ(TIMESTAMP '9999-12-31 23:59:59.999999999', '+00:00')",
		"FROM_TZ(TIMESTAMP '1500-03-01 00:00:00.123456789', '+00:00')", "TIMESTAMP '2020-01-02 03:04:05.999999999 +05:00'"}},
	{name: "BL", typ: "BLOB", values: []string{
		"HEXTORAW('00FF')", "TO_BLOB(HEXTORAW(RPAD('DEADBEEF', 4000, '0123456789ABCDEF')))", "EMPTY_BLOB()"}},
	{name: "R", typ: "RAW(16)", values: []string{"HEXTORAW('00112233445566778899AABBCCDDEEFF')", "HEXTORAW('00')"}},
	{name: "RID", typ: "ROWID"}, // filled from each row's own ROWID
	{name: "B", typ: "BOOLEAN", values: []string{"TRUE", "FALSE"}, since: 23},
}

var floatValues = []string{"1.5", "1/3", "-1E125", "1E-130", "0.1", "3.14159265358979323846264338327950288", "12345678901234567890123456789", "0", "-0.5"}

var floatProbes = []probe{
	{name: "F", typ: "FLOAT", values: floatValues},
	{name: "F1", typ: "FLOAT(1)", values: floatValues},
	{name: "F10", typ: "FLOAT(10)", values: floatValues},
	{name: "F38", typ: "FLOAT(38)", values: floatValues},
	{name: "F39", typ: "FLOAT(39)", values: floatValues},
	{name: "F126", typ: "FLOAT(126)", values: floatValues},
}

// Empty LOBs, which go-ora was read as perhaps returning as NULL.
var emptyProbes = []probe{
	{name: "BL", typ: "BLOB", values: []string{"EMPTY_BLOB()", "HEXTORAW('00')"}},
	{name: "CL", typ: "CLOB", values: []string{"EMPTY_CLOB()", "TO_CLOB('x')"}},
	{name: "NCL", typ: "NCLOB", values: []string{"EMPTY_CLOB()", "TO_NCLOB('x')"}},
}

var longTables = []tableSpec{
	{name: "LONG", probes: []probe{{name: "L", typ: "LONG", values: []string{"'long é€ text'", "RPAD('long', 3600, 'long')"}}}},
	{name: "LRAW", probes: []probe{{name: "LR", typ: "LONG RAW", values: []string{"HEXTORAW('CAFE')", "HEXTORAW(RPAD('AB', 3000, 'AB'))"}}}},
}

// The dates of spike/oracle-early-dates that have a Gregorian label, and a
// wall-clock time that a zone with daylight saving does not have.
var earlyDates = []string{
	"0001-01-01 00:00:00", "0001-01-02 00:00:00", "0001-01-03 00:00:00", "0001-01-01 13:14:15", "0001-12-31 00:00:00",
	"0100-02-28 00:00:00", "0100-03-01 00:00:00", "0200-03-01 00:00:00", "0300-03-01 00:00:00", "0400-02-29 00:00:00",
	"1000-01-01 00:00:00", "1500-03-01 00:00:00", "1582-10-04 23:59:59", "1582-10-15 00:00:00", "1582-10-16 00:00:00",
	"1752-12-31 00:00:00", "1753-01-01 00:00:00", "1900-01-01 00:00:00", "1900-03-01 00:00:00", "1969-12-31 23:59:59",
	"2020-10-04 02:30:00", "2020-04-05 02:30:00", "2026-12-17 13:14:15", "9999-12-31 23:59:59",
}

// The twelve 29 Februaries Oracle's calendar has and the Gregorian one
// lacks, and three dates before year 1.
var unloadableDates = []string{
	"0100-02-29 00:00:00", "0200-02-29 12:34:56", "0300-02-29 00:00:00", "0500-02-29 00:00:00", "0600-02-29 00:00:00", "0700-02-29 00:00:00",
	"0900-02-29 00:00:00", "1000-02-29 00:00:00", "1100-02-29 00:00:00", "1300-02-29 00:00:00", "1400-02-29 00:00:00", "1500-02-29 23:59:59",
	"-0001-12-31 00:00:00", "-0044-03-15 12:00:00", "-4712-01-01 00:00:00",
}

func dateProbes(dates []string) []probe {
	const f = "'SYYYY-MM-DD HH24:MI:SS'"
	p := []probe{{name: "D", typ: "DATE"}, {name: "T6", typ: "TIMESTAMP(6)"}, {name: "T9", typ: "TIMESTAMP(9)"},
		{name: "TL", typ: "TIMESTAMP(6) WITH LOCAL TIME ZONE"}, {name: "TL9", typ: "TIMESTAMP(9) WITH LOCAL TIME ZONE"}}
	for _, d := range dates {
		ts := fmt.Sprintf("TO_TIMESTAMP('%s', %s)", d, f)
		p[0].values = append(p[0].values, fmt.Sprintf("TO_DATE('%s', %s)", d, f))
		p[1].values = append(p[1].values, ts)
		p[2].values = append(p[2].values, ts)
		p[3].values = append(p[3].values, "FROM_TZ("+ts+", '+00:00')")
		p[4].values = append(p[4].values, "FROM_TZ("+ts+", '+00:00')")
	}
	return p
}

// Types only a query pipeline can meet: a table with one is refused.
var queryProbes = []probe{
	{name: "TZ", typ: "TIMESTAMP(6) WITH TIME ZONE", values: []string{
		"TIMESTAMP '2020-01-02 03:04:05.123456 +05:00'", "TIMESTAMP '2020-01-02 03:04:05 -08:00'",
		"TIMESTAMP '1000-01-01 00:00:00 +00:00'", "TIMESTAMP '2020-01-02 03:04:05 +00:00'", "TIMESTAMP '2020-01-02 03:04:05.5 -03:30'"}},
	{name: "TZR", typ: "TIMESTAMP(6) WITH TIME ZONE", values: []string{"TIMESTAMP '2020-06-15 12:00:00 Europe/London'"}},
	{name: "TZ9", typ: "TIMESTAMP(9) WITH TIME ZONE", values: []string{"TIMESTAMP '2020-01-02 03:04:05.123456789 +05:30'"}},
	{name: "TZ0", typ: "TIMESTAMP(0) WITH TIME ZONE", values: []string{"TIMESTAMP '2020-01-02 03:04:05 +05:00'"}},
	{name: "IYM", typ: "INTERVAL YEAR TO MONTH", values: []string{"INTERVAL '1-2' YEAR TO MONTH", "INTERVAL '-3-11' YEAR TO MONTH"}},
	{name: "IDS", typ: "INTERVAL DAY TO SECOND", values: []string{"INTERVAL '1 02:03:04.567891' DAY TO SECOND", "INTERVAL '-1 00:00:00.000001' DAY TO SECOND"}},
	{name: "URID", typ: "UROWID"},
	{name: "N5_NEG1", typ: "NUMBER(5,-1)", values: []string{"123450", "-10"}},
	{name: "F15", typ: "FLOAT(15)", values: []string{"1.5", "1/3"}},
}

// Bytes of a one-byte character set, WE8MSWIN1252 among them: every byte
// from 0x80, of which 0x81, 0x8D, 0x8F, 0x90 and 0x9D have no character.
func codePageBytes() []tableSpec {
	p := []probe{{name: "VC", typ: "VARCHAR2(10)"}, {name: "CH", typ: "CHAR(2)"}}
	cl := []probe{{name: "CL", typ: "CLOB"}}
	for b := 0x80; b <= 0xFF; b++ {
		v := fmt.Sprintf("UTL_RAW.CAST_TO_VARCHAR2(HEXTORAW('%02X'))", b)
		p[0].values = append(p[0].values, v)
		p[1].values = append(p[1].values, v)
		cl[0].values = append(cl[0].values, "TO_CLOB("+v+")")
	}
	return []tableSpec{{name: "BYTES", probes: p}, {name: "BYTESCL", probes: cl}}
}

// Bytes that are not UTF-8, stored in a database whose character set is.
func badUTF8() []tableSpec {
	bad := []string{"C3", "FF", "C328", "EDA080", "F0", "41C341", "80"}
	p := []probe{{name: "VC", typ: "VARCHAR2(10)"}, {name: "CL", typ: "CLOB"}}
	for _, b := range bad {
		v := fmt.Sprintf("UTL_RAW.CAST_TO_VARCHAR2(HEXTORAW('%s'))", b)
		p[0].values = append(p[0].values, v)
		p[1].values = append(p[1].values, "TO_CLOB("+v+")")
	}
	return []tableSpec{{name: "BADUTF", probes: p}}
}

// Unconstrained NUMBERs at the edges of decimal(38,10): one table each, since
// a value that fails the read fails the whole statement.
var numberEdges = []tableSpec{
	{name: "NUMX1", probes: []probe{{name: "N", typ: "NUMBER", values: []string{"1E-130", "-1E-130"}}}},
	{name: "NUMX2", probes: []probe{{name: "N", typ: "NUMBER", values: []string{"12345678901234567890123456789"}}}},
	{name: "NUMX3", probes: []probe{{name: "N", typ: "NUMBER", values: []string{"1E125"}}}},
	{name: "NUMX4", probes: []probe{{name: "N", typ: "NUMBER", values: []string{"9999999999999999999999999999.99999999995"}}}},
}

// LOBs with characters outside the basic plane, written with UNISTR so they
// reach the database whatever its character set. EMOJI2 and EMOJI3 end on
// half a pair, which RPAD leaves: an unpaired surrogate stored in a LOB.
var emojiTables = []tableSpec{
	{name: "EMOJI1", probes: []probe{{name: "CL", typ: "CLOB", values: []string{`TO_CLOB(UNISTR('\D83D\DE00 emoji \D83D\DE00'))`}},
		{name: "NCL", typ: "NCLOB", values: []string{`TO_NCLOB(UNISTR('\D83D\DE00 emoji \D83D\DE00'))`}}}},
	{name: "EMOJI2", probes: []probe{{name: "CL", typ: "CLOB", values: []string{`RPAD(TO_CLOB(UNISTR('\D83D\DE00')), 9000, TO_CLOB(UNISTR('\D83D\DE00x')))`,
		`RPAD(TO_CLOB('x'), 40000, TO_CLOB(UNISTR('\D83D\DE00')))`}}}},
	{name: "EMOJI3", probes: []probe{{name: "NCL", typ: "NCLOB", values: []string{`RPAD(TO_NCLOB(UNISTR('\D83D\DE00')), 9000, TO_NCLOB(UNISTR('\D83D\DE00x')))`,
		`RPAD(TO_NCLOB('x'), 40000, TO_NCLOB(UNISTR('\D83D\DE00')))`}}}},
	// The same, each value ending on a whole pair.
	{name: "EMOJI4", probes: []probe{{name: "CL", typ: "CLOB", values: []string{`RPAD(TO_CLOB(UNISTR('\D83D\DE00')), 9000, TO_CLOB(UNISTR('\D83D\DE00')))`,
		`RPAD(TO_CLOB('x'), 40001, TO_CLOB(UNISTR('\D83D\DE00')))`}}}},
	{name: "EMOJI5", probes: []probe{{name: "NCL", typ: "NCLOB", values: []string{`RPAD(TO_NCLOB(UNISTR('\D83D\DE00')), 9000, TO_NCLOB(UNISTR('\D83D\DE00')))`,
		`RPAD(TO_NCLOB('x'), 40001, TO_NCLOB(UNISTR('\D83D\DE00')))`}}}},
}
