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
// read expressions of the step 1 spec's section 6 and every other column as
// it is.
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
	})
	want := `SELECT "ID", "Mixed Case", "BOOKED", "T6", ` +
		`TO_CHAR("T7", 'SYYYY-MM-DD HH24:MI:SS.FF9') AS "T7", ` +
		`TO_CHAR("T9", 'SYYYY-MM-DD HH24:MI:SS.FF9') AS "T9", ` +
		`SYS_EXTRACT_UTC("TL0") AS "TL0", ` +
		`SYS_EXTRACT_UTC("TL6") AS "TL6", ` +
		`TO_CHAR(SYS_EXTRACT_UTC("TL7"), 'SYYYY-MM-DD HH24:MI:SS.FF9') AS "TL7", ` +
		`TO_CHAR(SYS_EXTRACT_UTC("TL9"), 'SYYYY-MM-DD HH24:MI:SS.FF9') AS "TL9", ` +
		`XMLSERIALIZE(CONTENT "DOC" AS CLOB NO INDENT) AS "DOC", ` +
		`"F", "BODY" FROM "FIN"."GL_LINES"`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
