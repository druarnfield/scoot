package tablefunc_test

// A kind that fills its batches on goroutines of its own (#430): it takes
// empty batches, fills several at once and hands each over in the order of
// its rows.

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/druarnfield/scoot/internal/tablefunc"
)

// together fills batches of ids on several goroutines, the later batches
// first, and hands them over in the order of the ids.
type together struct {
	batches int
	err     error
}

const perBatch = 2048

func (f *together) Fill(to *tablefunc.Batches) error {
	filled := make([]*tablefunc.Batch, f.batches)
	var wg sync.WaitGroup
	for at := f.batches - 1; at >= 0; at-- {
		wg.Go(func() {
			b := to.Empty()
			for i := range perBatch {
				b.Int(0, int64(at*perBatch+i))
				b.Add()
			}
			filled[at] = b
		})
	}
	wg.Wait()
	for _, b := range filled {
		if !to.Hand(b) {
			return nil
		}
	}
	return f.err
}

func (f *together) Stop() {}

func TestBatchesFilledTogetherLandInTheOrderTheyAreHanded(t *testing.T) {
	const batches = 40
	db := duckDB(t)
	n, err := tablefunc.RunFilled(context.Background(), db, tablefunc.Statement{Table: "extract"}, idColumn, &together{batches: batches})
	if err != nil || n != batches*perBatch {
		t.Fatalf("landed %d rows, %v; want %d", n, err, batches*perBatch)
	}
	var count, outOfPlace int64
	if err := db.QueryRowContext(context.Background(), "SELECT count(*), count(*) FILTER (id <> rowid) FROM extract").Scan(&count, &outOfPlace); err != nil {
		t.Fatal(err)
	}
	if count != batches*perBatch || outOfPlace != 0 {
		t.Errorf("the table holds %d rows, %d of them out of place", count, outOfPlace)
	}
}

func TestAFillersErrorAfterItsRowsFailsTheStatementAndLeavesNoTable(t *testing.T) {
	broken := errors.New("the source broke")
	db := duckDB(t)
	n, err := tablefunc.RunFilled(context.Background(), db, tablefunc.Statement{Table: "extract"}, idColumn, &together{batches: 3, err: broken})
	if !errors.Is(err, broken) || err.Error() != broken.Error() {
		t.Errorf("RunFilled: %d, %v; want the filler's error as it is", n, err)
	}
	if got := tables(t, db); len(got) != 0 {
		t.Errorf("the tables are %v, want none", got)
	}
}

// A statement that ends before the rows do stops the filler: handing a batch
// over says so, and Stop is called for a filler that has not returned.
func TestAFillerIsStoppedWhenTheStatementEndsBeforeItsRows(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	why := errors.New("the run was cancelled")
	f := &endless{stopped: make(chan struct{}), handed: func(n int) {
		if n == 20 {
			cancel(why)
		}
	}}
	_, err := tablefunc.RunFilled(ctx, duckDB(t), tablefunc.Statement{Table: "extract"}, idColumn, f)
	if !errors.Is(err, why) {
		t.Errorf("got %v, want the cancel's cause", err)
	}
	select {
	case <-f.stopped:
	default:
		t.Error("the filler was not stopped")
	}
}

// endless hands batches over until it is refused one, then waits to be
// stopped.
type endless struct {
	stopped chan struct{}
	handed  func(int)
}

func (f *endless) Fill(to *tablefunc.Batches) error {
	for n := 1; ; n++ {
		b := to.Empty()
		b.Int(0, int64(n))
		b.Add()
		if !to.Hand(b) {
			<-f.stopped
			return nil
		}
		f.handed(n)
	}
}

func (f *endless) Stop() { close(f.stopped) }
