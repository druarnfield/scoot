// Check for issue #160, asked for by the bulk copy research (#154): does
// non-ASCII text land garbled when go-mssqldb's bulk copy writes it to a
// varchar column in a Latin1 collation? The same rows go through the mssql
// extension's bulk path into a second table, and both are read back as bytes.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"

	_ "github.com/duckdb/duckdb-go/v2"
	mssql "github.com/microsoft/go-mssqldb"
)

func main() {
	host, port := os.Getenv("SCOOT_TEST_MSSQL_HOST"), os.Getenv("SCOOT_TEST_MSSQL_PORT")
	user, password := os.Getenv("SCOOT_TEST_MSSQL_USER"), os.Getenv("SCOOT_TEST_MSSQL_PASSWORD")
	ctx := context.Background()
	q := url.Values{"database": {"scoot_bulkwrite"}, "encrypt": {"true"}, "TrustServerCertificate": {"true"}}
	ms, err := sql.Open("sqlserver", (&url.URL{Scheme: "sqlserver", User: url.UserPassword(user, password), Host: host + ":" + port, RawQuery: q.Encode()}).String())
	check(err)
	texts := []string{"plain ascii", "café", "naïve Zoë", "price €5", "Ærøskøbing"}
	const ddl = "(id int NOT NULL, c varchar(40) COLLATE Latin1_General_CI_AS NULL, n nvarchar(40) NULL)"
	for _, t := range []string{"scoot_spike.vc_go", "scoot_spike.vc_ext"} {
		must(ms, "DROP TABLE IF EXISTS "+t)
		must(ms, "CREATE TABLE "+t+" "+ddl)
	}

	// go-mssqldb bulk copy.
	conn, err := ms.Conn(ctx)
	check(err)
	check(conn.Raw(func(dc any) error {
		bulk := dc.(*mssql.Conn).CreateBulkContext(ctx, "scoot_spike.vc_go", []string{"id", "c", "n"})
		bulk.Options.Tablock = true
		for i, t := range texts {
			if err := bulk.AddRow([]any{i, t, t}); err != nil {
				return err
			}
		}
		_, err := bulk.Done()
		return err
	}))
	conn.Close()

	// The extension's bulk path, set up as scoot sets it up.
	duck, err := sql.Open("duckdb", "")
	check(err)
	var values []string
	for i, t := range texts {
		values = append(values, fmt.Sprintf("(%d, '%s', '%s')", i, t, t))
	}
	for _, s := range []string{
		"LOAD mssql", "SET GLOBAL mssql_insert_bcp_threshold = 1",
		fmt.Sprintf("CREATE SECRET ms (TYPE mssql, host '%s', port %s, database 'scoot_bulkwrite', user '%s', password '%s', trust_server_certificate true)", host, port, user, strings.ReplaceAll(password, "'", "''")),
		"ATTACH '' AS ms (TYPE mssql, SECRET ms)",
		"INSERT INTO ms.scoot_spike.vc_ext (id, c, n) VALUES " + strings.Join(values, ", "),
	} {
		_, err := duck.Exec(s)
		check(err)
	}

	fmt.Println("| sent | path | varchar bytes | varchar reads back as | equals the nvarchar |")
	fmt.Println("|---|---|---|---|---|")
	for _, t := range []struct{ name, table string }{{"go-mssqldb", "scoot_spike.vc_go"}, {"extension", "scoot_spike.vc_ext"}} {
		rows, err := ms.Query("SELECT id, CONVERT(varchar(100), CAST(c AS varbinary(100)), 2), CAST(c AS nvarchar(100)), CASE WHEN CAST(c AS nvarchar(100)) = n COLLATE Latin1_General_BIN2 THEN 'yes' ELSE 'NO' END FROM " + t.table + " ORDER BY id")
		check(err)
		for rows.Next() {
			var id int
			var hex, back, same string
			check(rows.Scan(&id, &hex, &back, &same))
			fmt.Printf("| %s | %s | %s | %s | %s |\n", texts[id], t.name, hex, back, same)
		}
		check(rows.Err())
		rows.Close()
		must(ms, "DROP TABLE "+t.table)
	}
}

func must(db *sql.DB, q string) {
	_, err := db.Exec(q)
	check(err)
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
