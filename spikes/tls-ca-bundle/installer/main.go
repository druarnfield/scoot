// Build-time only: installs the pinned community extensions into a DuckDB
// extension directory using the same embedded DuckDB the runtime binary has.
// INSTALL (not a plain download) is what makes them loadable later: it writes
// the .info sidecar recording the community repository as the origin, and
// DuckDB v2.0.1 refuses a community-signed file without it (see README).
//
// Usage: installer <extension directory> <name>...
package main

import (
	"database/sql"
	"log"
	"os"

	_ "github.com/duckdb/duckdb-go/v2"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) < 3 {
		log.Fatal("usage: installer <extension directory> <name>...")
	}
	db, err := sql.Open("duckdb", "")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	stmts := []string{"SET extension_directory = '" + os.Args[1] + "'"}
	for _, name := range os.Args[2:] {
		stmts = append(stmts, "INSTALL "+name+" FROM community")
	}
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			log.Fatalf("%s: %v", q, err)
		}
		log.Print(q)
	}
}
