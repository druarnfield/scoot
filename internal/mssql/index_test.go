package mssql_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A table's clustered index is read from sys.indexes: its name, its key
// columns in key order, and whether it is as scoot writes one. A heap has
// none, whatever other indexes it has.
func TestClusteredIndexReadsTheLiveIndex(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	make := func(name, rest string) {
		f.Exec("CREATE TABLE " + f.Table(name) + " (a int NOT NULL, B nvarchar(10) NOT NULL, c date NULL" + rest + ")")
	}
	make("heap", "")
	f.Exec("CREATE NONCLUSTERED INDEX ix_other ON " + f.Table("heap") + " (a)")
	make("plain", "")
	f.Exec("CREATE CLUSTERED INDEX scoot_clustered ON " + f.Table("plain") + " (c, B)")
	make("uniq", "")
	f.Exec("CREATE UNIQUE CLUSTERED INDEX ix_u ON " + f.Table("uniq") + " (a)")
	make("descending", "")
	f.Exec("CREATE CLUSTERED INDEX ix_d ON " + f.Table("descending") + " (a, B DESC)")
	make("pk", ", CONSTRAINT pk_"+f.Schema+" PRIMARY KEY CLUSTERED (a)")
	make("columnstore", "")
	f.Exec("CREATE CLUSTERED COLUMNSTORE INDEX ix_cs ON " + f.Table("columnstore"))

	for table, want := range map[string]*definition.Index{
		"heap":        nil,
		"plain":       {Name: "scoot_clustered", Columns: []string{"c", "B"}, Plain: true},
		"uniq":        {Name: "ix_u", Columns: []string{"a"}},
		"descending":  {Name: "ix_d", Columns: []string{"a", "B"}},
		"pk":          {Name: "pk_" + f.Schema, Columns: []string{"a"}, Constraint: true},
		"columnstore": {Name: "ix_cs"},
	} {
		got, err := mssql.ClusteredIndex(ctx, f.Server(), testdb.Database(), f.Schema, table)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, want %+v", table, got, want)
		}
	}
}
