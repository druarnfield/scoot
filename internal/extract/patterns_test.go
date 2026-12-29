package extract_test

// The file set a file pattern picks and the loop over it (file sources spec
// #394, sections 5 and 16; issue #400), over a local source and DuckDB alone.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
)

// pick opens the files a pattern picks from a root that holds these.
func pick(t *testing.T, db *duck.DB, files map[string]string, q extract.Files, progress extract.Progress) (*extract.SourceQuery, string) {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		at := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := &project.Source{Name: "share", Type: project.SourceLocal, Local: &project.LocalSource{Root: literal(root)}}
	conn, err := extract.Connect(context.Background(), db, src, noVariables, extract.ConnectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	q.Format, q.Columns = "csv", []extract.FileColumn{{Name: "units", Type: "int", Nullable: true}}
	query, err := conn.Open(context.Background(), extract.Query{Files: &q}, extract.Options{Progress: progress})
	if err != nil {
		t.Fatal(err)
	}
	return query, root
}

func tables(t *testing.T, db *duck.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(context.Background(), "SELECT count(*) FROM duckdb_tables()").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// An exception is asked before the pattern's readings are counted, so it is
// also the way out for a name that has two.
func TestAnExceptionLeavesOutANameThatFitsInTwoWays(t *testing.T) {
	files := map[string]string{"a-b.csv": "units\n1\n", "a-b-c.csv": "units\n1\n", ".a-b.csv": "units\n1\n"}
	query, _ := pick(t, duckDB(t), files, extract.Files{Pattern: "{x}-{y}.csv"}, extract.Progress{})
	found := query.Files()
	if found.Matched != 2 || found.Ambiguous != 1 || found.Hidden != 1 || len(found.FileSet) != 1 || found.Unclear == nil || found.Unclear.Name != "a-b-c.csv" {
		t.Errorf("the listing is %+v, want 2 matched, a-b-c.csv of them unclear, and 1 hidden", found)
	}
	query, _ = pick(t, duckDB(t), files, extract.Files{Pattern: "{x}-{y}.csv", Except: []string{"*-c.csv"}}, extract.Progress{})
	if found := query.Files(); found.Matched != 1 || found.Unclear != nil || found.LeftOut != 1 || found.Hidden != 1 {
		t.Errorf("with the exception the listing is %+v, want 1 matched, none unclear, 1 left out and 1 hidden", found)
	}
}

func TestAFileSetIsReadToItsEndBeforeAValueThatDoesNotFitFailsIt(t *testing.T) {
	db, files := duckDB(t), map[string]string{"0.csv": "units\n1\n"}
	for i := 1; i <= 7; i++ {
		files[fmt.Sprintf("%d.csv", i)] = "units\n2\nmany\n"
	}
	var read []string
	query, _ := pick(t, db, files, extract.Files{Pattern: "{n}.csv"}, extract.Progress{FileFinished: func(f extract.FileRead) { read = append(read, f.Name) }})
	_, err := query.Extract(context.Background(), "stage")
	if err == nil {
		t.Fatal("the extract succeeded")
	}
	// The column is reported once for the whole file set: its count, and
	// its first five values in the order of the files.
	for _, want := range []string{
		"7 values of the 8 data files read do not fit the types their columns declare. units: 7 values do not fit int. 1.csv, record 2: \"many\"",
		`5.csv, record 2: "many"`, "And 2 more.",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the failure lacks %s: %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "6.csv") {
		t.Errorf("the failure names more than the first five values: %v", err)
	}
	if got := strings.Join(read, " "); got != "0.csv 1.csv 2.csv 3.csv 4.csv 5.csv 6.csv 7.csv" {
		t.Errorf("the files read are %s, want all eight in name order", got)
	}
	if n := tables(t, db); n != 0 {
		t.Errorf("the failed extract left %d tables", n)
	}
}

func TestAFileSetThatCannotBeReadLeavesNoTable(t *testing.T) {
	db := duckDB(t)
	query, _ := pick(t, db, map[string]string{"1.csv": "units\n1\n", "2.csv": "other\n1\n"}, extract.Files{Pattern: "*.csv"}, extract.Progress{})
	if _, err := query.Extract(context.Background(), "stage"); err == nil || !strings.Contains(err.Error(), "2.csv") {
		t.Errorf("got %v, want an error that names 2.csv", err)
	}
	if n := tables(t, db); n != 0 {
		t.Errorf("the failed extract left %d tables", n)
	}
	// One that is stopped between two files fails with why.
	why := errors.New("the run was cancelled")
	ctx, cancel := context.WithCancelCause(context.Background())
	query, _ = pick(t, db, map[string]string{"1.csv": "units\n1\n", "2.csv": "units\n1\n"}, extract.Files{Pattern: "*.csv"},
		extract.Progress{FileFinished: func(extract.FileRead) { cancel(why) }})
	if _, err := query.Extract(ctx, "stage"); err == nil {
		t.Error("an extract that was cancelled after its first file succeeded")
	}
	if n := tables(t, db); n != 0 {
		t.Errorf("the cancelled extract left %d tables", n)
	}
}
