package source_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/source"
)

// The types of #286, section 4, and the refused ones beside them.
func TestWhichColumnsCanCarryAWatermark(t *testing.T) {
	const none = source.Family("")
	for name, c := range map[string]struct {
		family func(source.Column) source.Family
		types  map[string]source.Family
	}{
		"SQL Server": {source.SQLServerWatermark, map[string]source.Family{
			"tinyint": source.FamilyNumber, "smallint": source.FamilyNumber, "int": source.FamilyNumber, "bigint": source.FamilyNumber,
			"decimal": source.FamilyNumber, "numeric": source.FamilyNumber, "money": source.FamilyNumber, "smallmoney": source.FamilyNumber,
			"date": source.FamilyDatetime, "smalldatetime": source.FamilyDatetime, "datetime": source.FamilyDatetime, "datetime2": source.FamilyDatetime,
			"timestamp": source.FamilyRowversion, "rowversion": source.FamilyRowversion,
			"nvarchar": none, "varchar": none, "char": none, "float": none, "real": none, "time": none, "datetimeoffset": none,
			"bit": none, "uniqueidentifier": none, "binary": none, "varbinary": none,
		}},
		"Oracle": {source.OracleWatermark, map[string]source.Family{
			"NUMBER": source.FamilyNumber, "DATE": source.FamilyDatetime,
			"TIMESTAMP(0)": source.FamilyDatetime, "TIMESTAMP(6)": source.FamilyDatetime, "TIMESTAMP(9)": source.FamilyDatetime,
			"TIMESTAMP(6) WITH LOCAL TIME ZONE": none, "TIMESTAMP(6) WITH TIME ZONE": none,
			"VARCHAR2": none, "CHAR": none, "FLOAT": none, "BINARY_FLOAT": none, "BINARY_DOUBLE": none, "RAW": none, "BOOLEAN": none,
		}},
		// A query's columns are described by the DuckDB types they are read as.
		"an Oracle query": {source.OracleQueryWatermark, map[string]source.Family{
			"BIGINT": source.FamilyNumber, "DECIMAL(9,2)": source.FamilyNumber, "DECIMAL(38,10)": source.FamilyNumber, "TIMESTAMP": source.FamilyDatetime,
			"TIMESTAMP WITH TIME ZONE": none, "VARCHAR": none, "JSON": none, "FLOAT": none, "DOUBLE": none, "BLOB": none, "BOOLEAN": none, "INTERVAL": none,
		}},
	} {
		for typ, want := range c.types {
			if got := c.family(source.Column{Name: "c", Type: typ}); got != want {
				t.Errorf("%s: %s has the family %q, want %q", name, typ, got, want)
			}
		}
	}
}

// Each filter compares in the column's own type, starts at the value itself,
// and reads the rows with no value where the column can hold a NULL.
func TestTheFilterOfEachTypeStartsAtTheValue(t *testing.T) {
	const at = "2026-12-20 10:00:00.123456"
	object, err := source.ParseSQLServerObject("dbo.orders")
	if err != nil {
		t.Fatal(err)
	}
	ora, err := source.ParseOracleObject("sales.orders")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		column source.Column
		value  string
		where  string
	}{
		{source.Column{Type: "int"}, "-5", "[c] >= CAST(N'-5' AS int)"},
		{source.Column{Type: "bigint", Nullable: true}, "5", "[c] >= CAST(N'5' AS bigint) OR [c] IS NULL"},
		{source.Column{Type: "decimal", Precision: 38, Scale: 10}, "1.5000000000", "[c] >= CAST(N'1.5000000000' AS decimal(38,10))"},
		{source.Column{Type: "numeric", Precision: 9}, "7", "[c] >= CAST(N'7' AS numeric(9,0))"},
		{source.Column{Type: "money"}, "1.2345", "[c] >= CAST(N'1.2345' AS money)"},
		{source.Column{Type: "date"}, at, "[c] >= CAST(N'2026-12-20' AS date)"},
		{source.Column{Type: "datetime"}, at, "[c] >= CAST(CAST(N'" + at + "' AS datetime2(6)) AS datetime)"},
		{source.Column{Type: "smalldatetime"}, at, "[c] >= CAST(CAST(N'" + at + "' AS datetime2(6)) AS smalldatetime)"},
		{source.Column{Type: "datetime2", Scale: 7}, at, "[c] >= CAST(N'" + at + "' AS datetime2(7))"},
		{source.Column{Type: "timestamp"}, "00000000000007D1", "[c] >= 0x00000000000007D1"},
	} {
		c.column.Name = "c"
		got := source.SQLServerSelect(object, []source.Column{c.column}, &source.Start{Column: c.column, Value: c.value})
		if want := "SELECT [c] FROM [dbo].[orders] WHERE " + c.where; got != want {
			t.Errorf("SQL Server %s:\n got %s\nwant %s", c.column.Type, got, want)
		}
	}
	for _, c := range []struct {
		column source.Column
		value  string
		where  string
	}{
		{source.Column{Type: "NUMBER", Precision: 10}, "-5", `"C" >= -5`},
		{source.Column{Type: "NUMBER", Precision: 10, Scale: 2, Nullable: true}, "5.25", `"C" >= 5.25 OR "C" IS NULL`},
		// These two are rounded as they are read, which can be up: half of the
		// last place is given back.
		{source.Column{Type: "NUMBER", Unconstrained: true}, "2.0000000001", `"C" >= 2.0000000001 - 5E-11`},
		{source.Column{Type: "NUMBER", Precision: 5, Scale: 40}, "0", `"C" >= 0 - 5E-39`},
		{source.Column{Type: "DATE"}, "2026-12-20 10:00:00.000000", `"C" >= TO_DATE('2026-12-20 10:00:00', 'YYYY-MM-DD HH24:MI:SS')`},
		{source.Column{Type: "TIMESTAMP(3)"}, at, `"C" >= TO_TIMESTAMP('` + at + `', 'YYYY-MM-DD HH24:MI:SS.FF6')`},
	} {
		c.column.Name = "C"
		got := source.OracleSelect(ora, []source.Column{c.column}, &source.Start{Column: c.column, Value: c.value})
		if want := `SELECT "C" FROM "SALES"."ORDERS" WHERE ` + c.where; got != want {
			t.Errorf("Oracle %s:\n got %s\nwant %s", c.column.Type, got, want)
		}
	}
}

// A query that is read past a watermark is the source of a SELECT of every one
// of its columns, with the filter outside it (ADR 0016), and with no filter
// when every row is read. The line breaks keep a trailing comment of the query
// to itself.
func TestAQueryReadPastAWatermarkIsTheSourceOfASelect(t *testing.T) {
	const query = "SELECT * FROM t -- newest last"
	columns := []source.Column{{Name: "id", Type: "int"}, {Name: "a ] b", Type: "varchar", Length: 5, Collation: "Latin1_General_100_CI_AS_SC_UTF8"}, {Name: "n", Type: "bigint", Nullable: true}}
	const mssql = "SELECT [id], [a ]] b], [n] FROM (\n" + query + "\n) AS [scoot_query]"
	if got := source.SQLServerQueryFrom(query, columns, nil); got != mssql {
		t.Errorf("SQL Server, every row:\n got %s\nwant %s", got, mssql)
	}
	if got, want := source.SQLServerQueryFrom(query, columns, &source.Start{Column: columns[2], Value: "5"}), mssql+" WHERE [n] >= CAST(N'5' AS bigint) OR [n] IS NULL"; got != want {
		t.Errorf("SQL Server, from a value:\n got %s\nwant %s", got, want)
	}

	columns = []source.Column{{Name: "ID", Type: "NUMBER"}, {Name: "Body", Type: "CLOB"}, {Name: "TL", Type: "TIMESTAMP WITH LOCAL TIME ZONE"}, {Name: "D", Type: "DATE", Nullable: true}}
	const ora = `SELECT "ID", "Body", NVL2("Body", 0, 1) AS "SCOOT_EMPTY_2", SYS_EXTRACT_UTC("TL") AS "TL", "D" FROM (` + "\n" + query + "\n)"
	if got := source.OracleQueryFrom(query, columns, nil); got != ora {
		t.Errorf("Oracle, every row:\n got %s\nwant %s", got, ora)
	}
	if got, want := source.OracleQueryFrom(query, columns, &source.Start{Column: columns[3], Value: "2026-12-20 10:00:00.000000"}),
		ora+` WHERE "D" >= TO_DATE('2026-12-20 10:00:00', 'YYYY-MM-DD HH24:MI:SS') OR "D" IS NULL`; got != want {
		t.Errorf("Oracle, from a value:\n got %s\nwant %s", got, want)
	}
	// Where a query with no watermark would be sent as written, this is not.
	if got, want := source.OracleQueryFrom(query, columns[:1], nil), `SELECT "ID" FROM (`+"\n"+query+"\n)"; got != want {
		t.Errorf("Oracle, plain columns:\n got %s\nwant %s", got, want)
	}
}

// A value read as another type than the column has now is cut down to what the
// column can hold, by the type it was read as, and is never put up: whether the
// source's own values were cut or rounded on their way, none that was at or
// past the recorded one is missed.
func TestAValueReadAsAnotherTypeStartsTheReadAtOrBelowIt(t *testing.T) {
	const at = "2026-12-20 10:42:58.129456"
	object, err := source.ParseSQLServerObject("dbo.orders")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		column     source.Column
		was, value string
		start      string
	}{
		{source.Column{Type: "bigint"}, "int", "7", "CAST(N'7' AS bigint)"},
		{source.Column{Type: "int"}, "decimal(4,2)", "10.50", "CAST(N'10' AS int)"},
		{source.Column{Type: "int"}, "decimal(9,2)", "-1.51", "CAST(N'-2' AS int)"},
		{source.Column{Type: "decimal", Precision: 19, Scale: 1}, "money", "1.2999", "CAST(N'1.2' AS decimal(19,1))"},
		{source.Column{Type: "smallmoney"}, "decimal(9,5)", "1.23459", "CAST(N'1.2345' AS smallmoney)"},
		{source.Column{Type: "decimal", Precision: 19, Scale: 4}, "int", "-3", "CAST(N'-3.0000' AS decimal(19,4))"},
		// Some compatibility levels make .0030000 of this datetime.
		{source.Column{Type: "datetime2", Scale: 7}, "datetime", "2026-12-20 10:42:58.003333", "CAST(N'2026-12-20 10:42:58.003000' AS datetime2(7))"},
		{source.Column{Type: "datetime2", Scale: 1}, "datetime", at, "CAST(N'2026-12-20 10:42:58.100000' AS datetime2(1))"},
		{source.Column{Type: "datetime2", Scale: 7}, "datetime2(3)", at, "CAST(N'" + at + "' AS datetime2(7))"},
		// A datetime holds every hundredth of a second, and not every
		// thousandth.
		{source.Column{Type: "datetime"}, "datetime2(7)", at, "CAST(CAST(N'2026-12-20 10:42:58.120000' AS datetime2(6)) AS datetime)"},
		{source.Column{Type: "smalldatetime"}, "datetime", at, "CAST(CAST(N'2026-12-20 10:42:00.000000' AS datetime2(6)) AS smalldatetime)"},
		{source.Column{Type: "date"}, "datetime2(3)", at, "CAST(N'2026-12-20' AS date)"},
		// Oracle's types, as a table and as a query has them: the first two may
		// have been rounded up to ten places.
		{source.Column{Type: "int"}, "NUMBER", "2.0000000000", "CAST(N'1' AS int)"},
		{source.Column{Type: "int"}, "DECIMAL(38,10)", "2.0000000000", "CAST(N'1' AS int)"},
		{source.Column{Type: "tinyint"}, "NUMBER", "0.0000000000", "CAST(N'0' AS tinyint)"},
		{source.Column{Type: "int"}, "NUMBER(18,2)", "7.25", "CAST(N'7' AS int)"},
		{source.Column{Type: "datetime2", Scale: 3}, "TIMESTAMP(6)", at, "CAST(N'2026-12-20 10:42:58.129000' AS datetime2(3))"},
		{source.Column{Type: "int"}, "int) OR (1=1", "7", "CAST(N'7' AS int)"},
	} {
		c.column.Name = "c"
		got := source.SQLServerSelect(object, []source.Column{c.column}, &source.Start{Column: c.column, Value: c.value, ReadAs: c.was})
		if want := "SELECT [c] FROM [dbo].[orders] WHERE [c] >= " + c.start; got != want {
			t.Errorf("SQL Server, %s to %s:\n got %s\nwant %s", c.was, c.column.Type, got, want)
		}
	}
	ora, err := source.ParseOracleObject("sales.orders")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		column     source.Column
		was, value string
		start      string
	}{
		{source.Column{Type: "NUMBER", Precision: 10}, "NUMBER(10,2)", "1.51", "1"},
		{source.Column{Type: "NUMBER", Precision: 10}, "DECIMAL(10,2)", "-1.49", "-2"},
		{source.Column{Type: "NUMBER", Precision: 10, Scale: -2}, "NUMBER(10,0)", "1299", "1200"},
		{source.Column{Type: "NUMBER", Scale: 3}, "NUMBER(10,2)", "1.49", "1.490"},
		// What was rounded when it was read is given back first, whatever the
		// column is now; what was not is left alone.
		{source.Column{Type: "NUMBER", Precision: 20, Scale: 3}, "NUMBER", "2.0005000000", "2.000"},
		{source.Column{Type: "NUMBER", Precision: 4, Scale: 1}, "NUMBER(5,40)", "0", "-0.1"},
		{source.Column{Type: "NUMBER", Unconstrained: true}, "NUMBER(10,2)", "1.49", "1.49"},
		{source.Column{Type: "NUMBER", Unconstrained: true}, "DECIMAL(38,10)", "1.4900000000", "1.4900000000 - 5E-11"},
		{source.Column{Type: "DATE"}, "TIMESTAMP(6)", at, "TO_DATE('2026-12-20 10:42:58', 'YYYY-MM-DD HH24:MI:SS')"},
		{source.Column{Type: "TIMESTAMP(2)"}, "TIMESTAMP(6)", at, "TO_TIMESTAMP('2026-12-20 10:42:58.120000', 'YYYY-MM-DD HH24:MI:SS.FF6')"},
		{source.Column{Type: "TIMESTAMP(9)"}, "DATE", at, "TO_TIMESTAMP('" + at + "', 'YYYY-MM-DD HH24:MI:SS.FF6')"},
	} {
		c.column.Name = "C"
		got := source.OracleSelect(ora, []source.Column{c.column}, &source.Start{Column: c.column, Value: c.value, ReadAs: c.was})
		// How the column is read is not this test's.
		if _, start, _ := strings.Cut(got, " WHERE "); start != `"C" >= `+c.start {
			t.Errorf("Oracle, %s to %s:\n got %s\nwant %s", c.was, c.column.Type, start, c.start)
		}
	}
}

// A value recorded from a wider type may be one the column's type cannot hold
// now: a filter made from it would be an error on every run.
func TestWhetherAColumnsTypeCanHoldAValue(t *testing.T) {
	const ten = "2026-12-20 10:00:00.000000"
	for _, c := range []struct {
		column     source.Column
		fits, over []string
	}{
		{source.Column{Type: "tinyint"}, []string{"0", "255", "254.2"}, []string{"256", "255.2", "-1"}},
		{source.Column{Type: "smallint"}, []string{"32767", "-32768"}, []string{"32768", "-32769"}},
		{source.Column{Type: "int"}, []string{"2147483647", "-2147483648"}, []string{"2147483648", "-2147483649"}},
		{source.Column{Type: "bigint"}, []string{"9223372036854775807", "-9223372036854775808"}, []string{"9223372036854775808"}},
		{source.Column{Type: "smallmoney"}, []string{"214748.3647", "-214748.3648"}, []string{"214748.3648"}},
		{source.Column{Type: "money"}, []string{"922337203685477.5807"}, []string{"922337203685477.5808"}},
		{source.Column{Type: "decimal", Precision: 4, Scale: 2}, []string{"99.99", "-99.99", "99.981"}, []string{"100", "-100", "99.996"}},
		{source.Column{Type: "NUMBER", Precision: 3}, []string{"999"}, []string{"1000", "999.9"}},
		{source.Column{Type: "NUMBER", Precision: 3, Scale: -2}, []string{"99900"}, []string{"100000"}},
		{source.Column{Type: "NUMBER", Scale: 10}, []string{"9999999999999999999999999999.5"}, []string{"10000000000000000000000000000"}},
		{source.Column{Type: "NUMBER", Unconstrained: true}, []string{"99999999999999999999999999999999999999"}, nil},
		{source.Column{Type: "smalldatetime"}, []string{ten, "1900-01-01 00:00:00.000000"}, []string{"1899-12-31 23:59:59.000000", "2079-06-07 00:00:00.000000"}},
		{source.Column{Type: "datetime"}, []string{ten, "1753-01-01 00:00:00.000000"}, []string{"1752-12-31 00:00:00.000000"}},
		{source.Column{Type: "datetime2", Scale: 3}, []string{ten, "0001-01-01 00:00:00.000000"}, nil},
		{source.Column{Type: "date"}, []string{ten}, nil},
		{source.Column{Type: "DATE"}, []string{ten}, nil},
		{source.Column{Type: "timestamp"}, []string{"00000000000007D1"}, nil},
	} {
		for want, values := range map[bool][]string{true: c.fits, false: c.over} {
			for _, value := range values {
				if got := source.HoldsWatermark(c.column, value); got != want {
					t.Errorf("%s(%d,%d) holds %s: %t, want %t", c.column.Type, c.column.Precision, c.column.Scale, value, got, want)
				}
			}
		}
	}
}

func text(s string) *string { return &s }

// savedWatermarks are the watermarks the documents in testdata/load_state
// must give, by format and by file. The documents were written by hand from
// docs/maintainers/changing-the-records.md, and not by scoot.
//
// Once a release writes a format its documents are never edited: load state
// already recorded holds it. A failure here then means that scoot can no
// longer read it, or writes something else under the same number. Put it
// back, and make the change a new format.
var savedWatermarks = map[int]map[string]source.Watermark{
	1: {
		"watermark-format-1-number.json": {
			Column: "Change_No", Family: source.FamilyNumber, SourceType: "NUMBER(18,2)", Value: text("-1204000.50"),
			Source: "warehouse", Reads: "SALES.ORDER_LINES",
		},
		"watermark-format-1-decimal-places.json": {
			Column: "share", Family: source.FamilyNumber, SourceType: "decimal(5,5)", Value: text("0.50000"),
			Source: "erp", Reads: "dbo.orders",
		},
		"watermark-format-1-datetime.json": {
			Column: "changed_at", Family: source.FamilyDatetime, SourceType: "datetime2(3)", Value: text("2026-12-20 10:00:00.123000"),
			Source: "erp", Reads: "dbo.orders",
		},
		"watermark-format-1-rowversion.json": {
			Column: "row_ver", Family: source.FamilyRowversion, SourceType: "timestamp", Value: text("00000000000A07D1"),
			Source: "erp", Reads: `[Sales Data].dbo.[Région "x"]`,
		},
		"watermark-format-1-no-value.json": {
			Column: "changed_at", Family: source.FamilyDatetime, SourceType: "DATE", Source: "warehouse", Reads: "ORDERS",
		},
		"watermark-format-1-query.json": {
			Column: "changed_at", Family: source.FamilyDatetime, SourceType: "TIMESTAMP", Value: text("2026-12-20 10:00:00.000000"),
			Source: "warehouse", Reads: "ced4bd047a573ee9009f622e112fcf5425e2cff92757ebb23fbdb6c14d76a56d",
		},
	},
}

func savedWatermark(t *testing.T, name string) string {
	t.Helper()
	document, err := os.ReadFile(filepath.Join("testdata", "load_state", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(document)
}

// Every format scoot ever wrote is read for ever, so each has a saved
// document here for each type family, and one with no value.
func TestEveryFormatOfTheWatermarkIsStillRead(t *testing.T) {
	for format := 1; format <= source.WatermarkFormat; format++ {
		saved := map[string]bool{}
		for _, w := range savedWatermarks[format] {
			saved[string(w.Family)] = true
			if w.Value == nil {
				saved["no value"] = true
			}
		}
		for _, kind := range []string{string(source.FamilyNumber), string(source.FamilyDatetime), string(source.FamilyRowversion), "no value"} {
			if !saved[kind] {
				t.Errorf("format %d has no saved document for %s: write one by hand, from its description in docs/maintainers/changing-the-records.md, and add what it must give to savedWatermarks", format, kind)
			}
		}
	}
	for format, documents := range savedWatermarks {
		for name, want := range documents {
			got, err := source.ReadWatermark(int64(format), savedWatermark(t, name))
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%s gives\n%+v, %v; want\n%+v", name, got, err, want)
			}
		}
	}
}

// What scoot writes is the format as it is described: the saved documents
// again, but for white space and the order of the keys.
func TestAWatermarkIsWrittenInTheFormatOfTheSavedDocuments(t *testing.T) {
	for name, w := range savedWatermarks[source.WatermarkFormat] {
		written, err := w.Document()
		if err != nil {
			t.Fatal(err)
		}
		var got, want any
		if err := json.Unmarshal([]byte(written), &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(savedWatermark(t, name)), &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s is written as\n%s", name, written)
		}
	}
}

// A document that cannot be read says why. So does one whose value is not
// written as its family's are: the value goes into a statement.
func TestAWatermarkThatIsNotOfItsFormatIsNotRead(t *testing.T) {
	with := func(old, changed string) string {
		const good = `{"column":"id","family":"number","source_type":"int","value":"5","source":"src","reads":"dbo.orders"}`
		if !strings.Contains(good, old) {
			t.Fatalf("%q is not in the document", old)
		}
		return strings.Replace(good, old, changed, 1)
	}
	good := with("", "")
	if _, err := source.ReadWatermark(1, good); err != nil {
		t.Fatal(err)
	}
	value := func(family, value string) string {
		return strings.Replace(with(`"number"`, `"`+family+`"`), `"5"`, `"`+value+`"`, 1)
	}
	for _, c := range []struct {
		format   int64
		document string
		says     string
	}{
		{int64(source.WatermarkFormat) + 1, good, fmt.Sprintf("format %d", source.WatermarkFormat+1)},
		{0, good, "format 0"},
		{1, "", "JSON"},
		{1, good[:20], "JSON"},
		{1, good + good, "JSON"},
		{1, "null", "no column"},
		{1, with(`"column":"id",`, ""), "no column"},
		{1, with(`"family":"number",`, ""), "no family"},
		{1, with(`"source_type":"int",`, ""), "no source_type"},
		{1, with(`"value":"5",`, ""), "no value"},
		{1, with(`"source":"src",`, ""), "no source"},
		{1, with(`,"reads":"dbo.orders"`, ""), "no reads"},
		{1, with(`}`, `,"more":1}`), "more"},
		{1, value("colour", "5"), "colour"},
		{1, value("number", "5 OR 1=1"), "5 OR 1=1"},
		{1, value("number", "1e5"), "1e5"},
		{1, value("datetime", "2026-12-20 10:00:00"), "2026-12-20 10:00:00"},
		{1, value("datetime", "2026-02-30 10:00:00.000000"), "2026-02-30"},
		{1, value("rowversion", "7D1"), "7D1"},
		{1, value("rowversion", "00000000000007d1"), "7d1"},
	} {
		if _, err := source.ReadWatermark(c.format, c.document); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("format %d, %s: %v; want an error that says %q", c.format, c.document, err, c.says)
		}
	}
}

// A range of the column is read besides the rows from the start, both of its
// ends included. The ends are values scoot read, and a read can cut a value
// down or round it: the low end is written as a start is, never above the row
// it came from, and the high end never below (#321, section 3).
func TestARangeIsReadBesidesTheRowsFromTheStart(t *testing.T) {
	const low, high, start = "2026-12-01 10:00:00.123456", "2026-12-03 09:00:00.654321", "2026-12-19 00:00:00.000000"
	object, err := source.ParseSQLServerObject("dbo.orders")
	if err != nil {
		t.Fatal(err)
	}
	ora, err := source.ParseOracleObject("sales.orders")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		column           source.Column
		start, low, high string
		where            string
	}{
		{source.Column{Type: "int"}, "100", "5", "9", "[c] >= CAST(N'100' AS int) OR ([c] >= CAST(N'5' AS int) AND [c] <= CAST(N'9' AS int))"},
		{source.Column{Type: "decimal", Precision: 9, Scale: 2, Nullable: true}, "100.00", "5.25", "9.75",
			"[c] >= CAST(N'100.00' AS decimal(9,2)) OR [c] IS NULL OR ([c] >= CAST(N'5.25' AS decimal(9,2)) AND [c] <= CAST(N'9.75' AS decimal(9,2)))"},
		{source.Column{Type: "date"}, start, low, high, "[c] >= CAST(N'2026-12-19' AS date) OR ([c] >= CAST(N'2026-12-01' AS date) AND [c] <= CAST(N'2026-12-03' AS date))"},
		{source.Column{Type: "datetime"}, start, low, high,
			"[c] >= CAST(CAST(N'" + start + "' AS datetime2(6)) AS datetime) OR ([c] >= CAST(CAST(N'" + low + "' AS datetime2(6)) AS datetime) AND [c] <= CAST(CAST(N'" + high + "' AS datetime2(6)) AS datetime))"},
		{source.Column{Type: "datetime2", Scale: 3}, start, low, high,
			"[c] >= CAST(N'" + start + "' AS datetime2(3)) OR ([c] >= CAST(N'" + low + "' AS datetime2(3)) AND [c] <= CAST(N'" + high + "' AS datetime2(3)))"},
		// A seventh digit is cut off as the value is read: the high end takes in
		// every value that was cut down to it.
		{source.Column{Type: "datetime2", Scale: 7}, start, low, high,
			"[c] >= CAST(N'" + start + "' AS datetime2(7)) OR ([c] >= CAST(N'" + low + "' AS datetime2(7)) AND [c] <= CAST(N'" + high + "9' AS datetime2(7)))"},
		{source.Column{Type: "rowversion"}, "00000000000007D1", "0000000000000011", "00000000000000FF",
			"[c] >= 0x00000000000007D1 OR ([c] >= 0x0000000000000011 AND [c] <= 0x00000000000000FF)"},
	} {
		c.column.Name = "c"
		from := &source.Start{Column: c.column, Value: c.start, Also: []source.Range{{Low: c.low, High: c.high}}}
		got := source.SQLServerSelect(object, []source.Column{c.column}, from)
		if want := "SELECT [c] FROM [dbo].[orders] WHERE " + c.where; got != want {
			t.Errorf("SQL Server %s:\n got %s\nwant %s", c.column.Type, got, want)
		}
	}
	date := func(at string) string { return "TO_DATE('" + at[:19] + "', 'YYYY-MM-DD HH24:MI:SS')" }
	timestamp := func(at string) string { return "TO_TIMESTAMP('" + at + "', 'YYYY-MM-DD HH24:MI:SS.FF6')" }
	for _, c := range []struct {
		column           source.Column
		start, low, high string
		where            string
	}{
		{source.Column{Type: "NUMBER", Precision: 10, Nullable: true}, "100", "5", "9", `"C" >= 100 OR "C" IS NULL OR ("C" >= 5 AND "C" <= 9)`},
		// Rounded as it is read, which can be up or down: half of the last
		// place is given back at each end.
		{source.Column{Type: "NUMBER", Unconstrained: true}, "100", "1.5", "2.5", `"C" >= 100 - 5E-11 OR ("C" >= 1.5 - 5E-11 AND "C" <= 2.5 + 5E-11)`},
		{source.Column{Type: "NUMBER", Precision: 5, Scale: 40}, "1", "0", "0", `"C" >= 1 - 5E-39 OR ("C" >= 0 - 5E-39 AND "C" <= 0 + 5E-39)`},
		{source.Column{Type: "DATE"}, start, low, high, `"C" >= ` + date(start) + ` OR ("C" >= ` + date(low) + ` AND "C" <= ` + date(high) + `)`},
		{source.Column{Type: "TIMESTAMP(6)"}, start, low, high, `"C" >= ` + timestamp(start) + ` OR ("C" >= ` + timestamp(low) + ` AND "C" <= ` + timestamp(high) + `)`},
		// Digits past the sixth are cut off as the value is read.
		{source.Column{Type: "TIMESTAMP(9)"}, start, low, high,
			`"C" >= ` + timestamp(start) + ` OR ("C" >= ` + timestamp(low) + ` AND "C" <= TO_TIMESTAMP('` + high + `999', 'YYYY-MM-DD HH24:MI:SS.FF9'))`},
	} {
		c.column.Name = "C"
		from := &source.Start{Column: c.column, Value: c.start, Also: []source.Range{{Low: c.low, High: c.high}}}
		got := source.OracleSelect(ora, []source.Column{c.column}, from)
		if want := ` FROM "SALES"."ORDERS" WHERE ` + c.where; !strings.HasSuffix(got, want) {
			t.Errorf("Oracle %s:\n got %s\nwant it to end %s", c.column.Type, got, want)
		}
	}
	// After the column changed type within its family the start, which was
	// read as the old type, is cut down to the new one. The ends of a range
	// were read from the column as it is now, and are written as its type has
	// them.
	changed := source.Column{Name: "c", Type: "datetime"}
	got := source.SQLServerSelect(object, []source.Column{changed}, &source.Start{Column: changed, Value: start[:20] + "123456", ReadAs: "datetime2(7)", Also: []source.Range{{Low: low, High: high}}})
	if want := "SELECT [c] FROM [dbo].[orders] WHERE [c] >= CAST(CAST(N'" + start[:20] + "120000' AS datetime2(6)) AS datetime) OR ([c] >= CAST(CAST(N'" + low + "' AS datetime2(6)) AS datetime) AND [c] <= CAST(CAST(N'" + high + "' AS datetime2(6)) AS datetime))"; got != want {
		t.Errorf("SQL Server, a datetime that was a datetime2(7):\n got %s\nwant %s", got, want)
	}
	whole := source.Column{Name: "c", Type: "int"}
	got = source.SQLServerSelect(object, []source.Column{whole}, &source.Start{Column: whole, Value: "10.99", ReadAs: "decimal(9,2)", Also: []source.Range{{Low: "-20", High: "1"}}})
	if want := "SELECT [c] FROM [dbo].[orders] WHERE [c] >= CAST(N'10' AS int) OR ([c] >= CAST(N'-20' AS int) AND [c] <= CAST(N'1' AS int))"; got != want {
		t.Errorf("SQL Server, an int that was a decimal:\n got %s\nwant %s", got, want)
	}
	// An Oracle NUMBER that has no precision now is rounded as it is read,
	// whatever it was when the start was recorded: each end gives that back.
	rounded := source.Column{Name: "C", Type: "NUMBER", Unconstrained: true}
	got = source.OracleSelect(ora, []source.Column{rounded}, &source.Start{Column: rounded, Value: "10.49", ReadAs: "NUMBER(10,2)", Also: []source.Range{{Low: "-20.99", High: "1.51"}}})
	if want := ` WHERE "C" >= 10.49 OR ("C" >= -20.99 - 5E-11 AND "C" <= 1.51 + 5E-11)`; !strings.HasSuffix(got, want) {
		t.Errorf("Oracle, a NUMBER that was a NUMBER(10,2):\n got %s\nwant it to end %s", got, want)
	}
	// And one with three places now, whose start was rounded as it was read,
	// is not: its ends are the column's own values.
	places := source.Column{Name: "C", Type: "NUMBER", Precision: 20, Scale: 3}
	got = source.OracleSelect(ora, []source.Column{places}, &source.Start{Column: places, Value: "2.0005000000", ReadAs: "NUMBER", Also: []source.Range{{Low: "1.000", High: "1.999"}}})
	if want := ` WHERE "C" >= 2.000 OR ("C" >= 1.000 AND "C" <= 1.999)`; !strings.HasSuffix(got, want) {
		t.Errorf("Oracle, a NUMBER(20,3) that was a NUMBER:\n got %s\nwant it to end %s", got, want)
	}
	stamp := source.Column{Name: "C", Type: "TIMESTAMP(9)"}
	got = source.OracleSelect(ora, []source.Column{stamp}, &source.Start{Column: stamp, Value: start, ReadAs: "TIMESTAMP(6)", Also: []source.Range{{Low: low, High: high}}})
	if want := ` WHERE "C" >= ` + timestamp(start) + ` OR ("C" >= ` + timestamp(low) + ` AND "C" <= TO_TIMESTAMP('` + high + `999', 'YYYY-MM-DD HH24:MI:SS.FF9'))`; !strings.HasSuffix(got, want) {
		t.Errorf("Oracle, a TIMESTAMP(9) that was a TIMESTAMP(6):\n got %s\nwant it to end %s", got, want)
	}
	// Two ranges are two more alternatives.
	id := source.Column{Name: "c", Type: "int"}
	got = source.SQLServerSelect(object, []source.Column{id}, &source.Start{Column: id, Value: "100", Also: []source.Range{{Low: "1", High: "2"}, {Low: "7", High: "7"}}})
	if want := "SELECT [c] FROM [dbo].[orders] WHERE [c] >= CAST(N'100' AS int) OR ([c] >= CAST(N'1' AS int) AND [c] <= CAST(N'2' AS int)) OR ([c] >= CAST(N'7' AS int) AND [c] <= CAST(N'7' AS int))"; got != want {
		t.Errorf("two ranges:\n got %s\nwant %s", got, want)
	}
}
