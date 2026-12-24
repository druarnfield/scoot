package local_test

// PROTOTYPE (#262): throwaway. `make prototype-checks` runs every scenario
// against the compose databases and writes what was printed to
// prototypes/declared-checks/transcript/. The tests hold what the README
// claims, gaps included.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

type checksDemo struct {
	t     *testing.T
	f     *testdb.Fixture
	files map[string]string
	out   strings.Builder
}

var (
	anID    = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[0-9a-f]{4}-[0-9a-f]{12}`)
	aTime   = regexp.MustCompile(`(?m)^(    )?\d{4}-\d\d-\d\dT[\d:]+Z `)
	aSecond = regexp.MustCompile(`\b\d+(\.\d)? m?s\b`)
	aClock  = regexp.MustCompile(`20\d\d-\d\d-\d\d \d\d:\d\d:\d\d|20\d\d-\d\d-\d\dT[\d:.]+Z`)
	aMilli  = regexp.MustCompile(`_ms":\d+`)
)

func newChecksDemo(t *testing.T, title string) *checksDemo {
	t.Parallel()
	d := &checksDemo{t: t, f: testdb.New(t)}
	d.files = map[string]string{"scoot_project.yaml": d.f.ProjectFile(), "sources/src.yaml": d.f.SourceFile()}
	fmt.Fprintf(&d.out, "# %s\n", title)
	t.Cleanup(func() {
		text := strings.NewReplacer(d.f.Schema, "demo", testdb.Database(), "dw", d.f.Project, "demo").Replace(d.out.String())
		text = aTime.ReplaceAllString(text, "$1")
		text = anID.ReplaceAllString(text, "<run id>")
		text = aClock.ReplaceAllString(text, "<time>")
		text = aSecond.ReplaceAllString(text, "<duration>")
		text = aMilli.ReplaceAllString(text, `_ms":0`)
		if dir := os.Getenv("SCOOT_PROTOTYPE_OUT"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, t.Name()[strings.LastIndex(t.Name(), "/")+1:]+".md"), []byte(text), 0o644); err != nil {
				t.Error(err)
			}
		}
		t.Log("\n" + text)
	})
	return d
}

func (d *checksDemo) say(format string, args ...any) {
	fmt.Fprintf(&d.out, "\n"+format+"\n", args...)
}

func (d *checksDemo) exec(tsql string) {
	d.f.Exec(strings.ReplaceAll(tsql, "{s}", d.f.Schema))
	fmt.Fprintf(&d.out, "\n    sql> %s\n", strings.ReplaceAll(tsql, "{s}", "demo"))
}

// source replaces the source's rows with n rows, ids from 1.
func (d *checksDemo) source(n int) {
	d.exec(fmt.Sprintf("TRUNCATE TABLE {s}.src; INSERT INTO {s}.src (id, customer) SELECT TOP (%d) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b", n))
}

func (d *checksDemo) table() { d.exec("CREATE TABLE {s}.src (id int NULL, customer int NULL)") }

func (d *checksDemo) pipeline(text string) {
	d.files["pipelines/orders.yaml"] = strings.ReplaceAll(text, "{s}", d.f.Schema)
	fmt.Fprintf(&d.out, "\npipelines/orders.yaml\n\n    %s\n", strings.ReplaceAll(strings.TrimSpace(d.files["pipelines/orders.yaml"]), "\n", "\n    "))
}

// scoot runs a command and returns what it printed. want is its exit code.
func (d *checksDemo) scoot(want int, args ...string) string {
	d.t.Helper()
	var out, errs bytes.Buffer
	app := cli.App{Stdout: &out, Stderr: &errs, LookupEnv: env(d.f.Env()), Engine: func(o engine.Options) engine.Engine { return local.New(o) }}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	full := append([]string{args[0], "--project-dir", writeProject(d.t, d.files)}, args[1:]...)
	code := app.Run(ctx, full)
	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(out.String()+errs.String()), "\n") {
		// The start, the stages and the closing lines say nothing here.
		if args[0] == "run" && !strings.Contains(line, "declared check") && !strings.Contains(line, "succeeded:") && !strings.Contains(line, "failed:") && !strings.Contains(line, "skipped:") {
			continue
		}
		if strings.Contains(line, `"event":"log"`) && strings.Contains(line, `"msg":"failed:`) {
			continue
		}
		line = aTime.ReplaceAllString(line, "")
		if len(lines) > 0 && lines[len(lines)-1] == line {
			continue // the recap
		}
		lines = append(lines, line)
	}
	fmt.Fprintf(&d.out, "\n    $ scoot %s\n    %s\n    exit %d\n", strings.Join(args, " "), strings.Join(lines, "\n    "), code)
	if code != want {
		d.t.Errorf("scoot %s: exit %d, want %d\n%s", strings.Join(args, " "), code, want, errs.String())
	}
	return out.String() + errs.String()
}

func (d *checksDemo) has(text string, want ...string) {
	d.t.Helper()
	for _, w := range want {
		if !strings.Contains(text, w) {
			d.t.Errorf("no %q in:\n%s", w, text)
		}
	}
}

func (d *checksDemo) lacks(text, not string) {
	d.t.Helper()
	if strings.Contains(text, not) {
		d.t.Errorf("%q in:\n%s", not, text)
	}
}

func (d *checksDemo) holds(want int64) {
	d.t.Helper()
	n := int64(-1)
	if rows := d.f.Query("SELECT OBJECT_ID(N'" + d.f.Schema + ".dst')"); !mssql.Null(rows[0][0]) {
		n = mssql.Int(d.f.Query("SELECT COUNT_BIG(*) FROM " + d.f.Table("dst"))[0][0])
	}
	if n < 0 {
		fmt.Fprint(&d.out, "    the target does not exist\n")
	} else {
		fmt.Fprintf(&d.out, "    the target holds %d rows\n", n)
	}
	if n != want {
		d.t.Errorf("the target holds %d rows, want %d", n, want)
	}
}

func (d *checksDemo) results() {
	for _, r := range d.f.Query("SELECT c.check_kind, c.columns, c.on_failure, c.outcome, c.measured, c.bound_low, c.bound_high FROM _scoot.check_results AS c JOIN _scoot.runs AS r ON r.run_id = c.run_id WHERE r.project = N'" + d.f.Project + "' ORDER BY c.run_id, c.ordinal") {
		var cells []string
		for i, v := range r {
			switch {
			case mssql.Null(v):
				cells = append(cells, "NULL")
			case i < 4:
				cells = append(cells, mssql.String(v))
			default:
				cells = append(cells, fmt.Sprint(mssql.Int(v)))
			}
		}
		fmt.Fprintf(&d.out, "    _scoot.check_results: %s\n", strings.Join(cells, " | "))
	}
}

const (
	plainFull   = "source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: full\n"
	plainAppend = "source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: append\n"
)

func TestPrototypeChecks(t *testing.T) {
	t.Run("01-today", func(t *testing.T) {
		d := newChecksDemo(t, "Today, with no checks declared: a full pipeline whose source answers wrongly")
		d.table()
		d.source(1000)
		d.pipeline(plainFull)
		d.scoot(0, "run")
		d.say("The source answers with nothing. Scoot already stops this (`allow_empty` is false unless declared).")
		d.source(0)
		d.has(d.scoot(1, "run"), "empty_extract")
		d.holds(1000)
		d.say("The source answers with 3 rows of 1,000. Nothing stops this.")
		d.source(3)
		d.scoot(0, "run")
		d.holds(3)
	})
	t.Run("02-a-check-stops-a-run", func(t *testing.T) {
		d := newChecksDemo(t, "Checks that pass, then one that stops the run and one that warns")
		d.table()
		d.source(1000)
		d.pipeline(plainFull + "checks:\n  - min_rows: 500\n  - unique: [id]\n  - not_null: [id, customer]\n    on_failure: warn\n")
		d.scoot(0, "run")
		d.holds(1000)
		d.say("The source answers with 3 rows, one without a customer.")
		d.source(3)
		d.exec("UPDATE {s}.src SET customer = NULL WHERE id = 2")
		d.has(d.scoot(1, "run"), "declared_check_failed")
		d.holds(1000)
		text := d.scoot(0, "status")
		d.has(text, "min_rows", "warned")
		var latest struct {
			Pipelines []struct {
				RunID string `json:"run_id"`
			} `json:"pipelines"`
		}
		doc := d.scoot(0, "status", "--format", "json")
		if err := json.Unmarshal([]byte(doc), &latest); err != nil {
			t.Fatal(err)
		}
		d.scoot(0, "status", "--run", latest.Pipelines[0].RunID)
		d.say("The same failure as a JSON log, and what is recorded for the two runs so far.")
		d.scoot(1, "run", "--log-format", "json")
		d.results()
	})
	t.Run("03-every-check-is-made", func(t *testing.T) {
		d := newChecksDemo(t, "Several checks fail at once, scoot's own among them")
		d.exec("CREATE TABLE {s}.src (id int NULL, customer int NULL, name nvarchar(20) NULL)")
		d.exec("INSERT INTO {s}.src VALUES (1, 7, N'short'), (1, NULL, N'longer than ten'), (2, 7, N'short')")
		d.pipeline(plainFull + "columns:\n  name: {type: nvarchar(10)}\nchecks:\n  - min_rows: 100\n  - unique: [id]\n  - not_null: [customer]\n")
		text := d.scoot(1, "run")
		d.has(text, "failed: check_failed", "min_rows", "unique (id)", "not_null (customer)")
		d.holds(-1)
		d.say("The query mends the name. Now only the declared checks fail, and the code is theirs.")
		d.pipeline("source: src\nquery: SELECT id, customer, LEFT(name, 10) AS name FROM {s}.src\ntarget: {s}.dst\nstrategy: full\ncolumns:\n  name: {type: nvarchar(10)}\nchecks:\n  - min_rows: 100\n  - unique: [id]\n  - not_null: [customer]\n")
		d.has(d.scoot(1, "run"), "failed: declared_check_failed: the extract failed 3 checks")
	})
	t.Run("04-what-unique-means", func(t *testing.T) {
		d := newChecksDemo(t, "What counts as the same key")
		d.exec("CREATE TABLE {s}.src (code nvarchar(10) NULL, at datetime2(3) NOT NULL)")
		d.pipeline(plainFull + "checks:\n  - unique: [code]\n    on_failure: warn\n")
		d.say("Two NULLs are the same key, as in a unique index of SQL Server.")
		d.exec("INSERT INTO {s}.src VALUES (NULL, '2026-12-24'), (NULL, '2026-12-24')")
		d.has(d.scoot(0, "run"), "NULL (2 rows)")
		d.say("GAP: keys that differ only by case, or by a trailing space, pass. The target's collation says they are equal.")
		d.exec("TRUNCATE TABLE {s}.src; INSERT INTO {s}.src VALUES (N'ab', '2026-12-24'), (N'AB', '2026-12-24'), (N'ab ', '2026-12-24')")
		d.lacks(d.scoot(0, "run"), "warned by")
		got := mssql.Int(d.f.Query("SELECT COUNT_BIG(DISTINCT code) FROM " + d.f.Table("dst"))[0][0])
		fmt.Fprintf(&d.out, "    SELECT COUNT(DISTINCT code) on the target says %d\n", got)
		if got != 1 {
			t.Errorf("%d distinct codes", got)
		}
		d.say("An override that makes two decimals one is caught: scoot converts them before the checks.")
		d.pipeline("source: src\nquery: SELECT CAST(v AS decimal(9,3)) AS v FROM (VALUES (1.001), (1.002)) AS a(v)\ntarget: {s}.dst\nstrategy: full\ncolumns:\n  v: {type: 'decimal(9,2)'}\nchecks:\n  - unique: [v]\n")
		d.has(d.scoot(1, "run"), "1 key is on more than one row")
		d.say("GAP: an override that makes two times one is not. They are rounded later, as the load is written.")
		d.exec("TRUNCATE TABLE {s}.src; INSERT INTO {s}.src VALUES (N'a', '2026-12-24T10:00:00.100'), (N'a', '2026-12-24T10:00:00.200')")
		d.pipeline(plainFull + "columns:\n  at: {type: datetime2(0)}\nchecks:\n  - unique: [at]\n")
		d.scoot(0, "run")
		got = mssql.Int(d.f.Query("SELECT COUNT_BIG(DISTINCT at) FROM " + d.f.Table("dst"))[0][0])
		fmt.Fprintf(&d.out, "    SELECT COUNT(DISTINCT at) on the target says %d\n", got)
		if got != 1 {
			t.Errorf("%d distinct times", got)
		}
	})
	t.Run("05-first-run-and-full-refresh", func(t *testing.T) {
		d := newChecksDemo(t, "A first run and a full refresh are held to the same checks")
		d.table()
		d.source(3)
		d.pipeline(plainAppend + "checks:\n  - min_rows: 500\n")
		d.say("A first run that is stopped creates no table.")
		d.scoot(1, "run")
		d.holds(-1)
		d.source(1000)
		d.scoot(0, "run")
		d.say("A full refresh while the source is short: the rows it would have discarded are still there.")
		d.source(3)
		d.scoot(1, "run", "--full-refresh")
		d.holds(1000)
		d.say("A run that a check stopped did not succeed, so its run key does not skip the retry.")
		d.scoot(1, "run", "--run-key", "2026-12-24")
		d.source(600)
		d.scoot(0, "run", "--run-key", "2026-12-24")
		d.holds(1600)
		d.scoot(0, "run", "--run-key", "2026-12-24")
	})
	t.Run("06-a-quiet-day", func(t *testing.T) {
		d := newChecksDemo(t, "An append pipeline on a day with no new rows")
		d.table()
		d.source(5)
		d.pipeline(plainAppend + "checks:\n  - min_rows: 1\n")
		d.scoot(0, "run")
		d.source(0)
		d.say("The author has to know whether an empty extract is ordinary. Here it is, and the check stops the run.")
		d.scoot(1, "run")
		d.pipeline(plainAppend + "checks:\n  - min_rows: 1\n    on_failure: warn\n")
		d.scoot(0, "run")
		d.holds(5)
	})
	t.Run("07-usual-rows", func(t *testing.T) {
		d := newChecksDemo(t, "The row count beside past runs")
		d.table()
		d.pipeline(plainFull + "checks:\n  - usual_rows: 50\n")
		d.say("Three past runs are needed before there is anything to compare with.")
		for _, n := range []int{1000, 1010, 990} {
			d.source(n)
			d.lacks(d.scoot(0, "run"), "warned by")
		}
		d.has(d.scoot(0, "status", "--run", d.latestRun()), "not made")
		d.say("GAP, by decision: 3 rows of 1,000 only warns. The target is all but emptied, and the run succeeds.")
		d.source(3)
		d.has(d.scoot(0, "run"), "warned by 1 declared check")
		d.holds(3)
		d.scoot(0, "status")
	})
	t.Run("11-a-source-that-shrank", func(t *testing.T) {
		d := newChecksDemo(t, "A source that is for good less than half the size it was")
		d.table()
		d.pipeline(plainFull + "checks:\n  - usual_rows: 50\n")
		quiet := func(n int) bool {
			d.f.Exec(fmt.Sprintf("TRUNCATE TABLE %[1]s.src; INSERT INTO %[1]s.src (id, customer) SELECT TOP (%[2]d) 1, 1 FROM sys.all_columns", d.f.Schema, n))
			kept := d.out.String()
			text := d.scoot(0, "run")
			d.out.Reset()
			d.out.WriteString(kept)
			return !strings.Contains(text, "warned by")
		}
		for range 10 {
			if !quiet(1000) {
				t.Error("an ordinary run warned")
			}
		}
		warned := 0
		for warned < 12 && !quiet(400) {
			warned++
		}
		d.say("10 runs of 1,000 rows, then runs of 400. It warned on %d runs in a row, and then 400 was the usual.", warned)
		if warned != 6 {
			t.Errorf("%d runs warned", warned)
		}
	})
	t.Run("08-not-null-beside-nullable-false", func(t *testing.T) {
		d := newChecksDemo(t, "`not_null` beside the column override `nullable: false`, which is there today")
		d.table()
		d.source(5)
		d.pipeline(plainAppend)
		d.scoot(0, "run")
		d.say("On a target that exists, the override changes the target's definition, and an append pipeline needs a full refresh for that.")
		d.pipeline(plainAppend + "columns:\n  customer: {nullable: false}\n")
		d.has(d.scoot(1, "run"), "definition_change_needs_full_refresh")
		d.say("The declared check changes nothing in the target.")
		d.pipeline(plainAppend + "checks:\n  - not_null: [customer]\n")
		d.scoot(0, "run")
		d.exec("INSERT INTO {s}.src VALUES (6, NULL)")
		d.scoot(1, "run")
		d.holds(10)
	})
	t.Run("09-refused-declarations", func(t *testing.T) {
		d := newChecksDemo(t, "What validate and plan refuse")
		d.table()
		d.pipeline(plainFull + "allow_empty: true\nchecks:\n  - min_rows: 1\n  - usual_rows: 50\n    on_failure: stop\n  - unique: []\n  - min_rows: 5\n    unique: [id]\n  - not_null: [id]\n    on_failure: ignore\n")
		d.scoot(1, "validate")
		d.say("A column the extract lacks is found by plan, before anything is read.")
		d.pipeline(plainFull + "checks:\n  - unique: [id, line_no]\n")
		d.has(d.scoot(1, "plan"), "invalid_check")
	})
	t.Run("10-one-short-group", func(t *testing.T) {
		d := newChecksDemo(t, "GAP: one short group under group replace")
		d.exec("CREATE TABLE {s}.src (month int NOT NULL, id int NOT NULL)")
		d.exec("INSERT INTO {s}.src SELECT m, n FROM (VALUES (1), (2)) AS a(m) CROSS JOIN (SELECT TOP (500) ROW_NUMBER() OVER (ORDER BY (SELECT 1)) AS n FROM sys.all_columns) AS b")
		d.pipeline("source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: group_replace\ngroup_by: [month]\nchecks:\n  - min_rows: 500\n")
		d.scoot(0, "run")
		d.exec("DELETE FROM {s}.src WHERE month = 2 AND id > 1")
		d.say("Month 2 has 1 row of 500. The extract as a whole still has 501, and passes.")
		d.scoot(0, "run")
		d.holds(501)
	})
}

func (d *checksDemo) latestRun() string {
	return strings.TrimSpace(mssql.String(d.f.Query("SELECT TOP (1) run_id FROM _scoot.runs WHERE project = N'" + d.f.Project + "' ORDER BY started_at DESC")[0][0]))
}
