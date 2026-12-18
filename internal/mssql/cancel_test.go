package mssql_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The extension cannot interrupt a statement SQL Server is silent on: one
// that waits for a lock, or works a long time before its first row. A
// cancelled caller is not kept waiting for it.
func TestACancelledStatementTheServerIsSilentOnReturnsWithoutIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	const silent = "WAITFOR DELAY '00:00:10'"
	const bound = 3 * time.Second

	cancelled := func(t *testing.T, do func(ctx context.Context) error) {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(200*time.Millisecond, cancel)
		started := time.Now()
		err := do(ctx)
		if took := time.Since(started); took > bound {
			t.Errorf("returned %s after starting, want within %s of the cancellation", took, bound)
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v, want one that is context.Canceled", err)
		}
		var e *mssql.Error
		if !errors.As(err, &e) {
			t.Errorf("error is %T, want *mssql.Error", err)
		}
	}

	t.Run("a statement on a pooled connection", func(t *testing.T) {
		cancelled(t, func(ctx context.Context) error {
			_, err := f.Server().Exec(ctx, silent)
			return err
		})
		cancelled(t, func(ctx context.Context) error {
			_, err := f.Server().Query(ctx, silent+"; SELECT 1 AS x")
			return err
		})
	})

	t.Run("an extract", func(t *testing.T) {
		cancelled(t, func(ctx context.Context) error {
			_, err := f.Server().Stage(ctx, "silent_"+f.Schema, silent+"; SELECT 1 AS x")
			return err
		})
	})

	t.Run("a statement in a transaction, which then rolls back without it", func(t *testing.T) {
		ctx := context.Background()
		f.Exec("CREATE TABLE " + f.Table("t") + " (id int NOT NULL)")
		tx, err := f.Server().Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO "+f.Table("t")+" VALUES (1)"); err != nil {
			t.Fatal(err)
		}
		cancelled(t, func(ctx context.Context) error {
			_, err := tx.Exec(ctx, silent)
			return err
		})
		if _, err := tx.Exec(ctx, "INSERT INTO "+f.Table("t")+" VALUES (2)"); err == nil {
			t.Error("the transaction took a statement after one was left behind")
		}
		if err := tx.Commit(ctx); err == nil {
			t.Error("the transaction committed after a statement was left behind")
		}
		started := time.Now()
		tx.Rollback()
		if took := time.Since(started); took > time.Second {
			t.Errorf("Rollback took %s", took)
		}
		// When the server lets go of the statement, the transaction is
		// rolled back: nothing of it stays.
		deadline := time.Now().Add(30 * time.Second)
		for {
			rows, err := f.Server().Query(ctx, "SELECT COUNT(*) FROM "+f.Table("t")+" WITH (READPAST)")
			if err != nil {
				t.Fatal(err)
			}
			locked, err := f.Server().Query(ctx, "SELECT COUNT(*) FROM sys.dm_tran_locks WHERE resource_type = 'OBJECT' AND resource_database_id = DB_ID() AND resource_associated_entity_id = OBJECT_ID(N'"+f.Table("t")+"')")
			if err != nil {
				t.Fatal(err)
			}
			if mssql.Int(locked[0][0]) == 0 {
				if n := mssql.Int(rows[0][0]); n != 0 {
					t.Errorf("%d rows of the cancelled transaction were committed", n)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the cancelled transaction still holds its locks")
			}
			time.Sleep(250 * time.Millisecond)
		}
	})
}

func TestAnIdleTransactionKeepsItsConnectionInUse(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir, _ := testdb.ExtensionDir()
	cfg, _ := testdb.MSSQL(testdb.Database())
	ctx := context.Background()
	ext, _ := engine.LockedExtension("mssql")
	db, err := duck.Open(ctx, duck.Options{ExtensionDir: dir, Extensions: []engine.Extension{ext}})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	srv, err := mssql.Connect(ctx, db, "kept", cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	srv.KeepAliveEvery(200 * time.Millisecond)

	tx, err := srv.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	rows, err := tx.Query(ctx, "SELECT @@SPID AS spid")
	if err != nil {
		t.Fatal(err)
	}
	spid := mssql.Int(rows[0][0])
	lastRequest := func() time.Time {
		t.Helper()
		rows := f.Query(fmt.Sprintf("SELECT last_request_start_time FROM sys.dm_exec_sessions WHERE session_id = %d", spid))
		if len(rows) != 1 {
			t.Fatalf("session %d is gone", spid)
		}
		return mssql.Time(rows[0][0])
	}

	// The transaction is given nothing to do, and its session still sends
	// statements.
	before := lastRequest()
	time.Sleep(1500 * time.Millisecond)
	if after := lastRequest(); !after.After(before) {
		t.Errorf("the idle transaction's session last sent a statement at %s, and at %s a while later: it sent nothing", before, after)
	}
	// It is the same transaction still.
	if _, err := tx.Exec(ctx, "CREATE TABLE "+f.Table("after_idle")+" (id int)"); err != nil {
		t.Errorf("a statement after the idle time: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Error(err)
	}
}
