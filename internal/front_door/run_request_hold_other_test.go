//go:build !unix

package front_door

import "testing"

// makeHoldPipe skips test: runRequestsAtOnce holds a run in a named pipe it opens by path, which only Unix makes.
func makeHoldPipe(test *testing.T, _ string) {
	test.Helper()
	test.Skip("holding runs at once needs a named pipe at a path, which only Unix makes")
}
