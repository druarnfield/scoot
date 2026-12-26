// Command httpfs is a separate DuckDB, not scoot's: it installs httpfs into
// a scratch extension directory and reads Parquet and CSV from a local HTTP
// server that logs every request's Range header and bytes sent.
package main

import (
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"os"
	"sync"

	_ "github.com/duckdb/duckdb-go/v2"
)

type counter struct {
	http.ResponseWriter
	n int
}

func (c *counter) Write(b []byte) (int, error) { n, err := c.ResponseWriter.Write(b); c.n += n; return n, err }

var (
	mu    sync.Mutex
	reqs  int
	bytes int
	log   []string
)

func main() {
	dir, extDir := os.Args[1], os.Args[2]
	fs := http.FileServer(http.Dir(dir))
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := &counter{ResponseWriter: w}
		fs.ServeHTTP(c, r)
		mu.Lock()
		reqs++
		bytes += c.n
		log = append(log, fmt.Sprintf("%s %s Range=%q sent=%d", r.Method, r.URL.Path, r.Header.Get("Range"), c.n))
		mu.Unlock()
	}))
	base := "http://" + ln.Addr().String() + "/"
	db, err := sql.Open("duckdb", "")
	if err != nil {
		panic(err)
	}
	db.SetMaxOpenConns(1)
	for _, q := range []string{"SET extension_directory = '" + extDir + "'", "INSTALL httpfs", "LOAD httpfs"} {
		if _, err := db.Exec(q); err != nil {
			panic(fmt.Sprint(q, ": ", err))
		}
	}
	st, _ := os.Stat(dir + "/big.parquet")
	fmt.Println("big.parquet size", st.Size())
	run := func(label, q string) {
		mu.Lock()
		reqs, bytes, log = 0, 0, nil
		mu.Unlock()
		var out string
		err := db.QueryRow(q).Scan(&out)
		mu.Lock()
		fmt.Printf("\n=== %s\n%s\nresult=%s err=%v\nrequests=%d bytes=%d\n", label, q, out, err, reqs, bytes)
		for _, l := range log {
			fmt.Println("  ", l)
		}
		mu.Unlock()
	}
	run("parquet count(*)", "SELECT count(*)::VARCHAR FROM read_parquet('"+base+"big.parquet')")
	run("parquet one column", "SELECT sum(amount)::VARCHAR FROM read_parquet('"+base+"big.parquet')")
	run("parquet filtered", "SELECT count(*)::VARCHAR FROM read_parquet('"+base+"big.parquet') WHERE id BETWEEN 100 AND 200")
	run("parquet all", "SELECT count(name)::VARCHAR FROM (SELECT * FROM read_parquet('"+base+"big.parquet'))")
	run("csv", "SELECT count(*)::VARCHAR FROM read_csv('"+base+"big.csv')")
	run("glob over http", "SELECT count(*)::VARCHAR FROM read_csv('"+base+"m*.csv')")
	var v string
	db.QueryRow("SELECT extension_version FROM duckdb_extensions() WHERE extension_name='httpfs'").Scan(&v)
	fmt.Println("httpfs version", v)
}
