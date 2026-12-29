//go:build !windows

package fetched

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// openLock opens a folder's lock file, making it if it is not there.
func openLock(at string) (*os.File, error) {
	return os.OpenFile(at, os.O_RDWR|os.O_CREATE, 0o600)
}

// tryLock takes the lock if nobody holds it, and does not wait. The lock is
// flock's: it is the open file's, so a second open in this process is kept
// out as another process is, and the system gives it up when the process
// ends.
func tryLock(lock *os.File) (bool, error) {
	for {
		err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		switch {
		case err == nil:
			return true, nil
		case errors.Is(err, syscall.EINTR):
			continue
		case errors.Is(err, syscall.EWOULDBLOCK):
			return false, nil
		}
		return false, err
	}
}

// release removes an emptied folder whose lock is held, and gives the lock
// up. The lock file is removed while it is held, so whoever is waiting to
// take it finds it gone. The folder is removed only if it is then empty: one
// that took a new lock file since is its new holder's.
func release(dir string, lock *os.File) {
	_ = os.Remove(filepath.Join(dir, lockName))
	_ = os.Remove(dir)
	_ = lock.Close()
}
