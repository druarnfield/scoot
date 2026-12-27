package testdb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	mssqldb "github.com/microsoft/go-mssqldb"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// The fixtures and checks reach SQL Server through go-mssqldb and never
// through what the engine under test uses, so a fault of the engine's path
// cannot hide itself in the check. The server is asked which program its
// session belongs to: every way to run a statement here says the harness.
func TestTheFixturesReachSQLServerWithADriverOfTheirOwn(t *testing.T) {
	t.Parallel()
	f := New(t)
	ctx := context.Background()
	const program = "SELECT program_name FROM sys.dm_exec_sessions WHERE session_id = @@SPID"
	is := func(what string, rows [][]any, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if got := fmt.Sprint(rows[0][0]); got != "scoot testdb" {
			t.Errorf("%s runs as the program %q, want %q", what, got, "scoot testdb")
		}
	}
	is("Fixture.Query", f.Query(program), nil)

	f.Exec("SELECT program_name INTO " + f.Table("ran") + " FROM sys.dm_exec_sessions WHERE session_id = @@SPID")
	is("Fixture.Exec", f.Query("SELECT program_name FROM "+f.Table("ran")), nil)

	session, err := f.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Rollback()
	rows, err := session.Query(ctx, program)
	is("a session", rows, err)

	own := NewDatabase(t)
	rows, err = own.Query(ctx, program)
	is("a database of the test's own", rows, err)

	if _, have := MSSQL2017(""); have {
		is("SQL Server 2017", f.SQLServer2017().Query(program), nil)
	}
}

// The readers of internal/mssql read a checking query's values, and what a
// test prints of one is what SQL Server writes for it.
func TestAQuerysValuesReadAsTheServerWritesThem(t *testing.T) {
	t.Parallel()
	f := New(t)
	servers := map[string]interface{ Query(string) [][]any }{"2019": f}
	if _, have := MSSQL2017(""); have {
		servers["2017"] = f.SQLServer2017()
	}
	for name, server := range servers {
		row := server.Query(`SELECT CAST(-2 AS int), CAST(9223372036854775807 AS bigint), CAST(255 AS tinyint), CAST(1 AS bit), CAST(1.5 AS float),
	CAST(-1.50 AS decimal(10,2)), CAST(12.5 AS money), N'é李', CAST('ab' AS char(4)), CAST('0E984725-C51C-4BF4-9960-E1C80E27ABA0' AS uniqueidentifier), CAST(NULL AS int),
	CAST('2024-02-29 13:45:10.123456' AS datetime2(6)), CAST('2024-02-29 13:45:10 +10:00' AS datetimeoffset(0))`)[0]
		if a, b, c := mssql.Int(row[0]), mssql.Int(row[1]), mssql.Int(row[2]); a != -2 || b != 9223372036854775807 || c != 255 || !mssql.Bool(row[3]) || !mssql.Null(row[10]) {
			t.Errorf("SQL Server %s: the integers, the bit and the NULL are %v", name, row)
		}
		for i, want := range map[int]string{
			4: "1.5", 5: "-1.50", 6: "12.5000", 7: "é李", 8: "ab  ", 9: "0E984725-C51C-4BF4-9960-E1C80E27ABA0",
		} {
			if got := fmt.Sprint(row[i]); got != want {
				t.Errorf("SQL Server %s, column %d: %q, want %q", name, i, got, want)
			}
		}
		if got, want := mssql.Time(row[11]), time.Date(2024, 2, 29, 13, 45, 10, 123456000, time.UTC); !got.Equal(want) {
			t.Errorf("SQL Server %s: the datetime2 is %s, want %s", name, got, want)
		}
		if got, want := mssql.Time(row[12]), time.Date(2024, 2, 29, 3, 45, 10, 0, time.UTC); !got.Equal(want) {
			t.Errorf("SQL Server %s: the datetimeoffset is %s, want %s", name, got, want)
		}
	}
}

// A batch may return its rows and then fail. The failure is the check's.
func TestAnErrorAfterAQuerysRowsIsReturned(t *testing.T) {
	t.Parallel()
	f := New(t)
	session, err := f.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer session.Rollback()
	_, err = session.Query(context.Background(), "SELECT 1 AS a; SELECT 2 AS b; THROW 50001, N'after the rows', 1;")
	if err == nil || !strings.Contains(err.Error(), "after the rows") {
		t.Errorf("the error is %v, want the one thrown after the rows", err)
	}
}

// A session stands for another run: its transaction holds what it took, a
// lock of scoot's included, until it is rolled back.
func TestASessionHoldsItsLockAndItsChangesUntilItIsRolledBack(t *testing.T) {
	t.Parallel()
	f := New(t)
	ctx := context.Background()
	f.Exec("CREATE TABLE " + f.Table("t") + " (id int)")
	holder, err := f.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	other, err := f.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Rollback()
	if granted, err := holder.Lock(ctx, f.Schema, 0); err != nil || !granted {
		t.Fatalf("a free lock: granted %t, %v", granted, err)
	}
	if granted, err := other.Lock(ctx, f.Schema, 0); err != nil || granted {
		t.Errorf("a lock another session holds: granted %t, %v", granted, err)
	}
	if _, err := holder.Exec(ctx, "INSERT INTO "+f.Table("t")+" VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	holder.Rollback()
	if granted, err := other.Lock(ctx, f.Schema, 0); err != nil || !granted {
		t.Errorf("the lock after its holder rolled back: granted %t, %v", granted, err)
	}
	if n := mssql.Int(f.Query("SELECT COUNT(*) FROM " + f.Table("t"))[0][0]); n != 0 {
		t.Errorf("%d rows are left of a session that was rolled back", n)
	}
}

// DROP SCHEMA beside a load of another test killed the load while the mssql
// extension read the schemas inside the load's transaction. Nothing reads
// them there now, and no run has yet shown the tests whole with the drop put
// back, so a fixture still empties its schema and leaves it.
func TestAFixtureEmptiesItsSchemaAndLeavesItToTheDatabase(t *testing.T) {
	t.Parallel()
	f := New(t)
	var ended string
	t.Run("a test", func(t *testing.T) {
		of := New(t)
		ended = of.Schema
		of.Exec("CREATE TABLE " + of.Table("made") + " (id int)")
		of.Exec("EXEC(N'CREATE VIEW " + of.Table("seen") + " AS SELECT 1 AS x')")
	})
	if got := f.Query("SELECT (SELECT COUNT(*) FROM sys.schemas WHERE name = N'" + ended + "'), (SELECT COUNT(*) FROM sys.objects o JOIN sys.schemas s ON s.schema_id = o.schema_id WHERE s.name = N'" + ended + "')"); !reflect.DeepEqual(got, [][]any{{int64(1), int64(0)}}) {
		t.Errorf("schemas and objects left by the ended test: %v, want the schema and nothing in it", got)
	}
}

// The clean-up of a test finds its tables without waiting for a session that
// is changing another test's: with locks, that wait can be a deadlock, and the
// clean-up is the one SQL Server ends (#361).
func TestAFixturesCleanUpWaitsForNoOtherTestsTables(t *testing.T) {
	t.Parallel()
	d := NewDatabase(t)
	ctx := context.Background()
	for _, tsql := range []string{
		"EXEC(N'CREATE SCHEMA ended')", "CREATE TABLE ended.made (id int)", "EXEC(N'CREATE VIEW ended.seen AS SELECT 1 AS x')",
		"CREATE TABLE dbo.others (id int)",
	} {
		if _, err := d.Exec(ctx, tsql); err != nil {
			t.Fatalf("%s: %v", tsql, err)
		}
	}
	other, err := d.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Rollback()
	if _, err := other.Exec(ctx, "ALTER TABLE dbo.others ADD more int NULL; EXEC sys.sp_rename N'dbo.others', N'renamed'"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(ctx, "SET LOCK_TIMEOUT 5000; "+emptySchema("ended")); err != nil {
		t.Fatalf("the clean-up beside a session changing another table: %v", err)
	}
	for _, name := range []string{"made", "seen"} {
		rows, err := d.Query(ctx, "SELECT OBJECT_ID(N'ended."+name+"')")
		if err != nil || rows[0][0] != nil {
			t.Errorf("ended.%s is still there: %v, %v", name, rows, err)
		}
	}
}

// refusing is a raw row sink that takes no result: the driver closes the
// socket under the connection, and still calls the connection good.
type refusing struct{}

func (refusing) RawColumns([]mssqldb.RawColumn) error { return errors.New("refused") }
func (refusing) RawValue(int, []byte, bool) error     { return nil }
func (refusing) RawRowEnd() error                     { return nil }

// What a test does to a connection of its own reaches no other test. A test
// of the driver can leave one closed that the driver still calls good, and
// the next test to ask for a connection was given it: its first query failed
// with "use of closed network connection" (#362).
//
// It does not run in parallel, so that no other test takes the connection from
// the pool in between.
func TestAConnectionOfATestsOwnIsGivenToNoOther(t *testing.T) {
	f := New(t)
	// Each gives a connection to a test, which ends it.
	servers := map[string]func(t *testing.T) *sql.Conn{
		"2019": func(t *testing.T) *sql.Conn { return (&Fixture{t: t, db: f.db}).Conn() },
	}
	if _, have := MSSQL2017(""); have {
		old := f.SQLServer2017()
		servers["2017"] = func(t *testing.T) *sql.Conn {
			return (&SQLServer2017{f: &Fixture{t: t}, db: old.db}).Conn()
		}
	}
	// read runs a query on the driver's own connection, where database/sql
	// does not send it again on another.
	read := func(ctx context.Context, conn *sql.Conn) error {
		return conn.Raw(func(dc any) error {
			stmt, err := dc.(driver.ConnPrepareContext).PrepareContext(ctx, "SELECT 1 AS x")
			if err != nil {
				return err
			}
			rows, err := stmt.(driver.StmtQueryContext).QueryContext(ctx, nil)
			if err != nil {
				return err
			}
			return rows.Close()
		})
	}
	for name, connect := range servers {
		t.Run(name+", a test that breaks its connection", func(t *testing.T) {
			if err := read(mssqldb.WithRawRows(context.Background(), refusing{}), connect(t)); err == nil {
				t.Fatal("the sink's refusal did not end the read")
			}
		})
		t.Run(name+", the next test", func(t *testing.T) {
			if err := read(context.Background(), connect(t)); err != nil {
				t.Errorf("the first query on a new connection: %v", err)
			}
		})
	}
}

// A database of a test's own on the source's server is there and not on the
// target's, its source file opens it, and it goes with the test.
func TestADatabaseOfATestsOwnOnTheSourcesServer(t *testing.T) {
	t.Parallel()
	f := New(t)
	old := f.SQLServer2017()
	var name string
	t.Run("made", func(t *testing.T) {
		d := NewDatabase2017(t)
		name = d.Database()
		if _, err := d.Exec(context.Background(), "CREATE TABLE dbo.kept (id int); INSERT INTO dbo.kept VALUES (7)"); err != nil {
			t.Fatal(err)
		}
		if got := text(old.Query("SELECT id FROM " + sqltext.Bracket(name) + ".dbo.kept")); got != "7" {
			t.Errorf("the source's server holds %q in it, want 7", got)
		}
		if file := d.SourceFile(); !strings.Contains(file, "database: "+name+"\n") || !strings.Contains(file, "{env: "+EnvMSSQL2017Host+"}") {
			t.Errorf("its source file is\n%s", file)
		}
	})
	const there = "SELECT COUNT(*) FROM sys.databases WHERE name = "
	if got := text(f.Query(there + sqltext.NString(name))); got != "0" {
		t.Errorf("the target's server has %s such databases", got)
	}
	if got := text(old.Query(there + sqltext.NString(name))); got != "0" {
		t.Errorf("the source's server still has %s such databases after the test", got)
	}
}
