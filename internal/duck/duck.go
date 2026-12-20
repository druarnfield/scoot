package duck

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "github.com/duckdb/duckdb-go/v2" // the embedded DuckDB

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// Options are what Open needs.
type Options struct {
	// ExtensionDir is a directory DuckDB's INSTALL wrote. Extensions are
	// loaded from it by name and from nowhere else.
	ExtensionDir string
	// Extensions are loaded, in order, and each one's version is compared
	// with the one given here.
	Extensions []engine.Extension
	// TempDir is where DuckDB spills what does not fit in memory; empty
	// leaves DuckDB's own choice.
	TempDir string
	// MemoryLimit is DuckDB's memory limit, as DuckDB reads one ("4GB");
	// empty leaves DuckDB's default.
	MemoryLimit string
}

// DB is one in-memory DuckDB.
type DB struct {
	*sql.DB
	// Version is the DuckDB version, as DuckDB reports it, with its "v".
	Version string
	// Platform is DuckDB's name for the platform ("linux_amd64").
	Platform string

	extensionDir string

	mu sync.Mutex
	// held counts the statements in flight under Await, and closing says
	// Close was asked for while there were some.
	held    int
	closing bool

	// done names what Once has run.
	onceMu sync.Mutex
	done   map[string]bool
}

// Open opens an in-memory DuckDB with auto-install and auto-load off, sets
// its temp directory and memory limit, loads the given extensions from the
// extension directory and compares the version DuckDB reports for each with
// the expected one. A missing file, a failed load or a version mismatch is an
// *engine.Error with code extension_unavailable.
func Open(ctx context.Context, opts Options) (*DB, error) {
	db, err := open(ctx)
	if err != nil {
		return nil, err
	}
	db.extensionDir = opts.ExtensionDir
	if err := db.configure(ctx, opts); err != nil {
		db.Close()
		return nil, err
	}
	for _, ext := range opts.Extensions {
		if err := db.Load(ctx, ext); err != nil {
			db.Close()
			return nil, err
		}
	}
	return db, nil
}

func (db *DB) configure(ctx context.Context, opts Options) error {
	if _, err := db.ExecContext(ctx, "SET extension_directory = "+sqltext.String(opts.ExtensionDir)); err != nil {
		return fmt.Errorf("set the extension directory: %w", err)
	}
	if opts.TempDir != "" {
		if _, err := db.ExecContext(ctx, "SET temp_directory = "+sqltext.String(opts.TempDir)); err != nil {
			return fmt.Errorf("set the temp directory to %s: %w", opts.TempDir, err)
		}
	}
	if opts.MemoryLimit != "" {
		return db.SetMemoryLimit(ctx, opts.MemoryLimit)
	}
	return nil
}

// SetMemoryLimit sets DuckDB's memory limit, written as DuckDB reads one
// ("4GB", "512MiB").
func (db *DB) SetMemoryLimit(ctx context.Context, limit string) error {
	if _, err := db.ExecContext(ctx, "SET memory_limit = "+sqltext.String(limit)); err != nil {
		return fmt.Errorf("%q is not a memory limit DuckDB accepts: %s", limit, firstLine(err))
	}
	return nil
}

// MemoryLimit is the memory limit in effect, as DuckDB writes it.
func (db *DB) MemoryLimit(ctx context.Context) (string, error) {
	var limit string
	err := db.QueryRowContext(ctx, "SELECT current_setting('memory_limit')").Scan(&limit)
	return limit, err
}

func firstLine(err error) string {
	line, _, _ := strings.Cut(err.Error(), "\n")
	return line
}

func open(ctx context.Context) (*DB, error) {
	sqlDB, err := sql.Open("duckdb", "")
	if err != nil {
		return nil, fmt.Errorf("open DuckDB: %w", err)
	}
	db := &DB{DB: sqlDB}
	// Never fetch an extension, whatever a statement names.
	for _, q := range []string{
		"SET autoinstall_known_extensions = false",
		"SET autoload_known_extensions = false",
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			db.Close()
			return nil, fmt.Errorf("%s: %w", q, err)
		}
	}
	err = errors.Join(
		registerRowCounter(ctx, sqlDB),
		db.QueryRowContext(ctx, "SELECT library_version FROM pragma_version()").Scan(&db.Version),
		db.QueryRowContext(ctx, "PRAGMA platform").Scan(&db.Platform),
	)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("read the DuckDB version: %w", err)
	}
	return db, nil
}

// Load loads one extension from the extension directory and compares the
// version DuckDB reports for it with the expected one. A missing file, a
// failed load or a version mismatch is an *engine.Error with code
// extension_unavailable; the DuckDB stays usable.
func (db *DB) Load(ctx context.Context, ext engine.Extension) error {
	if !sqltext.PlainName(ext.Name) {
		return fmt.Errorf("%q is not an extension name", ext.Name)
	}
	path := ExtensionFile(db.extensionDir, db.Version, db.Platform, ext.Name)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return unavailable(ext, "found no file at "+path)
	}
	// By name, never by path: DuckDB accepts a community-signed
	// extension only from a directory INSTALL wrote (ADR 0007).
	if _, err := db.ExecContext(ctx, "LOAD "+ext.Name); err != nil {
		return unavailable(ext, fmt.Sprintf("found %s, which failed to load: %v", path, err))
	}
	var found string
	err := db.QueryRowContext(ctx,
		"SELECT extension_version FROM duckdb_extensions() WHERE loaded AND extension_name = ?", ext.Name).Scan(&found)
	if err != nil {
		return unavailable(ext, fmt.Sprintf("found %s, but DuckDB reports no version for it: %v", path, err))
	}
	if found != ext.Version {
		return unavailable(ext, "found "+found)
	}
	return nil
}

func unavailable(ext engine.Extension, found string) error {
	return engine.Errorf(engine.CodeExtensionUnavailable, "extension %s: expected %s, %s", ext.Name, ext.Version, found)
}

// ExtensionFile is where INSTALL puts an extension's file under an extension
// directory.
func ExtensionFile(dir, duckDBVersion, platform, name string) string {
	return filepath.Join(dir, duckDBVersion, platform, name+".duckdb_extension")
}

// Install installs the given extensions from the community repository into
// dir with the embedded DuckDB, then checks every installed file against its
// SHA-256. It runs when the image is built and never at run time.
func Install(ctx context.Context, dir string, exts []engine.Extension) error {
	db, err := open(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "SET extension_directory = "+sqltext.String(dir)); err != nil {
		return fmt.Errorf("set the extension directory: %w", err)
	}
	for _, ext := range exts {
		if !sqltext.PlainName(ext.Name) {
			return fmt.Errorf("%q is not an extension name", ext.Name)
		}
		if _, err := db.ExecContext(ctx, "INSTALL "+ext.Name+" FROM community"); err != nil {
			return fmt.Errorf("install %s: %w", ext.Name, err)
		}
	}
	return checkFiles(dir, db.Version, db.Platform, exts)
}

// CheckFiles compares the SHA-256 of each extension's installed file under
// dir with the expected one. Every mismatch and missing file is reported.
func CheckFiles(ctx context.Context, dir string, exts []engine.Extension) error {
	db, err := open(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	return checkFiles(dir, db.Version, db.Platform, exts)
}

func checkFiles(dir, version, platform string, exts []engine.Extension) error {
	var errs []error
	for _, ext := range exts {
		path := ExtensionFile(dir, version, platform, ext.Name)
		found, err := fileSHA256(path)
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("extension %s: %w", ext.Name, err))
		case found != ext.SHA256:
			errs = append(errs, fmt.Errorf("extension %s: %s has SHA-256 %s, the lock expects %s", ext.Name, path, found, ext.SHA256))
		}
	}
	return errors.Join(errs...)
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Once runs f the first time it is called with a name on this DuckDB, and
// never again once f has returned nil: for what is registered with the
// database once, by whichever package owns it.
func (db *DB) Once(name string, f func() error) error {
	db.onceMu.Lock()
	defer db.onceMu.Unlock()
	if db.done[name] {
		return nil
	}
	if err := f(); err != nil {
		return err
	}
	if db.done == nil {
		db.done = map[string]bool{}
	}
	db.done[name] = true
	return nil
}
