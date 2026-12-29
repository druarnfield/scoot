package fileread_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

// recordedRead reads one data file that cannot be read, checks that the
// failure shows a value of it and that the text for scoot's records does not,
// and returns that text.
func recordedRead(t *testing.T, read fileread.Read, value string) string {
	t.Helper()
	_, err := read.Into(context.Background(), duckDB(t), "refused")
	if err == nil || !strings.Contains(err.Error(), value) {
		t.Fatalf("the failure is %v, want it to show %s", err, value)
	}
	var kept interface{ Recorded() string }
	if !errors.As(err, &kept) {
		t.Fatalf("the failure has no text for scoot's records: %v", err)
	}
	if strings.Contains(kept.Recorded(), value) {
		t.Errorf("the text for scoot's records shows %s:\n  %s", value, kept.Recorded())
	}
	return kept.Recorded()
}

// Every failure over a header that is there but not as declared shows the
// header, which is a value of a row where the file came without its own. The
// text for scoot's records keeps the places.
func TestAHeaderThatIsNotAsDeclaredIsNotInTheTextForScootsRecords(t *testing.T) {
	csv := func(content string) fileread.Read {
		return fileread.Read{Format: "csv", Files: []fileread.DataFile{dataFile(t, "orders.csv", content)}}
	}
	book := func(cells ...any) fileread.Read {
		b := workbooktest.New()
		b.Sheet("Orders").Row(1, cells...).Row(2, "A-1", 5, 6)
		return fileread.Read{Format: "excel", Files: []fileread.DataFile{bookFile(t, "orders.xlsx", b)}}
	}
	const kept = "; the names are in the run's log, and are not kept in scoot's records"
	two := []fileread.Column{headed("code nvarchar(20)", "KX-*")}
	elsewhere := []fileread.Column{placed(two[0], 1)}
	for name, c := range map[string]struct {
		read    fileread.Read
		listed  []fileread.Column
		of      []string
		records string
	}{
		"a CSV file, two columns that fit": {csv("A-1,KX-7001,KX-7002\n"), two, nil,
			`has two columns for code (header: "KX-*"), the 2nd and the 3rd; `},
		"a CSV file, a column at another place": {csv("A-1,KX-7001,5\n"), elsewhere, nil,
			`has code (header: "KX-*") as its 2nd column, and the entry says column: 1: both must hold`},
		"a CSV file, the name of a file column": {csv("A-1,KX-7001,5\n"), two, []string{"kx_7001"},
			"has a column, the 2nd, with the name of kx_7001, a file column of the pipeline: give the file column another name"},
		"a workbook, two columns that fit": {book("A-1", "KX-7001", "KX-7002"), two, nil,
			`has two columns for code (header: "KX-*") in its header, row 1: B and C; `},
		"a workbook, a column at another place": {book("A-1", "KX-7001", 5), elsewhere, nil,
			`has code (header: "KX-*") in column B of its header, row 1, and the entry says column: A: both must hold`},
		"a workbook, the name of a file column": {book("A-1", "KX-7001", 5), two, []string{"kx_7001"},
			"has a column in its header, at B1, with the name of kx_7001, a file column of the pipeline: give the file column another name"},
	} {
		t.Run(name, func(t *testing.T) {
			c.read.Columns, c.read.FileColumns = c.listed, c.of
			got := recordedRead(t, c.read, "KX-7001")
			if !strings.Contains(got, c.records) || !strings.HasSuffix(got, kept) {
				t.Errorf("the text for scoot's records is\n  %s\nwant it to say\n  %s\nand to end\n  %s", got, c.records, kept)
			}
		})
	}
}

// DuckDB quotes a text of a Parquet file that is not UTF-8.
func TestDuckDBsWordsOfAParquetFilesRowsAreNotInTheTextForScootsRecords(t *testing.T) {
	file := parquetFile(t, "orders.parquet", "SELECT 'KX-7001-Q' || i AS code FROM range(3) r(i)")
	content, err := os.ReadFile(file.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file.Path, bytes.ReplaceAll(content, []byte("7001-Q"), []byte("7001-\xff")), 0o644); err != nil {
		t.Fatal(err)
	}
	const words = "; DuckDB's words are in the run's log, and are not kept in scoot's records"
	for name, c := range map[string]struct {
		listed []fileread.Column
		want   string
	}{
		"as the file has it": {untyped("code"), "the data file orders.parquet is not a Parquet file scoot's DuckDB can read" + words},
		"as a declared type": {columns("code int"), "the data file orders.parquet has a column whose type does not convert to the type declared for it (code, STRING in the file, to int)" + words},
	} {
		t.Run(name, func(t *testing.T) {
			read := fileread.Read{Format: "parquet", Files: []fileread.DataFile{file}, Columns: c.listed}
			if got := recordedRead(t, read, "KX-7001"); got != c.want {
				t.Errorf("the text for scoot's records is\n  %s\nwant\n  %s", got, c.want)
			}
		})
	}
}
