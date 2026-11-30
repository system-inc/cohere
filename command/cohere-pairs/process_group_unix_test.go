//go:build unix

package main

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// processGroupRoleVariable tells a test binary TestStopGroupStopsTheChildrenToo starts which part it plays:
// processGroupStarter, the command stopped at the deadline, or processGroupSleeper, the child that command starts.
const processGroupRoleVariable = "COHERE_PAIRS_PROCESS_GROUP_ROLE"

// The parts processGroupRoleVariable names.
const (
	processGroupStarter = "starter"
	processGroupSleeper = "sleeper"
)

// sleeperLifetime bounds the sleeper. It is the only cleanup a sleeper that outlived its group's stop gets, since the
// test signals no process but the starter it started, and it is far longer than the test waits for the sleeper to end.
const sleeperLifetime = 45 * time.Second

// A command started in its own group and stopped at the deadline takes its children with it: a command that started
// a child it waits on, as the Go child starts go list, is stopped, and so is that child, which a kill of the command's
// pid alone would have left running. Both are this test binary run again, so the test starts no process but its own:
// the starter starts the sleeper, which stays in the starter's group, and waits.
//
// The sleeper holds the write end of a pipe handed down through the starter, and is its only holder once the starter
// and the test close theirs, so the read end ends exactly when the sleeper does. No process id is read back, and the
// test signals nothing but the starter it started.
func TestStopGroupStopsTheChildrenToo(test *testing.T) {
	test.Parallel()
	switch os.Getenv(processGroupRoleVariable) {
	case processGroupSleeper:
		sleepHoldingTheLifeline(test)
		return
	case processGroupStarter:
		startSleeperAndWait(test)
		return
	}
	lifeline, held, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	// Ignored: each end is closed here on every path out, and one already closed has nothing left to close.
	test.Cleanup(func() { _ = lifeline.Close(); _ = held.Close() })
	command := processGroupPart(test, processGroupStarter)
	command.ExtraFiles = []*os.File{held}
	command.SysProcAttr = ownProcessGroup()
	if startError := command.Start(); startError != nil {
		test.Fatal(startError)
	}
	// The starter holds its own copy now, and the sleeper will hold the line once the starter hands it down.
	if closeError := held.Close(); closeError != nil {
		// Ignored: the test has already failed, and this only keeps the starter from outliving it.
		_ = command.Process.Kill()
		test.Fatal(closeError)
	}
	if deadlineError := lifeline.SetReadDeadline(time.Now().Add(10 * time.Second)); deadlineError != nil {
		// Ignored: as above, the test has failed, and this only keeps the starter from outliving it.
		_ = command.Process.Kill()
		test.Fatal(deadlineError)
	}
	reader := bufio.NewReader(lifeline)
	if line, readError := reader.ReadString('\n'); readError != nil || line != "started\n" {
		// Ignored: as above. A sleeper that did start ends by itself within sleeperLifetime.
		_ = command.Process.Kill()
		test.Fatalf("the starter's child never said it was running: %q, %v", line, readError)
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
	// The read ends when every holder of the write end has closed it, and the sleeper is the last, so the line reaching
	// its end is the sleeper's end. A sleeper the stop missed holds it past the deadline.
	if deadlineError := lifeline.SetReadDeadline(time.Now().Add(10 * time.Second)); deadlineError != nil {
		test.Fatal(deadlineError)
	}
	if _, readError := io.Copy(io.Discard, reader); readError != nil {
		test.Fatalf("the starter's child still runs after its group was stopped; it ends by itself within %v: %v",
			sleeperLifetime, readError)
	}
}

// processGroupPart is this test binary run again as TestStopGroupStopsTheChildrenToo alone, playing role.
func processGroupPart(test *testing.T, role string) *exec.Cmd {
	test.Helper()
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	command := exec.Command(executable, "-test.run=^TestStopGroupStopsTheChildrenToo$")
	command.Env = append(os.Environ(), processGroupRoleVariable+"="+role)
	return command
}

// startSleeperAndWait is the starter's part: it starts the sleeper, which stays in the starter's process group, hands
// it the lifeline it was handed as its first extra file, closes its own copy, and waits for it.
func startSleeperAndWait(test *testing.T) {
	held := os.NewFile(3, "lifeline")
	sleeper := processGroupPart(test, processGroupSleeper)
	sleeper.ExtraFiles = []*os.File{held}
	if startError := sleeper.Start(); startError != nil {
		test.Fatal(startError)
	}
	// The sleeper holds its own copy, so it alone keeps the line open.
	if closeError := held.Close(); closeError != nil {
		test.Fatal(closeError)
	}
	// Ignored: the starter is killed while it waits, which is the end the test asks for. A sleeper that ended first
	// would end the starter, and the test would read that as the starter not dying of `SIGKILL`.
	_ = sleeper.Wait()
}

// sleepHoldingTheLifeline is the sleeper's part: it says on the lifeline, its first extra file, that it is running, and
// holds the line open until it ends, by its group's stop or, if that missed it, after sleeperLifetime.
func sleepHoldingTheLifeline(test *testing.T) {
	held := os.NewFile(3, "lifeline")
	if _, writeError := held.WriteString("started\n"); writeError != nil {
		test.Fatal(writeError)
	}
	time.Sleep(sleeperLifetime)
}
