package definition_test

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/source"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// The statements a first run sends for its target, in the order it sends
// them: the schema, the load table, the rename that makes it the target.
func TestTheDDLOfAFirstRun(t *testing.T) {
	def, err := definition.FromSQLServerTable([]source.Column{
		{Name: "Year", Type: "smallint"},
		{Name: "Account Id", Type: "int"},
		{Name: "tiny", Type: "tinyint"},
		{Name: "big", Type: "bigint"},
		{Name: "amount", Type: "decimal", Precision: 18, Scale: 4},
		{Name: "rate", Type: "numeric", Precision: 9, Scale: 0},
		{Name: "name", Type: "nvarchar", Length: 80},
		{Name: "note", Type: "nvarchar", Length: -1},
		{Name: "booked_at", Type: "datetime2", Scale: 0},
		{Name: "exact_at", Type: "datetime2", Scale: 6},
		{Name: "closed", Type: "bit"},
		{Name: "odd]name", Type: "int"},
	})
	if err != nil {
		t.Fatal(err)
	}
	target := definition.Table{Database: "dw", Schema: "fact", Name: "activity"}
	load := definition.LoadTable(target)
	got := strings.Join([]string{
		definition.CreateSchema(target.Database, target.Schema),
		definition.DropTable(load),
		definition.CreateTable(load, def),
		definition.RenameTable(load, target.Name),
	}, ";\n") + ";\n"

	path := filepath.Join("testdata", "first_run.sql")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run the test with -update to write it)", err)
	}
	if got != string(want) {
		t.Errorf("the DDL differs:\n--- got\n%s\n--- want\n%s", got, want)
	}
}
