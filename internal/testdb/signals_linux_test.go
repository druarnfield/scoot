package testdb

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/oracle"
)

// signalEvery is how often the probe signals, and signalRuns how many times
// each path runs under it (ADR 0009).
const (
	signalEvery = 50 * time.Millisecond
	signalRuns  = 10
)

// signalEveryThread sends SIGURG, the signal Go preempts a goroutine with, to
// every thread of the process at each tick, DuckDB's threads among them,
// until the test ends. It returns the count of rounds sent so far.
func signalEveryThread(t *testing.T) *atomic.Int64 {
	t.Helper()
	var rounds atomic.Int64
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		tick := time.NewTicker(signalEvery)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
			}
			threads, err := os.ReadDir("/proc/self/task")
			if err != nil {
				t.Errorf("the process's threads: %v", err)
				return
			}
			for _, thread := range threads {
				tid, err := strconv.Atoi(thread.Name())
				if err != nil {
					t.Errorf("a thread's id: %v", err)
					return
				}
				// A thread may have ended since it was listed.
				if err := unix.Tgkill(os.Getpid(), tid, unix.SIGURG); err != nil && !errors.Is(err, unix.ESRCH) {
					t.Errorf("signal thread %d: %v", tid, err)
					return
				}
			}
			rounds.Add(1)
		}
	}()
	t.Cleanup(func() {
		close(stop)
		<-stopped
	})
	return &rounds
}

// pollInterrupted waits in poll() on a pipe nothing is written to, as C code
// waits on a socket, and says whether a signal ended the wait.
func pollInterrupted(t *testing.T) bool {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	_, err = unix.Poll([]unix.PollFd{{Fd: int32(r.Fd()), Events: unix.POLLIN}}, int((20 * signalEvery).Milliseconds()))
	if err != nil && !errors.Is(err, unix.EINTR) {
		t.Fatalf("poll: %v", err)
	}
	return err != nil
}

// Go stops a goroutine that has run too long by sending its thread SIGURG,
// and no path of scoot's to a database may take that for a failure: the
// mssql extension did, and lost connections at random (ADR 0009). Each path
// waits on its server while every thread of the process is signalled, and
// must pass every time. Not parallel: the signals reach the whole process.
//
// It is here because no other package may import both drivers' packages.
func TestEveryPathToADatabaseTakesThePreemptionSignal(t *testing.T) {
	if strings.Contains(os.Getenv("GODEBUG"), "asyncpreemptoff=1") {
		t.Fatalf("the test binary runs with GODEBUG=%q: asynchronous preemption is off", os.Getenv("GODEBUG"))
	}
	f := New(t)
	o := NewOracle(t)
	rounds := signalEveryThread(t)
	// The probe can fail: a wait that signals do interrupt is interrupted.
	if !pollInterrupted(t) {
		t.Fatal("poll() was not interrupted: the probe's signals do not arrive")
	}

	db, err := duck.Open(context.Background(), duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	pause := o.Table("PAUSE")
	o.Admin("CREATE FUNCTION " + pause + " RETURN NUMBER IS BEGIN DBMS_SESSION.SLEEP(0.3); RETURN 0; END;")
	o.Dropping("FUNCTION " + pause)
	f.Exec("CREATE TABLE " + f.Table("control") + " (id int NOT NULL)")
	paths := []struct {
		name string
		run  func(ctx context.Context, i int) error
	}{
		{"a go-ora read", func(ctx context.Context, i int) error { return readOracle(ctx, db, i, pause) }},
		{"a go-mssqldb read", func(ctx context.Context, i int) error { return readSQLServer(ctx, db, i) }},
		{"the control transaction", func(ctx context.Context, i int) error { return control(ctx, f, i) }},
		{"a bulk load", func(ctx context.Context, i int) error { return load(ctx, db, f, i) }},
	}
	// The paths run beside each other; the runs of one, one after another.
	var all sync.WaitGroup
	defer all.Wait()
	for _, p := range paths {
		all.Add(1)
		go func() {
			defer all.Done()
			passed, fewest, began := 0, int64(1<<62), time.Now()
			for i := range signalRuns {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				before := rounds.Load()
				err := p.run(ctx, i)
				cancel()
				fewest = min(fewest, rounds.Load()-before)
				if err != nil {
					t.Errorf("%s, run %d of %d: %v", p.name, i+1, signalRuns, err)
					continue
				}
				passed++
			}
			t.Logf("%s: %d of %d passed in %s, each signalled %d times or more", p.name, passed, signalRuns, time.Since(began).Round(time.Second), fewest)
			if fewest < 5 {
				t.Errorf("%s: a run was signalled only %d times: it did not wait on the server long enough to show anything", p.name, fewest)
			}
		}()
	}
}

// wantRows holds what a path moved to what it had to move.
func wantRows(got, want int64, err error) error {
	if err == nil && got != want {
		err = fmt.Errorf("%d rows, want %d", got, want)
	}
	return err
}

// readOracle connects and reads rows in the middle of which Oracle stops
// three times, in the function pause.
func readOracle(ctx context.Context, db *duck.DB, i int, pause string) error {
	cfg, _ := Oracle()
	d, err := oracle.Connect(ctx, db, cfg)
	if err != nil {
		return err
	}
	defer d.Close()
	query := "SELECT LEVEL AS N, CASE WHEN MOD(LEVEL, 10000) = 0 THEN " + pause + " ELSE 1 END AS P, RPAD('x', 100, 'x') AS T FROM DUAL CONNECT BY LEVEL <= 30000"
	columns, err := d.QueryColumns(ctx, query)
	if err != nil {
		return err
	}
	n, err := d.StageQuery(ctx, fmt.Sprintf("from_oracle_%d", i), query, columns)
	return wantRows(n, 30_000, err)
}

// readSQLServer connects and reads rows SQL Server is a while in starting.
func readSQLServer(ctx context.Context, db *duck.DB, i int) error {
	cfg, _ := MSSQL(Database())
	s, err := mssql.OpenSession(ctx, db, cfg)
	if err != nil {
		return err
	}
	defer s.Close()
	n, err := s.Stage(ctx, fmt.Sprintf("from_sql_server_%d", i), `WAITFOR DELAY '00:00:00.700';
SELECT TOP (100000) a.object_id AS id, REPLICATE(N'x', 100) AS name FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b`, make([]bool, 2))
	return wantRows(n, 100_000, err)
}

// control takes a lock another session holds for a while, writes a row after
// a silent statement, and commits.
func control(ctx context.Context, f *Fixture, i int) error {
	resource := "signals:" + f.Schema
	holder, err := f.Begin(ctx)
	if err != nil {
		return err
	}
	defer holder.Rollback()
	if granted, err := holder.Lock(ctx, resource, 0); err != nil || !granted {
		return fmt.Errorf("the other session's lock: granted %v, %w", granted, err)
	}
	tx, err := f.Server().Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	release := time.AfterFunc(400*time.Millisecond, holder.Rollback)
	defer release.Stop()
	if granted, err := tx.Lock(ctx, resource, time.Minute); err != nil || !granted {
		return fmt.Errorf("the lock: granted %v, %w", granted, err)
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf("WAITFOR DELAY '00:00:00.400'; INSERT INTO %s VALUES (%d)", f.Table("control"), i)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	rows, err := f.Server().Query(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE id = %d", f.Table("control"), i))
	if err != nil {
		return err
	}
	return wantRows(mssql.Int(rows[0][0]), 1, nil)
}

// load is a bulk load over two connections, each of whose copies the server
// is a while in answering: the table's trigger waits.
func load(ctx context.Context, db *duck.DB, f *Fixture, i int) error {
	table := fmt.Sprintf("loaded_%d", i)
	for _, ddl := range []string{
		"CREATE TABLE " + f.Table(table) + " (id bigint NOT NULL, name nvarchar(100) NULL)",
		"CREATE TRIGGER " + f.Table(table+"_waits") + " ON " + f.Table(table) + " AFTER INSERT AS WAITFOR DELAY '00:00:00.500'",
	} {
		if _, err := f.Server().Exec(ctx, ddl); err != nil {
			return err
		}
	}
	n, err := f.Server().Load(ctx, db, mssql.Load{
		Database: Database(), Schema: f.Schema, Table: table, Columns: []string{"id", "name"},
		Query: "SELECT i AS id, repeat('x', 50) AS name FROM range(200000) AS r(i)", Rows: 200_000, Connections: 2,
	})
	if err := wantRows(n, 200_000, err); err != nil {
		return err
	}
	rows, err := f.Server().Query(ctx, "SELECT COUNT_BIG(*) FROM "+f.Table(table))
	if err != nil {
		return err
	}
	return wantRows(mssql.Int(rows[0][0]), 200_000, nil)
}
