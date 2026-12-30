package mssql_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A cancelled caller is not kept waiting for a server that never confirms
// the cancel: the driver alone would wait 5 seconds for the confirmation,
// which is the whole of what a stopped run is promised (#510). The relay
// makes the server silent, so no confirmation can arrive.
func TestACancelledStatementTheServerNeverConfirmsReturnsWithoutIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	bg := context.Background()
	const silent = "WAITFOR DELAY '00:00:10'"
	const bound = 3 * time.Second

	connect := func(t *testing.T) (*mssql.Server, *testdb.Relay) {
		t.Helper()
		through := relayed(t)
		srv, err := mssql.Connect(bg, environment(t, func(c *mssql.Config) { c.Port = through.Port() }))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(srv.Close)
		// A Rollback on the silent server is not what is timed here.
		srv.EndWait(500 * time.Millisecond)
		return srv, through
	}
	begin := func(t *testing.T) (*mssql.Tx, *testdb.Relay) {
		t.Helper()
		srv, through := connect(t)
		tx, err := srv.Begin(bg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(tx.Rollback)
		return tx, through
	}
	// The statement is in flight when the server goes silent, and its
	// caller is cancelled then.
	cancelled := func(t *testing.T, through *testdb.Relay, do func(ctx context.Context) error) {
		t.Helper()
		ctx, cancel := context.WithCancel(bg)
		defer cancel()
		at := make(chan time.Time, 1)
		timer := time.AfterFunc(300*time.Millisecond, func() {
			through.Hold()
			at <- time.Now()
			cancel()
		})
		err := do(ctx)
		if timer.Stop() {
			t.Fatalf("the statement ended before it was cancelled: %v", err)
		}
		if took := time.Since(<-at); took > bound {
			t.Errorf("returned %s after the cancellation, want within %s", took, bound)
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v, want one that is context.Canceled", err)
		}
		var e *mssql.Error
		if !errors.As(err, &e) {
			t.Errorf("error is %T, want *mssql.Error", err)
		} else if e.Text != context.Canceled.Error() {
			t.Errorf("the error says %q, want %q", e.Text, context.Canceled.Error())
		}
	}

	t.Run("Server.Exec", func(t *testing.T) {
		srv, through := connect(t)
		cancelled(t, through, func(ctx context.Context) error {
			_, err := srv.Exec(ctx, silent)
			return err
		})
	})

	t.Run("Server.Query", func(t *testing.T) {
		srv, through := connect(t)
		cancelled(t, through, func(ctx context.Context) error {
			_, err := srv.Query(ctx, silent+"; SELECT 1 AS x")
			return err
		})
	})

	t.Run("Tx.Exec", func(t *testing.T) {
		tx, through := begin(t)
		cancelled(t, through, func(ctx context.Context) error {
			_, err := tx.Exec(ctx, silent)
			return err
		})
	})

	t.Run("Tx.Query", func(t *testing.T) {
		tx, through := begin(t)
		cancelled(t, through, func(ctx context.Context) error {
			_, err := tx.Query(ctx, silent+"; SELECT 1 AS x")
			return err
		})
	})

	t.Run("Tx.Lock", func(t *testing.T) {
		holder, err := f.Server().Begin(bg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(holder.Rollback)
		const resource = "scoot-test-unconfirmed-cancel"
		if granted, err := holder.Lock(bg, resource, 0); err != nil || !granted {
			t.Fatalf("the holder's lock: granted %t, %v", granted, err)
		}
		tx, through := begin(t)
		cancelled(t, through, func(ctx context.Context) error {
			granted, err := tx.Lock(ctx, resource, 30*time.Second)
			if granted {
				t.Error("the cancelled lock wait reports the lock granted")
			}
			return err
		})
	})
}
