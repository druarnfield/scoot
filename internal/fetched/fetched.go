// Package fetched keeps the folders of fetched copies (ADR 0020; file sources
// spec #394, section 13): each is a folder of one process under the directory
// DuckDB spills to, which every other account is kept out of, and holds a
// lock the system releases when its process ends, however it ends. A process
// that is killed deletes nothing, so the next one that fetches sweeps the
// directory: it removes the folders nobody holds.
//
// It imports the standard library and the system's calls only, and knows
// nothing of what a copy is.
package fetched

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	// prefix starts the name of every folder of fetched copies, and of
	// nothing else scoot or DuckDB writes beside them.
	prefix = "fetched-"
	// lockName is the file in a folder that its process holds the lock on.
	// No copy has this name: a copy's starts with its number.
	lockName = "lock"
	// tries is how many folders are made before giving up. A folder is lost
	// only to a sweep that met it before its lock was taken.
	tries = 5
)

// held are the folders this process holds, by path. The system's lock keeps
// other processes out. On a file system where a lock is the process's and
// not the open file's, it would not keep out a sweep by this process, which
// may run several pipelines at once: this does.
var held sync.Map

// Folder is a folder of fetched copies that this process holds.
type Folder struct {
	path string
	lock *os.File
	once sync.Once
}

// Path is where the folder is.
func (f *Folder) Path() string { return f.path }

// NewFolder makes a folder in the directory under, which exists, and takes
// its lock.
func NewFolder(under string) (*Folder, error) {
	var last error
	for range tries {
		dir, err := os.MkdirTemp(under, prefix)
		if err != nil {
			return nil, err
		}
		held.Store(dir, struct{}{})
		lock, err := take(dir)
		if err == nil {
			return &Folder{path: dir, lock: lock}, nil
		}
		// A sweep has it, or had it: it is that sweep's to remove, and this
		// is in case it did not.
		last = err
		_ = os.RemoveAll(dir)
		held.Delete(dir)
	}
	return nil, fmt.Errorf("its lock could not be taken: %w", last)
}

// errHeld is the error of a lock another holds.
var errHeld = errors.New("the folder is held by another process")

// take takes the lock of a folder, making its lock file if it has none. The
// error is errHeld when another holds it.
func take(dir string) (*os.File, error) {
	at := filepath.Join(dir, lockName)
	lock, err := openLock(at)
	if err != nil {
		return nil, err
	}
	locked, err := tryLock(lock)
	switch {
	case err != nil:
		_ = lock.Close()
		return nil, err
	case !locked:
		_ = lock.Close()
		return nil, errHeld
	}
	// Whoever held it before may have removed the file: a lock on a file
	// that is no longer in the folder holds nothing.
	mine, err := lock.Stat()
	if err == nil {
		var there os.FileInfo
		if there, err = os.Stat(at); err == nil && !os.SameFile(mine, there) {
			err = errors.New("the folder was removed while its lock was taken")
		}
	}
	if err != nil {
		_ = lock.Close()
		return nil, err
	}
	return lock, nil
}

// empty removes a folder whose lock is held: what is in it first, and the
// lock file and the folder last, so that a folder is never seen without its
// lock while anything is in it.
func empty(dir string, lock *os.File) {
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if entry.Name() != lockName {
			// Best effort: what is left is found by the next sweep.
			_ = os.RemoveAll(filepath.Join(dir, entry.Name()))
		}
	}
	release(dir, lock)
}

// Remove deletes the folder and everything in it, and gives up its lock. A
// second call does nothing.
func (f *Folder) Remove() {
	f.once.Do(func() {
		empty(f.path, f.lock)
		held.Delete(f.path)
	})
}

// Sweep removes the folders of fetched copies in a directory that nobody
// holds: those of processes that ended without removing them. It returns how
// many it removed. What cannot be removed is left for the next sweep, and a
// directory that is not there holds none.
func Sweep(under string) (removed int) {
	entries, err := os.ReadDir(under)
	if err != nil {
		return 0
	}
	for _, entry := range entries {
		dir := filepath.Join(under, entry.Name())
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		if _, mine := held.Load(dir); mine {
			continue
		}
		// A folder with no lock file is one nobody holds: a process killed
		// before it took its lock left it, or a scoot from before the lock.
		lock, err := take(dir)
		if err != nil {
			continue // held, gone, or another account's
		}
		empty(dir, lock)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			removed++
		}
	}
	return removed
}
