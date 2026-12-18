package mssql_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

func sqlError(t *testing.T, err error) *mssql.Error {
	t.Helper()
	var e *mssql.Error
	if !errors.As(err, &e) {
		t.Fatalf("error is %T (%v), want *mssql.Error", err, err)
	}
	return e
}

func TestAStatementErrorCarriesTheSQLServerNumber(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()

	_, err := f.Server().Exec(ctx, "SELECT 1/0")
	if e := sqlError(t, err); e.Number != 8134 {
		t.Errorf("Exec: number %d (%s), want 8134", e.Number, e.Text)
	}
	_, err = f.Server().Query(ctx, "SELECT * FROM "+f.Table("no_such_table"))
	if e := sqlError(t, err); e.Number != 208 {
		t.Errorf("Query: number %d (%s), want 208", e.Number, e.Text)
	}
}

func TestATransactionCommitsNothingAfterAStatementError(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	f.Exec("CREATE TABLE " + f.Table("kept") + " (id int)")

	tx, err := f.Server().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(ctx, "INSERT INTO "+f.Table("kept")+" VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	_, failure := tx.Exec(ctx, "SELECT 1/0")
	if e := sqlError(t, failure); e.Number != 8134 {
		t.Fatalf("number %d, want 8134", e.Number)
	}
	// Every later statement, and the commit, report the first error.
	if _, err := tx.Exec(ctx, "INSERT INTO "+f.Table("kept")+" VALUES (2)"); !errors.Is(err, failure) {
		t.Errorf("a statement after the error returned %v, want the first error", err)
	}
	if err := tx.Commit(ctx); !errors.Is(err, failure) {
		t.Errorf("Commit after the error returned %v, want the first error", err)
	}
	if n := mssql.Int(f.Query("SELECT COUNT(*) FROM " + f.Table("kept"))[0][0]); n != 0 {
		t.Errorf("%d rows were committed, want 0", n)
	}
}

func TestATransactionCommitsItsStatementsTogether(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()

	tx, err := f.Server().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(ctx, "CREATE TABLE "+f.Table("made")+" (id int)"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO "+f.Table("made")+" VALUES (1), (2)"); err != nil {
		t.Fatal(err)
	}
	// Its own work is visible to it before the commit.
	rows, err := tx.Query(ctx, "SELECT COUNT(*) FROM "+f.Table("made"))
	if err != nil || mssql.Int(rows[0][0]) != 2 {
		t.Fatalf("inside the transaction: %v, %v; want 2 rows", rows, err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if n := mssql.Int(f.Query("SELECT COUNT(*) FROM " + f.Table("made"))[0][0]); n != 2 {
		t.Errorf("%d rows after the commit, want 2", n)
	}
}

func TestALockIsHeldUntilItsTransactionEnds(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	resource := "scoot:test:" + f.Project

	holder, err := f.Server().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if granted, err := holder.Lock(ctx, resource, 0); err != nil || !granted {
		t.Fatalf("the first lock: granted %v, %v", granted, err)
	}
	// The holder goes on to work under XACT_ABORT with the lock held.
	if _, err := holder.Exec(ctx, "CREATE TABLE "+f.Table("under_lock")+" (id int)"); err != nil {
		t.Fatal(err)
	}

	other, err := f.Server().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Rollback()
	start := time.Now()
	if granted, err := other.Lock(ctx, resource, 0); err != nil || granted {
		t.Fatalf("a second lock while held: granted %v, %v; want refused", granted, err)
	}
	if waited := time.Since(start); waited > 5*time.Second {
		t.Errorf("a lock asked for without waiting took %s", waited)
	}
	other.Rollback()

	holder.Rollback()
	after, err := f.Server().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer after.Rollback()
	if granted, err := after.Lock(ctx, resource, 0); err != nil || !granted {
		t.Errorf("a lock after the holder ended: granted %v, %v", granted, err)
	}
}

func TestAnUnreachableInstanceIsAnError(t *testing.T) {
	t.Parallel()
	dir, ok := testdb.ExtensionDir()
	if !ok {
		t.Skip("needs the extension directory")
	}
	ctx := context.Background()
	ext, _ := engine.LockedExtension("mssql")
	db, err := duck.Open(ctx, duck.Options{ExtensionDir: dir, Extensions: []engine.Extension{ext}})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Port 1 on loopback refuses at once.
	_, err = mssql.Connect(ctx, db, "nowhere", mssql.Config{
		Host: "127.0.0.1", Port: 1, Database: "master", User: "nobody", Password: "not-a-password", TrustServerCertificate: true,
	})
	if err == nil {
		t.Fatal("connecting to a closed port succeeded")
	}
	_ = sqlError(t, err)
}
