package duck

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// LeaveAfter is how long a cancelled statement is waited for before its
// caller goes on without it.
const LeaveAfter = 500 * time.Millisecond

// LeftRunning is the error of a statement whose caller was cancelled and went
// on without it. It unwraps to the context's error.
type LeftRunning struct {
	Cause error
}

func (e *LeftRunning) Error() string {
	return fmt.Sprintf("%v: the statement did not stop within %s of being cancelled and was left to end on its own", e.Cause, LeaveAfter)
}

func (e *LeftRunning) Unwrap() error { return e.Cause }

// Await runs do, a statement under ctx, and returns what it returns.
//
// Cancelling a statement stops it only when the extension running it next
// looks: one waiting on a server that sends nothing, for a lock or for the
// first row of a slow query, does not look until the server answers. So when
// ctx is cancelled and do has not returned LeaveAfter later, Await returns
// a *LeftRunning error and a channel that is closed when do does return; do
// carries on until then, and the DuckDB stays open for it. The channel is
// nil when do was waited for.
func Await[T any](ctx context.Context, db *DB, do func() (T, error)) (T, error, <-chan struct{}) {
	type result struct {
		v   T
		err error
	}
	release := db.hold()
	done := make(chan result, 1)
	left := make(chan struct{})
	go func() {
		defer release()
		defer close(left)
		v, err := do()
		done <- result{v, err}
	}()
	select {
	case r := <-done:
		return r.v, cancelled(ctx, r.err), nil
	case <-ctx.Done():
	}
	wait := time.NewTimer(LeaveAfter)
	defer wait.Stop()
	select {
	case r := <-done:
		return r.v, cancelled(ctx, r.err), nil
	case <-wait.C:
		var zero T
		return zero, &LeftRunning{Cause: context.Cause(ctx)}, left
	}
}

// hold keeps the DuckDB open until the returned function is called.
func (db *DB) hold() (release func()) {
	db.mu.Lock()
	db.held++
	db.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			db.mu.Lock()
			db.held--
			closeNow := db.held == 0 && db.closing
			db.mu.Unlock()
			if closeNow {
				db.DB.Close()
			}
		})
	}
}

// Hold keeps the DuckDB open, whatever Close is called meanwhile, until the
// returned function is called: for work that goes on after a statement was
// left running.
func (db *DB) Hold() (release func()) { return db.hold() }

// Busy reports whether a statement is in flight under Await, or the DuckDB
// is otherwise held open.
func (db *DB) Busy() bool {
	db.mu.Lock()
	defer db.mu.Unlock()
	return db.held > 0
}

// Close closes the DuckDB. While a statement left running is still in flight
// it returns at once, and the DuckDB closes when the last one ends.
func (db *DB) Close() error {
	db.mu.Lock()
	if db.held > 0 {
		db.closing = true
		db.mu.Unlock()
		return nil
	}
	db.mu.Unlock()
	return db.DB.Close()
}

// cancelled makes the error of a statement that failed under a cancelled
// context say so: the driver reports some of them as a bare interrupt.
func cancelled(ctx context.Context, err error) error {
	if err == nil || ctx.Err() == nil || errors.Is(err, ctx.Err()) {
		return err
	}
	return fmt.Errorf("%w\n%w", ctx.Err(), err)
}
