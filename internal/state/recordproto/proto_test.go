package recordproto

// PROTOTYPE (#250): throwaway. Each scenario writes its transcript to
// prototypes/one-record-model/transcript. A check holds what happens, right
// or wrong: the README says which.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

type paper struct {
	t   *testing.T
	db  *testdb.OwnDatabase
	srv *mssql.Server
	ctx context.Context
	out strings.Builder
}

func begin(t *testing.T, title string, version int) *paper {
	t.Parallel()
	p := &paper{t: t, ctx: context.Background()}
	fmt.Fprintf(&p.out, "# %s\n", title)
	t.Cleanup(func() {
		text := p.out.String()
		if p.db != nil {
			text = strings.ReplaceAll(text, p.db.Database(), "dw")
		}
		if dir := os.Getenv("SCOOT_PROTOTYPE_OUT"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, t.Name()[strings.LastIndex(t.Name(), "/")+1:]+".md"), []byte(text), 0o644); err != nil {
				t.Error(err)
			}
		}
		t.Log("\n" + text)
	})
	if version > 0 {
		p.db = testdb.NewDatabase(t)
		p.srv = p.db.Server()
		p.migrate(version)
	}
	return p
}

func (p *paper) say(format string, args ...any) { fmt.Fprintf(&p.out, "\n"+format+"\n", args...) }

func (p *paper) ok(err error) {
	p.t.Helper()
	if err != nil {
		p.t.Fatal(err)
	}
}

func (p *paper) expect(what string, got, want any) {
	p.t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		p.t.Errorf("%s: %v, want %v", what, got, want)
	}
}

func (p *paper) tx(do func(ctx context.Context, tx *mssql.Tx) error) error {
	tx, err := p.srv.Begin(p.ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := do(p.ctx, tx); err != nil {
		return err
	}
	return tx.Commit(p.ctx)
}

func (p *paper) migrate(to int) {
	p.t.Helper()
	p.ok(p.tx(func(ctx context.Context, tx *mssql.Tx) error { return MigrateTo(ctx, tx, to) }))
}

func (p *paper) exec(tsql string) {
	p.t.Helper()
	_, err := p.db.Exec(p.ctx, tsql)
	p.ok(err)
}

func (p *paper) one(tsql string) string {
	p.t.Helper()
	rows, err := p.db.Query(p.ctx, tsql)
	p.ok(err)
	if len(rows) == 0 {
		return "(no row)"
	}
	return cell(rows[0][0])
}

func cell(v any) string {
	if mssql.Null(v) {
		return "NULL"
	}
	if at, ok := v.(time.Time); ok {
		return at.Format("2006-01-02 15:04:05.999")
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func (p *paper) table(heads, tsql string) {
	p.t.Helper()
	rows, err := p.db.Query(p.ctx, tsql)
	p.ok(err)
	names := strings.Split(heads, ",")
	fmt.Fprintf(&p.out, "\n| %s |\n|%s\n", strings.Join(names, " | "), strings.Repeat("---|", len(names)))
	for _, row := range rows {
		var cells []string
		for _, v := range row {
			cells = append(cells, strings.ReplaceAll(cell(v), "|", "\\|"))
		}
		fmt.Fprintf(&p.out, "| %s |\n", strings.Join(cells, " | "))
	}
}

const (
	run1 = "00000000-0000-7000-8000-000000000001"
	run2 = "00000000-0000-7000-8000-000000000002"
	run3 = "00000000-0000-7000-8000-000000000003"
	tgt  = "dw.finance.fact_sales"
)

// started makes the rows an ordinary run has made before its control
// transaction writes: outside it, one statement each.
func (p *paper) started(id string) {
	p.exec(fmt.Sprintf(`IF NOT EXISTS (SELECT 1 FROM _scoot.runs WHERE run_id = N'%[1]s') INSERT INTO _scoot.runs (run_id, project, environment, engine_version, selectors, excludes, full_refresh, invoked_by, started_at, outcome) VALUES (N'%[1]s', N'demo', N'prod', N'0.2.0', N'[]', N'[]', 0, N'svc@host', SYSUTCDATETIME(), N'running')`, id))
	p.exec(fmt.Sprintf(`INSERT INTO _scoot.pipeline_runs (run_id, pipeline, target, strategy, started_at, outcome) VALUES (N'%s', N'fact_sales', N'%s', N'group_replace', SYSUTCDATETIME(), N'running')`, id, tgt))
}

func ptr(s string) *string { return &s }

func sample(id string) Success {
	return Success{
		Project: "demo", Target: tgt, Pipeline: "fact_sales", RunID: id, Strategy: "group_replace", GroupBy: `["month"]`,
		Rows: 3000, TargetRows: 36000, Declaration: strings.Repeat("ab", 32),
		Source: "erp", SourceKind: "oracle", SourceObject: "a query", FreshAt: "2026-12-23 23:59:58",
		Checks: []CheckResult{{"min_rows", "", "stop", "passed", "3000", "1"}, {"no_nulls", `["month"]`, "warn", "passed", "0", "0"}},
		LoadState: map[string]any{
			NewestPeriod: NewestPeriodV1{Column: "month", Period: "month", Written: "yyyymm", Newest: ptr("202612"), Source: "erp", Reads: "query:9f2c"},
			Fingerprints: FingerprintsV1{Grouping: []string{"month"}, Columns: []string{"month", "amount"}},
		},
		Definition: `{"columns":[{"name":"month","type":"int","nullable":true,"from":"NUMBER(6)"},{"name":"amount","type":"decimal(18,2)","nullable":true,"from":"NUMBER(18,2)"}]}`, DefinitionFormat: 1,
	}
}

func TestPrototypeRecordModel(t *testing.T) {
	t.Run("01-one-pipeline-run", oneRun)
	t.Run("02-from-v0.1.0", fromV1)
	t.Run("03-an-upgrade-of-each-kind", upgradeEach)
	t.Run("04-fingerprints-of-two-methods", twoMethods)
	t.Run("06-the-version-gate", gate)
	t.Run("07-definition-history", history)
	t.Run("08-a-dropped-column", droppedColumn)
	t.Run("09-what-identifies-a-file", files)
	t.Run("10-size", size)
	t.Run("12-reading-on-through-the-recorded-type", throughType)
	t.Run("11-when-a-record-cannot-be-used", unfit)
}

func oneRun(t *testing.T) {
	p := begin(t, "What one pipeline run reads and writes, of every kind at once", 2)
	p.say("A group replace with a window, fingerprints and two declared checks, on schema version 2. These are the statements of its control transaction as sent. Changing the target itself is left out.")
	p.started(run1)
	n := 0
	list := duck.WithTrace(p.ctx, func(s string) {
		if s == "SET XACT_ABORT ON" {
			return
		}
		n++
		fmt.Fprintf(&p.out, "%d. `%s`\n", n, strings.Join(strings.Fields(s), " "))
	})
	tx, err := p.srv.Begin(p.ctx)
	p.ok(err)
	defer tx.Rollback()
	p.say("**After taking the target's lock** (extract, check and load follow):\n")
	_, err = tx.Lock(list, state.TargetLock(tgt), 0)
	p.ok(err)
	p.ok(Gate(p.ctx, p.srv, Engine2)) // not in the transaction: no lock is kept through the extract
	n++
	fmt.Fprintf(&p.out, "%d. `SELECT version FROM _scoot.schema_version`, on another connection, so that it holds no lock through the extract\n", n)
	_, err = ReadLoadState(list, tx, Engine2, "demo", tgt)
	p.ok(err)
	p.say("**At the start of apply, before the target is touched:**\n")
	p.ok(Gate(list, tx, Engine2))
	p.say("**After the target is changed, then `COMMIT`:**\n")
	p.ok(Commit(list, tx, Engine2, sample(run1)))
	p.ok(tx.Commit(p.ctx))
	p.exec("INSERT INTO _scoot.fingerprints SELECT load_state_id, HASHBYTES('MD5', N'[\"202612\"]'), 1, N'[\"202612\"]', 3000, HASHBYTES('MD5', N'rows') FROM _scoot.load_state WHERE kind = N'fingerprints'")
	p.say("The changed groups' fingerprints go in by one set-based statement from the load, not shown.\n\n## What is there afterwards\n\n`load_state`")
	p.table("kind,format,document", "SELECT kind, format, document FROM _scoot.load_state ORDER BY kind")
	p.say("`fingerprints`")
	p.table("group_key,method,row_count,hash", "SELECT group_key, method, row_count, CONVERT(varchar(34), hash, 1) FROM _scoot.fingerprints")
	p.say("`check_results`")
	p.table("ordinal,check_kind,columns,on_failure,outcome,measured,bound", "SELECT ordinal, check_kind, columns, on_failure, outcome, measured, bound FROM _scoot.check_results")
	p.say("`definition_history`")
	p.table("entry,format,document", "SELECT entry, format, document FROM _scoot.definition_history")
	p.say("`pipeline_runs`, the columns that are new")
	p.table("source,source_kind,source_object,fresh_at,target_rows,declaration_hash", "SELECT source, source_kind, source_object, fresh_at, target_rows, LEFT(declaration_hash, 8) + '...' FROM _scoot.pipeline_runs")
}

func fromV1(t *testing.T) {
	p := begin(t, "Records v0.1.0 made, read after the step to version 2", 1)
	start := func(id, pipeline string) error {
		return state.StartPipelineRun(p.ctx, p.srv, state.PipelineRun{RunID: id, Pipeline: pipeline, Project: "demo", Target: "dw.demo." + pipeline, Strategy: "append"})
	}
	_, err := state.StartRun(p.ctx, p.srv, state.Run{ID: run1, Project: "demo", Environment: "prod", EngineVersion: "0.1.0", RunKey: "2026-12-20"})
	p.ok(err)
	for _, name := range []string{"orders", "lines"} {
		p.ok(start(run1, name))
	}
	p.ok(state.Succeed(p.ctx, p.srv, run1, "orders", state.Success{RowsExtracted: 5, RowsInserted: 5}))
	p.ok(state.RecordTarget(p.ctx, p.srv, state.Target{Project: "demo", Target: "dw.demo.orders", Pipeline: "orders", Strategy: "append"}, run1))
	p.say("v0.1.0's own code (its statements, unchanged on `main`) wrote a run with two pipeline runs: `orders` succeeded and `lines` is still going when a newer engine migrates.")
	p.migrate(2)
	latest, err := state.Latest(p.ctx, p.srv, "demo", "prod")
	p.ok(err)
	p.say("- `status` still finds both: `orders` %s, `lines` %s (interrupted because this test holds no run lock for it; a live run's would read running).", latest["orders"].Outcome, latest["lines"].Outcome)
	earlier, err := state.SucceededUnder(p.ctx, p.srv, "demo", "prod", "2026-12-20")
	p.ok(err)
	p.say("- The run key still skips %d pipeline.", len(earlier))
	p.expect("skipped", len(earlier), 1)
	p.say("- What v0.1.0 never recorded is NULL, and `status` has to say \"not recorded\":")
	p.table("pipeline,source,fresh_at,target_rows,declaration_hash", "SELECT pipeline, source, fresh_at, target_rows, declaration_hash FROM _scoot.pipeline_runs ORDER BY pipeline")
	p.ok(state.Succeed(p.ctx, p.srv, run1, "lines", state.Success{RowsExtracted: 7, RowsInserted: 7}))
	p.say("- The old engine **can finish** `lines`, whose row was already there: %s.", p.one("SELECT outcome FROM _scoot.pipeline_runs WHERE pipeline = N'lines'"))
	err = start(run1, "third")
	if err == nil {
		t.Error("the old engine started a pipeline on the new schema")
	}
	p.say("- It **cannot start** another: `%v`", err)
	p.say("Dropping `pipeline_runs.project` is what stops it, as #249 worked out. Nothing in step 2 needs a full refresh.")
}

func upgradeEach(t *testing.T) {
	p := begin(t, "An imagined change to each kind, carried through an upgrade", 2)
	put := func(target, kind string, format int, doc string) {
		p.exec(fmt.Sprintf(`INSERT INTO _scoot.load_state (project, target, kind, format, document, pipeline, run_id, written_at) VALUES (N'demo', N'%s', N'%s', %d, N'%s', N'x', N'%s', SYSUTCDATETIME())`, target, kind, format, doc, run1))
	}
	put("dw.demo.orders", Watermark, 1, string(must(WatermarkV1{"changed_at", "datetime", ptr("2026-12-20 10:00:00.007000"), "erp", "demo.orders"})))
	put("dw.demo.budget", NewestPeriod, 1, string(must(NewestPeriodV1{"month", "month", "yyyymm", ptr("202612"), "erp", "demo.budget"})))
	p.migrate(3)
	p.say("Engine 2 wrote these. Version 3 has two new formats and two new columns. The migration sends no statement for the formats, and touches no load state row.\n\n| Kind | As stored | As engine 3 reads it |\n|---|---|---|")
	for _, target := range []string{"dw.demo.orders", "dw.demo.budget"} {
		found, err := ReadLoadState(p.ctx, p.srv, Engine3, "demo", target)
		p.ok(err)
		for kind, rec := range found {
			fmt.Fprintf(&p.out, "| %s | format %d `%s` | format %d `%s` |\n", kind, rec.Format, rec.Stored, Engine3.Formats[kind], rec.Document)
		}
	}
	p.expect("formats left as stored", p.one("SELECT MAX(format) FROM _scoot.load_state"), 1)
	p.say("`source_type` is NULL because no old record can supply it. If engine 3 compared it with the source's type, every watermark would look changed and every `append` would stop. **So a run compares only what the record holds, and records what it now knows.** `year_starts` is different: format 1 could only mean January, so the conversion fills it in.")

	p.say("## Records that cannot be read, behind the gate\n\n| What is wrong | What the engine says |\n|---|---|")
	for i, c := range []struct {
		what, kind, doc string
		format          int
	}{
		{"a kind nobody knows", "bookmark", `{}`, 1},
		{"a format newer than the engine", Watermark, `{}`, 9},
		{"not JSON", Watermark, `{"column":`, 2},
		{"a field its format does not have", Watermark, `{"column":"id","family":"number","value":"2","zone":"UTC"}`, 2},
	} {
		target := fmt.Sprintf("dw.demo.bad%d", i)
		put(target, c.kind, c.format, c.doc)
		_, err := ReadLoadState(p.ctx, p.srv, Engine3, "demo", target)
		var damaged *Damaged
		if !errors.As(err, &damaged) {
			t.Errorf("%s: %v", c.what, err)
		}
		fmt.Fprintf(&p.out, "| %s | %v |\n", c.what, err)
	}
	p.say("The last one is a developer who added a field and forgot the new format number. Decoding strictly makes that an error; Go's default would drop the field and write the record back without it.")
}

func twoMethods(t *testing.T) {
	p := begin(t, "Fingerprints after the hashing method changes, with a window", 2)
	p.exec("CREATE TABLE dbo.src (month int NOT NULL, amount int NOT NULL)")
	p.exec("INSERT INTO dbo.src SELECT 202600 + m.n, a.n * m.n FROM (VALUES (1),(2),(3),(4),(5),(6),(7),(8),(9),(10),(11),(12)) m(n) CROSS JOIN (VALUES (1),(2),(3)) a(n)")
	p.started(run1)
	p.ok(p.tx(func(ctx context.Context, tx *mssql.Tx) error { return Commit(ctx, tx, Engine2, sample(run1)) }))
	hash := map[int]string{1: "HASHBYTES('MD5', %s)", 2: "CAST(HASHBYTES('SHA2_256', %s) AS binary(16))"}
	rows := "STRING_AGG(CAST(amount AS varchar(max)), ',') WITHIN GROUP (ORDER BY amount)"
	extract := func(from, method int) string {
		return fmt.Sprintf("SELECT HASHBYTES('MD5', CONCAT(N'[\"', month, N'\"]')) AS g, CONCAT(N'[\"', month, N'\"]') AS k, COUNT(*) AS n, %s AS h FROM dbo.src WHERE month >= %d GROUP BY month", fmt.Sprintf(hash[method], rows), from)
	}
	record := func(from, method int) {
		p.exec(fmt.Sprintf(`MERGE _scoot.fingerprints AS f USING (SELECT s.load_state_id, x.* FROM (%s) x CROSS JOIN _scoot.load_state s WHERE s.kind = N'fingerprints') AS x ON f.load_state_id = x.load_state_id AND f.group_hash = x.g
WHEN MATCHED THEN UPDATE SET method = %[2]d, row_count = x.n, hash = x.h
WHEN NOT MATCHED THEN INSERT VALUES (x.load_state_id, x.g, %[2]d, x.k, x.n, x.h);`, extract(from, method), method))
	}
	// changed counts the groups that look changed, comparing each by the
	// method the row says, or all by one method.
	changed := func(from int, by string) string {
		return p.one(fmt.Sprintf(`SELECT COUNT(*) FROM (%s) a JOIN (%s) b ON b.g = a.g JOIN _scoot.fingerprints f ON f.group_hash = a.g WHERE f.hash <> CASE %s WHEN 1 THEN a.h ELSE b.h END OR f.row_count <> a.n`, extract(from, 1), extract(from, 2), by))
	}
	record(202601, 1)
	p.say("Twelve months are loaded by engine 2, hashing by method 1 (MD5 here). Engine 3 hashes by method 2. Its pipeline has a window of three months, so its first run extracts October to December: it compares those by method 1, finds none changed, and records them by method 2.")
	p.expect("first run", changed(202610, "1"), 0)
	record(202610, 2)
	p.table("method,groups,from,to", "SELECT method, COUNT(*), MIN(group_key), MAX(group_key) FROM _scoot.fingerprints GROUP BY method")
	one, each := changed(202601, "2"), changed(202601, "f.method")
	p.say("**The table now holds two methods, and will until every group has been extracted again.** Then someone widens the window to a year. No row has changed at the source:\n\n| Where the method is kept | Groups that look changed, of 12 |\n|---|---|\n| One format number for the target, in its load state row | %s |\n| On each fingerprint | %s |", one, each)
	p.expect("one method", one, 9)
	p.expect("method per row", each, 0)
	p.say("So the method goes on each row, and an old method's code can never be removed: a group outside the window may keep its first fingerprint for years.")
}

func (p *paper) race(title string, steps []step) map[string]error {
	p.say("### %s\n\n| Who | Does | |\n|---|---|---|", title)
	txs, busy, results := map[string]*mssql.Tx{}, map[string]chan error{}, map[string]error{}
	name := map[string]string{"run": "the run", "migration": "the migration"}
	settle := func(who string, wait time.Duration) bool {
		if busy[who] == nil {
			return true
		}
		select {
		case err := <-busy[who]:
			busy[who] = nil
			if err != nil {
				results[who] = err
			}
			return true
		case <-time.After(wait):
			return false
		}
	}
	for _, s := range steps {
		if txs[s.who] == nil {
			tx, err := p.srv.Begin(p.ctx)
			p.ok(err)
			defer tx.Rollback()
			txs[s.who] = tx
		}
		settle(s.who, 20*time.Second)
		if results[s.who] != nil {
			continue
		}
		done := make(chan error, 1)
		busy[s.who] = done
		tx, do := txs[s.who], s.do
		go func() { done <- do(tx) }()
		said := "done"
		if !settle(s.who, 700*time.Millisecond) {
			said = "**waits**"
		} else if err := results[s.who]; err != nil {
			said = "**fails**: " + strings.ReplaceAll(err.Error(), "\n", " ")
		}
		fmt.Fprintf(&p.out, "| %s | %s | %s |\n", name[s.who], s.what, said)
	}
	for who := range txs {
		if !settle(who, 20*time.Second) {
			p.t.Errorf("%s never ended", who)
		}
	}
	p.out.WriteString("\n")
	for _, who := range []string{"run", "migration"} {
		if err := results[who]; err != nil {
			fmt.Fprintf(&p.out, "- %s ends in: %s\n", name[who], strings.ReplaceAll(err.Error(), "\n", " "))
		} else {
			fmt.Fprintf(&p.out, "- %s commits\n", name[who])
		}
	}
	return results
}

type step struct {
	who, what string
	do        func(*mssql.Tx) error
}

func gate(t *testing.T) {
	p := begin(t, "The version check before the commit, against a migration arriving at the same moment", 2)
	p.exec("ALTER DATABASE CURRENT SET READ_COMMITTED_SNAPSHOT ON WITH ROLLBACK IMMEDIATE")
	for range 5 { // the pool's connections were just cut
		if _, err := p.srv.Query(p.ctx, "SELECT 1 AS up"); err == nil {
			break
		}
	}
	p.started(run1)
	p.ok(p.tx(func(ctx context.Context, tx *mssql.Tx) error { return Commit(ctx, tx, Engine2, sample(run1)) }))
	p.say("Two real sessions on SQL Server 2019, taking turns. \"Waits\" means blocked by the other for 0.7 s. The database has `READ_COMMITTED_SNAPSHOT` on, as many warehouses do. The migration alters `pipeline_runs` and `load_state`, in that order.")
	sql := func(s string) func(*mssql.Tx) error {
		return func(tx *mssql.Tx) error { _, err := tx.Exec(p.ctx, s); return err }
	}
	commit := func(tx *mssql.Tx) error { return tx.Commit(p.ctx) }
	check := func(tx *mssql.Tx) error { return Gate(p.ctx, tx, Engine2) }
	n := 0
	col := func(table string) func(*mssql.Tx) error {
		n++
		return sql(fmt.Sprintf("ALTER TABLE _scoot.%s ADD x%d int NULL", table, n))
	}
	writeLoad, writeRun := sql("UPDATE _scoot.load_state SET pipeline = pipeline"), sql("UPDATE _scoot.pipeline_runs SET target_rows = 1")
	takeVersion := func(tx *mssql.Tx) error {
		_, err := tx.Query(p.ctx, "SELECT version FROM _scoot.schema_version WITH (TABLOCKX, HOLDLOCK)")
		return err
	}
	setVersion := sql("UPDATE _scoot.schema_version SET version = 3")
	back := func() { p.exec("UPDATE _scoot.schema_version SET version = 2") }
	died := func(r map[string]error) bool {
		for _, err := range r {
			if err != nil && strings.Contains(err.Error(), "deadlock") {
				return true
			}
		}
		return false
	}

	r := p.race("A. The run checks last, the migration writes the version last (what `migrate.go` does now, and #249 read literally)", []step{
		{"run", "writes load state", writeLoad},
		{"migration", "alters `pipeline_runs`", col("pipeline_runs")},
		{"run", "writes the run record", writeRun},
		{"migration", "alters `load_state`", col("load_state")},
		{"run", "checks the version", check}, {"run", "commits", commit},
		{"migration", "writes the version", setVersion}, {"migration", "commits", commit},
	})
	if !died(r) {
		t.Errorf("A did not deadlock: %v", r)
	}
	back()
	r = p.race("B. The migration takes the version row first, the run still checks last", []step{
		{"run", "writes load state", writeLoad},
		{"migration", "takes the version row", takeVersion},
		{"migration", "alters `load_state`", col("load_state")},
		{"run", "checks the version", check}, {"run", "commits", commit},
		{"migration", "writes the version", setVersion}, {"migration", "commits", commit},
	})
	if !died(r) {
		t.Errorf("B did not deadlock: %v", r)
	}
	back()
	r = p.race("C. Both take the version row first; the run gets there first", []step{
		{"run", "checks the version", check},
		{"migration", "takes the version row", takeVersion},
		{"run", "writes load state", writeLoad}, {"run", "writes the run record", writeRun}, {"run", "commits", commit},
		{"migration", "alters both tables", col("load_state")},
		{"migration", "writes the version", setVersion}, {"migration", "commits", commit},
	})
	p.expect("C", len(r), 0)
	back()
	r = p.race("D. Both take the version row first; the migration gets there first", []step{
		{"migration", "takes the version row", takeVersion},
		{"run", "checks the version", check},
		{"migration", "alters `load_state`", col("load_state")},
		{"migration", "writes the version", setVersion}, {"migration", "commits", commit},
		{"run", "writes load state", writeLoad},
	})
	if r["run"] == nil || !strings.Contains(r["run"].Error(), "version 3") {
		t.Errorf("D: %v", r)
	}
	back()
	r = p.race("E. As C, but the run reads the version with no lock hint", []step{
		{"run", "checks the version (plain `SELECT`)", func(tx *mssql.Tx) error { _, _, err := state.ReadVersion(p.ctx, tx); return err }},
		{"migration", "takes the version row", takeVersion},
		{"migration", "alters `load_state`", col("load_state")},
		{"migration", "writes the version", setVersion}, {"migration", "commits", commit},
		{"run", "writes load state", writeLoad}, {"run", "commits", commit},
	})
	p.expect("E", len(r), 0)
	p.say("In E both commit: the run has written version 2 records into a version 3 schema. A plain read under `READ_COMMITTED_SNAPSHOT` takes no lock.")
}

func history(t *testing.T) {
	p := begin(t, "Definition history when a new engine describes a column in more detail", 2)
	p.say("Engine 2 writes format 1: a name and a type. Engine 3 writes `datetime2` where engine 2 wrote `datetime2(7)`, and format 2 adds the collation. Three runs: engine 2; engine 3 with nothing changed; engine 3 after the source's collation really changed.")
	type col struct{ name, typ, collation string }
	seen := []struct {
		format int
		col    col
	}{
		{1, col{"code", "varchar(10)", ""}},
		{2, col{"code", "varchar(10)", "Latin1_General_CI_AS"}},
		{2, col{"code", "varchar(10)", "Latin1_General_BIN2"}},
	}
	text := func(c col) string { return c.typ + "/" + c.collation }
	differs := func(old, now col) bool {
		return old.typ != now.typ || old.collation != "" && old.collation != now.collation
	}
	p.say("| How an entry is decided | After run 2 (nothing changed) | After run 3 (collation changed) |\n|---|---|---|")
	for _, rule := range []struct{ what, id string }{
		{"Compare the text", "text"},
		{"Compare what the old entry holds; if that is equal, write nothing", "nothing"},
		{"Compare what the old entry holds; if that is equal but the format is newer, write an entry marked as no change", "marked"},
	} {
		entries := []col{seen[0].col}
		formats := []int{1}
		said := []string{}
		for _, now := range seen[1:] {
			last, lastFormat := entries[len(entries)-1], formats[len(formats)-1]
			change := differs(last, now.col)
			if rule.id == "text" {
				change = text(last) != text(now.col)
			}
			switch {
			case change:
				said = append(said, "a change is shown")
			case rule.id == "marked" && now.format > lastFormat:
				said = append(said, "an entry, not shown as a change")
			default:
				said = append(said, "nothing")
				continue
			}
			entries, formats = append(entries, now.col), append(formats, now.format)
		}
		fmt.Fprintf(&p.out, "| %s | %s | %s |\n", rule.what, said[0], said[1])
	}
	p.say("The first shows a change on every target after an upgrade, which #249 forbids. The second keeps #249 and then **misses a real change**: the old entry never learns the collation, so nothing is ever compared with it. The third is right in both columns, at the cost of one entry per target per format. This table is computed from the rules in the test, not run through a pipeline.")
	p.say("The change from `datetime2(7)` to `datetime2` needs the other half: the converter from format 1 to 2 has to rewrite the old spelling, so an engine that changes how it writes a type always needs a new format, even with no new field.")
}

func droppedColumn(t *testing.T) {
	p := begin(t, "A run record column that is dropped", 2)
	p.started(run1)
	p.exec("UPDATE _scoot.pipeline_runs SET outcome = N'succeeded', definition_change = N'added column region varchar(20)'")
	p.say("`definition_change` looks like it duplicates the definition history, so an engine might drop it. A pipeline run made before there was a history holds:")
	p.table("pipeline,definition_change", "SELECT pipeline, definition_change FROM _scoot.pipeline_runs")
	p.say("The definition history holds %s entries for it: history starts at the first success on the newer engine (#255).", p.one("SELECT COUNT(*) FROM _scoot.definition_history"))
	p.expect("history", p.one("SELECT COUNT(*) FROM _scoot.definition_history"), 0)
	p.say("Dropping the column loses the only record of that change, so rule 7 of #249 forbids it. The rule allows a drop only when the value is held elsewhere **for every old row**, or nothing reads it, and #254 has `status` show every column. Of today's 23 columns of `pipeline_runs`, `project` is the only one that qualifies.")
	p.say("**A column added to the run record is in practice permanent.** The same goes for its meaning: `groups_replaced` is specified as the groups present in the extract. With fingerprints fewer are written than are present. That needs a new column, `groups_unchanged`, and `groups_replaced` keeps the old meaning.")
}

func files(t *testing.T) {
	p := begin(t, "What identifies a file already loaded (a sketch)", 0)
	p.say("Computed, not run against files: there is no file source yet. `jan.csv` has been loaded under `append`. What does each identity do next?")
	type file struct{ path, size, modified, content string }
	loaded := file{"in/jan.csv", "100", "Mon", "A"}
	ids := []struct {
		name string
		of   func(file) string
	}{
		{"path", func(f file) string { return f.path }},
		{"path, size, modified time", func(f file) string { return f.path + f.size + f.modified }},
		{"path, content hash", func(f file) string { return f.path + f.content }},
		{"content hash", func(f file) string { return f.content }},
	}
	p.out.WriteString("\n| What arrives | Holds new rows |")
	for _, id := range ids {
		p.out.WriteString(" " + id.name + " |")
	}
	p.out.WriteString("\n|---|---|---|---|---|---|\n")
	for _, c := range []struct {
		what string
		f    file
		want bool
	}{
		{"the same file again", loaded, false},
		{"the same file, copied again (new modified time)", file{"in/jan.csv", "100", "Tue", "A"}, false},
		{"the same file, moved to another folder", file{"done/jan.csv", "100", "Mon", "A"}, false},
		{"a corrected file under the same name", file{"in/jan.csv", "120", "Tue", "B"}, true},
		{"a second file that happens to be identical", file{"in/feb.csv", "100", "Tue", "A"}, true},
	} {
		fmt.Fprintf(&p.out, "| %s | %s |", c.what, yes(c.want))
		for _, id := range ids {
			loads := id.of(c.f) != id.of(loaded)
			said := "right"
			if loads && !c.want {
				said = "**loads twice**"
			} else if !loads && c.want {
				said = "**misses it**"
			}
			fmt.Fprintf(&p.out, " %s |", said)
		}
		p.out.WriteString("\n")
	}
	p.say("No identity is right in every row, so this is the file sources' decision, perhaps the author's. A corrected file is worse than the table says: under `append` its old rows are still there, so loading it duplicates whatever did not change.")
	p.say("**Room in the model:** yes. It is a table hanging from the target's load state row, as fingerprints are, with one difference. Losing a fingerprint costs a rewrite; losing one of these loads a file twice. So a changed identity must follow the same rule as a changed hash: compare each file by the identity recorded on its row, and record the new one. It also grows for ever, since load state is never pruned (#248).")
}

func yes(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func size(t *testing.T) {
	p := begin(t, "How big fingerprints get", 2)
	p.say("SQL Server 2019 in the compose container, rows generated in place. Sizes are the pages SQL Server reports used, and do not depend on the machine. Times are #260's to measure and are not given.")
	numbers := "WITH d AS (SELECT n FROM (VALUES (0),(1),(2),(3),(4),(5),(6),(7),(8),(9)) d(n)) SELECT a.n + 10*b.n + 100*c.n + 1000*d1.n + 10000*e.n AS n INTO dbo.numbers FROM d a, d b, d c, d d1, d e"
	p.exec(numbers)
	keys := []struct{ what, key string }{
		{"one date", `CONCAT(N'["', CONVERT(char(10), DATEADD(day, n, CAST('0001-01-01' AS date)), 23), N'"]')`},
		{"a date and a number", `CONCAT(N'["', CONVERT(char(10), DATEADD(day, n % 5000, '2010-01-01'), 23), N'","', n, N'"]')`},
		{"a text of 40", `CONCAT(N'["', RIGHT(REPLICATE('x', 40) + CAST(n AS varchar(10)), 40), N'"]')`},
	}
	used := func(table string) float64 {
		var mb float64
		fmt.Sscan(p.one("SELECT CAST(SUM(used_page_count) * 8 / 1024.0 AS decimal(12,3)) FROM sys.dm_db_partition_stats WHERE object_id = OBJECT_ID(N'"+table+"')"), &mb)
		return mb
	}
	p.exec("CREATE TABLE dbo.wide (project nvarchar(128) NOT NULL, target nvarchar(400) NOT NULL, group_hash binary(16) NOT NULL, method smallint NOT NULL, group_key nvarchar(max) NOT NULL, row_count bigint NOT NULL, hash binary(16) NOT NULL, CONSTRAINT pk_wide PRIMARY KEY NONCLUSTERED (project, target, group_hash))")
	p.say("## One million groups, in a table\n\nMeasured at 20,000 and 50,000 rows and multiplied up. The two agree to within 3%%, which is checked.\n\n| Grouping key | Keyed by project and target on every row | Keyed by the load state row's id |\n|---|---|---|")
	for _, k := range keys {
		million := map[string][]float64{}
		for _, n := range []int{20000, 50000} {
			from := fmt.Sprintf("(SELECT %s AS k FROM dbo.numbers WHERE n < %d) x", k.key, n)
			p.exec("TRUNCATE TABLE _scoot.fingerprints; TRUNCATE TABLE dbo.wide")
			p.exec("INSERT INTO _scoot.fingerprints WITH (TABLOCK) SELECT 1, HASHBYTES('MD5', k), 1, k, 100, HASHBYTES('MD5', k + N'x') FROM " + from)
			p.exec("INSERT INTO dbo.wide WITH (TABLOCK) SELECT N'warehouse', N'dw.finance.fact_sales_by_region_and_day', HASHBYTES('MD5', k), 1, k, 100, HASHBYTES('MD5', k + N'x') FROM " + from)
			for _, table := range []string{"dbo.wide", "_scoot.fingerprints"} {
				million[table] = append(million[table], used(table)*1000000/float64(n))
			}
		}
		for table, mb := range million {
			if r := mb[0] / mb[1]; r < 0.97 || r > 1.03 {
				t.Errorf("%s is not linear in rows: %v", table, mb)
			}
		}
		fmt.Fprintf(&p.out, "| %s | %.0f MB | %.0f MB |\n", k.what, million["dbo.wide"][1], million["_scoot.fingerprints"][1])
	}
	p.say("## The same as one JSON document\n\nEvery run that changes one group rewrites all of it.\n\n| Groups | Document |\n|---|---|")
	for _, n := range []int{100, 1000, 10000, 100000} {
		bytes := p.one(fmt.Sprintf(`SELECT SUM(CAST(DATALENGTH(CONCAT(N'{"k":', k, N',"m":1,"n":100,"h":"', CONVERT(varchar(32), HASHBYTES('MD5', k), 2), N'"},')) AS bigint)) FROM (SELECT %s AS k FROM dbo.numbers WHERE n < %d) x`, keys[0].key, n))
		var b float64
		fmt.Sscan(bytes, &b)
		fmt.Fprintf(&p.out, "| %d | %.2f MB |\n", n, b/1024/1024)
	}
	p.say("The document of any other kind is under 0.3 KB in these transcripts.")
}

func unfit(t *testing.T) {
	p := begin(t, "What a run does when a record cannot be used, by kind and strategy", 0)
	p.say("Collected from #248, #249, #252, #258, #259 and #260; nothing here is run. \"Reads all\" is one read of everything, with a warning, loading nothing twice.")
	p.say(`| Load state | Missing | Settings changed | No longer declared | Damaged |
|---|---|---|---|---|
| Strategy, grouping, merge key | not a managed target | stop | - | stop |
| Watermark, append | stop | stop | stop | stop |
| Watermark, merge | reads all | reads all | reads all, removed | stop, if #251 gives a way to forget it |
| Newest period, group replace | reads all | reads all | reads all, removed | **#259: reads all. #249: stop** |
| Fingerprints, group replace | rewrites all | rewrites all | removed | **#260: rewrites all. #249: stop** |
| Files loaded, append (sketch) | stop | open | stop | stop |`)
	p.say("Two things show here. Whether carrying on is safe depends on the kind **and the strategy**, not on the kind alone, as rule 5 of #248 has it. And the two cells in bold are answered differently by two tickets.")
	p.say("A full refresh reads none of it and replaces all of it, so it is a way out of every cell (#248, rule 3), damage included.")
}

func throughType(t *testing.T) {
	p := begin(t, "Reading on through the recorded source type", 2)
	p.say("Transcript 05 has one change that loads a row twice: `datetime` to `datetime2(6)`. The record holds the value cut to six digits, below the row it came from. If the record also holds the type `datetime`, the next run can take the value back through it. Every one of the 300 `datetime` values in a second is tried, as the newest row, against the column altered to each precision.")
	p.say("| Column becomes | Read as today: newest row read again | Read through `datetime`: newest row read again | Lands past the newest row, so could miss one |\n|---|---|---|---|")
	for n := 3; n <= 7; n++ {
		rows, err := p.db.Query(p.ctx, fmt.Sprintf(`WITH d AS (SELECT n FROM (VALUES (0),(1),(2),(3),(4),(5),(6),(7),(8),(9)) d(n)),
t AS (SELECT DISTINCT DATEADD(millisecond, a.n + 10*b.n + 100*c.n, CAST('2026-12-20T10:00:00' AS datetime)) AS old FROM d a, d b, d c),
v AS (SELECT CAST(old AS datetime2(%[1]d)) AS now, CAST(LEFT(CONVERT(varchar(27), CAST(old AS datetime2(7)), 121), 26) AS datetime2(6)) AS recorded FROM t WHERE old < '2026-12-20T10:00:01'),
x AS (SELECT now, recorded, CAST(CAST(recorded AS datetime) AS datetime2(%[1]d)) AS through FROM v)
SELECT COUNT(*), SUM(CASE WHEN %[1]d = 7 AND now >= DATEADD(microsecond, 1, CAST(recorded AS datetime2(7))) OR %[1]d < 7 AND now > CAST(recorded AS datetime2(%[1]d)) THEN 1 ELSE 0 END), SUM(CASE WHEN now > through THEN 1 ELSE 0 END), SUM(CASE WHEN through > now THEN 1 ELSE 0 END) FROM x`, n))
		p.ok(err)
		fmt.Fprintf(&p.out, "| `datetime2(%d)` | %s of %s | %s | %s |\n", n, cell(rows[0][1]), cell(rows[0][0]), cell(rows[0][2]), cell(rows[0][3]))
		p.expect("through the type", cell(rows[0][2])+cell(rows[0][3]), "00")
	}
	p.say("So with the exact type recorded, a run can carry on and be right. A record of format 1 has no type, and reads on as today.")
}
