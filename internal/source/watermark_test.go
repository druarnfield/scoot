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
