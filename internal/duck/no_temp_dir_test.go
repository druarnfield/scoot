package duck_test

// A DuckDB that is told to write nothing to disk (the fix pass of file
// sources spec #394): the pipeline run of an encrypted workbook uses one, so
// that its rows are never written unencrypted.
//
// That an empty temp_directory means "never spill" is in no sentence of
// DuckDB's documentation. It rests on DuckDB's source at v2.0.1
// (StandardBufferManager: with no temporary directory a block that must be
// offloaded fails the statement) and on these tests, which are what would
// notice a DuckDB upgrade that began to spill anyway.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
)

// tooLarge makes a table that does not fit in the memory limit the tests
// give: 3,000,000 rows of text no two of which are alike.
const tooLarge = "CREATE TABLE large AS SELECT range AS n, md5(CAST(range AS VARCHAR)) || 'IN-CONFIDENCE' AS held FROM range(3000000)"

// filesUnder are the files under a folder, each with its size.
func filesUnder(t *testing.T, folder string) (names []string, bytes int64) {
	t.Helper()
	_ = filepath.WalkDir(folder, func(at string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			names, bytes = append(names, at), bytes+info.Size()
		}
		return nil
	})
	return names, bytes
}

func TestADuckDBWithNoTempDirectoryFailsWhatDoesNotFitInMemoryAndWritesNothing(t *testing.T) {
	ctx := context.Background()
	// DuckDB's own choice of a temp directory is .tmp in the working
	// folder: were it used, the file would be here.
	work := t.TempDir()
	t.Chdir(work)

	// The table does spill where it may: otherwise this test shows nothing.
	spill := filepath.Join(t.TempDir(), "spill")
	spilling, err := duck.Open(ctx, duck.Options{TempDir: spill, MemoryLimit: "32MiB"})
	if err != nil {
		t.Fatal(err)
	}
	defer spilling.Close()
	if _, err := spilling.ExecContext(ctx, tooLarge); err != nil {
		t.Fatalf("with a temp directory the table is made: %v", err)
	}
	if _, bytes := filesUnder(t, spill); bytes == 0 {
		t.Fatal("the table fitted in 32MiB with nothing spilled, so it shows nothing of a DuckDB that may not spill: make it larger")
	}

	db, err := duck.Open(ctx, duck.Options{NoTempDir: true, TempDir: filepath.Join(work, "never"), MemoryLimit: "32MiB"})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var dir string
	if err := db.QueryRowContext(ctx, "SELECT current_setting('temp_directory')").Scan(&dir); err != nil || dir != "" {
		t.Errorf("the temp directory is %q (%v), want none", dir, err)
	}
	// Scoot's own working files, the fetched copies of data files, still
	// have their directory.
	if dir, err := db.TempDir(ctx); err != nil || dir != filepath.Join(work, "never") {
		t.Errorf("the directory for scoot's working files is %q (%v), want the one given", dir, err)
	}
	_, err = db.ExecContext(ctx, tooLarge)
	if err == nil {
		t.Fatal("the table was made in 32MiB with nowhere to spill: DuckDB wrote it somewhere, or holds more than its limit")
	}
	if !duck.OutOfMemory(err) || !strings.Contains(err.Error(), "no temporary directory is specified") {
		t.Errorf("the statement failed with %v, want DuckDB's out-of-memory error that says no temporary directory is specified", err)
	}
	if names, _ := filesUnder(t, work); len(names) > 0 {
		t.Errorf("a DuckDB with no temp directory wrote %v", names)
	}
	// It is still usable for what fits.
	var n int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM range(10)").Scan(&n); err != nil || n != 10 {
		t.Errorf("after the failure a small statement gave %d, %v", n, err)
	}
}

// DuckDB refuses to move its temp directory once it has used one, so a
// DuckDB that has spilled cannot be made safe afterwards: scoot opens one
// with no temp directory from the start, and this is why.
func TestTheTempDirectoryCannotBeTakenAwayOnceItIsUsed(t *testing.T) {
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{TempDir: filepath.Join(t.TempDir(), "spill"), MemoryLimit: "32MiB"})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, tooLarge); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "SET temp_directory = ''"); err == nil {
		t.Error("DuckDB let its temp directory be changed after it was used: a DuckDB could then be told not to spill part way, which scoot does not rely on")
	}
}
