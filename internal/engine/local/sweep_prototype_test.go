//go:build scoot_stagepoints

package local_test

// PROTOTYPE (#257): throwaway. `make prototype-sweep` runs every scenario and
// writes prototypes/key-sweep/transcript/. A check of a loss holds what
// happens; it does not say that is right.

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

const daily = merged + "overlap: 1 day\n"

// sweeps runs with --sweep and checks what the sweep found.
func (d *demo) sweeps(missing, changed, gone int64) engine.PipelineResult {
	d.t.Helper()
	d.sweep = true
	p := d.run()
	if p.Error != nil || p.Watermark == nil || p.Watermark.Sweep == nil {
		d.t.Errorf("the sweep: %s, %+v, %+v", summary(p), p.Error, p.Watermark)
		return p
	}
	if s := p.Watermark.Sweep; s.Missing != missing || s.Changed != changed || s.Gone != gone {
		d.t.Errorf("the sweep found %+v, want %d missing, %d changed, %d gone", *s, missing, changed, gone)
	}
	return p
}

func (d *demo) refused(code engine.PipelineErrorCode) {
	d.t.Helper()
	d.sweep = true
	d.fails(d.run(), code)
}

func TestPrototypeSweep(t *testing.T) {
	t.Run("01-an-outage", func(t *testing.T) {
		d := newDemo(t, "The mirror catches up days after an outage")
		d.exec(mergeTable)
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-14 09:00'), (2, N'open', '2026-12-15 09:00'), (3, N'open', '2026-12-19 10:00')")
		d.pipeline("orders", daily)
		d.merges(d.run(), 3, 0)
		d.say("The ordinary case: a row 20 hours late is inside the overlap. It is close to the edge, and the run says so.")
		d.exec("INSERT INTO {s}.src VALUES (4, N'open', '2026-12-18 14:00'), (5, N'open', '2026-12-20 09:00')")
		d.merges(d.run(), 3, 1)
		d.say("After an outage the mirror delivers a row that is 4 days old, and an old change to row 2.")
		d.exec("INSERT INTO {s}.src VALUES (6, N'open', '2026-12-16 09:00')")
		d.exec("UPDATE {s}.src SET status = N'paid', changed_at = '2026-12-16 10:00' WHERE id = 2")
		d.merges(d.run(), 2, 2)
		d.holds(idStatus, "1-open 2-open 3-open 4-open 5-open")
		d.say("Both are missed in silence. A sweep finds them.")
		d.sweep = true
		d.plan("--sweep")
		d.merges(d.sweeps(1, 1, 0), 4, 3)
		d.holds(idStatus, "1-open 2-paid 3-open 4-open 5-open 6-open")
		d.say("A second sweep finds nothing.")
		d.sweeps(0, 0, 0)
	})
	t.Run("02-what-it-cannot-see", func(t *testing.T) {
		d := newDemo(t, "LOSS: a change that does not move the watermark column")
		d.exec(mergeTable)
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-14'), (2, N'open', '2026-12-20')")
		d.pipeline("orders", daily)
		d.merges(d.run(), 2, 0)
		d.exec("UPDATE {s}.src SET status = N'paid' WHERE id = 1")
		d.sweeps(0, 0, 0)
		d.holds(idStatus, "1-open 2-open")
		d.say("A watermark column that moves back is seen: the sweep asks whether it differs, not whether it is later.")
		d.exec("UPDATE {s}.src SET status = N'void', changed_at = '2026-12-10' WHERE id = 1")
		d.sweeps(0, 1, 0)
		d.holds(idStatus, "1-void 2-open")
	})
	t.Run("03-deleted-at-the-source", func(t *testing.T) {
		d := newDemo(t, "Rows the source no longer has are counted, and stay")
		d.exec(mergeTable)
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-14'), (2, N'open', '2026-12-15'), (3, N'open', '2026-12-20')")
		d.pipeline("orders", daily)
		d.merges(d.run(), 3, 0)
		d.exec("DELETE FROM {s}.src WHERE id = 1")
		d.exec("UPDATE {s}.src SET id = 20 WHERE id = 2")
		d.sweeps(1, 0, 2)
		d.holds("id", "1 2 20 3")
	})
	t.Run("04-older-versions", func(t *testing.T) {
		d := newDemo(t, "duplicate_keys: newest. A range must not bring back an old version")
		d.exec(mergeTable)
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-14 09:00'), (1, N'paid', '2026-12-15 09:00'), (2, N'open', '2026-12-20')")
		d.pipeline("orders", daily+"duplicate_keys: newest\n")
		d.merges(d.run(), 2, 0)
		d.say("The older version of row 1 is not a difference.")
		d.sweeps(0, 0, 0)
		d.say("Row 3 arrives late with the very time of row 1's old version, so the range that fetches it reads that version too.")
		d.exec("INSERT INTO {s}.src VALUES (3, N'open', '2026-12-14 09:00')")
		d.sweeps(1, 0, 0)
		d.holds(idStatus, "1-paid 2-open 3-open")
	})
	t.Run("05-same-key-twice-far-apart", func(t *testing.T) {
		d := newDemo(t, "The source has a key twice, and no ordinary run ever sees both")
		d.exec(mergeTable)
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-14'), (2, N'open', '2026-12-18')")
		d.pipeline("orders", daily)
		d.merges(d.run(), 2, 0)
		d.exec("INSERT INTO {s}.src VALUES (1, N'paid', '2026-12-20')")
		d.merges(d.run(), 2, 2)
		d.say("The sweep sees both, and stops.")
		d.refused(engine.FailCheckFailed)
		d.holds(idStatus, "1-paid 2-open")
	})
	t.Run("06-keys-the-target-calls-equal", func(t *testing.T) {
		d := newDemo(t, "Two keys at the source, one to the target's collation: ordinary runs lose a row, a sweep stops")
		d.exec("CREATE TABLE {s}.src (code nvarchar(10) COLLATE Latin1_General_BIN2 NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (N'a1', N'open', '2026-12-14'), (N'b1', N'open', '2026-12-18')")
		d.pipeline("orders", strings.Replace(daily, "key: [id]", "key: [code]", 1))
		d.merges(d.run(), 2, 0)
		d.exec("INSERT INTO {s}.src VALUES (N'A1', N'paid', '2026-12-20')")
		d.merges(d.run(), 2, 2)
		d.holds("code + N'-' + status", "A1-paid b1-open")
		d.refused(engine.FailCheckFailed)
	})
	t.Run("07-refusals-and-first-run", func(t *testing.T) {
		d := newDemo(t, "Where a sweep is refused, and where it has nothing to do")
		d.exec(mergeTable)
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-14')")
		d.pipeline("orders", strings.Replace(merged, "watermark: changed_at\n", "", 1))
		d.refused(engine.BlockSweep)
		d.pipeline("orders", strings.Replace(marked, "watermark: id", "watermark: changed_at", 1))
		d.refused(engine.BlockSweep)
		d.pipeline("orders", daily)
		d.say("A first run reads everything: there is nothing to compare, and no sweep is made.")
		d.sweep = true
		d.merges(d.run(), 1, 0)
	})
	t.Run("08-a-failed-sweep", func(t *testing.T) {
		d := newDemo(t, "A sweep that fails before its commit changes nothing, and leaves nothing behind")
		d.exec(mergeTable)
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-20')")
		d.pipeline("orders", daily)
		d.merges(d.run(), 1, 0)
		d.exec("INSERT INTO {s}.src VALUES (2, N'open', '2026-12-10')")
		d.point = engine.StagePointBeforeCommit
		d.refused(engine.FailApplyFailed)
		d.holds("id", "1")
		if n := len(d.f.Query("SELECT name FROM sys.tables WHERE schema_id = SCHEMA_ID(N'" + d.f.Schema + "') AND name LIKE N'scoot[_]load%'")); n != 0 {
			d.t.Errorf("%d tables left behind", n)
		}
		d.sweeps(1, 0, 0)
		d.holds("id", "1 2")
	})
	t.Run("09-scattered", func(t *testing.T) {
		d := newDemo(t, "Many scattered late rows are read in at most 200 ranges")
		d.exec(mergeTable)
		d.exec("INSERT INTO {s}.src SELECT TOP (10000) n, N'open', DATEADD(minute, n, '2026-12-01') FROM (SELECT ROW_NUMBER() OVER (ORDER BY (SELECT 1)) AS n FROM sys.all_columns a CROSS JOIN sys.all_columns b) AS x WHERE n % 20 <> 0 OR n > 9000")
		d.pipeline("orders", strings.Replace(daily, "1 day", "1 hour", 1))
		d.run()
		d.exec("INSERT INTO {s}.src SELECT TOP (450) 20 * n, N'late', DATEADD(minute, 20 * n, '2026-12-01') FROM (SELECT ROW_NUMBER() OVER (ORDER BY (SELECT 1)) AS n FROM sys.all_columns) AS x")
		p := d.sweeps(450, 0, 0)
		d.say("450 rows were missing, every twentieth. The nearest ranges are joined until there are few enough, so the rows between are read again, %d in all; only %d are merged.", *p.RowsExtracted, *p.RowsInserted)
		if r := p.Watermark.Sweep.Ranges; r > 200 {
			t.Errorf("%d ranges", r)
		}
		d.sweeps(0, 0, 0)
	})
	t.Run("10-nulls-and-the-future", func(t *testing.T) {
		d := newDemo(t, "Rows with no watermark, or one in the future, are read on every run and are no difference")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-14'), (2, N'open', NULL), (3, N'open', '2062-12-20'), (4, N'open', '2026-12-20')")
		d.pipeline("orders", daily)
		d.merges(d.run(), 4, 0)
		d.sweeps(0, 0, 0)
		d.say("Row 1 loses its time: only the ordinary read sees it, as it does on every run.")
		d.exec("UPDATE {s}.src SET changed_at = NULL, status = N'paid' WHERE id = 1")
		d.sweeps(0, 0, 0)
		d.holds(idStatus, "1-paid 2-open 3-open 4-open")
	})
	t.Run("11-a-widened-query", func(t *testing.T) {
		d := newDemo(t, "A query is widened: the sweep loads the old rows it brings in")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, region nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, N'south', '2026-12-10'), (2, N'north', '2026-12-20')")
		query := "source: src\nquery: SELECT id, region, changed_at FROM {s}.src%s\ntarget: {s}.dst\nstrategy: merge\nkey: [id]\nwatermark: changed_at\n"
		d.pipeline("orders", fmt.Sprintf(query, " WHERE region = N'north'"))
		d.merges(d.run(), 1, 0)
		d.pipeline("orders", fmt.Sprintf(query, ""))
		d.sweeps(1, 0, 0)
		d.holds("id", "1 2")
	})
	t.Run("12-key-holds-the-watermark", func(t *testing.T) {
		d := newDemo(t, "The watermark is part of the key, so every version of a row is kept")
		d.exec(mergeTable)
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-10'), (1, N'paid', '2026-12-20')")
		d.pipeline("orders", strings.Replace(daily, "key: [id]", "key: [id, changed_at]", 1))
		d.merges(d.run(), 2, 0)
		d.exec("INSERT INTO {s}.src VALUES (1, N'held', '2026-12-12')")
		d.sweeps(1, 0, 0)
		d.sweeps(0, 0, 0)
		d.holds(idStatus, "1-held 1-open 1-paid")
	})
	t.Run("13-an-override-that-rounds", func(t *testing.T) {
		d := newDemo(t, "The target rounds the watermark and the key; the sweep still finds one row and then none")
		d.exec("CREATE TABLE {s}.src (id bigint NOT NULL, changed_at datetime2(6) NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, '2026-12-10 09:00:00.600000'), (2, '2026-12-20 09:00:00.600000')")
		d.pipeline("orders", daily+"columns:\n  id: {type: int}\n  changed_at: {type: datetime2(0)}\n")
		d.merges(d.run(), 2, 0)
		d.sweeps(0, 0, 0)
		d.exec("INSERT INTO {s}.src VALUES (3, '2026-12-11 09:00:00.600000')")
		d.sweeps(1, 0, 0)
		d.sweeps(0, 0, 0)
		d.holds("id", "1 2 3")
	})

	// Every type: the first row, the smallest later value which arrives late,
	// and a newest row far above. The second sweep must find nothing.
	const at = "'2026-12-10T10:00:00%s'"
	for _, c := range []struct{ name, typ, first, late, newest string }{
		{"int", "int", "-5", "-4", "1000"},
		{"decimal", "decimal(38,10)", "1234567890123456789012345678.0000000001", "1234567890123456789012345678.0000000002", "2234567890123456789012345678"},
		{"money", "money", "12.3456", "12.3457", "1000"},
		{"date", "date", "'2026-12-10'", "'2026-12-11'", "'2026-12-20'"},
		{"smalldatetime", "smalldatetime", fmt.Sprintf(at, ""), "'2026-12-10T10:01:00'", "'2026-12-20'"},
		{"datetime", "datetime", fmt.Sprintf(at, ".003"), fmt.Sprintf(at, ".007"), "'2026-12-20'"},
		{"datetime2-3", "datetime2(3)", fmt.Sprintf(at, ".003"), fmt.Sprintf(at, ".004"), "'2026-12-20'"},
		{"datetime2-7", "datetime2(7)", fmt.Sprintf(at, ".1234567"), fmt.Sprintf(at, ".1234579"), "'2026-12-20'"},
	} {
		t.Run("20-sql-server-"+c.name, func(t *testing.T) {
			d := newDemo(t, "SQL Server "+c.typ)
			d.exec("CREATE TABLE {s}.src (id int NOT NULL, w " + c.typ + " NOT NULL)")
			d.exec("INSERT INTO {s}.src VALUES (1, " + c.first + "), (3, " + c.newest + ")")
			d.pipeline("orders", strings.Replace(merged, "changed_at", "w", 1))
			d.merges(d.run(), 2, 0)
			d.exec("INSERT INTO {s}.src VALUES (2, " + c.late + ")")
			d.merges(d.sweeps(1, 0, 0), 2, 1)
			d.sweeps(0, 0, 0)
			d.holds("id", "1 2 3")
		})
	}
	t.Run("20-sql-server-rowversion", func(t *testing.T) {
		d := newDemo(t, "SQL Server rowversion: a row the target lost is found again")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, w rowversion NOT NULL)")
		d.exec("INSERT INTO {s}.src (id) VALUES (1), (2), (3)")
		d.pipeline("orders", strings.Replace(merged, "changed_at", "w", 1))
		d.merges(d.run(), 3, 0)
		d.exec("DELETE FROM {s}.dst WHERE id = 1")
		d.merges(d.sweeps(1, 0, 0), 2, 1)
		d.sweeps(0, 0, 0)
		d.holds("id", "1 2 3")
	})
	for _, c := range []struct{ name, typ, first, late, newest string }{
		{"number", "NUMBER", "12.5", "12.6", "1000"},
		{"date", "DATE", "TO_DATE('2026-12-10 10:00:00','YYYY-MM-DD HH24:MI:SS')", "TO_DATE('2026-12-10 10:00:01','YYYY-MM-DD HH24:MI:SS')", "DATE '2026-12-20'"},
		{"timestamp-6", "TIMESTAMP(6)", "TIMESTAMP '2026-12-10 10:00:00.123456'", "TIMESTAMP '2026-12-10 10:00:00.123457'", "TIMESTAMP '2026-12-20 00:00:00'"},
		{"timestamp-9", "TIMESTAMP(9)", "TIMESTAMP '2026-12-10 10:00:00.123456789'", "TIMESTAMP '2026-12-10 10:00:00.123456989'", "TIMESTAMP '2026-12-20 00:00:00'"},
	} {
		for _, form := range []string{"table: %s", "query: SELECT * FROM %s"} {
			name := "21-oracle-" + c.name + "-" + form[:5]
			t.Run(name, func(t *testing.T) {
				d := newDemo(t, "Oracle "+c.typ+", read as a "+form[:5])
				d.o = testdb.NewOracle(t)
				d.files["sources/ora.yaml"] = d.o.SourceFile()
				table := d.o.CreateTable("SRC", "ID VARCHAR2(5) NOT NULL, NOTE VARCHAR2(10), W "+c.typ+" NOT NULL")
				d.o.Exec("INSERT INTO " + table + " VALUES ('a', 'x', " + c.first + ")")
				d.o.Exec("INSERT INTO " + table + " VALUES ('c', 'x', " + c.newest + ")")
				d.pipeline("orders", "source: ora\n"+fmt.Sprintf(form, table)+"\ntarget: {s}.dst\nstrategy: merge\nkey: [ID]\nwatermark: W\n")
				d.merges(d.run(), 2, 0)
				d.o.Exec("INSERT INTO " + table + " VALUES ('b', 'x', " + c.late + ")")
				d.merges(d.sweeps(1, 0, 0), 2, 1)
				d.sweeps(0, 0, 0)
				d.holds("ID", "a b c")
			})
		}
	}
}

// TestPrototypeSweepSpeed times the ways to put right a merge that missed
// rows, on 150,000 rows of about 600 bytes.
func TestPrototypeSweepSpeed(t *testing.T) {
	if os.Getenv("SCOOT_PROTOTYPE_SPEED") == "" {
		t.Skip("make prototype-sweep-speed")
	}
	d := &demo{t: t, f: testdb.New(t)}
	d.files = map[string]string{"scoot_project.yaml": d.f.ProjectFile(), "sources/src.yaml": d.f.SourceFile()}
	d.exec("CREATE TABLE {s}.src (id int NOT NULL PRIMARY KEY, a nvarchar(150) NOT NULL, b nvarchar(150) NOT NULL, changed_at datetime2(3) NOT NULL INDEX ix_changed)")
	d.exec(`INSERT INTO {s}.src SELECT TOP (150000) n, CONCAT(REPLICATE(N'x', 130), n), CONCAT(REPLICATE(N'y', 130), n % 977), DATEADD(second, n, '2026-01-01')
FROM (SELECT ROW_NUMBER() OVER (ORDER BY (SELECT 1)) AS n FROM sys.all_columns a CROSS JOIN sys.all_columns b) AS x`)
	usual := merged + "overlap: 1 hour\nclustered_index: [id]\n"
	one := func(what, yaml string, sweep bool) {
		d.pipeline("p", yaml)
		d.sweep = sweep
		started := time.Now()
		p := d.run()
		if p.Error != nil {
			t.Fatal(p.Error)
		}
		found := ""
		if p.Watermark != nil && p.Watermark.Sweep != nil {
			found = fmt.Sprintf("  sweep %+v", *p.Watermark.Sweep)
		}
		t.Logf("%-34s read %7d  extract %5d  load %5d  apply %5d  whole run %5d ms%s", what, *p.RowsExtracted, *p.ExtractMS, *p.LoadMS, *p.ApplyMS, time.Since(started).Milliseconds(), found)
	}
	one("first run", usual, false)
	for range 2 {
		one("ordinary run", usual, false)
		one("sweep, nothing missing", usual, true)
		d.exec("DELETE FROM {s}.dst WHERE id BETWEEN 50000 AND 51499")
		one("sweep, 1% missing, together", usual, true)
		d.exec("DELETE FROM {s}.dst WHERE id % 100 = 7")
		one("sweep, 1% missing, scattered", usual, true)
		one("merge that reads everything", strings.Replace(usual, "1 hour", "300 days", 1), false)
	}
}
