//go:build darwin || linux

package main

import (
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// accountQuietChild starts a `sleep` of the test's own and returns it as the account's read lists it, failing the test
// unless the read lists it, named sleep, started between the moments just before and just after its start, give or
// take the second a start read on Linux can be cut down by (accountProcesses). It is stopped by its own pid when the
// test ends.
func accountQuietChild(test *testing.T) accountProcess {
	test.Helper()
	before := time.Now()
	child := exec.Command("sleep", "60")
	if startError := child.Start(); startError != nil {
		test.Fatal(startError)
	}
	after := time.Now()
	test.Cleanup(func() {
		// Ignored: the child is the test's own, and how it ended says nothing more.
		_ = child.Process.Kill()
		// Ignored: as above, it's the child this test stopped.
		_ = child.Wait()
	})
	processes, listError := accountProcesses()
	if processesHidden(listError) {
		if quiet, reason := accountQuietSince(after); quiet {
			test.Errorf("the account reads as quiet where its processes are hidden: %q", reason)
		}
		test.Skipf("this machine hides processes, so the account never reads as quiet here: %v", listError)
	}
	if listError != nil {
		test.Fatalf("reading the account's processes: %v", listError)
	}
	for _, process := range processes {
		if process.id != child.Process.Pid {
			continue
		}
		if process.name != "sleep" || process.started.Before(before.Add(-2*time.Second)) ||
			process.started.After(after.Add(time.Second)) {
			test.Fatalf("the account's read lists the child %d as %q started at %v, not sleep started between %v and "+
				"%v", process.id, process.name, process.started, before, after)
		}
		return process
	}
	test.Fatalf("the account's read of %d processes lists no child %d", len(processes), child.Process.Pid)
	return accountProcess{}
}

// processesHidden reports whether readError is the account's read refusing a /proc mounted with `hidepid`, as Loom's
// Linux boxes mount it, where no list of processes can be whole.
func processesHidden(readError error) bool {
	return runtime.GOOS == "linux" && readError != nil && strings.Contains(readError.Error(), "hidepid")
}

// The account's read lists a process the test started, with its start, and the account reads as not quiet since a
// moment after it: that process, and the test's own, started before. Since every other process of the account started
// before the test, quiet is decided over the child alone: quiet since a moment before its start, and not since its
// start and on, naming it.
func TestAnAccountIsQuietOnlyWhenNoProcessOfItStartedBefore(test *testing.T) {
	test.Parallel()
	child := accountQuietChild(test)
	later := time.Now().Add(time.Second)
	if quiet, reason := accountQuietSince(later); quiet {
		test.Errorf("the account reads as quiet since %v, after the test's child %d started: %q", later, child.id,
			reason)
	}
	if quiet, reason := accountQuietAmong([]accountProcess{child}, child.started.Add(-time.Nanosecond)); !quiet {
		test.Errorf("the child alone reads as not quiet since a moment before it started: %s", reason)
	}
	for _, start := range []time.Time{child.started.Add(time.Nanosecond), later} {
		quiet, reason := accountQuietAmong([]accountProcess{child}, start)
		if want := "process " + strconv.Itoa(child.id) + " (sleep) of the account started at "; quiet ||
			!strings.HasPrefix(reason, want) {
			test.Errorf("the child alone reads as quiet %t since %v, after it started, saying %q, not %q", quiet, start,
				reason, want)
		}
	}
}
