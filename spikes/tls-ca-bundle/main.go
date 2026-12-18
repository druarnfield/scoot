// Spike: does the mssql extension verify a SQL Server certificate?
//
// probe loads mssql from the directory baked into the image, attaches the
// server named by PROBE_CONN (an ADO.NET-style connection string) and reads
// one row through it. It prints one line: "OK <server version>" or
// "FAIL <error text>", and exits 0 or 1. The password is never printed.
//
// With PROBE_SECRET=1 the same details are given as a CREATE SECRET built
// from PROBE_HOST, PROBE_PORT, PROBE_USER, PROBE_PASSWORD and, when set,
// PROBE_TRUST and PROBE_CERT_HOST, to check the secret spelling of the two
// certificate options.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/duckdb/duckdb-go/v2"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	db, err := sql.Open("duckdb", "")
	check(err)
	defer db.Close()
	db.SetMaxOpenConns(1)

	for _, q := range []string{
		"SET autoinstall_known_extensions = false",
		"SET autoload_known_extensions = false",
		"SET extension_directory = '/opt/scoot/extensions'",
		"LOAD mssql",
	} {
		_, err := db.ExecContext(ctx, q)
		check(err)
	}

	attach := "ATTACH " + lit(os.Getenv("PROBE_CONN")) + " AS ms (TYPE mssql)"
	if os.Getenv("PROBE_SECRET") == "1" {
		secret := fmt.Sprintf("CREATE SECRET s (TYPE mssql, host %s, port %s, database 'master', user %s, password %s",
			lit(os.Getenv("PROBE_HOST")), os.Getenv("PROBE_PORT"), lit(os.Getenv("PROBE_USER")), lit(os.Getenv("PROBE_PASSWORD")))
		if v := os.Getenv("PROBE_TRUST"); v != "" {
			secret += ", trust_server_certificate " + v
		}
		if v := os.Getenv("PROBE_CERT_HOST"); v != "" {
			secret += ", host_name_in_certificate " + lit(v)
		}
		_, err := db.ExecContext(ctx, secret+")")
		check(err)
		attach = "ATTACH '' AS ms (TYPE mssql, SECRET s)"
	}
	_, err = db.ExecContext(ctx, attach)
	check(err)

	var version string
	check(db.QueryRowContext(ctx,
		"SELECT v FROM mssql_scan('ms', 'SELECT CAST(SERVERPROPERTY(''ProductVersion'') AS varchar(40)) AS v')").Scan(&version))
	fmt.Println("OK", version)
}

func check(err error) {
	if err == nil {
		return
	}
	msg := strings.Join(strings.Fields(err.Error()), " ")
	for _, secret := range []string{os.Getenv("PROBE_PASSWORD"), os.Getenv("PROBE_CONN")} {
		if secret != "" {
			msg = strings.ReplaceAll(msg, secret, "<redacted>")
		}
	}
	fmt.Println("FAIL", msg)
	os.Exit(1)
}

func lit(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
