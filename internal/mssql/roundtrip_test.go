package mssql_test

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"

	mssqldb "github.com/microsoft/go-mssqldb"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The round trip of every mapped type (Go drivers spec #209, change 6): a
// value goes into SQL Server, comes back as the bytes the server sends,
// through go-mssqldb's raw row sink and scoot's decoders into a DuckDB
// table, and is held against two things.
//
// The recorded answers: for each column, how the server describes it on the
// wire, the DuckDB type it is staged as, and each value as DuckDB prints it.
// They were recorded from what the mssql extension staged for the same
// table, and read over by hand.
//
// What mssql_scan stages today for the same query, cell for cell and type
// for type. This half goes with the extension (change 7): delete scanned
// and its callers, and the test stands on the recorded answers.

// probe is one column of the round trip: a SQL Server type and the values
// put in it, as T-SQL expressions.
type probe struct {
	name, typ string
	values    []string
	// wire is how the server describes the column in the result of the
	// query that reads it; its name is the probe's.
	wire mssqldb.RawColumn
	// duck is the DuckDB type the column is staged as, and want each value
	// as DuckDB prints it: its text, or the hex of a BLOB.
	duck string
	want []string
	// server prints the column on the server, "{}" standing for it, for a
	// type whose values the server makes up: its answer stands for want.
	server string
	// also is another name the mapping has for the type.
	also string
	// unmapped says scoot maps the type for no target: it is decoded all
	// the same.
	unmapped bool
}

// base is the probe's type as the mapping names it: without its length,
// precision or collation.
func (p probe) base() string {
	name, _, _ := strings.Cut(p.typ, "(")
	name, _, _ = strings.Cut(name, " ")
	return name
}

const (
	sizeMax = 0xffff
	// A lone half of a surrogate pair, which SQL Server stores, as it lands.
	halfPair = "\uFFFD"
)

var (
	longText  = strings.Repeat("é😀", 5000)
	pairsText = "x" + strings.Repeat("😀", 40000)
	longBytes = strings.Repeat("00FF10", 40000)
)

// mapped is every type the mapping holds, as a table's nullable column, and
// datetimeoffset beside them. A char, varchar or text column is read as the
// generated SELECT reads it: cast to Unicode on the server.
var mapped = []probe{
	{name: "b", typ: "bit", values: []string{"1", "0"},
		wire: mssqldb.RawColumn{TypeID: 0x68, Size: 1}, duck: "BOOLEAN", want: []string{"true", "false"}},
	{name: "ti", typ: "tinyint", values: []string{"0", "255", "1"},
		wire: mssqldb.RawColumn{TypeID: 0x26, Size: 1}, duck: "UTINYINT", want: []string{"0", "255", "1"}},
	{name: "si", typ: "smallint", values: []string{"-32768", "32767", "0"},
		wire: mssqldb.RawColumn{TypeID: 0x26, Size: 2}, duck: "SMALLINT", want: []string{"-32768", "32767", "0"}},
	{name: "i", typ: "int", values: []string{"-2147483648", "2147483647", "0"},
		wire: mssqldb.RawColumn{TypeID: 0x26, Size: 4}, duck: "INTEGER", want: []string{"-2147483648", "2147483647", "0"}},
	{name: "bi", typ: "bigint", values: []string{"-9223372036854775808", "9223372036854775807", "0"},
		wire: mssqldb.RawColumn{TypeID: 0x26, Size: 8}, duck: "BIGINT", want: []string{"-9223372036854775808", "9223372036854775807", "0"}},

	{name: "d92", typ: "decimal(9,2)", values: []string{"-1234567.89", "0.01", "1", "0"},
		wire: mssqldb.RawColumn{TypeID: 0x6a, Size: 17, Prec: 9, Scale: 2}, duck: "DECIMAL(9,2)", want: []string{"-1234567.89", "0.01", "1.00", "0.00"}},
	{name: "d184", typ: "decimal(18,4)", values: []string{"-99999999999999.9999", "0.0001", "99999999999999.9999"},
		wire: mssqldb.RawColumn{TypeID: 0x6a, Size: 17, Prec: 18, Scale: 4}, duck: "DECIMAL(18,4)", want: []string{"-99999999999999.9999", "0.0001", "99999999999999.9999"}},
	// Either side of what 64 bits hold.
	{name: "d19", typ: "decimal(19,0)", values: []string{"-9999999999999999999", "9999999999999999999", "9223372036854775807", "9223372036854775808", "-9223372036854775808", "1"},
		wire: mssqldb.RawColumn{TypeID: 0x6a, Size: 17, Prec: 19}, duck: "DECIMAL(19,0)",
		want: []string{"-9999999999999999999", "9999999999999999999", "9223372036854775807", "9223372036854775808", "-9223372036854775808", "1"}},
	{name: "d2810", typ: "decimal(28,10)", values: []string{"-999999999999999999.9999999999", "0.0000000001", "18446744073.7095516160"},
		wire: mssqldb.RawColumn{TypeID: 0x6a, Size: 17, Prec: 28, Scale: 10}, duck: "DECIMAL(28,10)",
		want: []string{"-999999999999999999.9999999999", "0.0000000001", "18446744073.7095516160"}},
	{name: "d3810", typ: "decimal(38,10)", values: []string{"-9999999999999999999999999999.9999999999", "0.0000000001", "1"},
		wire: mssqldb.RawColumn{TypeID: 0x6a, Size: 17, Prec: 38, Scale: 10}, duck: "DECIMAL(38,10)",
		want: []string{"-9999999999999999999999999999.9999999999", "0.0000000001", "1.0000000000"}},
	// DuckDB prints a decimal that is all fraction with no zero before its point.
	{name: "d3838", typ: "decimal(38,38)", values: []string{"-0.99999999999999999999999999999999999999", "0.00000000000000000000000000000000000001", "0.5"},
		wire: mssqldb.RawColumn{TypeID: 0x6a, Size: 17, Prec: 38, Scale: 38}, duck: "DECIMAL(38,38)",
		want: []string{"-.99999999999999999999999999999999999999", ".00000000000000000000000000000000000001", ".50000000000000000000000000000000000000"}},
	{name: "d380", typ: "decimal(38,0)", values: []string{"99999999999999999999999999999999999999", "-99999999999999999999999999999999999999", "0"},
		wire: mssqldb.RawColumn{TypeID: 0x6a, Size: 17, Prec: 38}, duck: "DECIMAL(38,0)",
		want: []string{"99999999999999999999999999999999999999", "-99999999999999999999999999999999999999", "0"}},
	{name: "n50", typ: "numeric(5,0)", values: []string{"-99999", "99999", "0"},
		wire: mssqldb.RawColumn{TypeID: 0x6c, Size: 17, Prec: 5}, duck: "DECIMAL(5,0)", want: []string{"-99999", "99999", "0"}},
	{name: "m", typ: "money", values: []string{"-922337203685477.5808", "922337203685477.5807", "0.0001", "-0.0001", "0", "429496.7296", "-429496.7297"},
		wire: mssqldb.RawColumn{TypeID: 0x6e, Size: 8}, duck: "DECIMAL(19,4)",
		want: []string{"-922337203685477.5808", "922337203685477.5807", "0.0001", "-0.0001", "0.0000", "429496.7296", "-429496.7297"}},
	{name: "sm", typ: "smallmoney", values: []string{"-214748.3648", "214748.3647", "-0.0001", "0"},
		wire: mssqldb.RawColumn{TypeID: 0x6e, Size: 4}, duck: "DECIMAL(10,4)", want: []string{"-214748.3648", "214748.3647", "-0.0001", "0.0000"}},

	{name: "r", typ: "real", values: []string{"-3.4028235E38", "1.17549435E-38", "0.1", "1.5", "0", "-0E0"},
		wire: mssqldb.RawColumn{TypeID: 0x6d, Size: 4}, duck: "FLOAT", want: []string{"-3.4028235e+38", "1.1754944e-38", "0.1", "1.5", "0.0", "-0.0"}},
	{name: "fl", typ: "float", values: []string{"-1.7976931348623157E308", "2.2250738585072014E-308", "0.1", "1.5", "0", "-0E0"},
		wire: mssqldb.RawColumn{TypeID: 0x6d, Size: 8}, duck: "DOUBLE", want: []string{"-1.7976931348623157e+308", "2.2250738585072014e-308", "0.1", "1.5", "0.0", "-0.0"}},
	{name: "f24", typ: "float(24)", values: []string{"0.1", "16777217"},
		wire: mssqldb.RawColumn{TypeID: 0x6d, Size: 4}, duck: "FLOAT", want: []string{"0.1", "16777216.0"}},

	{name: "dt", typ: "date", values: []string{"'0001-01-01'", "'9999-12-31'", "'1970-01-01'", "'1582-10-10'", "'1969-12-31'"},
		wire: mssqldb.RawColumn{TypeID: 0x28, Size: 3}, duck: "DATE", want: []string{"0001-01-01", "9999-12-31", "1970-01-01", "1582-10-10", "1969-12-31"}},
	// A 300th of a second is cut to microseconds.
	{name: "dtm", typ: "datetime", values: []string{"'1753-01-01'", "'9999-12-31 23:59:59.997'", "'1899-12-31 23:59:59.997'", "'2020-01-02 03:04:05.123'", "'1900-01-01'", "'1970-01-01 00:00:00.007'"},
		wire: mssqldb.RawColumn{TypeID: 0x6f, Size: 8}, duck: "TIMESTAMP",
		want: []string{"1753-01-01 00:00:00", "9999-12-31 23:59:59.996666", "1899-12-31 23:59:59.996666", "2020-01-02 03:04:05.123333", "1900-01-01 00:00:00", "1970-01-01 00:00:00.006666"}},
	{name: "sdt", typ: "smalldatetime", values: []string{"'1900-01-01'", "'2079-06-06 23:59'", "'2020-01-02 03:04:29.998'", "'1969-12-31 23:59'"},
		wire: mssqldb.RawColumn{TypeID: 0x6f, Size: 4}, duck: "TIMESTAMP",
		want: []string{"1900-01-01 00:00:00", "2079-06-06 23:59:00", "2020-01-02 03:04:00", "1969-12-31 23:59:00"}},
	{name: "dt0", typ: "datetime2(0)", values: []string{"'0001-01-01'", "'9999-12-31 23:59:59'", "'1969-12-31 23:59:59'"},
		wire: mssqldb.RawColumn{TypeID: 0x2a, Size: 6}, duck: "TIMESTAMP",
		want: []string{"0001-01-01 00:00:00", "9999-12-31 23:59:59", "1969-12-31 23:59:59"}},
	{name: "dt3", typ: "datetime2(3)", values: []string{"'0001-01-01 00:00:00.001'", "'2020-01-02 03:04:05.123'", "'1969-12-31 23:59:59.999'"},
		wire: mssqldb.RawColumn{TypeID: 0x2a, Size: 7, Scale: 3}, duck: "TIMESTAMP",
		want: []string{"0001-01-01 00:00:00.001", "2020-01-02 03:04:05.123", "1969-12-31 23:59:59.999"}},
	{name: "dt6", typ: "datetime2(6)", values: []string{"'0001-01-01 00:00:00.000001'", "'2020-01-02 03:04:05.123456'", "'9999-12-31 23:59:59.999999'"},
		wire: mssqldb.RawColumn{TypeID: 0x2a, Size: 8, Scale: 6}, duck: "TIMESTAMP",
		want: []string{"0001-01-01 00:00:00.000001", "2020-01-02 03:04:05.123456", "9999-12-31 23:59:59.999999"}},
	// A seventh digit is cut.
	{name: "dt7", typ: "datetime2(7)", values: []string{"'9999-12-31 23:59:59.9999999'", "'2020-01-02 03:04:05.1234565'", "'1969-12-31 23:59:59.9999999'", "'0001-01-01 00:00:00.0000009'"},
		wire: mssqldb.RawColumn{TypeID: 0x2a, Size: 8, Scale: 7}, duck: "TIMESTAMP",
		want: []string{"9999-12-31 23:59:59.999999", "2020-01-02 03:04:05.123456", "1969-12-31 23:59:59.999999", "0001-01-01 00:00:00"}},
	{name: "t0", typ: "time(0)", values: []string{"'23:59:59'", "'00:00:00'", "'12:00:00'"},
		wire: mssqldb.RawColumn{TypeID: 0x29, Size: 3}, duck: "TIME", want: []string{"23:59:59", "00:00:00", "12:00:00"}},
	{name: "t3", typ: "time(3)", values: []string{"'23:59:59.999'", "'00:00:00.001'", "'12:00:00.5'"},
		wire: mssqldb.RawColumn{TypeID: 0x29, Size: 4, Scale: 3}, duck: "TIME", want: []string{"23:59:59.999", "00:00:00.001", "12:00:00.5"}},
	{name: "t6", typ: "time(6)", values: []string{"'23:59:59.999999'", "'00:00:00.000001'"},
		wire: mssqldb.RawColumn{TypeID: 0x29, Size: 5, Scale: 6}, duck: "TIME", want: []string{"23:59:59.999999", "00:00:00.000001"}},
	{name: "t7", typ: "time(7)", values: []string{"'23:59:59.9999999'", "'00:00:00.0000005'", "'12:34:56.1234567'"},
		wire: mssqldb.RawColumn{TypeID: 0x29, Size: 5, Scale: 7}, duck: "TIME", want: []string{"23:59:59.999999", "00:00:00", "12:34:56.123456"}},
	// The instant, which DuckDB prints here at +00:00.
	{name: "dto7", typ: "datetimeoffset(7)", unmapped: true,
		values: []string{"'9999-12-31 23:59:59.9999999 +00:00'", "'0001-01-01 00:00:00 +00:00'", "'1969-12-31 23:59:59.9999999 +01:00'", "'2020-01-02 03:04:05.1234567 -05:30'"},
		wire:   mssqldb.RawColumn{TypeID: 0x2b, Size: 10, Scale: 7}, duck: "TIMESTAMP WITH TIME ZONE",
		want: []string{"9999-12-31 23:59:59.999999+00", "0001-01-01 00:00:00+00", "1969-12-31 22:59:59.999999+00", "2020-01-02 08:34:05.123456+00"}},
	{name: "dto0", typ: "datetimeoffset(0)", unmapped: true,
		values: []string{"'2020-01-02 03:04:05 -05:30'", "'2020-06-01 12:00:00 +14:00'", "'0001-01-02 00:00:00 +14:00'"},
		wire:   mssqldb.RawColumn{TypeID: 0x2b, Size: 8}, duck: "TIMESTAMP WITH TIME ZONE",
		want: []string{"2020-01-02 08:34:05+00", "2020-05-31 22:00:00+00", "0001-01-01 10:00:00+00"}},

	{name: "u", typ: "uniqueidentifier", values: []string{"'00112233-4455-6677-8899-aabbccddeeff'", "'00000000-0000-0000-0000-000000000000'", "'FFFFFFFF-FFFF-FFFF-FFFF-FFFFFFFFFFFF'"},
		wire: mssqldb.RawColumn{TypeID: 0x24, Size: 16}, duck: "UUID",
		want: []string{"00112233-4455-6677-8899-aabbccddeeff", "00000000-0000-0000-0000-000000000000", "ffffffff-ffff-ffff-ffff-ffffffffffff"}},

	// The spaces that fill a fixed length are not the value's, and no other
	// white space is taken off.
	{name: "nc", typ: "nchar(5)", values: []string{"N'ab'", "N''", "N'12345'", "N'é€😀'", "N' a' + NCHAR(9)", "NCHAR(0x3000)"},
		wire: mssqldb.RawColumn{TypeID: 0xef, Size: 10}, duck: "VARCHAR", want: []string{"ab", "", "12345", "é€😀", " a\t", "\u3000"}},
	{name: "nv", typ: "nvarchar(50)", values: []string{"N'hé € 😀'", "N''", "NCHAR(0xD83D) + N'x'", "N' spaces '", "N'it''s'", "N'x' + NCHAR(0xDE00)"},
		wire: mssqldb.RawColumn{TypeID: 0xe7, Size: 100}, duck: "VARCHAR", want: []string{"hé € 😀", "", halfPair + "x", " spaces ", "it's", "x" + halfPair}},
	// The first value is short enough to be decoded in the decoder's own
	// room, and the second is not; its pairs lie across the pieces it is
	// decoded in.
	{name: "nvm", typ: "nvarchar(max)", values: []string{"REPLICATE(CAST(N'é😀' AS nvarchar(max)), 5000)", "N'x' + REPLICATE(CAST(N'😀' AS nvarchar(max)), 40000)", "N''", "NCHAR(0xD83D)"},
		wire: mssqldb.RawColumn{TypeID: 0xe7, Size: sizeMax}, duck: "VARCHAR", want: []string{longText, pairsText, "", halfPair}},
	{name: "nt", typ: "ntext", values: []string{"N'old € 😀'", "N''", "REPLICATE(CAST(N'é😀' AS nvarchar(max)), 5000)"},
		wire: mssqldb.RawColumn{TypeID: 0x63, Size: 0x7ffffffe}, duck: "VARCHAR", want: []string{"old € 😀", "", longText}},
	// The server writes a document out its own way.
	{name: "x", typ: "xml", values: []string{`N'<a b="1">t &amp; é</a>'`, "N''", `N'<?xml version="1.0" encoding="utf-16"?><r>  <e/>😀</r>'`},
		wire: mssqldb.RawColumn{TypeID: 0xf1}, duck: "VARCHAR", want: []string{`<a b="1">t &amp; é</a>`, "", "<r><e/>😀</r>"}},

	// Cast to nchar, nvarchar and nvarchar(max) by the generated SELECT.
	{name: "c", typ: "char(10)", values: []string{"'ab'", "'café €'", "''"},
		wire: mssqldb.RawColumn{TypeID: 0xef, Size: 20}, duck: "VARCHAR", want: []string{"ab", "café €", ""}},
	{name: "vc", typ: "varchar(20)", values: []string{"'hé €'", "''", "'it''s'"},
		wire: mssqldb.RawColumn{TypeID: 0xe7, Size: 40}, duck: "VARCHAR", want: []string{"hé €", "", "it's"}},
	{name: "vcm", typ: "varchar(max)", values: []string{"REPLICATE(CAST('é!' AS varchar(max)), 5000)", "''"},
		wire: mssqldb.RawColumn{TypeID: 0xe7, Size: sizeMax}, duck: "VARCHAR", want: []string{strings.Repeat("é!", 5000), ""}},
	{name: "tx", typ: "text", values: []string{"'old é'", "''", "REPLICATE(CAST('é!' AS varchar(max)), 5000)"},
		wire: mssqldb.RawColumn{TypeID: 0xe7, Size: sizeMax}, duck: "VARCHAR", want: []string{"old é", "", strings.Repeat("é!", 5000)}},

	{name: "bin", typ: "binary(4)", values: []string{"0x01", "0xFFFFFFFF", "0x"},
		wire: mssqldb.RawColumn{TypeID: 0xad, Size: 4}, duck: "BLOB", want: []string{"01000000", "FFFFFFFF", "00000000"}},
	{name: "vb", typ: "varbinary(10)", values: []string{"0x00FF", "0x", "0x00"},
		wire: mssqldb.RawColumn{TypeID: 0xa5, Size: 10}, duck: "BLOB", want: []string{"00FF", "", "00"}},
	{name: "vbm", typ: "varbinary(max)", values: []string{"0xCAFE", "0x", "CAST(REPLICATE(CAST(0x00FF10 AS varbinary(max)), 40000) AS varbinary(max))"},
		wire: mssqldb.RawColumn{TypeID: 0xa5, Size: sizeMax}, duck: "BLOB", want: []string{"CAFE", "", longBytes}},
	{name: "img", typ: "image", values: []string{"0x0102", "0x", "CAST(REPLICATE(CAST(0x00FF10 AS varbinary(max)), 40000) AS varbinary(max))"},
		wire: mssqldb.RawColumn{TypeID: 0x22, Size: 0x7fffffff}, duck: "BLOB", want: []string{"0102", "", longBytes}},
	// The server numbers the rows: it is held against the server's own print.
	{name: "rv", typ: "rowversion", also: "timestamp", server: "CONVERT(varchar(16), CAST({} AS binary(8)), 2)",
		wire: mssqldb.RawColumn{TypeID: 0xad, Size: 8}, duck: "BLOB"},
}

// neverNull is the types the server sends under a token of their own in a
// column that is never NULL.
var neverNull = []probe{
	{name: "b", typ: "bit", values: []string{"1", "0"},
		wire: mssqldb.RawColumn{TypeID: 0x32, Size: 1}, duck: "BOOLEAN", want: []string{"true", "false"}},
	{name: "ti", typ: "tinyint", values: []string{"255", "0"},
		wire: mssqldb.RawColumn{TypeID: 0x30, Size: 1}, duck: "UTINYINT", want: []string{"255", "0"}},
	{name: "si", typ: "smallint", values: []string{"-32768", "32767"},
		wire: mssqldb.RawColumn{TypeID: 0x34, Size: 2}, duck: "SMALLINT", want: []string{"-32768", "32767"}},
	{name: "i", typ: "int", values: []string{"-2147483648", "2147483647"},
		wire: mssqldb.RawColumn{TypeID: 0x38, Size: 4}, duck: "INTEGER", want: []string{"-2147483648", "2147483647"}},
	{name: "bi", typ: "bigint", values: []string{"-9223372036854775808", "9223372036854775807"},
		wire: mssqldb.RawColumn{TypeID: 0x7f, Size: 8}, duck: "BIGINT", want: []string{"-9223372036854775808", "9223372036854775807"}},
	{name: "m", typ: "money", values: []string{"-922337203685477.5808", "922337203685477.5807"},
		wire: mssqldb.RawColumn{TypeID: 0x3c, Size: 8}, duck: "DECIMAL(19,4)", want: []string{"-922337203685477.5808", "922337203685477.5807"}},
	{name: "sm", typ: "smallmoney", values: []string{"-214748.3648", "214748.3647"},
		wire: mssqldb.RawColumn{TypeID: 0x7a, Size: 4}, duck: "DECIMAL(10,4)", want: []string{"-214748.3648", "214748.3647"}},
	{name: "r", typ: "real", values: []string{"-3.4028235E38", "0.1"},
		wire: mssqldb.RawColumn{TypeID: 0x3b, Size: 4}, duck: "FLOAT", want: []string{"-3.4028235e+38", "0.1"}},
	{name: "fl", typ: "float", values: []string{"-1.7976931348623157E308", "0.1"},
		wire: mssqldb.RawColumn{TypeID: 0x3e, Size: 8}, duck: "DOUBLE", want: []string{"-1.7976931348623157e+308", "0.1"}},
	{name: "dtm", typ: "datetime", values: []string{"'1753-01-01'", "'9999-12-31 23:59:59.997'"},
		wire: mssqldb.RawColumn{TypeID: 0x3d, Size: 8}, duck: "TIMESTAMP", want: []string{"1753-01-01 00:00:00", "9999-12-31 23:59:59.996666"}},
	{name: "sdt", typ: "smalldatetime", values: []string{"'1900-01-01'", "'2079-06-06 23:59'"},
		wire: mssqldb.RawColumn{TypeID: 0x3a, Size: 4}, duck: "TIMESTAMP", want: []string{"1900-01-01 00:00:00", "2079-06-06 23:59:00"}},
	{name: "u", typ: "uniqueidentifier", values: []string{"'00112233-4455-6677-8899-aabbccddeeff'", "'00000000-0000-0000-0000-000000000000'"},
		wire: mssqldb.RawColumn{TypeID: 0x24, Size: 16}, duck: "UUID", want: []string{"00112233-4455-6677-8899-aabbccddeeff", "00000000-0000-0000-0000-000000000000"}},
	{name: "rv", typ: "rowversion", also: "timestamp", server: "CONVERT(varchar(16), CAST({} AS binary(8)), 2)",
		wire: mssqldb.RawColumn{TypeID: 0xad, Size: 8}, duck: "BLOB"},
}

// utf8Strings is char and varchar in a _UTF8 collation, which a query
// selects as they are. SQL Server 2019 has the first such collations, and
// sends both as nvarchar to a client that has not said it reads UTF-8,
// which go-mssqldb does not say: a char filled with spaces to its length in
// bytes, which are not the value's.
var utf8Strings = []probe{
	{name: "c", typ: "char(8) COLLATE " + utf8Collation, values: []string{"N'ab'", "N'é€'", "N''"},
		wire: mssqldb.RawColumn{TypeID: 0xe7, Size: 16}, duck: "VARCHAR", want: []string{"ab", "é€", ""}},
	{name: "vc", typ: "varchar(20) COLLATE " + utf8Collation, values: []string{"N'hé € 😀'", "N''", "N'it''s '"},
		wire: mssqldb.RawColumn{TypeID: 0xe7, Size: 40}, duck: "VARCHAR", want: []string{"hé € 😀", "", "it's "}},
	{name: "vcm", typ: "varchar(max) COLLATE " + utf8Collation, values: []string{"REPLICATE(CAST(N'é😀' AS nvarchar(max)), 5000)", "N''"},
		wire: mssqldb.RawColumn{TypeID: 0xe7, Size: sizeMax}, duck: "VARCHAR", want: []string{longText, ""}},
}

const utf8Collation = "Latin1_General_100_CI_AS_SC_UTF8"

func fill(template, name string) string { return strings.ReplaceAll(template, "{}", name) }

// instance is one SQL Server the round trip reads: the test's own schema on
// it, a go-mssqldb connection for the decoders, and scoot's own access for
// what mssql_scan stages.
type instance struct {
	t      *testing.T
	schema string
	exec   func(tsql string)
	query  func(tsql string) [][]any
	conn   *sql.Conn
	db     *duck.DB
	// scan is the instance attached to db by the mssql extension.
	scan *mssql.Server
	// char is what the reader of a query tells the decoder of its columns.
	char []bool
	// cfg is how to reach the instance, for a session of scoot's own.
	cfg mssql.Config
}

// both runs a round trip on SQL Server 2019 and on SQL Server 2017.
func both(t *testing.T, run func(t *testing.T, s *instance)) {
	for _, name := range []string{"SQL Server 2019", "SQL Server 2017"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			s := &instance{t: t, schema: f.Schema, exec: f.Exec, query: f.Query}
			cfg, _ := testdb.MSSQL(testdb.Database())
			if name == "SQL Server 2017" {
				old := f.SQLServer2017()
				s.exec, s.query, s.conn = old.Exec, old.Query, old.Conn()
				cfg, _ = testdb.MSSQL2017(testdb.Database())
			} else {
				s.conn = f.Conn()
			}
			s.db, s.scan = scanned(t, cfg)
			s.cfg = cfg
			run(t, s)
		})
	}
}

// scanned opens a DuckDB with the mssql extension and attaches an instance
// to it: what the decoders are held against until the extension goes.
func scanned(t *testing.T, cfg mssql.Config) (*duck.DB, *mssql.Server) {
	t.Helper()
	ctx := context.Background()
	dir, _ := testdb.ExtensionDir()
	ext, ok := engine.LockedExtension("mssql")
	if !ok {
		t.Fatal("the mssql extension is not in the lock")
	}
	db, err := duck.Open(ctx, duck.Options{ExtensionDir: dir, Extensions: []engine.Extension{ext}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	srv, err := mssql.Connect(ctx, db, "scanned", cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	return db, srv
}

// build makes a table of the probes and fills it: row i holds each probe's
// i-th value, or its first past its last where the column takes no NULL,
// and a last row holds NULLs alone where the columns take them.
func (s *instance) build(name string, probes []probe, nullable bool) (object source.SQLServerObject, rows int) {
	s.t.Helper()
	null := " NULL"
	if !nullable {
		null = " NOT NULL"
	}
	columns := []string{"id int NOT NULL"}
	var names []string
	for _, p := range probes {
		columns = append(columns, p.name+" "+p.typ+null)
		if p.server == "" {
			names = append(names, p.name)
		}
		rows = max(rows, len(p.values))
	}
	if nullable {
		rows++
	}
	table := "[" + s.schema + "].[" + name + "]"
	s.exec("CREATE TABLE " + table + " (" + strings.Join(columns, ", ") + ")")
	for i := 0; i < rows; i++ {
		values := []string{fmt.Sprint(i)}
		for _, p := range probes {
			switch {
			case p.server != "":
			case i < len(p.values):
				values = append(values, p.values[i])
			case nullable:
				values = append(values, "NULL")
			default:
				values = append(values, p.values[0])
			}
		}
		s.exec("INSERT INTO " + table + " (id, " + strings.Join(names, ", ") + ") VALUES (" + strings.Join(values, ", ") + ")")
	}
	object, err := source.ParseSQLServerObject(table)
	if err != nil {
		s.t.Fatal(err)
	}
	return object, rows
}

// described keeps the columns the server described on their way to a sink.
type described struct {
	mssqldb.RawRowSink
	cols []mssqldb.RawColumn
}

func (d *described) RawColumns(cols []mssqldb.RawColumn) error {
	d.cols = append([]mssqldb.RawColumn(nil), cols...)
	return d.RawRowSink.RawColumns(cols)
}

// read decodes a query's rows into the table "decoded" of the instance's
// DuckDB, and gives the columns as the server described them.
func (s *instance) read(query string) ([]mssqldb.RawColumn, error) {
	s.t.Helper()
	var d *described
	_, err := landIn(s.db, decodedTable, &mssql.Decoder{Char: s.char}, func(sink mssqldb.RawRowSink) error {
		d = &described{RawRowSink: sink}
		return readRaw(context.Background(), s.conn, d, query)
	})
	if d == nil {
		return nil, err
	}
	return d.cols, err
}

// brief is a value short enough for a failure's message.
func brief(v string) string {
	if len(v) > 120 {
		return fmt.Sprintf("%s… (%d bytes)", v[:120], len(v))
	}
	return v
}

// printed prints a column of the given DuckDB type as the recorded answers
// hold it.
func printed(name, duckType string) string {
	if duckType == "BLOB" {
		return "hex(" + name + ")"
	}
	return "CAST(" + name + " AS VARCHAR)"
}

// extensionsOwn is the names the mssql extension gives the type of a string
// with a declared length: each is a VARCHAR.
var extensionsOwn = regexp.MustCompile(`MSSQL_N?VARCHAR\(\d+\)`)

// compare reads the probes' columns through a query and holds what lands
// against the recorded answers, then against what mssql_scan stages for the
// same query.
func (s *instance) compare(query string, probes []probe, rows int, nullable bool) {
	s.t.Helper()
	ctx := context.Background()
	// DuckDB prints an instant in the session's zone.
	if _, err := s.db.ExecContext(ctx, "SET GLOBAL TimeZone = 'UTC'"); err != nil {
		s.t.Fatal(err)
	}
	cols, err := s.read(query)
	if err != nil {
		s.t.Fatalf("%s\n%v", query, err)
	}

	// The recorded answers.
	wantCols := []mssqldb.RawColumn{{Name: "id", TypeID: 0x38, Size: 4}}
	wantTypes := []string{"id INTEGER"}
	for _, p := range probes {
		wire := p.wire
		wire.Name = p.name
		wantCols = append(wantCols, wire)
		wantTypes = append(wantTypes, p.name+" "+p.duck)
	}
	if !reflect.DeepEqual(cols, wantCols) {
		for i := range min(len(cols), len(wantCols)) {
			if cols[i] != wantCols[i] {
				s.t.Errorf("the server describes column %+v, and the recorded answer is %+v", cols[i], wantCols[i])
			}
		}
		if len(cols) != len(wantCols) {
			s.t.Errorf("the server describes %d columns, want %d", len(cols), len(wantCols))
		}
	}
	same(s.t, "types", typesOf(s.t, s.db, decodedTable), wantTypes)
	same(s.t, "rows", textOf(s.t, s.db, "SELECT count(*), count(DISTINCT id) FROM "+decodedTable), []string{fmt.Sprintf("%d | %d", rows, rows)})
	for _, p := range probes {
		want := make([]string, rows)
		if p.server != "" {
			for i, row := range s.query(fmt.Sprintf("SELECT %s FROM (%s) AS q ORDER BY id", fill(p.server, p.name), query)) {
				want[i] = mssql.String(row[0])
			}
		} else {
			for i := range want {
				switch {
				case i < len(p.want):
					want[i] = p.want[i]
				case nullable:
					want[i] = "NULL"
				default:
					want[i] = p.want[0]
				}
			}
		}
		got := textOf(s.t, s.db, "SELECT "+printed(p.name, p.duck)+" FROM "+decodedTable+" ORDER BY id")
		for i := range min(len(got), len(want)) {
			if got[i] != want[i] {
				s.t.Errorf("%s (%s), row %d: decoded %q, and the recorded answer is %q", p.name, p.typ, i, brief(got[i]), brief(want[i]))
			}
		}
	}

	// What mssql_scan stages today.
	const scannedTable = "scanned"
	if _, err := s.scan.StageByScan(ctx, scannedTable, query); err != nil {
		s.t.Fatalf("mssql_scan of %s\n%v", query, err)
	}
	s.against(decodedTable, scannedTable, probes, rows)

	// The read itself: a session of scoot's own stages the query, and what
	// lands is held against mssql_scan's too.
	const readTable = "read_by_session"
	session, err := mssql.OpenSession(ctx, s.db, s.cfg)
	if err != nil {
		s.t.Fatal(err)
	}
	defer session.Close()
	n, err := session.Stage(ctx, readTable, query, s.char)
	if err != nil || n != int64(rows) {
		s.t.Fatalf("the session staged %d rows, %v; want %d", n, err, rows)
	}
	s.against(readTable, scannedTable, probes, rows)
}

// against holds a table of decoded rows to the one mssql_scan staged: type
// for type and cell for cell.
func (s *instance) against(decoded, scannedTable string, probes []probe, rows int) {
	s.t.Helper()
	scannedTypes := typesOf(s.t, s.db, scannedTable)
	for i, typ := range scannedTypes {
		scannedTypes[i] = extensionsOwn.ReplaceAllString(typ, "VARCHAR")
	}
	same(s.t, decoded+": types against mssql_scan's", typesOf(s.t, s.db, decoded), scannedTypes)
	same(s.t, decoded+": rows against mssql_scan's", textOf(s.t, s.db, "SELECT count(*) FROM "+decoded+" FULL JOIN "+scannedTable+" USING (id)"), []string{fmt.Sprint(rows)})
	for _, p := range probes {
		d, m := "d."+p.name, "m."+p.name
		for _, differs := range textOf(s.t, s.db, fmt.Sprintf(
			`SELECT concat_ws(' | ', id, left(coalesce(%[3]s, 'NULL'), 120), left(coalesce(%[4]s, 'NULL'), 120)) FROM %[5]s d FULL JOIN %[6]s m USING (id)
			 WHERE %[1]s IS DISTINCT FROM %[2]s OR %[3]s IS DISTINCT FROM %[4]s ORDER BY id`,
			d, m, printed(d, p.duck), printed(m, p.duck), decoded, scannedTable)) {
			s.t.Errorf("%s, %s (%s): row, decoded, mssql_scan's: %s", decoded, p.name, p.typ, differs)
		}
	}
}

func TestRoundTripOfEveryMappedType(t *testing.T) {
	t.Parallel()
	both(t, func(t *testing.T, s *instance) {
		object, rows := s.build("every", mapped, true)
		columns, err := mssql.Columns(context.Background(), s.scan, object)
		if err != nil {
			t.Fatal(err)
		}
		// As a table pipeline reads it: through the generated SELECT.
		s.compare(source.SQLServerSelect(object, columns), mapped, rows, true)
	})
}

// A column that is never NULL arrives under another type token.
func TestRoundTripOfColumnsThatAreNeverNull(t *testing.T) {
	t.Parallel()
	both(t, func(t *testing.T, s *instance) {
		object, rows := s.build("never_null", neverNull, false)
		columns, err := mssql.Columns(context.Background(), s.scan, object)
		if err != nil {
			t.Fatal(err)
		}
		s.compare(source.SQLServerSelect(object, columns), neverNull, rows, false)
	})
}

// A query is sent as written, and is let run with a char or varchar column
// only in a _UTF8 collation.
func TestRoundTripOfAQuerysUTF8Strings(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	cfg, _ := testdb.MSSQL(testdb.Database())
	s := &instance{t: t, schema: f.Schema, exec: f.Exec, query: f.Query, conn: f.Conn()}
	s.db, s.scan = scanned(t, cfg)
	s.cfg = cfg
	object, rows := s.build("utf8", utf8Strings, true)
	// The reader knows a query's columns from the server's description of
	// it: id is not a char, and c is.
	s.char = []bool{false, true}
	s.compare("SELECT id, c, vc, vcm FROM "+object.Quoted(), utf8Strings, rows, true)
}
