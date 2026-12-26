package definition_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
)

// Every row of the shortening table of the SSAS spec #123, section 10, and
// the names at its edges. Each is computed from the one name alone.
func TestAServerNameShortensByTheFixedRule(t *testing.T) {
	for _, c := range []struct{ row, server, want string }{
		{"[alias]", "[Total Sales]", "Total Sales"},
		{"Table[Column]", "Sales[Amount]", "Amount"},
		{"Table[Column]", "Internet Sales[Order Date]", "Order Date"},
		{"[Measures].[Name]", "[Measures].[Internet Sales Amount]", "Internet Sales Amount"},
		{"[Dim].[Hier].[Level].[MEMBER_CAPTION]", "[Product].[Product Categories].[Category].[MEMBER_CAPTION]", "Category"},
		{"[Dim].[Hier].[Level].[OTHER_PROPERTY]", "[Product].[Product Categories].[Category].[MEMBER_UNIQUE_NAME]", "Category MEMBER_UNIQUE_NAME"},
		{"[Dim].[Hier].[Level].[OTHER_PROPERTY]", "[Date].[Calendar].[Month].[Short Name]", "Month Short Name"},

		// A bracket in a name is doubled inside its brackets, and a dot there
		// parts nothing.
		{"[alias]", "[a]]b]", "a]b"},
		{"[alias]", "[a[b]", "a[b"},
		{"[alias]", "[v1.2]", "v1.2"},
		{"[Measures].[Name]", "[Measures].[Sales [net]]]", "Sales [net]"},

		{"none", "Amount", "Amount"},
		{"none", "", ""},
		{"none", "[]", "[]"},
		{"none", "Sales[]", "Sales[]"},
		{"none", "[Measures].[]", "[Measures].[]"},
		{"none", "[Date].[Calendar].[].[MEMBER_CAPTION]", "[Date].[Calendar].[].[MEMBER_CAPTION]"},
		{"none", "[Product].[Category]", "[Product].[Category]"},
		{"none", "[Product].[Category].[MEMBER_CAPTION]", "[Product].[Category].[MEMBER_CAPTION]"},
		{"none", "[A].[B].[C].[D].[MEMBER_CAPTION]", "[A].[B].[C].[D].[MEMBER_CAPTION]"},
		{"none", "Sales[Amount", "Sales[Amount"},
		{"none", "Sales[Amount] x", "Sales[Amount] x"},
		{"none", "Sales[a][b]", "Sales[a][b]"},
		{"none", "[a]b]", "[a]b]"},
		{"none", "[a].b", "[a].b"},
		{"none", "[a].", "[a]."},
	} {
		if got := definition.ShortSSASName(c.server); got != c.want {
			t.Errorf("%s: %q shortens to %q, want %q", c.row, c.server, got, c.want)
		}
	}
}

// A target column's name comes back as itself through the rule, whatever is in
// it.
func TestAServerNameIsFoundForAnyColumnName(t *testing.T) {
	for _, target := range []string{"Amount", "Sales [net]", "Sales[net]", "[net]", "a]b", "[a]]b]", "[Measures].[Amount]", "[A].[B].[C].[MEMBER_CAPTION]"} {
		if got := definition.ShortSSASName(definition.ServerSSASName(target)); got != target {
			t.Errorf("%q comes back as %q, by the server's name %q", target, got, definition.ServerSSASName(target))
		}
	}
	if got := definition.ServerSSASName("Amount"); got != "Amount" {
		t.Errorf("a name the rule keeps is given as %q", got)
	}
}

// A renamed column takes the name rename gives it, as written; every other
// takes its short name, in the server's order.
func TestRenameMapsAServerNameToATargetName(t *testing.T) {
	got, err := definition.NameSSASColumns(
		[]string{"[Measures].[Sales]", "[Date].[Calendar].[Year].[MEMBER_CAPTION]", "Sales[Id]"},
		map[string]string{"[Date].[Calendar].[Year].[MEMBER_CAPTION]": "[Calendar] Year"})
	if want := []string{"Sales", "[Calendar] Year", "Id"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q, %v; want %q", got, err, want)
	}
}

// A rename key is the server's whole name. One that is not, whether a short
// name or a spelling in another case, is named, all of them at once.
func TestARenameKeyThatMatchesNoColumnIsAnError(t *testing.T) {
	_, err := definition.NameSSASColumns([]string{"Sales[Id]", "Sales[Amount]"},
		map[string]string{"sales[id]": "a", "Amount": "b", "Sales[Amount]": "c"})
	var missing *definition.MissingRenameColumns
	if !errors.As(err, &missing) || !slices.Equal(missing.Columns, []string{"Amount", "sales[id]"}) {
		t.Fatalf("got %v, want Amount and sales[id] missing", err)
	}
}

// Columns that end up under one name, ignoring case, are an error that gives
// every server name; none is given a longer name.
func TestColumnsThatShortenToOneNameCollide(t *testing.T) {
	for name, c := range map[string]struct {
		servers []string
		rename  map[string]string
		want    []definition.NameCollision
	}{
		"two tables' columns": {
			servers: []string{"Sales[Id]", "Sales[Amount]", "Budget[Amount]"},
			want:    []definition.NameCollision{{Target: "Amount", Server: []string{"Sales[Amount]", "Budget[Amount]"}}},
		},
		"names that differ only by case": {
			servers: []string{"Sales[Id]", "Product[ID]"},
			want:    []definition.NameCollision{{Target: "Id", Server: []string{"Sales[Id]", "Product[ID]"}}},
		},
		"two sets, one of three": {
			servers: []string{"A[x]", "A[y]", "B[y]", "B[x]", "[x]"},
			want: []definition.NameCollision{
				{Target: "x", Server: []string{"A[x]", "B[x]", "[x]"}}, {Target: "y", Server: []string{"A[y]", "B[y]"}},
			},
		},
		"a new name another column has": {
			servers: []string{"Sales[Id]", "Sales[Amount]"}, rename: map[string]string{"Sales[Id]": "amount"},
			want: []definition.NameCollision{{Target: "amount", Server: []string{"Sales[Id]", "Sales[Amount]"}}},
		},
	} {
		_, err := definition.NameSSASColumns(c.servers, c.rename)
		var collisions *definition.NameCollisions
		if !errors.As(err, &collisions) || !reflect.DeepEqual(collisions.Names, c.want) {
			t.Errorf("%s: got %v, want %+v", name, err, c.want)
		}
	}

	// rename is how the author parts them.
	got, err := definition.NameSSASColumns([]string{"Sales[Amount]", "Budget[Amount]"}, map[string]string{"Budget[Amount]": "Budget"})
	if want := []string{"Amount", "Budget"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("renamed apart: got %q, %v; want %q", got, err, want)
	}
	// Names the server itself gave alike were not made so by the rule:
	// CheckNames refuses them, as it does any source's.
	if got, err := definition.NameSSASColumns([]string{"Id", "ID"}, nil); err != nil || !slices.Equal(got, []string{"Id", "ID"}) {
		t.Errorf("names left as they are: got %q, %v", got, err)
	}
}
