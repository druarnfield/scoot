package duck_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
)

// DuckDB runs the row counter on several of its threads at once when a
// statement has rows enough to share out. Under `go test -race` this test
// also holds the counter to having no data race there.
func TestTheRowCounterCountsEveryRowOfAStatementDuckDBRunsOnManyThreads(t *testing.T) {
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{ExtensionDir: extensionDir(t)})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const rows = 3_000_000
	if _, err := db.ExecContext(ctx, "SET threads = 8"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "CREATE TABLE numbers AS SELECT range AS n FROM range(?)", rows); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		var seen atomic.Int64
		var kept int64
		err := db.QueryRowContext(duck.CountRows(ctx, &seen), "SELECT count(*) FROM numbers WHERE "+duck.RowCounter).Scan(&kept)
		if err != nil {
			t.Fatal(err)
		}
		if kept != rows || seen.Load() != rows {
			t.Fatalf("the statement kept %d rows and the counter saw %d; want %d of each", kept, seen.Load(), rows)
		}
	}
}
