package tablefunc_test

import (
	"context"
	"errors"
	"math/big"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

func duckDB(t *testing.T) *duck.DB {
	t.Helper()
	db, err := duck.Open(context.Background(), duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// rows is a reader of n rows, each written by row, that ends in err.
type rows struct {
	n, next int
	row     func(b *tablefunc.Batch, i int) error
	err     error
	reads   atomic.Int64
	stopped atomic.Bool
	// block, when set, is waited on before the first row.
	block chan struct{}
}

func (r *rows) Read(b *tablefunc.Batch) (bool, error) {
	r.reads.Add(1)
	if r.block != nil {
		<-r.block
	}
	for !b.Full() {
		if r.next == r.n {
			return false, r.err
		}
		if err := r.row(b, r.next); err != nil {
			return false, err
		}
		b.Add()
		r.next++
	}
	return true, nil
}

func (r *rows) Stop() {
	r.stopped.Store(true)
	if r.block != nil {
		select {
		case <-r.block:
		default:
			close(r.block)
		}
	}
}

func ids(n int) *rows {
	return &rows{n: n, row: func(b *tablefunc.Batch, i int) error { b.Int(0, int64(i)); return nil }}
}

var idColumn = []tablefunc.Column{{Name: "id", Kind: tablefunc.Integer}}

func tables(t *testing.T, db *duck.DB) []string {
	t.Helper()
	r, err := db.QueryContext(context.Background(), "SELECT table_name FROM information_schema.tables ORDER BY 1")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var names []string
	for r.Next() {
		var name string
		if err := r.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	return names
}

// Every kind of column lands as its DuckDB type, NULLs included, and a
// timestamp given as microseconds is that instant with no time zone applied.
func TestEveryKindLandsAsItsDuckDBType(t *testing.T) {
	db := duckDB(t)
	columns := []tablefunc.Column{
		{Name: "i", Kind: tablefunc.Integer},
		{Name: "d", Kind: tablefunc.Double},
		{Name: "m", Kind: tablefunc.Decimal, Precision: 19, Scale: 4},
		{Name: "w", Kind: tablefunc.Decimal, Precision: 38, Scale: 0},
		{Name: "s", Kind: tablefunc.Decimal, Precision: 5, Scale: 2},
		{Name: "t", Kind: tablefunc.Text},
		{Name: "b", Kind: tablefunc.Bytes},
		{Name: "o", Kind: tablefunc.Boolean},
		{Name: "ts", Kind: tablefunc.Timestamp},
	}
	wide, _ := new(big.Int).SetString("12345678901234567890123456789", 10)
	at := time.Date(1999, 12, 31, 23, 59, 58, 123456000, time.UTC)
	r := &rows{n: 2, row: func(b *tablefunc.Batch, i int) error {
		if i == 1 {
			for col := range columns {
				b.Null(col)
			}
			return nil
		}
		b.Int(0, -42)
		b.Double(1, 2.5)
		b.Decimal(2, 123456789) // 12345.6789
		b.WideDecimal(3, wide)
		b.Decimal(4, -314)
		b.Text(5, "héllo")
		b.Bytes(6, []byte{0, 1, 2})
		b.Bool(7, true)
		b.Timestamp(8, at.UnixMicro())
		return nil
	}}
	n, err := tablefunc.Run(context.Background(), db, tablefunc.Statement{Table: "extract"}, columns, r)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("%d rows, want 2", n)
	}

	types, err := db.QueryContext(context.Background(), "SELECT data_type FROM information_schema.columns WHERE table_name = 'extract' ORDER BY ordinal_position")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for types.Next() {
		var s string
		_ = types.Scan(&s)
		got = append(got, s)
	}
	types.Close()
	want := []string{"BIGINT", "DOUBLE", "DECIMAL(19,4)", "DECIMAL(38,0)", "DECIMAL(5,2)", "VARCHAR", "BLOB", "BOOLEAN", "TIMESTAMP"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the types are %v, want %v", got, want)
	}

	var text string
	if err := db.QueryRowContext(context.Background(),
		"SELECT concat_ws('|', i, d, m, w, s, t, hex(b), o, strftime(ts, '%Y-%m-%d %H:%M:%S.%f')) FROM extract WHERE i IS NOT NULL").Scan(&text); err != nil {
		t.Fatal(err)
	}
	if want := "-42|2.5|12345.6789|12345678901234567890123456789|-3.14|héllo|000102|true|1999-12-31 23:59:58.123456"; text != want {
		t.Errorf("the row is %s, want %s", text, want)
	}
	var nulls int
	if err := db.QueryRowContext(context.Background(),
		"SELECT count(*) FROM extract WHERE i IS NULL AND d IS NULL AND m IS NULL AND w IS NULL AND s IS NULL AND t IS NULL AND b IS NULL AND o IS NULL AND ts IS NULL").Scan(&nulls); err != nil {
		t.Fatal(err)
	}
	if nulls != 1 {
		t.Errorf("%d rows of NULLs, want 1", nulls)
	}
}

// Many batches land every row once, in order, and the stage expressions are
// the kind's.
func TestManyBatchesLandEveryRowThroughTheStageExpressions(t *testing.T) {
	const n = 10*2048 + 7
	db := duckDB(t)
	got, err := tablefunc.Run(context.Background(), db, tablefunc.Statement{Table: "extract", Select: "id * 2 AS doubled"}, idColumn, ids(n))
	if err != nil {
		t.Fatal(err)
	}
	var count, sum int64
	if err := db.QueryRowContext(context.Background(), "SELECT count(*), sum(doubled) FROM extract").Scan(&count, &sum); err != nil {
		t.Fatal(err)
	}
	if got != n || count != n || sum != n*(n-1) {
		t.Errorf("Run said %d; the table holds %d rows summing to %d, want %d summing to %d", got, count, sum, n, n*(n-1))
	}
}

// An insert adds the rows to the table that is there.
func TestAnInsertAddsToTheTableThatIsThere(t *testing.T) {
	db := duckDB(t)
	ctx := context.Background()
	if _, err := tablefunc.Run(ctx, db, tablefunc.Statement{Table: "extract"}, idColumn, ids(3)); err != nil {
		t.Fatal(err)
	}
	n, err := tablefunc.Run(ctx, db, tablefunc.Statement{Table: "extract", Insert: true}, idColumn, ids(5))
	if err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM extract").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if n != 5 || count != 8 {
		t.Errorf("the insert said %d and the table holds %d, want 5 and 8", n, count)
	}
}

// A reader error at any point, even after the last row, fails the DuckDB
// statement with the reader's own error and leaves no extract table.
func TestAReaderErrorAtAnyPointFailsTheStatementAndLeavesNoTable(t *testing.T) {
	broken := errors.New("the source broke")
	for name, r := range map[string]*rows{
		"before any row": {n: 0, err: broken},
		"in the first batch": {n: 5000, row: func(b *tablefunc.Batch, i int) error {
			if i == 100 {
				return broken
			}
			b.Int(0, int64(i))
			return nil
		}},
		"in a later batch": {n: 5000, row: func(b *tablefunc.Batch, i int) error {
			if i == 4500 {
				return broken
			}
			b.Int(0, int64(i))
			return nil
		}},
		"after the last row":                  {n: 5000, row: func(b *tablefunc.Batch, i int) error { b.Int(0, int64(i)); return nil }, err: broken},
		"after a last row that fills a batch": {n: 2048, row: func(b *tablefunc.Batch, i int) error { b.Int(0, int64(i)); return nil }, err: broken},
	} {
		t.Run(name, func(t *testing.T) {
			db := duckDB(t)
			n, err := tablefunc.Run(context.Background(), db, tablefunc.Statement{Table: "extract"}, idColumn, r)
			if !errors.Is(err, broken) || err.Error() != broken.Error() {
				t.Errorf("Run: %d, %v; want the reader's error as it is", n, err)
			}
			if got := tables(t, db); len(got) != 0 {
				t.Errorf("the tables are %v, want none", got)
			}
		})
	}
}

// A failed insert leaves none of its rows.
func TestAFailedInsertLeavesNoneOfItsRows(t *testing.T) {
	db := duckDB(t)
	ctx := context.Background()
	if _, err := tablefunc.Run(ctx, db, tablefunc.Statement{Table: "extract"}, idColumn, ids(3)); err != nil {
		t.Fatal(err)
	}
	r := ids(5000)
	r.err = errors.New("late")
	if _, err := tablefunc.Run(ctx, db, tablefunc.Statement{Table: "extract", Insert: true}, idColumn, r); err == nil {
		t.Fatal("the insert succeeded")
	}
	var count int64
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM extract").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Errorf("the table holds %d rows, want the 3 it held", count)
	}
}

// Columns the function cannot stage are refused before any DuckDB statement
// starts: the reader is never asked for a row and no table is made.
func TestColumnsThatCannotBeStagedStartNoStatement(t *testing.T) {
	for name, columns := range map[string][]tablefunc.Column{
		"no columns":             nil,
		"a decimal too wide":     {{Name: "m", Kind: tablefunc.Decimal, Precision: 39}},
		"a scale over the width": {{Name: "m", Kind: tablefunc.Decimal, Precision: 4, Scale: 5}},
		"an unknown kind":        {{Name: "x", Kind: tablefunc.Kind(99)}},
	} {
		t.Run(name, func(t *testing.T) {
			db := duckDB(t)
			r := ids(3)
			if _, err := tablefunc.Run(context.Background(), db, tablefunc.Statement{Table: "extract"}, columns, r); err == nil {
				t.Fatal("Run succeeded")
			}
			if r.reads.Load() != 0 {
				t.Error("the reader was asked for rows")
			}
			if got := tables(t, db); len(got) != 0 {
				t.Errorf("the tables are %v, want none", got)
			}
		})
	}
}

// A cancel stops the function waiting on the queue and the reader is told
// to stop: Run returns promptly with the context's cause and no table.
func TestACancelStopsTheStatementPromptly(t *testing.T) {
	db := duckDB(t)
	r := ids(5)
	r.block = make(chan struct{})
	cause := errors.New("called off")
	ctx, cancel := context.WithCancelCause(context.Background())
	go func() {
		for r.reads.Load() == 0 {
			time.Sleep(time.Millisecond)
		}
		cancel(cause)
	}()
	done := make(chan error, 1)
	go func() {
		_, err := tablefunc.Run(ctx, db, tablefunc.Statement{Table: "extract"}, idColumn, r)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, cause) {
			t.Errorf("Run: %v, want the cancel's cause", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after the cancel")
	}
	if !r.stopped.Load() {
		t.Error("the reader was not told to stop")
	}
	if got := tables(t, db); len(got) != 0 {
		t.Errorf("the tables are %v, want none", got)
	}
}

// The rows are counted into the context's counter as DuckDB sees them.
func TestTheRowsAreCounted(t *testing.T) {
	db := duckDB(t)
	var counted atomic.Int64
	if _, err := tablefunc.Run(duck.CountRows(context.Background(), &counted), db, tablefunc.Statement{Table: "extract"}, idColumn, ids(3000)); err != nil {
		t.Fatal(err)
	}
	if counted.Load() != 3000 {
		t.Errorf("%d rows counted, want 3000", counted.Load())
	}
}

// The table function is the engine's own: SQL that names it, with an
// argument or without, is refused, also on a DuckDB that has run it.
func TestNothingButRunCanCallTheTableFunction(t *testing.T) {
	db := duckDB(t)
	if _, err := tablefunc.Run(context.Background(), db, tablefunc.Statement{Table: "extract"}, idColumn, ids(3)); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"SELECT * FROM scoot_rows()",
		"SELECT * FROM scoot_rows('')",
		"SELECT * FROM scoot_rows('00000000000000000000000000000000')",
		"SELECT * FROM scoot_rows(NULL)",
	} {
		r, err := db.QueryContext(context.Background(), sql)
		if err == nil {
			r.Close()
			t.Errorf("%s ran", sql)
		} else if !strings.Contains(err.Error(), "scoot's own") && !strings.Contains(err.Error(), "Binder") {
			t.Errorf("%s: %v", sql, err)
		}
	}
}
