package duck_test

import (
	"context"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
)

// The embedded DuckDB loads no extension, and cannot fetch or load one by
// itself whatever a statement names.
func TestOpenLoadsNoExtensionAndCanFetchNone(t *testing.T) {
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// The DuckDB version of the step 1 spec, section 1.
	if db.Version != "v2.0.1" {
		t.Errorf("Version = %q, want v2.0.1", db.Version)
	}
	for _, setting := range []string{"autoinstall_known_extensions", "autoload_known_extensions"} {
		var on bool
		if err := db.QueryRowContext(ctx, "SELECT current_setting('"+setting+"')").Scan(&on); err != nil {
			t.Fatal(err)
		}
		if on {
			t.Errorf("%s is on", setting)
		}
	}
	// Only what is compiled into DuckDB is loaded.
	rows, err := db.QueryContext(ctx, "SELECT extension_name FROM duckdb_extensions() WHERE loaded AND install_mode IS DISTINCT FROM 'STATICALLY_LINKED'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		t.Errorf("the extension %s is loaded", name)
	}
	// A statement that needs a known extension is refused: nothing is
	// fetched for it.
	_, err = db.ExecContext(ctx, "SELECT * FROM 'https://scoot.invalid/rows.csv'")
	if err == nil || !strings.Contains(err.Error(), "httpfs") {
		t.Errorf("a statement that needs httpfs: %v; want it refused for want of the extension", err)
	}
}

func TestOpenSetsTheTempDirectoryAndTheMemoryLimit(t *testing.T) {
	ctx := context.Background()
	spill := t.TempDir()
	db, err := duck.Open(ctx, duck.Options{TempDir: spill, MemoryLimit: "3GiB"})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var dir string
	if err := db.QueryRowContext(ctx, "SELECT current_setting('temp_directory')").Scan(&dir); err != nil {
		t.Fatal(err)
	}
	if dir != spill {
		t.Errorf("temp_directory = %q, want %q", dir, spill)
	}
	if limit, err := db.MemoryLimit(ctx); err != nil || limit != "3.0 GiB" {
		t.Errorf("memory limit = %q, %v; want 3.0 GiB", limit, err)
	}

	// A limit DuckDB cannot read is refused when the DuckDB is opened.
	_, err = duck.Open(ctx, duck.Options{MemoryLimit: "plenty"})
	if err == nil || !strings.Contains(err.Error(), `"plenty"`) {
		t.Errorf("a limit of plenty: %v; want an error quoting it", err)
	}
}
