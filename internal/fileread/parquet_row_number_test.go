package fileread_test

// A Parquet file that itself holds a column named file_row_number, the name
// DuckDB gives the row number scoot asks it for (#403).

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
	p "github.com/druarnfield/scoot/internal/fileread/parquettest"
)

func TestAParquetFileMayHoldAColumnNamedFileRowNumber(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, name := range []string{"file_row_number", "File_Row_Number"} {
		path := filepath.Join(t.TempDir(), "orders.parquet")
		// Several row groups, so that DuckDB reads them on several threads.
		size := p.Write(t, path, fmt.Sprintf("SELECT i AS id, 7000000 + i AS %s, CASE WHEN i = 299999 THEN 'many' ELSE '1' END AS units FROM range(300000) t(i)", name))
		file := fileread.DataFile{Name: "orders.parquet", Path: path, Size: size}
		db := duckDB(t)

		// Not loaded, it is in nobody's way.
		read := fileread.Read{Format: fileread.Parquet, Columns: columns("id bigint"), Files: []fileread.DataFile{file}}
		if rows, err := read.Into(ctx, db, "alone"); err != nil || rows != 300000 {
			t.Fatalf("%s: %d rows, %v", name, rows, err)
		}

		// Loaded, it is the file's column, and a row's number is its own.
		read.Columns = columns("id bigint", "file_row_number bigint")
		read.RowColumns = []fileread.RowColumn{{Name: "source_row", From: fileread.RowNumber}}
		if _, err := read.Into(ctx, db, "numbered"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var rows, wrong int64
		if err := db.QueryRowContext(ctx, "SELECT count(*), count(*) FILTER (WHERE source_row <> id + 1 OR file_row_number <> 7000000 + id) FROM numbered").Scan(&rows, &wrong); err != nil {
			t.Fatal(err)
		}
		if rows != 300000 || wrong != 0 {
			t.Errorf("%s: %d of %d rows have another number than their place in the file, or lost the file's own", name, wrong, rows)
		}

		// A value that does not convert is named by the same number.
		read.Columns, read.RowColumns = columns("units int"), nil
		_, err := read.Into(ctx, db, "unfit")
		var misfit *fileread.MisfitError
		if !errors.As(err, &misfit) || !strings.Contains(err.Error(), `orders.parquet, record 300000: "many"`) {
			t.Errorf("%s: the read ended with %v, want record 300000 named", name, err)
		}
	}
}
