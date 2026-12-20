// Command v2 is the 19c connection probe on go-ora v2. See ../README.md.
package main

import (
	"database/sql"
	"fmt"
	"os"

	go_ora "github.com/sijms/go-ora/v2"

	"scoot-probe/probe"
)

func main() {
	host, port, service, user, password, opts := probe.Env()
	db, err := sql.Open("oracle", go_ora.BuildUrl(host, port, service, user, password, opts))
	if err != nil {
		fmt.Println("open:", err)
		os.Exit(1)
	}
	defer db.Close()
	probe.Run(db, "github.com/sijms/go-ora/v2", opts)
}
