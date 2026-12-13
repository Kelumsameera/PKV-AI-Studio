//go:build !windows

// Package disk reports free space.
package disk

import "golang.org/x/sys/unix"

// Free returns the bytes available to this user on the volume holding dir.
func Free(dir string) (uint64, error) {
	var s unix.Statfs_t
	if err := unix.Statfs(dir, &s); err != nil {
		return 0, err
	}
	return s.Bavail * uint64(s.Bsize), nil
}
