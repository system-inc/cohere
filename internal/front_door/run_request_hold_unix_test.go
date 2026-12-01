//go:build unix

package front_door

import (
	"syscall"
	"testing"
)

// makeHoldPipe makes the named pipe at path that runRequestsAtOnce holds a run in.
func makeHoldPipe(test *testing.T, path string) {
	test.Helper()
	if makeError := syscall.Mkfifo(path, 0o600); makeError != nil {
		test.Fatal(makeError)
	}
}
