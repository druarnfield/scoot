package mssql_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A cancelled statement can be answered in the moment scoot closes its
// connection: the driver then returns a result, and no error, on a socket
// that is closed. No real statement can be made to do that when a test asks:
// it is a race between the last piece of the server's reply and the half
// second running out. So the driver's call is stood in for here by one that
// returns no error once the socket is closed, which is all scoot sees of it.

// answeredAfterTheCut stands for the driver's call: it returns no error, a
// good while after the caller was cancelled and so after the socket was
// closed.
func answeredAfterTheCut(ctx context.Context, cancel func()) func() error {
	return func() error {
		cancel()
		<-ctx.Done()
		time.Sleep(1200 * time.Millisecond)
		return nil
	}
}

// In a transaction the statement is then an error all the same, and the
// transaction is dead: its connection is closed, so the server rolls it back,
// and a COMMIT sent on it would say only that its outcome is not known.
func TestAStatementOfATransactionAnsweredAsItsConnectionWasClosedFailsTheTransaction(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	bg := context.Background()
	f.Exec("CREATE TABLE " + f.Table("answered") + " (id int NOT NULL)")
	tx, err := f.Server().Begin(bg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tx.Rollback)
	if _, err := tx.Exec(bg, "INSERT INTO "+f.Table("answered")+" VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(bg, "SELECT @@SPID AS spid")
	if err != nil {
		t.Fatal(err)
	}
	spid := mssql.Int(rows[0][0])

	ctx, cancel := context.WithCancel(bg)
	defer cancel()
	err = tx.Sent(ctx, answeredAfterTheCut(ctx, cancel))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("the statement returned %v, want an error that is context.Canceled: its connection was closed", err)
	}
	var e *mssql.Error
	if !errors.As(err, &e) || e.Text != context.Canceled.Error() {
		t.Errorf("the error is %T and says %q, want an *mssql.Error that says %q", err, err, context.Canceled.Error())
	}
	if _, again := tx.Exec(bg, "SELECT 1 AS x"); !errors.Is(again, err) {
		t.Errorf("the next statement returned %v, want the first statement's error", again)
	}
	committed := tx.Commit(bg)
	if !errors.Is(committed, err) {
		t.Errorf("Commit returned %v, want the statement's error", committed)
	}
	var unknown *mssql.CommitError
	if errors.As(committed, &unknown) {
		t.Errorf("Commit returned a *mssql.CommitError (%v): a COMMIT was sent", committed)
	}
	// The server finds the connection gone and rolls back.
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
	if n := mssql.Int(f.Query("SELECT COUNT(*) FROM " + f.Table("answered"))[0][0]); n != 0 {
		t.Errorf("%d rows of the transaction were committed", n)
	}
}

// Outside a transaction the statement's result stands: the server answered
// it. Its connection is closed, though, and is not handed to the next
// statement.
func TestAStatementAnsweredAsItsConnectionWasClosedDoesNotLeaveThatConnectionInThePool(t *testing.T) {
	t.Parallel()
	testdb.New(t)
	bg := context.Background()
	srv, err := mssql.Connect(bg, environment(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithCancel(bg)
	defer cancel()
	if err := srv.Run(ctx, answeredAfterTheCut(ctx, cancel)); err != nil {
		t.Fatalf("the statement the server answered returned %v, want its result", err)
	}
	// Each of these takes the pool's one idle connection, which would be
	// the closed one.
	for i := range 3 {
		if _, err := srv.Query(bg, "SELECT 1 AS x"); err != nil {
			t.Fatalf("statement %d after it: %v", i+1, err)
		}
	}
}
