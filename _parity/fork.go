package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	_ "github.com/duckdb/duckdb-go/v2"
)

// extensionFile is the fork's extension in the directory fetch-fork.sh fills.
const extensionFile = "xmla.duckdb_extension"

func defaultForkDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".cache", "scoot-parity", "fork")
}

// useForkLibraries makes the fork's NTLM plugin, and the libraries that came
// with it, known to the process. The loader reads where its libraries are
// only as a process starts, so the process starts again in place to have it.
func useForkLibraries(dir string) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, extensionFile)); err != nil {
		return fmt.Errorf("the fork's extension is not there, run fetch-fork.sh: %w", err)
	}
	const name = "LD_LIBRARY_PATH"
	lib := filepath.Join(dir, "lib")
	paths := filepath.SplitList(os.Getenv(name))
	if slices.Contains(paths, lib) {
		return nil
	}
	if err := os.Setenv(name, strings.Join(append([]string{lib}, paths...), string(os.PathListSeparator))); err != nil {
		return err
	}
	if err := os.Setenv("GSS_MECH_CONFIG", filepath.Join(dir, "mech.conf")); err != nil {
		return err
	}
	return syscall.Exec("/proc/self/exe", os.Args, os.Environ())
}

// forkRead is what the fork read of one query: the table "rows" of a DuckDB
// of its own.
type forkRead struct {
	*sql.DB
	took time.Duration
}

// readFork reads the query through the fork into a table. The time is that of
// the one statement: the fork opens its connection inside it.
func readFork(ctx context.Context, extension, dir string, q query) (_ *forkRead, err error) {
	// The driver's error for a statement can quote it.
	defer func() {
		if err != nil {
			err = errors.New(strings.ReplaceAll(err.Error(), q.server.password, "***"))
		}
	}()
	db, err := sql.Open("duckdb", "?allow_unsigned_extensions=true")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = db.Close()
		}
	}()
	s := q.server
	for _, statement := range []string{
		"SET temp_directory = " + literal(dir),
		"LOAD " + literal(extension),
		fmt.Sprintf("CREATE SECRET ssas (TYPE xmla, HOST %s, PORT %d, MECHANISM 'ntlm', USER %s, PASSWORD %s)",
			literal(s.host), s.port, literal(s.user), literal(s.password)),
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return nil, err
		}
	}
	// The fork's own ceiling on a response is 1 GB, and it waits 10 minutes
	// for a silent server; both are raised to what scoot is given.
	read := fmt.Sprintf("CREATE TABLE rows AS FROM xmla_execute(%s, %s, catalog := %s, names := 'full')",
		literal(fmt.Sprintf("secret=ssas max_response_mb=65536 timeout=%.0f", timeLimit.Seconds())),
		literal(q.statement), literal(s.database))
	start := time.Now()
	if _, err := db.ExecContext(ctx, read); err != nil {
		return nil, err
	}
	return &forkRead{DB: db, took: time.Since(start)}, nil
}

// literal is the text as a SQL string.
func literal(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
