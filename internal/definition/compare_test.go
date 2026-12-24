package definition_test

import (
	"reflect"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
)

// live is a target as SQL Server's own metadata describes it.
func live(columns ...source.Column) definition.Definition {
	return definition.OfLiveTable(columns)
}

func derived(t *testing.T, columns ...source.Column) definition.Definition {
	t.Helper()
	def, err := definition.FromSQLServerTable(columns)
	if err != nil {
		t.Fatal(err)
	}
	return def
}

// The step 1 spec, section 5 "Collation": the collation of a char or varchar
// column is part of the target definition, and a difference is a type change
// with both sides shown in full.
func TestAChangedCollationOnACodePageStringIsATypeChange(t *testing.T) {
	got := definition.Compare(
		live(
			source.Column{Name: "code", Type: "char", Length: 3, Nullable: true, Collation: "Greek_CI_AS"},
			source.Column{Name: "name", Type: "varchar", Length: 20, Nullable: true, Collation: "Greek_CI_AS"},
			source.Column{Name: "body", Type: "varchar", Length: -1, Nullable: true, Collation: "Greek_CI_AS"},
		),
		derived(t,
			source.Column{Name: "code", Type: "char", Length: 3, Collation: "Latin1_General_CI_AS"},
			source.Column{Name: "name", Type: "varchar", Length: 20, Collation: "Latin1_General_CI_AS"},
			source.Column{Name: "body", Type: "text", Collation: "Latin1_General_CI_AS"},
		))
	side := func(name, typ, sourceType string) *definition.Column {
		return &definition.Column{Name: name, Type: typ, Nullable: true, SourceType: sourceType}
	}
	want := []definition.Change{
		{Change: engine.ChangeTypeChanged, Column: "code",
			From: side("code", "char(3) COLLATE Greek_CI_AS", ""), To: side("code", "char(3) COLLATE Latin1_General_CI_AS", "char(3)")},
		{Change: engine.ChangeTypeChanged, Column: "name",
			From: side("name", "varchar(20) COLLATE Greek_CI_AS", ""), To: side("name", "varchar(20) COLLATE Latin1_General_CI_AS", "varchar(20)")},
		{Change: engine.ChangeTypeChanged, Column: "body",
			From: side("body", "varchar(max) COLLATE Greek_CI_AS", ""), To: side("body", "varchar(max) COLLATE Latin1_General_CI_AS", "text")},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("changes:\n got %s\nwant %s", show(got), show(want))
	}
}

// A carried collation the live column already has is no change, whether or
// not it is the database's default, and however either side spells it. The
// collation of an nchar or nvarchar column is never compared.
func TestAnUnchangedOrUnicodeCollationIsNoChange(t *testing.T) {
	got := definition.Compare(
		live(
			source.Column{Name: "name", Type: "varchar", Length: 20, Nullable: true, Collation: "SQL_Latin1_General_CP1_CI_AS"},
			source.Column{Name: "code", Type: "char", Length: 3, Nullable: true, Collation: "greek_ci_as"},
			source.Column{Name: "title", Type: "nvarchar", Length: 20, Nullable: true, Collation: "Japanese_CI_AS"},
			source.Column{Name: "flag", Type: "nchar", Length: 1, Nullable: true, Collation: "Japanese_CI_AS"},
			source.Column{Name: "notes", Type: "nvarchar", Length: -1, Nullable: true, Collation: "Japanese_CI_AS"},
		),
		derived(t,
			source.Column{Name: "name", Type: "varchar", Length: 20, Collation: "SQL_Latin1_General_CP1_CI_AS"},
			source.Column{Name: "code", Type: "char", Length: 3, Collation: "Greek_CI_AS"},
			source.Column{Name: "title", Type: "nvarchar", Length: 20, Collation: "Greek_CI_AS"},
			source.Column{Name: "flag", Type: "nchar", Length: 1, Collation: "Greek_CI_AS"},
			source.Column{Name: "notes", Type: "ntext", Collation: "Greek_CI_AS"},
		))
	if len(got) != 0 {
		t.Errorf("changes: %s", show(got))
	}
}

// Columns match by name ignoring case, and column order never counts. A
// change names the column as the extract spells it.
func TestTheDerivedDefinitionIsComparedWithTheLiveTableColumnByColumn(t *testing.T) {
	got := definition.Compare(
		live(
			source.Column{Name: "ID", Type: "int", Nullable: true},
			source.Column{Name: "gone", Type: "date", Nullable: true},
			source.Column{Name: "amount", Type: "decimal", Precision: 18, Scale: 2, Nullable: true},
			source.Column{Name: "at", Type: "datetime2", Scale: 6, Nullable: true},
			source.Column{Name: "kept", Type: "bit", Nullable: false},
			source.Column{Name: "v", Type: "varbinary", Length: 8, Nullable: true},
		),
		derived(t,
			source.Column{Name: "at", Type: "datetime2", Scale: 7},
			source.Column{Name: "Amount", Type: "decimal", Precision: 18, Scale: 4},
			source.Column{Name: "id", Type: "int"},
			source.Column{Name: "kept", Type: "bit"},
			source.Column{Name: "added", Type: "uniqueidentifier"},
			source.Column{Name: "v", Type: "timestamp"},
		))
	want := []definition.Change{
		{Change: engine.ChangeTypeChanged, Column: "Amount",
			From: &definition.Column{Name: "amount", Type: "decimal(18,2)", Nullable: true},
			To:   &definition.Column{Name: "Amount", Type: "decimal(18,4)", Nullable: true, SourceType: "decimal(18,4)"}},
		{Change: engine.ChangeNullabilityChanged, Column: "kept",
			From: &definition.Column{Name: "kept", Type: "bit", Nullable: false},
			To:   &definition.Column{Name: "kept", Type: "bit", Nullable: true, SourceType: "bit"}},
		{Change: engine.ChangeColumnAdded, Column: "added",
			To: &definition.Column{Name: "added", Type: "uniqueidentifier", Nullable: true, SourceType: "uniqueidentifier"}},
		{Change: engine.ChangeTypeChanged, Column: "v",
			From: &definition.Column{Name: "v", Type: "varbinary(8)", Nullable: true},
			To:   &definition.Column{Name: "v", Type: "binary(8)", Nullable: true, SourceType: "timestamp"}},
		{Change: engine.ChangeColumnRemoved, Column: "gone",
			From: &definition.Column{Name: "gone", Type: "date", Nullable: true}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("changes:\n got %s\nwant %s", show(got), show(want))
	}
}

func show(changes []definition.Change) string {
	out := ""
	for _, c := range changes {
		out += "\n  " + string(c.Change) + " " + c.Column
		if c.From != nil {
			out += " from " + c.From.Type
			if !c.From.Nullable {
				out += " NOT NULL"
			}
		}
		if c.To != nil {
			out += " to " + c.To.Type
			if !c.To.Nullable {
				out += " NOT NULL"
			}
		}
	}
	return out
}
