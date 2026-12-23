package tablefunc

// The hand-off between the reader goroutine and the function, driven
// without DuckDB: the function's side of the queue is the test.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/duckdb/duckdb-go/v2"

	"github.com/druarnfield/scoot/internal/duck"
)

// The sizes are fixed in code, and a batch is one DuckDB vector.
func TestABatchIsOneDuckDBVectorAndTheQueueIsShort(t *testing.T) {
	if batchRows != 2048 || queueDepth != 4 {
		t.Errorf("batches of %d rows, %d deep; the spec fixes 2,048 rows and a queue of 4", batchRows, queueDepth)
	}
}

// counting is a reader of n rows of one integer column, numbered from 0.
type counting struct{ n, next int }

func (c *counting) Read(b *Batch) (bool, error) {
	for !b.Full() && c.next < c.n {
		b.Int(0, int64(c.next))
		b.Add()
		c.next++
	}
	return c.next < c.n, nil
}

func (c *counting) Stop() {}

var idColumn = []Column{{Name: "id", Kind: Integer}}

func idAttempt(t *testing.T, ctx context.Context) *attempt {
	t.Helper()
	info, err := idColumn[0].typeInfo()
	if err != nil {
		t.Fatal(err)
	}
	return newAttempt(ctx, idColumn, []duckdb.ColumnInfo{{Name: "id", T: info}})
}

// A slow DuckDB slows the reader: with nobody taking batches the reader
// fills the queue and waits, however many rows there are, and it goes on as
// batches are taken.
func TestTheReaderWaitsWhileTheQueueIsFull(t *testing.T) {
	const n = 20 * batchRows
	a := idAttempt(t, context.Background())
	go a.fill(&counting{n: n})

	deadline := time.Now().Add(10 * time.Second)
	for len(a.queue) < queueDepth {
		if time.Now().After(deadline) {
			t.Fatalf("the queue holds %d batches after 10 seconds, want %d", len(a.queue), queueDepth)
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case <-a.read:
		t.Fatal("the reader finished with the queue full and most rows unread")
	case <-time.After(200 * time.Millisecond):
	}
	if got := len(a.queue); got != queueDepth {
		t.Errorf("the queue holds %d batches, want it full at %d", got, queueDepth)
	}

	rows, next := 0, int64(0)
	for b := range a.queue {
		if b.err != nil {
			t.Fatal(b.err)
		}
		if b.rows > batchRows {
			t.Fatalf("a batch of %d rows, more than a vector's %d", b.rows, batchRows)
		}
		for i := range b.rows {
			if got := b.cols[0].ints[i]; got != next {
				t.Fatalf("row %d holds %d", next, got)
			}
			next++
		}
		rows += b.rows
		select {
		case a.free <- b:
		default:
		}
	}
	if rows != n {
		t.Errorf("the reader handed over %d rows, want %d", rows, n)
	}
}

// DuckDB binds a function more than once for one statement, so nothing of
// an attempt is made at bind: a statement described and then run, bound
// each time, still lands every row once.
func TestBindingAgainDoesNotStartTheRowsAgain(t *testing.T) {
	const n = 5000
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	a := idAttempt(t, ctx)
	if err := register(ctx, db); err != nil {
		t.Fatal(err)
	}
	attempts.Store("the-key", a)
	defer attempts.Delete("the-key")

	const from = rowsFunction + "('the-key')"
	for range 3 {
		var name, typ string
		if err := db.QueryRowContext(ctx, "SELECT column_name, column_type FROM (DESCRIBE SELECT * FROM "+from+")").Scan(&name, &typ); err != nil {
			t.Fatalf("describing the function: %v", err)
		}
		if name != "id" || typ != "BIGINT" {
			t.Errorf("the function's column is %s %s", name, typ)
		}
	}
	go a.fill(&counting{n: n})
	var count, sum int64
	if err := db.QueryRowContext(ctx, "SELECT count(*), sum(id) FROM "+from).Scan(&count, &sum); err != nil {
		t.Fatal(err)
	}
	if count != n || sum != n*(n-1)/2 {
		t.Errorf("%d rows summing to %d, want %d summing to %d", count, sum, n, n*(n-1)/2)
	}

	attempts.Delete("the-key")
	if _, err := db.ExecContext(ctx, "SELECT * FROM "+from); err == nil || !strings.Contains(err.Error(), "scoot's own") {
		t.Errorf("a key that is over: %v", err)
	}
}

// texts is a reader of n rows of one text column, each a text of its own.
type texts struct{ n, next int }

func (r *texts) Read(b *Batch) (bool, error) {
	for !b.Full() && r.next < r.n {
		b.Text(0, strings.Repeat("x", 100)+string(rune('a'+r.next%26)))
		b.Add()
		r.next++
	}
	return r.next < r.n, nil
}

func (r *texts) Stop() {}

// A batch DuckDB has emptied lets go of its rows' text at once: a batch
// waiting to be filled again holds none, so the Go heap holds only the rows
// on their way to DuckDB and not those it already has.
func TestABatchDuckDBHasEmptiedHoldsNoText(t *testing.T) {
	const n = 10 * batchRows
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	columns := []Column{{Name: "t", Kind: Text}}
	info, err := columns[0].typeInfo()
	if err != nil {
		t.Fatal(err)
	}
	a := newAttempt(ctx, columns, []duckdb.ColumnInfo{{Name: "t", T: info}})
	if err := register(ctx, db); err != nil {
		t.Fatal(err)
	}
	attempts.Store("the-key", a)
	defer attempts.Delete("the-key")
	go a.fill(&texts{n: n})
	var count int64
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+rowsFunction+"('the-key')").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != n {
		t.Fatalf("%d rows, want %d", count, n)
	}
	<-a.read
	freed := 0
	for len(a.free) > 0 {
		b := <-a.free
		freed++
		for i, s := range b.cols[0].texts {
			if s != "" {
				t.Fatalf("an emptied batch still holds the text of its row %d", i)
			}
		}
	}
	if freed == 0 {
		t.Fatal("no batch came back to be filled again")
	}
}
