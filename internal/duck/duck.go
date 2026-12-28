package duck

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"

	duckdb "github.com/duckdb/duckdb-go/v2" // the embedded DuckDB

	"github.com/druarnfield/scoot/internal/sqltext"
)

// Options are what Open needs.
type Options struct {
	// TempDir is where DuckDB spills what does not fit in memory; empty
	// leaves DuckDB's own choice.
	TempDir string
	// NoTempDir has DuckDB write nothing to disk: TempDir is then only where
	// scoot's own working files go (DB.TempDir). A
	// statement that needs more than the memory limit fails (OutOfMemory)
	// where it would have spilled. It is how the rows of an encrypted
	// workbook are kept off the disk (ADR 0027). DuckDB lets its temp
	// directory be set only before it is first used, so this is an option
	// of opening one and of nothing later.
	NoTempDir bool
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

	// workDir is where scoot's own working files go when DuckDB itself has
	// no temp directory; empty when DuckDB has one, which is then it.
	workDir string

	mu sync.Mutex
	// held counts the holds on the DuckDB (Hold), and closing says Close
	// was asked for while there were some.
	held    int
	closing bool

	// done names what Once has run.
	onceMu sync.Mutex
	done   map[string]bool
}

// Open opens an in-memory DuckDB with auto-install and auto-load off, and
// sets its temp directory and memory limit. It loads no extension.
func Open(ctx context.Context, opts Options) (*DB, error) {
	db, err := open(ctx)
	if err != nil {
		return nil, err
	}
	if err := db.configure(ctx, opts); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func (db *DB) configure(ctx context.Context, opts Options) error {
	if opts.NoTempDir {
		// Empty is none at all: left unset, DuckDB would take .tmp in the
		// working folder.
		// What DuckDB would have used is kept for scoot's own files.
		if db.workDir = opts.TempDir; db.workDir == "" {
			if err := db.QueryRowContext(ctx, "SELECT current_setting('temp_directory')").Scan(&db.workDir); err != nil {
				return fmt.Errorf("read DuckDB's temp directory: %w", err)
			}
		}
		if _, err := db.ExecContext(ctx, "SET temp_directory = ''"); err != nil {
			return fmt.Errorf("tell DuckDB to write nothing to disk: %w", err)
		}
	} else if opts.TempDir != "" {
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

// OutOfMemory says an error is DuckDB's of a statement that needed more
// memory than its limit and had nowhere to spill, or no room there.
// It is told by the type the driver gives the error, and by no text of it.
func OutOfMemory(err error) bool {
	var failed *duckdb.Error
	return errors.As(err, &failed) && failed.Type == duckdb.ErrorTypeOutOfMemory
}

// MemoryLimit is the memory limit in effect, as DuckDB writes it.
func (db *DB) MemoryLimit(ctx context.Context) (string, error) {
	var limit string
	err := db.QueryRowContext(ctx, "SELECT current_setting('memory_limit')").Scan(&limit)
	return limit, err
}

// TempDir is the directory for working files, which need not be there yet:
// the one DuckDB spills to, and where scoot keeps the fetched copies of data
// files. A DuckDB opened with NoTempDir spills nowhere, and the directory is
// then scoot's alone.
func (db *DB) TempDir(ctx context.Context) (string, error) {
	if db.workDir != "" {
		return db.workDir, nil
	}
	var dir string
	err := db.QueryRowContext(ctx, "SELECT current_setting('temp_directory')").Scan(&dir)
	return dir, err
}

// Threads is how many threads DuckDB runs a statement on: its own setting,
// which is the machine's cores unless something lowered it.
func (db *DB) Threads(ctx context.Context) (int, error) {
	var threads int
	err := db.QueryRowContext(ctx, "SELECT current_setting('threads')").Scan(&threads)
	return threads, err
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
	// Never fetch or load an extension, whatever a statement names.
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
