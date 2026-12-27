package fileread_test

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/fileread"
)

// A scratch measurement of #432: the read at other sizes of range.
func TestScratchRanges(t *testing.T) {
	rows, _ := strconv.Atoi(os.Getenv("SCOOT_SCRATCH_ROWS"))
	if rows == 0 {
		t.Skip("scratch")
	}
	path := scratchFile(t, rows)
	info, _ := os.Stat(path)
	ctx := context.Background()
	columns := make([]fileread.Column, len(scratchColumns))
	for i, c := range scratchColumns {
		columns[i] = fileread.Column{Name: c.name, Type: c.typ, Nullable: true}
	}
	for _, size := range []int{256 << 10, 1 << 20, 4 << 20} {
		db, err := duck.Open(ctx, duck.Options{})
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		read := fileread.Read{Format: fileread.CSV, Columns: columns, Files: []fileread.DataFile{{Name: "orders.csv", Path: path, Size: info.Size()}}}
		if _, err := fileread.CutAt(read, size).Into(ctx, db, "extract"); err != nil {
			t.Fatal(err)
		}
		t.Logf("ranges of %d KiB: %.2fs", size>>10, time.Since(start).Seconds())
		db.Close()
	}
}
