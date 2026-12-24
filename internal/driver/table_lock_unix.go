//go:build !windows

package driver

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// tableLockPath is the lock in a cache table's directory.
func tableLockPath(directory string) string {
	return filepath.Join(directory, "table.lock")
}

// holdTableLock takes the table's lock exclusively, waiting up to bound for the runs that hold it, and returns its
// release and whether the caller may write. Past bound another run holds it still, and the caller must not write. A
// lock that can't be had for any other reason, on a filesystem that has none say, is no reason to write nothing: the
// release does nothing then, and the write goes ahead as in a run with nobody beside it.
func holdTableLock(directory string, bound time.Duration) (func(), bool) {
	return lockTable(directory, os.O_RDWR, syscall.LOCK_EX, bound)
}

// holdTableReadLock takes the table's lock shared, waiting up to bound for a writer to finish, and returns its release
// and whether no writer holds it. Past bound it gives up and returns a release that does nothing, and the run reads
// without it, where the worst outcome is a miss, never a stale hit.
//
// The lock file is created here as a writer would, so a reader racing the very first write in a directory
// holds the same lock that write is about to take, rather than finding no file and reading around it. With no
// directory at all there is nothing to read, and no lock is taken.
func holdTableReadLock(directory string, bound time.Duration) (func(), bool) {
	return lockTable(directory, os.O_RDONLY, syscall.LOCK_SH, bound)
}

// lockTable takes directory's lock as operation says, on the lock file opened for access, asking again until bound has
// passed. It asks at least once, and never waits inside the kernel, where nothing could end the wait.
//
// flock belongs to the open file, so the kernel drops it when the holder exits however it exits, and a
// killed writer can never leave the next run waiting on a lock nobody holds. One that is stopped or stuck still can.
func lockTable(directory string, access int, operation int, bound time.Duration) (func(), bool) {
	noRelease := func() { /* No lock was taken, so there is nothing to release. */ }
	file, openError := os.OpenFile(tableLockPath(directory), os.O_CREATE|access, 0o644)
	if openError != nil {
		return noRelease, true
	}
	deadline := time.Now().Add(bound)
	for {
		flockError := syscall.Flock(int(file.Fd()), operation|syscall.LOCK_NB)
		if flockError == nil {
			return func() {
				// Ignored: the lock belongs to the open file, so the close below drops it whether or not the unlock
				// took, and the process's exit drops it either way.
				_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
				_ = file.Close() // Ignored: nothing was written through it, and the exit closes it either way.
			}, true
		}
		isHeldByAnother := errors.Is(flockError, syscall.EWOULDBLOCK)
		if !isHeldByAnother || !time.Now().Before(deadline) {
			_ = file.Close() // Ignored: opened only to lock, never written, and never locked.
			return noRelease, !isHeldByAnother
		}
		time.Sleep(2 * time.Millisecond)
	}
}
