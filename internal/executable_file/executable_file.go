// Package executable_file writes a program that this process then starts. Written with os.WriteFile, such a start can
// fail on Linux with `text file busy` while another goroutine starts a process of its own (Go issue 22315).
//
// Linux refuses to exec a file any process holds open for writing (`ETXTBSY`). A fork elsewhere in this process between
// the open and the close hands the child a copy of the descriptor, which it keeps until its own exec closes it under
// `O_CLOEXEC`, so a start of the file in that window fails. macOS enforces no such rule, which is why only Linux sees
// it. Every fork holds syscall.ForkLock for writing, so holding it for reading across the open, the write and the close
// keeps any fork from starting until the descriptor is gone. Reading, not writing: the lock's documentation gives
// reading to code that makes a descriptor, and on Linux a writer here would wait as long as forks overlap, while the
// runtime lets a waiting reader in.
//
// Two shorter ways are no cure. Writing elsewhere and renaming into place leaves the child's copy open on the same
// inode, which a rename keeps. Writing with no lock and then taking it once, to wait out the forks under way, ends too
// soon: Linux lets a fork's parent go on, and the lock with it, as the child's exec takes its new memory
// (exec_mmap), before that exec closes the descriptors (do_close_on_exec).
//
// Every fork in the process waits while a file here is written, so contents are handed in whole and nothing is read
// under the lock.
package executable_file

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// Write writes contents to path as os.WriteFile does, creating the file with mode or truncating it, with no fork in
// this process while the file is open for writing, so the file can be started as soon as it returns.
func Write(path string, contents []byte, mode fs.FileMode) error {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	return os.WriteFile(path, contents, mode)
}

// WriteTemporary writes contents to a new file in directory, named from pattern as os.CreateTemp names one, and returns
// its path, with no fork in this process while the file is open for writing, so the file can be started as soon as it
// returns. The file is executable by everyone whatever the umask. One that can't be written whole is removed.
func WriteTemporary(directory string, pattern string, contents []byte) (string, error) {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	temporary, createError := os.CreateTemp(directory, pattern)
	if createError != nil {
		return "", createError
	}
	_, writeError := temporary.Write(contents)
	chmodError := temporary.Chmod(0o755)
	closeError := temporary.Close()
	if failure := errors.Join(writeError, chmodError, closeError); failure != nil {
		// Ignored: the failure returned is the one that says what went wrong, and a leftover partial file costs only
		// its space.
		_ = os.Remove(temporary.Name())
		return "", failure
	}
	return temporary.Name(), nil
}
