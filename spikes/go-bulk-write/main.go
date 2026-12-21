// Prototype for issue #160: a bulk write in Go against the mssql extension's.
//
// Throwaway. One run generates a staged table in an in-memory DuckDB, makes an
// empty typed table on a SQL Server, loads it by one path over N connections,
// and prints one JSON line: seconds, rows a second, CPU and memory of this
// process, log bytes the server wrote, and a checksum of what landed.
//
//	go run . -shape fact -target heap -path go -read raw -conns 8
//	GODEBUG=asyncpreemptoff=1 go run . -shape fact -target heap -path ext -conns 8
//
// The server is named by SCOOT_TEST_MSSQL_HOST, _PORT, _USER and _PASSWORD.
package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net/url"
	"os"
	"runtime"
	"runtime/pprof"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/duckdb/duckdb-go/v2"
	"github.com/duckdb/duckdb-go/v2/mapping"
	mssql "github.com/microsoft/go-mssqldb"
)

// shape is one staged table and the typed SQL Server table it loads.
type shape struct {
	rows   int64
	stage  string // CREATE TABLE stage AS ..., one ? for the row count
	ddl    string // the target's columns
	key    string // the column a clustered primary key goes on
	index  string // the column a nonclustered index goes on
	column []string
}

var shapes = map[string]shape{
	// The 5,000,000-row, 10-column fact table of the parallel-writes spike:
	// integers, decimals, one timestamp, every column NOT NULL, no strings.
	"fact": {
		rows: 5_000_000,
		stage: `CREATE TABLE stage AS
WITH base AS (
  SELECT i AS sale_id, hash(i) AS h1, hash(i + 1000000007) AS h2, hash(i + 2000000011) AS h3
  FROM range(1, ? + 1) AS t(i)
),
shaped AS (
  SELECT
    CAST(sale_id AS BIGINT) AS sale_id,
    DATE '2023-01-01' + CAST(h1 % 1096 AS INTEGER)            AS d,
    CAST(1 + h2 % 50000 AS INTEGER)                           AS customer_key,
    CAST(1 + h3 % 2000 AS INTEGER)                            AS product_key,
    CAST(1 + (h1 >> 20) % 200 AS INTEGER)                     AS store_key,
    CAST(1 + (h2 >> 20) % 12 AS INTEGER)                      AS quantity,
    CAST(1 + ((h3 >> 20) % 49900) / 100.0 AS DECIMAL(12, 2))  AS unit_price,
    CAST(((h1 >> 40) % 30) / 100.0 AS DECIMAL(5, 4))          AS discount,
    CAST((h2 >> 30) % 86400 AS BIGINT)                        AS sec_of_day
  FROM base
)
SELECT
  sale_id,
  CAST(strftime(d, '%Y%m%d') AS INTEGER)                         AS date_key,
  customer_key, product_key, store_key, quantity, unit_price, discount,
  CAST(quantity * unit_price * (1 - discount) AS DECIMAL(18, 4)) AS net_amount,
  CAST(d AS TIMESTAMP) + to_seconds(sec_of_day)                  AS sold_at
FROM shaped`,
		ddl: `sale_id bigint NOT NULL, date_key int NOT NULL, customer_key int NOT NULL,
  product_key int NOT NULL, store_key int NOT NULL, quantity int NOT NULL,
  unit_price decimal(12,2) NOT NULL, discount decimal(5,4) NOT NULL,
  net_amount decimal(18,4) NOT NULL, sold_at datetime2(0) NOT NULL`,
		key: "sale_id", index: "date_key",
		column: []string{"sale_id", "date_key", "customer_key", "product_key", "store_key", "quantity", "unit_price", "discount", "net_amount", "sold_at"},
	},
	// The 30-column table of the rows-out-of-duckdb spike: strings, floats,
	// integers, decimals, timestamps, a blob, about 5% NULL in every column
	// but id. Not one of the parallel-writes shapes; added because that spike
	// left strings and wider tables unmeasured.
	"wide": {
		rows: 2_000_000,
		stage: `CREATE TABLE stage AS
SELECT
  i AS id,
  CASE WHEN hash(i,1) % 20 = 0 THEN NULL ELSE 'pool_' || (hash(i,2) % 50)::VARCHAR END AS v0,
  CASE WHEN hash(i,3) % 20 = 0 THEN NULL ELSE 'k' || (hash(i,4) % 7)::VARCHAR END AS v1,
  CASE WHEN hash(i,5) % 20 = 0 THEN NULL ELSE 'category_' || (hash(i,6) % 300)::VARCHAR END AS v2,
  CASE WHEN hash(i,7) % 20 = 0 THEN NULL ELSE 'AB' || (hash(i,8) % 10)::VARCHAR END AS v3,
  CASE WHEN hash(i,9) % 20 = 0 THEN NULL ELSE 'customer number ' || (i % 100000)::VARCHAR END AS v4,
  CASE WHEN hash(i,10) % 20 = 0 THEN NULL ELSE 'unique-' || i::VARCHAR || '-' || md5(i::VARCHAR) END AS v5,
  CASE WHEN hash(i,11) % 20 = 0 THEN NULL ELSE repeat('x', (hash(i,12) % 60)::INT) END AS v6,
  CASE WHEN hash(i,13) % 20 = 0 THEN NULL ELSE md5((i*7)::VARCHAR) END AS v7,
  CASE WHEN hash(i,14) % 20 = 0 THEN NULL ELSE (hash(i,15) % 1000000)::DOUBLE / 7 END AS f0,
  CASE WHEN hash(i,16) % 20 = 0 THEN NULL ELSE (hash(i,17) % 1000)::DOUBLE END AS f1,
  CASE WHEN hash(i,18) % 20 = 0 THEN NULL ELSE i::DOUBLE * 1.5 END AS f2,
  CASE WHEN hash(i,19) % 20 = 0 THEN NULL ELSE -(hash(i,20) % 99999)::DOUBLE / 3 END AS f3,
  CASE WHEN hash(i,21) % 20 = 0 THEN NULL ELSE (hash(i,22) % 1000)::DOUBLE / 1000 END AS f4,
  CASE WHEN hash(i,23) % 20 = 0 THEN NULL ELSE (hash(i,24) % 1000000000000)::BIGINT END AS i0,
  CASE WHEN hash(i,25) % 20 = 0 THEN NULL ELSE i * 3 END AS i1,
  CASE WHEN hash(i,26) % 20 = 0 THEN NULL ELSE (hash(i,27) % 100)::BIGINT END AS i2,
  CASE WHEN hash(i,28) % 20 = 0 THEN NULL ELSE -i END AS i3,
  CASE WHEN hash(i,29) % 20 = 0 THEN NULL ELSE (hash(i,30) % 100000)::INTEGER END AS n0,
  CASE WHEN hash(i,31) % 20 = 0 THEN NULL ELSE (i % 1000)::INTEGER END AS n1,
  CASE WHEN hash(i,32) % 20 = 0 THEN NULL ELSE (hash(i,33) % 30000)::SMALLINT END AS s0,
  CASE WHEN hash(i,34) % 20 = 0 THEN NULL ELSE ((hash(i,35) % 100000000) / 100)::DECIMAL(18,4) END AS d0,
  CASE WHEN hash(i,36) % 20 = 0 THEN NULL ELSE (i / 4)::DECIMAL(18,4) END AS d1,
  CASE WHEN hash(i,37) % 20 = 0 THEN NULL ELSE ((hash(i,38) % 1000000000) / 3)::DECIMAL(38,10) END AS d2,
  CASE WHEN hash(i,39) % 20 = 0 THEN NULL ELSE (i::HUGEINT * 1000000007)::DECIMAL(38,0) END AS h0,
  CASE WHEN hash(i,40) % 20 = 0 THEN NULL ELSE TIMESTAMP '2020-01-01' + to_microseconds((hash(i,41) % 100000000000000)::BIGINT) END AS t0,
  CASE WHEN hash(i,42) % 20 = 0 THEN NULL ELSE TIMESTAMP '2024-06-01 12:00:00' + to_seconds(i) END AS t1,
  CASE WHEN hash(i,43) % 20 = 0 THEN NULL ELSE DATE '2000-01-01' + (hash(i,44) % 10000)::INT END AS dt0,
  CASE WHEN hash(i,45) % 20 = 0 THEN NULL ELSE hash(i,46) % 2 = 0 END AS b0,
  CASE WHEN hash(i,47) % 20 = 0 THEN NULL ELSE ('blob' || (i % 997)::VARCHAR)::BLOB END AS bl0
FROM range(?) t(i)`,
		ddl: `id bigint NOT NULL,
  v0 nvarchar(100) NULL, v1 nvarchar(100) NULL, v2 nvarchar(100) NULL, v3 nvarchar(100) NULL,
  v4 nvarchar(100) NULL, v5 nvarchar(100) NULL, v6 nvarchar(100) NULL, v7 nvarchar(100) NULL,
  f0 float NULL, f1 float NULL, f2 float NULL, f3 float NULL, f4 float NULL,
  i0 bigint NULL, i1 bigint NULL, i2 bigint NULL, i3 bigint NULL,
  n0 int NULL, n1 int NULL, s0 smallint NULL,
  d0 decimal(18,4) NULL, d1 decimal(18,4) NULL, d2 decimal(38,10) NULL, h0 decimal(38,0) NULL,
  t0 datetime2(6) NULL, t1 datetime2(0) NULL, dt0 date NULL, b0 bit NULL, bl0 varbinary(50) NULL`,
		key: "id", index: "n1",
		column: []string{"id", "v0", "v1", "v2", "v3", "v4", "v5", "v6", "v7", "f0", "f1", "f2", "f3", "f4", "i0", "i1", "i2", "i3", "n0", "n1", "s0", "d0", "d1", "d2", "h0", "t0", "t1", "dt0", "b0", "bl0"},
	},
	// Added for issue #172: text with characters outside ASCII, six columns of
	// it into varchar in a Latin1 collation (code page 1252, not UTF-8) and
	// two into nvarchar, about 5% NULL. Every character is one code page 1252
	// has. go-mssqldb's own bulk copy garbles this shape, so only the
	// extension and the encoder load it.
	"text": {
		rows: 2_000_000,
		stage: `CREATE TABLE stage AS
SELECT
  i AS id,
  CASE WHEN hash(i,1) % 20 = 0 THEN NULL ELSE 'café nº ' || (hash(i,2) % 5000)::VARCHAR END AS c0,
  CASE WHEN hash(i,3) % 20 = 0 THEN NULL ELSE 'Ærøskøbing ' || (i % 100000)::VARCHAR END AS c1,
  CASE WHEN hash(i,5) % 20 = 0 THEN NULL ELSE 'price €' || (hash(i,6) % 100000)::VARCHAR || ',50' END AS c2,
  CASE WHEN hash(i,7) % 20 = 0 THEN NULL ELSE 'plain ascii ' || (hash(i,8) % 1000)::VARCHAR END AS c3,
  CASE WHEN hash(i,9) % 20 = 0 THEN NULL ELSE repeat('ñü', (hash(i,10) % 20)::INT) || 'ß' END AS c4,
  CASE WHEN hash(i,11) % 20 = 0 THEN NULL ELSE 'naïve Zoë — “' || md5(i::VARCHAR) || '”' END AS c5,
  CASE WHEN hash(i,13) % 20 = 0 THEN NULL ELSE 'Ærøskøbing ' || (i % 100000)::VARCHAR END AS n0,
  CASE WHEN hash(i,15) % 20 = 0 THEN NULL ELSE 'naïve Zoë — “' || md5(i::VARCHAR) || '”' END AS n1
FROM range(?) t(i)`,
		ddl: `id bigint NOT NULL,
  c0 varchar(60) COLLATE Latin1_General_CI_AS NULL, c1 varchar(60) COLLATE Latin1_General_CI_AS NULL,
  c2 varchar(60) COLLATE Latin1_General_CI_AS NULL, c3 varchar(60) COLLATE Latin1_General_CI_AS NULL,
  c4 varchar(60) COLLATE Latin1_General_CI_AS NULL, c5 varchar(60) COLLATE Latin1_General_CI_AS NULL,
  n0 nvarchar(60) NULL, n1 nvarchar(60) NULL`,
		key: "id", index: "id",
		column: []string{"id", "c0", "c1", "c2", "c3", "c4", "c5", "n0", "n1"},
	},
}

var table = "scoot_spike.probe"

type result struct {
	Shape      string  `json:"shape"`
	Target     string  `json:"target"`
	Path       string  `json:"path"` // ext | go
	Read       string  `json:"read,omitempty"`
	API        string  `json:"api,omitempty"`
	Packet     int     `json:"packet_size_asked,omitempty"`
	Tablock    bool    `json:"tablock"`
	Conns      int     `json:"conns"`
	Slices     int     `json:"slices"`
	Rows       int64   `json:"rows"`
	Seconds    float64 `json:"seconds"`
	RowsPerSec float64 `json:"rows_per_s"`
	// CPU this process used over the load, user plus system, and the same
	// as cores (CPU seconds over wall seconds).
	CPUSec   float64 `json:"cpu_s"`
	CPUCores float64 `json:"cpu_cores"`
	// RSS when the staged table was built and nothing was loading, and the
	// peak over the load (the kernel's high-water mark, reset before it).
	RSSBeforeMiB float64 `json:"rss_before_mib"`
	PeakRSSMiB   float64 `json:"peak_rss_mib"`
	GoAllocsRow  float64 `json:"go_allocs_per_row"`
	GoBytesRow   float64 `json:"go_heap_bytes_per_row"`
	// Bytes the server wrote to the database's log file over the load.
	LogMiB float64 `json:"log_mib"`
	// Bulk-load sessions on the server, sampled every 200 ms: the most open
	// at once, and on average how many were running rather than waiting.
	WritersOpen int     `json:"writers_open"`
	WritersBusy float64 `json:"writers_busy"`
	Encrypt     string  `json:"server_encrypt_option"`
	PacketSize  int     `json:"server_packet_size"`
	Landed      int64   `json:"rows_landed"`
	Checksum    int64   `json:"checksum"`
	Threads     int     `json:"duckdb_threads"`
	Recovery    string  `json:"recovery"`
	Preempt     string  `json:"godebug"`
	Load        string  `json:"loadavg_start"`
	LoadEnd     string  `json:"loadavg_end"`
	Error       string  `json:"error,omitempty"`
	// Added for issue #172: the CPU split, and page faults over the load.
	UserSec  float64 `json:"user_s"`
	SysSec   float64 `json:"sys_s"`
	MinFault int64   `json:"minor_faults"`
	DuckSet  string  `json:"duckdb_set,omitempty"`
	// Added for issue #175: how the slices were read (query: a DuckDB query a
	// slice; scan: one scan handing chunks to the connections), the thread
	// count set around the load (0: left alone) and what it was restored to,
	// the scan's time inside DuckDB's fetch, and the side query's runs.
	Wire         string  `json:"wire_mode,omitempty"` // issue #185
	Slicing      string  `json:"slicing,omitempty"`
	LoadThreads  int     `json:"load_threads,omitempty"`
	ThreadsAfter int     `json:"duckdb_threads_after,omitempty"`
	ScanFetchSec float64 `json:"scan_fetch_s,omitempty"`
	SideRuns     int     `json:"side_runs,omitempty"`
	SideMedianS  float64 `json:"side_median_s,omitempty"`
	SideAloneS   float64 `json:"side_alone_s,omitempty"`
}

func main() {
	shapeName := flag.String("shape", "fact", "fact | wide")
	rows := flag.Int64("rows", 0, "rows to generate; 0 is the shape's own count")
	target := flag.String("target", "heap", "heap | pk | ncix | cci")
	path := flag.String("path", "go", "ext (the mssql extension, as scoot loads today) | go (go-mssqldb bulk copy) | enc (the vector encoder)")
	stream := flag.Bool("stream", true, "enc path: read a streaming result, not a materialized one")
	varchar := flag.Bool("varcharcheck", false, "run the non-ASCII varchar check for the encoder and the extension, and exit")
	read := flag.String("read", "raw", "go path: driver (the binding's rows under Conn.Raw) | raw (the C API, chunks read in place)")
	api := flag.String("api", "bulk", "go path: bulk (Bulk.AddRow under Conn.Raw) | copyin (CopyIn through database/sql)")
	conns := flag.Int("conns", 1, "load connections")
	packet := flag.Int("packet", 0, "go path: TDS packet size to ask for; 0 is the driver's default")
	encrypt := flag.String("encrypt", "true", "go path: the driver's encrypt setting")
	tablock := flag.String("tablock", "auto", "go path: true | false | auto (a heap only)")
	database := flag.String("db", "scoot_bulkwrite", "database to load into")
	cpuprofile := flag.String("cpuprofile", "", "write a CPU profile of the load here")
	duckSet := flag.String("duckset", "", "DuckDB statements to run before staging, separated by ;")
	flag.BoolVar(&noSend, "nosend", false, "enc path, diagnostic: read and encode but send no rows (the run then reports 0 landed and exits 1)")
	slicing := flag.String("slicing", "query", "enc path: query (a DuckDB query a slice, as scoot cuts today) | scan (one scan, its chunks handed to the connections)")
	loadThreads := flag.Int("loadthreads", 0, "enc path: SET threads to this just before the load and restore it after; 0 leaves it alone")
	duckThreads := flag.Int("duckthreads", 0, "SET threads to this before staging and leave it; 0 is DuckDB's default, one a core (a 4-core runner made to fan out as a 16-core machine does)")
	side := flag.Bool("side", false, "run an aggregate over the staged table again and again while the load runs, as something else DuckDB might be doing")
	types := flag.Bool("typecheck", false, "issue #185: load every target type by the encoder and by the extension, compare every cell, and exit")
	typesOut := flag.String("typesout", "type-cells.jsonl", "typecheck: where every cell goes, a JSON line each")
	skip := flag.String("skip", "", "typecheck: leave out the cases whose column type contains this (a server with no UTF8 collations)")
	only := flag.String("only", "", "typecheck: only the cases whose column type contains this")
	flag.StringVar(&wireMode, "wire", "nvarchar", "enc path: how char and varchar are declared in the copy: nvarchar | nvarchar-all | native")
	flag.StringVar(&roundMode, "round", "extension", "enc path: a time finer than the wire type holds: extension (as the extension was measured to) | halfup")
	round := flag.Bool("roundprobe", false, "issue #185: many times around every rounding tie into each date and time type, by both paths, and exit")
	dump := flag.Bool("rounddump", false, "issue #185: every microsecond of a second through the extension into datetime2(n), and where the landed value steps")
	install := flag.Bool("install", false, "install the mssql extension from the community repository, print its version, and exit")
	flag.Parse()
	if *install {
		d, err := sql.Open("duckdb", "")
		check(err)
		_, err = d.Exec("INSTALL mssql FROM community")
		check(err)
		_, err = d.Exec("LOAD mssql")
		check(err)
		var v, dv string
		check(d.QueryRow("SELECT extension_version, version() FROM duckdb_extensions() WHERE extension_name = 'mssql'").Scan(&v, &dv))
		fmt.Println("mssql extension", v, "on DuckDB", dv)
		return
	}

	sh, ok := shapes[*shapeName]
	if !ok {
		fatal(fmt.Errorf("unknown shape %q", *shapeName))
	}
	if *rows > 0 {
		sh.rows = *rows
	}
	lock := *target == "heap"
	if *tablock != "auto" {
		lock = *tablock == "true"
	}
	res := result{Shape: *shapeName, Target: *target, Path: *path, Conns: *conns, Rows: sh.rows, Preempt: os.Getenv("GODEBUG")}
	if *path == "go" {
		res.Read, res.API, res.Packet, res.Tablock = *read, *api, *packet, lock
	}
	if *path == "enc" {
		res.Read, res.Packet, res.Tablock = "materialized", *packet, lock
		if *stream {
			res.Read = "stream"
		}
		res.Slicing, res.LoadThreads = *slicing, *loadThreads
		res.Wire = wireMode
	}

	ctx := context.Background()
	host, port := os.Getenv("SCOOT_TEST_MSSQL_HOST"), os.Getenv("SCOOT_TEST_MSSQL_PORT")
	user, password := os.Getenv("SCOOT_TEST_MSSQL_USER"), os.Getenv("SCOOT_TEST_MSSQL_PASSWORD")
	if host == "" || port == "" || user == "" {
		fatal(errors.New("set SCOOT_TEST_MSSQL_HOST, _PORT, _USER and _PASSWORD"))
	}

	// The staged table.
	duck, err := sql.Open("duckdb", "")
	check(err)
	defer duck.Close()
	res.DuckSet = *duckSet
	if *duckThreads > 0 {
		_, err = duck.Exec(fmt.Sprintf("SET threads = %d", *duckThreads))
		check(err)
	}
	for _, st := range strings.Split(*duckSet, ";") {
		if strings.TrimSpace(st) != "" {
			_, err = duck.Exec(st)
			check(err)
		}
	}
	_, err = duck.Exec(sh.stage, sh.rows)
	check(err)
	check(duck.QueryRow("SELECT current_setting('threads')").Scan(&res.Threads))

	// A go-mssqldb pool for the DDL and the measurements of both paths, and
	// for the go path's load.
	q := url.Values{}
	q.Set("database", *database)
	q.Set("encrypt", *encrypt)
	q.Set("TrustServerCertificate", "true")
	q.Set("app name", "scoot-bulkwrite")
	if *packet > 0 {
		q.Set("packet size", strconv.Itoa(*packet))
	}
	dsn := (&url.URL{Scheme: "sqlserver", User: url.UserPassword(user, password), Host: host + ":" + port, RawQuery: q.Encode()}).String()
	ms, err := sql.Open("sqlserver", dsn)
	check(err)
	defer ms.Close()
	if *dump {
		roundDump(duck, ms, host, port, user, password, *database)
		return
	}
	if *round {
		roundProbe(ctx, duck, ms, host, port, user, password, *database)
		return
	}
	if *types {
		typeCheck(ctx, duck, ms, host, port, user, password, *database, *typesOut, *only, *skip)
		return
	}
	if *varchar {
		varcharCheck(ctx, duck, ms, host, port, user, password, *database)
		return
	}
	check(ms.QueryRow("SELECT recovery_model_desc FROM sys.databases WHERE database_id = DB_ID()").Scan(&res.Recovery))
	exec(ms, "IF SCHEMA_ID('scoot_spike') IS NULL EXEC('CREATE SCHEMA scoot_spike')")
	exec(ms, "DROP TABLE IF EXISTS "+table)
	switch *target {
	case "heap":
		exec(ms, fmt.Sprintf("CREATE TABLE %s (%s)", table, sh.ddl))
	case "pk":
		exec(ms, fmt.Sprintf("CREATE TABLE %s (%s, CONSTRAINT pk_probe PRIMARY KEY CLUSTERED (%s))", table, sh.ddl, sh.key))
	case "ncix":
		exec(ms, fmt.Sprintf("CREATE TABLE %s (%s)", table, sh.ddl))
		exec(ms, fmt.Sprintf("CREATE INDEX ix_probe ON %s (%s)", table, sh.index))
	case "cci":
		exec(ms, fmt.Sprintf("CREATE TABLE %s (%s)", table, sh.ddl))
		exec(ms, fmt.Sprintf("CREATE CLUSTERED COLUMNSTORE INDEX cci_probe ON %s", table))
	default:
		fatal(fmt.Errorf("unknown target %q", *target))
	}
	exec(ms, "CHECKPOINT")

	if *path == "ext" {
		// As internal/mssql.Connect sets the extension up. The table exists
		// before the attach, so the catalog has seen it.
		for _, s := range []string{
			"LOAD mssql",
			"SET GLOBAL mssql_query_timeout = 0",
			"SET GLOBAL mssql_insert_bcp_threshold = 1",
			fmt.Sprintf("CREATE OR REPLACE SECRET ms (TYPE mssql, host '%s', port %s, database '%s', user '%s', password '%s', trust_server_certificate true)",
				host, port, *database, user, strings.ReplaceAll(password, "'", "''")),
			"ATTACH '' AS ms (TYPE mssql, SECRET ms)",
		} {
			_, err := duck.Exec(s)
			check(err)
		}
	}

	slices := cut(sh.rows, *conns)
	res.Slices = len(slices)
	writers := len(slices)
	if *path == "enc" && *slicing == "scan" {
		slices = []slice{{0, sh.rows}} // one query; loadEncScan starts the writers
	}
	sideQuery := fmt.Sprintf("SELECT count(*), sum(hash(%s)) FROM stage", sh.column[len(sh.column)-1])
	if *side {
		t := time.Now()
		var a, b any
		check(duck.QueryRow(sideQuery).Scan(&a, &b))
		res.SideAloneS = time.Since(t).Seconds()
	}
	sampler := startSampler(ctx, ms)

	// Measure from here.
	runtime.GC()
	_ = os.WriteFile("/proc/self/clear_refs", []byte("5"), 0) // reset the RSS high-water mark
	res.RSSBeforeMiB = rssMiB("VmRSS")
	logBefore := logBytes(ms)
	var ms0, ms1 runtime.MemStats
	runtime.ReadMemStats(&ms0)
	cpu0 := cpuSeconds()
	var ru0, ru1 syscall.Rusage
	check(syscall.Getrusage(syscall.RUSAGE_SELF, &ru0))
	res.Load = loadavg()
	if *cpuprofile != "" {
		f, err := os.Create(*cpuprofile)
		check(err)
		check(pprof.StartCPUProfile(f))
	}
	start := time.Now()
	if *loadThreads > 0 {
		// The candidate "set it around the load": inside the measured time.
		_, err := duck.Exec(fmt.Sprintf("SET threads = %d", *loadThreads))
		check(err)
	}
	sideStop, sideDone := make(chan struct{}), make(chan struct{})
	var sideTimes []float64
	if *side {
		go func() {
			defer close(sideDone)
			for {
				select {
				case <-sideStop:
					return
				default:
				}
				t := time.Now()
				var a, b any
				if duck.QueryRow(sideQuery).Scan(&a, &b) != nil {
					return
				}
				sideTimes = append(sideTimes, time.Since(t).Seconds())
			}
		}()
	}

	var wg sync.WaitGroup
	errs := make(chan error, len(slices))
	for _, s := range slices {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			query := fmt.Sprintf("SELECT %s FROM stage WHERE rowid >= %d AND rowid < %d", strings.Join(sh.column, ", "), s.from, s.to)
			switch {
			case *path == "ext":
				err = loadExt(ctx, duck, sh.column, query)
			case *path == "enc" && *slicing == "scan":
				err = loadEncScan(ctx, duck, ms, sh.column, fmt.Sprintf("SELECT %s FROM stage", strings.Join(sh.column, ", ")), writers, lock, sh.rows)
			case *path == "enc":
				err = loadEnc(ctx, duck, ms, sh.column, query, *stream, lock)
			case *api == "copyin":
				err = loadCopyIn(ctx, duck, ms, sh.column, query, lock)
			default:
				err = loadBulk(ctx, duck, ms, sh.column, query, *read, lock)
			}
			if err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	if *loadThreads > 0 {
		_, err := duck.Exec(fmt.Sprintf("SET threads = %d", res.Threads))
		check(err)
	}

	elapsed := time.Since(start)
	if *side {
		close(sideStop)
		<-sideDone
		res.SideRuns = len(sideTimes)
		if len(sideTimes) > 0 {
			sort.Float64s(sideTimes)
			res.SideMedianS = sideTimes[len(sideTimes)/2]
		}
	}
	check(duck.QueryRow("SELECT current_setting('threads')").Scan(&res.ThreadsAfter))
	res.ScanFetchSec = scanFetchSeconds
	pprof.StopCPUProfile()
	cpu1 := cpuSeconds()
	check(syscall.Getrusage(syscall.RUSAGE_SELF, &ru1))
	tv := func(t syscall.Timeval) float64 { return float64(t.Sec) + float64(t.Usec)/1e6 }
	res.UserSec, res.SysSec, res.MinFault = tv(ru1.Utime)-tv(ru0.Utime), tv(ru1.Stime)-tv(ru0.Stime), ru1.Minflt-ru0.Minflt
	runtime.ReadMemStats(&ms1)
	res.LoadEnd = loadavg()
	res.PeakRSSMiB = rssMiB("VmHWM")
	res.WritersOpen, res.WritersBusy, res.Encrypt, res.PacketSize = sampler.stop()
	res.LogMiB = float64(logBytes(ms)-logBefore) / (1 << 20)
	res.Seconds = elapsed.Seconds()
	res.RowsPerSec = float64(sh.rows) / elapsed.Seconds()
	res.CPUSec = cpu1 - cpu0
	res.CPUCores = res.CPUSec / elapsed.Seconds()
	res.GoAllocsRow = float64(ms1.Mallocs-ms0.Mallocs) / float64(sh.rows)
	res.GoBytesRow = float64(ms1.TotalAlloc-ms0.TotalAlloc) / float64(sh.rows)
	for err := range errs {
		if res.Error == "" {
			res.Error = err.Error()
		}
	}
	check(ms.QueryRow(fmt.Sprintf("SELECT COUNT_BIG(*), ISNULL(CHECKSUM_AGG(BINARY_CHECKSUM(*)), 0) FROM %s", table)).Scan(&res.Landed, &res.Checksum))
	exec(ms, "DROP TABLE IF EXISTS "+table)
	out, _ := json.Marshal(res)
	fmt.Println(string(out))
	if res.Error != "" || res.Landed != sh.rows {
		os.Exit(1)
	}
}

// loadExt is one slice as scoot loads it today (internal/mssql BulkInsert):
// one INSERT through the attached catalog, in a transaction, on a DuckDB
// connection of its own.
func loadExt(ctx context.Context, duck *sql.DB, columns []string, query string) error {
	conn, err := duck.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
		return err
	}
	var n int64
	insert := fmt.Sprintf("INSERT INTO ms.scoot_spike.probe (%s) %s", strings.Join(columns, ", "), query)
	if err := conn.QueryRowContext(ctx, insert).Scan(&n); err != nil {
		_, _ = conn.ExecContext(ctx, "ROLLBACK")
		return err
	}
	_, err = conn.ExecContext(ctx, "COMMIT")
	return err
}

// loadBulk is one slice by go-mssqldb's Bulk under Conn.Raw: one AddRow a
// row, one atomic copy.
func loadBulk(ctx context.Context, duck, ms *sql.DB, columns []string, query, read string, tablock bool) error {
	dconn, err := duck.Conn(ctx)
	if err != nil {
		return err
	}
	defer dconn.Close()
	mconn, err := ms.Conn(ctx)
	if err != nil {
		return err
	}
	defer mconn.Close()
	return mconn.Raw(func(dc any) error {
		bulk := dc.(*mssql.Conn).CreateBulkContext(ctx, table, columns)
		bulk.Options.Tablock = tablock
		var err error
		if read == "driver" {
			err = readDriver(ctx, dconn, query, bulk.AddRow)
		} else {
			err = readRaw(dconn, query, bulk.AddRow)
		}
		if err != nil {
			// A half-sent copy: the connection must not be used again.
			return errors.Join(err, driver.ErrBadConn)
		}
		_, err = bulk.Done()
		return err
	})
}

// loadCopyIn is one slice by CopyIn through database/sql: one Exec a row.
func loadCopyIn(ctx context.Context, duck, ms *sql.DB, columns []string, query string, tablock bool) error {
	dconn, err := duck.Conn(ctx)
	if err != nil {
		return err
	}
	defer dconn.Close()
	mconn, err := ms.Conn(ctx)
	if err != nil {
		return err
	}
	defer mconn.Close()
	stmt, err := mconn.PrepareContext(ctx, mssql.CopyIn(table, mssql.BulkOptions{Tablock: tablock}, columns...))
	if err != nil {
		return err
	}
	defer stmt.Close()
	err = readDriver(ctx, dconn, query, func(row []any) error {
		_, err := stmt.ExecContext(ctx, row...)
		return err
	})
	if err != nil {
		return err
	}
	_, err = stmt.ExecContext(ctx)
	return err
}

// readDriver reads a query by the binding's own Rows.Next under Conn.Raw and
// hands each row on as a bulk copy takes it. A DuckDB decimal goes as its
// exact text; the small integers the driver refuses are widened.
func readDriver(ctx context.Context, conn *sql.Conn, query string, add func([]any) error) error {
	return conn.Raw(func(dc any) error {
		rows, err := dc.(driver.QueryerContext).QueryContext(ctx, query, nil)
		if err != nil {
			return err
		}
		defer rows.Close()
		vals := make([]driver.Value, len(rows.Columns()))
		out := make([]any, len(vals))
		for {
			if err := rows.Next(vals); err != nil {
				if err == io.EOF {
					return nil
				}
				return err
			}
			for i, v := range vals {
				switch v := v.(type) {
				case duckdb.Decimal:
					out[i] = v.String()
				case *big.Int:
					out[i] = v.String()
				case int16:
					out[i] = int64(v)
				case int8:
					out[i] = int64(v)
				case uint8:
					out[i] = int64(v)
				default:
					out[i] = v
				}
			}
			if err := add(out); err != nil {
				return err
			}
		}
	})
}

// column is what the raw reader knows of one result column.
type column struct {
	typ      mapping.Type
	internal mapping.Type // a DECIMAL's physical type
	scale    uint8
}

// readRaw reads a query by the C API under WithNativeConnection: each
// chunk's vectors are read in place and every value boxed for the bulk copy.
// From the rows-out-of-duckdb spike.
func readRaw(conn *sql.Conn, query string, add func([]any) error) error {
	return conn.Raw(func(dc any) error {
		return duckdb.WithNativeConnection(dc.(driver.Conn), func(c mapping.Connection) error {
			var res mapping.Result
			if mapping.Query(c, query, &res) == mapping.StateError {
				defer mapping.DestroyResult(&res)
				return fmt.Errorf("query: %s", mapping.ResultError(&res))
			}
			defer mapping.DestroyResult(&res)
			n := int(mapping.ColumnCount(&res))
			cols := make([]column, n)
			for i := range cols {
				lt := mapping.ColumnLogicalType(&res, mapping.IdxT(i))
				cols[i].typ = mapping.ColumnType(&res, mapping.IdxT(i))
				if cols[i].typ == duckdb.TYPE_DECIMAL {
					cols[i].internal = mapping.DecimalInternalType(lt)
					cols[i].scale = mapping.DecimalScale(lt)
				}
				mapping.DestroyLogicalType(&lt)
			}
			out := make([]any, n)
			vecs := make([]unsafe.Pointer, n)
			masks := make([]unsafe.Pointer, n)
			for {
				chunk := mapping.FetchChunk(res)
				if chunk.Ptr == nil {
					return nil
				}
				size := int(mapping.DataChunkGetSize(chunk))
				if size == 0 {
					mapping.DestroyDataChunk(&chunk)
					return nil
				}
				for ci := range cols {
					vec := mapping.DataChunkGetVector(chunk, mapping.IdxT(ci))
					vecs[ci], masks[ci] = mapping.VectorGetData(vec), mapping.VectorGetValidity(vec)
				}
				for r := 0; r < size; r++ {
					for ci, col := range cols {
						out[ci] = boxed(col, vecs[ci], masks[ci], r)
					}
					if err := add(out); err != nil {
						mapping.DestroyDataChunk(&chunk)
						return err
					}
				}
				mapping.DestroyDataChunk(&chunk)
			}
		})
	})
}

func valid(mask unsafe.Pointer, r int) bool {
	if mask == nil {
		return true
	}
	return *(*uint64)(unsafe.Add(mask, (r/64)*8))&(1<<(r%64)) != 0
}

// str reads a duckdb_string_t in place: 4-byte length, then 12 bytes inline
// or a pointer at offset 8.
func str(data unsafe.Pointer, r int) string {
	p := unsafe.Add(data, r*16)
	n := *(*uint32)(p)
	if n <= 12 {
		return unsafe.String((*byte)(unsafe.Add(p, 4)), int(n))
	}
	return unsafe.String(*(**byte)(unsafe.Add(p, 8)), int(n))
}

// boxed is one value as a go-mssqldb bulk copy takes it. A string is handed
// over in place, not copied: AddRow encodes it before it returns, and the
// chunk outlives the call.
func boxed(col column, data, mask unsafe.Pointer, r int) any {
	if !valid(mask, r) {
		return nil
	}
	switch col.typ {
	case duckdb.TYPE_VARCHAR:
		return str(data, r)
	case duckdb.TYPE_BLOB:
		s := str(data, r)
		return unsafe.Slice(unsafe.StringData(s), len(s))
	case duckdb.TYPE_DOUBLE:
		return *(*float64)(unsafe.Add(data, r*8))
	case duckdb.TYPE_BIGINT:
		return *(*int64)(unsafe.Add(data, r*8))
	case duckdb.TYPE_INTEGER:
		return *(*int32)(unsafe.Add(data, r*4))
	case duckdb.TYPE_SMALLINT:
		return int64(*(*int16)(unsafe.Add(data, r*2)))
	case duckdb.TYPE_BOOLEAN:
		return *(*bool)(unsafe.Add(data, r))
	case duckdb.TYPE_TIMESTAMP:
		return time.UnixMicro(*(*int64)(unsafe.Add(data, r*8))).UTC()
	case duckdb.TYPE_DATE:
		return time.Unix(int64(*(*int32)(unsafe.Add(data, r*4)))*86400, 0).UTC()
	case duckdb.TYPE_HUGEINT:
		lo, hi := *(*uint64)(unsafe.Add(data, r*16)), *(*int64)(unsafe.Add(data, r*16+8))
		return hugeString(lo, hi, 0)
	case duckdb.TYPE_DECIMAL:
		switch col.internal {
		case duckdb.TYPE_SMALLINT:
			return decString(int64(*(*int16)(unsafe.Add(data, r*2))), col.scale)
		case duckdb.TYPE_INTEGER:
			return decString(int64(*(*int32)(unsafe.Add(data, r*4))), col.scale)
		case duckdb.TYPE_BIGINT:
			return decString(*(*int64)(unsafe.Add(data, r*8)), col.scale)
		default:
			lo, hi := *(*uint64)(unsafe.Add(data, r*16)), *(*int64)(unsafe.Add(data, r*16+8))
			return hugeString(lo, hi, col.scale)
		}
	}
	panic(fmt.Sprintf("raw reader: type %d", col.typ))
}

// decString writes an unscaled int64 with scale digits after the point.
func decString(v int64, scale uint8) string {
	neg := v < 0
	u := uint64(v)
	if neg {
		u = -u
	}
	var buf [24]byte
	b := strconv.AppendUint(buf[:0], u, 10)
	return fixed(b, scale, neg)
}

func hugeString(lo uint64, hi int64, scale uint8) string {
	if (hi == 0 && lo>>63 == 0) || (hi == -1 && lo>>63 == 1) {
		return decString(int64(lo), scale)
	}
	b := new(big.Int).SetInt64(hi)
	b.Lsh(b, 64)
	b.Add(b, new(big.Int).SetUint64(lo))
	neg := b.Sign() < 0
	return fixed([]byte(b.Abs(b).String()), scale, neg)
}

// fixed places the point in a run of digits.
func fixed(digits []byte, scale uint8, neg bool) string {
	s := int(scale)
	out := make([]byte, 0, len(digits)+s+3)
	if neg {
		out = append(out, '-')
	}
	if s == 0 {
		return string(append(out, digits...))
	}
	if len(digits) <= s {
		out = append(out, '0', '.')
		for i := len(digits); i < s; i++ {
			out = append(out, '0')
		}
		return string(append(out, digits...))
	}
	out = append(out, digits[:len(digits)-s]...)
	out = append(out, '.')
	return string(append(out, digits[len(digits)-s:]...))
}

// slice is a run of staged rows by DuckDB row number, cut as
// internal/pipelinerun cuts: one per 100,000 rows and no more than the
// connections.
type slice struct{ from, to int64 }

func cut(rows int64, connections int) []slice {
	n := (rows + 100_000 - 1) / 100_000
	if n > int64(connections) {
		n = int64(connections)
	}
	size, extra := rows/n, rows%n
	var slices []slice
	var from int64
	for i := int64(0); i < n; i++ {
		to := from + size
		if i < extra {
			to++
		}
		slices = append(slices, slice{from, to})
		from = to
	}
	return slices
}

// sampler watches the server's bulk-load sessions in this database.
type sampler struct {
	cancel  context.CancelFunc
	done    chan struct{}
	open    int
	busy    float64
	samples int
	encrypt string
	packet  int
	stopped atomic.Bool
}

func startSampler(ctx context.Context, ms *sql.DB) *sampler {
	ctx, cancel := context.WithCancel(ctx)
	s := &sampler{cancel: cancel, done: make(chan struct{})}
	conn, err := ms.Conn(ctx)
	check(err)
	go func() {
		defer close(s.done)
		defer conn.Close()
		tick := time.NewTicker(200 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			var open, busy int
			var enc sql.NullString
			var packet sql.NullInt64
			err := conn.QueryRowContext(ctx, `SELECT COUNT(*), ISNULL(SUM(CASE WHEN r.status IN ('running', 'runnable') THEN 1 ELSE 0 END), 0),
       MAX(c.encrypt_option), MAX(c.net_packet_size)
FROM sys.dm_exec_requests r JOIN sys.dm_exec_connections c ON c.session_id = r.session_id
WHERE r.command LIKE 'BULK INSERT%' AND r.database_id = DB_ID()`).Scan(&open, &busy, &enc, &packet)
			if err != nil || open == 0 {
				continue
			}
			if open > s.open {
				s.open = open
			}
			s.busy += float64(busy)
			s.samples++
			s.encrypt, s.packet = enc.String, int(packet.Int64)
		}
	}()
	return s
}

func (s *sampler) stop() (open int, busy float64, encrypt string, packet int) {
	s.cancel()
	<-s.done
	if s.samples > 0 {
		busy = s.busy / float64(s.samples)
	}
	return s.open, busy, s.encrypt, s.packet
}

// logBytes is how many bytes the server has written to this database's log.
func logBytes(ms *sql.DB) int64 {
	var n int64
	check(ms.QueryRow("SELECT SUM(num_of_bytes_written) FROM sys.dm_io_virtual_file_stats(DB_ID(), NULL) s JOIN sys.database_files f ON f.file_id = s.file_id WHERE f.type = 1").Scan(&n))
	return n
}

func cpuSeconds() float64 {
	var ru syscall.Rusage
	check(syscall.Getrusage(syscall.RUSAGE_SELF, &ru))
	tv := func(t syscall.Timeval) float64 { return float64(t.Sec) + float64(t.Usec)/1e6 }
	return tv(ru.Utime) + tv(ru.Stime)
}

func rssMiB(field string) float64 {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, field+":") {
			var kb float64
			fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(line, field+":")), "%f", &kb)
			return kb / 1024
		}
	}
	return 0
}

func loadavg() string {
	b, _ := os.ReadFile("/proc/loadavg")
	f := strings.Fields(string(b))
	if len(f) < 3 {
		return ""
	}
	return strings.Join(f[:3], " ")
}

func exec(db *sql.DB, q string) {
	_, err := db.Exec(q)
	check(err)
}

func check(err error) {
	if err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
