package fileread_test

// ADR 0024: a CSV record's number rests on the order DuckDB reads records
// in, which held in every check and is not a documented promise. This file
// holds DuckDB to it, and nothing else: a reader of scoot's own that counts
// the records itself (#432) has no need of it.

import (
	"compress/gzip"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
)

func TestDuckDBReadsRecordsInTheOrderOfTheFile(t *testing.T) {
	// Many of DuckDB's buffers, with a line break inside the quotes of two
	// records in three.
	const records = 400_000
	var b strings.Builder
	b.WriteString("n,pad\n")
	for i := 1; i <= records; i++ {
		fmt.Fprintf(&b, "%d,\"%s%s\"\n", i, strings.Repeat("x", i%90), strings.Repeat("\n\"\"y", i%3))
	}
	var packed strings.Builder
	zip := gzip.NewWriter(&packed)
	if _, err := zip.Write([]byte(b.String())); err != nil {
		t.Fatal(err)
	}
	if err := zip.Close(); err != nil {
		t.Fatal(err)
	}
	for _, file := range []fileread.DataFile{dataFile(t, "long.csv", b.String()), dataFile(t, "long.csv.gz", packed.String())} {
		for _, threads := range []int{1, 4, 16} {
			t.Run(fmt.Sprintf("%s on %d threads", file.Name, threads), func(t *testing.T) {
				db := duckDB(t)
				if _, err := db.ExecContext(context.Background(), fmt.Sprintf("SET threads = %d", threads)); err != nil {
					t.Fatal(err)
				}
				read := fileread.Read{Format: "csv", Files: []fileread.DataFile{file}, Columns: columns("n int", "pad varchar(200)"),
					RowColumns: []fileread.RowColumn{{Name: "record", From: fileread.RowNumber}}}
				rows, err := read.Into(context.Background(), db, "long")
				if err != nil || rows != records {
					t.Fatalf("read %d rows, %v; want %d", rows, err, records)
				}
				var outOfPlace int
				if err := db.QueryRowContext(context.Background(), "SELECT count(*) FROM long WHERE n <> rowid + 1 OR n <> record").Scan(&outOfPlace); err != nil {
					t.Fatal(err)
				}
				if outOfPlace != 0 {
					t.Errorf("%d records were read out of the file's order", outOfPlace)
				}
			})
		}
	}
}
