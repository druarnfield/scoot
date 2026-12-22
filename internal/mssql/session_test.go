package mssql_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/testdb"
)

// session is a session of the test's own on SQL Server 2019, in the test
// database, and the DuckDB its reads are staged in.
func session(t *testing.T, change ...func(*mssql.Config)) (*mssql.Session, *duck.DB) {
	t.Helper()
	db := openDuck(t)
	s, err := openSession(t, db, change...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s, db
}

// openSession opens a session on SQL Server 2019. The test is skipped when
// none is named.
func openSession(t *testing.T, db *duck.DB, change ...func(*mssql.Config)) (*mssql.Session, error) {
	t.Helper()
	cfg, have := testdb.MSSQL(testdb.Database())
	if !have {
		t.Skipf("needs SQL Server 2019: set %s, or run `make test-integration`", testdb.EnvMSSQLPassword)
	}
	for _, c := range change {
		c(&cfg)
	}
	return mssql.OpenSession(context.Background(), db, cfg)
}

// A session reads a table's columns from sys.columns as the same text gives
// them through any other executor.
func TestASessionReadsATablesColumns(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	f.Exec("CREATE TABLE " + f.Table("src") + ` (
		id int NOT NULL, big bigint NULL, tiny tinyint NULL, name nvarchar(40) COLLATE Latin1_General_CI_AS NULL,
		notes nvarchar(max) COLLATE Latin1_General_CI_AS NULL, code char(3) COLLATE Greek_CI_AS NOT NULL,
		amount decimal(18,4) NOT NULL, at datetime2(3) NULL, flag bit NULL, place geography NULL)`)
	s, _ := session(t)

	object, err := source.ParseSQLServerObject(testdb.Database() + "." + f.Table("src"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := mssql.Columns(ctx, s, object)
	if err != nil {
		t.Fatal(err)
	}
	want := []source.Column{
		{Name: "id", Type: "int", Precision: 10},
		{Name: "big", Type: "bigint", Precision: 19, Nullable: true},
		{Name: "tiny", Type: "tinyint", Precision: 3, Nullable: true},
		{Name: "name", Type: "nvarchar", Length: 40, Nullable: true, Collation: "Latin1_General_CI_AS"},
		{Name: "notes", Type: "nvarchar", Length: -1, Nullable: true, Collation: "Latin1_General_CI_AS"},
		{Name: "code", Type: "char", Length: 3, Collation: "Greek_CI_AS"},
		{Name: "amount", Type: "decimal", Precision: 18, Scale: 4},
		{Name: "at", Type: "datetime2", Precision: 23, Scale: 3, Nullable: true},
		{Name: "flag", Type: "bit", Precision: 1, Nullable: true},
		{Name: "place", Type: "geography", Nullable: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("columns:\n got %+v\nwant %+v", got, want)
	}
	// The extension's read of the same text, while the target still has it.
	if scanned, err := mssql.Columns(ctx, f.Server(), object); err != nil || !reflect.DeepEqual(got, scanned) {
		t.Errorf("columns:\n got %+v\nand through the extension %+v, %v", got, scanned, err)
	}

	missing, _ := source.ParseSQLServerObject(f.Table("no_such_table"))
	_, err = mssql.Columns(ctx, s, missing)
	var none *mssql.ErrNoSuchObject
	if !errors.As(err, &none) {
		t.Errorf("a missing table gave %v, want ErrNoSuchObject", err)
	}
}

// tables are the tables a DuckDB holds.
func tables(t *testing.T, db *duck.DB) []string {
	t.Helper()
	return textOf(t, db, "SELECT table_name FROM information_schema.tables ORDER BY 1")
}

// A cancel returns promptly, with an error that is the cancel, while rows
// arrive and while the server is silent before the first; and it leaves no
// extract table.
func TestACancelledSessionReadReturnsPromptly(t *testing.T) {
	t.Parallel()
	for name, query := range map[string]string{
		"while rows arrive":    endless,
		"before the first row": "WAITFOR DELAY '00:00:20'; SELECT 1 AS x",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, db := session(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			time.AfterFunc(500*time.Millisecond, cancel)
			started := time.Now()
			_, err := s.Stage(ctx, "cancelled", query, nil)
			if took := time.Since(started); took > 3*time.Second {
				t.Errorf("returned %s after starting, want within 3s", took)
			}
			if !errors.Is(err, context.Canceled) {
				t.Errorf("error = %v, want one that is context.Canceled", err)
			}
			var e *mssql.Error
			if !errors.As(err, &e) {
				t.Errorf("error is %T, want *mssql.Error", err)
			}
			same(t, "tables", tables(t, db), nil)
			closed := make(chan struct{})
			go func() { s.Close(); close(closed) }()
			select {
			case <-closed:
			case <-time.After(3 * time.Second):
				t.Error("closing the session after the cancel took over 3s")
			}
		})
	}
}

// A metadata read is cancelled as promptly.
func TestACancelledSessionQueryReturnsPromptly(t *testing.T) {
	t.Parallel()
	s, _ := session(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(300*time.Millisecond, cancel)
	started := time.Now()
	_, err := s.Query(ctx, "WAITFOR DELAY '00:00:20'; SELECT 1 AS x")
	if took := time.Since(started); took > 3*time.Second {
		t.Errorf("returned %s after starting, want within 3s", took)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want one that is context.Canceled", err)
	}
}

// A read that fails, wherever in the reply, fails whole: no extract table is
// left, and the error is the server's, with its number.
func TestASessionReadThatFailsLeavesNoTable(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("n") + " (id int NOT NULL, word nvarchar(20) NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("n") + " SELECT TOP (50000) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), N'12' FROM sys.all_columns a CROSS JOIN sys.all_columns b")
	f.Exec("INSERT INTO " + f.Table("n") + " VALUES (50001, N'twelve')")
	for name, c := range map[string]struct {
		query  string
		number int
		is     error
	}{
		"a statement the server refuses":     {query: "SELECT id FROM " + f.Table("not_there"), number: 208},
		"an error among the rows":            {query: "SELECT id, CAST(word AS int) AS n FROM " + f.Table("n") + " ORDER BY id", number: 245},
		"an error after the last row":        {query: "SELECT 1 AS x; RAISERROR(N'after the rows', 16, 1)", number: 50000},
		"a statement that returns no result": {query: "DECLARE @x int = 1"},
		"a statement of two results":         {query: "SELECT 1 AS a; SELECT 2 AS a", is: mssql.ErrSecondResult},
		"a column with no decoder":           {query: "SELECT 1 AS id, geography::Point(1, 2, 4326) AS place"},
		"a column in a code page":            {query: "SELECT 1 AS id, CAST('x' AS varchar(3)) COLLATE Greek_CI_AS AS word"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, db := session(t)
			n, err := s.Stage(context.Background(), "failed", c.query, nil)
			var e *mssql.Error
			if !errors.As(err, &e) {
				t.Fatalf("staged %d rows, error %v (%T); want an *mssql.Error", n, err, err)
			}
			if e.Number != c.number {
				t.Errorf("number = %d, want %d: %v", e.Number, c.number, err)
			}
			if c.number != 0 && !strings.Contains(err.Error(), fmt.Sprintf("(SQL Server error %d, state ", c.number)) {
				t.Errorf("the message does not end with the server's number and state: %v", err)
			}
			if c.is != nil && !errors.Is(err, c.is) {
				t.Errorf("error = %v, want %v", err, c.is)
			}
			same(t, "tables", tables(t, db), nil)
		})
	}
}

// With several errors in a reply the message has each, in the order sent,
// and the number is the first's: the cause.
func TestASessionErrorOfSeveralKeepsTheFirstNumberAndEveryMessage(t *testing.T) {
	t.Parallel()
	s, _ := session(t)
	// A foreign key to a table that is not there is refused with two
	// errors: 1767 names the table, and 1750 says the constraint was not made.
	f := testdb.New(t)
	_, err := s.Query(context.Background(), "CREATE TABLE "+f.Table("orphan")+" (id int REFERENCES "+f.Table("no_such_table")+" (id))")
	var e *mssql.Error
	if !errors.As(err, &e) {
		t.Fatalf("error %v, want an *mssql.Error", err)
	}
	lines := strings.Split(e.Text, "\n")
	if e.Number != 1767 || len(lines) != 2 || !strings.HasSuffix(lines[0], "(SQL Server error 1767, state 0)") || !strings.HasSuffix(lines[1], "(SQL Server error 1750, state 1)") {
		t.Errorf("number %d, text %q; want 1767, and the messages of 1767 and 1750 in that order", e.Number, e.Text)
	}
	f.Exec("CREATE PROCEDURE " + f.Table("fails") + " AS BEGIN SET NOCOUNT ON; SELECT 1 / 0 AS x; END")
	_, err = s.Query(context.Background(), "EXEC "+f.Table("fails"))
	if err == nil || !strings.Contains(err.Error(), "(SQL Server error 8134, state 1, procedure ") || !strings.Contains(err.Error(), "fails, line 1)") {
		t.Errorf("an error in a procedure: %v; want its number, state, procedure and line", err)
	}
}

// A refused login is told from a server scoot could not connect to, by the
// server's number.
func TestASessionTellsARefusedLoginFromAServerItCouldNotReach(t *testing.T) {
	t.Parallel()
	db := openDuck(t)
	_, err := openSession(t, db, func(c *mssql.Config) { c.Password = "not-the-password" })
	if !mssql.LoginRefused(err) {
		t.Errorf("a wrong password: %v; want a refused login", err)
	}
	var e *mssql.Error
	if !errors.As(err, &e) || e.Number != 18456 || !strings.Contains(e.Text, "refused the login") {
		t.Errorf("a wrong password: %v; want the server's 18456, worded as a refused login", err)
	}
	for name, change := range map[string]func(c *mssql.Config){
		// Port 1 on loopback refuses at once.
		"a closed port":       func(c *mssql.Config) { c.Port = 1 },
		"an unknown host":     func(c *mssql.Config) { c.Host = "no-such-host.invalid" },
		"an unknown database": func(c *mssql.Config) { c.Database = "scoot_no_such_database" },
	} {
		_, err := openSession(t, db, change)
		if err == nil || mssql.LoginRefused(err) || !strings.HasPrefix(err.Error(), "could not connect to the SQL Server at ") {
			t.Errorf("%s: %v; want could not connect, and no refused login", name, err)
		}
		if !errors.As(err, &e) {
			t.Errorf("%s: error is %T, want *mssql.Error", name, err)
		}
	}
}

// The compose servers present a certificate they made for themselves, with
// no name a client can check: a session that does not trust it is refused,
// with advice that names only what can help.
func TestASessionThatDoesNotTrustTheCertificateIsAdvised(t *testing.T) {
	t.Parallel()
	_, err := openSession(t, openDuck(t), func(c *mssql.Config) { c.TrustServerCertificate = false })
	if err == nil || mssql.LoginRefused(err) {
		t.Fatalf("error = %v, want a certificate refusal", err)
	}
	for _, want := range []string{"could not connect to the SQL Server at ", "x509:", "trust_server_certificate: true"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not hold %q: %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "TrustServerCertificate") {
		t.Errorf("the error advises in a connection string's keys: %v", err)
	}
}

// No error text holds a password, a statement or a cell value: what the
// server refuses and what scoot refuses say the server, the server's number
// and message, and the column, and no more. The server's message is passed
// on as it is (spec #209), and SQL Server itself quotes the value in its
// message 245, a failed conversion: that one is held to the rest.
func TestNoSessionErrorTextHoldsAPasswordAStatementOrACellValue(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	const secret = "Zq7-hidden-Pw9"
	holdsNone := func(t *testing.T, err error, hidden ...string) {
		t.Helper()
		if err == nil {
			t.Fatal("no error")
		}
		cfg, _ := testdb.MSSQL(testdb.Database())
		for _, text := range append(hidden, cfg.Password, "SELECT", "select ") {
			if text != "" && strings.Contains(err.Error(), text) {
				t.Errorf("the error holds %q: %v", text, err)
			}
		}
	}
	db := openDuck(t)
	t.Run("a refused login", func(t *testing.T) {
		_, err := openSession(t, db, func(c *mssql.Config) { c.Password = secret })
		holdsNone(t, err, secret)
	})
	t.Run("a server that is not there", func(t *testing.T) {
		_, err := openSession(t, db, func(c *mssql.Config) { c.Password, c.Port = secret, 1 })
		holdsNone(t, err, secret)
	})
	t.Run("a certificate that is not trusted", func(t *testing.T) {
		_, err := openSession(t, db, func(c *mssql.Config) { c.Password, c.TrustServerCertificate = secret, false })
		holdsNone(t, err, secret)
	})

	f.Exec("CREATE TABLE " + f.Table("hidden") + " (id int NOT NULL, word nvarchar(40) NOT NULL, place geography NULL, n int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("hidden") + " VALUES (1, N'cell-value-9431', NULL, 0)")
	s, _ := session(t)
	t.Run("a statement the server refuses", func(t *testing.T) {
		_, err := s.Stage(ctx, "refused", "SELECT id, 'literal-5512' AS l FROM "+f.Table("hidden")+" WHERE word = = 'literal-5512'", nil)
		holdsNone(t, err, "literal-5512", "hidden")
	})
	t.Run("a value the server cannot work with", func(t *testing.T) {
		s, _ := session(t)
		_, err := s.Stage(ctx, "divided", "SELECT id, word, 7 / n AS seventh FROM "+f.Table("hidden"), nil)
		holdsNone(t, err, "cell-value-9431", "hidden", "seventh")
		if err != nil && !strings.Contains(err.Error(), "(SQL Server error 8134, state 1)") {
			t.Errorf("the error does not carry the server's number: %v", err)
		}
	})
	t.Run("a column scoot has no decoder for", func(t *testing.T) {
		s, _ := session(t)
		_, err := s.Stage(ctx, "placed", "SELECT id, word, place FROM "+f.Table("hidden"), nil)
		holdsNone(t, err, "cell-value-9431", "hidden")
		if err != nil && !strings.Contains(err.Error(), "place") {
			t.Errorf("the error does not name the column: %v", err)
		}
	})
	t.Run("a session the server ends", func(t *testing.T) {
		s, _ := session(t)
		rows, err := s.Query(ctx, "SELECT @@SPID AS id")
		if err != nil {
			t.Fatal(err)
		}
		time.AfterFunc(300*time.Millisecond, func() { f.Exec(fmt.Sprintf("KILL %d", mssql.Int(rows[0][0]))) })
		_, err = s.Stage(ctx, "killed", "SELECT a.object_id AS id, N'cell-value-9431' AS word FROM sys.all_columns a CROSS JOIN sys.all_columns b CROSS JOIN sys.all_columns c", nil)
		holdsNone(t, err, "cell-value-9431")
		// The server says so itself when it can (596), and otherwise the
		// connection is found gone.
		if err != nil && !strings.Contains(err.Error(), "(SQL Server error 596, state ") && !strings.Contains(err.Error(), "the connection to the SQL Server at ") {
			t.Errorf("the error says neither that the server ended the session nor that the connection was lost: %v", err)
		}
	})
}
