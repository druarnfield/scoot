package definition_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
)

// The key table of a sweep is beside the load table, and no target and no
// load table can have its name: a target's name holds no $ (#321, section 6).
func TestTheKeyTableIsNamedForItsTarget(t *testing.T) {
	target := definition.Table{Database: "dw", Schema: "stg", Name: "orders"}
	if got, want := definition.KeyTable(target), (definition.Table{Database: "dw", Schema: "stg", Name: "scoot_load_orders$keys"}); got != want {
		t.Errorf("key table = %+v, want %+v", got, want)
	}
	if !definition.IsKeyTable("scoot_load_orders$keys") || definition.IsKeyTable("scoot_load_orders") || definition.IsKeyTable("scoot_load_keys") {
		t.Error("a key table is told from a load table by its name's end")
	}
	// A target named for another's load table, or for its keys, shares nothing
	// with it.
	names := map[string]string{}
	for _, name := range []string{"orders", "scoot_load_orders", "orders_keys", "scoot_load_orders_keys", "keys"} {
		for _, table := range []definition.Table{definition.LoadTable(definition.Table{Name: name}), definition.KeyTable(definition.Table{Name: name})} {
			if other, found := names[strings.ToLower(table.Name)]; found {
				t.Errorf("%s is a table of the targets %s and %s", table.Name, other, name)
			}
			names[strings.ToLower(table.Name)] = name
		}
	}

	// 112 characters is the longest target name whose key table fits SQL
	// Server's 128.
	fits := strings.Repeat("a", 112)
	if got := definition.KeyTable(definition.Table{Name: fits}).Name; got != "scoot_load_"+fits+"$keys" {
		t.Errorf("a 112-character name was changed: %s", got)
	}
	long := strings.Repeat("a", 113)
	got := definition.KeyTable(definition.Table{Name: long}).Name
	if len(got) != 128 || !strings.HasPrefix(got, "scoot_load_aaaa") || !strings.HasSuffix(got, "$keys") {
		t.Errorf("a 113-character name gives %q (%d characters); want 128 from scoot_load_ to $keys", got, len(got))
	}
	// Two long names that differ only at the end keep different key tables,
	// whatever their case.
	if other := definition.KeyTable(definition.Table{Name: long[:112] + "b"}).Name; other == got {
		t.Errorf("two targets share the key table %s", got)
	}
	if upper := definition.KeyTable(definition.Table{Name: strings.ToUpper(long)}).Name; !strings.EqualFold(upper, got) {
		t.Errorf("casing changes the key table: %s and %s", upper, got)
	}
}

// The comparison of a sweep is made on the server, where a key and a
// watermark value are compared as the target compares them. Only a row with a
// value in the column below is compared: that column holds the watermark as
// the source has it, of a row below the start of the ordinary read. What was
// found comes back as ranges of that column, no more than the number given.
func TestTheStatementsOfASweep(t *testing.T) {
	target := definition.Table{Database: "dw", Schema: "stg", Name: "orders"}
	keys, load := definition.KeyTable(target), definition.LoadTable(target)
	key := []string{"Region", "odd ] id"}
	const held = "t.[Region] = k.[Region] AND t.[odd ]] id] = k.[odd ]] id]"
	for typ, text := range map[string]string{
		"datetime2(6)":  "CONVERT(nvarchar(60), %s(r.below), 121)",
		"decimal(38,2)": "CONVERT(nvarchar(60), %s(r.below))",
		"binary(8)":     "CONVERT(nvarchar(60), %s(r.below), 2)",
	} {
		want := "WITH k AS (SELECT k.[scoot_swept] AS below," +
			" CASE WHEN EXISTS (SELECT 1 FROM [dw].[stg].[orders] AS t WHERE " + held + " AND t.[Changed At] = k.[Changed At]) THEN CAST(0 AS bigint) ELSE CAST(1 AS bigint) END AS found," +
			" CASE WHEN EXISTS (SELECT 1 FROM [dw].[stg].[orders] AS t WHERE " + held + ") THEN CAST(0 AS bigint) ELSE CAST(1 AS bigint) END AS missing" +
			" FROM [dw].[stg].[scoot_load_orders$keys] AS k WHERE k.[scoot_swept] IS NOT NULL)," +
			" v AS (SELECT below, SUM(found) AS found, SUM(missing) AS missing, COUNT_BIG(*) AS n FROM k GROUP BY below)," +
			" c AS (SELECT below, found, missing, n, SUM(CASE WHEN found = 0 THEN n ELSE 0 END) OVER (ORDER BY below ROWS UNBOUNDED PRECEDING) AS held FROM v)," +
			" f AS (SELECT below, found, missing, n, held, held - LAG(held) OVER (ORDER BY below) AS gap FROM c WHERE found > 0)," +
			" g AS (SELECT below, found, missing, n, held, gap, ROW_NUMBER() OVER (ORDER BY gap DESC, below) AS widest FROM f)," +
			" r AS (SELECT below, found, missing, n, held, SUM(CASE WHEN gap IS NULL OR (gap > 0 AND widest < 200) THEN 1 ELSE 0 END) OVER (ORDER BY below ROWS UNBOUNDED PRECEDING) AS part FROM g)" +
			" SELECT " + strings.Replace(text, "%s", "MIN", 1) + ", " + strings.Replace(text, "%s", "MAX", 1) + ", SUM(r.found), SUM(r.missing), SUM(r.n) + MAX(r.held) - MIN(r.held) FROM r GROUP BY r.part ORDER BY MIN(r.below) OPTION (HASH JOIN, MERGE JOIN)"
		if got := definition.Found(target, keys, key, "Changed At", "scoot_swept", typ, 200); got != want {
			t.Errorf("Found, %s:\n got %s\nwant %s", typ, got, want)
		}
	}
	// The target's rows whose key the key table does not hold, whatever their
	// watermark.
	if got, want := definition.NotAtSource(target, keys, key), "SELECT COUNT_BIG(*) FROM [dw].[stg].[orders] AS t WHERE NOT EXISTS (SELECT 1 FROM [dw].[stg].[scoot_load_orders$keys] AS k WHERE "+held+") OPTION (HASH JOIN, MERGE JOIN)"; got != want {
		t.Errorf("NotAtSource:\n got %s\nwant %s", got, want)
	}
	// What a range read again that is neither missing nor different goes from
	// the load table before the merge.
	want := "DELETE l FROM [dw].[stg].[scoot_load_orders] AS l WITH (TABLOCK) WHERE l.[scoot_swept] IS NOT NULL" +
		" AND EXISTS (SELECT 1 FROM [dw].[stg].[orders] AS t WHERE t.[Region] = l.[Region] AND t.[odd ]] id] = l.[odd ]] id] AND t.[Changed At] = l.[Changed At])"
	if got := definition.DeleteHeld(target, load, key, "Changed At", "scoot_swept"); got != want {
		t.Errorf("DeleteHeld:\n got %s\nwant %s", got, want)
	}
}

// A key on two rows of the source fails a sweep where an ordinary run may
// never have seen both, and the message says so.
func TestAKeyOnTwoRowsOfTheSourceIsSaidAsASweepFoundIt(t *testing.T) {
	def := definition.Definition{Columns: []definition.Column{{Name: "id", Type: "int"}}}
	got := definition.KeysRepeatedAtSource("dw.stg.orders", "dbo.orders", def, []string{"id"}, 2, []definition.RepeatedKey{{Values: []string{"7"}, Rows: 2}}).Message
	for _, says := range []string{"dbo.orders has 2 keys on more than one row", "nothing was changed in dw.stg.orders", "id 7 (2 rows)", "…",
		"a sweep reads the key of every row", "an ordinary run fails only when one extract holds both rows", "may never have seen"} {
		if !strings.Contains(got, says) {
			t.Errorf("%q does not say %q", got, says)
		}
	}
}

// More than half of the rows compared is most of the source, and half is not.
// The message says how much, names the full refresh and what it discards, and
// does not send the author of a protected pipeline to an option that skips it
// (#369).
func TestASweepSaysThatMostOfTheSourceIsReadAgainFromOverHalfOn(t *testing.T) {
	for _, silent := range [][2]int64{{0, 0}, {0, 1000}, {10, 1000}, {500, 1000}, {1, 2}} {
		if got := definition.MostIsReadAgain("dbo.orders", silent[0], silent[1], false); got != "" {
			t.Errorf("%d of %d rows: %q, want nothing", silent[0], silent[1], got)
		}
	}
	const much = "the sweep reads most of the source again: 501 of the 1,000 rows of dbo.orders it compared; a full refresh (--full-refresh) would probably be quicker, "
	if got, want := definition.MostIsReadAgain("dbo.orders", 501, 1000, false), much+"and discards the rows the source no longer has"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if got, want := definition.MostIsReadAgain("dbo.orders", 501, 1000, true), much+"but skips this pipeline, which is protected"; got != want {
		t.Errorf("protected:\ngot  %s\nwant %s", got, want)
	}
}
