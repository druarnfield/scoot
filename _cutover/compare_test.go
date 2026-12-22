//go:debug x509negativeserial=1

package cutover

import (
	"os"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/testdb"
)

func TestMain(m *testing.M) { os.Exit(testdb.Main(m)) }

func number(n int) *int { return &n }

// Bar (a): the same outcome, and on failure the same failure code.
func TestTheEndsOfTheTwoSidesAreCompared(t *testing.T) {
	loaded := ended{Outcome: "succeeded", Summary: "2 extracted"}
	refused := ended{Outcome: "failed", Code: "check_failed"}
	for _, c := range []struct {
		name          string
		before, after ended
		says          string
	}{
		{"both load", loaded, loaded, ""},
		{"both refuse with one code", refused, refused, ""},
		{"a refusal that became a load", refused, loaded, "before failed (check_failed), after succeeded"},
		{"a load that became a refusal", loaded, refused, "before succeeded, after failed (check_failed)"},
		{"another failure code", refused, ended{Outcome: "failed", Code: "load_failed"}, "after failed (load_failed)"},
		{"a server error number where there was none", refused, ended{Outcome: "failed", Code: "check_failed", Number: number(2628)}, "sql_error_number"},
		{"another change summary", loaded, ended{Outcome: "succeeded", Summary: "3 extracted"}, "3 extracted"},
	} {
		got := strings.Join(endDifferences(c.before, c.after), "\n")
		if (c.says == "") != (got == "") || !strings.Contains(got, c.says) {
			t.Errorf("%s: %q, want it to say %q", c.name, got, c.says)
		}
	}
}

// Bar (b): the definitions are identical column for column, with keys and
// indexes.
func TestTheDefinitionsOfTheTwoTargetsAreCompared(t *testing.T) {
	f := testdb.New(t)
	const base = "id int NOT NULL, amount decimal(18,4) NULL, name varchar(20) COLLATE Latin1_General_CI_AS NULL"
	f.Exec("CREATE TABLE " + f.Table("base") + " (" + base + ")")
	for _, c := range []struct{ name, columns, index, says string }{
		{"same", base, "", ""},
		{"type", strings.Replace(base, "int", "bigint", 1), "", "bigint"},
		{"precision", strings.Replace(base, "18,4", "19,4", 1), "", "precision 19"},
		{"scale", strings.Replace(base, "18,4", "18,3", 1), "", "scale 3"},
		{"length", strings.Replace(base, "(20)", "(21)", 1), "", "length 21"},
		{"nullability", strings.Replace(base, "int NOT NULL", "int NULL", 1), "", "id"},
		{"collation", strings.Replace(base, "Latin1_General_CI_AS", "Greek_CI_AS", 1), "", "Greek_CI_AS"},
		{"missing_column", "id int NOT NULL, amount decimal(18,4) NULL", "", "name"},
		{"column_order", "amount decimal(18,4) NULL, id int NOT NULL, name varchar(20) COLLATE Latin1_General_CI_AS NULL", "", "column 1"},
		{"with_index", base, "CREATE CLUSTERED INDEX ix ON %s (id)", "CLUSTERED"},
		{"primary_key", base, "ALTER TABLE %s ADD CONSTRAINT pk_213 PRIMARY KEY (id)", "primary key"},
	} {
		f.Exec("CREATE TABLE " + f.Table(c.name) + " (" + c.columns + ")")
		if c.index != "" {
			f.Exec(strings.Replace(c.index, "%s", f.Table(c.name), 1))
		}
		got := strings.Join(definitionDifferences(f, f.Table("base"), f.Table(c.name)), "\n")
		if (c.says == "") != (got == "") || !strings.Contains(got, c.says) {
			t.Errorf("%s: %q, want it to say %q", c.name, got, c.says)
		}
	}
	if got := definitionDifferences(f, f.Table("base"), f.Table("no_such")); len(got) != 1 || !strings.Contains(got[0], "only before has a target") {
		t.Errorf("a missing target: %q", got)
	}
	if got := definitionDifferences(f, f.Table("no_such"), f.Table("nor_this")); len(got) != 0 {
		t.Errorf("no target on either side: %q", got)
	}
}

// Bar (c): every row is in both targets equally often, by its bytes and not
// by a collation or a rendering.
func TestTheRowsOfTheTwoTargetsAreCompared(t *testing.T) {
	f := testdb.New(t)
	const columns = "(id int NULL, name nvarchar(max) NULL, ratio float NULL, seen datetime2(6) NULL)"
	const rows = "(1, N'one', 0.1, '2020-01-01'), (1, N'one', 0.1, '2020-01-01'), (2, NULL, NULL, NULL)"
	fill := func(name, values string) {
		f.Exec("CREATE TABLE " + f.Table(name) + " " + columns)
		f.Exec("INSERT INTO " + f.Table(name) + " VALUES " + values)
	}
	fill("base", rows)
	for _, c := range []struct{ name, values, says string }{
		{"same", "(2, NULL, NULL, NULL), (1, N'one', 0.1, '2020-01-01'), (1, N'one', 0.1, '2020-01-01')", ""},
		{"one_value", strings.Replace(rows, "N'one'", "N'two'", 1), "name"},
		{"letter_case", strings.Replace(rows, "N'one'", "N'One'", 1), "name"},
		{"trailing_space", strings.Replace(rows, "N'one'", "N'one '", 1), "name"},
		{"empty_for_null", strings.Replace(rows, "(2, NULL", "(2, N''", 1), "name"},
		{"last_bit", strings.Replace(rows, "0.1", "0.10000000000000002", 1), "ratio"},
		{"microsecond", strings.Replace(rows, "'2020-01-01'", "'2020-01-01 00:00:00.000001'", 1), "seen"},
		{"once_less", "(1, N'one', 0.1, '2020-01-01'), (2, NULL, NULL, NULL)", "3 rows before, 2 after"},
		{"another_copy", "(1, N'one', 0.1, '2020-01-01'), (2, NULL, NULL, NULL), (2, NULL, NULL, NULL)", "id"},
		{"values_swapped", "(2, N'one', 0.1, '2020-01-01'), (1, N'one', 0.1, '2020-01-01'), (1, NULL, NULL, NULL)", "each column holds the same values"},
	} {
		fill(c.name, c.values)
		got := strings.Join(rowDifferences(f, f.Table("base"), f.Table(c.name)), "\n")
		if (c.says == "") != (got == "") || !strings.Contains(got, c.says) {
			t.Errorf("%s: %q, want it to say %q", c.name, got, c.says)
		}
	}
}
