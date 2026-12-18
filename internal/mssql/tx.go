package mssql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// Tx is one transaction on a connection of its own. It runs with XACT_ABORT
// ON. After any statement error it is dead: every later statement and Commit
// return that error, and nothing is committed.
//
// A Tx sends a trivial statement about once a minute while it is idle, so
// nothing between scoot and the server drops the connection for silence.
type Tx struct {
	s    *Server
	conn *sql.Conn

	mu sync.Mutex
	// failed is the first statement error; the transaction is rolled back
	// and no COMMIT is ever sent after it.
	failed error
	// abortOn records that XACT_ABORT is on. Locks are taken before it is:
	// reading a lock's result under XACT_ABORT kills the transaction.
	abortOn bool
	done    bool
	stop    chan struct{}
	// inFlight is set when the caller of a statement was cancelled and
	// went on without it: it is closed when the statement ends. Until then
	// the connection is busy, and the transaction is dead.
	inFlight <-chan struct{}
}

// ran notes how a statement ended: any error kills the transaction.
func (tx *Tx) ran(err error, left <-chan struct{}) error {
	if err != nil && tx.failed == nil {
		tx.failed = err
	}
	if left != nil {
		tx.inFlight = left
	}
	return err
}

// keepAliveEvery is how often an idle transaction sends a trivial statement.
const keepAliveEvery = time.Minute

// ErrFinished is returned by a statement on a transaction that was already
// committed or rolled back.
var ErrFinished = errors.New("the transaction is finished")

// Begin opens a transaction on a dedicated connection.
func (s *Server) Begin(ctx context.Context) (*Tx, error) {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, asError(err)
	}
	if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
		rollback(conn)
		conn.Close()
		return nil, asError(err)
	}
	tx := &Tx{s: s, conn: conn, stop: make(chan struct{})}
	go tx.keepAlive()
	return tx, nil
}

func (tx *Tx) keepAlive() {
	every := tx.s.keepAliveEvery
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-tx.stop:
			return
		case <-tick.C:
			// Busy means a statement is in flight, which is traffic enough.
			if !tx.mu.TryLock() {
				continue
			}
			if !tx.done && tx.failed == nil {
				ctx, cancel := context.WithTimeout(context.Background(), keepAliveEvery)
				_, err, left := queryOn(ctx, tx.s.db, tx.conn, tx.s.name, "SELECT 1 AS alive")
				// ran records a failure in the transaction; the next
				// statement reports it.
				_ = tx.ran(err, left)
				cancel()
			}
			tx.mu.Unlock()
		}
	}
}

// ready reports why the transaction can take no statement, if it cannot.
func (tx *Tx) ready() error {
	if tx.done {
		return ErrFinished
	}
	return tx.failed
}

// Lock takes a transaction-owned exclusive application lock, waiting up to
// wait for it, and reports whether it was granted. It is held until the
// transaction ends. Locks must be taken before any other statement.
func (tx *Tx) Lock(ctx context.Context, resource string, wait time.Duration) (bool, error) {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if err := tx.ready(); err != nil {
		return false, err
	}
	if tx.abortOn {
		return false, errors.New("a lock must be taken before the transaction's first statement")
	}
	// The result is read as a row: a plain EXEC reports success whether the
	// lock was granted or not.
	rows, err, left := queryOn(ctx, tx.s.db, tx.conn, tx.s.name, fmt.Sprintf(
		"DECLARE @r int; EXEC @r = sp_getapplock @Resource = %s, @LockMode = 'Exclusive', @LockOwner = 'Transaction', @LockTimeout = %d; SELECT @r AS rc",
		sqltext.NString(resource), wait.Milliseconds()))
	if tx.ran(err, left) != nil {
		return false, err
	}
	if len(rows) != 1 {
		tx.failed = &Error{Text: "the lock request returned no result"}
		return false, tx.failed
	}
	granted, err := lockResult(Int(rows[0][0]))
	if err != nil {
		tx.failed = err
	}
	return granted, err
}

// lockResult reads sp_getapplock's return code: 0 and 1 are a lock granted,
// -1 is a wait that timed out, which with no wait means another holder. Any
// other code is the request itself failing, and says nothing about who
// holds the lock.
func lockResult(rc int64) (granted bool, err error) {
	switch {
	case rc >= 0:
		return true, nil
	case rc == -1:
		return false, nil
	}
	reason := map[int64]string{-2: "the request was cancelled", -3: "the request was chosen as a deadlock victim", -999: "a parameter was not valid or the call failed"}[rc]
	if reason == "" {
		reason = "a code SQL Server does not document"
	}
	return false, &Error{Text: fmt.Sprintf("sp_getapplock returned %d: %s", rc, reason)}
}

// LockTimeoutNumber is the SQL Server error of a statement that waited
// longer for a lock than the session's LOCK_TIMEOUT.
const LockTimeoutNumber = 1222

// SetLockTimeout bounds how long each later statement of the transaction
// waits for a lock: one that waits longer fails with error 1222 and the
// transaction is dead. Whoever holds the lock is left alone. The setting
// lasts for the transaction: the connection is reset when it is released.
func (tx *Tx) SetLockTimeout(ctx context.Context, wait time.Duration) error {
	_, err := tx.Exec(ctx, fmt.Sprintf("SET LOCK_TIMEOUT %d", wait.Milliseconds()))
	return err
}

// abort turns XACT_ABORT on before the first statement that is not a lock.
func (tx *Tx) abort(ctx context.Context) error {
	if tx.abortOn {
		return nil
	}
	if _, err, left := execOn(ctx, tx.s.db, tx.conn, tx.s.name, "SET XACT_ABORT ON"); tx.ran(err, left) != nil {
		return err
	}
	tx.abortOn = true
	return nil
}

// Exec runs a statement that returns no rows, in the transaction.
func (tx *Tx) Exec(ctx context.Context, tsql string) (int64, error) {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if err := tx.ready(); err != nil {
		return 0, err
	}
	if err := tx.abort(ctx); err != nil {
		tx.failed = err
		return 0, err
	}
	n, err, left := execOn(ctx, tx.s.db, tx.conn, tx.s.name, tsql)
	return n, tx.ran(err, left)
}

// Query runs a statement and returns all its rows, in the transaction.
func (tx *Tx) Query(ctx context.Context, tsql string) ([][]any, error) {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if err := tx.ready(); err != nil {
		return nil, err
	}
	if err := tx.abort(ctx); err != nil {
		tx.failed = err
		return nil, err
	}
	rows, err, left := queryOn(ctx, tx.s.db, tx.conn, tx.s.name, tsql)
	return rows, tx.ran(err, left)
}

// Alive runs a trivial statement and reports whether the transaction, and so
// every lock it holds, is still there.
func (tx *Tx) Alive(ctx context.Context) error {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if err := tx.ready(); err != nil {
		return err
	}
	_, err, left := queryOn(ctx, tx.s.db, tx.conn, tx.s.name, "SELECT 1 AS alive")
	return tx.ran(err, left)
}

// Commit commits. After a statement error it rolls back and returns that
// error: a COMMIT sent then would report success and commit nothing. An
// error of the COMMIT itself is a *CommitError, and so is a COMMIT whose
// cancelled caller went on without its answer.
func (tx *Tx) Commit(ctx context.Context) error {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.done {
		return ErrFinished
	}
	if tx.failed != nil {
		tx.finish()
		return tx.failed
	}
	// A cancelled caller goes on without a COMMIT the server is silent on,
	// as it does without any other statement: whether it landed is then not
	// known, which is what a CommitError says.
	_, err, left := duck.Await(ctx, tx.s.db, func() (struct{}, error) {
		_, err := tx.conn.ExecContext(ctx, "COMMIT")
		return struct{}{}, err
	})
	tx.inFlight = left
	tx.finish()
	if err != nil {
		return &CommitError{Err: asError(err)}
	}
	return nil
}

// CommitError is the error of a COMMIT that was sent: the server's answer
// was an error, or never came. Whether the transaction committed is not
// known from it; the caller finds out by reading what the transaction
// wrote. A Commit that sent nothing returns the statement error as it is.
type CommitError struct {
	Err error
}

func (e *CommitError) Error() string { return e.Err.Error() }
func (e *CommitError) Unwrap() error { return e.Err }

// Rollback rolls back and releases the connection. It is safe to call on a
// finished transaction, so it can be deferred.
func (tx *Tx) Rollback() {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if !tx.done {
		tx.finish()
	}
}

// finish rolls back whatever is open and releases the connection. After a
// commit the rollback finds nothing to do.
//
// A connection still busy with a statement left running cannot be rolled back
// yet: that is done when the statement ends, and finish does not wait for
// it. Until then SQL Server keeps the transaction and its locks, unless the
// process ends first, which rolls it back too.
func (tx *Tx) finish() {
	tx.done = true
	close(tx.stop)
	if tx.inFlight == nil {
		rollback(tx.conn)
		tx.conn.Close()
		return
	}
	release := tx.s.db.Hold()
	gone := make(chan struct{})
	_ = tx.s.left(nil, gone)
	go func() {
		defer release()
		defer close(gone)
		<-tx.inFlight
		rollback(tx.conn)
		tx.conn.Close()
	}()
}
