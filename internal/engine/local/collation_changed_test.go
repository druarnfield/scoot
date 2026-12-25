package local_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// matching are the two strategies that match the extract's rows with the
// target's by a column, each matching by region.
var matching = map[string]struct{ declared, what string }{
	"merge":         {"strategy: merge\nkey: [Region, period]\n", "a key column"},
	"group replace": {"strategy: group_replace\ngroup_by: [Region]\n", "a grouping column"},
}

func matchingPipeline(f *testdb.Fixture, declared string) map[string]string {
	return map[string]string{"dst": fmt.Sprintf("source: src\ntable: %s\ntarget: %s\n%s", f.Table("src"), f.Table("dst"), declared)}
}

// wayOut is the ALTER COLUMN a message says to write, as it writes it.
func wayOut(t *testing.T, message string) string {
	t.Helper()
	at := strings.Index(message, "ALTER COLUMN ")
	if at < 0 {
		t.Fatalf("the message has no ALTER COLUMN: %s", message)
	}
	statement, _, _ := strings.Cut(message[at:], " NULL")
	return statement + " NULL"
}

// A key or grouping column of the target whose collation is no longer the
// database's default cannot be compared with the load table's: plan and run
// stop before a row is read and name the column and both collations. A full
// refresh, which switches the rows into the same table, stops too. What the
// message says to do is done here as it says it, and the next run goes
// through (#303).
func TestACollationChangedOnAColumnRowsAreMatchedByStopsThePipeline(t *testing.T) {
	t.Parallel()
	for name, c := range matching {
		for _, indexed := range []bool{false, true} {
			declared, title := c.declared, name
			if indexed {
				declared, title = declared+"clustered_index: [region]\n", name+", with a clustered index on it"
			}
			t.Run(title, func(t *testing.T) {
				t.Parallel()
				f := testdb.New(t)
				sales(f, "(1, N'north', 10), (2, N'south', 20)")
				dir := projectOf(t, f, matchingPipeline(f, declared))
				first, _, err := runIn(t, f, dir)
				succeeded(t, first, err)
				byDefault := mssql.String(one(t, f, "SELECT CAST(DATABASEPROPERTYEX(DB_NAME(), 'Collation') AS nvarchar(128))"))

				change := "ALTER TABLE " + f.Table("dst") + " ALTER COLUMN region nvarchar(8) COLLATE Latin1_General_BIN2 NULL"
				if indexed {
					f.Exec("DROP INDEX scoot_clustered ON " + f.Table("dst"))
					f.Exec(change)
					f.Exec("CREATE CLUSTERED INDEX scoot_clustered ON " + f.Table("dst") + " (region)")
				} else {
					f.Exec(change)
				}
				restate(f, "(1, N'north', 11), (3, N'south', 30)")

				message := stopped(t, f, dir, engine.BlockCollationChanged)
				says(t, message, "region", c.what, "Latin1_General_BIN2", byDefault, testdb.Database()+"."+f.Table("dst"))
				if got := strings.Contains(message, "scoot_clustered"); got != indexed {
					t.Errorf("the message names the clustered index: %v, want %v: %s", got, indexed, message)
				}
				refreshed, _, err := refresh(t, f, dir)
				if p := failedPipeline(t, refreshed, err, engine.BlockCollationChanged); p.ExtractMS != nil || p.Error.Message != message {
					t.Errorf("a full refresh: %+v, says %s", p, p.Error.Message)
				}
				if got, want := held(f, "dst"), []string{"1 north 10", "2 south 20"}; !reflect.DeepEqual(got, want) {
					t.Errorf("the target holds %q, want it as it was, %q", got, want)
				}

				if indexed {
					f.Exec("DROP INDEX scoot_clustered ON " + f.Table("dst"))
				}
				f.Exec("ALTER TABLE " + f.Table("dst") + " " + wayOut(t, message))
				again, _, err := runIn(t, f, dir)
				succeeded(t, again, err)
				want := []string{"1 north 11", "2 south 20", "3 south 30"}
				if name == "group replace" {
					want = []string{"1 north 11", "3 south 30"}
				}
				if got := held(f, "dst"); !reflect.DeepEqual(got, want) {
					t.Errorf("after the way out the target holds %q, want %q", got, want)
				}
				if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM sys.indexes WHERE name = 'scoot_clustered' AND object_id = OBJECT_ID(N'"+f.Table("dst")+"')")); (n == 1) != indexed {
					t.Errorf("the target has %d clustered indexes of scoot's after the next run", n)
				}
			})
		}
	}
}

// A collation changed on a column that no row is matched by harms nothing,
// and nothing stops (#303).
func TestACollationChangedOnAnyOtherColumnStopsNothing(t *testing.T) {
	t.Parallel()
	for name, declared := range map[string]string{
		"append":        "strategy: append\n",
		"merge":         "strategy: merge\nkey: [period]\n",
		"group replace": "strategy: group_replace\ngroup_by: [period]\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			sales(f, "(1, N'north', 10)")
			dir := projectOf(t, f, matchingPipeline(f, declared))
			first, _, err := runIn(t, f, dir)
			succeeded(t, first, err)
			f.Exec("ALTER TABLE " + f.Table("dst") + " ALTER COLUMN region nvarchar(8) COLLATE Latin1_General_BIN2 NULL")
			plan, err := planIn(t, f, dir)
			if err != nil {
				t.Fatal(err)
			}
			if p := planned(t, plan, "dst"); p.Block != nil || len(p.DefinitionChanges) != 0 {
				t.Errorf("the plan: %+v (block %+v)", p, p.Block)
			}
			again, _, err := runIn(t, f, dir)
			succeeded(t, again, err)
		})
	}
}

// The default a column is held to is that of the target's own database, not
// of the environment's: a target in a database with another default collation
// was made with that one, and so is its load table (#303).
func TestATargetInADatabaseOfAnotherCollationIsMatchedByItsText(t *testing.T) {
	t.Parallel()
	for name, c := range matching {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			sales(f, "(1, N'north', 10)")
			database := collated(t, f, "Latin1_General_CS_AS")
			dir := projectOf(t, f, map[string]string{"dst": fmt.Sprintf(
				"source: src\ntable: %s\ntarget: %s.dbo.dst\n%s", f.Table("src"), database, c.declared)})
			for range 2 {
				result, _, err := runIn(t, f, dir)
				succeeded(t, result, err)
			}
		})
	}
}

// A char or varchar column's collation is part of the target definition, so
// one changed on a key column is a definition change: the message has both
// collations too, and the full refresh it asks for replaces the table (#303).
func TestACollationChangedOnAVarcharKeyIsPutRightByAFullRefresh(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir, source := mergeOf(t, f, "code varchar(10) COLLATE Latin1_General_CI_AS NOT NULL", "code")
	source("('a1', 1)")
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	f.Exec("ALTER TABLE " + f.Table("dst") + " ALTER COLUMN code varchar(10) COLLATE Latin1_General_BIN2 NULL")
	says(t, stopped(t, f, dir, engine.BlockDefinitionChangeNeedsFullRefresh), "code", "Latin1_General_BIN2", "Latin1_General_CI_AS", "--full-refresh")
	refreshed, _, err := refresh(t, f, dir)
	succeeded(t, refreshed, err)
	again, _, err := runIn(t, f, dir)
	succeeded(t, again, err)
}
