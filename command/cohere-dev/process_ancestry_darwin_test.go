package main

import (
	"os"
	"testing"
	"time"
)

// The ancestry is this process first and its parent next, read by pid from the kernel, each begun no later than now and
// the parent no later than its child, since the clock's first line reads it that way. It reads the test's own two
// processes and nothing of the machine's beyond them.
func TestTheAncestryIsThisProcessThenItsParent(test *testing.T) {
	test.Parallel()
	ancestry, unread := processAncestry()
	if len(ancestry) < 2 {
		test.Fatalf("the ancestry read %d processes (%v), want this one and its parent", len(ancestry), unread)
	}
	if ancestry[0].pid != os.Getpid() || ancestry[1].pid != os.Getppid() {
		test.Errorf("the ancestry opens on pids %d and %d, want this process's %d and its parent's %d",
			ancestry[0].pid, ancestry[1].pid, os.Getpid(), os.Getppid())
	}
	now := time.Now()
	// A start of no seconds is the kernel's zeroed entry, never a start it read.
	if ancestry[0].started.Unix() <= 0 || ancestry[0].started.After(now) ||
		ancestry[1].started.After(ancestry[0].started) {
		test.Errorf("this process began at %s and its parent at %s, read at %s", ancestry[0].started,
			ancestry[1].started, now)
	}
	if ancestry[0].name == "" {
		test.Errorf("this process reads with no name")
	}
}
