package ssas

// The hand-off between the reader goroutine and the table function (SSAS
// spec #123, section 8), driven without DuckDB: the function's side of the
// queue is the test.

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// The sizes are fixed in code, and a batch is one DuckDB vector.
func TestABatchIsOneDuckDBVectorAndTheQueueIsShort(t *testing.T) {
	if blockRows != 2048 || queueDepth != 4 {
		t.Errorf("batches of %d rows, %d deep; the spec fixes 2,048 rows, and a queue of a few batches", blockRows, queueDepth)
	}
}

// numbered is a statement of n rows of one integer column, at its schema
// block, and the DuckDB to stage it in.
func numbered(t *testing.T, n int) (*Statement, *duck.DB) {
	t.Helper()
	var rows []string
	for i := range n {
		rows = append(rows, fmt.Sprintf("<id>%d</id>", i))
	}
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply("EVALUATE t", xmlatest.Rowset([]xmlatest.Field{{Name: "id", Type: "xsd:long"}}, rows...))
	conn, err := Open(context.Background(), Config{
		Host: srv.Host(), Port: srv.Port(), User: xmlatest.Domain + `\` + xmlatest.User, Password: xmlatest.Password,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	st, err := conn.Query(context.Background(), "EVALUATE t", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	db, err := duck.Open(context.Background(), duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return st, db
}

// A slow DuckDB slows the reader: with nobody taking batches the reader
// fills the queue and waits, however many rows the server has sent, and it
// goes on as batches are taken.
func TestTheReaderWaitsWhileTheQueueIsFull(t *testing.T) {
	const n = 20 * blockRows
	st, _ := numbered(t, n)
	a, err := st.attempt(context.Background(), Staging{Names: []string{"id"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	go a.fill(st.rows)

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

	// Taking batches lets the reader go on, to the last row.
	rows, next := 0, int64(0)
	for b := range a.queue {
		if b.err != nil {
			t.Fatal(b.err)
		}
		if b.rows > blockRows {
			t.Fatalf("a batch of %d rows, more than a vector's %d", b.rows, blockRows)
		}
		for i := range b.rows {
			if got := b.values[i].Int; got != next {
				t.Fatalf("row %d holds %d", next, got)
			}
			next++
		}
		rows += b.rows
		// What the function has emptied goes back to the reader.
		select {
		case a.free <- b.values:
		default:
		}
	}
	if rows != n {
		t.Errorf("the reader handed over %d rows, want %d", rows, n)
	}
}

// DuckDB binds a function more than once for one statement, so nothing of
// an attempt is made at bind: a statement described and then run, bound
// each time, still stages every row once.
func TestBindingAgainDoesNotStartTheRowsAgain(t *testing.T) {
	const n = 5000
	st, db := numbered(t, n)
	ctx := context.Background()
	a, err := st.attempt(ctx, Staging{Names: []string{"id"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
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
	go a.fill(st.rows)
	var count, sum int64
	if err := db.QueryRowContext(ctx, "SELECT count(*), sum(id) FROM "+from).Scan(&count, &sum); err != nil {
		t.Fatal(err)
	}
	if count != n || sum != n*(n-1)/2 {
		t.Errorf("%d rows summing to %d, want %d summing to %d", count, sum, n, n*(n-1)/2)
	}

	// Once the attempt is over its key names nothing.
	attempts.Delete("the-key")
	if _, err := db.ExecContext(ctx, "SELECT * FROM "+from); err == nil || !strings.Contains(err.Error(), "scoot's own") {
		t.Errorf("a key that is over: %v", err)
	}
}
