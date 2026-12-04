//go:build unix

package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

// verdictCacheEndedPoll is how often endedWithin asks whether the program has ended.
const verdictCacheEndedPoll = 10 * time.Millisecond

// endedWithin reports whether process, the verdict-cache program the client started, ended within wait, reaping it
// when it did, and what was wrong with its end: an exit other than 0, or a signal other than the kill stop sends. It
// asks without blocking, every verdictCacheEndedPoll, so a program that closed its output but keeps running can't hold
// the job past wait, which a blocking wait would; and with no goroutine of the package's own (verdictCacheClient).
func endedWithin(process *os.Process, wait time.Duration) (bool, error) {
	deadline := time.Now().Add(wait)
	for {
		var status syscall.WaitStatus
		pid, waitError := syscall.Wait4(process.Pid, &status, syscall.WNOHANG, nil)
		if errors.Is(waitError, syscall.EINTR) {
			continue
		}
		if waitError != nil {
			return false, fmt.Errorf("asking whether it ended: %w", waitError)
		}
		if pid == process.Pid {
			// Ignored: the process is reaped, so its handle has nothing left to hold.
			_ = process.Release()
			switch {
			case status.Signaled() && status.Signal() != syscall.SIGKILL:
				return true, fmt.Errorf("it ended on %v", status.Signal())
			case status.Exited() && status.ExitStatus() != 0:
				return true, fmt.Errorf("it exited %d", status.ExitStatus())
			}
			return true, nil
		}
		if !time.Now().Before(deadline) {
			return false, nil
		}
		time.Sleep(verdictCacheEndedPoll)
	}
}
