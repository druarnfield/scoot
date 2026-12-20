package main

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// varcharCheck sends the same text through the encoder and through the
// extension into varchar in a Latin1 collation (code page 1252) and into
// nvarchar, and prints what landed as bytes. The last two rows have characters
// code page 1252 lacks.
func varcharCheck(ctx context.Context, duck, ms *sql.DB, host, port, user, password, database string) {
	texts := []string{"plain ascii", "café", "naïve Zoë", "price €5", "Ærøskøbing", "", "日本語 text", "smile 😀 end"}
	const ddl = "(id int NOT NULL, c varchar(40) COLLATE Latin1_General_CI_AS NULL, n nvarchar(40) NULL)"
	exec(ms, "IF SCHEMA_ID('scoot_spike') IS NULL EXEC('CREATE SCHEMA scoot_spike')")
	for _, t := range []string{"scoot_spike.vc_enc", "scoot_spike.vc_ext"} {
		exec(ms, "DROP TABLE IF EXISTS "+t)
		exec(ms, "CREATE TABLE "+t+" "+ddl)
	}
	var values []string
	for i, t := range texts {
		values = append(values, fmt.Sprintf("(%d, '%s', '%s')", i, t, t))
	}
	_, err := duck.Exec("CREATE TABLE vc AS SELECT * FROM (VALUES " + strings.Join(values, ", ") + ", (99, NULL, NULL)) t(id, c, n)")
	check(err)

	table = "scoot_spike.vc_enc"
	encErr := loadEnc(ctx, duck, ms, []string{"id", "c", "n"}, "SELECT id, c, n FROM vc ORDER BY id", true, true)

	var extErr error
	for _, s := range []string{
		"LOAD mssql", "SET GLOBAL mssql_insert_bcp_threshold = 1",
		fmt.Sprintf("CREATE OR REPLACE SECRET ms (TYPE mssql, host '%s', port %s, database '%s', user '%s', password '%s', trust_server_certificate true)", host, port, database, user, strings.ReplaceAll(password, "'", "''")),
		"ATTACH '' AS ms (TYPE mssql, SECRET ms)",
		"INSERT INTO ms.scoot_spike.vc_ext (id, c, n) SELECT id, c, n FROM vc ORDER BY id",
	} {
		if _, err := duck.Exec(s); err != nil {
			extErr = err
			break
		}
	}
	if encErr != nil {
		fmt.Println("encoder error:", encErr)
	}
	if extErr != nil {
		fmt.Println("extension error:", extErr)
	}

	fmt.Println("| sent | path | varchar bytes | varchar reads back as | equals the nvarchar | nvarchar bytes |")
	fmt.Println("|---|---|---|---|---|---|")
	for _, t := range []struct{ name, table string }{{"encoder", "scoot_spike.vc_enc"}, {"extension", "scoot_spike.vc_ext"}} {
		rows, err := ms.Query("SELECT id, ISNULL(CONVERT(varchar(200), CAST(c AS varbinary(100)), 2), 'NULL'), ISNULL(CAST(c AS nvarchar(100)), 'NULL'), CASE WHEN c IS NULL AND n IS NULL THEN 'both NULL' WHEN CAST(c AS nvarchar(100)) = n COLLATE Latin1_General_BIN2 THEN 'yes' ELSE 'NO' END, ISNULL(CONVERT(varchar(400), CAST(n AS varbinary(200)), 2), 'NULL') FROM " + t.table + " ORDER BY id")
		check(err)
		for rows.Next() {
			var id int
			var hex, back, same, nhex string
			check(rows.Scan(&id, &hex, &back, &same, &nhex))
			sent := "NULL"
			if id < len(texts) {
				sent = "`" + texts[id] + "`"
			}
			fmt.Printf("| %s | %s | %s | `%s` | %s | %s |\n", sent, t.name, hex, back, same, nhex)
		}
		check(rows.Err())
		rows.Close()
	}
	var same int
	check(ms.QueryRow(`SELECT COUNT(*) FROM scoot_spike.vc_enc e JOIN scoot_spike.vc_ext x ON x.id = e.id
WHERE (CAST(e.c AS varbinary(100)) = CAST(x.c AS varbinary(100)) OR (e.c IS NULL AND x.c IS NULL))
  AND (CAST(e.n AS varbinary(200)) = CAST(x.n AS varbinary(200)) OR (e.n IS NULL AND x.n IS NULL))`).Scan(&same))
	fmt.Printf("\nrows byte-identical between the encoder and the extension: %d of %d\n", same, len(texts)+1)
	exec(ms, "DROP TABLE IF EXISTS scoot_spike.vc_enc")
	exec(ms, "DROP TABLE IF EXISTS scoot_spike.vc_ext")
}
