package mssql_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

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

// environment is where SQL Server 2019 is. The test is skipped when none is
// named.
func environment(t *testing.T, change ...func(*mssql.Config)) mssql.Config {
	t.Helper()
	cfg, have := testdb.MSSQL(testdb.Database())
	if !have {
		t.Skipf("needs SQL Server 2019: set %s, or run `make test-integration`", testdb.EnvMSSQLPassword)
	}
	for _, c := range change {
		c(&cfg)
	}
	return cfg
}

// Connect fails when the instance cannot be reached, refuses the login or
// presents a certificate that is not accepted, and its error says which.
func TestConnectFailsWhenTheInstanceCannotBeConnectedToAndSaysWhy(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	_, err := mssql.Connect(ctx, environment(t, func(c *mssql.Config) { c.Password = "not-the-password" }))
	e := sqlError(t, err)
	if !mssql.LoginRefused(err) || e.Number != 18456 || !strings.Contains(e.Text, "refused the login") {
		t.Errorf("a wrong password: %v; want the server's 18456, worded as a refused login", err)
	}
	for name, change := range map[string]func(c *mssql.Config){
		// Port 1 on loopback refuses at once.
		"a closed port":       func(c *mssql.Config) { c.Port = 1 },
		"an unknown host":     func(c *mssql.Config) { c.Host = "no-such-host.invalid" },
		"an unknown database": func(c *mssql.Config) { c.Database = "scoot_no_such_database" },
	} {
		_, err := mssql.Connect(ctx, environment(t, change))
		if err == nil || mssql.LoginRefused(err) || !strings.HasPrefix(err.Error(), "could not connect to the SQL Server at ") {
			t.Errorf("%s: %v; want could not connect, and no refused login", name, err)
		}
		_ = sqlError(t, err)
	}
	_, err = mssql.Connect(ctx, environment(t, func(c *mssql.Config) { c.TrustServerCertificate = false }))
	for _, want := range []string{"could not connect to the SQL Server at ", "x509:", "trust_server_certificate: true"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("a certificate that is not trusted: the error does not hold %q: %v", want, err)
		}
	}
}

// A server that takes the connection and then says nothing holds the
// driver's login, which does not look at the context. Scoot holds the socket
// and closes it when the caller is cancelled: for an environment, and for a
// source's session.
func TestConnectingToAServerThatSaysNothingStopsWhenCancelled(t *testing.T) {
	t.Parallel()
	for name, connect := range map[string]func(context.Context, mssql.Config) error{
		"an environment": func(ctx context.Context, cfg mssql.Config) error {
			_, err := mssql.Connect(ctx, cfg)
			return err
		},
		"a source": func(ctx context.Context, cfg mssql.Config) error {
			_, err := mssql.OpenSession(ctx, openDuck(t), cfg)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			silent, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer silent.Close()
			go func() {
				for {
					conn, err := silent.Accept()
					if err != nil {
						return
					}
					defer conn.Close()
				}
			}()
			ctx, cancel := context.WithCancel(context.Background())
			var cancelled time.Time
			time.AfterFunc(300*time.Millisecond, func() { cancelled = time.Now(); cancel() })
			err = connect(ctx, environment(t, func(c *mssql.Config) {
				c.Host, c.Port = "127.0.0.1", silent.Addr().(*net.TCPAddr).Port
			}))
			if cancelled.IsZero() {
				t.Fatalf("connecting returned before it was cancelled: %v", err)
			}
			if took := time.Since(cancelled); took > 2*time.Second {
				t.Errorf("connecting returned %s after it was cancelled", took)
			}
			if !errors.Is(err, context.Canceled) {
				t.Errorf("error = %v, want one that is context.Canceled", err)
			}
			_ = sqlError(t, err)
		})
	}
}

// A load table made through the driver is loaded through it, on SQL Server
// 2019 and on 2017.
func TestATableMadeOnTheInstanceIsLoadedOn2019AndOn2017(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	servers := map[string]func(t *testing.T) *mssql.Server{
		"2019": func(t *testing.T) *mssql.Server { return f.Server() },
		"2017": func(t *testing.T) *mssql.Server {
			f.SQLServer2017()
			cfg, _ := testdb.MSSQL2017(testdb.Database())
			srv, err := mssql.Connect(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(srv.Close)
			return srv
		},
	}
	for name, connect := range servers {
		t.Run(name, func(t *testing.T) {
			srv := connect(t)
			if _, err := srv.Exec(ctx, "CREATE TABLE "+f.Table("made")+" (id int NOT NULL, name nvarchar(20) NULL, amount decimal(9,2) NULL, city varchar(20) NULL)"); err != nil {
				t.Fatal(err)
			}
			n, err := srv.Load(ctx, openDuck(t), mssql.Load{Database: testdb.Database(), Schema: f.Schema, Table: "made", Columns: []string{"id", "name", "amount", "city"}, Rows: 3, Connections: 4,
				Query: "SELECT * FROM (VALUES (1, 'één', 1.50::DECIMAL(9,2), 'Zürich'), (2, '二', NULL, NULL), (3, NULL, -0.25::DECIMAL(9,2), 'x')) AS v(id, name, amount, city)"})
			if err != nil || n != 3 {
				t.Fatalf("Load: %d rows, %v; want 3", n, err)
			}
			rows, err := srv.Query(ctx, "SELECT id, name, amount, city FROM "+f.Table("made")+" ORDER BY id")
			if err != nil {
				t.Fatal(err)
			}
			got := fmt.Sprint(rows)
			if want := "[[1 één 1.50 Zürich] [2 二 <nil> <nil>] [3 <nil> -0.25 x]]"; got != want {
				t.Errorf("the table holds %s, want %s", got, want)
			}
			if _, err := srv.Exec(ctx, "DROP TABLE "+f.Table("made")); err != nil {
				t.Error(err)
			}
		})
	}
}

// No error text of a statement on the environment holds a password, a
// statement or a cell value: it says the server, the server's number and
// message, and no more. The server's message is passed on as it is (spec
// #209).
func TestNoServerErrorTextHoldsAPasswordAStatementOrACellValue(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	const secret = "Zq7-hidden-Pw9"
	holdsNone := func(t *testing.T, err error, hidden ...string) {
		t.Helper()
		if err == nil {
			t.Fatal("no error")
		}
		_ = sqlError(t, err)
		for _, text := range append(hidden, environment(t).Password, "SELECT", "select ", "INSERT", "TRUNCATE", "sp_getapplock") {
			if text != "" && strings.Contains(err.Error(), text) {
				t.Errorf("the error holds %q: %v", text, err)
			}
		}
	}
	t.Run("a refused login", func(t *testing.T) {
		_, err := mssql.Connect(ctx, environment(t, func(c *mssql.Config) { c.Password = secret }))
		holdsNone(t, err, secret)
	})
	t.Run("a server that is not there", func(t *testing.T) {
		_, err := mssql.Connect(ctx, environment(t, func(c *mssql.Config) { c.Password, c.Port = secret, 1 }))
		holdsNone(t, err, secret)
	})
	t.Run("a certificate that is not trusted", func(t *testing.T) {
		_, err := mssql.Connect(ctx, environment(t, func(c *mssql.Config) { c.Password, c.TrustServerCertificate = secret, false }))
		holdsNone(t, err, secret)
	})

	f.Exec("CREATE TABLE " + f.Table("hidden") + " (id int NOT NULL, word nvarchar(40) NOT NULL, n int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("hidden") + " VALUES (1, N'cell-value-9431', 0)")
	srv := f.Server()
	t.Run("a statement the server refuses", func(t *testing.T) {
		_, err := srv.Exec(ctx, "INSERT INTO "+f.Table("hidden")+" VALUES (2, N'literal-5512', 1) WHERE word = = N'literal-5512'")
		holdsNone(t, err, "literal-5512", "hidden")
		_, err = srv.Query(ctx, "SELECT id, 'literal-5512' AS l FROM "+f.Table("hidden")+" WHERE word = = 'literal-5512'")
		holdsNone(t, err, "literal-5512", "hidden")
	})
	t.Run("a value the server cannot work with", func(t *testing.T) {
		tx, err := srv.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		_, err = tx.Query(ctx, "SELECT id, word, 7 / n AS seventh FROM "+f.Table("hidden"))
		holdsNone(t, err, "cell-value-9431", "hidden", "seventh")
		if err != nil && !strings.Contains(err.Error(), "(SQL Server error 8134, state 1)") {
			t.Errorf("the error does not carry the server's number: %v", err)
		}
		holdsNone(t, tx.Commit(ctx), "cell-value-9431", "hidden", "seventh")
	})
	t.Run("a lock that is waited for too long", func(t *testing.T) {
		reader, err := f.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Rollback()
		if _, err := reader.Query(ctx, "SELECT COUNT(*) FROM "+f.Table("hidden")+" WITH (TABLOCKX, HOLDLOCK)"); err != nil {
			t.Fatal(err)
		}
		tx, err := srv.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err := tx.SetLockTimeout(ctx, 200*time.Millisecond); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, "TRUNCATE TABLE "+f.Table("hidden"))
		holdsNone(t, err, "hidden")
	})
	t.Run("a statement that is cancelled", func(t *testing.T) {
		tx, err := srv.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		cancelled, cancel := context.WithCancel(ctx)
		time.AfterFunc(200*time.Millisecond, cancel)
		_, err = tx.Lock(cancelled, "literal-5512", 0)
		if err == nil {
			_, err = tx.Exec(cancelled, "WAITFOR DELAY '00:00:10'; SELECT 'literal-5512'")
		}
		holdsNone(t, err, "literal-5512", "WAITFOR")
	})
	t.Run("a session the server ends", func(t *testing.T) {
		tx, err := srv.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		rows, err := tx.Query(ctx, "SELECT @@SPID AS id")
		if err != nil {
			t.Fatal(err)
		}
		time.AfterFunc(300*time.Millisecond, func() { f.Exec(fmt.Sprintf("KILL %d", mssql.Int(rows[0][0]))) })
		_, err = tx.Exec(ctx, "WAITFOR DELAY '00:00:10'; SELECT N'cell-value-9431'")
		holdsNone(t, err, "cell-value-9431", "WAITFOR")
		// The server says so itself when it can (596), and otherwise the
		// connection is found gone.
		if err != nil && !strings.Contains(err.Error(), "(SQL Server error 596, state ") && !strings.Contains(err.Error(), "the connection to the SQL Server at ") {
			t.Errorf("the error says neither that the server ended the session nor that the connection was lost: %v", err)
		}
		holdsNone(t, tx.Commit(ctx), "cell-value-9431", "WAITFOR")
	})
}
