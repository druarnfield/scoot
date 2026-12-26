// Command loadpath is a separate DuckDB, not scoot's: it tries to load an
// httpfs file that INSTALL wrote, by path and from a copied directory.
package main

import (
	"database/sql"
	"fmt"
	"os"

	_ "github.com/duckdb/duckdb-go/v2"
)

func try(label string, qs ...string) {
	db, _ := sql.Open("duckdb", "")
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, q := range qs {
		if _, err := db.Exec(q); err != nil {
			fmt.Printf("%s: %s: ERROR %v\n", label, q, err)
			return
		}
	}
	fmt.Printf("%s: ok\n", label)
}

func main() {
	installed, copied := os.Args[1], os.Args[2]
	off := []string{"SET autoinstall_known_extensions=false", "SET autoload_known_extensions=false"}
	try("by name from the directory INSTALL wrote", append(off, "SET extension_directory='"+installed+"'", "LOAD httpfs")...)
	try("by path", append(off, "LOAD '"+installed+"/v2.0.1/linux_amd64/httpfs.duckdb_extension'")...)
	try("by name from a copied directory", append(off, "SET extension_directory='"+copied+"'", "LOAD httpfs")...)
	try("by path, file without its .info", append(off, "LOAD '"+copied+"/bare/httpfs.duckdb_extension'")...)
}
