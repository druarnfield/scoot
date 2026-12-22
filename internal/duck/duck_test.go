package duck_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
)

// extensionDir is a directory the build-time install wrote (`make extensions`).
func extensionDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv(engine.EnvExtensionDir)
	if dir == "" {
		t.Skipf("%s is not set; `make test` sets it", engine.EnvExtensionDir)
	}
	return dir
}

func mssql(t *testing.T) engine.Extension {
	t.Helper()
	ext, ok := engine.LockedExtension("mssql")
	if !ok {
		t.Fatal("mssql is not in the lock")
	}
	return ext
}

func TestOpenLoadsALockedExtensionFromTheExtensionDirectory(t *testing.T) {
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{ExtensionDir: extensionDir(t), Extensions: []engine.Extension{mssql(t)}})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// The DuckDB version of the step 1 spec, section 1.
	if db.Version != "v2.0.1" {
		t.Errorf("Version = %q, want v2.0.1", db.Version)
	}
	// The extension's own function answers, so it is loaded.
	var version string
	if err := db.QueryRowContext(ctx, "SELECT mssql_version()").Scan(&version); err != nil {
		t.Fatalf("mssql is not loaded: %v", err)
	}
	// Nothing may be fetched at run time.
	for _, setting := range []string{"autoinstall_known_extensions", "autoload_known_extensions"} {
		var on bool
		if err := db.QueryRowContext(ctx, "SELECT current_setting('"+setting+"')").Scan(&on); err != nil {
			t.Fatal(err)
		}
		if on {
			t.Errorf("%s is on", setting)
		}
	}
}

func TestOpenLoadsOnlyTheExtensionsAsked(t *testing.T) {
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{ExtensionDir: extensionDir(t), Extensions: []engine.Extension{mssql(t)}})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var loaded bool
	err = db.QueryRowContext(ctx, "SELECT loaded FROM duckdb_extensions() WHERE extension_name = 'oracle_scanner'").Scan(&loaded)
	if err != nil {
		t.Fatal(err)
	}
	if loaded {
		t.Error("oracle_scanner was loaded without being asked for")
	}
}

func unavailable(t *testing.T, err error) *engine.Error {
	t.Helper()
	var e *engine.Error
	if !errors.As(err, &e) {
		t.Fatalf("error is %T (%v), want *engine.Error", err, err)
	}
	if e.Code != engine.CodeExtensionUnavailable {
		t.Fatalf("code = %s, want extension_unavailable", e.Code)
	}
	return e
}

func TestOpenWithAMissingExtensionFile(t *testing.T) {
	extensionDir(t) // the same conditions as the tests that load
	_, err := duck.Open(context.Background(), duck.Options{ExtensionDir: t.TempDir(), Extensions: []engine.Extension{mssql(t)}})
	e := unavailable(t, err)
	for _, want := range []string{"mssql", "expected v0.3.0", "found no file", "mssql.duckdb_extension"} {
		if !strings.Contains(e.Message, want) {
			t.Errorf("message %q does not say %q", e.Message, want)
		}
	}
}

func TestOpenWithAnExtensionAtTheWrongVersion(t *testing.T) {
	ext := mssql(t)
	ext.Version = "v9.9.9"
	_, err := duck.Open(context.Background(), duck.Options{ExtensionDir: extensionDir(t), Extensions: []engine.Extension{ext}})
	e := unavailable(t, err)
	for _, want := range []string{"mssql", "expected v9.9.9", "found v0.3.0"} {
		if !strings.Contains(e.Message, want) {
			t.Errorf("message %q does not say %q", e.Message, want)
		}
	}
}

func TestOpenWithAFileThatIsNotAnExtension(t *testing.T) {
	ctx := context.Background()
	good, err := duck.Open(ctx, duck.Options{ExtensionDir: extensionDir(t)})
	if err != nil {
		t.Fatal(err)
	}
	defer good.Close()

	dir := t.TempDir()
	path := duck.ExtensionFile(dir, good.Version, good.Platform, "mssql")
	if err := os.MkdirAll(path[:strings.LastIndex(path, "/")], 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not an extension"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = duck.Open(ctx, duck.Options{ExtensionDir: dir, Extensions: []engine.Extension{mssql(t)}})
	e := unavailable(t, err)
	for _, want := range []string{"mssql", "expected v0.3.0", "failed to load"} {
		if !strings.Contains(e.Message, want) {
			t.Errorf("message %q does not say %q", e.Message, want)
		}
	}
}

func TestCheckFilesAcceptsTheLockedHashes(t *testing.T) {
	if err := duck.CheckFiles(context.Background(), extensionDir(t), engine.Extensions()); err != nil {
		t.Fatal(err)
	}
}

func TestCheckFilesRefusesAHashMismatch(t *testing.T) {
	exts := engine.Extensions()
	wrong := strings.Repeat("0", 64)
	exts[1].SHA256 = wrong
	err := duck.CheckFiles(context.Background(), extensionDir(t), exts)
	if err == nil {
		t.Fatal("no error for a file whose hash is not the lock's")
	}
	for _, want := range []string{"oracle_scanner", wrong, "4ac112ed09942c48623325042f94abb86079c6bc1f1457ecd305353a009cf704"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not say %q", err, want)
		}
	}
}

func TestCheckFilesRefusesAMissingFile(t *testing.T) {
	extensionDir(t)
	err := duck.CheckFiles(context.Background(), t.TempDir(), engine.Extensions())
	if err == nil || !strings.Contains(err.Error(), "mssql") {
		t.Fatalf("error = %v, want one naming mssql", err)
	}
}

func TestOpenSetsTheTempDirectoryAndTheMemoryLimit(t *testing.T) {
	ctx := context.Background()
	spill := t.TempDir()
	db, err := duck.Open(ctx, duck.Options{ExtensionDir: t.TempDir(), TempDir: spill, MemoryLimit: "3GiB"})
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
	_, err = duck.Open(ctx, duck.Options{ExtensionDir: t.TempDir(), MemoryLimit: "plenty"})
	if err == nil || !strings.Contains(err.Error(), `"plenty"`) {
		t.Errorf("a limit of plenty: %v; want an error quoting it", err)
	}
}
