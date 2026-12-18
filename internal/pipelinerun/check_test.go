package pipelinerun

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
)

// staged is a DuckDB holding one staged extract, the table "stage", made
// from the given SELECT.
func staged(t *testing.T, query string) *sql.DB {
	t.Helper()
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`CREATE TABLE "stage" AS ` + query); err != nil {
		t.Fatal(err)
	}
	return db
}

// found is what a check found, one violation a line: the column, the kind
// of test, the offending rows and the values shown.
func found(t *testing.T, db *sql.DB, def definition.Definition, page *definition.CodePage) []string {
	t.Helper()
	violations, err := Check(context.Background(), db, "stage", def, page)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, v := range violations {
		line := fmt.Sprintf("%s %s %d: %s", v.Check.Column, v.Check.Kind, v.Rows, strings.Join(v.Values, "|"))
		if v.More {
			line += "|more"
		}
		out = append(out, line)
	}
	return out
}

func column(name, typ string) definition.Column {
	return definition.Column{Name: name, Type: typ, Nullable: true}
}

func override(t *testing.T, name, typ string) definition.Column {
	t.Helper()
	w, err := definition.ParseWritableType(typ)
	if err != nil {
		t.Fatal(err)
	}
	return definition.Column{Name: name, Type: w.String(), Nullable: true, Overridden: true, Declared: &w}
}

func same(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the violations:\n got %q\nwant %q", got, want)
	}
}

// nvarchar counts UTF-16 code units, so a character above U+FFFF counts
// twice; varchar counts characters; binary counts bytes.
func TestAValueLongerThanItsColumnIsAViolation(t *testing.T) {
	db := staged(t, `SELECT * FROM (VALUES
		('ab', 'ééé', '\x01\x02'::BLOB),
		('😀', 'abc', '\x01'::BLOB),
		('abc', 'abcd', '\x01\x02\x03'::BLOB),
		('😀😀', NULL, NULL),
		('a😀', 'ééé', NULL)) t(n, v, b)`)
	def := definition.Definition{Columns: []definition.Column{
		column("n", "nvarchar(2)"), column("v", "varchar(3) COLLATE Latin1_General_CI_AS"), column("b", "varbinary(2)"),
	}}
	same(t, found(t, db, def, nil), []string{
		"n length 3: abc|a😀|😀😀",
		"v length 1: abcd",
		"b length 1: 0x010203",
	})
}

func TestANULLInANonNullableColumnIsAViolation(t *testing.T) {
	db := staged(t, `SELECT * FROM (VALUES (1, 'a'), (NULL, 'b'), (NULL, NULL)) t(id, name)`)
	def := definition.Definition{Columns: []definition.Column{
		{Name: "id", Type: "int", Nullable: false, Overridden: true}, column("name", "nvarchar(5)"),
	}}
	same(t, found(t, db, def, nil), []string{"id null 2: "})
}

// Each date and time type has its own range; the first and last values a
// type holds pass.
func TestADateOutsideItsTargetTypesRangeIsAViolation(t *testing.T) {
	db := staged(t, `SELECT d::DATE AS d, ts::TIMESTAMP AS d2, ts::TIMESTAMP AS dt, ts::TIMESTAMP AS sdt FROM (VALUES
		('0001-01-01', '0001-01-01 00:00:00'),
		('9999-12-31', '9999-12-31 23:59:59.999999'),
		('0044-03-15 (BC)', '0044-03-15 (BC) 12:00:00'),
		('1752-12-31', '1752-12-31 23:59:59.999999'),
		('1753-01-01', '1753-01-01 00:00:00'),
		('1899-12-31', '1899-12-31 23:59:59'),
		('1900-01-01', '1900-01-01 00:00:00'),
		('2079-06-06', '2079-06-06 23:59:29'),
		('2079-06-07', '2079-06-07 00:00:00'),
		(NULL, NULL)) t(d, ts)`)
	def := definition.Definition{Columns: []definition.Column{
		column("d", "date"), column("d2", "datetime2(6)"), column("dt", "datetime"), column("sdt", "smalldatetime"),
	}}
	same(t, found(t, db, def, nil), []string{
		"d range 1: 0044-03-15 (BC)",
		"d2 range 1: 0044-03-15 (BC) 12:00:00",
		"dt range 4: 0001-01-01 00:00:00|0044-03-15 (BC) 12:00:00|1752-12-31 23:59:59.999999|9999-12-31 23:59:59.999999",
		"sdt range 7: 0001-01-01 00:00:00|0044-03-15 (BC) 12:00:00|1752-12-31 23:59:59.999999|1753-01-01 00:00:00|1899-12-31 23:59:59|more",
	})
}

// A value that cannot be converted to the declared type is a violation, and
// the column's other tests wait for a run in which it converts.
func TestAValueThatDoesNotConvertToTheDeclaredTypeIsAViolation(t *testing.T) {
	db := staged(t, `SELECT * FROM (VALUES ('42', 12, 'x', 1.5), ('many', 300, 'yz', 2.5), (NULL, NULL, 'wxyz', NULL), ('7.5', -1, '', 99999.99)) t(qty, small, code, amount)`)
	def := definition.Definition{Columns: []definition.Column{
		override(t, "qty", "int"), override(t, "small", "tinyint"), override(t, "code", "varchar(2)"), override(t, "amount", "decimal(5,1)"),
	}}
	def.Columns[0].Nullable = false
	same(t, found(t, db, def, nil), []string{
		"qty conversion 1: many",
		"qty null 1: ",
		"small conversion 2: -1|300",
		"code length 1: wxyz",
		"amount conversion 1: 99999.99",
	})
}

// Loss of precision is not a violation: a narrower scale rounds, and the
// staged column is left holding the declared type.
func TestLossOfPrecisionIsNotAViolationAndTheColumnIsConverted(t *testing.T) {
	db := staged(t, `SELECT * FROM (VALUES (12.345, '2024-02-29 13:45:10.123456'::TIMESTAMP, '42'), (-0.005, '1999-12-31 23:59:59.999999'::TIMESTAMP, NULL)) t(amount, seen, qty)`)
	def := definition.Definition{Columns: []definition.Column{
		override(t, "amount", "decimal(10,2)"), override(t, "seen", "smalldatetime"), override(t, "qty", "int"),
	}}
	same(t, found(t, db, def, nil), nil)
	var types, amounts string
	err := db.QueryRow(`SELECT (SELECT string_agg(typeof(amount) || ' ' || typeof(seen) || ' ' || typeof(qty), '') FROM (SELECT * FROM "stage" LIMIT 1)),
		(SELECT string_agg(CAST(amount AS VARCHAR), ' ' ORDER BY amount) FROM "stage")`).Scan(&types, &amounts)
	if err != nil {
		t.Fatal(err)
	}
	if types != "DECIMAL(10,2) TIMESTAMP INTEGER" || amounts != "-0.01 12.35" {
		t.Errorf("the staged columns are %s holding %s", types, amounts)
	}
}

// One regular expression finds any character the code page lacks, a
// character above U+FFFF included, in an overridden char or varchar
// column, however long the value.
func TestACharacterOutsideTheCodePageIsAViolation(t *testing.T) {
	long := strings.Repeat("abc def ", 40)
	db := staged(t, fmt.Sprintf(`SELECT * FROM (VALUES
		('café', 'café'), ('line
two', 'Ω'), ('Ωmega', NULL), ('😀', 'x'), ('a𝄞b', 'x'), ('𠀀', 'x'), ('%[1]s', 'x'), ('%[1]sŁ', 'x'), (NULL, 'x'), ('', 'x')) t(name, kept)`, long))
	holds := []int{'\n', 0xE9}
	for c := ' '; c <= '~'; c++ {
		holds = append(holds, int(c))
	}
	page := &definition.CodePage{Number: 1252, Database: "db", Collation: "Latin1_General_CI_AS", Holds: holds}
	def := definition.Definition{Columns: []definition.Column{
		override(t, "name", "varchar(400)"), column("kept", "varchar(10) COLLATE Greek_CI_AS"),
	}}
	same(t, found(t, db, def, page), []string{
		"name code_page 5: " + long + "Ł|a𝄞b|Ωmega|😀|𠀀",
	})
}

// A failure shows up to five distinct offending values and counts every
// offending row.
func TestAViolationShowsUpToFiveDistinctValuesAndCountsEveryRow(t *testing.T) {
	db := staged(t, `SELECT 'value ' || (i % 7) AS name FROM range(21) t(i)`)
	def := definition.Definition{Columns: []definition.Column{column("name", "nvarchar(3)")}}
	same(t, found(t, db, def, nil), []string{"name length 21: value 0|value 1|value 2|value 3|value 4|more"})
}
