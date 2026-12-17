// Spike S4 (trimmed): a Go binary embedding DuckDB that loads mssql and
// oracle_scanner from a directory baked into the image, with no network
// install, then moves one row from Oracle to SQL Server.
//
// Usage:
//
//	spike load       load both extensions and report what DuckDB sees
//	spike transfer   load, then Oracle -> DuckDB stage -> SQL Server
//
// Connection details come only from the environment (see README).
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	_ "github.com/duckdb/duckdb-go/v2"
)

var extensions = []string{"mssql", "oracle_scanner"}

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		log.Fatal("usage: spike load|transfer|sql <statement>...")
	}
	ctx := context.Background()

	// sql: run statements on a bare instance and print what comes back.
	// Used to explore how extensions load; nothing is loaded first.
	if os.Args[1] == "sql" {
		db, err := sql.Open("duckdb", "")
		must(err)
		defer db.Close()
		db.SetMaxOpenConns(1)
		for _, q := range os.Args[2:] {
			fmt.Printf("> %s\n", q)
			rows, err := db.QueryContext(ctx, q)
			if err != nil {
				fmt.Printf("  ERROR: %v\n", err)
				continue
			}
			printRows(rows)
		}
		return
	}

	// One connection: ATTACH, secrets and settings are per DuckDB instance,
	// but a single pinned connection keeps the spike free of pool effects.
	db, err := sql.Open("duckdb", "")
	must(err)
	defer db.Close()
	db.SetMaxOpenConns(1)

	t0 := time.Now()
	loadExtensions(ctx, db)
	fmt.Printf("extensions loaded in %s\n", time.Since(t0).Round(time.Millisecond))

	switch os.Args[1] {
	case "load":
	case "transfer":
		transfer(ctx, db)
	default:
		log.Fatalf("unknown command %q", os.Args[1])
	}
}

// loadExtensions loads from SCOOT_EXT_DIR and makes any network install
// impossible rather than merely unneeded.
//
// SCOOT_LOAD=name (default): SCOOT_EXT_DIR is a DuckDB extension directory
// (<dir>/<duckdb version>/<platform>/<name>.duckdb_extension), LOAD by name.
// SCOOT_LOAD=path: SCOOT_EXT_DIR holds flat files, LOAD by full path.
func loadExtensions(ctx context.Context, db *sql.DB) {
	dir := env("SCOOT_EXT_DIR", "/opt/scoot/extensions")
	mode := env("SCOOT_LOAD", "name")

	exec(ctx, db, "SET autoinstall_known_extensions = false")
	exec(ctx, db, "SET autoload_known_extensions = false")
	if mode == "name" {
		exec(ctx, db, "SET extension_directory = '"+dir+"'")
	}

	var version, platform string
	must(db.QueryRowContext(ctx, "SELECT library_version FROM pragma_version()").Scan(&version))
	must(db.QueryRowContext(ctx, "PRAGMA platform").Scan(&platform))
	fmt.Printf("duckdb %s on %s, load mode %q from %s\n", version, platform, mode, dir)

	for _, name := range extensions {
		target := name
		if mode == "path" {
			target = "'" + dir + "/" + name + ".duckdb_extension'"
		}
		exec(ctx, db, "LOAD "+target)
	}

	rows, err := db.QueryContext(ctx, `
		SELECT extension_name, extension_version, install_mode, installed_from, install_path
		FROM duckdb_extensions() WHERE loaded AND extension_name IN ('mssql', 'oracle_scanner')
		ORDER BY 1`)
	must(err)
	defer rows.Close()
	n := 0
	for rows.Next() {
		var name, ver string
		var mode, from, path sql.NullString
		must(rows.Scan(&name, &ver, &mode, &from, &path))
		fmt.Printf("  loaded %-15s %-8s install_mode=%s installed_from=%q path=%s\n",
			name, ver, mode.String, from.String, path.String)
		n++
	}
	must(rows.Err())
	if n != len(extensions) {
		log.Fatalf("expected %d loaded extensions, saw %d", len(extensions), n)
	}
}

func transfer(ctx context.Context, db *sql.DB) {
	oraSchema := env("ORA_SCHEMA", "SCOOT_SPIKE")
	msSchema := env("MSSQL_SCHEMA", "scoot_spike")

	// Oracle: credentials go into a secret, not into SQL text.
	exec(ctx, db, fmt.Sprintf(
		"CREATE SECRET ora (TYPE oracle, DSN %s, USER %s, PASSWORD %s)",
		lit(need("ORA_DSN")), lit(need("ORA_USER")), lit(need("ORA_PASSWORD"))))
	exec(ctx, db, "ATTACH 'ora' AS o (TYPE oracle_scanner)")
	exec(ctx, db, "ATTACH "+lit(need("MSSQL_CONN"))+" AS ms (TYPE mssql)")

	// Fixtures, created through the extensions so the spike needs no other client.
	src := oraSchema + ".S4_SRC"
	dst := msSchema + ".s4_dst"
	// DROP ... IF EXISTS needs Oracle 23ai or later; fine for the dev server.
	oraDDL(ctx, db, "DROP TABLE IF EXISTS "+src+" PURGE")
	oraDDL(ctx, db, "CREATE TABLE "+src+" (ID NUMBER(10) NOT NULL, LABEL VARCHAR2(50), AMOUNT NUMBER(12,2), CREATED DATE)")
	oraExec(ctx, db, "INSERT INTO "+src+" VALUES (42, 'hello from oracle ✓', 1234.56, TIMESTAMP '2026-12-17 10:11:12')")

	msExec(ctx, db, "DROP TABLE IF EXISTS "+dst)
	msExec(ctx, db, "CREATE TABLE "+dst+" (id int NOT NULL PRIMARY KEY, label nvarchar(50) NULL, amount decimal(12,2) NULL, created datetime2(0) NULL)")

	// Stage, don't stream (README 3.3).
	t := time.Now()
	exec(ctx, db, "CREATE TABLE stage AS SELECT ID, LABEL, AMOUNT, CREATED FROM o."+src)
	dump(ctx, db, "staged in duckdb (typeof)", "SELECT ID, LABEL, AMOUNT, CREATED, typeof(ID), typeof(LABEL), typeof(AMOUNT), typeof(CREATED) FROM stage")
	exec(ctx, db, "INSERT INTO ms."+dst+" SELECT * FROM stage")
	fmt.Printf("oracle -> stage -> sql server in %s\n", time.Since(t).Round(time.Millisecond))

	dump(ctx, db, "read back from sql server", "SELECT * FROM ms."+dst)

	var diff int
	must(db.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT count(*) FROM (
			(SELECT * FROM stage EXCEPT SELECT * FROM ms.%[1]s)
			UNION ALL
			(SELECT * FROM ms.%[1]s EXCEPT SELECT * FROM stage))`, dst)).Scan(&diff))
	if diff != 0 {
		log.Fatalf("FAIL: %d rows differ between the stage and SQL Server", diff)
	}
	fmt.Println("OK: the row in SQL Server equals the row read from Oracle")
}

func oraExec(ctx context.Context, db *sql.DB, q string) {
	exec(ctx, db, "CALL oracle_execute('ora', "+lit(q)+")")
}

// oraDDL runs DDL in a PL/SQL block: oracle_execute takes DML only.
func oraDDL(ctx context.Context, db *sql.DB, q string) {
	exec(ctx, db, "CALL oracle_plsql('ora', "+lit("BEGIN EXECUTE IMMEDIATE "+lit(q)+"; END;")+")")
}

func msExec(ctx context.Context, db *sql.DB, q string) {
	exec(ctx, db, "SELECT mssql_exec('ms', "+lit(q)+")")
}

func dump(ctx context.Context, db *sql.DB, title, q string) {
	rows, err := db.QueryContext(ctx, q)
	must(err)
	fmt.Printf("%s:\n", title)
	printRows(rows)
}

func printRows(rows *sql.Rows) {
	defer rows.Close()
	cols, _ := rows.Columns()
	fmt.Printf("  %s\n", strings.Join(cols, " | "))
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		must(rows.Scan(ptrs...))
		parts := make([]string, len(vals))
		for i, v := range vals {
			parts[i] = fmt.Sprintf("%v (%T)", v, v)
		}
		fmt.Printf("  %s\n", strings.Join(parts, " | "))
	}
	must(rows.Err())
}

func exec(ctx context.Context, db *sql.DB, q string) {
	if os.Getenv("SPIKE_TIMINGS") != "" {
		// A label only, never the statement: it may carry a connection string.
		label := strings.Fields(q)[0]
		if i := strings.IndexAny(q, "(',"); label != "ATTACH" && i > 0 {
			label = strings.TrimSpace(q[:i])
		}
		defer func(t time.Time) {
			fmt.Printf("  [%7s] %s\n", time.Since(t).Round(time.Millisecond), label)
		}(time.Now())
	}
	if _, err := db.ExecContext(ctx, q); err != nil {
		// Never echo the statement: it may carry a connection string.
		log.Fatalf("FAIL: %s...: %v", strings.SplitN(q, " ", 3)[0], err)
	}
}

func lit(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func need(k string) string {
	v := os.Getenv(k)
	if v == "" {
		log.Fatalf("%s is not set", k)
	}
	return v
}

func must(err error) {
	if err != nil {
		log.Fatalf("FAIL: %v", err)
	}
}
