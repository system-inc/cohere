//go:build unix

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// processGroupRoleVariable tells a test binary TestStopGroupStopsTheChildrenToo starts which part it plays:
// processGroupStarter, the command stopped at the deadline, or processGroupSleeper, the child that command starts.
const processGroupRoleVariable = "COHERE_PAIRS_PROCESS_GROUP_ROLE"

// processGroupChildFileVariable names the file the starter writes its child's pid to.
const processGroupChildFileVariable = "COHERE_PAIRS_PROCESS_GROUP_CHILD_FILE"

// The parts processGroupRoleVariable names.
const (
	processGroupStarter = "starter"
	processGroupSleeper = "sleeper"
)

// A command started in its own group and stopped at the deadline takes its children with it: a command that started
// a child it waits on, as the Go child starts go list, is stopped, and so is that child, which a kill of the command's
// pid alone would have left running. Both are this test binary run again, so the test starts no process but its own:
// the starter starts the sleeper, which stays in the starter's group, says the sleeper's pid, and waits.
func TestStopGroupStopsTheChildrenToo(test *testing.T) {
	test.Parallel()
	switch os.Getenv(processGroupRoleVariable) {
	case processGroupSleeper:
		time.Sleep(60 * time.Second)
		return
	case processGroupStarter:
		startSleeperAndWait(test)
		return
	}
	childFile := filepath.Join(test.TempDir(), "child")
	command := processGroupPart(test, processGroupStarter, childFile)
	command.SysProcAttr = ownProcessGroup()
	if startError := command.Start(); startError != nil {
		test.Fatal(startError)
	}
	child := 0
	for deadline := time.Now().Add(10 * time.Second); child == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			// Ignored: the test has already failed, and this only keeps the starter from outliving it.
			_ = stopGroup(command)
			test.Fatal("the starter never said its child's pid")
		}
		contents, readError := os.ReadFile(childFile)
		if readError == nil && strings.HasSuffix(string(contents), "\n") {
			parsed, parseError := strconv.Atoi(strings.TrimSpace(string(contents)))
			// A pid that is not a process's own, 0 or 1 or negative, would aim the signals below at a group or at every
			// process, so it stops the test rather than being signalled.
			if parseError != nil || parsed <= 1 {
				// Ignored: as above, the test has failed, and this only keeps the starter from outliving it.
				_ = stopGroup(command)
				test.Fatalf("the starter said %q, which is no child's pid: %v", contents, parseError)
			}
			child = parsed
		}
	}

	if stopError := stopGroup(command); stopError != nil {
		test.Fatal(stopError)
	}
	// Ignored: the starter was killed, so Wait reports the signal, which is what was asked for.
	_ = command.Wait()
	if status, isWaitStatus := command.ProcessState.Sys().(syscall.WaitStatus); !isWaitStatus ||
		status.Signal() != syscall.SIGKILL {
		test.Errorf("the starter ended %v, not by SIGKILL", command.ProcessState)
	}
	// The sleeper, orphaned once the starter is gone, is reaped by init; until then a signal 0 still finds it, so its
	// end is waited for rather than read once.
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if signalError := syscall.Kill(child, 0); errors.Is(signalError, syscall.ESRCH) {
			return
		}
		if time.Now().After(deadline) {
			// Ignored: the test has failed, and this only keeps the sleeper from outliving it.
			_ = syscall.Kill(child, syscall.SIGKILL)
			test.Fatalf("the starter's child %d still runs after its group was stopped", child)
		}
	}
}

// processGroupPart is this test binary run again as TestStopGroupStopsTheChildrenToo alone, playing role, with
// childFile the file the starter says its child's pid in.
func processGroupPart(test *testing.T, role string, childFile string) *exec.Cmd {
	test.Helper()
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	command := exec.Command(executable, "-test.run=^TestStopGroupStopsTheChildrenToo$")
	command.Env = append(os.Environ(), processGroupRoleVariable+"="+role, processGroupChildFileVariable+"="+childFile)
	return command
}

// startSleeperAndWait is the starter's part: it starts the sleeper, which stays in the starter's process group, writes
// the sleeper's pid to the child file, its line ended so the test reads it whole, and waits for it.
func startSleeperAndWait(test *testing.T) {
	childFile := os.Getenv(processGroupChildFileVariable)
	sleeper := processGroupPart(test, processGroupSleeper, childFile)
	if startError := sleeper.Start(); startError != nil {
		test.Fatal(startError)
	}
	if writeError := os.WriteFile(childFile, []byte(strconv.Itoa(sleeper.Process.Pid)+"\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	// Ignored: the starter is killed while it waits, which is the end the test asks for. A sleeper that ended first
	// would end the starter, and the test would read that as the starter not dying of `SIGKILL`.
	_ = sleeper.Wait()
}
