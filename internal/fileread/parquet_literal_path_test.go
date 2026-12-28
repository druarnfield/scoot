package fileread_test

// A Parquet file is read by its own name, whatever characters the name holds
// (the fix pass of file sources spec #394): DuckDB takes `*`, `?` and `[` in
// a path as a pattern, and scoot hands it one file. The files are written
// here.

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
	p "github.com/druarnfield/scoot/internal/fileread/parquettest"
)

func TestAParquetFileIsReadByItsOwnNameWhateverCharactersItHolds(t *testing.T) {
	t.Parallel()
	// Each name beside one that it would match as a pattern, and in a folder
	// that is a pattern too.
	pairs := [][2]string{{"x[1].parquet", "x1.parquet"}, {"in[a]/x.parquet", "ina/x.parquet"}}
	if runtime.GOOS != "windows" {
		pairs = append(pairs, [2]string{"a*.parquet", "ab.parquet"}, [2]string{"q?.parquet", "qz.parquet"}, [2]string{"**/deep.parquet", "sub/deep.parquet"})
	}
	// A root that is a pattern of no other folder hid the fault: DuckDB then
	// found nothing and took the path as it was written.
	for _, root := range []string{"root", "root[0]"} {
		folder := filepath.Join(t.TempDir(), root)
		write := func(name, mark string) fileread.DataFile {
			path := filepath.Join(folder, filepath.FromSlash(name))
			return fileread.DataFile{Name: name, Path: path, Size: p.Write(t, path, "SELECT '"+mark+"' AS mark")}
		}
		ownName(t, pairs, write)
	}
}

func ownName(t *testing.T, pairs [][2]string, write func(name, mark string) fileread.DataFile) {
	for _, pair := range pairs {
		named, other := write(pair[0], "mine"), write(pair[1], "the other one")
		for _, file := range []fileread.DataFile{named, other} {
			want := "\"mine\""
			if file.Name == other.Name {
				want = "\"the other one\""
			}
			got, err := readParquet(t, untyped("mark"), file)
			if err != nil {
				t.Errorf("%s: %v", file.Name, err)
				continue
			}
			sameList(t, "the rows read from "+file.Name, got, []string{"mark VARCHAR", want})

			footer, err := fileread.ReadFooter(context.Background(), duckDB(t), file)
			if err != nil || len(footer.Columns) != 1 {
				t.Errorf("the footer of %s: %v, %v", file.Name, footer, err)
			}
			holds, err := fileread.Read{Format: fileread.Parquet, Columns: untyped("mark"), Files: []fileread.DataFile{file}}.HoldsRow(context.Background(), duckDB(t))
			if err != nil || !holds {
				t.Errorf("whether %s holds a row: %v, %v", file.Name, holds, err)
			}
		}
	}
}

// A pattern has no spelling for a backslash, so where one is a character of a
// name, a path with one beside a character of a pattern is refused by name.
func TestAParquetFileNoStatementCanNameIsRefusedByName(t *testing.T) {
	t.Parallel()
	if filepath.Separator == '\\' {
		t.Skip("a backslash parts folders here, and is in no file's name")
	}
	folder := t.TempDir()
	// DuckDB's own writer cannot name it either: the file is made under
	// another name and given its own.
	made := filepath.Join(folder, "made.parquet")
	file := fileread.DataFile{Name: `back\[1].parquet`, Path: filepath.Join(folder, `back\[1].parquet`), Size: p.Write(t, made, "SELECT 'mine' AS mark")}
	if err := os.Rename(made, file.Path); err != nil {
		t.Fatal(err)
	}
	p.Write(t, filepath.Join(folder, "back1.parquet"), "SELECT 'the other one' AS mark")

	// With no character of a pattern the path is opened as it is written.
	plain := fileread.DataFile{Name: `plain\x.parquet`, Path: filepath.Join(folder, `plain\x.parquet`), Size: p.Write(t, made, "SELECT 'mine' AS mark")}
	if err := os.Rename(made, plain.Path); err != nil {
		t.Fatal(err)
	}
	p.Write(t, filepath.Join(folder, "plain", "x.parquet"), "SELECT 'the other one' AS mark")
	if got, err := readParquet(t, untyped("mark"), plain); err != nil {
		t.Errorf("%s: %v", plain.Name, err)
	} else {
		sameList(t, "the rows read from "+plain.Name, got, []string{"mark VARCHAR", `"mine"`})
	}

	const want = `the data file back\[1].parquet cannot be read: its path has a backslash and one of * ? [ in it, and scoot's DuckDB cannot name such a Parquet file: give the file, or the folder it is in, a name without the backslash`
	if got, err := readParquet(t, untyped("mark"), file); err == nil || err.Error() != want {
		t.Errorf("the read gave %v: %v\nwant %s", got, err, want)
	}
	if _, err := fileread.ReadFooter(context.Background(), duckDB(t), file); err == nil || err.Error() != want {
		t.Errorf("the footer: %v\nwant %s", err, want)
	}
	read := fileread.Read{Format: fileread.Parquet, Columns: untyped("mark"), Files: []fileread.DataFile{file}}
	if _, err := read.HoldsRow(context.Background(), duckDB(t)); err == nil || err.Error() != want {
		t.Errorf("whether it holds a row: %v\nwant %s", err, want)
	}
}
