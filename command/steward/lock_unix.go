//go:build unix

package main

import (
	"errors"
	"os"
	"syscall"
)

// filesLock says whether a lock on a file holds here: it does, through flock.
const filesLock = true

// tryLockFile takes an exclusive lock on the file without waiting, and reports whether it got it. The
// kernel drops the lock when the process exits, however it exits, so a slot is never held by a run that
// is gone.
func tryLockFile(file *os.File) (bool, error) {
	flockError := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(flockError, syscall.EWOULDBLOCK) {
		return false, nil
	}
	return flockError == nil, flockError
}

// tryShareLockFile takes a shared lock on the file without waiting, and reports whether it got it: it does whenever no
// one holds the file's lock exclusively (tryLockFile), however many share it at once. It is for a look at a lock, which
// taken exclusively would read as a holder to anyone else looking at that moment.
func tryShareLockFile(file *os.File) (bool, error) {
	flockError := syscall.Flock(int(file.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
	if errors.Is(flockError, syscall.EWOULDBLOCK) {
		return false, nil
	}
	return flockError == nil, flockError
}

// handedFile is the file the process that started this one handed it at descriptor (exec.Cmd.ExtraFiles), by name. It
// is kept from every program this one starts, which would otherwise hold its lock on after this one has ended.
func handedFile(descriptor int, name string) *os.File {
	syscall.CloseOnExec(descriptor)
	return os.NewFile(uintptr(descriptor), name)
}

func unlockFile(file *os.File) {
	// Ignored: an unlock fails only on a descriptor that is not open, and every caller closes the file
	// next, which drops the lock whatever this returned, or takes the lock again first.
	_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
}
