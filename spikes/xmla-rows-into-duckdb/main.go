package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/duckdb/duckdb-go/v2"
)

var (
	mech     = flag.String("mech", "gen", "gen | app | chunk | row | arrow")
	nRows    = flag.Int("rows", 1_000_000, "rows")
	useChan  = flag.Bool("chan", false, "rows come from a second goroutine via a channel")
	memLimit = flag.String("mem", "", "DuckDB memory_limit, e.g. 2GB (default: DuckDB default)")
	tmpDir   = flag.String("tmp", "", "DuckDB temp_directory")
	failAt   = flag.Int("fail", 0, "inject an error after this many rows")
	failClr  = flag.Bool("failclear", false, "appender: Clear() before Close() after a failure")
	cancelAt = flag.Duration("cancel", 0, "cancel the context after this long")
	cancelNC = flag.Bool("nocheck", false, "appender: loop does not check ctx (binding-only behaviour)")
	stallAt  = flag.Int("stallat", 0, "producer stalls at this row (channel mode)")
	stallFor = flag.Duration("stallfor", 0, "producer stall length")
	batch    = flag.Int("batch", 122880, "arrow batch rows")
	tid      = flag.Bool("tid", false, "chunk: print the OS thread id of the callback")
	typed    = flag.Bool("typed", true, "chunk: SetChunkValue (typed) instead of SetValue")
)

var mainTid int

func main() {
	flag.Parse()
	runtime.LockOSThread()
	mainTid = syscall.Gettid()
	res := map[string]any{"mech": *mech, "chan": *useChan, "rows": *nRows, "mem": *memLimit, "batch": *batch}
	t0 := time.Now()
	err := run(res)
	res["wall_s"] = time.Since(t0).Seconds()
	if err != nil {
		res["error"] = err.Error()
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	res["total_alloc_mib"] = float64(ms.TotalAlloc) / 1048576
	res["peak_rss_mib"] = vmHWM()
	b, _ := json.Marshal(res)
	fmt.Println(string(b))
}

func vmHWM() float64 {
	b, _ := os.ReadFile("/proc/self/status")
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "VmHWM:") {
			var kb float64
			fmt.Sscanf(strings.TrimPrefix(l, "VmHWM:"), "%f", &kb)
			return kb / 1024
		}
	}
	return 0
}

func run(res map[string]any) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var canceledAt time.Time
	if *cancelAt > 0 {
		time.AfterFunc(*cancelAt, func() { canceledAt = time.Now(); cancel() })
	}
	f := newFeed(feedOpts{n: *nRows, failAt: *failAt, useChan: *useChan, stallAt: *stallAt, stallFor: *stallFor})
	defer f.close()
	defer func() {
		res["rows_fed"] = f.rows
		if !canceledAt.IsZero() {
			res["cancel_to_return_s"] = time.Since(canceledAt).Seconds()
		}
	}()

	if *mech == "gen" { // baseline: generate and discard
		for {
			b, err := f.next()
			if err != nil || b == nil {
				return err
			}
			for i := range b {
				f.payload += b[i].payload()
			}
			res["payload_bytes_per_row"] = float64(f.payload) / float64(f.rows)
			if ctx.Err() != nil {
				return ctx.Err()
			}
		}
	}

	db, err := sql.Open("duckdb", "")
	if err != nil {
		return err
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if *tmpDir != "" {
		if _, err := conn.ExecContext(context.Background(), fmt.Sprintf("SET temp_directory='%s'", *tmpDir)); err != nil {
			return err
		}
	}
	if *memLimit != "" {
		if _, err := conn.ExecContext(context.Background(), fmt.Sprintf("SET memory_limit='%s'", *memLimit)); err != nil {
			return err
		}
	}
	var loadErr error
	switch *mech {
	case "app":
		loadErr = loadAppender(ctx, conn, db, f, res)
	case "chunk", "row":
		loadErr = loadTableFunc(ctx, conn, f)
	case "arrow":
		loadErr = loadArrow(ctx, conn, f)
	default:
		return fmt.Errorf("unknown mech %q", *mech)
	}
	verify(res, db)
	return loadErr
}

// verify reports the row count and a few aggregates so runs can be compared.
func verify(res map[string]any, db *sql.DB) {
	var n, nullS0, nullF0 int64
	var sumI0, sumLen, sumT sql.NullInt64
	err := db.QueryRow(`SELECT count(*), sum(i0), count(*) FILTER (s0 IS NULL), count(*) FILTER (f0 IS NULL),
		sum(length(s11)), sum(epoch_us(t0) % 1000000) FROM t`).Scan(&n, &sumI0, &nullS0, &nullF0, &sumLen, &sumT)
	if err != nil {
		res["table"] = "absent or unreadable: " + err.Error()
		return
	}
	res["count"], res["sum_i0"], res["null_s0"], res["null_f0"], res["sum_len_s11"], res["sum_t0_frac"] =
		n, sumI0.Int64, nullS0, nullF0, sumLen.Int64, sumT.Int64
}

func loadAppender(ctx context.Context, conn *sql.Conn, db *sql.DB, f *feed, res map[string]any) error {
	if _, err := conn.ExecContext(ctx, createSQL); err != nil {
		return err
	}
	var loadErr error
	err := conn.Raw(func(dc any) error {
		a, err := duckdb.NewAppenderFromConn(dc.(driver.Conn), "", "t")
		if err != nil {
			return err
		}
		vals := make([]driver.Value, nCols)
		for loadErr == nil {
			b, err := f.next()
			for k := range b {
				r := &b[k]
				for c := 0; c < nS; c++ {
					vals[c] = r.S[c]
				}
				for c := 0; c < nF; c++ {
					vals[nS+c] = r.F[c]
				}
				for c := 0; c < nI; c++ {
					vals[nS+nF+c] = r.I[c]
				}
				for c := 0; c < nT; c++ {
					vals[nS+nF+nI+c] = time.UnixMicro(r.T[c]).UTC()
				}
				for c := 0; c < nB; c++ {
					vals[nS+nF+nI+nT+c] = r.B[c]
				}
				for c := 0; c < nCols; c++ {
					if r.null(c) {
						vals[c] = nil
					}
				}
				if e := a.AppendRow(vals...); e != nil {
					loadErr = e
					break
				}
			}
			if loadErr == nil {
				loadErr = err
			}
			if loadErr == nil && b == nil {
				break
			}
			if loadErr == nil && !*cancelNC && ctx.Err() != nil {
				loadErr = ctx.Err()
			}
		}
		if loadErr != nil && *failAt > 0 {
			var n int64
			db.QueryRow("SELECT count(*) FROM t").Scan(&n)
			res["count_before_close_after_failure"] = n
			if *failClr {
				res["clear_err"] = fmt.Sprint(a.Clear())
			}
		}
		cerr := a.CloseWithCancel(ctx)
		if cerr != nil {
			res["close_err"] = cerr.Error()
		}
		if loadErr == nil {
			loadErr = cerr
		}
		return nil
	})
	if err != nil {
		return err
	}
	return loadErr
}
