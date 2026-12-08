//go:build !unix

package main

import (
	"fmt"
	"os"
	"time"
)

// endedWithin waits for process, the verdict-cache program the client started, and reports that it ended and what was
// wrong with its end. The wait is unbounded here: the runner's verdict-cache program is a path only macOS and Linux
// runners install (runnerVerdictCacheForm), so no job here starts one.
func endedWithin(process *os.Process, _ time.Duration) (bool, error) {
	state, waitError := process.Wait()
	if waitError != nil {
		return true, waitError
	}
	if !state.Success() {
		return true, fmt.Errorf("it ended %v", state)
	}
	return true, nil
}
