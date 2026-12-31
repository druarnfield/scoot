package mssql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	mssqldb "github.com/microsoft/go-mssqldb"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// Tx is one transaction on a connection of its own, pinned from the
// instance's pool (ADR 0014). It runs with XACT_ABORT ON from before its
// first statement. After any statement error it is dead: every later
// statement and Commit return that error, and nothing is committed.
//
// A statement is stopped by cancelling its own context: the driver tells
// the server, and the statement returns promptly. Where the server confirmed
// the cancel, under XACT_ABORT ON it has then rolled the transaction back and
// let go of its locks. Where it did not within cancelGrace, the statement
// returns with the connection closed (sent), and the server rolls back and
// lets go of the locks once it sees that and has undone the work, which may
// be after the statement returned. The transaction's own context is never
// cancelled.
//
// A Tx sends a trivial statement about once a minute while it is idle, so
// nothing between scoot and the server drops the connection for silence.
type Tx struct {
	s    *Server
	conn *sql.Conn
	// socket is the connection's own, closed under a Commit or a Rollback
	// the server does not answer, and under any statement whose cancel the
	// server does not confirm.
	socket *socket
	tx     *sql.Tx
	// begun is the context the transaction was begun under. It says whether
	// the run it belongs to was stopped, and when that stop's limit comes.
	begun context.Context

	mu sync.Mutex
	// failed is the first statement error. No COMMIT is ever sent after it.
	failed error
	done   bool
	stop   chan struct{}
}

// sent runs do, which sends one statement of the transaction, and notes how
// it ended (ran). A caller who is cancelled is not kept waiting for the
// server to confirm the cancel: after cancelGrace the socket is closed
// (cutUnconfirmed), at which the server rolls the transaction back, and the
// transaction is dead whatever the statement returned.
func (tx *Tx) sent(ctx context.Context, do func() error) error {
	ended := cutUnconfirmed(ctx, tx.socket, cancelGrace)
	err := do()
	if ended() && err == nil {
		err = errUnanswered
	}
	return tx.ran(ctx, err)
}

// ran notes how a statement ended, and words its error: any error kills the
// transaction.
func (tx *Tx) ran(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	err = tx.s.failed(ctx, err, reading)
	if tx.failed == nil {
		tx.failed = err
	}
	return err
}

// keepAliveEvery is how often an idle transaction sends a trivial statement.
const keepAliveEvery = time.Minute

// keepAliveWait is how long a keep-alive may go unanswered before the
// connection is taken as lost. It is not the interval: a keep-alive answered
// late, after the next was due, is still answered.
const keepAliveWait = time.Minute

// ErrFinished is returned by a statement on a transaction that was already
// committed or rolled back.
var ErrFinished = errors.New("the transaction is finished")

// Begin opens a transaction on a dedicated connection.
func (s *Server) Begin(ctx context.Context) (*Tx, error) {
	conn, err := s.conn(ctx)
	if err != nil {
		return nil, err
	}
	// The transaction outlives the context it was begun under: scoot ends
	// it itself, and the driver races when a transaction's context is
	// cancelled (ADR 0014). A cancel while it is being begun cuts the socket.
	// The socket is found now: while a statement runs on the connection
	// nothing else can ask the connection for it.
	socket := s.sockets.under(conn)
	var begun *sql.Tx
	err = ended(ctx, socket, s.endWait, cancelGrace, func() (err error) {
		begun, err = conn.BeginTx(context.WithoutCancel(ctx), nil)
		return err
	})
	if err != nil {
		if begun != nil {
			_ = begun.Rollback()
		}
		s.release(conn, err)
		return nil, s.failed(ctx, err, reading)
	}
	tx := &Tx{s: s, conn: conn, socket: socket, tx: begun, begun: ctx, stop: make(chan struct{})}
	// First, before any lock: no statement of the transaction runs without
	// it. Sent as a batch with no parameters, or it is undone when the
	// statement returns.
	if err := tx.sent(ctx, func() (err error) {
		_, err = execOn(ctx, begun, "SET XACT_ABORT ON")
		return err
	}); err != nil {
		tx.finish()
		return nil, err
	}
	go tx.keepAlive(context.WithoutCancel(ctx))
	return tx, nil
}

// cancelGrace is how long a statement, a Commit, a Rollback or a begin in
// flight is given to be answered once its caller is cancelled. A stopped run
// is promised about 5 seconds, which the driver's own wait for a cancel to be
// confirmed would use up.
const cancelGrace = 500 * time.Millisecond

// errUnanswered is the error of a statement, a Commit, a Rollback or a begin
// the server did not answer in the time scoot waits.
var errUnanswered = errors.New("the server did not answer, and scoot closed the connection")

// ended runs do, which begins or ends a transaction on the connection the
// socket is under and cannot be given a context to stop it by. It waits for
// it as long as wait, or for grace past the end of ctx; then it closes the
// socket, at which do returns: closing the connection would wait as do does.
// What do asked of the server may then have been done or not.
func ended(ctx context.Context, socket *socket, wait, grace time.Duration, do func() error) error {
	done := make(chan error, 1)
	go func() { done <- do() }()
	limit := time.NewTimer(wait)
	defer limit.Stop()
	select {
	case err := <-done:
		return err
	case <-limit.C:
	case <-ctx.Done():
		moment := time.NewTimer(grace)
		defer moment.Stop()
		select {
		case err := <-done:
			return err
		case <-moment.C:
		case <-limit.C:
		}
	}
	socket.cut()
	if err := <-done; err == nil {
		// It was answered as the socket closed.
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%w: %w", context.Cause(ctx), errUnanswered)
	}
	return errUnanswered
}

// keepAlive runs until the transaction ends. begun is the context it was
// begun under, for its trace, and is never cancelled.
func (tx *Tx) keepAlive(begun context.Context) {
	every, wait := tx.s.keepAliveEvery, tx.s.keepAliveWait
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
				ctx, cancel := context.WithTimeout(context.Background(), wait)
				_, err := queryOn(ctx, tx.tx, "SELECT 1 AS alive")
				if err != nil && ctx.Err() != nil {
					// No caller cancelled it: the server did not answer.
					err = &Error{Text: fmt.Sprintf("the connection to the SQL Server at %s was lost: it did not answer a keep-alive within %s", tx.s.cfg.address(), wait), Cause: err}
				}
				// ran records a failure in the transaction; the next
				// statement reports it.
				_ = tx.ran(begun, err)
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
// transaction ends. A lock that was not granted is no error, and the
// transaction goes on.
func (tx *Tx) Lock(ctx context.Context, resource string, wait time.Duration) (bool, error) {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if err := tx.ready(); err != nil {
		return false, err
	}
	duck.Trace(ctx, fmt.Sprintf("EXEC sp_getapplock @Resource = %s, @LockMode = 'Exclusive', @LockOwner = 'Transaction', @LockTimeout = %d", sqltext.NString(resource), wait.Milliseconds()))
	// Called as a procedure, and read from its return status: a plain EXEC
	// reports success whether the lock was granted or not.
	var status mssqldb.ReturnStatus
	err := tx.sent(ctx, func() error {
		_, err := tx.tx.ExecContext(ctx, "sp_getapplock",
			sql.Named("Resource", resource), sql.Named("LockMode", "Exclusive"),
			sql.Named("LockOwner", "Transaction"), sql.Named("LockTimeout", wait.Milliseconds()), &status)
		return err
	})
	// The error is read before the status: a cancelled lock wait leaves the
	// status at 0, which would read as a lock granted.
	if err != nil {
		return false, err
	}
	granted, err := lockResult(int64(status))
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
// longer for a lock than the session's LOCK_TIMEOUT: see LockTimedOut.
const LockTimeoutNumber = 1222

// LockTimedOut reports whether the error is of a statement that waited too
// long for a lock. The number need not be the first of its reply.
func LockTimedOut(err error) bool {
	var sqlErr *Error
	return errors.As(err, &sqlErr) && sqlErr.Has(LockTimeoutNumber)
}

// deadlockNumber is the SQL Server error of a statement that was ended to
// break a deadlock.
const deadlockNumber = 1205

// DeadlockVictim reports whether the error is of a statement that SQL Server
// ended to break a deadlock. The number need not be the first of its reply.
func DeadlockVictim(err error) bool {
	var sqlErr *Error
	return errors.As(err, &sqlErr) && sqlErr.Has(deadlockNumber)
}

// SetLockTimeout bounds how long each later statement of the transaction
// waits for a lock: one that waits longer fails with error 1222 and the
// transaction is dead. Whoever holds the lock is left alone. It is sent as
// a batch with no parameters, so the setting lasts for the transaction: the
// connection is reset before it is used again.
func (tx *Tx) SetLockTimeout(ctx context.Context, wait time.Duration) error {
	_, err := tx.Exec(ctx, fmt.Sprintf("SET LOCK_TIMEOUT %d", wait.Milliseconds()))
	return err
}

// Exec runs a statement that returns no rows, in the transaction.
func (tx *Tx) Exec(ctx context.Context, tsql string) (n int64, err error) {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if err := tx.ready(); err != nil {
		return 0, err
	}
	duck.Trace(ctx, tsql)
	err = tx.sent(ctx, func() (err error) {
		n, err = execOn(ctx, tx.tx, tsql)
		return err
	})
	return n, err
}

// Query runs a statement and returns all its rows, in the transaction.
func (tx *Tx) Query(ctx context.Context, tsql string) (rows [][]any, err error) {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if err := tx.ready(); err != nil {
		return nil, err
	}
	duck.Trace(ctx, tsql)
	err = tx.sent(ctx, func() (err error) {
		rows, err = queryOn(ctx, tx.tx, tsql)
		return err
	})
	return rows, err
}

// Alive runs a trivial statement and reports whether the transaction, and so
// every lock it holds, is still there.
func (tx *Tx) Alive(ctx context.Context) error {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if err := tx.ready(); err != nil {
		return err
	}
	return tx.sent(ctx, func() (err error) {
		_, err = queryOn(ctx, tx.tx, "SELECT 1 AS alive")
		return err
	})
}

// Commit commits. After a statement error it rolls back and returns that
// error: no COMMIT is sent after one. An error of the COMMIT itself is a
// *CommitError, and so is a COMMIT the server did not answer in the time
// scoot waits for it, or within a moment of the caller being cancelled.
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
	tx.done = true
	close(tx.stop)
	err := ended(ctx, tx.socket, tx.s.endWait, cancelGrace, tx.tx.Commit)
	if err != nil {
		discard(tx.conn)
	}
	_ = tx.conn.Close()
	if err != nil {
		// The context that was cancelled is the caller's, not the
		// commit's: the error says what became of the commit.
		return &CommitError{Err: tx.s.failed(context.WithoutCancel(ctx), err, reading)}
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

// finish rolls back whatever is open and releases the connection. A
// rollback the server does not answer in time ends with the socket closed,
// at which the server rolls the transaction back itself. In a stop that time
// ends at the stop's limit (WithStopLimit), with no moment more, whether the
// stop came before the rollback or while it waited: the rollback is the same
// one, whoever carries it out. The connection of a transaction that failed is
// closed, not used again: what state the session is in is not known.
func (tx *Tx) finish() {
	tx.done = true
	close(tx.stop)
	// The stop may be there already, or come while the rollback waits.
	limit, release := atStopLimit(tx.begun)
	defer release()
	err := ended(limit, tx.socket, tx.s.endWait, 0, tx.tx.Rollback)
	if err == nil {
		err = tx.failed
	}
	if err != nil {
		discard(tx.conn)
	}
	_ = tx.conn.Close()
}
