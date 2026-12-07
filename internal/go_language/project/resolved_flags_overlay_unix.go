//go:build !windows

package project

import (
	"io/fs"
	"os"
	"syscall"
)

// ownedHere reports whether information, a file already at the overlay copy's name, is this process's user's own and
// writable by no group or other, so no other account can rewrite it between its reading here and go's (#rtdekb1). A
// shared temporary directory's sticky bit protects only a file that is ours, and the copy's name can be derived from
// the overlay, so a file another account planted there with the right bytes is never used. That case can't be planted
// by a test running as one user, so the owner half is held by reading; the mode half is pinned by
// TestAnOverlayCopysNameIsNeverTrusted.
func ownedHere(information fs.FileInfo) bool {
	status, isStatus := information.Sys().(*syscall.Stat_t)
	return isStatus && int(status.Uid) == os.Getuid() && information.Mode().Perm()&0o022 == 0
}
