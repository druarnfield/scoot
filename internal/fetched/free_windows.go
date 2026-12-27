package fetched

import "golang.org/x/sys/windows"

// Free is the space under a directory that this process may still write: the
// free bytes available to its account, which a disk quota lowers.
func Free(dir string) (uint64, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	var free uint64
	if err := windows.GetDiskFreeSpaceEx(p, &free, nil, nil); err != nil {
		return 0, err
	}
	return free, nil
}
