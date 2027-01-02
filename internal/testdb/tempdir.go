package testdb

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// tempPrefix starts the name of every directory ownTemp makes, and of no
// other: its sweep removes any of this prefix that is older than leftoverAge.
const tempPrefix = "scoot-testrun-"

// ownTemp gives this binary a temporary directory of its own inside the
// system's, for its tests and for every process they start, and returns what
// removes it. testing removes a test's folder (t.TempDir) when the test ends,
// and a test that a signal or a timeout stops never ends: the folders are
// then all in this one directory, for remove after a signal and for the next
// binary's sweep after a timeout or SIGKILL. The crash-safety tests build
// scoot in such a folder, 124 MB each time.
func ownTemp() (remove func(), err error) {
	parent := os.TempDir()
	if err := sweepTemp(parent, leftoverAge); err != nil {
		// Another user's, or in use: not this binary's trouble.
		fmt.Fprintf(os.Stderr, "remove what killed test binaries left: %v\n", err)
	}
	dir, err := os.MkdirTemp(parent, tempPrefix)
	if err != nil {
		return nil, err
	}
	remove = func() {
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintf(os.Stderr, "remove the temporary directory of this binary: %v\n", err)
		}
	}
	// The first is read on Linux and macOS, the others on Windows.
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		if err := os.Setenv(name, dir); err != nil {
			remove()
			return nil, err
		}
	}
	return remove, nil
}

// sweepTemp removes the directories of the harness's prefix in parent that
// nothing was made in or removed from for olderThan.
func sweepTemp(parent string, olderThan time.Duration) error {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return err
	}
	var failed error
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), tempPrefix) {
			continue
		}
		// One that is gone by now was another binary's to remove.
		if info, err := e.Info(); err != nil || time.Since(info.ModTime()) < olderThan {
			continue
		}
		failed = errors.Join(failed, os.RemoveAll(filepath.Join(parent, e.Name())))
	}
	return failed
}
