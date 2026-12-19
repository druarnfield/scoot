package local_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/testdb"
)

// sourceDB is where a test's source objects are made and read back: the
// fixture itself on SQL Server 2019, or its corner of SQL Server 2017.
type sourceDB interface {
	Exec(tsql string)
	Query(tsql string) [][]any
}

// How a probe cell is compared. Each server renders its own side as text, so
// a value is never judged by the path that moved it.
const (
	// asText compares the SHA-256 of the UTF-16 text, so a character that
	// changed in a code page shows.
	asText = "text"
	// asBytes compares the SHA-256 of the value's own binary form.
	asBytes = "bytes"
	// cutDateTime and cutTime compare the printed value, the source's cut to
	// six fractional digits: the seventh does not survive.
	cutDateTime = "cut datetime2"
	cutTime     = "cut time"
)

// probeColumn is one column of the probe table: a source type, the type it
// must land as, and its values as T-SQL literals. Row i+1 holds values[i];
// the rows past the values, and the whole of row 6, hold NULL.
type probeColumn struct {
	name, source, target string
	compare              string
	values               []string
	// from2019 marks a column SQL Server 2017 cannot hold.
	from2019 bool
}

const (
	cp1252 = "SQL_Latin1_General_CP1_CI_AS"
	greek  = "Greek_CI_AS"
	utf8   = "Latin1_General_100_CI_AS_SC_UTF8"
)

// probeColumns is the type cell matrix of the round-trip spikes
// (spike/generated-query-round-trip, 02_mssql.py), with the target each type
// lands as by the step 1 spec, section 5, and the strings over 4,000 that
// the spikes did not run.
var probeColumns = []probeColumn{
	{name: "c_bit", source: "bit", target: "bit", compare: asBytes, values: []string{"0", "1"}},
	{name: "c_tinyint", source: "tinyint", target: "tinyint", compare: asBytes, values: []string{"0", "255"}},
	{name: "c_smallint", source: "smallint", target: "smallint", compare: asBytes, values: []string{"-32768", "32767"}},
	{name: "c_int", source: "int", target: "int", compare: asBytes, values: []string{"-2147483648", "2147483647"}},
	{name: "c_bigint", source: "bigint", target: "bigint", compare: asBytes, values: []string{"-9223372036854775808", "9223372036854775807"}},
	{name: "c_dec38", source: "decimal(38,0)", target: "decimal(38,0)", compare: asBytes,
		values: []string{"-99999999999999999999999999999999999999", "99999999999999999999999999999999999999"}},
	{name: "c_dec38_38", source: "decimal(38,38)", target: "decimal(38,38)", compare: asBytes,
		values: []string{"0.99999999999999999999999999999999999999", "-0.00000000000000000000000000000000000001"}},
	{name: "c_num18_4", source: "numeric(18,4)", target: "numeric(18,4)", compare: asBytes, values: []string{"-99999999999999.9999", "0.0001"}},
	{name: "c_money", source: "money", target: "money", compare: asBytes,
		values: []string{"-922337203685477.5808", "922337203685477.5807", "0.0001"}},
	{name: "c_smallmoney", source: "smallmoney", target: "smallmoney", compare: asBytes, values: []string{"-214748.3648", "214748.3647"}},
	{name: "c_real", source: "real", target: "real", compare: asBytes,
		values: []string{"CAST(3.4028235E38 AS real)", "CAST(1.17549435E-38 AS real)", "CAST(1.1 AS real)", "CAST(-1.5 AS real)"}},
	{name: "c_float24", source: "float(24)", target: "real", compare: asBytes, values: []string{"CAST(1.1 AS real)"}},
	{name: "c_float", source: "float", target: "float", compare: asBytes,
		values: []string{"1.7976931348623157E308", "2.2250738585072014E-308", "0.1", "-1.0E-300"}},
	{name: "c_date", source: "date", target: "date", compare: asBytes, values: []string{"'0001-01-01'", "'9999-12-31'", "'1582-10-04'"}},
	{name: "c_time7", source: "time(7)", target: "time(6)", compare: cutTime,
		values: []string{"'23:59:59.9999999'", "'00:00:00'", "'12:34:56.1234567'"}},
	{name: "c_time", source: "time", target: "time(6)", compare: cutTime, values: []string{"'23:59:59.9999999'"}},
	{name: "c_time3", source: "time(3)", target: "time(3)", compare: asBytes, values: []string{"'23:59:59.999'", "'00:00:00'"}},
	{name: "c_time0", source: "time(0)", target: "time(0)", compare: asBytes, values: []string{"'23:59:59'"}},
	{name: "c_datetime", source: "datetime", target: "datetime", compare: asBytes,
		values: []string{"'1753-01-01 00:00:00'", "'9999-12-31 23:59:59.997'", "'2020-01-01 00:00:00.003'", "'2020-01-01 00:00:00.007'"}},
	{name: "c_smalldatetime", source: "smalldatetime", target: "smalldatetime", compare: asBytes,
		values: []string{"'1900-01-01 00:00'", "'2079-06-06 23:59'"}},
	{name: "c_dt2_7", source: "datetime2(7)", target: "datetime2(6)", compare: cutDateTime,
		values: []string{"'0001-01-01 00:00:00'", "'9999-12-31 23:59:59.9999999'", "'2020-01-01 00:00:00.0000001'", "'2020-01-01 00:00:00.1234567'"}},
	{name: "c_dt2", source: "datetime2", target: "datetime2(6)", compare: cutDateTime,
		values: []string{"'1677-09-20 00:00:00.0000009'", "'2262-04-12 00:00:00'"}},
	{name: "c_dt2_0", source: "datetime2(0)", target: "datetime2(0)", compare: asBytes,
		values: []string{"'0001-01-01 00:00:00'", "'9999-12-31 23:59:59'"}},
	{name: "c_dt2_3", source: "datetime2(3)", target: "datetime2(3)", compare: asBytes,
		values: []string{"'0001-01-01 00:00:00'", "'9999-12-31 23:59:59.999'"}},
	{name: "c_dt2_6", source: "datetime2(6)", target: "datetime2(6)", compare: asBytes,
		values: []string{"'0001-01-01 00:00:00'", "'9999-12-31 23:59:59.999999'"}},
	{name: "c_char", source: "char(10)", target: "char(10) COLLATE " + cp1252, compare: asText,
		values: []string{"'a'", "'café'", "'abcdefghij'"}},
	{name: "c_char_gr", source: "char(6) COLLATE " + greek, target: "char(6) COLLATE " + greek, compare: asText,
		values: []string{"N'Ωμέγα'", "'abc'"}},
	{name: "c_char_big", source: "char(4500) COLLATE " + greek, target: "char(4500) COLLATE " + greek, compare: asText,
		values: []string{"N'Ωμέγα'", "REPLICATE(N'Ω', 4500)", "''"}},
	{name: "c_varchar", source: "varchar(10)", target: "varchar(10) COLLATE " + cp1252, compare: asText,
		values: []string{"'café €'", "'abcdefghij'", "' sp '"}},
	{name: "c_varchar_gr", source: "varchar(10) COLLATE " + greek, target: "varchar(10) COLLATE " + greek, compare: asText,
		values: []string{"N'Ωμέγα'", "'abc'"}},
	{name: "c_varchar_utf8", source: "varchar(10) COLLATE " + utf8, target: "varchar(10) COLLATE " + utf8, compare: asText,
		values: []string{"N'é€'", "N'😀'"}, from2019: true},
	{name: "c_varchar_big", source: "varchar(8000)", target: "varchar(8000) COLLATE " + cp1252, compare: asText,
		values: []string{"REPLICATE('café ', 1600)", "'x  '"}},
	{name: "c_varchar_max", source: "varchar(max)", target: "varchar(max) COLLATE " + cp1252, compare: asText,
		values: []string{"REPLICATE(CAST('café ' AS varchar(max)), 4000)", "'x'"}},
	{name: "c_nchar", source: "nchar(10)", target: "nchar(10)", compare: asText, values: []string{"N'Ω'", "N'Ωé€😀'"}},
	{name: "c_nvarchar", source: "nvarchar(10) COLLATE " + greek, target: "nvarchar(10)", compare: asText,
		values: []string{"N'Ωé€😀'", "N'abcdefghij'"}},
	{name: "c_nvarchar_max", source: "nvarchar(max)", target: "nvarchar(max)", compare: asText,
		values: []string{"REPLICATE(CAST(N'Ωé€😀 ' AS nvarchar(max)), 4000)", "N''"}},
	{name: "c_text", source: "text", target: "varchar(max) COLLATE " + cp1252, compare: asText,
		values: []string{"'café text'", "REPLICATE(CAST('t' AS varchar(max)), 9000)"}},
	{name: "c_text_gr", source: "text COLLATE " + greek, target: "varchar(max) COLLATE " + greek, compare: asText,
		values: []string{"N'Ωμέγα'"}},
	{name: "c_ntext", source: "ntext", target: "nvarchar(max)", compare: asText, values: []string{"N'Ω ntext 😀'"}},
	{name: "c_image", source: "image", target: "varbinary(max)", compare: asBytes,
		values: []string{"0xDEADBEEF", "CAST(REPLICATE(CAST(0xAB AS varbinary(max)), 9000) AS varbinary(max))"}},
	{name: "c_xml", source: "xml", target: "nvarchar(max)", compare: asText,
		values: []string{`N'<a x="1">é &amp; €</a>'`, "N'<r><b/>  <c>1</c></r>'"}},
	{name: "c_binary", source: "binary(8)", target: "binary(8)", compare: asBytes, values: []string{"0x0001", "0xFFFFFFFFFFFFFFFF"}},
	{name: "c_varbinary", source: "varbinary(16)", target: "varbinary(16)", compare: asBytes,
		values: []string{"0x00112233445566778899AABBCCDDEEFF", "0x", "0x00"}},
	{name: "c_varbinary_max", source: "varbinary(max)", target: "varbinary(max)", compare: asBytes,
		values: []string{"CAST(REPLICATE(CAST(0x0102 AS varbinary(max)), 20000) AS varbinary(max))"}},
	{name: "c_guid", source: "uniqueidentifier", target: "uniqueidentifier", compare: asBytes,
		values: []string{"'6F9619FF-8B86-D011-B42D-00C04FC964FF'", "'00000000-0000-0000-0000-000000000000'"}},
	// Set by the server on every row, the all-NULL row included.
	{name: "c_rowversion", source: "rowversion", target: "binary(8)", compare: asBytes},
}

const probeRows = 6

// probeCopies is how many times the bulk pipeline reads each probe row: 250
// copies of six rows is past the row count at which a load is sent as a bulk
// load and not as INSERT statements.
const probeCopies = 250

// probeFor is the probe columns a server can hold.
func probeFor(sqlServer2017 bool) []probeColumn {
	var out []probeColumn
	for _, c := range probeColumns {
		if !(sqlServer2017 && c.from2019) {
			out = append(out, c)
		}
	}
	return out
}

// makeProbe creates the probe table and, over it, a view of probeCopies
// copies of every row.
func makeProbe(db sourceDB, table, view string, columns []probeColumn) {
	defs := []string{"ID int NOT NULL"}
	for _, c := range columns {
		null := " NULL"
		if c.source == "rowversion" {
			null = ""
		}
		defs = append(defs, "["+c.name+"] "+c.source+null)
	}
	db.Exec("CREATE TABLE " + table + " (" + strings.Join(defs, ", ") + ")")
	for row := 1; row <= probeRows; row++ {
		names, values := []string{"ID"}, []string{fmt.Sprint(row)}
		for _, c := range columns {
			if c.source == "rowversion" {
				continue
			}
			value := "NULL"
			if row <= len(c.values) {
				value = c.values[row-1]
			}
			names, values = append(names, "["+c.name+"]"), append(values, value)
		}
		db.Exec("INSERT INTO " + table + " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(values, ", ") + ")")
	}
	db.Exec("CREATE VIEW " + view + " AS SELECT n.copy_no, p.* FROM " + table + " p CROSS JOIN " +
		fmt.Sprintf("(SELECT TOP (%d) CAST(ROW_NUMBER() OVER (ORDER BY (SELECT 1)) AS int) AS copy_no FROM sys.all_columns) n", probeCopies))
}

func sha(expr string) string {
	return "CONVERT(varchar(64), HASHBYTES('SHA2_256', " + expr + "), 2)"
}

// rendered is the expression that renders a probe cell as text on the
// server that holds it.
func rendered(c probeColumn, onTarget bool) string {
	col := "[" + c.name + "]"
	switch c.compare {
	case asText:
		if !onTarget && strings.HasPrefix(c.source, "text") {
			col = "CAST(" + col + " AS varchar(max))"
		}
		return sha("CONVERT(varbinary(max), CAST(" + col + " AS nvarchar(max)))")
	case cutDateTime:
		if onTarget {
			return "CONVERT(varchar(40), " + col + ", 121)"
		}
		// yyyy-mm-dd hh:mi:ss.nnnnnn is 26 characters.
		return "LEFT(CONVERT(varchar(40), " + col + ", 121), 26)"
	case cutTime:
		if onTarget {
			return "CONVERT(varchar(40), " + col + ")"
		}
		// hh:mi:ss.nnnnnn is 15 characters.
		return "LEFT(CONVERT(varchar(40), " + col + "), 15)"
	}
	return sha("CAST(" + col + " AS varbinary(max))")
}

// cell is a probe cell as its server rendered it; NULL is "NULL".
func cell(v any) string {
	if mssql.Null(v) {
		return "NULL"
	}
	return mssql.String(v)
}

// compareProbe checks every cell of a target against the source's, row by
// row and column by column. A target read through the view holds every row
// probeCopies times.
func compareProbe(t *testing.T, src sourceDB, f *testdb.Fixture, source, target string, columns []probeColumn, copies int) {
	t.Helper()
	exprs := func(onTarget bool) string {
		var list []string
		for _, c := range columns {
			list = append(list, rendered(c, onTarget)+" AS ["+c.name+"]")
		}
		return strings.Join(list, ", ")
	}
	want := map[int64][]any{}
	for _, row := range src.Query("SELECT ID, " + exprs(false) + " FROM " + source) {
		want[mssql.Int(row[0])] = row[1:]
	}
	if len(want) != probeRows {
		t.Fatalf("the source has %d rows, want %d", len(want), probeRows)
	}
	got := f.Query("SELECT ID, " + exprs(true) + " FROM " + target)
	if len(got) != probeRows*copies {
		t.Fatalf("%s has %d rows, want %d", target, len(got), probeRows*copies)
	}
	wrong := map[string]bool{}
	for _, row := range got {
		id := mssql.Int(row[0])
		for i, c := range columns {
			key := fmt.Sprintf("%s row %d", c.name, id)
			if w, g := cell(want[id][i]), cell(row[1+i]); w != g && !wrong[key] {
				wrong[key] = true
				t.Errorf("%s: %s (%s, landing as %s): the source says %s and the target %s", target, key, c.source, c.target, w, g)
			}
		}
	}
}

// probeProject is a project of two full pipelines on a source: one reads
// the probe table, a handful of rows, and the other the view of its copies.
func probeProject(t *testing.T, f *testdb.Fixture, sourceFile string) string {
	t.Helper()
	return writeProject(t, map[string]string{
		"scoot_project.yaml":        f.ProjectFile(),
		"sources/src.yaml":          sourceFile,
		"pipelines/probe.yaml":      fullPipeline(f, "probe_src", "probe"),
		"pipelines/probe_many.yaml": fullPipeline(f, "probe_many_src", "probe_many"),
	})
}

// roundTrip runs the probe project and checks the plan before it, every
// cell after it, and the plan after it.
func roundTrip(t *testing.T, f *testdb.Fixture, src sourceDB, sourceFile string, columns []probeColumn) {
	t.Helper()
	makeProbe(src, f.Table("probe_src"), f.Table("probe_many_src"), columns)
	dir := probeProject(t, f, sourceFile)

	// The definition plan shows is the one the spec's table gives.
	before, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []engine.DefinitionColumn{{Column: "ID", Type: "int", Nullable: true}}
	for _, c := range columns {
		want = append(want, engine.DefinitionColumn{Column: c.name, Type: c.target, Nullable: true})
	}
	if p := planned(t, before, "probe"); !reflect.DeepEqual(p.Definition, want) {
		for i := range want {
			if i >= len(p.Definition) || p.Definition[i] != want[i] {
				t.Errorf("definition column %d: got %+v, want %+v", i, at(p.Definition, i), want[i])
			}
		}
		t.Fatalf("the plan is %s, block %+v, with %d columns; want %d", p.Outcome, p.Block, len(p.Definition), len(want))
	}

	result, _, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range result.Pipelines {
		if p.Error != nil {
			t.Fatalf("%s failed: %s: %s", p.Pipeline, p.Error.Code, p.Error.Message)
		}
	}

	t.Run("a few rows, sent as statements", func(t *testing.T) {
		compareProbe(t, src, f, f.Table("probe_src"), f.Table("probe"), columns, 1)
	})
	t.Run("many rows, sent as a bulk load", func(t *testing.T) {
		compareProbe(t, src, f, f.Table("probe_src"), f.Table("probe_many"), columns, probeCopies)
	})

	// The seventh digit is cut, not rounded, and the range is kept whole.
	t.Run("datetime2(7) and time(7) keep their range and lose the seventh digit", func(t *testing.T) {
		for _, c := range []struct {
			expr string
			row  int
			want string
		}{
			{"CONVERT(varchar(40), c_dt2_7, 121)", 1, "0001-01-01 00:00:00.000000"},
			{"CONVERT(varchar(40), c_dt2_7, 121)", 2, "9999-12-31 23:59:59.999999"},
			{"CONVERT(varchar(40), c_dt2_7, 121)", 3, "2020-01-01 00:00:00.000000"},
			{"CONVERT(varchar(40), c_dt2_7, 121)", 4, "2020-01-01 00:00:00.123456"},
			{"CONVERT(varchar(40), c_dt2, 121)", 1, "1677-09-20 00:00:00.000000"},
			{"CONVERT(varchar(40), c_dt2, 121)", 2, "2262-04-12 00:00:00.000000"},
			{"CONVERT(varchar(40), c_time7)", 1, "23:59:59.999999"},
			{"CONVERT(varchar(40), c_time7)", 2, "00:00:00.000000"},
			{"CONVERT(varchar(40), c_time7)", 3, "12:34:56.123456"},
			{"CONVERT(varchar(40), c_time)", 1, "23:59:59.999999"},
		} {
			for _, table := range []string{"probe", "probe_many"} {
				q := fmt.Sprintf("SELECT MIN(%[1]s) AS lo, MAX(%[1]s) AS hi FROM %[2]s WHERE ID = %[3]d", c.expr, f.Table(table), c.row)
				row := f.Query(q)[0]
				if lo, hi := cell(row[0]), cell(row[1]); lo != c.want || hi != c.want {
					t.Errorf("%s row %d of %s is %s to %s, want %s", c.expr, c.row, table, lo, hi, c.want)
				}
			}
		}
	})

	// A char(n) over 4,000 is read as nvarchar(max), which is not padded:
	// the target column pads it again, to the source's own length.
	t.Run("a char over 4,000 lands padded with trailing spaces", func(t *testing.T) {
		for _, table := range []string{"probe", "probe_many"} {
			rows := f.Query("SELECT ID, DATALENGTH(c_char_big) AS bytes, CAST(RTRIM(c_char_big) AS nvarchar(max)) AS trimmed, " +
				"DATALENGTH(c_char) AS bytes_10 FROM " + f.Table(table) + " WHERE ID IN (1, 3)")
			if len(rows) == 0 {
				t.Fatalf("%s has no rows 1 and 3", table)
			}
			for _, row := range rows {
				id := mssql.Int(row[0])
				trimmed := map[int64]string{1: "Ωμέγα", 3: ""}[id]
				if mssql.Int(row[1]) != 4500 || mssql.String(row[2]) != trimmed {
					t.Errorf("%s row %d: char(4500) is %d bytes holding %q, want 4500 holding %q", table, id, mssql.Int(row[1]), mssql.String(row[2]), trimmed)
				}
				if mssql.Int(row[3]) != 10 {
					t.Errorf("%s row %d: char(10) is %d bytes", table, id, mssql.Int(row[3]))
				}
			}
		}
	})

	// What landed is what would be derived again: every type, and every
	// carried collation, the database's default included, is no change.
	t.Run("the next plan sees no definition change", func(t *testing.T) {
		after, err := planIn(t, f, dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"probe", "probe_many"} {
			p := planned(t, after, name)
			if p.Outcome != engine.PlanWouldRun || p.Action == nil || *p.Action != engine.ActionTruncateAndSwitch || len(p.DefinitionChanges) != 0 {
				t.Errorf("%s: outcome %s, action %v, block %+v, changes %s", name, p.Outcome, p.Action, p.Block, changesText(p.DefinitionChanges))
			}
		}
	})
}

func at(columns []engine.DefinitionColumn, i int) any {
	if i < len(columns) {
		return columns[i]
	}
	return "nothing"
}

// changesText writes definition changes one to a line.
func changesText(changes []engine.DefinitionChange) string {
	var b strings.Builder
	for _, c := range changes {
		side := func(s *engine.DefinitionSide) string {
			if s == nil || s.Type == nil {
				return "-"
			}
			return *s.Type
		}
		column := "-"
		if c.Column != nil {
			column = *c.Column
		}
		fmt.Fprintf(&b, "\n  %s %s: %s -> %s", c.Change, column, side(c.From), side(c.To))
	}
	return b.String()
}

// The type cell matrix: every mapped SQL Server type, read from SQL Server
// 2019 and landed there, cell by cell.
func TestEverySQLServerTypeRoundTripsFromSQLServer2019(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	roundTrip(t, f, f, f.SourceFile(), probeFor(false))
}

// The same matrix read from SQL Server 2017.
func TestEverySQLServerTypeRoundTripsFromSQLServer2017(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	old := f.SQLServer2017()
	roundTrip(t, f, old, old.SourceFile(), probeFor(true))
}

// failedWith checks a run's one pipeline failed with a code, and returns
// its message.
func failedWith(t *testing.T, result engine.RunResult, code engine.PipelineErrorCode) string {
	t.Helper()
	if len(result.Pipelines) != 1 {
		t.Fatalf("the run has %d pipelines, want 1", len(result.Pipelines))
	}
	p := result.Pipelines[0]
	if result.Outcome != engine.OutcomeFailed || p.Error == nil || p.Error.Code != code {
		t.Fatalf("the run %s with error %+v, want it failed with %s", result.Outcome, p.Error, code)
	}
	return p.Error.Message
}

// The refused types block the pipeline in plan and fail it in run, each
// column named with its type, and nothing is created.
func TestARefusedSQLServerTypeBlocksInPlanAndFailsInRun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("places_src") + ` (id int NOT NULL, name nvarchar(20) NULL,
		[Seen At] datetimeoffset(3) NULL, anything sql_variant NULL, node hierarchyid NULL, place geography NULL, shape geometry NULL)`)
	f.Exec("INSERT INTO " + f.Table("places_src") + " (id, name) VALUES (1, N'here')")
	dir := projectOf(t, f, map[string]string{"places": fullPipeline(f, "places_src", "places")})
	says := []string{"column Seen At is datetimeoffset(3)", "column anything is sql_variant", "column node is hierarchyid",
		"column place is geography", "column shape is geometry", "cast or drop the column in a query"}

	plan, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	block := blockedBy(t, plan, "places", engine.BlockRefusedType).Block
	result, _, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	message := failedWith(t, result, engine.BlockRefusedType)
	for _, text := range says {
		if block != nil && !strings.Contains(block.Message, text) {
			t.Errorf("the plan's block does not say %q: %s", text, block.Message)
		}
		if !strings.Contains(message, text) {
			t.Errorf("the run's error does not say %q: %s", text, message)
		}
	}
	if exists(t, f, "places") {
		t.Error("the target was created")
	}
}

// In a case-sensitive source database two columns can differ only by case.
// No target can hold both, so the pipeline is blocked and fails.
func TestExtractColumnsThatDifferOnlyByCaseAreInvalidColumnNames(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	database := testdb.Database() + "_" + f.Schema + "_cs"
	f.Exec("CREATE DATABASE " + sqltext.Bracket(database) + " COLLATE Latin1_General_CS_AS")
	t.Cleanup(func() {
		f.Exec(fmt.Sprintf("ALTER DATABASE %[1]s SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE %[1]s", sqltext.Bracket(database)))
	})
	f.Exec("CREATE TABLE " + sqltext.Bracket(database) + ".dbo.totals (id int NOT NULL, Total int NULL, total int NULL)")
	f.Exec("INSERT INTO " + sqltext.Bracket(database) + ".dbo.totals VALUES (1, 2, 3)")
	dir := projectOf(t, f, map[string]string{
		"totals": fmt.Sprintf("source: src\ntable: %s.dbo.totals\ntarget: %s\nstrategy: full\n", database, f.Table("totals")),
	})

	plan, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	block := blockedBy(t, plan, "totals", engine.BlockInvalidColumnNames).Block
	result, _, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	message := failedWith(t, result, engine.BlockInvalidColumnNames)
	for _, text := range []string{"Total and total", "differ only by case"} {
		if block != nil && !strings.Contains(block.Message, text) {
			t.Errorf("the plan's block does not say %q: %s", text, block.Message)
		}
		if !strings.Contains(message, text) {
			t.Errorf("the run's error does not say %q: %s", text, message)
		}
	}
	if exists(t, f, "totals") {
		t.Error("the target was created")
	}
}

// A char or varchar column's collation is part of its type: when the source
// column's changes, plan shows a type change with both sides in full. A
// carried collation that did not change, the database default included, and
// the collation of an nchar or nvarchar column are no change.
func TestAChangedSourceCollationIsATypeChangeInPlan(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	src := f.Table("people_src")
	f.Exec("CREATE TABLE " + src + ` (id int NOT NULL,
		code char(3) COLLATE Greek_CI_AS NULL, name varchar(20) COLLATE Greek_CI_AS NULL,
		plain varchar(20) NULL, kept varchar(20) COLLATE Latin1_General_CI_AS NULL,
		title nvarchar(20) COLLATE Greek_CI_AS NULL, flag nchar(1) COLLATE Greek_CI_AS NULL)`)
	f.Exec("INSERT INTO " + src + " VALUES (1, N'αβγ', N'Ωμέγα', 'café', 'kept', N'Ωμέγα', N'Ω')")
	dir := projectOf(t, f, map[string]string{"people": fullPipeline(f, "people_src", "people")})

	result, _, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("the first run %s: %+v", result.Outcome, result.Pipelines[0].Error)
	}
	// The target carries each source collation; the database's default is
	// written out like any other.
	got := map[string]string{}
	for _, row := range f.Query("SELECT name, collation_name FROM sys.columns WHERE object_id = OBJECT_ID(N'" + f.Table("people") + "')") {
		got[mssql.String(row[0])] = cell(row[1])
	}
	if got["code"] != greek || got["name"] != greek || got["plain"] != cp1252 || got["kept"] != "Latin1_General_CI_AS" {
		t.Errorf("the target's collations: %v", got)
	}

	unchanged, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := planned(t, unchanged, "people"); len(p.DefinitionChanges) != 0 || p.Action == nil || *p.Action != engine.ActionTruncateAndSwitch {
		t.Errorf("before any change: action %v, changes %s", p.Action, changesText(p.DefinitionChanges))
	}

	f.Exec("ALTER TABLE " + src + " ALTER COLUMN code char(3) COLLATE Latin1_General_100_CI_AS NULL")
	f.Exec("ALTER TABLE " + src + " ALTER COLUMN name varchar(20) COLLATE Latin1_General_100_CI_AS NULL")
	f.Exec("ALTER TABLE " + src + " ALTER COLUMN title nvarchar(20) COLLATE Latin1_General_100_CI_AS NULL")
	f.Exec("ALTER TABLE " + src + " ALTER COLUMN flag nchar(1) COLLATE Latin1_General_100_CI_AS NULL")

	changed, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	p := planned(t, changed, "people")
	typeChange := func(column, from, to string) engine.DefinitionChange {
		yes := true
		return engine.DefinitionChange{Change: engine.ChangeTypeChanged, Column: &column,
			From: &engine.DefinitionSide{Type: &from, Nullable: &yes}, To: &engine.DefinitionSide{Type: &to, Nullable: &yes}}
	}
	want := []engine.DefinitionChange{
		typeChange("code", "char(3) COLLATE Greek_CI_AS", "char(3) COLLATE Latin1_General_100_CI_AS"),
		typeChange("name", "varchar(20) COLLATE Greek_CI_AS", "varchar(20) COLLATE Latin1_General_100_CI_AS"),
	}
	if !reflect.DeepEqual(p.DefinitionChanges, want) {
		t.Errorf("definition changes:%s\nwant:%s", changesText(p.DefinitionChanges), changesText(want))
	}
	if p.Outcome != engine.PlanWouldRun || p.Action == nil || *p.Action != engine.ActionReplaceTable || p.FirstRun || p.Definition != nil {
		t.Errorf("the plan: outcome %s, action %v, first run %v, definition %v", p.Outcome, p.Action, p.FirstRun, p.Definition)
	}
}
