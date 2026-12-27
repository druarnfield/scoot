package fileread_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/fileread"
)

// A cancel may come while the read still asks DuckDB for its settings, or
// while a file is copied for it: whenever it comes, the error is the
// cancel's cause and not DuckDB's word for being interrupted.
func TestACancelIsTheErrorWheneverInTheReadItComes(t *testing.T) {
	db := duckDB(t)
	why := errors.New("the run was cancelled")
	file := dataFile(t, "orders.csv", utf16Text(bigEndian, "\ufeffa,b\n"+strings.Repeat("1,2\n", 20_000)))
	read := fileread.Read{Format: "csv", CSV: fileread.CSVKeys{Encoding: "utf-16"}, Files: []fileread.DataFile{file}, Columns: columns("a int")}
	cancelled := 0
	for try := range 150 {
		ctx, cancel := context.WithCancelCause(context.Background())
		stop := time.AfterFunc(time.Duration(try)*50*time.Microsecond, func() { cancel(why) })
		_, err := read.Into(ctx, db, "orders")
		stop.Stop()
		cancel(nil)
		if err == nil {
			if _, err := db.ExecContext(context.Background(), "DROP TABLE orders"); err != nil {
				t.Fatal(err)
			}
			continue
		}
		cancelled++
		if !errors.Is(err, why) {
			t.Fatalf("cancelled after %d µs: got %v, want the cancel's cause", try*50, err)
		}
	}
	if cancelled == 0 {
		t.Error("no read was cancelled")
	}
}
