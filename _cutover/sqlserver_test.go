package cutover

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// cell is one column of a type matrix: its type, and its values as literals
// of its server. Row i+1 holds values[i]; the rows past them hold NULL.
type cell struct {
	name, typ string
	values    []string
	// cast is how a query has to write the column, with %s for its name;
	// empty for as it is.
	cast string
}

const (
	greek = "Greek_CI_AS"
	utf8  = "Latin1_General_100_CI_AS_SC_UTF8"
)

// sqlServerTypes is every type scoot carries from SQL Server, at its ends.
var sqlServerTypes = []cell{
	{name: "c_bit", typ: "bit", values: []string{"0", "1"}},
	{name: "c_tinyint", typ: "tinyint", values: []string{"0", "255"}},
	{name: "c_smallint", typ: "smallint", values: []string{"-32768", "32767"}},
	{name: "c_int", typ: "int", values: []string{"-2147483648", "2147483647", "0"}},
	{name: "c_bigint", typ: "bigint", values: []string{"-9223372036854775808", "9223372036854775807"}},
	{name: "c_dec1", typ: "decimal(1,0)", values: []string{"-9", "0"}},
	{name: "c_dec9_2", typ: "decimal(9,2)", values: []string{"-9999999.99", "0.01"}},
	{name: "c_dec19_4", typ: "decimal(19,4)", values: []string{"-999999999999999.9999", "0.0001"}},
	{name: "c_dec28_10", typ: "decimal(28,10)", values: []string{"999999999999999999.9999999999", "-0.0000000001"}},
	{name: "c_dec38", typ: "decimal(38,0)", values: []string{"-99999999999999999999999999999999999999", "99999999999999999999999999999999999999"}},
	{name: "c_dec38_38", typ: "decimal(38,38)", values: []string{"0.99999999999999999999999999999999999999", "-0.00000000000000000000000000000000000001"}},
	{name: "c_num18_4", typ: "numeric(18,4)", values: []string{"-99999999999999.9999", "0.0001"}},
	{name: "c_money", typ: "money", values: []string{"-922337203685477.5808", "922337203685477.5807", "0.0001"}},
	{name: "c_smallmoney", typ: "smallmoney", values: []string{"-214748.3648", "214748.3647"}},
	{name: "c_real", typ: "real", values: []string{"CAST(3.4028235E38 AS real)", "CAST(1.17549435E-38 AS real)", "CAST(1.1 AS real)", "CAST(-1.5 AS real)"}},
	{name: "c_float", typ: "float", values: []string{"1.7976931348623157E308", "2.2250738585072014E-308", "0.1", "-1.0E-300"}},
	{name: "c_date", typ: "date", values: []string{"'0001-01-01'", "'9999-12-31'", "'1582-10-04'", "'1582-10-15'"}},
	{name: "c_time0", typ: "time(0)", values: []string{"'23:59:59'"}},
	{name: "c_time3", typ: "time(3)", values: []string{"'23:59:59.999'", "'00:00:00'"}},
	{name: "c_time7", typ: "time(7)", values: []string{"'23:59:59.9999999'", "'00:00:00'", "'12:34:56.1234567'"}},
	{name: "c_datetime", typ: "datetime", values: []string{"'1753-01-01'", "'9999-12-31 23:59:59.997'", "'2020-01-01 00:00:00.003'", "'2020-01-01 00:00:00.007'"}},
	{name: "c_smalldatetime", typ: "smalldatetime", values: []string{"'1900-01-01 00:00'", "'2079-06-06 23:59'"}},
	{name: "c_dt2_0", typ: "datetime2(0)", values: []string{"'0001-01-01'", "'9999-12-31 23:59:59'"}},
	{name: "c_dt2_3", typ: "datetime2(3)", values: []string{"'0001-01-01'", "'9999-12-31 23:59:59.999'"}},
	{name: "c_dt2_6", typ: "datetime2(6)", values: []string{"'0001-01-01'", "'9999-12-31 23:59:59.999999'"}},
	{name: "c_dt2_7", typ: "datetime2(7)", values: []string{"'0001-01-01'", "'9999-12-31 23:59:59.9999999'", "'2020-01-01 00:00:00.0000001'", "'1677-09-20 00:00:00.0000009'"}},
	{name: "c_char", typ: "char(10)", values: []string{"'a'", "'café'", "'abcdefghij'"}, cast: "CAST(%s AS nchar(10))"},
	{name: "c_char_gr", typ: "char(6) COLLATE " + greek, values: []string{"N'Ωμέγα'", "'abc'"}, cast: "CAST(%s AS nchar(6))"},
	{name: "c_varchar", typ: "varchar(10)", values: []string{"'café €'", "'abcdefghij'", "' sp '", "''"}, cast: "CAST(%s AS nvarchar(10))"},
	{name: "c_varchar_gr", typ: "varchar(10) COLLATE " + greek, values: []string{"N'Ωμέγα'", "'abc'"}, cast: "CAST(%s AS nvarchar(10))"},
	{name: "c_varchar_big", typ: "varchar(8000)", values: []string{"REPLICATE('café ', 1600)", "'x  '"}, cast: "CAST(%s AS nvarchar(max))"},
	{name: "c_nchar", typ: "nchar(10)", values: []string{"N'Ω'", "N'Ωé€😀'"}},
	{name: "c_nvarchar", typ: "nvarchar(10) COLLATE " + greek, values: []string{"N'Ωé€😀'", "N'abcdefghij'", "N''", "N'x  '"}},
	{name: "c_nvarchar_4000", typ: "nvarchar(4000)", values: []string{"REPLICATE(N'Ω', 4000)"}},
	{name: "c_xml", typ: "xml", values: []string{`N'<a x="1">é &amp; €</a>'`, "N'<r><b/>  <c>1</c></r>'"}},
	{name: "c_binary", typ: "binary(8)", values: []string{"0x0001", "0xFFFFFFFFFFFFFFFF"}},
	{name: "c_varbinary", typ: "varbinary(16)", values: []string{"0x00112233445566778899AABBCCDDEEFF", "0x", "0x00"}},
	{name: "c_guid", typ: "uniqueidentifier", values: []string{"'6F9619FF-8B86-D011-B42D-00C04FC964FF'", "'00000000-0000-0000-0000-000000000000'"}},
	{name: "c_rowversion", typ: "rowversion"},
}

// sqlServerLOBs is the types with no length, at the sizes where a string is
// sent another way: about 4,000 characters, 8,000 bytes and a packet, and
// well past them.
var sqlServerLOBs = []cell{
	{name: "l_varchar", typ: "varchar(max)", values: []string{"''", "'x'", "REPLICATE('é', 4001)", "REPLICATE('é', 8000)",
		"REPLICATE(CAST('é' AS varchar(max)), 8001)", "REPLICATE(CAST('café ' AS varchar(max)), 200000)"}, cast: "CAST(%s AS nvarchar(max))"},
	{name: "l_nvarchar", typ: "nvarchar(max)", values: []string{"N''", "N'Ω'", "REPLICATE(N'Ω', 4000)", "REPLICATE(CAST(N'Ω' AS nvarchar(max)), 4001)",
		"REPLICATE(CAST(N'Ωé€😀 ' AS nvarchar(max)), 4000)", "REPLICATE(CAST(N'😀' AS nvarchar(max)), 300000)"}},
	{name: "l_varbinary", typ: "varbinary(max)", values: []string{"0x", "0x00", "CAST(REPLICATE('a', 8000) AS varbinary(max))",
		"CAST(REPLICATE(CAST('b' AS varchar(max)), 8001) AS varbinary(max))", "CAST(REPLICATE(CAST('cd' AS varchar(max)), 500000) AS varbinary(max))"}},
	{name: "l_text", typ: "text", values: []string{"'café text'", "REPLICATE(CAST('t' AS varchar(max)), 9000)", "''"}, cast: "CAST(%s AS nvarchar(max))"},
	{name: "l_text_gr", typ: "text COLLATE " + greek, values: []string{"N'Ωμέγα'"}, cast: "CAST(%s AS nvarchar(max))"},
	{name: "l_ntext", typ: "ntext", values: []string{"N'Ω ntext 😀'", "REPLICATE(CAST(N'Ω' AS nvarchar(max)), 9000)"}},
	{name: "l_image", typ: "image", values: []string{"0xDEADBEEF", "CAST(REPLICATE(CAST('i' AS varchar(max)), 9000) AS varbinary(max))"}},
}

// sqlServerMatrix makes a table of the cells, with an all-NULL row last, and
// gives the query that selects every column as a query has to write it.
func sqlServerMatrix(on server, table string, cells []cell) (query string) {
	defs, selects, rows := []string{"id int NOT NULL"}, []string{"id"}, 0
	for _, c := range cells {
		null := " NULL"
		if c.typ == "rowversion" {
			null = ""
		}
		defs = append(defs, c.name+" "+c.typ+null)
		rows = max(rows, len(c.values))
		if c.cast == "" {
			selects = append(selects, c.name)
		} else {
			selects = append(selects, fmt.Sprintf(c.cast, c.name)+" AS "+c.name)
		}
	}
	on.Exec("CREATE TABLE " + table + " (" + strings.Join(defs, ", ") + ")")
	var fill []string
	for row := 0; row <= rows; row++ {
		names, values := []string{"id"}, []string{fmt.Sprint(row + 1)}
		for _, c := range cells {
			if row < len(c.values) {
				names, values = append(names, c.name), append(values, c.values[row])
			}
		}
		fill = append(fill, "INSERT INTO "+table+" ("+strings.Join(names, ", ")+") VALUES ("+strings.Join(values, ", ")+")")
	}
	on.Exec(strings.Join(fill, ";\n"))
	return "SELECT " + strings.Join(selects, ", ") + " FROM " + table
}

// sqlServer2019 is the SQL Server source on the server the targets are on.
func sqlServer2019(t *testing.T) group {
	f := testdb.New(t)
	g := group{name: "2019", on: f, environment: "test", sources: map[string]string{"src": f.SourceFile()}}
	f.Exec("CREATE TABLE " + f.Table("utf8") + " (id int NOT NULL, c_utf8 varchar(12) COLLATE " + utf8 + " NULL)")
	f.Exec("INSERT INTO " + f.Table("utf8") + " VALUES (1, N'é€'), (2, N'😀'), (3, ''), (4, NULL)")
	g.pipelines = append(sqlServerPipelines(f, f.Table),
		pipeline{name: "utf8_table", source: "src", table: f.Table("utf8")},
		pipeline{name: "utf8_query", source: "src", query: "SELECT id, c_utf8 FROM " + f.Table("utf8")},
	)
	g.change = func() { changeStrategies(f, f.Table) }
	return g
}

// sqlServer2017 is the same pipelines reading SQL Server 2017.
func sqlServer2017(t *testing.T) group {
	f := testdb.New(t)
	old := f.SQLServer2017()
	return group{
		name: "2017", on: f, environment: "test", sources: map[string]string{"src": old.SourceFile()},
		pipelines: sqlServerPipelines(old, f.Table),
		change:    func() { changeStrategies(old, f.Table) },
	}
}

// target2017 is a smaller set whose targets are on SQL Server 2017.
func target2017(t *testing.T) group {
	f := testdb.New(t)
	old := f.SQLServer2017()
	g := group{name: "target 2017", on: old, environment: "old", sources: map[string]string{"src": f.SourceFile()}}
	keep := map[string]bool{"types_table": true, "types_copies": true, "lobs_table": true, "latin1_table": true, "many_rows": true, "truncated_load": true}
	for _, p := range sqlServerPipelines(f, f.Table) {
		if keep[p.name] || p.again {
			g.pipelines = append(g.pipelines, p)
		}
	}
	g.change = func() { changeStrategies(f, f.Table) }
	return g
}

// sqlServerPipelines makes the source tables on a SQL Server and gives the
// pipelines that read them.
func sqlServerPipelines(on server, table func(string) string) []pipeline {
	typesQuery := sqlServerMatrix(on, table("types"), sqlServerTypes)
	lobsQuery := sqlServerMatrix(on, table("lobs"), sqlServerLOBs)
	// Every row 40 times over.
	on.Exec("CREATE VIEW " + table("copies") + " AS SELECT t.* FROM " + table("types") + " t CROSS JOIN (SELECT TOP (40) 1 AS n FROM sys.all_columns) n")
	// The high half of code page 1252, a character a row, in a Latin1
	// collation that is not the database's.
	on.Exec("CREATE TABLE " + table("latin1") + " (id int NOT NULL, v varchar(3) COLLATE Latin1_General_CI_AS NULL, c char(3) COLLATE Latin1_General_CI_AS NULL)")
	on.Exec("INSERT INTO " + table("latin1") + " SELECT n, CHAR(n), CHAR(n) FROM (SELECT TOP (128) 127 + ROW_NUMBER() OVER (ORDER BY (SELECT 1)) AS n FROM sys.all_columns) b")
	// Past the 100,000 rows of one slice of the load.
	on.Exec("CREATE VIEW " + table("many") + " AS SELECT n AS id, CAST(n * 0.25 AS decimal(18,2)) AS amount, CAST(CONCAT(N'row Ω ', n) AS nvarchar(20)) AS name" +
		" FROM (SELECT TOP (150000) ROW_NUMBER() OVER (ORDER BY (SELECT 1)) AS n FROM sys.all_columns a CROSS JOIN sys.all_columns b) r")
	// A view whose metadata has gone stale: only the load finds that its
	// values do not fit.
	on.Exec("CREATE TABLE " + table("stale_base") + " (id int NOT NULL, name varchar(5) COLLATE Japanese_CI_AS NULL)")
	on.Exec("CREATE VIEW " + table("stale") + " AS SELECT id, name FROM " + table("stale_base"))
	on.Exec("ALTER TABLE " + table("stale_base") + " ALTER COLUMN name varchar(50) COLLATE Japanese_CI_AS NULL")
	on.Exec("INSERT INTO " + table("stale_base") + " VALUES (1, N'a'), (2, N'日本語日本')")

	on.Exec("CREATE TABLE " + table("orders") + " (id int NOT NULL, region nvarchar(10) NULL, amount decimal(9,2) NULL, placed datetime2(3) NULL)")
	on.Exec("INSERT INTO " + table("orders") + " VALUES (1, N'north', 1.25, '2024-01-01'), (2, N'south', 2.50, '2024-01-02'), (3, NULL, 3.75, NULL), (4, N'north', NULL, '2024-01-03')")
	on.Exec("CREATE TABLE " + table("empty") + " (id int NOT NULL)")

	on.Exec("CREATE TABLE " + table("odd") + ` (id int NOT NULL, word nvarchar(20) NULL, bytes varbinary(20) NULL, early date NULL, late datetime2(0) NULL,
		amount decimal(18,4) NULL, seen datetimeoffset(3) NULL, anything sql_variant NULL, code varchar(10) COLLATE ` + greek + ` NULL)`)
	on.Exec("INSERT INTO " + table("odd") + " VALUES (1, N'Ωmega', 0x010203, '1752-12-31', '2079-06-07', 214748.3648, '2020-01-01 00:00:00 +01:00', 1, 'abc'), (2, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL)")

	// refused is a pipeline of one column of the odd table that an override
	// makes unloadable.
	refused := func(name, column, override string) pipeline {
		return pipeline{name: name, source: "src", query: "SELECT id, " + column + " FROM " + table("odd"),
			yaml: "columns:\n  " + column + ": " + override + "\n", fails: engine.FailCheckFailed}
	}
	reads := func(name, text string, fails engine.PipelineErrorCode) pipeline {
		return pipeline{name: name, source: "src", query: text, fails: fails}
	}
	return []pipeline{
		{name: "types_table", source: "src", table: table("types")},
		{name: "types_query", source: "src", query: typesQuery},
		{name: "types_copies", source: "src", table: table("copies")},
		{name: "lobs_table", source: "src", table: table("lobs")},
		{name: "lobs_query", source: "src", query: lobsQuery},
		{name: "latin1_table", source: "src", table: table("latin1")},
		{name: "latin1_query", source: "src", query: "SELECT id, CAST(v AS nvarchar(3)) AS v, CAST(c AS nchar(3)) AS c FROM " + table("latin1")},
		{name: "many_rows", source: "src", table: table("many")},
		{name: "overrides", source: "src", table: table("orders"),
			yaml: "clustered_index: [region, id]\ncolumns:\n  id: {type: bigint, nullable: false}\n  region: {type: varchar(10)}\n  amount: {type: \"decimal(9,1)\"}\n  placed: {type: date}\n"},

		{name: "orders_full", source: "src", table: table("orders"), yaml: "clustered_index: [id]\n", again: true},
		{name: "orders_append", source: "src", table: table("orders"), yaml: "strategy: append\nclustered_index: [id]\n", again: true},
		{name: "orders_group_replace", source: "src", table: table("orders"), yaml: "strategy: group_replace\ngroup_by: [region]\n", again: true},
		{name: "empty_allowed", source: "src", table: table("empty"), yaml: "allow_empty: true\n"},

		{name: "empty_refused", source: "src", table: table("empty"), fails: engine.FailEmptyExtract},
		refused("over_length", "word", "{type: nvarchar(4)}"),
		refused("over_length_binary", "bytes", "{type: varbinary(2)}"),
		refused("date_before_datetime", "early", "{type: datetime}"),
		refused("date_past_smalldatetime", "late", "{type: smalldatetime}"),
		refused("past_smallmoney", "amount", "{type: smallmoney}"),
		refused("past_the_code_page", "word", "{type: varchar(20)}"),
		refused("null_not_allowed", "word", "{nullable: false}"),
		refused("not_a_number", "word", "{type: int}"),
		reads("offset_refused", "SELECT id, seen FROM "+table("odd"), engine.BlockRefusedType),
		reads("variant_refused", "SELECT id, anything FROM "+table("odd"), engine.BlockRefusedType),
		reads("code_page_query", "SELECT id, code FROM "+table("odd"), engine.BlockCodePageStringInQuery),
		reads("bad_statement", "SELECT id, no_such_column FROM "+table("odd"), engine.BlockSourceMetadataFailed),
		reads("fails_while_read", "SELECT id, 1 / (id - 2) AS ratio FROM "+table("odd"), engine.FailExtractFailed),
		{name: "missing_table", source: "src", table: table("no_such"), fails: engine.BlockSourceMetadataFailed},
		{name: "truncated_load", source: "src", table: table("stale"), exception: &loadErrorNumber},
	}
}

// changeStrategies is what happens to the orders before the second run: a
// changed row, a new group and one gone.
func changeStrategies(on server, table func(string) string) {
	on.Exec("UPDATE " + table("orders") + " SET amount = 9.99 WHERE id = 1")
	on.Exec("DELETE FROM " + table("orders") + " WHERE region = N'south'")
	on.Exec("INSERT INTO " + table("orders") + " VALUES (5, N'east', 5.00, '2024-02-29 12:34:56.789'), (6, NULL, 6.00, NULL)")
}
