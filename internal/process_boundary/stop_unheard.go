package process_boundary

import (
	"os"
	"syscall"
)

// stopUnheard ends the process with the code a termination gives, once the process that would have read its answer is
// gone. Nothing is flushed or finished: the caller stopped this run, and what it had written so far is whole, as it is
// when a caller kills cohere itself.
func stopUnheard() {
	os.Exit(128 + int(syscall.SIGTERM))
}
