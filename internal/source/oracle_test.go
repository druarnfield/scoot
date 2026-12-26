package source_test

import (
	"testing"

	"github.com/druarnfield/scoot/internal/source"
)

func TestAnOracleObjectIsReadAsOracleReadsANameInSQL(t *testing.T) {
	cases := []struct {
		written, owner, name, quoted string
	}{
		{"orders", "", "ORDERS", `"ORDERS"`},
		{"ORDERS", "", "ORDERS", `"ORDERS"`},
		{"fin.gl_lines", "FIN", "GL_LINES", `"FIN"."GL_LINES"`},
		{`fin."Mixed Case"`, "FIN", "Mixed Case", `"FIN"."Mixed Case"`},
		{`"lower"."a.b"`, "lower", "a.b", `"lower"."a.b"`},
		{" FIN . GL_LINES ", "FIN", "GL_LINES", `"FIN"."GL_LINES"`},
	}
	for _, c := range cases {
		got, err := source.ParseOracleObject(c.written)
		if err != nil {
			t.Errorf("%q: %v", c.written, err)
			continue
		}
		if got.Owner != c.owner || got.Name != c.name || got.Quoted() != c.quoted {
			t.Errorf("%q: owner %q, name %q, quoted %s; want %q, %q, %s", c.written, got.Owner, got.Name, got.Quoted(), c.owner, c.name, c.quoted)
		}
	}
	for _, bad := range []string{"", "a.b.c", "fin.", ".orders", `fin."orders`, "fin..orders", "two words", `a"b`} {
		if _, err := source.ParseOracleObject(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// The generated SELECT names every column in order, in Oracle's SQL, with the
// read expressions of the step 1 spec's section 6 and the three the Go
// drivers spec #209 adds, and every other column as it is. Beside each LOB
// is a hidden column that tells an empty one from NULL, under a name no
// column has.
func TestTheOracleSelectUsesTheReadExpressions(t *testing.T) {
	object, err := source.ParseOracleObject("fin.gl_lines")
	if err != nil {
		t.Fatal(err)
	}
	got := source.OracleSelect(object, []source.Column{
		{Name: "ID", Type: "NUMBER", Precision: 10},
		{Name: "Mixed Case", Type: "VARCHAR2", Length: 20},
		{Name: "BOOKED", Type: "DATE"},
		{Name: "T6", Type: "TIMESTAMP(6)", Scale: 6},
		{Name: "T7", Type: "TIMESTAMP(7)", Scale: 7},
		{Name: "T9", Type: "TIMESTAMP(9)", Scale: 9},
		{Name: "TL0", Type: "TIMESTAMP(0) WITH LOCAL TIME ZONE"},
		{Name: "TL6", Type: "TIMESTAMP(6) WITH LOCAL TIME ZONE", Scale: 6},
		{Name: "TL7", Type: "TIMESTAMP(7) WITH LOCAL TIME ZONE", Scale: 7},
		{Name: "TL9", Type: "TIMESTAMP(9) WITH LOCAL TIME ZONE", Scale: 9},
		{Name: "DOC", Type: "XMLTYPE"},
		{Name: "F", Type: "FLOAT", Precision: 126},
		{Name: "BODY", Type: "CLOB"},
		{Name: "NOTES", Type: "NCLOB"},
		{Name: "SCAN", Type: "BLOB"},
		{Name: "RID", Type: "ROWID"},
		{Name: "URID", Type: "UROWID"},
		{Name: "JS", Type: "JSON"},
		{Name: "SCOOT_EMPTY_15", Type: "NUMBER"},
	}, nil)
	want := `SELECT "ID", "Mixed Case", "BOOKED", "T6", ` +
		`TO_CHAR("T7", 'SYYYY-MM-DD HH24:MI:SS.FF9') AS "T7", ` +
		`TO_CHAR("T9", 'SYYYY-MM-DD HH24:MI:SS.FF9') AS "T9", ` +
		`SYS_EXTRACT_UTC("TL0") AS "TL0", ` +
		`SYS_EXTRACT_UTC("TL6") AS "TL6", ` +
		`TO_CHAR(SYS_EXTRACT_UTC("TL7"), 'SYYYY-MM-DD HH24:MI:SS.FF9') AS "TL7", ` +
		`TO_CHAR(SYS_EXTRACT_UTC("TL9"), 'SYYYY-MM-DD HH24:MI:SS.FF9') AS "TL9", ` +
		`XMLSERIALIZE(CONTENT "DOC" AS CLOB NO INDENT) AS "DOC", ` +
		`"F", "BODY", NVL2("BODY", 0, 1) AS "SCOOT_EMPTY_13", ` +
		`"NOTES", NVL2("NOTES", 0, 1) AS "SCOOT_EMPTY_14", ` +
		`"SCAN", NVL2("SCAN", 0, 1) AS "SCOOT_EMPTY_15_", ` +
		`ROWIDTOCHAR("RID") AS "RID", ROWIDTOCHAR("URID") AS "URID", ` +
		`JSON_SERIALIZE("JS" RETURNING CLOB) AS "JS", "SCOOT_EMPTY_15" FROM "FIN"."GL_LINES"`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// A query is sent as written unless its result has a LOB, a row id or a
// JSON column. Then it is the source of a SELECT of every one of its
// columns, with the same hidden column and read expressions as a table's
// (ADR 0016). The line breaks keep a trailing comment of the query to
// itself.
func TestAnOracleQueryIsWrappedOnlyForALOBARowIDJSONOrALocalTimeZone(t *testing.T) {
	const query = "SELECT * FROM t -- newest last"
	plain := []source.Column{{Name: "ID", Type: "NUMBER"}, {Name: "D", Type: "DATE"}, {Name: "L", Type: "LONG"}, {Name: "X", Type: "TIMESTAMP WITH TIME ZONE"}}
	if got := source.OracleQuery(query, plain); got != query {
		t.Errorf("a query with none of them is sent as %s, want it as written", got)
	}
	got := source.OracleQuery(query, []source.Column{
		{Name: "ID", Type: "NUMBER"}, {Name: "Mixed Case", Type: "NCLOB"}, {Name: "B", Type: "BLOB"},
		{Name: "RID", Type: "ROWID"}, {Name: "U", Type: "UROWID"}, {Name: "JS", Type: "JSON"},
		{Name: "TL", Type: "TIMESTAMP WITH LOCAL TIME ZONE"},
	})
	want := `SELECT "ID", "Mixed Case", NVL2("Mixed Case", 0, 1) AS "SCOOT_EMPTY_2", "B", NVL2("B", 0, 1) AS "SCOOT_EMPTY_3", ` +
		`ROWIDTOCHAR("RID") AS "RID", ROWIDTOCHAR("U") AS "U", JSON_SERIALIZE("JS" RETURNING CLOB) AS "JS", ` +
		`SYS_EXTRACT_UTC("TL") AS "TL" FROM (` + "\n" + query + "\n)"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	for _, typ := range []string{"CLOB", "NCLOB", "BLOB", "ROWID", "UROWID", "JSON", "TIMESTAMP WITH LOCAL TIME ZONE"} {
		if got := source.OracleQuery(query, []source.Column{{Name: "C", Type: typ}}); got == query {
			t.Errorf("a query with a %s column is sent as written", typ)
		}
	}
}

// The companion of a date column is named for it, under a name no column
// of the extract has, whatever its case: DuckDB tells names apart by
// letters alone.
func TestTheCompanionOfAnOracleDateHasANameNoColumnHas(t *testing.T) {
	names := []string{"D", "d__printed", "E", "D__PRINTED_"}
	for name, want := range map[string]string{"D": "D__PRINTED__", "E": "E__PRINTED", "d__printed": "d__printed__PRINTED"} {
		if got := source.OracleCompanion(names, name); got != want {
			t.Errorf("the companion of %s is %s, want %s", name, got, want)
		}
	}
}
