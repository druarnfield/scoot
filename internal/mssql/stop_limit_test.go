package mssql_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// What tidies up after a stop has one limit as a whole (#511): each piece
// has a time of its own, and none of them lasts past the limit, counted from
// the cancel. A piece's context ends half a second before the limit: a
// statement in flight then has the half second scoot gives the server to
// confirm a cancel, and is over by the limit, its connection closed.
//
// The times are exact, and the clock is the test's own (testing/synctest): it
// moves only when everything in a subtest waits, so no timer is late however
// busy the machine is, and a limit counted from any other moment than the
// cancel gives another time (#559).
func TestWhatTidiesUpAfterAStopEndsAtTheStopsLimit(t *testing.T) {
	t.Parallel()
	subtest := func(name string, test func(t *testing.T)) {
		t.Run(name, func(t *testing.T) { synctest.Test(t, test) })
	}
	left := func(t *testing.T, ctx context.Context) time.Duration {
		t.Helper()
		by, ok := ctx.Deadline()
		if !ok {
			t.Fatal("the context of a piece of the clean-up has no deadline")
		}
		return time.Until(by)
	}

	subtest("a piece that fits has its own time", func(t *testing.T) {
		run, cancel := context.WithCancel(context.Background())
		run, release := mssql.WithStopLimit(run, time.Minute)
		defer release()
		cancel()
		piece, done := mssql.AfterStop(run, 2*time.Second)
		defer done()
		if err := piece.Err(); err != nil {
			t.Fatalf("the piece's context is already over: %v", err)
		}
		if got := left(t, piece); got != 2*time.Second {
			t.Errorf("the piece has %s, want its own 2s", got)
		}
		if err := mssql.StopGaveUp(run); err != nil {
			t.Errorf("a stop whose limit has not come gives up what is left: %v", err)
		}
	})

	subtest("a piece that would pass the limit ends half a second before it", func(t *testing.T) {
		run, cancel := context.WithCancel(context.Background())
		run, release := mssql.WithStopLimit(run, 2*time.Second)
		defer release()
		cancel()
		time.Sleep(600 * time.Millisecond)
		piece, done := mssql.AfterStop(run, 2*time.Second)
		defer done()
		if got := left(t, piece); got != 900*time.Millisecond {
			t.Errorf("0.6s after the cancel of a run with a limit of 2s the piece has %s, want 0.9s: what is left, less the half second a statement in flight has to end in", got)
		}
		if err := mssql.StopGaveUp(run); err != nil {
			t.Errorf("a stop with 1.4s left gives up what is left: %v", err)
		}
	})

	subtest("a piece that starts in the last half second has no time", func(t *testing.T) {
		run, cancel := context.WithCancel(context.Background())
		run, release := mssql.WithStopLimit(run, time.Second)
		defer release()
		cancel()
		time.Sleep(600 * time.Millisecond)
		piece, done := mssql.AfterStop(run, 2*time.Second)
		defer done()
		if piece.Err() == nil {
			t.Error("the piece's context is live 0.6s after the cancel of a run with a limit of 1s: a statement of it could end after the limit")
		}
		want := "a stopped run has 1 seconds for what it has left to do, and they are used up"
		if err := mssql.StopGaveUp(run); err == nil || err.Error() != want {
			t.Errorf("what is left is given up with %v, want %q", err, want)
		}
	})

	subtest("a piece that starts after the limit has no time", func(t *testing.T) {
		run, cancel := context.WithCancel(context.Background())
		run, release := mssql.WithStopLimit(run, 100*time.Millisecond)
		defer release()
		cancel()
		time.Sleep(300 * time.Millisecond)
		piece, done := mssql.AfterStop(run, 2*time.Second)
		defer done()
		if piece.Err() == nil {
			t.Error("the piece's context is live 0.3s after the cancel of a run with a limit of 0.1s")
		}
		want := "a stopped run has 0.1 seconds for what it has left to do, and they are used up"
		if err := mssql.StopGaveUp(run); err == nil || err.Error() != want {
			t.Errorf("what is left is given up with %v, want %q", err, want)
		}
	})

	subtest("the limit counts from the cancel, not from the first piece", func(t *testing.T) {
		run, cancel := context.WithCancel(context.Background())
		run, release := mssql.WithStopLimit(run, 2*time.Second)
		defer release()
		cancel()
		time.Sleep(600 * time.Millisecond)
		piece, done := mssql.AfterStop(run, time.Minute)
		defer done()
		if got := left(t, piece); got != 900*time.Millisecond {
			t.Errorf("the first piece, 0.6s after the cancel, has %s of a limit of 2s, want 0.9s", got)
		}
	})

	// The drop of what a failed pipeline run made has half a minute, and
	// the run may be stopped during it.
	subtest("a piece begun before the stop ends at the limit of a stop that comes meanwhile", func(t *testing.T) {
		run, cancel := context.WithCancel(context.Background())
		run, release := mssql.WithStopLimit(run, 800*time.Millisecond)
		defer release()
		piece, done := mssql.AfterStop(run, time.Minute)
		defer done()
		time.Sleep(100 * time.Millisecond)
		if err := piece.Err(); err != nil {
			t.Fatalf("the piece's context is over before any stop: %v", err)
		}
		cancel()
		stopped := time.Now()
		select {
		case <-piece.Done():
			if took := time.Since(stopped); took != 300*time.Millisecond {
				t.Errorf("the piece ended %s after the stop, want 0.3s after: half a second before its limit of 0.8s", took)
			}
		case <-time.After(5 * time.Second):
			t.Error("the piece goes on 5s after the stop of a run with a limit of 0.8s")
		}
	})

	subtest("a run with no limit gives each piece its own time", func(t *testing.T) {
		run, cancel := context.WithCancel(context.Background())
		cancel()
		piece, done := mssql.AfterStop(run, 2*time.Second)
		defer done()
		if got := left(t, piece); got != 2*time.Second {
			t.Errorf("the piece has %s, want its own 2s", got)
		}
		if err := mssql.StopGaveUp(run); err != nil {
			t.Errorf("a run with no limit gives up what is left: %v", err)
		}
	})

	subtest("a run that was not stopped has passed no limit", func(t *testing.T) {
		run, release := mssql.WithStopLimit(context.Background(), time.Millisecond)
		defer release()
		time.Sleep(20 * time.Millisecond)
		if err := mssql.StopGaveUp(run); err != nil {
			t.Errorf("a run nobody cancelled gives up what is left: %v", err)
		}
	})
}

// The rollback of a transaction cannot be cancelled, and a server that says
// nothing never answers it. Outside a stop scoot waits for it as long as it
// waits for any commit or rollback. In a stop the wait ends at the stop's
// limit (#511): the socket is closed, and the server rolls back by itself.
func TestTheRollbackOfAStoppedRunOnAServerThatSaysNothingEndsAtTheStopsLimit(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	bg := context.Background()
	f.Exec("CREATE TABLE " + f.Table("stopped") + " (id int NOT NULL)")

	// begin opens a transaction that has written a row, on a server behind
	// a relay, under a run with a stop limit.
	begin := func(t *testing.T, endWait, limit time.Duration) (tx *mssql.Tx, through *testdb.Relay, cancel func(), spid int64) {
		t.Helper()
		through = relayed(t)
		srv, err := mssql.Connect(bg, environment(t, func(c *mssql.Config) { c.Port = through.Port() }))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(srv.Close)
		srv.EndWait(endWait)
		run, cancel := context.WithCancel(bg)
		t.Cleanup(cancel)
		run, release := mssql.WithStopLimit(run, limit)
		t.Cleanup(release)
		tx, err = srv.Begin(run)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(tx.Rollback)
		if _, err := tx.Exec(run, "INSERT INTO "+f.Table("stopped")+" VALUES (1)"); err != nil {
			t.Fatal(err)
		}
		rows, err := tx.Query(run, "SELECT @@SPID AS spid")
		if err != nil {
			t.Fatal(err)
		}
		return tx, through, cancel, mssql.Int(rows[0][0])
	}
	// The server finds the connection gone once the relay lets go of it,
	// and rolls back what the session had open.
	rolledBack := func(t *testing.T, through *testdb.Relay, spid int64) {
		t.Helper()
		through.Close()
		for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
			if transactions, _ := held(f, spid); transactions == 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the server still holds the session's transaction")
			}
		}
		if rows := f.Query("SELECT COUNT(*) FROM " + f.Table("stopped")); mssql.Int(rows[0][0]) != 0 {
			t.Errorf("the table holds %d rows, want none: the transaction was to roll back", mssql.Int(rows[0][0]))
		}
	}

	t.Run("in a stop the wait ends at the limit", func(t *testing.T) {
		tx, through, cancel, spid := begin(t, 30*time.Second, 1500*time.Millisecond)
		through.Hold()
		cancel()
		start := time.Now()
		tx.Rollback()
		if took := time.Since(start); took > 3*time.Second || took < time.Second {
			t.Errorf("Rollback returned after %s, want at the stop's limit of 1.5s", took)
		}
		rolledBack(t, through, spid)
	})

	// A pipeline run fails on a server that says nothing, and the run is
	// stopped while the rollback of its control transaction waits.
	t.Run("a stop that comes while the rollback waits ends the wait at its limit", func(t *testing.T) {
		tx, through, cancel, spid := begin(t, 30*time.Second, 1500*time.Millisecond)
		through.Hold()
		var stopped time.Time
		time.AfterFunc(500*time.Millisecond, func() {
			stopped = time.Now()
			cancel()
		})
		tx.Rollback()
		if stopped.IsZero() {
			t.Fatal("Rollback returned before the stop, on a server that says nothing")
		}
		if took := time.Since(stopped); took > 3*time.Second || took < time.Second {
			t.Errorf("Rollback returned %s after the stop, want at the stop's limit of 1.5s", took)
		}
		rolledBack(t, through, spid)
	})

	t.Run("after the limit there is no wait", func(t *testing.T) {
		tx, through, cancel, spid := begin(t, 30*time.Second, 300*time.Millisecond)
		through.Hold()
		cancel()
		time.Sleep(500 * time.Millisecond)
		start := time.Now()
		tx.Rollback()
		if took := time.Since(start); took > time.Second {
			t.Errorf("Rollback returned after %s, want at once: the stop's limit had passed", took)
		}
		rolledBack(t, through, spid)
	})

	t.Run("in a stop a server that answers is waited for", func(t *testing.T) {
		tx, through, cancel, spid := begin(t, 30*time.Second, 10*time.Second)
		cancel()
		start := time.Now()
		tx.Rollback()
		if took := time.Since(start); took > 3*time.Second {
			t.Errorf("Rollback returned after %s on a server that answers", took)
		}
		// Rolled back by the ROLLBACK, with the relay still carrying.
		if transactions, _ := held(f, spid); transactions != 0 {
			t.Error("the server still holds the session's transaction after a Rollback it answered")
		}
		through.Close()
	})

	t.Run("outside a stop the wait does not shorten", func(t *testing.T) {
		tx, through, _, spid := begin(t, 2*time.Second, 200*time.Millisecond)
		through.Hold()
		start := time.Now()
		tx.Rollback()
		if took := time.Since(start); took < 1800*time.Millisecond || took > 5*time.Second {
			t.Errorf("Rollback returned after %s, want the 2s a rollback is waited for: nothing was stopped", took)
		}
		rolledBack(t, through, spid)
	})

	t.Run("outside a stop the wait of a commit does not shorten", func(t *testing.T) {
		tx, through, _, spid := begin(t, 2*time.Second, 200*time.Millisecond)
		through.Hold()
		start := time.Now()
		err := tx.Commit(bg)
		var unknown *mssql.CommitError
		if took := time.Since(start); took < 1800*time.Millisecond || took > 5*time.Second {
			t.Errorf("Commit returned after %s, want the 2s a commit is waited for: nothing was stopped", took)
		}
		if !errors.As(err, &unknown) {
			t.Errorf("Commit returned %v, want a *mssql.CommitError", err)
		}
		rolledBack(t, through, spid)
	})
}
