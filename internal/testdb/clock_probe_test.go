package testdb

// A measurement for issue #470, not a test: it lives on a measuring branch
// only. It times SQL Server's waits by Go's clock, and reads the server's
// own clock beside Go's, on each SQL Server of the suite.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	mssqldb "github.com/microsoft/go-mssqldb"

	"github.com/druarnfield/scoot/internal/mssql"
)

const (
	probeNow   = "DATEDIFF_BIG(microsecond, '19700101', SYSUTCDATETIME())"
	probeTicks = "(SELECT ms_ticks FROM sys.dm_os_sys_info)"
)

type probeSample struct {
	// at is when the wait began, in seconds since the probe began.
	at float64
	// goMS is the wait by Go's monotonic clock, serverMS by the server's
	// SYSUTCDATETIME and ticksMS by its ms_ticks, each around the wait alone.
	goMS, serverMS, ticksMS float64
	note                    string
}

type probe struct {
	t     *testing.T
	name  string
	db    *sql.DB
	began time.Time
	out   *os.File
	mu    sync.Mutex
}

func (p *probe) since() float64 { return time.Since(p.began).Seconds() }

func (p *probe) record(group string, s probeSample) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fmt.Fprintf(p.out, "%s,%s,%.3f,%.3f,%.3f,%.3f,%s\n", p.name, group, s.at, s.goMS, s.serverMS, s.ticksMS, s.note)
}

// many runs a wait on several connections at once, each of them rounds
// times, and reports how long the waits took beside what was asked for.
func (p *probe) many(group string, askedMS float64, workers, rounds int, wait func(ctx context.Context, conn *sql.Conn, worker int) (serverUS, ticks int64, note string, err error)) {
	ctx := context.Background()
	if os.Getenv("SCOOT_MEASURE_CLOCK_SHORT") != "" {
		// To try the probe itself.
		rounds = 1
	}
	var all []probeSample
	var mu sync.Mutex
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			conn, err := p.db.Conn(ctx)
			if err != nil {
				p.t.Errorf("%s %s: %v", p.name, group, err)
				return
			}
			defer conn.Close()
			for r := 0; r < rounds; r++ {
				at := p.since()
				began := time.Now()
				serverUS, ticks, note, err := wait(ctx, conn, w)
				took := time.Since(began)
				if err != nil {
					p.t.Errorf("%s %s: %v", p.name, group, err)
					return
				}
				s := probeSample{at: at, goMS: float64(took.Microseconds()) / 1000, serverMS: float64(serverUS) / 1000, ticksMS: float64(ticks), note: note}
				p.record(group, s)
				mu.Lock()
				all = append(all, s)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(all) == 0 {
		return
	}
	column := func(get func(probeSample) float64) string {
		v := make([]float64, len(all))
		for i, s := range all {
			v[i] = get(s)
		}
		sort.Float64s(v)
		at := func(q float64) float64 { return v[int(q*float64(len(v)-1))] }
		early10, early100 := 0, 0
		for _, x := range v {
			if x < askedMS-10 {
				early10++
			}
			if x < askedMS-100 {
				early100++
			}
		}
		return fmt.Sprintf("min %.1f p5 %.1f p50 %.1f p95 %.1f max %.1f; more than 10 ms early %d, more than 100 ms early %d", v[0], at(0.05), at(0.5), at(0.95), v[len(v)-1], early10, early100)
	}
	p.t.Logf("%s | %s | asked %.0f ms, %d waits\n    by Go's clock:      %s\n    by SYSUTCDATETIME:  %s\n    by ms_ticks:        %s",
		p.name, group, askedMS, len(all),
		column(func(s probeSample) float64 { return s.goMS }),
		column(func(s probeSample) float64 { return s.serverMS }),
		column(func(s probeSample) float64 { return s.ticksMS }))
	// The earliest by Go's clock, whole.
	sort.Slice(all, func(i, j int) bool { return all[i].goMS < all[j].goMS })
	var b strings.Builder
	for i := 0; i < len(all) && i < 8; i++ {
		fmt.Fprintf(&b, " [at %.1fs go %.1f server %.1f ticks %.0f %s]", all[i].at, all[i].goMS, all[i].serverMS, all[i].ticksMS, all[i].note)
	}
	p.t.Logf("%s | %s | the earliest:%s", p.name, group, b.String())
}

// series reads the server's clock beside Go's until it is stopped, and says
// how far apart they were. The server read its clock between the moment the
// statement was sent and the moment its answer was here, so its clock was
// ahead of Go's by at least (its reading - Go's at the answer) and by at most
// (its reading - Go's at the sending), whatever the round trip took.
func (p *probe) series(stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	ctx := context.Background()
	conn, err := p.db.Conn(ctx)
	if err != nil {
		p.t.Errorf("%s clock: %v", p.name, err)
		return
	}
	defer conn.Close()
	type reading struct{ at, least, most, rttMS, ticks, getutcLeast float64 }
	var all []reading
	wall := p.began.UnixMicro()
	q := func(v []float64, q float64) float64 {
		if len(v) == 0 {
			return 0
		}
		return v[int(q*float64(len(v)-1))]
	}
	for {
		select {
		case <-stop:
			if len(all) < 2 {
				return
			}
			var least, most, getutc, rtt []float64
			top, topAt := all[0].least, all[0].at
			for _, r := range all {
				least, most, getutc, rtt = append(least, r.least), append(most, r.most), append(getutc, r.getutcLeast), append(rtt, r.rttMS)
				if r.least > top {
					top, topAt = r.least, r.at
				}
			}
			for _, v := range [][]float64{least, most, getutc, rtt} {
				sort.Float64s(v)
			}
			first, last := all[0], all[len(all)-1]
			p.t.Logf("%s | clock | %d readings over %.0f s; round trip ms: p50 %.1f p95 %.1f max %.1f\n"+
				"    SYSUTCDATETIME ahead of Go's clock by at least, ms: min %.1f p5 %.1f p50 %.1f p95 %.1f p99 %.1f max %.1f (at %.2fs)\n"+
				"    SYSUTCDATETIME ahead of Go's clock by at most, ms:  min %.1f p1 %.1f p5 %.1f p50 %.1f p95 %.1f max %.1f\n"+
				"    GETUTCDATE ahead of Go's clock by at least, ms:     min %.1f p50 %.1f p95 %.1f max %.1f\n"+
				"    ms_ticks advanced %.0f ms in %.0f ms of Go's clock",
				p.name, len(all), last.at-first.at, q(rtt, 0.5), q(rtt, 0.95), q(rtt, 1),
				q(least, 0), q(least, 0.05), q(least, 0.5), q(least, 0.95), q(least, 0.99), q(least, 1), topAt,
				q(most, 0), q(most, 0.01), q(most, 0.05), q(most, 0.5), q(most, 0.95), q(most, 1),
				q(getutc, 0), q(getutc, 0.5), q(getutc, 0.95), q(getutc, 1),
				last.ticks-first.ticks, (last.at-first.at)*1000)
			// How fast ms_ticks ran in each ten seconds: its milliseconds to
			// one second of Go's clock.
			var b strings.Builder
			from := all[0]
			for _, r := range all {
				if r.at-from.at >= 10 {
					fmt.Fprintf(&b, " %.0fs:%.0f", from.at, (r.ticks-from.ticks)/(r.at-from.at))
					from = r
				}
			}
			p.t.Logf("%s | clock | ms_ticks to a second of Go's clock, each ten seconds:%s", p.name, b.String())
			// Two seconds of it, whole, around where it was furthest ahead.
			b.Reset()
			for _, r := range all {
				if r.at >= topAt-1.5 && r.at <= topAt+0.5 {
					fmt.Fprintf(&b, " %.3f:%+.0f..%+.0f", r.at, r.least, r.most)
				}
			}
			p.t.Logf("%s | clock | at:least..most ahead, around where it was furthest ahead:%s", p.name, b.String())
			return
		default:
		}
		var serverUS, getutcMS, ticks int64
		began := time.Now()
		err := conn.QueryRowContext(ctx, "SELECT "+probeNow+", DATEDIFF_BIG(millisecond, '19700101', GETUTCDATE()), "+probeTicks).Scan(&serverUS, &getutcMS, &ticks)
		rtt := time.Since(began)
		if err != nil {
			p.t.Errorf("%s clock: %v", p.name, err)
			return
		}
		// Go's wall clock from its monotonic one: a step of the runner's
		// wall clock is not in it.
		sent := wall + began.Sub(p.began).Microseconds()
		here := sent + rtt.Microseconds()
		r := reading{at: began.Sub(p.began).Seconds(), least: float64(serverUS-here) / 1000, most: float64(serverUS-sent) / 1000,
			rttMS: float64(rtt.Microseconds()) / 1000, ticks: float64(ticks), getutcLeast: float64(getutcMS) - float64(here)/1000}
		all = append(all, r)
		p.mu.Lock()
		fmt.Fprintf(p.out, "%s,clock,%.4f,%.3f,%.3f,%.3f,%.0f,%.1f\n", p.name, r.at, r.least, r.most, r.rttMS, r.ticks, r.getutcLeast)
		p.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
}

func TestMeasureTheServersClock(t *testing.T) {
	dir := os.Getenv("SCOOT_MEASURE_CLOCK")
	if dir == "" {
		t.Skip("a measurement: set SCOOT_MEASURE_CLOCK to the folder its readings go to")
	}
	phase := os.Getenv("SCOOT_MEASURE_CLOCK_PHASE")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, server := range []struct {
		name string
		cfg  func(string) (mssql.Config, bool)
	}{{"2019", MSSQL}, {"2017", MSSQL2017}} {
		t.Run(server.name, func(t *testing.T) {
			t.Parallel()
			cfg, have := server.cfg("tempdb")
			if !have {
				t.Fatal("no such server is named")
			}
			db, err := openSQLServer(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			db.SetMaxOpenConns(40)
			out, err := os.Create(filepath.Join(dir, "clock-"+phase+"-"+server.name+".csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer out.Close()
			p := &probe{t: t, name: server.name + " " + phase, db: db, began: time.Now(), out: out}
			ctx := context.Background()

			var version string
			if err := db.QueryRowContext(ctx, "SELECT @@VERSION").Scan(&version); err != nil {
				t.Fatal(err)
			}
			t.Logf("%s | %s", p.name, strings.Join(strings.Fields(version), " "))
			if rows, err := queryOn(ctx, db, "SELECT cpu_count, scheduler_count, ms_ticks, cpu_ticks, sqlserver_start_time, affinity_type_desc, virtual_machine_type_desc, container_type_desc = CAST(NULL AS int) FROM sys.dm_os_sys_info"); err == nil {
				t.Logf("%s | sys.dm_os_sys_info (cpu_count, scheduler_count, ms_ticks, cpu_ticks, start, affinity, virtual machine): %v", p.name, rows)
			} else {
				t.Logf("%s | sys.dm_os_sys_info: %v", p.name, err)
			}

			stop, done := make(chan struct{}), make(chan struct{})
			go p.series(stop, done)

			waitfor := func(delay string) func(context.Context, *sql.Conn, int) (int64, int64, string, error) {
				return func(ctx context.Context, conn *sql.Conn, _ int) (serverUS, ticks int64, note string, err error) {
					err = conn.QueryRowContext(ctx, "DECLARE @a bigint = "+probeNow+", @t bigint = "+probeTicks+"; WAITFOR DELAY '"+delay+"'; SELECT "+probeNow+" - @a, "+probeTicks+" - @t").Scan(&serverUS, &ticks)
					return serverUS, ticks, "", err
				}
			}
			p.many("WAITFOR DELAY 4 s", 4000, 4, 15, waitfor("00:00:04"))
			p.many("WAITFOR DELAY 1 s", 1000, 4, 30, waitfor("00:00:01"))
			p.many("WAITFOR DELAY 400 ms", 400, 4, 75, waitfor("00:00:00.400"))

			// One session holds a lock for each waiting connection.
			holder, err := db.Conn(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer holder.Close()
			resource := fmt.Sprintf("scoot:clock:%s:%d:", server.name, time.Now().UnixNano())
			table := fmt.Sprintf("tempdb.dbo.scoot_clock_%d", time.Now().UnixNano())
			for w := 0; w < 4; w++ {
				if _, err := holder.ExecContext(ctx, fmt.Sprintf("EXEC sp_getapplock @Resource = N'%s%d', @LockMode = 'Exclusive', @LockOwner = 'Session'", resource, w)); err != nil {
					t.Fatal(err)
				}
			}
			applock := func(timeoutMS int) func(context.Context, *sql.Conn, int) (int64, int64, string, error) {
				return func(ctx context.Context, conn *sql.Conn, w int) (serverUS, ticks int64, note string, err error) {
					var rc int64
					err = conn.QueryRowContext(ctx, fmt.Sprintf("DECLARE @a bigint = "+probeNow+", @t bigint = "+probeTicks+", @rc int; EXEC @rc = sp_getapplock @Resource = N'%s%d', @LockMode = 'Exclusive', @LockOwner = 'Session', @LockTimeout = %d; SELECT "+probeNow+" - @a, "+probeTicks+" - @t, @rc", resource, w, timeoutMS)).Scan(&serverUS, &ticks, &rc)
					if err == nil && rc != -1 {
						err = fmt.Errorf("sp_getapplock returned %d, want -1", rc)
					}
					return serverUS, ticks, "", err
				}
			}
			p.many("sp_getapplock @LockTimeout = 400", 400, 4, 75, applock(400))
			p.many("sp_getapplock @LockTimeout = 2000", 2000, 4, 15, applock(2000))

			// A statement behind a table lock, under SET LOCK_TIMEOUT: error 1222.
			if _, err := holder.ExecContext(ctx, "CREATE TABLE "+table+" (id int NOT NULL); BEGIN TRANSACTION; INSERT INTO "+table+" WITH (TABLOCKX) VALUES (1)"); err != nil {
				t.Fatal(err)
			}
			defer func() {
				_, _ = holder.ExecContext(ctx, "IF @@TRANCOUNT > 0 ROLLBACK; DROP TABLE IF EXISTS "+table)
			}()
			p.many("SET LOCK_TIMEOUT 400", 400, 4, 75, func(ctx context.Context, conn *sql.Conn, _ int) (int64, int64, string, error) {
				var n int64
				err := conn.QueryRowContext(ctx, "SET LOCK_TIMEOUT 400; SELECT COUNT(*) FROM "+table).Scan(&n)
				var refused mssqldb.Error
				if errors.As(err, &refused) && refused.Number == 1222 {
					return 0, 0, "", nil
				}
				return 0, 0, "", fmt.Errorf("the statement behind the lock: %v, want error 1222", err)
			})

			if os.Getenv("SCOOT_MEASURE_CLOCK_SHORT") == "" {
				p.many("sp_getapplock @LockTimeout = 60000", 60000, 4, 1, applock(60000))
			}

			close(stop)
			<-done
		})
	}
}
