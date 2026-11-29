//go:build darwin || linux

package main

import (
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// changeTime is when path's inode last changed, its change time, which every write and every change of its times or
// its mode moves and no process can set; path itself when it is a link.
func changeTime(path string) (time.Time, error) {
	var status unix.Stat_t
	if statError := unix.Lstat(path, &status); statError != nil {
		return time.Time{}, &os.PathError{Op: "lstat", Path: path, Err: statError}
	}
	return time.Unix(status.Ctim.Unix()), nil
}
