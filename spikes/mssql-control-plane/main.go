// Spike: can the DuckDB `mssql` extension alone carry scoot's SQL Server
// control plane (applock, swap, state writes) from one Go process?
//
// Every scenario uses several database/sql Conns on ONE embedded DuckDB.
// Connection details come only from the environment:
//
//	MSSQL_CONN     ADO-style connection string for the dev SQL Server
//	SCOOT_EXT_DIR  DuckDB extension directory holding the installed mssql extension
//
// Everything created lives in the scoot_spike schema with a cp_ prefix.
package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	duckdb "github.com/duckdb/duckdb-go/v2"
)

const (
	schema   = "scoot_spike"
	resource = "scoot_spike:p1"
)

var (
	ctx   = context.Background()
	start = time.Now()
	outMu sync.Mutex
)

func say(format string, a ...any) {
	outMu.Lock()
	defer outMu.Unlock()
	fmt.Printf("%7.1fs  %s\n", time.Since(start).Seconds(), fmt.Sprintf(format, a...))
}

func head(s string) { say(""); say("=== %s", s) }

func lit(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func need(k string) string {
	v := os.Getenv(k)
	if v == "" {
		log.Fatalf("set %s", k)
	}
	return v
}

// ---------------------------------------------------------------------------

func open() *sql.DB {
	db, err := sql.Open("duckdb", "")
	if err != nil {
		log.Fatal(err)
	}
	c, err := db.Conn(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()
	for _, q := range []string{
		"SET autoinstall_known_extensions = false",
		"SET autoload_known_extensions = false",
		"SET extension_directory = " + lit(need("SCOOT_EXT_DIR")),
		"LOAD mssql",
		"ATTACH " + lit(need("MSSQL_CONN")) + " AS ms (TYPE mssql)",
	} {
		if _, err := c.ExecContext(ctx, q); err != nil {
			log.Fatalf("setup: %v", scrub(err.Error()))
		}
	}
	return db
}

// scrub keeps connection details out of anything printed.
func scrub(s string) string {
	for _, part := range strings.Split(os.Getenv("MSSQL_CONN"), ";") {
		if i := strings.Index(part, "="); i > 0 && len(part) > i+1 {
			k := strings.ToLower(strings.TrimSpace(part[:i]))
			if (k == "server" || k == "password" || k == "pwd") && len(part) > i+4 {
				s = strings.ReplaceAll(s, part[i+1:], "<"+k+">")
			}
		}
	}
	return s
}

// C is one named database/sql connection to the embedded DuckDB.
type C struct {
	name  string
	c     *sql.Conn
	quiet bool
	last  string // last statement and how long it took, for failure reports
}

func conn(db *sql.DB, name string) *C {
	c, err := db.Conn(ctx)
	if err != nil {
		log.Fatal(err)
	}
	return &C{name: name, c: c}
}

func describe(err error) string {
	var de *duckdb.Error
	if errors.As(err, &de) {
		return fmt.Sprintf("ERROR go=%T duckdb.Type=%v msg=%q", err, de.Type, scrub(de.Msg))
	}
	return fmt.Sprintf("ERROR go=%T msg=%q", err, scrub(err.Error()))
}

// q runs one statement, prints it with its rows or error, and returns the rows.
func (c *C) q(query string) ([][]any, error) {
	show := strings.Join(strings.Fields(query), " ")
	if len(show) > 300 {
		show = show[:300] + " …"
	}
	t := time.Now()
	rows, err := c.c.QueryContext(ctx, query)
	c.last = fmt.Sprintf("%.120s (took %s)", show, time.Since(t).Round(time.Millisecond))
	if err != nil {
		if !c.quiet {
			say("[%s] %s\n            -> %s (%s)", c.name, show, describe(err), time.Since(t).Round(time.Millisecond))
		}
		return nil, err
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var out [][]any
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			say("[%s] %s -> scan %s", c.name, show, describe(err))
			return nil, err
		}
		out = append(out, vals)
	}
	if err := rows.Err(); err != nil {
		if !c.quiet {
			say("[%s] %s\n            -> %s (%s)", c.name, show, describe(err), time.Since(t).Round(time.Millisecond))
		}
		return nil, err
	}
	if !c.quiet {
		var b strings.Builder
		for i, r := range out {
			if i == 12 {
				fmt.Fprintf(&b, " … (%d rows)", len(out))
				break
			}
			b.WriteString(" {")
			for j, v := range r {
				if j > 0 {
					b.WriteString(", ")
				}
				fmt.Fprintf(&b, "%s=%v", cols[j], v)
			}
			b.WriteString("}")
		}
		if len(out) == 0 {
			b.WriteString(" (no rows)")
		}
		say("[%s] %s\n            ->%s (%s)", c.name, show, b.String(), time.Since(t).Round(time.Millisecond))
	}
	return out, nil
}

func (c *C) exec(tsql string) ([][]any, error) {
	return c.q("SELECT mssql_exec('ms', " + lit(tsql) + ") AS n")
}

func (c *C) scan(tsql string) ([][]any, error) {
	return c.q("SELECT * FROM mssql_scan('ms', " + lit(tsql) + ")")
}

func (c *C) spid() int64 {
	old := c.quiet
	c.quiet = true
	defer func() { c.quiet = old }()
	r, err := c.scan("SELECT CAST(@@SPID AS int) AS spid")
	if err != nil || len(r) == 0 {
		return -1
	}
	n, _ := strconv.ParseInt(fmt.Sprint(r[0][0]), 10, 64)
	return n
}

const lockRows = `SELECT CAST(request_session_id AS int) AS spid, CAST(request_mode AS varchar(10)) AS mode,
	CAST(request_owner_type AS varchar(30)) AS owner, CAST(request_status AS varchar(10)) AS status,
	CAST(resource_description AS varchar(100)) AS res
	FROM sys.dm_tran_locks WHERE resource_type = 'APPLICATION'`

// locks prints every application lock on the server, seen from an autocommit
// (pooled) connection.
func locks(obs *C) [][]any {
	r, _ := obs.scan(lockRows)
	return r
}

func session(obs *C, spid int64) {
	obs.scan(fmt.Sprintf(`SELECT CAST(session_id AS int) AS spid, CAST(open_transaction_count AS int) AS open_tran,
		CAST(status AS varchar(20)) AS status FROM sys.dm_exec_sessions WHERE session_id = %d`, spid))
}

func acquire(owner string, timeoutMs int) string {
	return fmt.Sprintf("EXEC sp_getapplock @Resource = N'%s', @LockMode = 'Exclusive', @LockOwner = '%s', @LockTimeout = %d",
		resource, owner, timeoutMs)
}

func acquireThrow(owner string, timeoutMs int) string {
	return fmt.Sprintf(`DECLARE @r int; EXEC @r = sp_getapplock @Resource = N'%s', @LockMode = 'Exclusive', @LockOwner = '%s', @LockTimeout = %d;
		IF @r < 0 BEGIN DECLARE @m nvarchar(200) = CONCAT(N'scoot applock not granted, rc=', @r); THROW 50001, @m, 1; END`,
		resource, owner, timeoutMs)
}

func acquireScan(owner string, timeoutMs int) string {
	return fmt.Sprintf(`DECLARE @r int; EXEC @r = sp_getapplock @Resource = N'%s', @LockMode = 'Exclusive', @LockOwner = '%s', @LockTimeout = %d; SELECT @r AS rc`,
		resource, owner, timeoutMs)
}

// tranState reads the server-side transaction state on c's own session.
func tranState(c *C) {
	c.scan(fmt.Sprintf(`SELECT CAST(@@SPID AS int) AS spid, @@TRANCOUNT AS trancount, CAST(XACT_STATE() AS int) AS xact_state,
		APPLOCK_MODE('public', N'%s', 'Transaction') AS applock_mode`, resource))
}

func drop(c *C, tables ...string) {
	for _, t := range tables {
		c.exec("DROP TABLE IF EXISTS " + schema + "." + t)
	}
}

// ---------------------------------------------------------------------------
// Items 1 and 2: transaction-owned applock, competing acquire, release.

func lockScenario(db *sql.DB) {
	a, b, obs := conn(db, "A"), conn(db, "B"), conn(db, "obs")

	head("1. transaction-owned applock on A")
	a.q("BEGIN")
	say("A spid before lock: %d", a.spid())
	a.exec(acquireThrow("Transaction", 0))
	say("A spid after lock: %d (same spid = pinned session)", a.spid())
	locks(obs)
	tranState(a)

	head("1. competing acquire from B, same process")
	b.q("BEGIN")
	say("B spid: %d", b.spid())
	say("-- plain EXEC, no return-code handling:")
	b.exec(acquire("Transaction", 0))
	say("-- THROW when rc < 0:")
	b.exec(acquireThrow("Transaction", 0))
	say("-- what state is B's transaction in after the THROW?")
	tranState(b)
	b.q("ROLLBACK")
	b.q("BEGIN")
	say("-- read rc with mssql_scan:")
	b.scan(acquireScan("Transaction", 0))
	say("-- APPLOCK_TEST from B:")
	b.scan(fmt.Sprintf("SELECT APPLOCK_TEST('public', N'%s', 'Exclusive', 'Transaction') AS can_grant", resource))
	b.q("ROLLBACK")
	say("-- Transaction-owned acquire in autocommit (no DuckDB transaction):")
	b.exec(acquireThrow("Transaction", 0))
	locks(obs)

	head("1. re-acquire on A through mssql_scan: is the batch run once or twice?")
	drop(obs, "cp_counter")
	obs.exec("CREATE TABLE " + schema + ".cp_counter (n int NOT NULL)")
	a.scan("INSERT INTO " + schema + ".cp_counter VALUES (1); " + acquireScan("Transaction", 0))
	a.scan("SELECT COUNT(*) AS inserts_seen FROM " + schema + ".cp_counter")
	locks(obs)

	head("2. release on COMMIT")
	a.q("COMMIT")
	locks(obs)
	obs.scan("SELECT COUNT(*) AS committed_rows FROM " + schema + ".cp_counter")

	head("2. release on ROLLBACK")
	a.q("BEGIN")
	a.exec(acquireThrow("Transaction", 0))
	locks(obs)
	a.q("ROLLBACK")
	locks(obs)

	head("2. sql.Conn.Close() without commit (default database/sql pool keeps the driver conn)")
	a.q("BEGIN")
	a.exec(acquireThrow("Transaction", 0))
	spid := a.spid()
	say("A.Close() -> %v", a.c.Close())
	locks(obs)
	session(obs, spid)
	say("-- take a Conn from the pool again: is it the same DuckDB connection, still in the transaction?")
	a2 := conn(db, "A2")
	a2.q("SELECT current_setting('mssql_query_timeout') AS t, txid_current() AS txid")
	a2.q("BEGIN")
	tranState(a2)
	a2.q("ROLLBACK")
	locks(obs)

	head("2. driver connection really closed without commit (Raw -> ErrBadConn)")
	a2.q("BEGIN")
	a2.exec(acquireThrow("Transaction", 0))
	spid = a2.spid()
	locks(obs)
	t := time.Now()
	a2.c.Raw(func(any) error { return driver.ErrBadConn })
	say("A2 discarded by database/sql; Close -> %v", a2.c.Close())
	for i := 0; i < 50; i++ {
		obs.quiet = true
		r := locks(obs)
		obs.quiet = false
		if len(r) == 0 {
			say("lock gone %s after discard", time.Since(t).Round(time.Millisecond))
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	locks(obs)
	session(obs, spid)

	drop(obs, "cp_counter")
}

// ---------------------------------------------------------------------------
// Item 3: session-owned applock in autocommit.

func sessionScenario(db *sql.DB) {
	a, obs := conn(db, "A"), conn(db, "obs")
	for _, reset := range []string{"true", "false"} {
		head("3. session-owned applock in autocommit, mssql_reset_connection = " + reset)
		a.q("SET mssql_reset_connection = " + reset)
		a.exec(acquireThrow("Session", 0))
		say("-- observer looks first with sys.dm_tran_locks:")
		locks(obs)
		say("-- A's next autocommit statements (spid shows which pooled session each got):")
		for i := 0; i < 3; i++ {
			a.scan(fmt.Sprintf("SELECT CAST(@@SPID AS int) AS spid, APPLOCK_MODE('public', N'%s', 'Session') AS mode", resource))
		}
		locks(obs)
		say("-- try to release from A in autocommit:")
		a.exec(fmt.Sprintf("EXEC sp_releaseapplock @Resource = N'%s', @LockOwner = 'Session'", resource))
		locks(obs)
	}
	a.q("SET mssql_reset_connection = true")

	head("3. session-owned applock taken inside a DuckDB transaction, then COMMIT")
	a.q("BEGIN")
	a.exec(acquireThrow("Session", 0))
	spid := a.spid()
	a.q("COMMIT")
	say("A's pinned spid was %d", spid)
	locks(obs)
	say("-- cycle pooled connections until the one that held it is reused:")
	for i := 0; i < 4; i++ {
		obs.scan("SELECT CAST(@@SPID AS int) AS spid")
	}
	locks(obs)
	obs.q("SELECT * FROM mssql_pool_stats()")
}

// ---------------------------------------------------------------------------
// Items 4 and 5: lock held for a long time beside real work, then swap+state.

const (
	typedCols = "(id int NOT NULL, label nvarchar(50) NULL, amount decimal(12,2) NULL)"
	gen       = "SELECT i::INTEGER AS id, 'row ' || i AS label, (i * 1.5)::DECIMAL(12,2) AS amount FROM range(%d) t(i)"
)

func setupSwap(obs *C, stageCols string) {
	drop(obs, "cp_target", "cp_target_old", "cp_stage", "cp_state")
	obs.exec("CREATE TABLE " + schema + ".cp_target " + typedCols)
	obs.exec("INSERT INTO " + schema + ".cp_target VALUES (1, N'old', 1.00)")
	obs.exec("CREATE TABLE " + schema + ".cp_stage " + stageCols)
	obs.exec("CREATE TABLE " + schema + ".cp_state (pipeline varchar(100) NOT NULL PRIMARY KEY, watermark bigint NOT NULL, updated_at datetime2(3) NOT NULL)")
	obs.exec("INSERT INTO " + schema + ".cp_state VALUES ('p1', 0, SYSUTCDATETIME())")
	obs.q("SELECT mssql_invalidate_cache('ms')")
}

func showSwap(c *C, note string) {
	say("-- %s", note)
	c.scan("SELECT name FROM sys.tables WHERE schema_id = SCHEMA_ID('" + schema + "') AND name LIKE 'cp[_]%' ORDER BY name")
	c.scan("SELECT pipeline, watermark FROM " + schema + ".cp_state")
	c.scan("SELECT COUNT(*) AS target_rows, MIN(label) AS min_label FROM " + schema + ".cp_target")
}

func longScenario(db *sql.DB, idle time.Duration) {
	a, obs := conn(db, "A"), conn(db, "obs")
	obs.q("SELECT name, value FROM duckdb_settings() WHERE name LIKE 'mssql%' AND (name LIKE '%timeout%' OR name LIKE '%pool%' OR name LIKE '%connection%' OR name LIKE '%idle%' OR name LIKE '%cache%') ORDER BY name")
	setupSwap(obs, "(id int NOT NULL, label nvarchar(50) NULL, amount decimal(12,2) NULL, loaded_by varchar(10) NULL)")
	drop(obs, "cp_load_c", "cp_load_d", "cp_scratch_b", "cp_scratch_c", "cp_scratch_d")
	obs.exec("CREATE TABLE " + schema + ".cp_load_c " + typedCols)
	obs.exec("CREATE TABLE " + schema + ".cp_load_d " + typedCols)
	obs.q("SELECT mssql_invalidate_cache('ms')")
	say("-- fill B's cache of the OLD cp_target shape through the catalog:")
	bb := conn(db, "B")
	bb.q("SELECT * FROM ms." + schema + ".cp_target")

	head("4. A takes the lock and goes idle; B, C, D work")
	a.q("BEGIN")
	a.exec(acquireThrow("Transaction", 0))
	spid := a.spid()
	say("A pinned spid %d", spid)
	locks(obs)

	stop := make(chan struct{})
	var wg sync.WaitGroup
	var mu sync.Mutex
	stats := map[string][]int{} // ok, failed
	worker := func(c *C, work func(c *C, round int) error) {
		defer wg.Done()
		c.quiet = true
		for round := 0; ; round++ {
			select {
			case <-stop:
				return
			default:
			}
			t := time.Now()
			err := work(c, round)
			mu.Lock()
			if stats[c.name] == nil {
				stats[c.name] = []int{0, 0}
			}
			if err != nil {
				stats[c.name][1]++
				say("[%s] round %d FAILED after %s at: %s\n            -> %s", c.name, round, time.Since(t).Round(time.Millisecond), c.last, describe(err))
			} else {
				stats[c.name][0]++
				if round < 2 {
					say("[%s] round %d ok in %s (spid now %d)", c.name, round, time.Since(t).Round(time.Millisecond), c.spid())
				}
			}
			mu.Unlock()
			time.Sleep(2 * time.Second)
		}
	}
	scratch := func(c *C, round int) error {
		t := schema + ".cp_scratch_" + strings.ToLower(c.name)
		for _, s := range []string{
			"DROP TABLE IF EXISTS " + t,
			"CREATE TABLE " + t + " (id int NOT NULL PRIMARY KEY, v varchar(20) NOT NULL)",
			fmt.Sprintf("INSERT INTO %s VALUES (%d, 'x')", t, round),
			"CREATE INDEX ix ON " + t + " (v)",
		} {
			if _, err := c.exec(s); err != nil {
				return err
			}
		}
		_, err := c.scan("SELECT COUNT(*) AS n FROM " + t)
		return err
	}
	// B: catalog INSERT of a million rows into the staging heap, then DDL + scan.
	b := bb
	wg.Add(3)
	go worker(b, func(c *C, round int) error {
		if _, err := c.exec("TRUNCATE TABLE " + schema + ".cp_stage"); err != nil {
			return err
		}
		if _, err := c.q("INSERT INTO ms." + schema + ".cp_stage SELECT *, 'B' AS loaded_by FROM (" + fmt.Sprintf(gen, 1000000) + ")"); err != nil {
			return err
		}
		return scratch(c, round)
	})
	// C: COPY ... (FORMAT bcp) of a million rows, then DDL + scan.
	go worker(conn(db, "C"), func(c *C, round int) error {
		if _, err := c.exec("TRUNCATE TABLE " + schema + ".cp_load_c"); err != nil {
			return err
		}
		if _, err := c.q("COPY (" + fmt.Sprintf(gen, 1000000) + ") TO 'ms." + schema + ".cp_load_c' (FORMAT 'bcp', CREATE_TABLE false)"); err != nil {
			return err
		}
		return scratch(c, round)
	})
	// D: a load inside its own explicit transaction, a read of it, then DDL.
	go worker(conn(db, "D"), func(c *C, round int) error {
		if _, err := c.q("BEGIN"); err != nil {
			return err
		}
		if _, err := c.exec("TRUNCATE TABLE " + schema + ".cp_load_d"); err != nil {
			c.q("ROLLBACK")
			return err
		}
		if _, err := c.q("INSERT INTO ms." + schema + ".cp_load_d " + fmt.Sprintf(gen, 200000)); err != nil {
			c.q("ROLLBACK")
			return err
		}
		if _, err := c.scan("SELECT COUNT(*) AS n, SUM(amount) AS s FROM " + schema + ".cp_load_d"); err != nil {
			c.q("ROLLBACK")
			return err
		}
		if _, err := c.q("COMMIT"); err != nil {
			return err
		}
		return scratch(c, round)
	})

	deadline := time.Now().Add(idle)
	for time.Now().Before(deadline) {
		time.Sleep(60 * time.Second)
		obs.quiet = true
		r := locks(obs)
		obs.quiet = false
		say("A idle %s; application locks on server: %v", time.Since(deadline.Add(-idle)).Round(time.Second), r)
	}
	close(stop)
	wg.Wait()
	say("worker rounds [ok failed]: %v", stats)
	obs.q("SELECT * FROM mssql_pool_stats()")

	head("4. after the idle period: is A the same session, still holding the lock?")
	say("A spid now %d (was %d)", a.spid(), spid)
	tranState(a)
	locks(obs)
	session(obs, spid)

	head("5. swap by sp_rename + state update in A's transaction, COMMIT")
	a.exec("EXEC sp_rename N'" + schema + ".cp_target', N'cp_target_old'")
	a.exec("EXEC sp_rename N'" + schema + ".cp_stage', N'cp_target'")
	a.exec("UPDATE " + schema + ".cp_state SET watermark = 1000000, updated_at = SYSUTCDATETIME() WHERE pipeline = 'p1'")
	a.q("SELECT mssql_exec_params('ms', 'INSERT INTO " + schema + ".cp_state (pipeline, watermark, updated_at) VALUES (@p, @w, SYSUTCDATETIME())', {'p': 'p2', 'w': 42::BIGINT}) AS n")
	showSwap(a, "seen by A inside its transaction (uncommitted)")
	say("-- B reads the target while A's rename is uncommitted (query timeout set to 5 s for this):")
	b.quiet = false
	b.q("SET mssql_query_timeout = 5")
	b.scan("SELECT COUNT(*) AS n FROM " + schema + ".cp_target")
	b.scan("SELECT pipeline, watermark FROM " + schema + ".cp_state WITH (READPAST)")
	b.q("SET mssql_query_timeout = 30")
	a.q("COMMIT")
	showSwap(obs, "seen by another connection after COMMIT")
	locks(obs)
	say("-- B's catalog view of cp_target, before and after mssql_invalidate_cache:")
	b.q("SELECT * FROM ms." + schema + ".cp_target LIMIT 1")
	b.q("SELECT column_name FROM duckdb_columns() WHERE database_name = 'ms' AND schema_name = '" + schema + "' AND table_name = 'cp_target'")
	b.q("SELECT mssql_invalidate_cache('ms')")
	b.q("SELECT * FROM ms." + schema + ".cp_target LIMIT 1")
	b.scan("SELECT TOP 1 * FROM " + schema + ".cp_target")

	drop(obs, "cp_load_c", "cp_load_d", "cp_scratch_b", "cp_scratch_c", "cp_scratch_d")
	cleanupSwap(obs)
}

func cleanupSwap(obs *C) {
	drop(obs, "cp_target", "cp_target_old", "cp_stage", "cp_state")
	obs.q("SELECT mssql_invalidate_cache('ms')")
}

// swapScenario: item 5 without the long wait. mode is rename or switch;
// end is COMMIT or ROLLBACK.
func swapScenario(db *sql.DB) {
	a, b, obs := conn(db, "A"), conn(db, "B"), conn(db, "obs")
	for _, tc := range [][2]string{{"rename", "ROLLBACK"}, {"switch", "COMMIT"}, {"switch", "ROLLBACK"}} {
		mode, end := tc[0], tc[1]
		head("5. swap by " + mode + " + state update, then " + end)
		setupSwap(obs, typedCols)
		b.q("INSERT INTO ms." + schema + ".cp_stage " + fmt.Sprintf(gen, 100000))
		showSwap(obs, "before")
		a.q("BEGIN")
		a.exec(acquireThrow("Transaction", 0))
		if mode == "rename" {
			a.exec("EXEC sp_rename N'" + schema + ".cp_target', N'cp_target_old'")
			a.exec("EXEC sp_rename N'" + schema + ".cp_stage', N'cp_target'")
		} else {
			a.exec("TRUNCATE TABLE " + schema + ".cp_target")
			a.exec("ALTER TABLE " + schema + ".cp_stage SWITCH TO " + schema + ".cp_target")
		}
		a.exec("UPDATE " + schema + ".cp_state SET watermark = 100000, updated_at = SYSUTCDATETIME() WHERE pipeline = 'p1'")
		a.exec("INSERT INTO " + schema + ".cp_state VALUES ('p2', 7, SYSUTCDATETIME())")
		showSwap(a, "seen by A inside its transaction")
		a.q(end)
		showSwap(obs, "seen by another connection after "+end)
		obs.scan("SELECT COUNT(*) AS stage_rows FROM " + schema + ".cp_stage")
		locks(obs)
		say("-- B through the catalog, no cache invalidation:")
		b.q("SELECT COUNT(*) AS n, MIN(label) AS min_label FROM ms." + schema + ".cp_target")
	}
	cleanupSwap(obs)
}

// ---------------------------------------------------------------------------
// Item 6: failures inside the transaction.

func failScenario(db *sql.DB) {
	a, b, obs := conn(db, "A"), conn(db, "B"), conn(db, "obs")
	drop(obs, "cp_state")
	obs.exec("CREATE TABLE " + schema + ".cp_state (pipeline varchar(100) NOT NULL PRIMARY KEY, watermark bigint NOT NULL)")
	obs.exec("INSERT INTO " + schema + ".cp_state VALUES ('p1', 0)")

	cases := []struct{ name, stmt string }{
		{"constraint violation (duplicate key) via mssql_exec", "SELECT mssql_exec('ms', 'INSERT INTO " + schema + ".cp_state VALUES (''p1'', 5)')"},
		{"syntax error via mssql_exec", "SELECT mssql_exec('ms', 'SELEC 1 FROMM nowhere')"},
		{"severity-16 THROW via mssql_exec", "SELECT mssql_exec('ms', 'THROW 50002, N''scoot test throw'', 1')"},
		{"RAISERROR severity 16 via mssql_exec", "SELECT mssql_exec('ms', 'RAISERROR(N''scoot raiserror %d'', 16, 1, 7)')"},
		{"THROW with SET XACT_ABORT ON in the batch", "SELECT mssql_exec('ms', 'SET XACT_ABORT ON; THROW 50003, N''scoot xact_abort throw'', 1')"},
		{"conversion error via mssql_scan", "SELECT * FROM mssql_scan('ms', 'SELECT CAST(''abc'' AS int) AS x')"},
		{"constraint violation via catalog INSERT", "INSERT INTO ms." + schema + ".cp_state VALUES ('p1', 5)"},
		{"pure DuckDB error (no SQL Server involved)", "SELECT error('duckdb-side failure')"},
		{"DuckDB parser error", "SELEC 1"},
		{"mssql_exec exceeding mssql_query_timeout (set to 3 s)", "SELECT mssql_exec('ms', 'WAITFOR DELAY ''00:00:08''')"},
	}
	for _, tc := range cases {
		head("6. " + tc.name)
		a.q("BEGIN")
		a.exec(acquireThrow("Transaction", 0))
		a.exec("UPDATE " + schema + ".cp_state SET watermark = watermark + 100 WHERE pipeline = 'p1'")
		spid := a.spid()
		if strings.Contains(tc.name, "timeout") {
			a.q("SET mssql_query_timeout = 3")
		}
		say("-- the failing statement:")
		a.q(tc.stmt)
		a.q("SET mssql_query_timeout = 30")
		say("-- server side, seen from outside (A's spid %d):", spid)
		session(obs, spid)
		locks(obs)
		say("-- can A carry on?")
		tranState(a)
		a.exec("UPDATE " + schema + ".cp_state SET watermark = watermark + 1 WHERE pipeline = 'p1'")
		say("-- A tries COMMIT:")
		if _, err := a.q("COMMIT"); err != nil {
			a.q("ROLLBACK")
		}
		session(obs, spid)
		locks(obs)
		obs.scan("SELECT pipeline, watermark FROM " + schema + ".cp_state")
		obs.exec("UPDATE " + schema + ".cp_state SET watermark = 0 WHERE pipeline = 'p1'")
	}

	head("6. a failed statement on B while A is in a transaction")
	a.q("BEGIN")
	a.exec(acquireThrow("Transaction", 0))
	a.exec("UPDATE " + schema + ".cp_state SET watermark = 555 WHERE pipeline = 'p1'")
	b.exec("THROW 50004, N'B autocommit failure', 1")
	b.q("BEGIN")
	b.exec("SELEC nonsense")
	b.q("ROLLBACK")
	b.q("SELECT error('B duckdb failure')")
	tranState(a)
	a.scan("SELECT watermark FROM " + schema + ".cp_state WHERE pipeline = 'p1'")
	a.q("COMMIT")
	obs.scan("SELECT pipeline, watermark FROM " + schema + ".cp_state")
	drop(obs, "cp_state")
}

// ---------------------------------------------------------------------------
// Item 7: reading values back, typed, inside the transaction.

func readScenario(db *sql.DB) {
	a, obs := conn(db, "A"), conn(db, "obs")
	drop(obs, "cp_state")
	obs.exec(`CREATE TABLE ` + schema + `.cp_state (pipeline varchar(100) NOT NULL PRIMARY KEY, watermark bigint NOT NULL,
		rows_loaded int NULL, fingerprint binary(8) NULL, ok bit NOT NULL, ratio decimal(9,4) NULL, note nvarchar(200) NULL,
		updated_at datetime2(3) NOT NULL, updated_tz datetimeoffset(3) NULL, run_id uniqueidentifier NULL)`)

	head("7. mssql_scan inside A's transaction sees A's uncommitted writes")
	a.q("BEGIN")
	a.exec(`INSERT INTO ` + schema + `.cp_state VALUES ('p1', 9007199254740993, 1000000, 0x0102030405060708, 1, 0.1250, N'héllo ✓',
		'2026-12-18T01:02:03.456', '2026-12-18T01:02:03.456+10:00', '6F9619FF-8B86-D011-B42D-00C04FC964FF')`)
	rows, err := a.c.QueryContext(ctx, "SELECT * FROM mssql_scan('ms', 'SELECT * FROM "+schema+".cp_state')")
	if err != nil {
		say("scan: %s", describe(err))
	} else {
		cols, _ := rows.Columns()
		types, _ := rows.ColumnTypes()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				say("scan: %s", describe(err))
			}
			for i := range cols {
				say("   %-12s duckdb=%-28s go=%-16T value=%v", cols[i], types[i].DatabaseTypeName(), vals[i], vals[i])
			}
		}
		rows.Close()
	}
	say("-- typed Scan into Go variables:")
	var wm int64
	var ok bool
	var at time.Time
	var note string
	err = a.c.QueryRowContext(ctx, "SELECT watermark, ok, updated_at, note FROM mssql_scan('ms', 'SELECT watermark, ok, updated_at, note FROM "+schema+".cp_state WHERE pipeline = ''p1''')").Scan(&wm, &ok, &at, &note)
	say("   watermark=%d ok=%v updated_at=%s note=%q err=%v", wm, ok, at.Format(time.RFC3339Nano), note, err)
	say("-- the same row through the catalog, inside the transaction:")
	a.q("SELECT pipeline, watermark, ok FROM ms." + schema + ".cp_state")
	say("-- from another connection (autocommit) while A is uncommitted, 5 s timeout:")
	obs.q("SET mssql_query_timeout = 5")
	obs.scan("SELECT COUNT(*) AS n FROM " + schema + ".cp_state")
	obs.scan("SELECT COUNT(*) AS n FROM " + schema + ".cp_state WITH (NOLOCK)")
	obs.q("SET mssql_query_timeout = 30")
	say("-- lock return code read with mssql_scan on A:")
	a.scan(acquireScan("Transaction", 0))
	a.q("ROLLBACK")
	obs.scan("SELECT COUNT(*) AS n_after_rollback FROM " + schema + ".cp_state")
	drop(obs, "cp_state")
}

// ---------------------------------------------------------------------------
// Helpers for the two-process tests.

// hold takes the lock in a transaction and sits on it until killed.
func hold(db *sql.DB, d time.Duration) {
	a := conn(db, "holder")
	a.q("BEGIN")
	if _, err := a.exec(acquireThrow("Transaction", 0)); err != nil {
		os.Exit(3)
	}
	fmt.Printf("HELD pid=%d spid=%d\n", os.Getpid(), a.spid())
	time.Sleep(d)
	a.q("COMMIT")
}

// sessionHold takes a session-owned lock and then leaves the process idle, so
// that a different client (not this process's pool) can look at the server.
// how is "autocommit" or "txn" (taken inside BEGIN ... COMMIT).
func sessionHold(db *sql.DB, how string) {
	a := conn(db, "holder")
	if how == "txn" {
		a.q("BEGIN")
	}
	a.exec(acquireThrow("Session", 0))
	if how == "txn" {
		a.q("COMMIT")
	}
	fmt.Println("HELD")
	time.Sleep(8 * time.Second)
	say("-- this process now runs one more autocommit statement")
	a.scan("SELECT CAST(@@SPID AS int) AS spid")
	fmt.Println("REUSED")
	time.Sleep(8 * time.Second)
}

// txScenario: the same lock taken through database/sql's own Tx, which
// rolls back on Rollback() and when its context is cancelled.
func txScenario(db *sql.DB) {
	obs := conn(db, "obs")
	head("2. database/sql Tx: Rollback()")
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		say("BeginTx: %s", describe(err))
		return
	}
	var n int64
	err = tx.QueryRowContext(ctx, "SELECT mssql_exec('ms', "+lit(acquireThrow("Transaction", 0))+")").Scan(&n)
	say("acquire in Tx -> n=%d err=%v", n, err)
	locks(obs)
	say("tx.Rollback() -> %v", tx.Rollback())
	locks(obs)

	head("2. database/sql Tx: context cancelled without Commit or Rollback")
	cctx, cancel := context.WithCancel(ctx)
	tx, err = db.BeginTx(cctx, nil)
	if err != nil {
		say("BeginTx: %s", describe(err))
		return
	}
	err = tx.QueryRowContext(cctx, "SELECT mssql_exec('ms', "+lit(acquireThrow("Transaction", 0))+")").Scan(&n)
	say("acquire in Tx -> n=%d err=%v", n, err)
	locks(obs)
	cancel()
	time.Sleep(500 * time.Millisecond)
	locks(obs)
	say("tx.Commit() after cancel -> %v", tx.Commit())

	head("2. database/sql Tx: Commit() after a failed statement")
	drop(obs, "cp_counter")
	obs.exec("CREATE TABLE " + schema + ".cp_counter (n int NOT NULL PRIMARY KEY)")
	tx, _ = db.BeginTx(ctx, nil)
	_, err = tx.ExecContext(ctx, "SELECT mssql_exec('ms', 'INSERT INTO "+schema+".cp_counter VALUES (1)')")
	say("insert 1 -> err=%v", err)
	_, err = tx.ExecContext(ctx, "SELECT mssql_exec('ms', 'INSERT INTO "+schema+".cp_counter VALUES (1)')")
	say("insert 1 again -> %v", err)
	say("tx.Commit() -> %v   (nil means Go was told the commit succeeded)", tx.Commit())
	obs.scan("SELECT COUNT(*) AS rows_committed FROM " + schema + ".cp_counter")
	drop(obs, "cp_counter")
}

// try makes one competing acquire from this process, each of the three ways.
func try(db *sql.DB) {
	b, obs := conn(db, "P2"), conn(db, "P2obs")
	locks(obs)
	b.q("BEGIN")
	b.exec(acquireThrow("Transaction", 0))
	b.q("ROLLBACK")
	b.q("BEGIN")
	b.scan(acquireScan("Transaction", 0))
	say("-- wait longer than mssql_query_timeout (set to 5 s) with @LockTimeout = 20 s:")
	b.q("SET mssql_query_timeout = 5")
	b.exec(acquireThrow("Transaction", 20000))
	tranState(b)
	b.q("ROLLBACK")
	b.q("SET mssql_query_timeout = 30")
	b.q("BEGIN")
	say("-- @LockTimeout = 2 s, inside the query timeout:")
	b.exec(acquireThrow("Transaction", 2000))
	b.q("ROLLBACK")
}

// poll reports how long until no application lock is left on the server.
func poll(db *sql.DB) {
	obs := conn(db, "poll")
	obs.quiet = true
	t := time.Now()
	for i := 0; i < 600; i++ {
		if r := locks(obs); len(r) == 0 {
			say("no application lock on the server %s after polling began (%d polls)", time.Since(t).Round(time.Millisecond), i+1)
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	say("lock still held after %s", time.Since(t).Round(time.Second))
}

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		log.Fatal("usage: spike lock|tx|session|sessionhold autocommit|txn|long [seconds]|swap|fail|read|hold [seconds]|try|poll|sql <stmt>...")
	}
	db := open()
	defer db.Close()
	secs := 330
	if len(os.Args) > 2 {
		if n, err := strconv.Atoi(os.Args[2]); err == nil {
			secs = n
		}
	}
	switch os.Args[1] {
	case "lock":
		lockScenario(db)
	case "session":
		sessionScenario(db)
	case "long":
		longScenario(db, time.Duration(secs)*time.Second)
	case "swap":
		swapScenario(db)
	case "fail":
		failScenario(db)
	case "read":
		readScenario(db)
	case "hold":
		hold(db, time.Duration(secs)*time.Second)
	case "sessionhold":
		sessionHold(db, os.Args[2])
	case "tx":
		txScenario(db)
	case "try":
		try(db)
	case "poll":
		poll(db)
	case "sql":
		c := conn(db, "sql")
		for _, q := range os.Args[2:] {
			c.q(q)
		}
	default:
		log.Fatalf("unknown command %q", os.Args[1])
	}
}
