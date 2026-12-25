package source_test

import (
	"testing"

	"github.com/druarnfield/scoot/internal/source"
)

func TestASQLServerObjectIsReadAsItsParts(t *testing.T) {
	cases := []struct {
		written, quoted, database string
	}{
		{"orders", "[orders]", ""},
		{"dbo.orders", "[dbo].[orders]", ""},
		{"erp.dbo.orders", "[erp].[dbo].[orders]", "erp"},
		{"[dbo].[order lines]", "[dbo].[order lines]", ""},
		{"dbo.[a.b]", "[dbo].[a.b]", ""},
		{"dbo.[a]]b]", "[dbo].[a]]b]", ""},
		{" dbo . orders ", "[dbo].[orders]", ""},
	}
	for _, c := range cases {
		got, err := source.ParseSQLServerObject(c.written)
		if err != nil {
			t.Errorf("%q: %v", c.written, err)
			continue
		}
		if got.Quoted() != c.quoted || got.Database() != c.database {
			t.Errorf("%q: quoted %s, database %q; want %s, %q", c.written, got.Quoted(), got.Database(), c.quoted, c.database)
		}
	}
	for _, bad := range []string{"", "a.b.c.d", "dbo.", ".orders", "dbo.[orders", "dbo..orders"} {
		if _, err := source.ParseSQLServerObject(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestTheGeneratedSelectNamesEveryColumnInOrder(t *testing.T) {
	object, err := source.ParseSQLServerObject("dbo.orders")
	if err != nil {
		t.Fatal(err)
	}
	got := source.SQLServerSelect(object, []source.Column{
		{Name: "id", Type: "int"},
		{Name: "Order Date", Type: "datetime2"},
		{Name: "odd]name", Type: "bit"},
	}, nil)
	want := "SELECT [id], [Order Date], [odd]]name] FROM [dbo].[orders]"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// The read expressions of the step 1 spec, section 6: every char, varchar
// and text column is cast to Unicode on the source, whatever its collation,
// and every other column is read as it is.
func TestTheGeneratedSelectCastsEveryCodePageStringToUnicode(t *testing.T) {
	object, err := source.ParseSQLServerObject("dbo.orders")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		column source.Column
		read   string
	}{
		{source.Column{Name: "v", Type: "varchar", Length: 10, Collation: "Greek_CI_AS"}, "CAST([v] AS nvarchar(10)) AS [v]"},
		{source.Column{Name: "v", Type: "varchar", Length: 4000}, "CAST([v] AS nvarchar(4000)) AS [v]"},
		{source.Column{Name: "v", Type: "varchar", Length: 4001}, "CAST([v] AS nvarchar(max)) AS [v]"},
		{source.Column{Name: "v", Type: "varchar", Length: 8000}, "CAST([v] AS nvarchar(max)) AS [v]"},
		{source.Column{Name: "v", Type: "varchar", Length: -1}, "CAST([v] AS nvarchar(max)) AS [v]"},
		{source.Column{Name: "c", Type: "char", Length: 10}, "CAST([c] AS nchar(10)) AS [c]"},
		{source.Column{Name: "c", Type: "char", Length: 4000}, "CAST([c] AS nchar(4000)) AS [c]"},
		{source.Column{Name: "c", Type: "char", Length: 4001}, "CAST([c] AS nvarchar(max)) AS [c]"},
		{source.Column{Name: "t", Type: "text", Length: 16}, "CAST([t] AS nvarchar(max)) AS [t]"},
		// A UTF-8 collation is cast like any other.
		{source.Column{Name: "u", Type: "varchar", Length: 10, Collation: "Latin1_General_100_CI_AS_SC_UTF8"}, "CAST([u] AS nvarchar(10)) AS [u]"},
		{source.Column{Name: "odd]name", Type: "VARCHAR", Length: 3}, "CAST([odd]]name] AS nvarchar(3)) AS [odd]]name]"},
		// Everything else is the quoted column.
		{source.Column{Name: "n", Type: "nvarchar", Length: 10}, "[n]"},
		{source.Column{Name: "n", Type: "nchar", Length: 10}, "[n]"},
		{source.Column{Name: "n", Type: "ntext"}, "[n]"},
		{source.Column{Name: "x", Type: "xml"}, "[x]"},
		{source.Column{Name: "d", Type: "datetime2", Scale: 7}, "[d]"},
		{source.Column{Name: "d", Type: "time", Scale: 7}, "[d]"},
		{source.Column{Name: "b", Type: "varbinary", Length: -1}, "[b]"},
	}
	for _, c := range cases {
		got := source.SQLServerSelect(object, []source.Column{c.column}, nil)
		if want := "SELECT " + c.read + " FROM [dbo].[orders]"; got != want {
			t.Errorf("%s(%d):\n got %s\nwant %s", c.column.Type, c.column.Length, got, want)
		}
	}
}
