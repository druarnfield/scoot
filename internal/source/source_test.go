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
	})
	want := "SELECT [id], [Order Date], [odd]]name] FROM [dbo].[orders]"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
