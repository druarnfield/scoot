package local_test

import (
	"fmt"
	"os"
	"reflect"
	"regexp"
	"slices"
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

// printed is each statement a message says to run, as it writes it and in its
// order.
var printed = regexp.MustCompile(`DROP INDEX \[[^]]+\] ON [^ ,;]+` +
	`|ALTER TABLE \S+ DROP CONSTRAINT \[[^]]+\]` +
	`|ALTER TABLE \S+ ALTER COLUMN .*? COLLATE \w+ (NOT )?NULL` +
	`|CREATE CLUSTERED INDEX \[[^]]+\] ON \S+ \([^)]*\)`)

func wayOut(t *testing.T, message string) []string {
	t.Helper()
	statements := printed.FindAllString(message, -1)
	if statements == nil {
		t.Fatalf("the message has no statement: %s", message)
	}
	return statements
}

// alters are the statements of a way out that alter a column.
func alters(statements []string) []string {
	return slices.DeleteFunc(slices.Clone(statements), func(s string) bool { return !strings.Contains(s, " ALTER COLUMN ") })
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
				p := failedPipeline(t, refreshed, err, engine.BlockCollationChanged)
				if p.ExtractMS != nil || !reflect.DeepEqual(alters(wayOut(t, p.Error.Message)), alters(wayOut(t, message))) {
					t.Errorf("a full refresh: %+v, says %s", p, p.Error.Message)
				}
				if got, want := held(f, "dst"), []string{"1 north 10", "2 south 20"}; !reflect.DeepEqual(got, want) {
					t.Errorf("the target holds %q, want it as it was, %q", got, want)
				}

				for _, statement := range wayOut(t, message) {
					f.Exec(statement)
				}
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
			database := f.CollatedDatabase("Latin1_General_CS_AS")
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

// A run that switches its rows into the table it keeps, which is a full
// pipeline's and a full refresh of any other, stops before a row is read when
// any nchar or nvarchar column of the target has another collation than its
// database's default: SWITCH takes one collation on both sides (error 4945).
// What the message says to do is done here as it says it, and the next run
// goes through into the same table, so the grants made on it stay (#310).
func TestACollationChangedOnAnyColumnStopsARunThatSwitches(t *testing.T) {
	t.Parallel()
	for name, strategy := range map[string]string{
		"full":          "strategy: full\n",
		"append":        "strategy: append\n",
		"merge":         "strategy: merge\nkey: [period]\n",
		"group replace": "strategy: group_replace\ngroup_by: [period]\n",
	} {
		for _, indexed := range []bool{false, true} {
			declared, title := strategy, name
			if indexed {
				declared, title = declared+"clustered_index: [region, period]\n", name+", with a clustered index on it"
			}
			t.Run(title, func(t *testing.T) {
				t.Parallel()
				f := testdb.New(t)
				sales(f, "(1, N'north', 10), (2, N'south', 20)")
				f.Exec("ALTER TABLE " + f.Table("src") + " ADD note nvarchar(max) NULL")
				dir := projectOf(t, f, matchingPipeline(f, declared))
				first, _, err := runIn(t, f, dir)
				succeeded(t, first, err)
				before := objectID(t, f, "dst")
				byDefault := mssql.String(one(t, f, "SELECT CAST(DATABASEPROPERTYEX(DB_NAME(), 'Collation') AS nvarchar(128))"))
				dst := f.Table("dst")
				reindexed := func(alter ...string) {
					if indexed {
						f.Exec("DROP INDEX scoot_clustered ON " + dst)
					}
					for _, statement := range alter {
						f.Exec("ALTER TABLE " + dst + " " + statement)
					}
					if indexed {
						f.Exec("CREATE CLUSTERED INDEX scoot_clustered ON " + dst + " (region, period)")
					}
				}
				reindexed("ALTER COLUMN region nvarchar(8) COLLATE Latin1_General_BIN2 NULL", "ALTER COLUMN note nvarchar(max) COLLATE Greek_CI_AS NULL")
				restate(f, "(1, N'north', 11), (3, N'south', 30)")

				// run is the run that switches: a full refresh, unless every
				// run of the pipeline does.
				run := func() (engine.RunResult, *events, error) { return refresh(t, f, dir) }
				if name == "full" {
					run = func() (engine.RunResult, *events, error) { return runIn(t, f, dir) }
				}
				result, _, err := run()
				p := failedPipeline(t, result, err, engine.BlockCollationChanged)
				message := p.Error.Message
				says(t, message, "region", "Latin1_General_BIN2", "note", "Greek_CI_AS", byDefault, testdb.Database()+"."+dst)
				if p.ExtractMS != nil || exists(t, f, "scoot_load_dst") {
					t.Errorf("a stopped pipeline read rows or made a load table: %+v", p)
				}
				planOf := planRefresh(t, f, dir)
				if name == "full" {
					if planOf, err = planIn(t, f, dir); err != nil {
						t.Fatal(err)
					}
				}
				if block := blockedBy(t, planOf, "dst", engine.BlockCollationChanged).Block; block.Message != message {
					t.Errorf("run and plan say different things:\n run: %s\nplan: %s", message, block.Message)
				}
				if got := strings.Contains(message, "scoot_clustered"); got != indexed {
					t.Errorf("the message names the clustered index: %v, want %v: %s", got, indexed, message)
				}
				if got, want := held(f, "dst"), []string{"1 north 10", "2 south 20"}; !reflect.DeepEqual(got, want) {
					t.Errorf("the target holds %q, want it as it was, %q", got, want)
				}

				for _, statement := range wayOut(t, message) {
					f.Exec(statement)
				}
				again, _, err := run()
				succeeded(t, again, err)
				if got, want := held(f, "dst"), []string{"1 north 11", "3 south 30"}; !reflect.DeepEqual(got, want) {
					t.Errorf("after the way out the target holds %q, want %q", got, want)
				}
				if now := objectID(t, f, "dst"); now != before {
					t.Error("the way out ended in another table, and the grants made on the first are lost")
				}
			})
		}
	}
}

// A run that replaces the table for another change makes the column anew, so
// a changed collation does not stop it (#310).
func TestACollationChangedDoesNotStopARunThatReplacesTheTable(t *testing.T) {
	t.Parallel()
	for name, declared := range map[string]string{"full": "strategy: full\n", "append": "strategy: append\n"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			sales(f, "(1, N'north', 10)")
			dir := projectOf(t, f, matchingPipeline(f, declared))
			first, _, err := runIn(t, f, dir)
			succeeded(t, first, err)
			collation := "SELECT collation_name FROM sys.columns WHERE name = 'region' AND object_id = OBJECT_ID(N'" + f.Table("dst") + "')"
			byDefault := mssql.String(one(t, f, collation))
			f.Exec("ALTER TABLE " + f.Table("dst") + " ALTER COLUMN region nvarchar(8) COLLATE Latin1_General_BIN2 NULL")
			f.Exec("ALTER TABLE " + f.Table("src") + " ALTER COLUMN amount bigint NOT NULL")
			replaced, _, err := refresh(t, f, dir)
			succeeded(t, replaced, err)
			if got := mssql.String(one(t, f, collation)); got != byDefault {
				t.Errorf("the column has the collation %s, want the default, %s", got, byDefault)
			}
		})
	}
}

// Once a database's own default collation was changed, every text column made
// before differs from it. The query of the how-to page for a collation changed
// by hand writes the statement for each, and they put the table right in one
// go (#310).
func TestTheHowToPagesQueryPutsEveryChangedCollationRight(t *testing.T) {
	t.Parallel()
	guide, err := os.ReadFile("../../../docs/how-to/repair-a-collation-changed-by-hand.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(guide), "# Repair a collation changed by hand\n")
	_, query, _ := strings.Cut(section, "```sql\n")
	query, _, found := strings.Cut(query, "```")
	if !found || !strings.Contains(query, "'stg.orders'") {
		t.Fatalf("the guide has no such query: %s", query)
	}

	f := testdb.New(t)
	database := f.CollatedDatabase("Latin1_General_CI_AS")
	f.Exec("CREATE TABLE " + f.Table("src") + " (a nvarchar(8) NULL, b nchar(3) NULL, c nvarchar(max) NULL, d nvarchar(4000) NULL, " +
		"e nvarchar(8) NULL, f nvarchar(8) NULL, g varchar(8) COLLATE Greek_CI_AS NULL, h int NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (N'a', N'b', N'c', N'd', N'e', N'f', 'g', 1)")
	dir := projectOf(t, f, map[string]string{"dst": fmt.Sprintf(
		"source: src\ntable: %s\ntarget: %s.dbo.dst\nstrategy: full\ncolumns:\n  f: {nullable: false}\n", f.Table("src"), database)})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	id := "SELECT OBJECT_ID(N'" + database + ".dbo.dst')"
	before := mssql.Int(one(t, f, id))
	f.Exec(fmt.Sprintf("ALTER DATABASE %[1]s SET SINGLE_USER WITH ROLLBACK IMMEDIATE; ALTER DATABASE %[1]s COLLATE Latin1_General_CS_AS; ALTER DATABASE %[1]s SET MULTI_USER", database))

	says(t, stopped(t, f, dir, engine.BlockCollationChanged), "a, b, c, d, e and 1 more", "all have Latin1_General_CI_AS", "COLLATE Latin1_General_CS_AS")

	in := func(statement string) string {
		return "EXEC " + database + ".sys.sp_executesql N'" + strings.ReplaceAll(statement, "'", "''") + "'"
	}
	statements := f.Query(in(strings.Replace(query, "'stg.orders'", "'dbo.dst'", 1)))
	if len(statements) != 6 {
		t.Errorf("the query writes %d statements, want 6: %v", len(statements), statements)
	}
	for _, row := range statements {
		f.Exec(in(mssql.String(row[0])))
	}
	again, _, err := runIn(t, f, dir)
	succeeded(t, again, err)
	if now := mssql.Int(one(t, f, id)); now != before {
		t.Error("the table was replaced")
	}
}
