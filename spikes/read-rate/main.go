// Prototype for issue #161: rows read through go-ora and go-mssqldb into a
// DuckDB extract table, against oracle_query and mssql_scan.
//
// Throwaway. One run reads one table by one path, as one CREATE TABLE AS
// (or with the rows dropped in Go), and prints one JSON line: seconds, rows
// a second, CPU and memory of this process, and whether the extract table
// is the one the extension staged when the table was set up.
//
//	go run -tags duckdb_arrow . -db ora -shape fact -rows 100000 -setup
//	go run -tags duckdb_arrow . -db ora -shape fact -path ext
//	go run -tags duckdb_arrow . -db ora -shape fact -path go -handoff ptf -guard B
//
// The servers are named by the SCOOT_TEST_* variables and the extensions by
// SCOOT_EXTENSION_DIR, as for the tests.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"runtime"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	_ "github.com/microsoft/go-mssqldb"
	go_ora "github.com/sijms/go-ora/v3"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

const packetSizeQuery = "SELECT CAST(net_packet_size AS bigint) FROM sys.dm_exec_connections WHERE session_id = @@SPID"

const (
	extract    = "extract"
	msDatabase = "scoot_readrate"
)

type result struct {
	Rep     int    `json:"rep,omitempty"`
	DB      string `json:"db"`
	Shape   string `json:"shape"`
	Path    string `json:"path"` // ext | go
	Handoff string `json:"handoff,omitempty"`
	Reader  string `json:"reader,omitempty"`
	// Driver says which go-ora the binary was built with (ticket #188).
	Driver string `json:"driver,omitempty"`
	Guard   string `json:"guard,omitempty"`
	Strings string `json:"strings,omitempty"`
	// Driver settings asked for; zero or empty is the driver's default.
	Prefetch int    `json:"prefetch_rows,omitempty"`
	LOB      string `json:"lob_fetch,omitempty"`
	Packet   int    `json:"packet_size,omitempty"`
	// The packet size the server reports for the reading session.
	ServerPacket int64 `json:"server_packet_size,omitempty"`
	Streams  int    `json:"streams,omitempty"`
	// Threads the parallel table function may run on; 0 is DuckDB's own.
	FnThreads int `json:"function_threads,omitempty"`
	Batch     int `json:"batch_rows,omitempty"`

	Rows       int64   `json:"rows"`
	Seconds    float64 `json:"seconds"`
	RowsPerSec float64 `json:"rows_per_s"`
	ConnectSec float64 `json:"connect_s"`
	CPUSec     float64 `json:"cpu_s"`
	UserSec    float64 `json:"user_s"`
	SysSec     float64 `json:"sys_s"`
	CPUCores   float64 `json:"cpu_cores"`
	// RSS before the read, and the kernel's high-water mark over it.
	RSSBeforeMiB float64 `json:"rss_before_mib"`
	PeakRSSMiB   float64 `json:"peak_rss_mib"`
	GoAllocsRow  float64 `json:"go_allocs_per_row"`
	GoBytesRow   float64 `json:"go_heap_bytes_per_row"`
	// Checksum is of the extract table. Same says its rows, checksum and
	// column types are those the extension staged at setup; null when no
	// table was landed.
	Checksum string `json:"checksum,omitempty"`
	Same     *bool  `json:"same_as_extension,omitempty"`
	Differs  string `json:"differs,omitempty"`
	Threads  int    `json:"duckdb_threads"`
	DuckSet  string `json:"duckdb_set,omitempty"`
	Preempt  string `json:"godebug"`
	Load     string `json:"loadavg_start"`
	LoadEnd  string `json:"loadavg_end"`
	Error    string `json:"error,omitempty"`
}

// reference is what the extension staged when the table was set up.
type reference struct {
	Rows     int64           `json:"rows"`
	Checksum string          `json:"checksum"`
	Columns  []source.Column `json:"columns"`
	Types    []string        `json:"types"` // the extract table's DuckDB types
	Seconds  float64         `json:"seconds"`
}

var (
	dbName   = flag.String("db", "ora", "ora | mssql")
	shape    = flag.String("shape", "fact", "ora: fact | wide | dates | lob; mssql: fact | wide | text")
	rows     = flag.Int64("rows", 0, "setup: rows to generate; 0 is the shape's own count")
	setup    = flag.Bool("setup", false, "build the table, stage it once through the extension, and write the reference file")
	path     = flag.String("path", "go", "ext (as scoot reads today) | go (the Go driver)")
	handoff  = flag.String("handoff", "tf", "go path: tf (table function, one thread) | ptf (parallel table function) | arrow | batches (decoded and dropped) | discard (fetched and dropped)")
	reader   = flag.String("reader", "raw", "go path: raw (the driver's rows under Conn.Raw) | sql (database/sql Scan) | bytes (ora: the go-ora copy's raw sink and scoot's own decoders, with the leap-day guard's option C)")
	guard    = flag.String("guard", "none", "ora go path, the leap-day guard: none | A (every date as text, parsed in the statement) | Atext (the same, left as text) | B (binary and a hidden text column before 1582)")
	strMode  = flag.String("strings", "go", "bytes reader, string and bytes columns: go (a Go string a value) | buf (packed in one buffer a column, a call into DuckDB a value) | bulk (packed, one call into DuckDB a column)")
	prefetch = flag.Int("prefetch", 0, "ora go path: PREFETCH_ROWS; 0 is go-ora's default")
	lob      = flag.String("lob", "", "ora go path: LOB FETCH, INLINE or STREAM; empty is go-ora's default")
	packet   = flag.Int("packet", 0, "mssql go path: packet size; 0 is go-mssqldb's default")
	nstreams = flag.Int("streams", 1, "go path: connections, each reading the rows whose key is k modulo this")
	fnThread = flag.Int("fnthreads", 0, "ptf: threads the function may run on; 0 is DuckDB's own")
	batchN   = flag.Int("batch", 2048, "go path: rows a batch (a table function takes at most 2048)")
	depth    = flag.Int("queue", 4, "go path: batches that may wait for DuckDB")
	duckSet  = flag.String("duckset", "", "DuckDB statements to run first, separated by ;")
	profile  = flag.String("cpuprofile", "", "write a CPU profile of the read here")
	memProf  = flag.String("memprofile", "", "write an allocation profile of the whole run here (every allocation sampled)")
	driverID = flag.String("driver", "", "a label for the go-ora this binary was built with, copied to the result")
	refDir   = flag.String("refdir", ".", "where the reference files are")
	rep      = flag.Int("rep", 0, "the repetition this run belongs to, for the summary")
)

func main() {
	flag.Parse()
	if *memProf != "" {
		runtime.MemProfileRate = 1
		defer func() {
			f, err := os.Create(*memProf)
			check(err)
			check(pprof.Lookup("allocs").WriteTo(f, 0))
			f.Close()
		}()
	}
	ctx := context.Background()
	if *setup {
		check(doSetup(ctx))
		return
	}
	res := result{Rep: *rep, DB: *dbName, Shape: *shape, Path: *path, Preempt: os.Getenv("GODEBUG"), DuckSet: *duckSet}
	if *path == "go" {
		res.Handoff, res.Reader, res.Streams, res.Batch = *handoff, *reader, *nstreams, *batchN
		res.Driver = *driverID
		if *dbName == "ora" {
			res.Guard, res.Prefetch, res.LOB = *guard, *prefetch, *lob
		} else {
			res.Packet = *packet
		}
		if *handoff == "ptf" {
			res.FnThreads = *fnThread
		}
	}
	err := run(ctx, &res)
	if err != nil {
		res.Error = err.Error()
	}
	out, _ := json.Marshal(res)
	fmt.Println(string(out))
	if err != nil {
		fmt.Fprintln(os.Stderr, "failed:", err)
		os.Exit(1)
	}
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func oraConfig() oracle.Config {
	port, _ := strconv.Atoi(env("SCOOT_TEST_ORACLE_PORT", "11521"))
	return oracle.Config{Host: env("SCOOT_TEST_ORACLE_HOST", "127.0.0.1"), Port: port,
		ServiceName: env("SCOOT_TEST_ORACLE_SERVICE", "XEPDB1"), User: env("SCOOT_TEST_ORACLE_USER", "system"),
		Password: os.Getenv("SCOOT_TEST_ORACLE_PASSWORD")}
}

func msConfig(database string) mssql.Config {
	port, _ := strconv.Atoi(env("SCOOT_TEST_MSSQL_PORT", "11433"))
	return mssql.Config{Host: env("SCOOT_TEST_MSSQL_HOST", "127.0.0.1"), Port: port, Database: database,
		User: env("SCOOT_TEST_MSSQL_USER", "sa"), Password: os.Getenv("SCOOT_TEST_MSSQL_PASSWORD"), TrustServerCertificate: true}
}

// goOra opens one go-ora connection with the guards ticket #162 found it
// needs: SERVER LOCATION=UTC and the session time zone at +00:00.
func goOra(ctx context.Context) (*sql.Conn, error) {
	cfg := oraConfig()
	opts := map[string]string{"SERVER LOCATION": "UTC", "FAST LOGIN": "FALSE"}
	if *prefetch > 0 {
		opts["PREFETCH_ROWS"] = strconv.Itoa(*prefetch)
	}
	if *lob != "" {
		opts["LOB FETCH"] = *lob
	}
	db, err := sql.Open("oracle", go_ora.BuildUrl(cfg.Host, cfg.Port, cfg.ServiceName, cfg.User, cfg.Password, opts))
	if err != nil {
		return nil, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, "ALTER SESSION SET TIME_ZONE = '+00:00'"); err != nil {
		return nil, err
	}
	return conn, nil
}

func goMS(ctx context.Context, database string) (*sql.Conn, error) {
	cfg := msConfig(database)
	q := url.Values{}
	q.Set("database", database)
	q.Set("encrypt", "true")
	q.Set("TrustServerCertificate", "true")
	q.Set("app name", "scoot-readrate")
	if *packet > 0 {
		q.Set("packet size", strconv.Itoa(*packet))
	}
	dsn := (&url.URL{Scheme: "sqlserver", User: url.UserPassword(cfg.User, cfg.Password), Host: cfg.Host + ":" + strconv.Itoa(cfg.Port), RawQuery: q.Encode()}).String()
	db, err := sql.Open("sqlserver", dsn)
	if err != nil {
		return nil, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	return conn, conn.PingContext(ctx)
}

func openDuck(ctx context.Context, extension string) (*duck.DB, error) {
	opts := duck.Options{ExtensionDir: os.Getenv(engine.EnvExtensionDir)}
	if extension != "" {
		ext, ok := engine.LockedExtension(extension)
		if !ok {
			return nil, fmt.Errorf("%s is not in the lock", extension)
		}
		opts.Extensions = []engine.Extension{ext}
	}
	db, err := duck.Open(ctx, opts)
	if err != nil {
		return nil, err
	}
	for _, st := range strings.Split(*duckSet, ";") {
		if strings.TrimSpace(st) != "" {
			if _, err := db.ExecContext(ctx, st); err != nil {
				return nil, err
			}
		}
	}
	return db, nil
}

func oraObject() source.OracleObject {
	return source.OracleObject{Owner: oraSchema, Name: strings.ToUpper(*shape)}
}

func msObject() source.SQLServerObject {
	obj, err := source.ParseSQLServerObject(msSchema + "." + *shape)
	check(err)
	return obj
}

func refFile() string { return fmt.Sprintf("%s/ref-%s-%s.json", *refDir, *dbName, *shape) }

func readRef() (*reference, error) {
	b, err := os.ReadFile(refFile())
	if err != nil {
		return nil, fmt.Errorf("no reference for this table (run -setup first): %w", err)
	}
	var ref reference
	return &ref, json.Unmarshal(b, &ref)
}

// described is the extract table's rows, checksum and column types.
func described(ctx context.Context, db *duck.DB) (n int64, sum string, types []string, err error) {
	if err = db.QueryRowContext(ctx, fmt.Sprintf("SELECT count(*), CAST(bit_xor(hash(t)) AS VARCHAR) FROM %s AS t", extract)).Scan(&n, &sum); err != nil {
		return
	}
	rs, err := db.QueryContext(ctx, "SELECT column_type FROM (DESCRIBE "+extract+")")
	if err != nil {
		return
	}
	defer rs.Close()
	for rs.Next() {
		var t string
		if err = rs.Scan(&t); err != nil {
			return
		}
		types = append(types, t)
	}
	return n, sum, types, rs.Err()
}

// stageExt reads the table as scoot does today and returns its columns.
func stageExt(ctx context.Context, db *duck.DB, res *result) (cols []source.Column, n int64, seconds float64, err error) {
	began := time.Now()
	var stage func(context.Context) (int64, error)
	if *dbName == "ora" {
		d, err := oracle.Connect(ctx, db, "ora", oraConfig())
		if err != nil {
			return nil, 0, 0, err
		}
		if cols, err = d.TableColumns(ctx, oraObject()); err != nil {
			return nil, 0, 0, err
		}
		stage = func(ctx context.Context) (int64, error) { return d.Stage(ctx, extract, oraObject(), cols) }
	} else {
		s, err := mssql.Connect(ctx, db, "ms", msConfig(msDatabase))
		if err != nil {
			return nil, 0, 0, err
		}
		if cols, err = s.TableColumns(ctx, msObject()); err != nil {
			return nil, 0, 0, err
		}
		tsql := source.SQLServerSelect(msObject(), cols)
		if res != nil {
			if rs, err := s.Query(ctx, packetSizeQuery); err == nil && len(rs) == 1 {
				res.ServerPacket = mssql.Int(rs[0][0])
			}
		}
		stage = func(ctx context.Context) (int64, error) { return s.Stage(ctx, extract, tsql) }
	}
	if res != nil {
		res.ConnectSec = time.Since(began).Seconds()
	}
	var counted atomic.Int64
	m := begin(res)
	n, err = stage(duck.CountRows(ctx, &counted))
	seconds = m.end(res, n)
	return cols, n, seconds, err
}

// measure is the clock, CPU and memory over one read.
type measure struct {
	t0   time.Time
	ru0  syscall.Rusage
	ms0  runtime.MemStats
	stop func()
}

func begin(res *result) *measure {
	m := &measure{stop: func() {}}
	if res != nil {
		res.RSSBeforeMiB = rssMiB("VmRSS")
		res.Load = loadavg()
	}
	_ = os.WriteFile("/proc/self/clear_refs", []byte("5"), 0) // reset the RSS high-water mark
	if *profile != "" {
		f, err := os.Create(*profile)
		check(err)
		check(pprof.StartCPUProfile(f))
		m.stop = func() { pprof.StopCPUProfile(); f.Close() }
	}
	runtime.ReadMemStats(&m.ms0)
	check(syscall.Getrusage(syscall.RUSAGE_SELF, &m.ru0))
	m.t0 = time.Now()
	return m
}

func (m *measure) end(res *result, n int64) float64 {
	seconds := time.Since(m.t0).Seconds()
	var ru syscall.Rusage
	check(syscall.Getrusage(syscall.RUSAGE_SELF, &ru))
	m.stop()
	if res == nil {
		return seconds
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	tv := func(t syscall.Timeval) float64 { return float64(t.Sec) + float64(t.Usec)/1e6 }
	res.Rows, res.Seconds = n, seconds
	res.UserSec, res.SysSec = tv(ru.Utime)-tv(m.ru0.Utime), tv(ru.Stime)-tv(m.ru0.Stime)
	res.CPUSec = res.UserSec + res.SysSec
	if seconds > 0 {
		res.RowsPerSec, res.CPUCores = float64(n)/seconds, res.CPUSec/seconds
	}
	if n > 0 {
		res.GoAllocsRow = float64(ms.Mallocs-m.ms0.Mallocs) / float64(n)
		res.GoBytesRow = float64(ms.TotalAlloc-m.ms0.TotalAlloc) / float64(n)
	}
	res.PeakRSSMiB = rssMiB("VmHWM")
	res.LoadEnd = loadavg()
	return seconds
}

func run(ctx context.Context, res *result) error {
	if *path == "ext" {
		db, err := openDuck(ctx, map[string]string{"ora": "oracle_scanner", "mssql": "mssql"}[*dbName])
		if err != nil {
			return err
		}
		defer db.Close()
		check(db.QueryRowContext(ctx, "SELECT current_setting('threads')").Scan(&res.Threads))
		if _, _, _, err := stageExt(ctx, db, res); err != nil {
			return err
		}
		return compare(ctx, db, res, nil)
	}
	ref, err := readRef()
	if err != nil {
		return err
	}
	db, err := openDuck(ctx, "")
	if err != nil {
		return err
	}
	defer db.Close()
	check(db.QueryRowContext(ctx, "SELECT current_setting('threads')").Scan(&res.Threads))
	if err := register(ctx, db); err != nil {
		return err
	}

	var query, selected string
	if *dbName == "ora" {
		query, selected = oraQuery(oraObject(), ref.Columns, ref.Types, *guard)
	} else {
		query, selected = msQuery(msObject(), ref.Columns, ref.Types)
	}
	var rawNames []string
	var rawKinds []kind
	var rawPlan []rawColumn
	if *reader == "bytes" {
		if *dbName != "ora" || *nstreams != 1 {
			return errors.New("the raw-bytes reader is for one go-ora stream")
		}
		if query, selected, rawNames, rawKinds, rawPlan, err = oraRawPlan(oraObject(), ref.Columns, ref.Types); err != nil {
			return err
		}
		res.Guard = "C"
		if *strMode != "go" {
			res.Strings = *strMode
			packed, bulk = true, *strMode == "bulk"
		}
	}
	began := time.Now()
	var rawConn *sql.Conn
	opens := make([]opener, *nstreams)
	queries := make([]string, *nstreams)
	for i := range opens {
		var conn *sql.Conn
		if *dbName == "ora" {
			conn, err = goOra(ctx)
		} else {
			conn, err = goMS(ctx, msDatabase)
		}
		if err != nil {
			return err
		}
		defer conn.Close()
		rawConn = conn
		if *dbName == "mssql" && i == 0 {
			_ = conn.QueryRowContext(ctx, packetSizeQuery).Scan(&res.ServerPacket)
		}
		if *reader == "sql" {
			opens[i] = sqlOpener(conn)
		} else {
			opens[i] = rawOpener(conn)
		}
		queries[i] = query
		if *nstreams > 1 {
			key := ref.Columns[0].Name
			if *dbName == "ora" {
				queries[i] += fmt.Sprintf(` WHERE MOD("%s", %d) = %d`, key, *nstreams, i)
			} else {
				queries[i] += fmt.Sprintf(" WHERE %s %% %d = %d", sqltext.Bracket(key), *nstreams, i)
			}
		}
	}
	res.ConnectSec = time.Since(began).Seconds()

	mode := map[string]mode{"discard": modeDiscard, "batches": modeBatches}[*handoff]
	s := newStream(*batchN, *depth)
	runCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var counted atomic.Int64
	m := begin(res)
	if *reader == "bytes" {
		s.startRaw(runCtx, rawConn, query, rawNames, rawKinds, rawPlan, mode)
	} else {
		s.start(runCtx, *dbName, opens, queries, mode)
	}
	<-s.ready
	var n int64
	err = s.failure()
	if err == nil {
		countCtx := duck.CountRows(runCtx, &counted)
		switch *handoff {
		case "discard", "batches":
		case "tf", "ptf":
			if *batchN > 2048 {
				return errors.New("a table function takes at most 2048 rows a batch")
			}
			n, err = stageFunction(countCtx, db, s, extract, selected, *handoff == "ptf", *fnThread)
		case "arrow":
			n, err = stageArrow(countCtx, db, s, extract, selected)
		default:
			return fmt.Errorf("unknown hand-off %q", *handoff)
		}
	}
	if err != nil {
		cancel(err)
	}
	for range s.queue {
	}
	if err == nil {
		err = s.failure()
	}
	if mode != modeQueue {
		n = s.rows.Load()
	}
	m.end(res, n)
	if err != nil {
		return err
	}
	if mode != modeQueue {
		if n != ref.Rows {
			return fmt.Errorf("fetched %d rows, the table has %d", n, ref.Rows)
		}
		return nil
	}
	return compare(ctx, db, res, ref)
}

// compare sets the checksum and whether the extract table is the reference.
func compare(ctx context.Context, db *duck.DB, res *result, ref *reference) error {
	n, sum, types, err := described(ctx, db)
	if err != nil {
		return err
	}
	res.Checksum = sum
	if ref == nil {
		var err error
		if ref, err = readRef(); err != nil {
			return nil // an extension run before any setup has nothing to compare with
		}
	}
	var diffs []string
	if n != ref.Rows {
		diffs = append(diffs, fmt.Sprintf("rows %d against %d", n, ref.Rows))
	}
	for i, t := range types {
		if i < len(ref.Types) && plain(t) != plain(ref.Types[i]) {
			diffs = append(diffs, fmt.Sprintf("%s is %s against %s", ref.Columns[i].Name, t, ref.Types[i]))
		}
	}
	if len(types) != len(ref.Types) {
		diffs = append(diffs, fmt.Sprintf("%d columns against %d", len(types), len(ref.Types)))
	}
	if sum != ref.Checksum {
		diffs = append(diffs, "checksum")
	}
	same := len(diffs) == 0
	res.Same, res.Differs = &same, strings.Join(diffs, "; ")
	return nil
}

const (
	oraPrinted     = "'SYYYY-MM-DD HH24:MI:SS.FF9'"
	oraPrintedDate = "'SYYYY-MM-DD HH24:MI:SS'"
)

// oraQuery is the SELECT the go-ora path sends and the select list DuckDB
// runs over its rows. Today's read expressions stay (SYS_EXTRACT_UTC, text
// for TIMESTAMP(7-9)); the guard decides how DATE and TIMESTAMP(0-6) are
// read; a LOB has the hidden column that tells empty from NULL (#162).
func oraQuery(obj source.OracleObject, cols []source.Column, types []string, guard string) (query, selected string) {
	var items, exprs []string
	for i, c := range cols {
		q := `"` + c.Name + `"`
		dq := sqltext.DuckName(c.Name)
		cast := func(expr string) string {
			if i < len(types) {
				return "CAST(" + expr + " AS " + plain(types[i]) + ")"
			}
			return expr
		}
		digits, local, isTS := source.OracleTimestamp(c.Type)
		switch {
		case c.Type == "DATE" || isTS:
			inner := q
			if local {
				inner = "SYS_EXTRACT_UTC(" + q + ")"
			}
			text := "TO_CHAR(" + inner + ", " + oraPrinted + ")"
			bound := "TIMESTAMP '1582-10-15 00:00:00'"
			if c.Type == "DATE" {
				text = "TO_CHAR(" + q + ", " + oraPrintedDate + ")"
				bound = "DATE '1582-10-15'"
			}
			zone := func(expr string) string {
				if local {
					return "timezone('UTC', " + expr + ")"
				}
				return expr
			}
			switch {
			case digits > 6:
				items = append(items, text+" AS "+q)
				exprs = append(exprs, dq+" AS "+dq)
			case guard == "A":
				items = append(items, text+" AS "+q)
				exprs = append(exprs, cast(zone("CAST(substr(ltrim("+dq+"), 1, 26) AS TIMESTAMP)"))+" AS "+dq)
			case guard == "Atext":
				items = append(items, text+" AS "+q)
				exprs = append(exprs, dq+" AS "+dq)
			case guard == "B":
				twin := sqltext.DuckName(c.Name + "__P")
				items = append(items, inner+" AS "+q, fmt.Sprintf(`CASE WHEN %s < %s THEN %s END AS "%s__P"`, inner, bound, text, c.Name))
				exprs = append(exprs, cast(zone(fmt.Sprintf("CASE WHEN %s IS NULL THEN %s WHEN ltrim(%s) LIKE '-%%' THEN NULL ELSE TRY_CAST(substr(ltrim(%s), 1, 26) AS TIMESTAMP) END", twin, dq, twin, twin)))+" AS "+dq)
			default:
				items = append(items, inner+" AS "+q)
				exprs = append(exprs, cast(zone(dq))+" AS "+dq)
			}
		case c.Type == "CLOB" || c.Type == "NCLOB" || c.Type == "BLOB":
			empty := "''"
			if c.Type == "BLOB" {
				empty = "''::BLOB"
			}
			twin := sqltext.DuckName(c.Name + "__N")
			items = append(items, q, fmt.Sprintf(`NVL2(%s, 0, 1) AS "%s__N"`, q, c.Name))
			exprs = append(exprs, cast(fmt.Sprintf("CASE WHEN %s = '1' THEN NULL ELSE coalesce(%s, %s) END", twin, dq, empty))+" AS "+dq)
		default:
			items = append(items, q)
			exprs = append(exprs, cast(dq)+" AS "+dq)
		}
	}
	return "SELECT " + strings.Join(items, ", ") + " FROM " + obj.Quoted(), strings.Join(exprs, ", ")
}

// msQuery is scoot's generated SELECT and the casts to the types mssql_scan
// stages.
func msQuery(obj source.SQLServerObject, cols []source.Column, types []string) (query, selected string) {
	exprs := make([]string, len(cols))
	for i, c := range cols {
		dq := sqltext.DuckName(c.Name)
		exprs[i] = dq
		if i < len(types) {
			exprs[i] = "CAST(" + dq + " AS " + plain(types[i]) + ") AS " + dq
		}
	}
	return source.SQLServerSelect(obj, cols), strings.Join(exprs, ", ")
}

func doSetup(ctx context.Context) error {
	if *dbName == "ora" {
		sh, ok := oraShapes[*shape]
		if !ok {
			return fmt.Errorf("unknown Oracle shape %q", *shape)
		}
		if *rows > 0 {
			sh.rows = *rows
		}
		conn, err := goOra(ctx)
		if err != nil {
			return err
		}
		defer conn.Close()
		run := func(q string, ignore ...string) error {
			_, err := conn.ExecContext(ctx, q)
			for _, code := range ignore {
				if err != nil && strings.Contains(err.Error(), code) {
					return nil
				}
			}
			if err != nil {
				return fmt.Errorf("%w\n%s", err, q)
			}
			return nil
		}
		table := oraObject().Quoted()
		for _, st := range []func() error{
			func() error {
				return run(fmt.Sprintf(`CREATE USER %s IDENTIFIED BY "%s" DEFAULT TABLESPACE USERS QUOTA UNLIMITED ON USERS`, oraSchema, oraConfig().Password), "ORA-01920")
			},
			func() error { return run("DROP TABLE " + table + " PURGE", "ORA-00942") },
			func() error { return run(fmt.Sprintf("CREATE TABLE %s (%s)", table, sh.ddl)) },
			func() error {
				return run(fmt.Sprintf("INSERT /*+ APPEND */ INTO %s SELECT %s FROM %s", table, sh.gen, oraGenerator(sh.rows)))
			},
			func() error {
				return run(fmt.Sprintf("BEGIN DBMS_STATS.GATHER_TABLE_STATS('%s', '%s'); END;", oraSchema, strings.ToUpper(*shape)))
			},
		} {
			if err := st(); err != nil {
				return err
			}
		}
	} else {
		sh, ok := msShapes[*shape]
		if !ok {
			return fmt.Errorf("unknown SQL Server shape %q", *shape)
		}
		if *rows > 0 {
			sh.rows = *rows
		}
		master, err := goMS(ctx, "master")
		if err != nil {
			return err
		}
		if _, err := master.ExecContext(ctx, fmt.Sprintf("IF DB_ID('%s') IS NULL BEGIN CREATE DATABASE %s; ALTER DATABASE %s SET RECOVERY SIMPLE END", msDatabase, msDatabase, msDatabase)); err != nil {
			return err
		}
		master.Close()
		conn, err := goMS(ctx, msDatabase)
		if err != nil {
			return err
		}
		defer conn.Close()
		table := msSchema + "." + *shape
		for _, q := range []string{
			fmt.Sprintf("IF SCHEMA_ID('%s') IS NULL EXEC('CREATE SCHEMA %s')", msSchema, msSchema),
			"DROP TABLE IF EXISTS " + table,
			fmt.Sprintf("CREATE TABLE %s (%s)", table, sh.ddl),
		} {
			if _, err := conn.ExecContext(ctx, q); err != nil {
				return fmt.Errorf("%w\n%s", err, q)
			}
		}
		// Generated in DuckDB and loaded through the extension, as the
		// bulk-write tickets' tables were.
		db, err := openDuck(ctx, "mssql")
		if err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, sh.stage, sh.rows); err != nil {
			return err
		}
		s, err := mssql.Connect(ctx, db, "ms", msConfig(msDatabase))
		if err != nil {
			return err
		}
		if _, err := s.BulkInsert(ctx, msDatabase, msSchema, *shape, sh.columns, "SELECT * FROM stage", sh.rows); err != nil {
			return err
		}
		s.Close()
		db.Close()
	}

	// The reference: the table as scoot stages it today.
	db, err := openDuck(ctx, map[string]string{"ora": "oracle_scanner", "mssql": "mssql"}[*dbName])
	if err != nil {
		return err
	}
	defer db.Close()
	cols, _, seconds, err := stageExt(ctx, db, nil)
	if err != nil {
		return err
	}
	n, sum, types, err := described(ctx, db)
	if err != nil {
		return err
	}
	out, _ := json.MarshalIndent(reference{Rows: n, Checksum: sum, Columns: cols, Types: types, Seconds: seconds}, "", " ")
	fmt.Fprintf(os.Stderr, "%s %s: %d rows, staged through the extension in %.1f s; types %v\n", *dbName, *shape, n, seconds, types)
	return os.WriteFile(refFile(), out, 0o644)
}

// plain is a DuckDB type without the mssql extension's own names for a
// string: MSSQL_NVARCHAR(100) is a VARCHAR under an alias, which a DuckDB
// with no extension loaded does not know.
func plain(t string) string {
	if strings.HasPrefix(t, "MSSQL_") {
		return "VARCHAR"
	}
	return t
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

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "failed:", err)
		os.Exit(1)
	}
}
