//go:build scoot_stagepoints

package local_test

// PROTOTYPE (#252): throwaway. `make prototype-watermark` runs every
// scenario against the compose databases and writes what happened to
// prototypes/watermark-on-append/transcript/. The checks hold what the
// README claims, losses and duplicates included: a check that a row was
// lost is not a check that losing it is right.

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/sijms/go-ora/v3"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

type demo struct {
	t     *testing.T
	f     *testdb.Fixture
	o     *testdb.OracleFixture
	files map[string]string
	out   strings.Builder
	point engine.StagePoint // the next run dies here
	key   string
	sweep bool // the next run sweeps (#257)
}

func newDemo(t *testing.T, title string) *demo {
	t.Parallel()
	d := &demo{t: t, f: testdb.New(t)}
	d.files = map[string]string{"scoot_project.yaml": d.f.ProjectFile(), "sources/src.yaml": d.f.SourceFile()}
	fmt.Fprintf(&d.out, "# %s\n", title)
	t.Cleanup(func() {
		text := strings.NewReplacer(d.f.Schema, "demo", testdb.Database(), "dw", d.f.Project, "demo").Replace(d.out.String())
		if d.o != nil {
			text = strings.ReplaceAll(text, d.o.Name(""), "")
		}
		if dir := os.Getenv("SCOOT_PROTOTYPE_OUT"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, t.Name()[strings.LastIndex(t.Name(), "/")+1:]+".md"), []byte(text), 0o644); err != nil {
				t.Error(err)
			}
		}
		t.Log("\n" + text)
	})
	return d
}

func (d *demo) say(format string, args ...any) { fmt.Fprintf(&d.out, "\n"+format+"\n", args...) }

func (d *demo) exec(tsql string) {
	d.f.Exec(strings.ReplaceAll(tsql, "{s}", d.f.Schema))
	fmt.Fprintf(&d.out, "\n    sql> %s\n", strings.ReplaceAll(tsql, "{s}", "demo"))
}

// pipeline declares pipelines/<name>.yaml; {s} is the test's schema.
func (d *demo) pipeline(name, text string) {
	d.files["pipelines/"+name+".yaml"] = strings.ReplaceAll(text, "{s}", d.f.Schema)
	fmt.Fprintf(&d.out, "\npipelines/%s.yaml\n\n    %s\n", name, strings.ReplaceAll(strings.TrimSpace(d.files["pipelines/"+name+".yaml"]), "\n", "\n    "))
}

func (d *demo) vars() map[string]string {
	vars := d.f.Env()
	if d.o != nil {
		maps.Copy(vars, d.o.Env())
	}
	return vars
}

// run runs the project and says what came of it: the closing line, the
// target and the load state. It returns the one pipeline's result.
func (d *demo) run(fullRefresh ...bool) engine.PipelineResult {
	d.t.Helper()
	sink, req := &events{}, engine.RunRequest{ProjectDir: writeProject(d.t, d.files), FullRefresh: len(fullRefresh) > 0, RunKey: d.key, Sweep: d.sweep}
	d.sweep = false
	opts := engine.Options{LookupEnv: env(d.vars()), Sink: sink, MinLevel: engine.LevelInfo}
	if point := d.point; point != "" {
		d.point = ""
		opts.StagePoints = engine.StagePoints{Reached: func(_ context.Context, at engine.StagePointReached) error {
			if at.Point == point {
				return fmt.Errorf("the prototype broke the run at %s", point)
			}
			return nil
		}}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	result, err := local.New(opts).Run(ctx, req)
	if err != nil {
		d.t.Fatal(err)
	}
	flags := ""
	if req.FullRefresh {
		flags = " --full-refresh"
	}
	if req.Sweep {
		flags += " --sweep"
	}
	if d.key != "" {
		flags += " --run-key " + d.key
	}
	fmt.Fprintf(&d.out, "\n    $ scoot run%s\n", flags)
	for _, ev := range sink.list {
		if ev.Event == engine.EventLog && ev.Level == engine.LevelWarn {
			fmt.Fprintf(&d.out, "    warning: %s\n", ev.Message)
		}
		if ev.Event == engine.EventPipelineFinished {
			fmt.Fprintf(&d.out, "    %s\n", ev.Message)
		}
	}
	d.state()
	return result.Pipelines[0]
}

func (d *demo) plan(flags ...string) {
	var out, errs bytes.Buffer
	app := cli.App{Stdout: &out, Stderr: &errs, LookupEnv: env(d.vars()), Engine: func(o engine.Options) engine.Engine { return local.New(o) }}
	app.Run(context.Background(), append([]string{"plan", "--project-dir", writeProject(d.t, d.files)}, flags...))
	fmt.Fprintf(&d.out, "\n    $ scoot plan %s\n    %s\n", strings.Join(flags, " "), strings.ReplaceAll(strings.TrimSpace(out.String()+errs.String()), "\n", "\n    "))
}

func (d *demo) state() {
	for _, r := range d.f.Query("SELECT target, strategy, group_by FROM _scoot.targets WHERE strategy = N'merge' AND project = N'" + d.f.Project + "'") {
		fmt.Fprintf(&d.out, "    _scoot.targets: %s | %s | %s\n", mssql.String(r[0]), mssql.String(r[1]), mssql.String(r[2]))
	}
	for _, r := range d.f.Query("SELECT target, kind, format, document FROM _scoot.load_state WHERE project = N'" + d.f.Project + "'") {
		fmt.Fprintf(&d.out, "    _scoot.load_state: %s | %s | format %d | %s\n", mssql.String(r[0]), mssql.String(r[1]), mssql.Int(r[2]), mssql.String(r[3]))
	}
}

// holds shows the target's rows by an expression and checks them.
func (d *demo) holds(expr, want string) {
	d.t.Helper()
	var got []string
	for _, r := range d.f.Query("SELECT CAST(" + expr + " AS nvarchar(100)) AS v FROM " + d.f.Table("dst") + " ORDER BY 1") {
		got = append(got, mssql.String(r[0]))
	}
	fmt.Fprintf(&d.out, "    the target holds: %s\n", strings.Join(got, ", "))
	if strings.Join(got, " ") != want {
		d.t.Errorf("the target holds %q, want %q", strings.Join(got, " "), want)
	}
}

func (d *demo) want(p engine.PipelineResult, rows int64) {
	d.t.Helper()
	if p.Error != nil || p.RowsInserted == nil || *p.RowsInserted != rows {
		d.t.Errorf("the pipeline run: %s, %+v; want %d rows", summary(p), p.Error, rows)
	}
}

func (d *demo) fails(p engine.PipelineResult, code engine.PipelineErrorCode) {
	d.t.Helper()
	if p.Error == nil || p.Error.Code != code {
		d.t.Errorf("the pipeline run: %+v; want %s", p.Error, code)
	}
}

const marked = "source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: append\nwatermark: id\n"
const plain = "source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: append\n"

func TestPrototypeWatermark(t *testing.T) {
	t.Run("01-ordinary-life", func(t *testing.T) {
		d := newDemo(t, "First run, later runs, a failed run, a full refresh")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, name nvarchar(20) NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, N'one'), (2, N'two')")
		d.pipeline("orders", marked)
		d.plan()
		d.want(d.run(), 2)
		d.say("Nothing new at the source: a retry without a run key loads nothing.")
		d.want(d.run(), 0)
		d.holds("id", "1 2")
		d.exec("INSERT INTO {s}.src VALUES (3, N'three')")
		d.plan()
		d.say("The run fails inside the control transaction, after the rows and the watermark were written and before the commit.")
		d.point = engine.StagePointBeforeCommit
		d.fails(d.run(), engine.FailApplyFailed)
		d.holds("id", "1 2")
		d.want(d.run(), 1)
		d.holds("id", "1 2 3")
		d.exec("INSERT INTO {s}.src VALUES (4, N'four')")
		d.say("The commit lands and its answer is lost. The retry has no run key.")
		d.point = engine.StagePointAfterCommit
		d.want(d.run(), 1)
		d.want(d.run(), 0)
		d.holds("id", "1 2 3 4")
		d.exec("DELETE FROM {s}.src WHERE id = 1")
		d.plan("--full-refresh")
		d.want(d.run(true), 3)
		d.holds("id", "2 3 4")
	})
	t.Run("02-empty-first-run", func(t *testing.T) {
		d := newDemo(t, "A first run that extracts nothing")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL)")
		d.pipeline("orders", marked)
		d.want(d.run(), 0)
		d.say("The record is there with no value. Without it the next run would find a target with no watermark and stop.")
		d.exec("INSERT INTO {s}.src VALUES (1), (2)")
		d.want(d.run(), 2)
		d.holds("id", "1 2")
	})
	t.Run("03-added-and-dropped", func(t *testing.T) {
		d := newDemo(t, "A watermark added to a plain append, dropped, and declared again")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1), (2)")
		d.pipeline("orders", plain)
		d.want(d.run(), 2)
		d.say("Added: the target exists and has no watermark, so the run stops.")
		d.pipeline("orders", marked)
		d.plan()
		d.fails(d.run(), engine.BlockWatermarkMissing)
		d.want(d.run(true), 2)
		d.say("Dropped: #248's rules say nothing stops this. The run reads the whole table and loads every row again.")
		d.pipeline("orders", plain)
		d.plan()
		d.want(d.run(), 2)
		d.holds("id", "1 1 2 2")
		d.say("Declared again: the plain run removed the watermark, so this stops.")
		d.pipeline("orders", marked)
		d.fails(d.run(), engine.BlockWatermarkMissing)
	})
	t.Run("04-changed-column", func(t *testing.T) {
		d := newDemo(t, "The watermark moved to another column")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, changed_at datetime2(3) NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, '2026-01-01'), (2, '2026-01-02')")
		d.pipeline("orders", marked)
		d.want(d.run(), 2)
		d.pipeline("orders", strings.Replace(marked, "watermark: id", "watermark: changed_at", 1))
		d.fails(d.run(), engine.BlockWatermarkChanged)
	})
	t.Run("05-changed-source", func(t *testing.T) {
		d := newDemo(t, "The query is widened: the prototype warns and goes on")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, region nvarchar(10) NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, N'north'), (2, N'south'), (3, N'north')")
		d.pipeline("orders", "source: src\nquery: SELECT id, region FROM {s}.src WHERE region = N'north'\ntarget: {s}.dst\nstrategy: append\nwatermark: id\n")
		d.want(d.run(), 2)
		d.exec("INSERT INTO {s}.src VALUES (4, N'south')")
		d.pipeline("orders", "source: src\nquery: SELECT id, region FROM {s}.src\ntarget: {s}.dst\nstrategy: append\nwatermark: id\n")
		d.plan()
		d.want(d.run(), 1)
		d.say("Row 2 (south) is below the watermark. It is not loaded now or later.")
		d.holds("id", "1 3 4")
	})
	t.Run("06-renamed-pipeline-and-dropped-table", func(t *testing.T) {
		d := newDemo(t, "A renamed pipeline; a target dropped by hand")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1), (2)")
		d.pipeline("orders", marked)
		d.want(d.run(), 2)
		delete(d.files, "pipelines/orders.yaml")
		d.say("orders.yaml is renamed to sales_orders.yaml.")
		d.pipeline("sales_orders", marked)
		d.exec("INSERT INTO {s}.src VALUES (3)")
		d.want(d.run(), 1)
		d.exec("DROP TABLE {s}.dst")
		d.want(d.run(), 3)
		d.holds("id", "1 2 3")
	})
	t.Run("07-loss-ties", func(t *testing.T) {
		d := newDemo(t, "LOSS: a row that arrives with the watermark's own value")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, day date NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, '2026-12-22'), (2, '2026-12-23')")
		d.pipeline("orders", strings.Replace(marked, "watermark: id", "watermark: day", 1))
		d.want(d.run(), 2)
		d.say("Later on the 23rd another row of the 23rd arrives.")
		d.exec("INSERT INTO {s}.src VALUES (3, '2026-12-23'), (4, '2026-12-24')")
		d.want(d.run(), 1)
		d.holds("id", "1 2 4")
	})
	t.Run("08-loss-late-commit-oracle", func(t *testing.T) {
		d := newDemo(t, "LOSS: a transaction that was open while the extract ran (Oracle)")
		d.o = testdb.NewOracle(t)
		d.files["sources/ora.yaml"] = d.o.SourceFile()
		table := d.o.CreateTable("ORDERS", "ID NUMBER(10) NOT NULL")
		d.o.Exec("INSERT INTO " + table + " VALUES (1)")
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
		if _, err := tx.Exec("INSERT INTO " + table + " VALUES (2)"); err != nil {
			t.Fatal(err)
		}
		d.say("Session A inserts row 2 and does not commit. Session B inserts row 3 and commits.")
		d.o.Exec("INSERT INTO " + table + " VALUES (3)")
		d.pipeline("orders", "source: ora\ntable: "+table+"\ntarget: {s}.dst\nstrategy: append\nwatermark: ID\n")
		d.want(d.run(), 2)
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		d.say("Session A commits. Row 2 is below the watermark and is never loaded.")
		d.want(d.run(), 0)
		d.holds("ID", "1 3")
	})
	t.Run("09-loss-a-date-in-the-future", func(t *testing.T) {
		d := newDemo(t, "LOSS: one mistyped date in the future")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, changed_at datetime2(0) NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, '2026-12-22'), (2, '2062-12-22')")
		d.pipeline("orders", strings.Replace(marked, "watermark: id", "watermark: changed_at", 1))
		d.want(d.run(), 2)
		d.exec("INSERT INTO {s}.src VALUES (3, '2026-12-23')")
		d.want(d.run(), 0)
		d.say("Every run now succeeds and loads nothing, until 2062. Correcting row 2 at the source changes nothing.")
		d.holds("id", "1 2")
	})
	t.Run("10-updates-are-versions", func(t *testing.T) {
		d := newDemo(t, "An updated row, with a watermark on its change time")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, N'open', '2026-12-22 09:00'), (2, N'open', '2026-12-22 10:00')")
		d.pipeline("orders", strings.Replace(marked, "watermark: id", "watermark: changed_at", 1))
		d.want(d.run(), 2)
		d.exec("UPDATE {s}.src SET status = N'paid', changed_at = '2026-12-23 09:00' WHERE id = 1")
		d.want(d.run(), 1)
		d.say("Append adds the new version beside the old one.")
		d.holds("CAST(id AS nvarchar(5)) + N'-' + status", "1-open 1-paid 2-open")
	})
	t.Run("11-nulls", func(t *testing.T) {
		d := newDemo(t, "A NULL in the watermark column")
		d.exec("CREATE TABLE {s}.src (id int NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1), (2)")
		d.pipeline("orders", marked)
		d.want(d.run(), 2)
		d.exec("INSERT INTO {s}.src VALUES (NULL), (3)")
		d.fails(d.run(), engine.FailCheckFailed)
		d.holds("id", "1 2")
	})
	t.Run("12-queries-sql-server", func(t *testing.T) {
		d := newDemo(t, "SQL Server queries: read past a watermark as a derived table")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1), (2)")
		tail := "\ntarget: {s}.dst\nstrategy: append\nwatermark: id\n"
		d.pipeline("orders", "source: src\nquery: WITH q AS (SELECT id FROM {s}.src) SELECT id FROM q"+tail)
		d.fails(d.run(), engine.BlockSourceMetadataFailed)
		d.pipeline("orders", "source: src\nquery: SELECT id FROM {s}.src ORDER BY id"+tail)
		d.fails(d.run(), engine.BlockSourceMetadataFailed)
		d.pipeline("orders", "source: src\nquery: SELECT id FROM {s}.src -- a comment"+tail)
		d.want(d.run(), 2)
		d.want(d.run(), 0)
	})
	t.Run("13-queries-oracle", func(t *testing.T) {
		d := newDemo(t, "Oracle queries: a WITH and an ORDER BY both work")
		d.o = testdb.NewOracle(t)
		d.files["sources/ora.yaml"] = d.o.SourceFile()
		table := d.o.CreateTable("ORDERS", "ID NUMBER(10) NOT NULL, AT TIMESTAMP(9) NOT NULL, NOTE CLOB")
		d.o.Exec("INSERT INTO " + table + " VALUES (1, TIMESTAMP '2026-12-22 10:00:00.123456789', 'x')")
		d.pipeline("orders", "source: ora\nquery: WITH q AS (SELECT ID, AT, NOTE FROM "+table+") SELECT * FROM q ORDER BY ID\ntarget: {s}.dst\nstrategy: append\nwatermark: AT\n")
		d.want(d.run(), 1)
		d.want(d.run(), 0)
		d.o.Exec("INSERT INTO " + table + " VALUES (2, TIMESTAMP '2026-12-22 10:00:00.123458', 'y')")
		d.want(d.run(), 1)
		d.holds("ID", "1 2")
	})
	t.Run("14-an-override-that-rounds", func(t *testing.T) {
		d := newDemo(t, "A column override that rounds the watermark column")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, at datetime2(3) NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, '2026-12-22 10:00:00.700')")
		d.pipeline("orders", strings.Replace(marked, "watermark: id", "watermark: at", 1)+"columns:\n  at: {type: datetime2(0)}\n")
		d.want(d.run(), 1)
		d.holds("at", "2026-12-22 10:00:01")
		d.say("The target says 10:00:01 and the watermark 10:00:00.700. A watermark read back from the target would lose the next row.")
		d.exec("INSERT INTO {s}.src VALUES (2, '2026-12-22 10:00:00.900')")
		d.want(d.run(), 1)
		d.holds("id", "1 2")
	})
	t.Run("15-run-key", func(t *testing.T) {
		d := newDemo(t, "A run key beside a watermark")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1)")
		d.pipeline("orders", marked)
		d.key = "2026-12-23"
		d.want(d.run(), 1)
		d.exec("INSERT INTO {s}.src VALUES (2)")
		if p := d.run(); p.Skip == nil {
			t.Error("not skipped")
		}
		d.say("Skipped, although row 2 is waiting. Without the key the same retry loads it, once.")
		d.key = ""
		d.want(d.run(), 1)
		d.holds("id", "1 2")
	})

	// Every type: two rows, a run, a second run that must read nothing, the
	// smallest later value, a third run that must read exactly it.
	for _, c := range []struct{ name, typ, first, next string }{
		{"int", "int", "-5", "-4"}, {"bigint", "bigint", "9223372036854775806", "9223372036854775807"},
		{"decimal", "decimal(38,10)", "1234567890123456789012345678.0000000001", "1234567890123456789012345678.0000000002"},
		{"money", "money", "12.3456", "12.3457"},
		{"date", "date", "'2026-12-22'", "'2026-12-23'"},
		{"smalldatetime", "smalldatetime", "'2026-12-22T10:00:00'", "'2026-12-22T10:01:00'"},
		{"datetime", "datetime", "'2026-12-22T10:00:00.003'", "'2026-12-22T10:00:00.007'"},
		{"datetime2(3)", "datetime2(3)", "'2026-12-22T10:00:00.003'", "'2026-12-22T10:00:00.004'"},
		{"datetime2(7)", "datetime2(7)", "'2026-12-22T10:00:00.1234567'", "'2026-12-22T10:00:00.1234570'"},
	} {
		t.Run("20-sql-server-"+strings.Trim(strings.ReplaceAll(c.name, "(", "-"), ")"), func(t *testing.T) {
			d := newDemo(t, "SQL Server "+c.typ)
			d.exec("CREATE TABLE {s}.src (id int NOT NULL, w " + c.typ + " NOT NULL)")
			d.exec("INSERT INTO {s}.src VALUES (1, " + c.first + ")")
			d.pipeline("orders", strings.Replace(marked, "watermark: id", "watermark: w", 1))
			d.want(d.run(), 1)
			d.want(d.run(), 0)
			d.exec("INSERT INTO {s}.src VALUES (2, " + c.next + ")")
			d.want(d.run(), 1)
			d.want(d.run(), 0)
			d.holds("id", "1 2")
		})
	}
	t.Run("20-sql-server-rowversion", func(t *testing.T) {
		d := newDemo(t, "SQL Server rowversion")
		d.exec("CREATE TABLE {s}.src (id int NOT NULL, w rowversion NOT NULL)")
		d.exec("INSERT INTO {s}.src (id) VALUES (1)")
		d.pipeline("orders", strings.Replace(marked, "watermark: id", "watermark: w", 1))
		d.want(d.run(), 1)
		d.want(d.run(), 0)
		d.exec("INSERT INTO {s}.src (id) VALUES (2)")
		d.want(d.run(), 1)
		d.holds("id", "1 2")
	})
	for _, c := range []struct{ name, typ, first, next string }{
		{"number", "NUMBER(10)", "-5", "-4"}, {"number-no-precision", "NUMBER", "12.5", "12.6"},
		{"date", "DATE", "TO_DATE('2026-12-22 10:00:00','YYYY-MM-DD HH24:MI:SS')", "TO_DATE('2026-12-22 10:00:01','YYYY-MM-DD HH24:MI:SS')"},
		{"timestamp-6", "TIMESTAMP(6)", "TIMESTAMP '2026-12-22 10:00:00.123456'", "TIMESTAMP '2026-12-22 10:00:00.123457'"},
		{"timestamp-9", "TIMESTAMP(9)", "TIMESTAMP '2026-12-22 10:00:00.123456789'", "TIMESTAMP '2026-12-22 10:00:00.123456790'"},
	} {
		t.Run("21-oracle-"+c.name, func(t *testing.T) {
			d := newDemo(t, "Oracle "+c.typ)
			d.o = testdb.NewOracle(t)
			d.files["sources/ora.yaml"] = d.o.SourceFile()
			table := d.o.CreateTable("SRC", "ID NUMBER(5) NOT NULL, W "+c.typ+" NOT NULL")
			d.o.Exec("INSERT INTO " + table + " VALUES (1, " + c.first + ")")
			d.pipeline("orders", "source: ora\ntable: "+table+"\ntarget: {s}.dst\nstrategy: append\nwatermark: W\n")
			d.want(d.run(), 1)
			d.want(d.run(), 0)
			d.o.Exec("INSERT INTO " + table + " VALUES (2, " + c.next + ")")
			d.want(d.run(), 1)
			d.want(d.run(), 0)
			d.holds("ID", "1 2")
		})
	}
	t.Run("22-refused-types", func(t *testing.T) {
		d := newDemo(t, "A string cannot carry a watermark")
		d.exec("CREATE TABLE {s}.src (id nvarchar(10) NOT NULL)")
		d.pipeline("orders", marked)
		d.fails(d.run(), engine.BlockInvalidWatermark)
	})
}
