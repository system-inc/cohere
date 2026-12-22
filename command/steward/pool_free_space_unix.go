//go:build darwin || linux

package main

import "golang.org/x/sys/unix"

// freeSpace is the bytes an ordinary account may still write on the volume holding directory.
func freeSpace(directory string) (int64, error) {
	var volume unix.Statfs_t
	if statfsError := unix.Statfs(directory, &volume); statfsError != nil {
		return 0, statfsError
	}
	return int64(volume.Bavail) * int64(volume.Bsize), nil
}
