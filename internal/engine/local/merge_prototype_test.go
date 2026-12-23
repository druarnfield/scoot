//go:build scoot_stagepoints

package local_test

// PROTOTYPE (#258): throwaway. `make prototype-merge` runs every scenario and
// writes prototypes/merge-by-key/transcript/. A check that a row was lost or
// left behind holds what happens; it does not say that is right.

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

const merged = "source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: merge\nkey: [id]\nwatermark: changed_at\n"
const mergeTable = "CREATE TABLE {s}.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)"
const idStatus = "CAST(id AS nvarchar(5)) + N'-' + status"

// merges checks a merge's two counts: rows of the extract loaded, and rows of
// the target they replaced.
func (d *demo) merges(p engine.PipelineResult, loaded, replaced int64) {
	d.t.Helper()
	d.want(p, loaded)
	if p.RowsDeleted == nil || *p.RowsDeleted != replaced {
		d.t.Errorf("replaced %v rows, want %d", p.RowsDeleted, replaced)
	}
}

func TestPrototypeMerge(t *testing.T) {
	t.Run("01-ordinary-life", func(t *testing.T) {
		d := newDemo(t, "First run, a changed row and a new one, a retry, a failed run, a full refresh")
		d.exec(mergeTable)
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-20 09:00'), (2, N'open', '2026-12-20 10:00')")
		d.pipeline("orders", merged)
		d.plan()
		d.merges(d.run(), 2, 0)
		d.exec("UPDATE {s}.src SET status = N'paid', changed_at = '2026-12-21 09:00' WHERE id = 1")
		d.exec("INSERT INTO {s}.src VALUES (3, N'open', '2026-12-21 10:00')")
		d.plan()
		d.say("Three rows are read: the two that changed, and row 2, which holds the watermark's own value. It replaces itself.")
		d.merges(d.run(), 3, 2)
		d.holds(idStatus, "1-paid 2-open 3-open")
		d.say("Nothing new, no run key: only the newest row is read again.")
		d.merges(d.run(), 1, 1)
		d.exec("UPDATE {s}.src SET status = N'sent', changed_at = '2026-12-22 09:00' WHERE id = 1")
		d.say("The run fails after the rows and the watermark were written and before the commit.")
		d.point = engine.StagePointBeforeCommit
		d.fails(d.run(), engine.FailApplyFailed)
		d.holds(idStatus, "1-paid 2-open 3-open")
		d.say("The commit lands and its answer is lost; the retry has no run key.")
		d.point = engine.StagePointAfterCommit
		d.merges(d.run(), 2, 2)
		d.merges(d.run(), 1, 1)
		d.holds(idStatus, "1-sent 2-open 3-open")
		d.plan("--full-refresh")
		d.want(d.run(true), 3)
	})
	t.Run("02-deleted-at-the-source", func(t *testing.T) {
		d := newDemo(t, "LEFT BEHIND: rows deleted at the source, and a key that was changed there")
		d.exec(mergeTable)
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-20'), (2, N'open', '2026-12-20'), (3, N'open', '2026-12-21')")
		d.pipeline("orders", merged)
		d.merges(d.run(), 3, 0)
		d.exec("DELETE FROM {s}.src WHERE id = 1")
		d.exec("UPDATE {s}.src SET id = 20, changed_at = '2026-12-22' WHERE id = 2")
		d.plan()
		d.merges(d.run(), 2, 1)
		d.say("The source has two rows, 3 and 20. The target keeps 1, which was deleted, and 2, which is now 20. Nothing in plan or run says so.")
		d.holds("id", "1 2 20 3")
		d.want(d.run(true), 2)
		d.holds("id", "20 3")
	})
	t.Run("03-same-key-twice", func(t *testing.T) {
		d := newDemo(t, "One extract holds a key twice")
		d.exec(mergeTable)
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-20 09:00'), (1, N'paid', '2026-12-20 10:00'), (2, N'open', '2026-12-20 09:30')")
		d.pipeline("orders", merged)
		d.say("The default: the run fails, on a first run too, and the target is not touched.")
		d.fails(d.run(), engine.FailCheckFailed)
		d.say("The other choice, for a source that is a log of changes: keep the row with the greatest watermark.")
		d.pipeline("orders", merged+"duplicate_keys: newest\n")
		d.merges(d.run(), 2, 0)
		d.holds(idStatus, "1-paid 2-open")
		d.exec("INSERT INTO {s}.src VALUES (1, N'sent', '2026-12-20 11:00')")
		d.merges(d.run(), 1, 1)
		d.holds(idStatus, "1-sent 2-open")
		d.say("Two newest rows: neither is the newest, so this fails whatever is declared.")
		d.exec("INSERT INTO {s}.src VALUES (2, N'paid', '2026-12-20 12:00'), (2, N'void', '2026-12-20 12:00')")
		d.fails(d.run(), engine.FailCheckFailed)
		d.holds(idStatus, "1-sent 2-open")
	})
	t.Run("04-null-key", func(t *testing.T) {
		d := newDemo(t, "A NULL in the key")
		d.exec("CREATE TABLE {s}.src (id int NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-20'), (NULL, N'open', '2026-12-21')")
		d.pipeline("orders", merged)
		d.fails(d.run(), engine.FailCheckFailed)
	})
	t.Run("05-overlap-late-commit-oracle", func(t *testing.T) {
		d := newDemo(t, "An overlap catches a transaction that was open while the extract ran (Oracle)")
		d.o = testdb.NewOracle(t)
		d.files["sources/ora.yaml"] = d.o.SourceFile()
		table := d.o.CreateTable("ORDERS", "ID NUMBER(10) NOT NULL, CHANGED_AT TIMESTAMP(6) NOT NULL")
		d.o.Exec("INSERT INTO " + table + " VALUES (1, TIMESTAMP '2026-12-20 09:00:00')")
		cfg, _ := testdb.Oracle()
		db, err := sql.Open("oracle", fmt.Sprintf("oracle://%s:%s@%s:%d/%s", cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.ServiceName))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		for _, v := range []string{"(2, TIMESTAMP '2026-12-20 09:50:00')", "(3, TIMESTAMP '2026-12-20 07:00:00')"} {
			if _, err := tx.Exec("INSERT INTO " + table + " VALUES " + v); err != nil {
				t.Fatal(err)
			}
		}
		d.say("Session A inserts row 2 (09:50) and row 3 (07:00) and does not commit. Session B inserts row 4 (10:00) and commits.")
		d.o.Exec("INSERT INTO " + table + " VALUES (4, TIMESTAMP '2026-12-20 10:00:00')")
		d.pipeline("orders", "source: ora\ntable: "+table+"\ntarget: {s}.dst\nstrategy: merge\nkey: [ID]\nwatermark: CHANGED_AT\noverlap: 2 hours\n")
		d.merges(d.run(), 2, 0)
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		d.say("Session A commits.")
		d.plan()
		d.merges(d.run(), 3, 2)
		d.say("Row 2 was inside the two hours and is caught; rows 1 and 4 were read again and are there once. Row 3 is older than the overlap and is LOST in silence.")
		d.holds("ID", "1 2 4")
	})
	t.Run("06-overlap-counts-from-the-watermark", func(t *testing.T) {
		d := newDemo(t, "An overlap counts back from the watermark, in the watermark's own unit; changing it stops nothing")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, seq bigint NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, 100), (2, 200), (3, 1000)")
		number := "source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: merge\nkey: [id]\nwatermark: seq\n"
		d.pipeline("orders", number+"overlap: 100\n")
		d.merges(d.run(), 3, 0)
		d.say("100 means values from 900 on, not 100 rows: one row is read again.")
		d.merges(d.run(), 1, 1)
		d.exec("INSERT INTO {s}.src VALUES (4, 150)")
		d.merges(d.run(), 1, 1)
		d.say("Row 4 was below the overlap. A longer overlap, once, brings it in.")
		d.pipeline("orders", number+"overlap: 900\n")
		d.plan()
		d.merges(d.run(), 4, 3)
		d.holds("id", "1 2 3 4")
		d.say("A length of time on a number is refused.")
		d.pipeline("orders", number+"overlap: 2 hours\n")
		d.fails(d.run(), engine.BlockInvalidWatermark)
	})
	t.Run("07-ties-nulls-and-the-future", func(t *testing.T) {
		d := newDemo(t, "The three that hurt append: a tie, a NULL and a date in the future")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at date NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-20'), (2, N'open', NULL), (3, N'open', '2062-12-20')")
		d.pipeline("orders", merged)
		d.say("The watermark is the greatest value that is not in the future. Row 2 (NULL) and row 3 (2062) stay above it.")
		d.merges(d.run(), 3, 0)
		d.exec("INSERT INTO {s}.src VALUES (4, N'open', '2026-12-20')")
		d.exec("UPDATE {s}.src SET status = N'paid' WHERE id IN (2, 3)")
		d.merges(d.run(), 4, 3)
		d.say("Row 4, a tie, is loaded, and so are the changes to 2 and 3.")
		d.holds(idStatus, "1-open 2-paid 3-paid 4-open")
		d.exec("INSERT INTO {s}.src VALUES (5, N'open', '2026-12-21')")
		d.merges(d.run(), 5, 4)
		d.holds(idStatus, "1-open 2-paid 3-paid 4-open 5-open")
	})
	t.Run("08-watermark-added-changed-dropped", func(t *testing.T) {
		d := newDemo(t, "A watermark added, changed and dropped: nothing stops, each reads every row once")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL, seq int NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-20', 1), (2, N'open', '2026-12-21', 2)")
		bare := strings.Replace(merged, "watermark: changed_at\n", "", 1)
		d.pipeline("orders", bare)
		d.merges(d.run(), 2, 0)
		d.pipeline("orders", merged)
		d.plan()
		d.merges(d.run(), 2, 2)
		d.pipeline("orders", bare+"watermark: seq\n")
		d.merges(d.run(), 2, 2)
		d.merges(d.run(), 1, 1)
		d.pipeline("orders", bare)
		d.plan()
		d.merges(d.run(), 2, 2)
		d.holds(idStatus, "1-open 2-open")
	})
	t.Run("09-key-changed", func(t *testing.T) {
		d := newDemo(t, "A changed key stops the run")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, line int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, 1, N'open', '2026-12-20'), (1, 2, N'open', '2026-12-21')")
		lines := strings.Replace(merged, "key: [id]", "key: [id, line]", 1)
		d.pipeline("orders", lines)
		d.merges(d.run(), 2, 0)
		d.say("The same key in another order and case is the same key.")
		d.pipeline("orders", strings.Replace(merged, "key: [id]", "key: [LINE, id]", 1))
		d.merges(d.run(), 1, 1)
		d.pipeline("orders", merged)
		d.plan()
		d.fails(d.run(), engine.BlockKeyChanged)
	})
	t.Run("10-column-added", func(t *testing.T) {
		d := newDemo(t, "The extract gains a column: every row is read once, so no old row is left with NULL")
		d.exec(mergeTable)
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-20'), (2, N'open', '2026-12-21')")
		d.pipeline("orders", merged)
		d.merges(d.run(), 2, 0)
		d.exec("ALTER TABLE {s}.src ADD region nvarchar(10) NULL")
		d.exec("UPDATE {s}.src SET region = N'north'")
		d.plan()
		d.merges(d.run(), 2, 2)
		d.holds("CAST(id AS nvarchar(5)) + N'-' + COALESCE(region, N'NULL')", "1-north 2-north")
	})
	t.Run("11-query-changed", func(t *testing.T) {
		d := newDemo(t, "The query is widened: a warning, and the row it brings in is not loaded until it changes")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, region nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, N'south', '2026-12-20'), (2, N'north', '2026-12-21')")
		query := "source: src\nquery: SELECT id, region, changed_at FROM {s}.src%s\ntarget: {s}.dst\nstrategy: merge\nkey: [id]\nwatermark: changed_at\n"
		d.pipeline("orders", fmt.Sprintf(query, " WHERE region = N'north'"))
		d.merges(d.run(), 1, 0)
		d.pipeline("orders", fmt.Sprintf(query, ""))
		d.plan()
		d.merges(d.run(), 1, 1)
		d.holds("id", "2")
		d.exec("UPDATE {s}.src SET changed_at = '2026-12-22' WHERE id = 1")
		d.merges(d.run(), 2, 1)
		d.holds("id", "1 2")
	})
	t.Run("12-keys-the-target-calls-equal", func(t *testing.T) {
		d := newDemo(t, "Two keys at the source, one to the target's collation")
		d.exec("CREATE TABLE {s}.src (code nvarchar(10) COLLATE Latin1_General_BIN2 NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (N'a1', N'open', '2026-12-20'), (N'A1', N'paid', '2026-12-20')")
		d.pipeline("orders", strings.Replace(merged, "key: [id]", "key: [code]", 1))
		d.say("In one extract it is caught: the check runs on the server, in the target's collation.")
		d.fails(d.run(), engine.FailCheckFailed)
		d.exec("DELETE FROM {s}.src WHERE status = N'paid'")
		d.merges(d.run(), 1, 0)
		d.exec("INSERT INTO {s}.src VALUES (N'A1', N'paid', '2026-12-21')")
		d.exec("UPDATE {s}.src SET changed_at = '2026-12-19' WHERE status = N'open'")
		d.say("In two extracts it is not. A1 replaces a1: a row is LOST in silence.")
		d.merges(d.run(), 1, 1)
		d.holds("code + N'-' + status", "A1-paid")
	})
	t.Run("13-merge-without-a-watermark", func(t *testing.T) {
		d := newDemo(t, "Merge with no watermark: for a source that keeps only its recent rows")
		d.exec(mergeTable)
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-20'), (2, N'open', '2026-12-20')")
		d.pipeline("orders", strings.Replace(merged, "watermark: changed_at\n", "", 1))
		d.merges(d.run(), 2, 0)
		d.exec("DELETE FROM {s}.src WHERE id = 1")
		d.exec("UPDATE {s}.src SET status = N'paid' WHERE id = 2")
		d.plan()
		d.say("Row 1 was purged at the source and the target keeps it. A full pipeline would have dropped it.")
		d.merges(d.run(), 1, 1)
		d.holds(idStatus, "1-open 2-paid")
	})
	t.Run("14-protected", func(t *testing.T) {
		d := newDemo(t, "A protected pipeline whose watermark column changes")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL, seq int NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-20', 1)")
		d.pipeline("orders", merged+"protected: true\n")
		d.merges(d.run(), 1, 0)
		d.pipeline("orders", strings.Replace(merged, "watermark: changed_at", "watermark: seq", 1)+"protected: true\n")
		d.say("Under append this stays stopped until protection is removed. Here it carries on.")
		d.merges(d.run(), 1, 1)
	})
	t.Run("15-newest-row-deleted", func(t *testing.T) {
		d := newDemo(t, "The newest row is deleted at the source: the watermark steps back, and loses nothing")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, seq int NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, 90), (2, 100)")
		d.pipeline("orders", "source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: merge\nkey: [id]\nwatermark: seq\noverlap: 20\n")
		d.merges(d.run(), 2, 0)
		d.exec("DELETE FROM {s}.src WHERE id = 2")
		d.merges(d.run(), 1, 1)
		d.exec("INSERT INTO {s}.src VALUES (3, 95)")
		d.merges(d.run(), 2, 1)
		d.holds("id", "1 2 3")
	})

	// Every type: a run, a second that reads only its newest row again, the
	// smallest later value, a third run that reads both.
	const at = "'2026-12-20T10:00:00%s'"
	for _, c := range []struct{ name, typ, first, next string }{
		{"int", "int", "-5", "-4"}, {"decimal", "decimal(38,10)", "1234567890123456789012345678.0000000001", "1234567890123456789012345678.0000000002"},
		{"money", "money", "12.3456", "12.3457"}, {"date", "date", "'2026-12-20'", "'2026-12-21'"},
		{"smalldatetime", "smalldatetime", fmt.Sprintf(at, ""), "'2026-12-20T10:01:00'"},
		{"datetime", "datetime", fmt.Sprintf(at, ".003"), fmt.Sprintf(at, ".007")},
		{"datetime2-3", "datetime2(3)", fmt.Sprintf(at, ".003"), fmt.Sprintf(at, ".004")},
		{"datetime2-7", "datetime2(7)", fmt.Sprintf(at, ".1234567"), fmt.Sprintf(at, ".1234570")},
	} {
		for _, overlap := range []string{"", "1"} {
			name, line := "20-sql-server-"+c.name, ""
			if overlap != "" {
				name, line = name+"-overlap", "overlap: 1 hour\n"
				if strings.Contains("int decimal money", c.name) {
					line = "overlap: 1\n"
				}
			}
			t.Run(name, func(t *testing.T) {
				d := newDemo(t, "SQL Server "+c.typ)
				d.exec("CREATE TABLE {s}.src (id int NOT NULL, w " + c.typ + " NOT NULL)")
				d.exec("INSERT INTO {s}.src VALUES (1, " + c.first + ")")
				d.pipeline("orders", strings.Replace(merged, "changed_at", "w", 1)+line)
				d.merges(d.run(), 1, 0)
				d.merges(d.run(), 1, 1)
				d.exec("INSERT INTO {s}.src VALUES (2, " + c.next + ")")
				d.merges(d.run(), 2, 1)
				d.holds("id", "1 2")
			})
		}
	}
	for _, c := range []struct{ name, typ, first, next, overlap string }{
		{"number", "NUMBER", "12.5", "12.6", "1"},
		{"date", "DATE", "TO_DATE('2026-12-20 10:00:00','YYYY-MM-DD HH24:MI:SS')", "TO_DATE('2026-12-20 10:00:01','YYYY-MM-DD HH24:MI:SS')", "1 hour"},
		{"timestamp-9", "TIMESTAMP(9)", "TIMESTAMP '2026-12-20 10:00:00.123456789'", "TIMESTAMP '2026-12-20 10:00:00.123456790'", "1 hour"},
	} {
		t.Run("21-oracle-"+c.name, func(t *testing.T) {
			d := newDemo(t, "Oracle "+c.typ)
			d.o = testdb.NewOracle(t)
			d.files["sources/ora.yaml"] = d.o.SourceFile()
			table := d.o.CreateTable("SRC", "ID NUMBER(5) NOT NULL, W "+c.typ+" NOT NULL")
			d.o.Exec("INSERT INTO " + table + " VALUES (1, " + c.first + ")")
			d.pipeline("orders", "source: ora\nquery: SELECT * FROM "+table+"\ntarget: {s}.dst\nstrategy: merge\nkey: [ID]\nwatermark: W\noverlap: "+c.overlap+"\n")
			d.merges(d.run(), 1, 0)
			d.merges(d.run(), 1, 1)
			d.o.Exec("INSERT INTO " + table + " VALUES (2, " + c.next + ")")
			d.merges(d.run(), 2, 1)
			d.holds("ID", "1 2")
		})
	}
}

// TestPrototypeMergeSpeed times one ordinary run of each way to keep a target
// of a million rows, with 1% of them changed since the last.
func TestPrototypeMergeSpeed(t *testing.T) {
	if os.Getenv("SCOOT_PROTOTYPE_SPEED") == "" {
		t.Skip("make prototype-merge-speed")
	}
	f := testdb.New(t)
	d := &demo{t: t, f: f, files: map[string]string{"scoot_project.yaml": f.ProjectFile(), "sources/src.yaml": f.SourceFile()}}
	d.exec("CREATE TABLE {s}.src (id int NOT NULL PRIMARY KEY, a nvarchar(60) NOT NULL, b nvarchar(60) NOT NULL, c decimal(18,4) NOT NULL, changed_at datetime2(3) NOT NULL INDEX ix_changed)")
	d.exec(`INSERT INTO {s}.src SELECT TOP (1000000) n, CONCAT(N'customer name ', n), CONCAT(N'some more text ', n % 977), n / 7.0, DATEADD(second, n, '2026-01-01')
FROM (SELECT ROW_NUMBER() OVER (ORDER BY (SELECT 1)) AS n FROM sys.all_columns a CROSS JOIN sys.all_columns b) AS x`)
	base := "source: src\ntable: {s}.src\ntarget: {s}.%s\nstrategy: %s\n"
	kinds := []struct{ name, yaml string }{
		{"full", fmt.Sprintf(base, "d_full", "full")},
		{"merge, heap", fmt.Sprintf(base, "d_heap", "merge") + "key: [id]\nwatermark: changed_at\n"},
		{"merge, clustered on the key", fmt.Sprintf(base, "d_index", "merge") + "key: [id]\nwatermark: changed_at\nclustered_index: [id]\n"},
	}
	one := func(yaml string) engine.PipelineResult {
		for name := range d.files {
			if strings.HasPrefix(name, "pipelines/") {
				delete(d.files, name)
			}
		}
		d.pipeline("p", yaml)
		p := d.run()
		if p.Error != nil {
			t.Fatal(p.Error)
		}
		return p
	}
	for _, k := range kinds {
		one(k.yaml)
	}
	for round := range 3 {
		d.exec(fmt.Sprintf("UPDATE {s}.src SET a = CONCAT(N'changed ', id), changed_at = DATEADD(second, id, '2026-%02d-01') WHERE id %% 100 = %d", round+6, round))
		for _, k := range kinds {
			started := time.Now()
			p := one(k.yaml)
			t.Logf("round %d  %-28s read %8d  replaced %8d  extract %5d ms  load %5d ms  apply %5d ms  whole run %5d ms", round+1, k.name,
				*p.RowsExtracted, *p.RowsDeleted, *p.ExtractMS, *p.LoadMS, *p.ApplyMS, time.Since(started).Milliseconds())
		}
	}
}
