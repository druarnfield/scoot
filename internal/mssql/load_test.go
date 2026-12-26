package mssql_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// loadInto loads the rows of a DuckDB query into a table of the test's
// schema, over at most so many connections.
func loadInto(ctx context.Context, t *testing.T, f *testdb.Fixture, table string, columns []string, query string, rows int64, connections int) (int64, error) {
	t.Helper()
	return f.Server().Load(ctx, openDuck(t), mssql.Load{
		Database: testdb.Database(), Schema: f.Schema, Table: table, Columns: columns, Query: query, Rows: rows, Connections: connections,
	})
}

// counted is a table's row count, read past whatever a copy still holds.
func counted(f *testdb.Fixture, table string) int64 {
	return mssql.Int(f.Query("SELECT COUNT_BIG(*) FROM " + f.Table(table) + " WITH (READPAST)")[0][0])
}

func TestALoadWritesAQuerysRowsIntoATable(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("dst") + " (extra int NULL DEFAULT 7, name nvarchar(20) NULL, id int NOT NULL)")
	// The columns in an order that is not the table's, and one left out.
	n, err := loadInto(context.Background(), t, f, "dst", []string{"id", "name"},
		`SELECT * FROM (VALUES (1, 'één'), (2, '二'), (3, NULL)) AS v(id, name)`, 3, 4)
	if err != nil || n != 3 {
		t.Fatalf("Load: %d rows, %v; want 3", n, err)
	}
	got := f.Query("SELECT id, name, extra FROM " + f.Table("dst") + " ORDER BY id")
	want := [][]any{{int64(1), "één", int64(7)}, {int64(2), "二", int64(7)}, {int64(3), nil, int64(7)}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the table holds %v, want %v", got, want)
	}
}

// One connection per 100,000 rows, and no more than the load may use. Each
// is one bulk copy, which the debug log names, and the copies together carry
// every row once.
func TestALoadGetsAConnectionPer100000RowsUpToItsMost(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		rows        int64
		connections int
		want        int
	}{
		{rows: 5, connections: 8, want: 1},
		{rows: 100_000, connections: 8, want: 1},
		{rows: 100_001, connections: 8, want: 2},
		{rows: 250_000, connections: 8, want: 3},
		{rows: 250_000, connections: 2, want: 2},
	} {
		t.Run(fmt.Sprintf("%d rows, at most %d connections", c.rows, c.connections), func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			f.Exec("CREATE TABLE " + f.Table("dst") + " (id bigint NOT NULL, name nvarchar(40) NULL)")
			var (
				sent   atomic.Int64
				copies atomic.Int64
			)
			ctx := duck.WithTrace(duck.CountRows(context.Background(), &sent), func(statement string) {
				if strings.HasPrefix(statement, "INSERT BULK ") {
					copies.Add(1)
					if !strings.Contains(statement, "WITH (CHECK_CONSTRAINTS, FIRE_TRIGGERS, KEEP_NULLS, TABLOCK)") {
						t.Errorf("a copy was sent as %q, want it atomic under a table lock, with NULLs kept, constraints checked and triggers fired", statement)
					}
				}
			})
			n, err := loadInto(ctx, t, f, "dst", []string{"id", "name"},
				fmt.Sprintf("SELECT i AS id, 'row ' || i AS name FROM range(%d) AS r(i)", c.rows), c.rows, c.connections)
			if err != nil || n != c.rows {
				t.Fatalf("Load: %d rows, %v; want %d", n, err, c.rows)
			}
			if sent.Load() != c.rows {
				t.Errorf("the load counted %d rows as it sent them, want %d", sent.Load(), c.rows)
			}
			if int(copies.Load()) != c.want {
				t.Errorf("the load sent %d copies, want %d", copies.Load(), c.want)
			}
			if got := f.Query("SELECT COUNT_BIG(*), COUNT_BIG(DISTINCT id), MIN(id), MAX(id) FROM " + f.Table("dst")); !reflect.DeepEqual(got, [][]any{{c.rows, c.rows, int64(0), c.rows - 1}}) {
				t.Errorf("the table holds (rows, distinct, least, most) %v, want every row once", got)
			}
		})
	}
}

func TestAnEmptyExtractSendsNoCopy(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("dst") + " (id bigint NOT NULL, name nvarchar(40) NULL)")
	f.Exec("CREATE TABLE " + f.Table("fired") + " (n int NOT NULL)")
	// A copy of no rows fires the trigger too.
	f.Exec(fmt.Sprintf("EXEC(N'CREATE TRIGGER %s ON %s AFTER INSERT AS INSERT INTO %s VALUES (1)')", f.Table("dst_trigger"), f.Table("dst"), f.Table("fired")))
	n, err := loadInto(context.Background(), t, f, "dst", []string{"id", "name"}, "SELECT i AS id, 'x' AS name FROM range(0) AS r(i)", 0, 8)
	if err != nil || n != 0 {
		t.Fatalf("Load: %d rows, %v; want 0 and no error", n, err)
	}
	if fired := mssql.Int(f.Query("SELECT COUNT(*) FROM " + f.Table("fired"))[0][0]); fired != 0 {
		t.Errorf("%d copies were sent for an empty extract, want none", fired)
	}
}

// A copy asks for what the mssql extension asked: a NULL stays a NULL where
// the column has a default, constraints are checked and triggers fired.
func TestALoadKeepsNullsChecksConstraintsAndFiresTriggers(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("dst") + " (id int NOT NULL, n int NULL DEFAULT 7 CHECK (n < 10))")
	f.Exec("CREATE TABLE " + f.Table("fired") + " (copied int NOT NULL)")
	f.Exec(fmt.Sprintf("EXEC(N'CREATE TRIGGER %s ON %s AFTER INSERT AS INSERT INTO %s SELECT COUNT(*) FROM inserted')", f.Table("dst_trigger"), f.Table("dst"), f.Table("fired")))
	ctx := context.Background()
	if n, err := loadInto(ctx, t, f, "dst", []string{"id", "n"}, "SELECT * FROM (VALUES (1, NULL), (2, 9)) AS v(id, n)", 2, 1); err != nil || n != 2 {
		t.Fatalf("Load: %d rows, %v; want 2", n, err)
	}
	if got, want := f.Query("SELECT id, n FROM "+f.Table("dst")+" ORDER BY id"), [][]any{{int64(1), nil}, {int64(2), int64(9)}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the table holds %v, want %v", got, want)
	}
	if got, want := f.Query("SELECT copied FROM "+f.Table("fired")), [][]any{{int64(2)}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the table's trigger saw copies of %v rows, want one of 2", got)
	}

	_, err := loadInto(ctx, t, f, "dst", []string{"id", "n"}, "SELECT * FROM (VALUES (3, 1), (4, 11)) AS v(id, n)", 2, 1)
	e := sqlError(t, err)
	if e.Number != 547 || !strings.Contains(e.Text, "CHECK constraint") || !strings.Contains(e.Text, "(SQL Server error 547, state ") {
		t.Errorf("error = %d %q, want SQL Server's 547 for the CHECK constraint, worded with its number and state", e.Number, e.Text)
	}
	if n := counted(f, "dst"); n != 2 {
		t.Errorf("the table holds %d rows after the copy that failed, want the 2 it held: a copy is atomic", n)
	}
	// The connection the server answered is whole, and the instance usable.
	if n, err := loadInto(ctx, t, f, "dst", []string{"id", "n"}, "SELECT 5 AS id, 5 AS n", 1, 1); err != nil || n != 1 {
		t.Errorf("a load after the one that failed: %d rows, %v; want 1", n, err)
	}
}

// The rows the server counts across the connections must be the extract's.
func TestALoadWhoseTotalIsNotTheExtractsFails(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("dst") + " (id bigint NOT NULL)")
	_, err := loadInto(context.Background(), t, f, "dst", []string{"id"}, "SELECT i AS id FROM range(6) AS r(i)", 5, 2)
	if e := sqlError(t, err); !strings.Contains(e.Text, "6 rows") || !strings.Contains(e.Text, "holds 5") {
		t.Errorf("error = %q, want the rows counted, 6, and the extract's, 5", e.Text)
	}
}

// A value the encoder will not send fails the load as a fault in scoot, and
// stops the other connections before any ends its copy: nothing lands.
func TestAValueTheEncoderRefusesFailsTheLoadAndStopsEveryConnection(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("dst") + " (id bigint NOT NULL, d date NULL)")
	const rows = 400_000
	// One date past the year 9999, in the middle of the extract.
	_, err := loadInto(context.Background(), t, f, "dst", []string{"id", "d"},
		fmt.Sprintf("SELECT i AS id, CASE WHEN i = %d THEN DATE '12000-01-01' ELSE DATE '2024-01-01' END AS d FROM range(%d) AS r(i)", rows/2, rows), rows, 4)
	e := sqlError(t, err)
	for _, part := range []string{"column d", "a date outside 0001-01-01 to 9999-12-31", "fault in scoot", "check before writing", "report"} {
		if !strings.Contains(e.Text, part) {
			t.Errorf("error = %q, want it to hold %q", e.Text, part)
		}
	}
	if strings.Contains(e.Text, "12000") {
		t.Errorf("error = %q: it holds the value", e.Text)
	}
	if e.Number != 0 {
		t.Errorf("the error carries SQL Server error %d, want none", e.Number)
	}
	settled(t, f, "dst", 0)
}

// settled waits for the copies a load gave up to be rolled back by the
// server, then holds the table to its rows.
func settled(t *testing.T, f *testdb.Fixture, table string, want int64) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		locked := mssql.Int(f.Query("SELECT COUNT(*) FROM sys.dm_tran_locks WHERE resource_type = 'OBJECT' AND resource_database_id = DB_ID() AND resource_associated_entity_id = OBJECT_ID(N'" + f.Table(table) + "')")[0][0])
		if locked == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a copy the load gave up still holds its lock on the table")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if n := mssql.Int(f.Query("SELECT COUNT_BIG(*) FROM " + f.Table(table))[0][0]); n != want {
		t.Errorf("the table holds %d rows, want %d: a copy that was given up must not be ended", n, want)
	}
}

// Cancel stops a load within moments, wherever it is: in a bulk copy the
// server is taking rows of, and in the scan before DuckDB has a chunk to
// give. Nothing of it lands, and the instance is usable afterwards.
func TestACancelledLoadStopsPromptlyAndLandsNothing(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		query string
		rows  int64
		// sending says rows must be on their way when the cancel comes.
		sending bool
	}{
		"during a bulk copy": {query: "SELECT i AS id, repeat('x', 30) AS name FROM range(30000000) AS r(i)", rows: 30_000_000, sending: true},
		// The one row is a long time coming.
		"during the scan": {query: "SELECT max(a.i * b.i) AS id, 'x' AS name FROM range(3000000) AS a(i), range(3000000) AS b(i)", rows: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			f.Exec("CREATE TABLE " + f.Table("dst") + " (id bigint NOT NULL, name nvarchar(40) NULL)")
			// Before the clock starts: on a busy machine opening DuckDB takes
			// seconds, and no cancel cuts it short.
			srv, db := f.Server(), openDuck(t)
			var sent atomic.Int64
			ctx, cancel := context.WithCancel(duck.CountRows(context.Background(), &sent))
			defer cancel()
			var cancelled atomic.Pointer[time.Time]
			go func() {
				// Cancel once rows are on their way, or a moment into the scan.
				for c.sending && sent.Load() < 50_000 && ctx.Err() == nil {
					time.Sleep(10 * time.Millisecond)
				}
				time.Sleep(300 * time.Millisecond)
				at := time.Now()
				cancelled.Store(&at)
				cancel()
			}()
			_, err := srv.Load(ctx, db, mssql.Load{
				Database: testdb.Database(), Schema: f.Schema, Table: "dst", Columns: []string{"id", "name"}, Query: c.query, Rows: c.rows, Connections: 4,
			})
			at := cancelled.Load()
			if at == nil {
				t.Fatalf("the load returned before it was cancelled: %v", err)
			}
			took := time.Since(*at)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("error = %v, %s after the cancel; want one that is context.Canceled", err, took)
			}
			_ = sqlError(t, err)
			if c.sending && sent.Load() >= c.rows {
				t.Fatalf("the load had sent all its rows before the cancel: the test cancelled nothing")
			}
			if took > 5*time.Second {
				t.Errorf("the load returned %s after the cancel, want within moments of it", took)
			}
			settled(t, f, "dst", 0)
			if n, err := loadInto(context.Background(), t, f, "dst", []string{"id", "name"}, "SELECT 1 AS id, 'after' AS name", 1, 4); err != nil || n != 1 {
				t.Errorf("a load after the cancelled one: %d rows, %v; want 1", n, err)
			}
		})
	}
}

// A load cancelled while a connection of it starts its copy leaves the
// driver's reader of that connection running for a moment. Connections made
// straight afterwards must share no memory with it: go-mssqldb gave a closed
// connection's buffer to the next one made, whether or not its reader had
// ended (#242). Only the race detector sees the difference, so this test
// holds it in the race-detector run alone.
func TestAConnectionMadeAfterACancelledLoadSharesNoBufferWithIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("dst") + " (id bigint NOT NULL, name nvarchar(40) NULL)")
	cfg := testdb.Target(t)
	// An instance of its own, whose pool starts empty.
	s, err := mssql.Connect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db := openDuck(t)
	for i := range 300 {
		ctx, cancel := context.WithCancel(context.Background())
		// Cancelled within the first statements of the copies: the load
		// traces INSERT BULK just before a connection sends them.
		after := time.Duration(i%30) * 50 * time.Microsecond
		var once sync.Once
		_, err := s.Load(duck.WithTrace(ctx, func(statement string) {
			if strings.HasPrefix(statement, "INSERT BULK") {
				once.Do(func() { time.AfterFunc(after, cancel) })
			}
		}), db, mssql.Load{
			Database: testdb.Database(), Schema: f.Schema, Table: "dst", Columns: []string{"id", "name"},
			Query: "SELECT i AS id, 'x' AS name FROM range(400000) AS r(i)", Rows: 400_000, Connections: 4,
		})
		cancel()
		if err == nil {
			// The load outran its cancel: nothing was given up this time.
			f.Exec("TRUNCATE TABLE " + f.Table("dst"))
			continue
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("the cancelled load: %v, want one that is context.Canceled", err)
		}
		// The load's connections are gone, so these statements make new
		// ones.
		var wg sync.WaitGroup
		for range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := s.Exec(context.Background(), "SELECT 1"); err != nil {
					t.Errorf("a statement after the cancelled load: %v", err)
				}
			}()
		}
		wg.Wait()
	}
}
