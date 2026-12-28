package fileread

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// errHoldsRow is why a read that only looks for a row ends at its first.
var errHoldsRow = errors.New("the file holds a row")

// HoldsRow says whether the read's one data file gives any row, by the rules
// a run reads it by. A Parquet file's footer says so. Any other file is read
// by the read a run makes of it, which ends soon after the first rows arrive,
// so that a long file is not read through. The error is of a file that could
// not be read as far as that.
func (r Read) HoldsRow(ctx context.Context, db *duck.DB) (bool, error) {
	if len(r.Files) != 1 {
		return false, fmt.Errorf("%d data files were to be looked at for a row, and it is one at a time", len(r.Files))
	}
	if r.Format == Parquet {
		if err := named(r.Files[0]); err != nil {
			return false, err
		}
		var rows int64
		statement := "SELECT count(*) FROM " + parquetRows(r.Files[0])
		duck.Trace(ctx, statement)
		if err := db.QueryRowContext(ctx, statement).Scan(&rows); err != nil {
			return false, unreadableParquet(ctx, r.Files[0], err)
		}
		return rows > 0, nil
	}
	r.FileFinished, r.FirstRecord = nil, nil
	const table = "scoot_holds_row"
	reading, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	var seen atomic.Int64
	done, watched := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(watched)
		tick := time.NewTicker(time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				if seen.Load() > 0 {
					stop(errHoldsRow)
					return
				}
			}
		}
	}()
	rows, err := r.Into(duck.CountRows(reading, &seen), db, table)
	close(done)
	<-watched
	if err == nil {
		// Best effort: the table goes with the DuckDB if this fails.
		_, _ = db.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS "+sqltext.DuckName(table))
	}
	switch {
	case ctx.Err() != nil:
		return false, context.Cause(ctx)
	case rows > 0 || seen.Load() > 0:
		return true, nil // whatever is wrong further on is the run's to say
	}
	return false, err
}
