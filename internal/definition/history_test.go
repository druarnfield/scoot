package definition_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/source"
)

// savedDocuments are the entries the documents in testdata/definition_history
// must give, by file and by format. The documents were written by hand from
// docs/maintainers/changing-the-records.md, and not by scoot.
//
// Once a release writes a format its documents are never edited: entries
// already recorded hold it. A failure here then means that scoot can no
// longer read them, or writes something else under the same number. Put it
// back, and make the change a new format.
var savedDocuments = map[int]map[string]definition.HistoryEntry{
	1: {
		"format-1-clustered.json": {
			Columns: []definition.HistoryColumn{
				{Name: "Month", Type: "date", SourceType: "DATE"},
				{Name: "code", Type: "varchar(20)", Nullable: true, Collation: "Latin1_General_CI_AS", SourceType: "varchar(20)"},
				{Name: `Région <a> "b"`, Type: "nvarchar(max)", Nullable: true, SourceType: "CLOB"},
				{Name: "amount", Type: "decimal(18,4)", Nullable: true, SourceType: "NUMBER(18,4)"},
				{Name: "margin", Type: "float", Nullable: true},
			},
			ClusteredIndex: []string{"Month", "code"},
		},
		"format-1-heap.json": {
			Columns: []definition.HistoryColumn{{Name: "id", Type: "bigint", Nullable: true, SourceType: "bigint"}},
		},
	},
}

func savedDocument(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("testdata", "definition_history", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// Every format scoot ever wrote is read for ever, so each has a saved
// document here.
func TestEveryFormatOfTheDefinitionHistoryIsStillRead(t *testing.T) {
	for format := 1; format <= definition.HistoryFormat; format++ {
		if len(savedDocuments[format]) == 0 {
			t.Errorf("format %d has no saved document: write one by hand, from its description in docs/maintainers/changing-the-records.md, and add what it must give to savedDocuments", format)
		}
	}
	for format, documents := range savedDocuments {
		for name, want := range documents {
			got, err := definition.ReadHistoryEntry(int64(format), savedDocument(t, name))
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%s gives\n%+v, %v; want\n%+v", name, got, err, want)
			}
		}
	}
}

// What scoot writes is the format as it is described: the saved documents
// again, but for white space and the order of the keys.
func TestAnEntryIsWrittenInTheFormatOfTheSavedDocuments(t *testing.T) {
	for name, entry := range savedDocuments[definition.HistoryFormat] {
		written, err := entry.Document()
		if err != nil {
			t.Fatal(err)
		}
		var got, want any
		if err := json.Unmarshal([]byte(written), &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(savedDocument(t, name)), &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s is written as\n%s", name, written)
		}
	}
}

func TestADocumentThatIsNotOfItsFormatIsNotRead(t *testing.T) {
	const good = `{"columns":[{"name":"id","type":"int","nullable":true,"source_type":"int"}]}`
	if _, err := definition.ReadHistoryEntry(1, good); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		format   int64
		document string
		says     string
	}{
		{int64(definition.HistoryFormat) + 1, good, fmt.Sprintf("format %d", definition.HistoryFormat+1)},
		{0, good, "format 0"},
		{1, "", "JSON"},
		{1, good[:20], "JSON"},
		{1, good + good, "JSON"},
		{1, "null", "no columns"},
		{1, `{"columns":[]}`, "no columns"},
		{1, `{"columns":[{"type":"int","nullable":true}]}`, "name"},
		{1, `{"columns":[{"name":"id","nullable":true}]}`, "type"},
		{1, `{"columns":[{"name":"id","type":"int"}]}`, "nullable"},
		{1, `{"columns":[{"name":"id","type":"int","nullable":true,"more":1}]}`, "more"},
	} {
		if _, err := definition.ReadHistoryEntry(c.format, c.document); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("format %d, %s: %v; want an error that says %q", c.format, c.document, err, c.says)
		}
	}
}

// historyChanges is each change as its code, its column and its two sides.
func historyChanges(changes []definition.HistoryChange) []string {
	side := func(c *definition.HistoryColumn, index []string) string {
		switch {
		case c != nil:
			return fmt.Sprintf("%s null=%v from %s", c.FullType(), c.Nullable, c.SourceType)
		case index != nil:
			return fmt.Sprint(index)
		}
		return "-"
	}
	out := []string{}
	for _, c := range changes {
		out = append(out, strings.Join(strings.Fields(fmt.Sprintf("%s %s: %s > %s", c.Change, c.Column, side(c.From, c.FromIndex), side(c.To, c.ToIndex))), " "))
	}
	return out
}

func TestComparingTwoEntries(t *testing.T) {
	entry := func(index []string, columns ...definition.HistoryColumn) definition.HistoryEntry {
		return definition.HistoryEntry{Columns: columns, ClusteredIndex: index}
	}
	id := definition.HistoryColumn{Name: "id", Type: "int", SourceType: "int"}
	code := definition.HistoryColumn{Name: "code", Type: "varchar(20)", Collation: "Latin1_General_CI_AS", Nullable: true, SourceType: "varchar(20)"}
	with := func(c definition.HistoryColumn, change func(*definition.HistoryColumn)) definition.HistoryColumn {
		change(&c)
		return c
	}
	before := entry([]string{"id"}, id, code)
	for _, c := range []struct {
		name string
		to   definition.HistoryEntry
		want []string
	}{
		{"the same", entry([]string{"id"}, id, code), []string{}},
		{"another column order", entry([]string{"id"}, code, id), []string{}},
		{"another case of a name", entry([]string{"ID"}, with(id, func(c *definition.HistoryColumn) { c.Name = "Id" }), code), []string{}},
		{"a type, a collation and a source type spelled another way", entry([]string{"id"},
			with(id, func(c *definition.HistoryColumn) { c.Type, c.SourceType = "INT", "Int" }),
			with(code, func(c *definition.HistoryColumn) {
				c.Type, c.Collation, c.SourceType = "VARCHAR ( 20 )", "latin1_general_ci_as", "varchar (20)"
			})), []string{}},
		{"an added and a removed column", entry([]string{"id"}, id, with(code, func(c *definition.HistoryColumn) { c.Name = "label" })), []string{
			"column_added label: - > varchar(20) COLLATE Latin1_General_CI_AS null=true from varchar(20)",
			"column_removed code: varchar(20) COLLATE Latin1_General_CI_AS null=true from varchar(20) > -",
		}},
		{"a type, with its source type", entry([]string{"id"}, with(id, func(c *definition.HistoryColumn) { c.Type, c.SourceType = "bigint", "bigint" }), code), []string{
			"type_changed id: int null=false from int > bigint null=false from bigint",
		}},
		{"a collation", entry([]string{"id"}, id, with(code, func(c *definition.HistoryColumn) { c.Collation = "Greek_CI_AS" })), []string{
			"type_changed code: varchar(20) COLLATE Latin1_General_CI_AS null=true from varchar(20) > varchar(20) COLLATE Greek_CI_AS null=true from varchar(20)",
		}},
		{"a nullability", entry([]string{"id"}, with(id, func(c *definition.HistoryColumn) { c.Nullable = true }), code), []string{
			"nullability_changed id: int null=false from int > int null=true from int",
		}},
		{"a source type alone", entry([]string{"id"}, with(id, func(c *definition.HistoryColumn) { c.SourceType = "smallint" }), code), []string{
			"source_type_changed id: int null=false from int > int null=false from smallint",
		}},
		{"another key", entry([]string{"code", "id"}, id, code), []string{"clustered_index_changed : [id] > [code id]"}},
		{"no index", entry(nil, id, code), []string{"clustered_index_changed : [id] > -"}},
	} {
		if got := historyChanges(definition.CompareHistory(before, c.to)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got\n%s\nwant\n%s", c.name, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
	}
	// A type T-SQL lets be written two ways, and two that only look alike.
	decimals := func(typ, sourceType string) definition.HistoryEntry {
		return entry(nil, definition.HistoryColumn{Name: "n", Type: typ, SourceType: sourceType})
	}
	if got := definition.CompareHistory(decimals("decimal", "NUMBER"), decimals("decimal(18, 0)", "NUMBER")); len(got) != 0 {
		t.Errorf("decimal and decimal(18, 0): %v", historyChanges(got))
	}
	if got := definition.CompareHistory(decimals("float", "FLOAT(10)"), decimals("float", "FLOAT(20)")); len(got) != 1 {
		t.Errorf("a source type of FLOAT(10) and FLOAT(20): %v, want a change", historyChanges(got))
	}
	// Going the other way, an index is added.
	if got := historyChanges(definition.CompareHistory(entry(nil, id), entry([]string{"id"}, id))); !reflect.DeepEqual(got, []string{"clustered_index_changed : - > [id]"}) {
		t.Errorf("an added index: %v", got)
	}
}

// An entry holds each char or varchar column's collation: its own, or the
// database's where the DDL states none, as under a column override.
func TestTheEntryOfADefinition(t *testing.T) {
	def, err := definition.FromSQLServerTable([]source.Column{
		{Name: "id", Type: "INT"},
		{Name: "code", Type: "varchar", Length: 20, Collation: "Greek_CI_AS"},
		{Name: "label", Type: "nvarchar", Length: 40, Collation: "Greek_CI_AS"},
		{Name: "body", Type: "text", Collation: "Greek_CI_AS"},
		{Name: "at", Type: "datetime2", Scale: 7},
		{Name: "n", Type: "decimal", Precision: 9, Scale: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	no := false
	def, err = def.Override([]definition.Override{{Column: "LABEL", Type: "varchar(max)"}, {Column: "id", Nullable: &no}})
	if err != nil {
		t.Fatal(err)
	}
	def.DefaultCollation = "Latin1_General_CI_AS"
	want := definition.HistoryEntry{ClusteredIndex: []string{"id"}, Columns: []definition.HistoryColumn{
		{Name: "id", Type: "int", SourceType: "int"},
		{Name: "code", Type: "varchar(20)", Collation: "Greek_CI_AS", Nullable: true, SourceType: "varchar(20)"},
		{Name: "label", Type: "varchar(max)", Collation: "Latin1_General_CI_AS", Nullable: true, SourceType: "nvarchar(40)"},
		{Name: "body", Type: "varchar(max)", Collation: "Greek_CI_AS", Nullable: true, SourceType: "text"},
		{Name: "at", Type: "datetime2(6)", Nullable: true, SourceType: "datetime2(7)"},
		{Name: "n", Type: "decimal(9,2)", Nullable: true, SourceType: "decimal(9,2)"},
	}}
	if got := definition.ForHistory(def, []string{"id"}); !reflect.DeepEqual(got, want) {
		t.Errorf("got\n%+v\nwant\n%+v", got, want)
	}
}

// An Oracle table's source types are written with what the dictionary gives
// of each.
func TestTheSourceTypesOfAnOracleTable(t *testing.T) {
	columns := []source.Column{
		{Type: "VARCHAR2", Length: 20}, {Type: "NCHAR", Length: 3}, {Type: "RAW", Length: 16},
		{Type: "NUMBER", Unconstrained: true}, {Type: "NUMBER", Precision: 10}, {Type: "NUMBER", Precision: 9, Scale: 2},
		{Type: "NUMBER", Precision: 5, Scale: -2}, {Type: "NUMBER", Scale: 0}, {Type: "FLOAT", Precision: 126},
		{Type: "TIMESTAMP(6) WITH LOCAL TIME ZONE", Scale: 6}, {Type: "DATE"}, {Type: "CLOB"},
	}
	want := []string{
		"VARCHAR2(20)", "NCHAR(3)", "RAW(16)", "NUMBER", "NUMBER(10,0)", "NUMBER(9,2)", "NUMBER(5,-2)", "NUMBER(*,0)", "FLOAT(126)",
		"TIMESTAMP(6) WITH LOCAL TIME ZONE", "DATE", "CLOB",
	}
	def, err := definition.FromOracleTable(columns)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range def.Columns {
		if c.SourceType != want[i] {
			t.Errorf("%+v is written %q, want %q", columns[i], c.SourceType, want[i])
		}
	}
}
