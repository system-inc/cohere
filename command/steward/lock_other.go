//go:build !unix

package main

import "os"

// filesLock says whether a lock on a file holds here. Without one the slot is never held back, and the
// queue is not kept, since a ticket could not tell a live waiter from a dead one.
const filesLock = false

// tryLockFile always takes the slot where flock does not exist: the slots are for the machines we
// develop on, which are all Unix, and a run there is never held back by a lock it cannot take.
func tryLockFile(*os.File) (bool, error) {
	return true, nil
}

// tryShareLockFile always finds the slot free where flock does not exist, as tryLockFile always takes it.
func tryShareLockFile(*os.File) (bool, error) {
	return true, nil
}

// handedFile is no file where flock does not exist, since a file is handed over only for its lock.
func handedFile(int, string) *os.File {
	return nil
}

func unlockFile(*os.File) { /* tryLockFile took no lock here, so there is nothing to release. */ }
