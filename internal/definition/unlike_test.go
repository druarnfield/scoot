package definition_test

import (
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
)

// The target is asked about a key only when two values of one of its columns
// can be equal and not the same.
func TestOnlyAKeyWhoseValuesCanBeEqualAndUnlikeIsAskedAbout(t *testing.T) {
	t.Parallel()
	target := definition.Table{Database: "dw", Schema: "stg", Name: "lines"}
	for typ, want := range map[string]bool{
		"varchar(10) COLLATE Latin1_General_BIN2": true, "nvarchar(10)": true, "char(4)": true, "nchar(4)": true,
		"varbinary(8)": true, "float": true, "real": true,
		"int": false, "decimal(10,2)": false, "date": false, "datetime2(6)": false, "binary(8)": false, "uniqueidentifier": false,
	} {
		def := definition.Definition{Columns: []definition.Column{{Name: "id", Type: "int"}, {Name: "part", Type: typ}, {Name: "note", Type: "nvarchar(20)"}}}
		if got := definition.UnlikeKeys(target, definition.LoadTable(target), def, []string{"id", "part"}, 5) != ""; got != want {
			t.Errorf("a key of int and %s is asked about: %v, want %v", typ, got, want)
		}
		// Nor does a merge that keeps the newest row ask its load table.
		if got := definition.KeysInTwoWays(definition.LoadTable(target), def, []string{"id", "part"}, 5) != ""; got != want {
			t.Errorf("a key of int and %s is asked about within the extract: %v, want %v", typ, got, want)
		}
	}
}
