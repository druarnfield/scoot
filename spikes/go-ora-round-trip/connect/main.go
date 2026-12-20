// Command connect opens one go-ora v3 connection with the URL options given
// as key=value arguments and reads the server's release. Throwaway, for
// ticket #174: v3 did not connect to the code-page Oracle (release 23).
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	go_ora "github.com/sijms/go-ora/v3"
)

func main() {
	opts := map[string]string{}
	for _, a := range os.Args[1:] {
		k, v, _ := strings.Cut(a, "=")
		opts[k] = v
	}
	port, _ := strconv.Atoi(os.Getenv("SCOOT_TEST_ORACLE_PORT"))
	db, err := sql.Open("oracle", go_ora.BuildUrl(os.Getenv("SCOOT_TEST_ORACLE_HOST"), port, os.Getenv("SCOOT_TEST_ORACLE_SERVICE"),
		os.Getenv("SCOOT_TEST_ORACLE_USER"), os.Getenv("SCOOT_TEST_ORACLE_PASSWORD"), opts))
	if err != nil {
		fmt.Fprintln(os.Stderr, "open:", err)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	start := time.Now()
	var v string
	err = db.QueryRowContext(ctx, "SELECT VERSION_FULL FROM PRODUCT_COMPONENT_VERSION WHERE ROWNUM = 1").Scan(&v)
	fmt.Fprintf(os.Stderr, "options %v: after %s: release %q, error %v\n", opts, time.Since(start).Round(time.Millisecond), v, err)
}
