package tablefunc_test

// A cancel that comes once DuckDB has run the statement to its end, and
// before Run has read from it how many rows it landed.

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// lateCancel is a context that is cancelled at that moment: when
// database/sql, given the statement's result by the driver, begins to watch
// the context for as long as the result is open.
type lateCancel struct {
	context.Context
	cancel context.CancelCauseFunc
	cause  error
}

func newLateCancel(cause error) *lateCancel {
	ctx, cancel := context.WithCancelCause(context.Background())
	return &lateCancel{ctx, cancel, cause}
}

func (c *lateCancel) Done() <-chan struct{} {
	callers := make([]uintptr, 16)
	frames := runtime.CallersFrames(callers[:runtime.Callers(2, callers)])
	for {
		frame, more := frames.Next()
		if strings.HasSuffix(frame.Function, "sql.(*Rows).initContextClose") {
			c.cancel(c.cause)
			break
		}
		if !more {
			break
		}
	}
	return c.Context.Done()
}

// cancelledLate calls run under contexts cancelled at that moment until it
// has failed five times, and has check look at what each call left. Whether a
// call fails is database/sql's to decide: it may have read the result before
// it sees the cancel, and the call then succeeds. About one in six fails on
// four processors, and fewer on one.
func cancelledLate(t *testing.T, run func(ctx context.Context, try int) (int64, error), check func(try int, failed bool)) {
	t.Helper()
	cause := errors.New("called off")
	failed := 0
	for try := 0; failed < 5; try++ {
		if try == 5000 {
			t.Fatalf("%d of %d calls failed, want 5: the cancel no longer comes when the statement has ended", failed, try)
		}
		ctx := newLateCancel(cause)
		_, err := run(ctx, try)
		if ctx.Err() == nil {
			t.Fatal("the context was not cancelled: database/sql no longer watches it where this test looks")
		}
		if err != nil {
			failed++
			if !errors.Is(err, cause) {
				t.Fatalf("Run: %v, want the cancel's cause", err)
			}
		}
		check(try, err != nil)
	}
}

func count(t *testing.T, db *duck.DB, query string) (n int64) {
	t.Helper()
	if err := db.QueryRowContext(context.Background(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A statement DuckDB has finished is still undone when Run fails: a caller
// told of an error finds no table.
func TestACancelAfterTheStatementHasEndedLeavesNoTable(t *testing.T) {
	db := duckDB(t)
	cancelledLate(t, func(ctx context.Context, try int) (int64, error) {
		return tablefunc.Run(ctx, db, tablefunc.Statement{Table: fmt.Sprintf("extract_%d", try)}, idColumn, ids(3))
	}, func(try int, failed bool) {
		want := int64(1)
		if failed {
			want = 0
		}
		table := fmt.Sprintf("extract_%d", try)
		if got := count(t, db, "SELECT count(*) FROM duckdb_tables() WHERE table_name = '"+table+"'"); got != want {
			t.Fatalf("Run failed: %t, and there are %d tables %s, want %d", failed, got, table, want)
		}
	})
}

// An insert leaves none of its rows, which a drop could not take back out.
func TestACancelAfterTheInsertHasEndedLeavesNoneOfItsRows(t *testing.T) {
	db := duckDB(t)
	if _, err := tablefunc.Run(context.Background(), db, tablefunc.Statement{Table: "extract"}, idColumn, ids(1)); err != nil {
		t.Fatal(err)
	}
	want := int64(1)
	cancelledLate(t, func(ctx context.Context, _ int) (int64, error) {
		return tablefunc.Run(ctx, db, tablefunc.Statement{Table: "extract", Insert: true}, idColumn, ids(3))
	}, func(_ int, failed bool) {
		if !failed {
			want += 3
		}
		if got := count(t, db, "SELECT count(*) FROM extract"); got != want {
			t.Fatalf("Run failed: %t, and the table holds %d rows, want %d", failed, got, want)
		}
	})
}
