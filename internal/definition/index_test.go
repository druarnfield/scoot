package definition_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
)

func columns(pairs ...string) definition.Definition {
	var def definition.Definition
	for i := 0; i < len(pairs); i += 2 {
		def.Columns = append(def.Columns, definition.Column{Name: pairs[i], Type: pairs[i+1], Nullable: true})
	}
	return def
}

// The step 1 spec, section 5: a column named in clustered_index matches an
// extract column ignoring case, and everything scoot writes uses the
// extract's spelling.
func TestAClusteredIndexKeyTakesTheExtractsSpelling(t *testing.T) {
	def := columns("MONTH_START", "date", "Region", "nvarchar(40)", "amount", "decimal(18,2)")
	key, err := definition.ClusteredIndex(def, []string{"month_start", "REGION"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"MONTH_START", "Region"}; !reflect.DeepEqual(key, want) {
		t.Errorf("key = %v, want %v", key, want)
	}
	// No declared index is a heap.
	if key, err := definition.ClusteredIndex(def, nil); key != nil || err != nil {
		t.Errorf("no declared index gave %v, %v", key, err)
	}
	if key, err := definition.ClusteredIndex(def, []string{}); key != nil || err != nil {
		t.Errorf("an empty declared index gave %v, %v", key, err)
	}
}

// Section 5 "Clustered index": refused when a listed column is missing, is
// a max type, or the key exceeds 900 bytes.
func TestAClusteredIndexThatCannotBeBuiltIsRefused(t *testing.T) {
	def := columns(
		"id", "int",
		"body", "nvarchar(max)",
		"notes", "varchar(max) COLLATE Latin1_General_CI_AS",
		"blob", "varbinary(max)",
		"wide", "nvarchar(450)",
		"code", "char(2) COLLATE Latin1_General_CI_AS",
	)
	for _, tc := range []struct {
		name     string
		declared []string
		says     []string
	}{
		{"a missing column", []string{"id", "nope", "gone"}, []string{"columns nope, gone are not in the extract"}},
		{"a max type", []string{"body", "id", "NOTES", "blob"}, []string{
			"body (nvarchar(max))", "notes (varchar(max) COLLATE Latin1_General_CI_AS)", "blob (varbinary(max))", "max type"}},
		// nvarchar(450) is 900 bytes: with char(2) the key is 902.
		{"a key over 900 bytes", []string{"wide", "code"}, []string{"902 bytes", "900", "wide (nvarchar(450), 900 bytes)", "code (char(2) COLLATE Latin1_General_CI_AS, 2 bytes)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key, err := definition.ClusteredIndex(def, tc.declared)
			var invalid *definition.InvalidClusteredIndex
			if !errors.As(err, &invalid) {
				t.Fatalf("got %v, %v; want an InvalidClusteredIndex", key, err)
			}
			for _, s := range tc.says {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("the message does not say %q:\n%s", s, err)
				}
			}
		})
	}
	// Exactly 900 bytes is allowed.
	if _, err := definition.ClusteredIndex(def, []string{"wide"}); err != nil {
		t.Errorf("a 900 byte key was refused: %v", err)
	}
}

// The most bytes a key column can hold, by the type as the DDL writes it:
// the sizes SQL Server documents for each type.
func TestKeyBytesOfEveryTypeADefinitionWrites(t *testing.T) {
	for typ, want := range map[string]int{
		"bit": 1, "tinyint": 1, "smallint": 2, "int": 4, "bigint": 8,
		"money": 8, "smallmoney": 4, "real": 4, "float": 8, "float(24)": 4, "float(25)": 8, "float(53)": 8,
		"date": 3, "datetime": 8, "smalldatetime": 4, "uniqueidentifier": 16,
		"decimal(9,2)": 5, "decimal(10,0)": 9, "numeric(19,4)": 9, "decimal(20,4)": 13, "decimal(28,4)": 13, "numeric(38,10)": 17,
		"time": 5, "time(0)": 3, "time(2)": 3, "time(3)": 4, "time(4)": 4, "time(5)": 5, "time(7)": 5,
		"datetime2(0)": 6, "datetime2(2)": 6, "datetime2(3)": 7, "datetime2(4)": 7, "datetime2(5)": 8, "datetime2(6)": 8,
		"datetimeoffset(6)": 10, "datetimeoffset(2)": 8, "datetimeoffset(3)": 9,
		"char(10)": 10, "varchar(200) COLLATE Latin1_General_CI_AS": 200, "binary(8)": 8, "varbinary(64)": 64,
		"nchar(10)": 20, "nvarchar(200)": 400,
	} {
		def := columns("c", typ, "pad", "char(900)")
		// A key of the column and 900 bytes more is over by the column's
		// own size.
		_, err := definition.ClusteredIndex(def, []string{"c", "pad"})
		if err == nil || !strings.Contains(err.Error(), "c ("+typ+", "+bytesText(want)+")") {
			t.Errorf("%s: want %s, got: %v", typ, bytesText(want), err)
		}
	}
}

func bytesText(n int) string {
	if n == 1 {
		return "1 byte"
	}
	return fmt.Sprintf("%d bytes", n)
}

// Section 5 "Definition changes" and section 13: the clustered index is
// added, removed or altered; key columns match ignoring case, and their
// order counts.
func TestTheClusteredIndexIsComparedWithTheLiveTables(t *testing.T) {
	plain := func(cols ...string) *definition.Index {
		return &definition.Index{Name: "scoot_clustered", Columns: cols, Plain: true}
	}
	for _, tc := range []struct {
		name string
		live *definition.Index
		key  []string
		want *definition.Change
	}{
		{"a heap stays a heap", nil, nil, nil},
		{"the same key", plain("a", "b"), []string{"a", "b"}, nil},
		{"the same key in another case", plain("A", "b"), []string{"a", "B"}, nil},
		{"added", nil, []string{"a"}, &definition.Change{Change: engine.ChangeClusteredIndexChanged, ToIndex: []string{"a"}}},
		{"removed", plain("a"), nil, &definition.Change{Change: engine.ChangeClusteredIndexChanged, FromIndex: []string{"a"}}},
		{"another column", plain("a"), []string{"b"},
			&definition.Change{Change: engine.ChangeClusteredIndexChanged, FromIndex: []string{"a"}, ToIndex: []string{"b"}}},
		{"another order", plain("a", "b"), []string{"b", "a"},
			&definition.Change{Change: engine.ChangeClusteredIndexChanged, FromIndex: []string{"a", "b"}, ToIndex: []string{"b", "a"}}},
		// An index made by hand that scoot would not write (unique,
		// descending, a constraint's, columnstore) is rebuilt as declared.
		{"not as scoot writes it", &definition.Index{Name: "pk", Columns: []string{"a"}}, []string{"a"},
			&definition.Change{Change: engine.ChangeClusteredIndexChanged, FromIndex: []string{"a"}, ToIndex: []string{"a"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := definition.CompareIndex(tc.live, tc.key)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestClusteredIndexStatements(t *testing.T) {
	table := definition.Table{Database: "db", Schema: "s", Name: "t]x"}
	if got, want := definition.CreateClusteredIndex(table, []string{"a", "b]c"}),
		"CREATE CLUSTERED INDEX [scoot_clustered] ON [db].[s].[t]]x] ([a] ASC, [b]]c] ASC)"; got != want {
		t.Errorf("create:\n got %s\nwant %s", got, want)
	}
	if got, want := definition.DropClusteredIndex(table, definition.Index{Name: "ix]1", Plain: true}),
		"DROP INDEX [ix]]1] ON [db].[s].[t]]x]"; got != want {
		t.Errorf("drop:\n got %s\nwant %s", got, want)
	}
	// A constraint's index goes with its constraint.
	if got, want := definition.DropClusteredIndex(table, definition.Index{Name: "pk_t", Constraint: true}),
		"ALTER TABLE [db].[s].[t]]x] DROP CONSTRAINT [pk_t]"; got != want {
		t.Errorf("drop constraint:\n got %s\nwant %s", got, want)
	}
}

// The record of a pipeline run says what was done to the index.
func TestTheSummaryOfAnIndexChange(t *testing.T) {
	for want, c := range map[string]definition.Change{
		"added the clustered index on a, b":             {Change: engine.ChangeClusteredIndexChanged, ToIndex: []string{"a", "b"}},
		"removed the clustered index on a":              {Change: engine.ChangeClusteredIndexChanged, FromIndex: []string{"a"}},
		"changed the clustered index from a, b to b, a": {Change: engine.ChangeClusteredIndexChanged, FromIndex: []string{"a", "b"}, ToIndex: []string{"b", "a"}},
	} {
		if got := definition.Summary([]definition.Change{c}); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
