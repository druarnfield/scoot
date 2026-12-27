package fetched

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// openLock opens a folder's lock file, making it if it is not there. It is
// opened so that nobody can delete it while it is open: a folder whose lock
// file is open cannot be removed from under its holder.
func openLock(at string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(at)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: at, Err: err}
	}
	return os.NewFile(uintptr(handle), at), nil
}

// tryLock takes the lock if nobody holds it, and does not wait. The lock is
// the handle's: a second handle in this process is kept out as another
// process is, and the system gives it up when the process ends.
func tryLock(lock *os.File) (bool, error) {
	err := windows.LockFileEx(windows.Handle(lock.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, new(windows.Overlapped))
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, windows.ERROR_LOCK_VIOLATION), errors.Is(err, windows.ERROR_IO_PENDING):
		return false, nil
	}
	return false, err
}

// release removes an emptied folder whose lock is held, and gives the lock
// up. Windows deletes no file that is open, so the lock goes first. A
// process that opens the lock file after that keeps it, and with it the
// folder: neither can then be removed, and the folder is its new holder's.
func release(dir string, lock *os.File) {
	_ = lock.Close()
	_ = os.Remove(filepath.Join(dir, lockName))
	_ = os.Remove(dir)
}
