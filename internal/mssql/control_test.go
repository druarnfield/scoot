package mssql_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// held is what the server holds for a session: its open transactions and
// the application locks it was granted.
func held(f *testdb.Fixture, spid int64) (transactions, locks int64) {
	rows := f.Query(fmt.Sprintf(`SELECT s.open_transaction_count,
	(SELECT COUNT(*) FROM sys.dm_tran_locks l WHERE l.request_session_id = s.session_id AND l.resource_type = 'APPLICATION' AND l.request_status = 'GRANT')
FROM sys.dm_exec_sessions s WHERE s.session_id = %d`, spid))
	if len(rows) != 1 {
		return 0, 0
	}
	return mssql.Int(rows[0][0]), mssql.Int(rows[0][1])
}

// A statement of the control transaction that waits on another session is
// stopped by its context, in the time a cancelled run has to stop in. The
// transaction runs with XACT_ABORT ON, so the server has then rolled it back
// and let go of its lock; and Commit says so, committing nothing.
func TestACancelledLockWaitTruncateOrSwitchReturnsPromptlyAndEndsTheTransaction(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	bg := context.Background()
	f.Exec("CREATE TABLE " + f.Table("kept") + " (id int NOT NULL)")
	f.Exec("CREATE TABLE " + f.Table("live") + " (id int NOT NULL PRIMARY KEY)")
	f.Exec("INSERT INTO " + f.Table("live") + " VALUES (1), (2)")
	f.Exec("CREATE TABLE " + f.Table("loaded") + " (id int NOT NULL PRIMARY KEY)")
	f.Exec("INSERT INTO " + f.Table("loaded") + " VALUES (7)")
	f.Exec("CREATE TABLE " + f.Table("target") + " (id int NOT NULL PRIMARY KEY)")
	wholeTable := func(table string) string {
		return "SELECT COUNT(*) FROM " + f.Table(table) + " WITH (TABLOCKX, HOLDLOCK)"
	}

	for _, c := range []struct {
		name string
		// block makes another session hold what the statement waits for.
		block func(t *testing.T, holder *testdb.Session)
		wait  func(ctx context.Context, tx *mssql.Tx) error
	}{
		{
			"a lock wait",
			func(t *testing.T, holder *testdb.Session) {
				if granted, err := holder.Lock(bg, "blocker:"+f.Schema, 0); err != nil || !granted {
					t.Fatalf("the blocker's lock: granted %v, %v", granted, err)
				}
			},
			func(ctx context.Context, tx *mssql.Tx) error {
				_, err := tx.Lock(ctx, "blocker:"+f.Schema, time.Minute)
				return err
			},
		},
		{
			"a TRUNCATE",
			func(t *testing.T, holder *testdb.Session) {
				if _, err := holder.Query(bg, wholeTable("live")); err != nil {
					t.Fatal(err)
				}
			},
			func(ctx context.Context, tx *mssql.Tx) error {
				_, err := tx.Exec(ctx, "TRUNCATE TABLE "+f.Table("live"))
				return err
			},
		},
		{
			"a SWITCH",
			func(t *testing.T, holder *testdb.Session) {
				if _, err := holder.Query(bg, wholeTable("target")); err != nil {
					t.Fatal(err)
				}
			},
			func(ctx context.Context, tx *mssql.Tx) error {
				_, err := tx.Exec(ctx, "ALTER TABLE "+f.Table("loaded")+" SWITCH TO "+f.Table("target"))
				return err
			},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			own := "own:" + c.name + ":" + f.Schema
			holder, err := f.Begin(bg)
			if err != nil {
				t.Fatal(err)
			}
			defer holder.Rollback()
			c.block(t, holder)

			tx, err := f.Server().Begin(bg)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if granted, err := tx.Lock(bg, own, 0); err != nil || !granted {
				t.Fatalf("the transaction's own lock: granted %v, %v", granted, err)
			}
			if _, err := tx.Exec(bg, "INSERT INTO "+f.Table("kept")+" VALUES (1)"); err != nil {
				t.Fatal(err)
			}
			rows, err := tx.Query(bg, "SELECT @@SPID AS spid")
			if err != nil {
				t.Fatal(err)
			}
			spid := mssql.Int(rows[0][0])
			if transactions, locks := held(f, spid); transactions != 1 || locks != 1 {
				t.Fatalf("before the wait the server holds %d transactions and %d locks for the session, want 1 and 1", transactions, locks)
			}

			ctx, cancel := context.WithCancel(bg)
			var cancelled time.Time
			time.AfterFunc(500*time.Millisecond, func() { cancelled = time.Now(); cancel() })
			err = c.wait(ctx, tx)
			if cancelled.IsZero() {
				t.Fatalf("the statement did not wait: %v", err)
			}
			if took := time.Since(cancelled); took > 2*time.Second {
				t.Errorf("the statement returned %s after it was cancelled", took)
			}
			if !errors.Is(err, context.Canceled) {
				t.Errorf("error = %v, want one that is context.Canceled", err)
			}
			_ = sqlError(t, err)

			// The server has rolled the transaction back, and its lock is
			// free, with the connection still open.
			if transactions, locks := held(f, spid); transactions != 0 || locks != 0 {
				t.Errorf("after the cancel the server holds %d transactions and %d locks for the session, want none", transactions, locks)
			}
			other, err := f.Begin(bg)
			if err != nil {
				t.Fatal(err)
			}
			defer other.Rollback()
			if granted, err := other.Lock(bg, own, 0); err != nil || !granted {
				t.Errorf("another session asking for the transaction's lock after the cancel: granted %v, %v", granted, err)
			}
			if _, err := tx.Exec(bg, "INSERT INTO "+f.Table("kept")+" VALUES (2)"); err == nil {
				t.Error("the transaction took a statement after one of its statements was cancelled")
			}
			if err := tx.Commit(bg); err == nil {
				t.Error("Commit after a cancelled statement reported no error")
			}
			if n := mssql.Int(f.Query("SELECT COUNT(*) FROM " + f.Table("kept") + " WITH (READPAST)")[0][0]); n != 0 {
				t.Errorf("%d rows of the cancelled transaction were committed", n)
			}
		})
	}
}

// A lock another transaction holds is waited for as long as the caller
// says, and is the caller's when the holder ends within that time.
func TestALockIsWaitedForAndGrantedWhenItsHolderEnds(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	resource := "scoot:test:waited:" + f.Project

	holder, err := f.Server().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if granted, err := holder.Lock(ctx, resource, 0); err != nil || !granted {
		t.Fatalf("the first lock: granted %v, %v", granted, err)
	}
	other, err := f.Server().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Rollback()
	started := time.Now()
	if granted, err := other.Lock(ctx, resource, 400*time.Millisecond); err != nil || granted {
		t.Fatalf("a lock waited 400 ms for while held: granted %v, %v; want refused", granted, err)
	}
	if waited := time.Since(started); waited < 300*time.Millisecond {
		t.Errorf("the wait of 400 ms was given up after %s", waited)
	}
	// A refusal is no error: the transaction goes on.
	time.AfterFunc(300*time.Millisecond, holder.Rollback)
	if granted, err := other.Lock(ctx, resource, 30*time.Second); err != nil || !granted {
		t.Errorf("a lock whose holder ended within the wait: granted %v, %v", granted, err)
	}
	if err := other.Commit(ctx); err != nil {
		t.Errorf("Commit: %v", err)
	}
}

// A statement that waits longer for a lock than the transaction's lock wait
// fails with SQL Server's 1222, which the error says it holds wherever in
// the reply it came.
func TestAStatementThatWaitsPastTheLockWaitFailsWithALockTimeout(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	f.Exec("CREATE TABLE " + f.Table("being_read") + " (id int NOT NULL)")
	reader, err := f.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Rollback()
	if _, err := reader.Query(ctx, "SELECT COUNT(*) FROM "+f.Table("being_read")+" WITH (TABLOCKX, HOLDLOCK)"); err != nil {
		t.Fatal(err)
	}

	tx, err := f.Server().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := tx.SetLockTimeout(ctx, 300*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, "TRUNCATE TABLE "+f.Table("being_read"))
	e := sqlError(t, err)
	if !e.Has(mssql.LockTimeoutNumber) || e.Number != mssql.LockTimeoutNumber {
		t.Errorf("number %d, holds 1222 %t (%s); want the lock timeout", e.Number, e.Has(mssql.LockTimeoutNumber), e.Text)
	}
	if !strings.Contains(e.Text, "(SQL Server error 1222, state ") {
		t.Errorf("the text does not carry the server's number and state: %s", e.Text)
	}
	if err := tx.Commit(ctx); !errors.Is(err, e) {
		t.Errorf("Commit after the lock timeout returned %v, want the statement's error", err)
	}
}

// relay stands between scoot and SQL Server 2019 and passes every byte on,
// until it is told to hold: then what either end sends goes no further, as
// when something between them stops carrying the connection. Told to lag,
// it passes each piece on that long after it came, as a busy machine or
// network might.
type relay struct {
	listener net.Listener
	holding  atomic.Bool
	lag      atomic.Int64
	mu       sync.Mutex
	conns    []net.Conn
}

func newRelay(t *testing.T, to mssql.Config) *relay {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := &relay{listener: listener}
	t.Cleanup(r.close)
	go func() {
		for {
			from, err := listener.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", net.JoinHostPort(to.Host, strconv.Itoa(to.Port)))
			if err != nil {
				from.Close()
				continue
			}
			r.mu.Lock()
			r.conns = append(r.conns, from, server)
			r.mu.Unlock()
			go r.pass(server, from)
			go r.pass(from, server)
		}
	}()
	return r
}

func (r *relay) pass(to, from net.Conn) {
	buf := make([]byte, 32<<10)
	for {
		n, err := from.Read(buf)
		if r.holding.Load() {
			// Nothing is passed on and neither end is told.
			if err != nil {
				return
			}
			continue
		}
		if n > 0 {
			time.Sleep(time.Duration(r.lag.Load()))
			if _, err := to.Write(buf[:n]); err != nil {
				return
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				_ = to.Close()
			}
			return
		}
	}
}

func (r *relay) port() int { return r.listener.Addr().(*net.TCPAddr).Port }

func (r *relay) close() {
	_ = r.listener.Close()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.conns {
		_ = c.Close()
	}
}

// A Commit or a Rollback cannot be cancelled, and the server may never
// answer one. Scoot waits a bounded time for it and then closes the socket
// under the connection: a Commit then says its outcome is not known, and a
// Rollback returns. A cancelled caller waits a moment only.
func TestACommitOrRollbackTheServerDoesNotAnswerEndsWithTheConnectionClosed(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	bg := context.Background()
	f.Exec("CREATE TABLE " + f.Table("unanswered") + " (id int NOT NULL)")

	begin := func(t *testing.T, wait time.Duration) (*mssql.Tx, *relay, int64) {
		t.Helper()
		through := newRelay(t, environment(t))
		srv, err := mssql.Connect(bg, environment(t, func(c *mssql.Config) { c.Port = through.port() }))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(srv.Close)
		srv.EndWait(wait)
		tx, err := srv.Begin(bg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(tx.Rollback)
		if _, err := tx.Exec(bg, "INSERT INTO "+f.Table("unanswered")+" VALUES (1)"); err != nil {
			t.Fatal(err)
		}
		rows, err := tx.Query(bg, "SELECT @@SPID AS spid")
		if err != nil {
			t.Fatal(err)
		}
		return tx, through, mssql.Int(rows[0][0])
	}
	// The server finds the connection gone once the relay lets go of it,
	// and rolls back what the session had open.
	rolledBack := func(t *testing.T, through *relay, spid int64) {
		t.Helper()
		through.close()
		deadline := time.Now().Add(30 * time.Second)
		for {
			if transactions, _ := held(f, spid); transactions == 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the server still holds the session's transaction")
			}
			time.Sleep(100 * time.Millisecond)
		}
		if n := mssql.Int(f.Query("SELECT COUNT(*) FROM " + f.Table("unanswered"))[0][0]); n != 0 {
			t.Errorf("%d rows of the transaction were committed", n)
		}
	}

	t.Run("a Commit, after the time scoot waits", func(t *testing.T) {
		tx, through, spid := begin(t, 700*time.Millisecond)
		through.holding.Store(true)
		started := time.Now()
		err := tx.Commit(bg)
		if took := time.Since(started); took < 500*time.Millisecond || took > 5*time.Second {
			t.Errorf("Commit returned after %s, want after the 700 ms scoot waits", took)
		}
		var unknown *mssql.CommitError
		if !errors.As(err, &unknown) {
			t.Errorf("Commit returned %v (%T), want a *mssql.CommitError: its outcome is not known", err, err)
		}
		rolledBack(t, through, spid)
	})

	t.Run("a Commit whose caller is cancelled", func(t *testing.T) {
		tx, through, spid := begin(t, time.Minute)
		through.holding.Store(true)
		ctx, cancel := context.WithCancel(bg)
		time.AfterFunc(200*time.Millisecond, cancel)
		started := time.Now()
		err := tx.Commit(ctx)
		if took := time.Since(started); took > 5*time.Second {
			t.Errorf("Commit returned %s after it was called, and its caller was cancelled after 200 ms", took)
		}
		var unknown *mssql.CommitError
		if !errors.As(err, &unknown) || !errors.Is(err, context.Canceled) {
			t.Errorf("Commit returned %v (%T), want a *mssql.CommitError that is context.Canceled", err, err)
		}
		rolledBack(t, through, spid)
	})

	t.Run("a Rollback", func(t *testing.T) {
		tx, through, spid := begin(t, 700*time.Millisecond)
		through.holding.Store(true)
		started := time.Now()
		tx.Rollback()
		if took := time.Since(started); took < 500*time.Millisecond || took > 5*time.Second {
			t.Errorf("Rollback returned after %s, want after the 700 ms scoot waits", took)
		}
		rolledBack(t, through, spid)
	})
}

// A keep-alive that is answered late, after the next one was due, is still
// answered: the transaction goes on.
func TestAKeepAliveAnsweredAfterItsIntervalKeepsTheTransaction(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	bg := context.Background()
	through := newRelay(t, environment(t))
	srv, err := mssql.Connect(bg, environment(t, func(c *mssql.Config) { c.Port = through.port() }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	srv.KeepAliveEvery(100 * time.Millisecond)
	tx, err := srv.Begin(bg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tx.Rollback)
	// Each way takes 300 ms: a keep-alive is answered well past its
	// interval, and well within a minute.
	through.lag.Store(int64(300 * time.Millisecond))
	time.Sleep(1500 * time.Millisecond)
	if _, err := tx.Exec(bg, "CREATE TABLE "+f.Table("after_slow_keep_alives")+" (id int)"); err != nil {
		t.Errorf("a statement after slow keep-alives: %v", err)
	}
	if err := tx.Commit(bg); err != nil {
		t.Error(err)
	}
}

// A keep-alive the server does not answer in time fails the transaction as
// a lost connection that names the server, not as a deadline of scoot's
// own: the next statement says so, and how long it waited.
func TestAKeepAliveTheServerDoesNotAnswerIsALostConnection(t *testing.T) {
	t.Parallel()
	testdb.New(t)
	bg := context.Background()
	through := newRelay(t, environment(t))
	srv, err := mssql.Connect(bg, environment(t, func(c *mssql.Config) { c.Port = through.port() }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	srv.EndWait(500 * time.Millisecond)
	srv.KeepAliveEvery(300 * time.Millisecond)
	srv.KeepAliveWait(200 * time.Millisecond)
	tx, err := srv.Begin(bg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tx.Rollback)
	through.holding.Store(true)
	// A keep-alive is sent, and waits on the silent server.
	time.Sleep(400 * time.Millisecond)
	_, err = tx.Exec(bg, "SELECT 1")
	var e *mssql.Error
	if !errors.As(err, &e) {
		t.Fatalf("Exec returned %v (%T), want a *mssql.Error", err, err)
	}
	want := fmt.Sprintf("the connection to the SQL Server at %s:%d was lost", environment(t).Host, through.port())
	want += ": it did not answer a keep-alive within 200ms"
	if !strings.Contains(e.Text, want) || strings.Contains(e.Text, "deadline") {
		t.Errorf("the error says %q, want one that says %q", e.Text, want)
	}
}
