package mssql_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	mssqldb "github.com/microsoft/go-mssqldb"

	"github.com/druarnfield/scoot/internal/testdb"
)

// These tests hold the raw row sink scoot adds to go-mssqldb (ADR 0019,
// third_party/go-mssqldb.patches/0001), which the read of a SQL Server source
// is built on (Session.Stage).

// kept is a sink that keeps every row, each value as the hex of its bytes and
// a NULL as "NULL". onRow, when set, is asked after each whole row.
type kept struct {
	cols  []mssqldb.RawColumn
	row   []string
	rows  [][]string
	onRow func(rows int) error
}

func (k *kept) RawColumns(cols []mssqldb.RawColumn) error {
	k.cols = cols
	return nil
}

func (k *kept) RawValue(col int, b []byte, null bool) error {
	if col != len(k.row) {
		return fmt.Errorf("value of column %d after %d values", col, len(k.row))
	}
	v := hex.EncodeToString(b)
	if null {
		v = "NULL" + v
	}
	k.row = append(k.row, v)
	return nil
}

func (k *kept) RawRowEnd() error {
	k.rows, k.row = append(k.rows, k.row), nil
	if k.onRow != nil {
		return k.onRow(len(k.rows))
	}
	return nil
}

// readRaw runs a query whose rows go to the sink, and returns how it ended.
func readRaw(ctx context.Context, conn *sql.Conn, sink mssqldb.RawRowSink, query string) error {
	rows, err := conn.QueryContext(mssqldb.WithRawRows(ctx, sink), query)
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		return errors.New("the driver made a row of its own")
	}
	return rows.Err()
}

// driverRead is readRaw on the driver's own connection, with no database/sql.
func driverRead(ctx context.Context, conn *mssqldb.Conn, query string) error {
	stmt, err := conn.PrepareContext(ctx, query)
	if err != nil {
		return err
	}
	rows, err := stmt.(driver.StmtQueryContext).QueryContext(ctx, nil)
	if err != nil {
		return err
	}
	defer rows.Close()
	if err := rows.Next(make([]driver.Value, len(rows.Columns()))); err != io.EOF {
		return err
	}
	return nil
}

func TestARawReadHandsOverEachValuesWireBytes(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	table := "[" + f.Schema + "].[every]"
	f.Exec(`CREATE TABLE ` + table + ` (
		id int NOT NULL, n int NULL, small smallint NULL, yes bit NULL, amount decimal(9, 2) NULL, price money NULL,
		half real NULL, day date NULL, at datetime2(0) NULL, id16 uniqueidentifier NULL,
		name nvarchar(10) NULL, code varbinary(4) NULL, long nvarchar(max) NULL, doc xml NULL,
		old_text text NULL, old_ntext ntext NULL, old_image image NULL)`)
	f.Exec(`INSERT INTO ` + table + ` VALUES
		(1, -2, 258, 1, 123.45, 1, 0.5, '0001-01-02', '0001-01-02 00:00:01', '00112233-4455-6677-8899-aabbccddeeff',
		 N'hé', 0x00FF, REPLICATE(CAST(N'ab' AS nvarchar(max)), 50000), N'<a/>', 'abc', N'abc', 0x0102),
		(2, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
		(3, 0, 0, 0, -0.01, 0, 0, '0001-01-01', '0001-01-01', '00000000-0000-0000-0000-000000000000',
		 N'', 0x, N'', N'', '', N'', 0x)`)

	sink := &kept{}
	if err := readRaw(context.Background(), f.Conn(), sink, "SELECT * FROM "+table+" ORDER BY id"); err != nil {
		t.Fatal(err)
	}

	// The type tokens, sizes and values are [MS-TDS]'s, 2.2.5.4 and 2.2.5.5.
	wantCols := []mssqldb.RawColumn{
		{Name: "id", TypeID: 0x38, Size: 4}, {Name: "n", TypeID: 0x26, Size: 4}, {Name: "small", TypeID: 0x26, Size: 2},
		{Name: "yes", TypeID: 0x68, Size: 1}, {Name: "amount", TypeID: 0x6a, Size: 17, Prec: 9, Scale: 2},
		{Name: "price", TypeID: 0x6e, Size: 8}, {Name: "half", TypeID: 0x6d, Size: 4}, {Name: "day", TypeID: 0x28, Size: 3},
		{Name: "at", TypeID: 0x2a, Size: 6}, {Name: "id16", TypeID: 0x24, Size: 16},
		{Name: "name", TypeID: 0xe7, Size: 20}, {Name: "code", TypeID: 0xa5, Size: 4}, {Name: "long", TypeID: 0xe7, Size: 0xffff},
		{Name: "doc", TypeID: 0xf1}, {Name: "old_text", TypeID: 0x23, Size: 0x7fffffff},
		{Name: "old_ntext", TypeID: 0x63, Size: 0x7ffffffe}, {Name: "old_image", TypeID: 0x22, Size: 0x7fffffff},
	}
	// The server gives every decimal the largest size, whatever its precision.
	if !reflect.DeepEqual(sink.cols, wantCols) {
		t.Errorf("columns\n%+v, want\n%+v", sink.cols, wantCols)
	}
	null := strings.Split(strings.Repeat("NULL ", 16), " ")[:16]
	wantRows := [][]string{
		{"01000000", "feffffff", "0201", "01", "0139300000", "0000000010270000", "0000003f", "010000", "010000010000",
			"33221100554477668899aabbccddeeff", "6800e900", "00ff", strings.Repeat("61006200", 50000), "",
			"616263", "610062006300", "0102"},
		append([]string{"02000000"}, null...),
		{"03000000", "00000000", "0000", "00", "0001000000", "0000000000000000", "00000000", "000000", "000000000000",
			strings.Repeat("00", 16), "", "", "", "", "", "", ""},
	}
	if len(sink.rows) != len(wantRows) {
		t.Fatalf("%d rows, want %d", len(sink.rows), len(wantRows))
	}
	for r, want := range wantRows {
		for c, v := range want {
			got := sink.rows[r][c]
			if wantCols[c].Name == "doc" && r == 0 {
				// How the server writes a document out is its own affair.
				if !strings.Contains(got, "3c0061002f003e00") {
					t.Errorf("row 1, doc: %s holds no <a/>", got)
				}
				continue
			}
			if got != v {
				t.Errorf("row %d, %s: %.80s, want %.80s", r+1, wantCols[c].Name, got, v)
			}
		}
	}
}

// Every way a value can lie across two packets: rows of a width that moves
// along the packet by a few bytes each time.
func TestARawReadIsWholeAcrossPackets(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	const n = 20000
	sink := &kept{}
	err := readRaw(context.Background(), f.Conn(), sink, fmt.Sprintf(`
		SELECT TOP (%d) v.i, CAST(v.i AS bigint) AS big, CAST(v.i AS varbinary(4)) AS bin,
			CAST(CAST(v.i AS varbinary(4)) AS varbinary(max)) AS long
		FROM (SELECT ROW_NUMBER() OVER (ORDER BY (SELECT 1)) - 1 AS i0 FROM sys.all_objects a CROSS JOIN sys.all_objects b) AS r
		CROSS APPLY (SELECT CAST(r.i0 AS int) AS i) AS v ORDER BY v.i`, n))
	if err != nil {
		t.Fatal(err)
	}
	if len(sink.rows) != n {
		t.Fatalf("%d rows, want %d", len(sink.rows), n)
	}
	for i, row := range sink.rows {
		little := hex.EncodeToString([]byte{byte(i), byte(i >> 8), 0, 0})
		big := fmt.Sprintf("%08x", i)
		if want := []string{little, little + "00000000", big, big}; !reflect.DeepEqual(row, want) {
			t.Fatalf("row %d: %v, want %v", i, row, want)
		}
	}
}

// endless is a result no test can read to its end: 10^12 rows or so.
const endless = "SELECT a.object_id FROM sys.all_columns a CROSS JOIN sys.all_columns b CROSS JOIN sys.all_columns c"

func TestACancelledRawReadEndsPromptly(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	const bound = 3 * time.Second

	// read cancels a read as the sink says, and checks how it ended.
	read := func(t *testing.T, conn *sql.Conn, query string, sinkOf func(ctx context.Context, cancel func()) mssqldb.RawRowSink) {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		var cancelled time.Time
		stop := func() {
			cancelled = time.Now()
			cancel()
		}
		err := readRaw(ctx, conn, sinkOf(ctx, stop), query)
		if took := time.Since(cancelled); took > bound {
			t.Errorf("returned %s after the cancellation, want within %s", took, bound)
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v, want context.Canceled", err)
		}
		// The driver finished the cancellation with the server, so nothing of
		// the read is left on the connection.
		var x int
		if err := conn.QueryRowContext(context.Background(), "SELECT 42").Scan(&x); err != nil || x != 42 {
			t.Errorf("the next query on the connection: %d, %v; want 42", x, err)
		}
	}

	t.Run("while rows arrive faster than the sink takes them", func(t *testing.T) {
		var sink *kept
		read(t, f.Conn(), endless, func(ctx context.Context, cancel func()) mssqldb.RawRowSink {
			sink = &kept{onRow: func(rows int) error {
				if rows == 100 {
					cancel()
				}
				if rows > 100 {
					time.Sleep(10 * time.Millisecond)
				}
				return nil
			}}
			return sink
		})
		if len(sink.rows) != 100 {
			t.Errorf("the sink was given %d rows, want none after the 100th, which cancelled", len(sink.rows))
		}
	})

	t.Run("while the sink waits, and gives up with the context", func(t *testing.T) {
		read(t, f.Conn(), endless, func(ctx context.Context, cancel func()) mssqldb.RawRowSink {
			return &kept{onRow: func(int) error {
				time.AfterFunc(100*time.Millisecond, cancel)
				<-ctx.Done()
				return ctx.Err()
			}}
		})
	})

	t.Run("before the first row", func(t *testing.T) {
		read(t, f.Conn(), "WAITFOR DELAY '00:00:20'; SELECT 1 AS x", func(ctx context.Context, cancel func()) mssqldb.RawRowSink {
			time.AfterFunc(200*time.Millisecond, cancel)
			return &kept{}
		})
	})
}

// lateContext is a query's context that hears of its parent's cancellation a
// while after the parent's own Done has closed. A cancellation always reaches
// a derived context after its parent, and the driver reads under one derived
// from the query's; this makes the moment between the two long.
type lateContext struct {
	context.Context
	done chan struct{}
}

func newLateContext(parent context.Context, late time.Duration) *lateContext {
	c := &lateContext{Context: parent, done: make(chan struct{})}
	context.AfterFunc(parent, func() {
		time.Sleep(late)
		close(c.done)
	})
	return c
}

func (c *lateContext) Done() <-chan struct{} { return c.done }

func (c *lateContext) Err() error {
	select {
	case <-c.done:
		return c.Context.Err()
	default:
		return nil
	}
}

// A sink that waits on its context can give up before the driver's own
// context is done. That is the cancellation, not a fault of the sink's: the
// connection is kept.
func TestASinkThatHearsOfTheCancelBeforeTheDriverKeepsTheConnection(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	for name, query := range map[string]string{
		"with rows still to come": endless,
		// The response ends before the driver's context is done.
		"on the last row": "SELECT 1 AS x",
	} {
		t.Run(name, func(t *testing.T) {
			conn := f.Conn()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			sink := &kept{onRow: func(int) error {
				cancel()
				return ctx.Err()
			}}
			err := conn.Raw(func(dc any) error {
				// The driver's own answer, as in the test below.
				return driverRead(newLateContext(mssqldb.WithRawRows(ctx, sink), 100*time.Millisecond), dc.(*mssqldb.Conn), query)
			})
			var cut mssqldb.Error
			if !errors.Is(err, context.Canceled) && !(errors.As(err, &cut) && strings.Contains(cut.Message, "cut short")) {
				t.Errorf("error = %v, want context.Canceled or the read cut short", err)
			}
			if len(sink.rows) != 1 {
				t.Errorf("the sink was given %d rows, want none after the first, which cancelled", len(sink.rows))
			}
			var x int
			if err := conn.QueryRowContext(context.Background(), "SELECT 42").Scan(&x); err != nil || x != 42 {
				t.Errorf("the next query on the connection: %d, %v; want 42", x, err)
			}
		})
	}
}

// The whole result is on its way before the sink's first row returns, so the
// server has nothing left to stop: the rows not handed over must still make
// the read fail, not end as if it were complete.
func TestARawReadCutShortNeverLooksComplete(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	conn := f.Conn()
	for range 20 {
		ctx, cancel := context.WithCancel(context.Background())
		sink := &kept{onRow: func(int) error {
			cancel()
			return nil
		}}
		err := conn.Raw(func(dc any) error {
			// The driver's own rows: database/sql would say the context
			// is done whatever the driver said.
			return driverRead(mssqldb.WithRawRows(ctx, sink), dc.(*mssqldb.Conn), "SELECT 1 AS x UNION ALL SELECT 2 UNION ALL SELECT 3")
		})
		cancel()
		if err == nil {
			t.Fatalf("the read ended with no error after %d of 3 rows", len(sink.rows))
		}
		conn = f.Conn()
	}
}

func TestASinksErrorEndsTheReadAndTheConnection(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	refused := errors.New("refused by the sink")
	conn := f.Conn()
	started := time.Now()
	err := readRaw(context.Background(), conn, &kept{onRow: func(rows int) error {
		if rows == 3 {
			return refused
		}
		return nil
	}}, endless)
	if !errors.Is(err, refused) {
		t.Errorf("error = %v, want the sink's own", err)
	}
	if took := time.Since(started); took > 10*time.Second {
		t.Errorf("the read took %s to end", took)
	}
	// The rest of the rows is still on that connection: it must answer no
	// other query with them.
	var x int
	if err := conn.QueryRowContext(context.Background(), "SELECT 42").Scan(&x); !errors.Is(err, driver.ErrBadConn) {
		t.Errorf("another query on the connection: %d, %v; want driver.ErrBadConn", x, err)
	}
}

func TestAColumnWithNoRawReadIsRefusedByName(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sink := &kept{}
	err := readRaw(context.Background(), f.Conn(), sink, "SELECT 1 AS x, CAST(1 AS sql_variant) AS anything")
	if err == nil || !strings.Contains(err.Error(), "anything") {
		t.Errorf("error = %v, want one that names the column", err)
	}
	if len(sink.rows) != 0 {
		t.Errorf("%d rows were handed over", len(sink.rows))
	}
}

// Without a sink in its context a query's rows are the driver's, as before.
func TestAQueryWithNoSinkIsReadAsTheDriverReadsIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	conn := f.Conn()
	if err := readRaw(context.Background(), conn, &kept{}, "SELECT 1 AS x"); err != nil {
		t.Fatal(err)
	}
	var x int
	if err := conn.QueryRowContext(context.Background(), "SELECT 42 AS x").Scan(&x); err != nil || x != 42 {
		t.Errorf("x = %d, %v; want 42", x, err)
	}
}
