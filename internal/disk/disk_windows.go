// Package disk reports free space.
package disk

import "golang.org/x/sys/windows"

// Free returns the bytes available to this user on the volume holding dir.
func Free(dir string) (uint64, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	var free, total, all uint64
	err = windows.GetDiskFreeSpaceEx(p, &free, &total, &all)
	return free, err
}
