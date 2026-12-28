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
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
)

// tooLarge makes a table that does not fit in the memory limit the tests
// give: 3,000,000 rows of text no two of which are alike.
const tooLarge = "CREATE TABLE large AS SELECT range AS n, md5(CAST(range AS VARCHAR)) || 'IN-CONFIDENCE' AS held FROM range(3000000)"

// found is what a test saw of a DuckDB after a statement: the files under a
// folder, and what DuckDB says of itself. It is said whole when a test
// fails, and logged when it passes, so that a run on a machine nobody can
// reach still says what happened there.
type found struct {
	// files are the files under the folder, each with the size its folder's
	// listing gives, the size the file itself gives, and the bytes read
	// from it. On Windows a listing gives 0 for a file that is still open.
	files []string
	// read is the bytes read from those files together.
	read int64
	// said is DuckDB's own account: its limit, its temp directory, the temp
	// files it names, what it holds in memory and in temporary storage, and
	// the rows of the table.
	said string
}

func (f found) String() string {
	return fmt.Sprintf("%d files under the folder, %d bytes read from them: %v; DuckDB: %s", len(f.files), f.read, f.files, f.said)
}

// look is what there is under a folder and what the DuckDB says.
func look(t *testing.T, db *duck.DB, folder string) found {
	t.Helper()
	var out found
	_ = filepath.WalkDir(folder, func(at string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		listed, stat, read := int64(-1), int64(-1), int64(-1)
		if info, err := d.Info(); err == nil {
			listed = info.Size()
		}
		if info, err := os.Stat(at); err == nil {
			stat = info.Size()
		}
		refused := ""
		if file, err := os.Open(at); err == nil {
			read, _ = io.Copy(io.Discard, file)
			_ = file.Close()
			out.read += read
		} else {
			refused = ", not opened: " + err.Error()
		}
		out.files = append(out.files, fmt.Sprintf("%s (listed %d, stat %d, read %d%s)", filepath.Base(at), listed, stat, read, refused))
		return nil
	})
	ctx := context.Background()
	one := func(what, query string) {
		var value sql.NullString
		if err := db.QueryRowContext(ctx, query).Scan(&value); err != nil {
			out.said += fmt.Sprintf("%s: %v; ", what, err)
			return
		}
		out.said += fmt.Sprintf("%s %q; ", what, value.String)
	}
	one("memory_limit", "SELECT current_setting('memory_limit')")
	one("temp_directory", "SELECT current_setting('temp_directory')")
	one("temp files it names", "SELECT count(*) || ' of ' || coalesce(sum(size), 0) || ' bytes' FROM duckdb_temporary_files()")
	one("in memory, bytes", "SELECT CAST(sum(memory_usage_bytes) AS VARCHAR) FROM duckdb_memory()")
	one("in temporary storage, bytes", "SELECT CAST(sum(temporary_storage_bytes) AS VARCHAR) FROM duckdb_memory()")
	one("rows of the table, where it was made", "SELECT CAST(max(estimated_size) AS VARCHAR) FROM duckdb_tables() WHERE table_name = 'large'")
	return out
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
	// Spilled is bytes that can be read back from files under the temp
	// directory. The size a folder's listing gives is not asked: on Windows
	// it is the size the file had when it was last closed, which is 0 for a
	// file DuckDB still holds open, and that is what failed this test there
	// while the workbook's test beside it, which reads the files, saw the
	// spill (run 52303080904 of GitHub Actions).
	spilled := look(t, spilling, spill)
	t.Logf("with a temp directory: %s", spilled)
	if spilled.read == 0 {
		t.Fatalf("the table was made in 32MiB and no byte of it can be read from the temp directory, so this shows nothing of a DuckDB that may not spill: %s", spilled)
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
		t.Errorf("the statement failed with %v, want DuckDB's out-of-memory error that says no temporary directory is specified: %s", err, look(t, db, work))
	}
	// Not one file, of any size, under the working folder, and none that
	// DuckDB names.
	after := look(t, db, work)
	t.Logf("with no temp directory: %s", after)
	if len(after.files) > 0 || !strings.Contains(after.said, `temp files it names "0 of 0 bytes"`) {
		t.Errorf("a DuckDB with no temp directory wrote something: %s", after)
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
