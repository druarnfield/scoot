package local

import "golang.org/x/sys/windows"

// freeSpace is the space under path that this process may still write: the
// free bytes available to the caller's account, which a disk quota lowers.
func freeSpace(path string) (uint64, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var free uint64
	if err := windows.GetDiskFreeSpaceEx(p, &free, nil, nil); err != nil {
		return 0, err
	}
	return free, nil
}
