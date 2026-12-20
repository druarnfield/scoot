// Package probe is the part of the 19c connection probe shared by its v2 and
// v3 commands. Throwaway, for ticket #177. It prints no host, service or user
// name, so its output can be pasted anywhere.
package probe

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

// Env reads where to connect from the PROBE_ORACLE_* variables and the URL
// options from key=value arguments.
func Env() (host string, port int, service, user, password string, opts map[string]string) {
	opts = map[string]string{}
	for _, a := range os.Args[1:] {
		k, v, _ := strings.Cut(a, "=")
		opts[k] = v
	}
	port, _ = strconv.Atoi(os.Getenv("PROBE_ORACLE_PORT"))
	if port == 0 {
		port = 1521
	}
	for _, n := range []string{"PROBE_ORACLE_HOST", "PROBE_ORACLE_SERVICE", "PROBE_ORACLE_USER", "PROBE_ORACLE_PASSWORD"} {
		if os.Getenv(n) == "" {
			fmt.Fprintln(os.Stderr, "set", n)
			os.Exit(2)
		}
	}
	return os.Getenv("PROBE_ORACLE_HOST"), port, os.Getenv("PROBE_ORACLE_SERVICE"),
		os.Getenv("PROBE_ORACLE_USER"), os.Getenv("PROBE_ORACLE_PASSWORD"), opts
}

// Run opens two connections one after the other, as a pool would, and on each
// reads the server's release, what the network layer negotiated, and one row.
// It only reads. It exits 1 if either connection fails.
func Run(db *sql.DB, modulePath string, opts map[string]string) {
	version := "unknown"
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, d := range bi.Deps {
			if d.Path == modulePath {
				version = d.Version
			}
		}
	}
	fmt.Printf("driver %s %s, options %v\n", modulePath, version, opts)
	failed := false
	for i := 1; i <= 2; i++ {
		if !one(db, i) {
			failed = true
		}
	}
	if failed {
		fmt.Println("RESULT: FAILED")
		os.Exit(1)
	}
	fmt.Println("RESULT: CONNECTED")
}

func one(db *sql.DB, i int) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	start := time.Now()
	conn, err := db.Conn(ctx)
	if err != nil {
		fmt.Printf("connection %d: FAILED after %s: %v\n", i, time.Since(start).Round(time.Millisecond), err)
		return false
	}
	// Discard it on the way out, so the second pass opens a new physical connection.
	defer func() { conn.Raw(func(any) error { return driver.ErrBadConn }); conn.Close() }()
	fmt.Printf("connection %d: open after %s\n", i, time.Since(start).Round(time.Millisecond))

	ok := true
	var s string
	if err := conn.QueryRowContext(ctx, "SELECT VERSION_FULL FROM PRODUCT_COMPONENT_VERSION WHERE ROWNUM = 1").Scan(&s); err != nil {
		fmt.Printf("  release: error %v\n", err)
		ok = false
	} else {
		fmt.Printf("  release: %s\n", s)
	}
	// Needs SELECT on V$SESSION_CONNECT_INFO; an account without it gets
	// ORA-00942 here, which is not a failure of the driver.
	rows, err := conn.QueryContext(ctx, "SELECT NETWORK_SERVICE_BANNER FROM V$SESSION_CONNECT_INFO WHERE SID = SYS_CONTEXT('USERENV', 'SID')")
	if err != nil {
		fmt.Printf("  network banners: not readable (%v)\n", err)
	} else {
		for rows.Next() {
			var b sql.NullString
			if err := rows.Scan(&b); err == nil && b.Valid {
				fmt.Printf("  network banner: %s\n", b.String)
			}
		}
		if err := rows.Err(); err != nil {
			fmt.Printf("  network banners: error %v\n", err)
		}
		rows.Close()
	}
	if err := conn.QueryRowContext(ctx, "SELECT TO_CHAR(SYSTIMESTAMP, 'TZH:TZM') || ' ' || DBTIMEZONE || ' ' || SESSIONTIMEZONE FROM DUAL").Scan(&s); err != nil {
		fmt.Printf("  server clock offset, DBTIMEZONE, session time zone: error %v\n", err)
		ok = false
	} else {
		fmt.Printf("  server clock offset, DBTIMEZONE, session time zone: %s\n", s)
	}
	// More than one instance means a cluster (RAC); a container id above 1 a
	// pluggable database. Both bear on go-ora issues 635 and 724.
	if err := conn.QueryRowContext(ctx, "SELECT SYS_CONTEXT('USERENV', 'CON_ID') FROM DUAL").Scan(&s); err != nil {
		fmt.Printf("  container id: error %v\n", err)
	} else {
		fmt.Printf("  container id: %s\n", s)
	}
	var instances int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM GV$INSTANCE").Scan(&instances); err != nil {
		fmt.Printf("  instances: not readable (%v)\n", err)
	} else {
		fmt.Printf("  instances: %d\n", instances)
	}
	// 2,000 rows of 100 characters: enough to cross several network packets.
	var n, total int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*), SUM(LENGTH(S)) FROM (SELECT RPAD('x', 100, 'x') S FROM DUAL CONNECT BY LEVEL <= 2000)").Scan(&n, &total); err != nil {
		fmt.Printf("  aggregate: error %v\n", err)
		ok = false
	}
	rows, err = conn.QueryContext(ctx, "SELECT LEVEL, RPAD('x', 100, 'x') FROM DUAL CONNECT BY LEVEL <= 2000")
	if err != nil {
		fmt.Printf("  rows: error %v\n", err)
		return false
	}
	defer rows.Close()
	got := 0
	for rows.Next() {
		var l int
		if err := rows.Scan(&l, &s); err != nil || len(s) != 100 {
			fmt.Printf("  rows: bad row %d: %v\n", got+1, err)
			return false
		}
		got++
	}
	if err := rows.Err(); err != nil || got != 2000 {
		fmt.Printf("  rows: read %d of 2000, error %v\n", got, err)
		return false
	}
	fmt.Printf("  rows: read %d of 2000\n", got)
	return ok
}
