//go:build darwin || linux

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// spawnerVariable makes this test binary the planted spawner: a process that starts sleeps until it is
// refused, recording each one's pid, so the run that bounds it can be judged by what it started.
const spawnerVariable = "COHERE_DEV_BOUNDED_SPAWNER"

// groupLeaderVariable makes this test binary a bounded command that writes its pid and its process group to the
// file named, read in its own process: Shackler's sandbox refuses ps, which is setuid, so no shell can ask it.
const groupLeaderVariable = "COHERE_DEV_BOUNDED_GROUP_LEADER"

// spawnerCeiling is the most sleeps the spawner starts. A bound that fails lets it start them all, a number
// the machine carries, so the proof can fail without forking the machine to death.
const spawnerCeiling = 400

// A bounded run's group holds no more processes than its margin, however many it tries, and nothing it started is
// left when it ends (#fp1td9e). The planted spawner starts sleeps as fast as it can; bounded to a margin of 32, its
// group is stopped once it holds more than 32, the run says so and exits with the margin's code, and every sleep it
// started is gone with its group. The account's own count never enters it, so a busy account can't move it: on
// Home a margin taken against the account's total let all 400 sleeps start (#acdf5mc). On Linux it runs only where
// a user scope can be made, since there the kernel's task limit holds the margin and a watchdog alone falls behind
// (#pvey02a).
func TestABoundedRunStartsNoMoreThanItsMargin(test *testing.T) {
	test.Parallel()
	if pids := os.Getenv(spawnerVariable); pids != "" {
		spawn(pids)
		return
	}
	if kernelScopes {
		if _, refusal := userScope(os.Getenv("PATH")); refusal != "" {
			test.Skipf("on Linux only a user scope's task limit holds a bounded run near its margin, since a "+
				"loaded box outruns the watchdog (116 sleeps under 32 on Home, #pvey02a), and this box can make "+
				"none: %s", refusal)
		}
	}
	if os.Getuid() == 0 {
		test.Skip("the kernel holds root to no process limit, so a bounded run as root is refused")
	}
	wrapper := cohereDevBinary(test)
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	pids := filepath.Join(test.TempDir(), "pids")
	test.Cleanup(func() {
		// A bound that failed leaves its sleeps behind, which go when the test does.
		for _, pid := range readPids(test, pids) {
			// Ignored: a sleep the group's stop already ended is what a passing run leaves, and a pid at or below 1
			// is refused before any kill.
			_ = signalReadPid(pid, syscall.SIGKILL)
		}
	})
	before, countError := accountProcessCount()
	if countError != nil {
		test.Fatal(countError)
	}
	command := exec.Command(wrapper, "exec", "--bounded-margin", "32", "--bounded-deadline", "2m", "--",
		executable, "-test.run=^TestABoundedRunStartsNoMoreThanItsMargin$")
	command.Env = append(outsideThePool(os.Environ()), homeVariable+"="+privatePool(test), spawnerVariable+"="+pids)
	output, runError := command.CombinedOutput()
	started := readPids(test, pids)
	test.Logf("this account had %d %s before the run; the spawner started %d sleeps\n%s",
		before, processNoun, len(started), output)
	var exited *exec.ExitError
	if !errors.As(runError, &exited) || exited.ExitCode() != marginExitCode ||
		!strings.Contains(string(output), "past the bounded run's margin of 32") {
		test.Errorf("the bounded spawner ended with %v, want exit %d with the margin named:\n%s",
			runError, marginExitCode, output)
	}
	if kernelScopes && !strings.Contains(string(output), "bounded by a kernel limit") {
		test.Errorf("the bounded spawner ran outside a user scope on a box that can make one:\n%s", output)
	}
	if kernelScopes && strings.Contains(string(output), "could not be read") {
		test.Errorf("the bounded spawner's scope could not say what the kernel refused it:\n%s", output)
	}
	if len(started) >= spawnerCeiling {
		test.Fatalf("the spawner started all %d sleeps under a margin of 32, so the run was not bounded",
			spawnerCeiling)
	}
	// On macOS the watchdog looks every 10ms, and the spawner starts a sleep about every millisecond, so it may pass
	// the margin by what it starts between two looks. On Linux the kernel refuses the fork past the scope's task
	// limit, the margin and one more plus the spawner's own threads (scopeTasks), which its sleeps use what is left of.
	if len(started) > 32+64 {
		test.Errorf("the spawner started %d sleeps under a margin of 32", len(started))
	}
	for _, pid := range started {
		if !gone(pid) {
			test.Errorf("sleep %d the spawner started is still running after the bounded run ended", pid)
		}
	}
	after, countError := accountProcessCount()
	if countError != nil {
		test.Fatal(countError)
	}
	test.Logf("this account has %d %s after the run", after, processNoun)
}

// A bounded run that can make no user scope, with no systemd-run on its path or one that fails, as on a box with no
// user manager, says in one line that a watchdog alone bounds it, and still runs its command bounded, leading a
// process group of its own (#pvey02a). A quiet fallback would claim a kernel limit the run does not have. A default
// margin narrows to 512 processes, saying so, and a margin given stands.
//
// Not parallel: it runs runAttached itself, the one test that proves runAttached's own bounded command leads its group,
// and runAttached shows the package-wide streams first, which only one goroutine may write; beside another test that
// writes them it races under -race (#bnabymg, #fk3108s, TestNoParallelTestReachesThePackageWideStreams).
func TestABoundedRunWithNoUserScopeSaysAWatchdogAloneBoundsIt(test *testing.T) {
	if report := os.Getenv(groupLeaderVariable); report != "" {
		group, groupError := syscall.Getpgid(0)
		if groupError != nil {
			test.Fatal(groupError)
		}
		said := fmt.Sprintf("%d %d", os.Getpid(), group)
		if writeError := os.WriteFile(report, []byte(said), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		return
	}
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	failing := test.TempDir()
	standIn := filepath.Join(failing, systemdRunName)
	script := "#!/bin/sh\necho 'Failed to connect to user scope bus via local transport: No medium found' >&2\nexit 1\n"
	if writeError := os.WriteFile(standIn, []byte(script), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	refused := standIn + " could not make a user scope: exit status 1: Failed to connect to user scope bus"
	narrowed := "; its margin is the default 512 processes"
	for _, row := range []struct {
		path        string
		reason      string
		margin      int
		marginGiven bool
		// held is the margin the watchdog holds: a margin given stands, and Linux's wider default, sized in
		// tasks for a kernel to hold, narrows to macOS's 512 processes.
		held int
	}{
		{test.TempDir(), "systemd-run is not on the path", 8, true, 8},
		{failing, refused, 8, true, 8},
		{failing, refused, 4096, false, 512},
	} {
		limit := &bound{margin: row.margin, marginGiven: row.marginGiven, deadline: time.Minute}
		limit.until = time.Now().Add(limit.deadline)
		said := &strings.Builder{}
		limit.askScope(row.path, said)
		if !strings.HasPrefix(said.String(), "steward: bounded by a watchdog alone: "+row.reason) {
			test.Errorf("with %s on the path the run said %q, want the watchdog alone named with %q",
				row.path, said.String(), row.reason)
		}
		if limit.margin != row.held || strings.Contains(said.String(), narrowed) != (row.held != row.margin) {
			test.Errorf("a margin of %d, given %t, with no scope is held at %d and said %q; want %d, said if narrowed",
				row.margin, row.marginGiven, limit.margin, said.String(), row.held)
		}
		if limit.scope != "" {
			test.Errorf("with %s on the path the run kept %s as its scope", row.path, limit.scope)
		}
		ran := filepath.Join(row.path, "ran")
		// The command, this test binary run again, leads a group of its own, as only a bounded run's does, and says
		// its pid and group, read in its own process.
		code := runAttached(limit, row.path, append(os.Environ(), groupLeaderVariable+"="+ran), executable,
			[]string{"-test.run=^TestABoundedRunWithNoUserScopeSaysAWatchdogAloneBoundsIt$"})
		reported, readError := os.ReadFile(ran)
		fields := strings.Fields(string(reported))
		if code != 0 || readError != nil || len(fields) != 2 || fields[0] != fields[1] {
			test.Errorf("with %s on the path the bounded command ended %d and said pid and group %q (%v), want 0 "+
				"and a command leading its own group", row.path, code, reported, readError)
		}
	}
}

// spawn is the planted spawner: it starts sleeps, writing each pid to the file as it goes, until a start is
// refused or it reaches the ceiling, and exits leaving them running. Refused, it exits 3; never refused, it
// stops what it started and exits 0, which a bounded run must never see.
func spawn(pids string) {
	say := func(format string, values ...any) {
		// Ignored: the spawner's words only reach the test's log, and its exit code and the pid file carry
		// the verdict, so a word that did not arrive changes nothing.
		_, _ = fmt.Fprintf(os.Stderr, format+"\n", values...)
	}
	file, createError := os.Create(pids)
	if createError != nil {
		say("%v", createError)
		os.Exit(1)
	}
	started := []*exec.Cmd{}
	for len(started) < spawnerCeiling {
		sleep := exec.Command("sleep", "60")
		if startError := sleep.Start(); startError != nil {
			say("refused after %d: %v", len(started), startError)
			os.Exit(3)
		}
		started = append(started, sleep)
		if _, writeError := fmt.Fprintln(file, sleep.Process.Pid); writeError != nil {
			say("%v", writeError)
			os.Exit(1)
		}
	}
	for _, sleep := range started {
		// Ignored: a sleep that already ended needs no stop.
		_ = sleep.Process.Kill()
	}
	say("never refused in %d starts", spawnerCeiling)
	os.Exit(0)
}

// A bounded run that passes its deadline is stopped with its whole group, a child it left running beside it
// included, and exits with the deadline's code, saying so.
func TestABoundedRunStopsItsGroupAtTheDeadline(test *testing.T) {
	test.Parallel()
	if os.Getuid() == 0 {
		test.Skip("the kernel holds root to no process limit, so a bounded run as root is refused")
	}
	wrapper := cohereDevBinary(test)
	pid := filepath.Join(test.TempDir(), "pid")
	command := exec.Command(wrapper, "exec", "--bounded-deadline", "1s", "--",
		"sh", "-c", "sleep 60 & echo $! > '"+pid+"'; sleep 60")
	command.Env = append(outsideThePool(os.Environ()), homeVariable+"="+privatePool(test))
	began := time.Now()
	output, runError := command.CombinedOutput()
	elapsed := time.Since(began)
	var exited *exec.ExitError
	if !errors.As(runError, &exited) || exited.ExitCode() != deadlineExitCode {
		test.Errorf("the run ended with %v, want exit code %d:\n%s", runError, deadlineExitCode, output)
	}
	if !strings.Contains(string(output), "passed the bounded run's deadline of 1s") {
		test.Errorf("the run did not say its deadline stopped it:\n%s", output)
	}
	// Timing assertion: a deadline of 1s against 30s survives any load the pool allows, and a run its deadline
	// failed to stop runs its command's 60s.
	if elapsed > 30*time.Second {
		test.Errorf("a run with a 1s deadline took %s to end", elapsed)
	}
	for _, child := range readPids(test, pid) {
		if !gone(child) {
			test.Errorf("the sleep the command left beside it, %d, outlived the deadline", child)
		}
	}
}

// An interrupt to steward reaches the bounded run's group, which no longer hears the terminal, and what the
// command leaves behind is stopped with it: the shell's background sleep ignores the interrupt, as a
// background job does, and is stopped as a leftover.
func TestAnInterruptReachesABoundedRunsGroup(test *testing.T) {
	test.Parallel()
	if os.Getuid() == 0 {
		test.Skip("the kernel holds root to no process limit, so a bounded run as root is refused")
	}
	wrapper := cohereDevBinary(test)
	pid := filepath.Join(test.TempDir(), "pid")
	command := exec.Command(wrapper, "exec", "--bounded", "--",
		"sh", "-c", "sleep 60 & echo $! > '"+pid+"'; sleep 60")
	command.Env = append(outsideThePool(os.Environ()), homeVariable+"="+privatePool(test))
	if startError := command.Start(); startError != nil {
		test.Fatal(startError)
	}
	for deadline := time.Now().Add(time.Minute); len(readPids(test, pid)) == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			// Ignored: the run is stopped because the test is failing; its error says nothing more.
			_ = command.Process.Kill()
			test.Fatal("waited a minute for the bounded command to start its sleep")
		}
	}
	if signalError := command.Process.Signal(os.Interrupt); signalError != nil {
		test.Fatal(signalError)
	}
	finished := make(chan error, 1)
	go func() { finished <- command.Wait() }()
	select {
	case <-finished:
	case <-time.After(30 * time.Second):
		// Ignored: the run is stopped because the test is failing; its error says nothing more.
		_ = command.Process.Kill()
		test.Fatal("the bounded run was still running 30s after an interrupt")
	}
	for _, child := range readPids(test, pid) {
		if !gone(child) {
			test.Errorf("the background sleep %d outlived the interrupted run", child)
		}
	}
}

// readPids reads the pids a file lists one to a line, none when it is missing.
func readPids(test *testing.T, path string) []int {
	test.Helper()
	pids := []int{}
	for _, line := range strings.Fields(string(readMaybeMissing(test, path))) {
		pid, parseError := strconv.Atoi(line)
		if parseError != nil {
			test.Fatalf("%s holds %q, not a pid", path, line)
		}
		pids = append(pids, pid)
	}
	return pids
}

// errorUnsignallablePid is signalReadPid's refusal of a pid at or below 1, which names no one process.
var errorUnsignallablePid = errors.New("a pid at or below 1 names no one process, so it is never signalled")

// signalReadPid sends signal to pid, a pid this test read from a file a child wrote, and refuses one at or below 1
// before any kill: kill on 0 signals the test's own process group, and on a negative pid a whole group or every
// process the account owns, so a report that came back empty, malformed or as a placeholder would reach far past the
// one process the test means. Signal 0 delivers nothing and only asks whether pid lives, but a misread pid reaches
// kill the same way, so every pid read from a file goes through here (#fk3108s).
func signalReadPid(pid int, signal syscall.Signal) error {
	if pid <= 1 {
		return fmt.Errorf("signalling %d: %w", pid, errorUnsignallablePid)
	}
	return syscall.Kill(pid, signal)
}

// gone reports whether a process has ended, waiting a few seconds for it to: a zombie has ended, since it runs nothing
// and waits only for its new parent to reap it, which a loaded box held past 5 seconds (#z5b7v6n, Sun2 at load 19).
// A pid at or below 1 is never gone, since no one process of the test's is there to have ended.
func gone(pid int) bool {
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		signalError := signalReadPid(pid, 0)
		if errors.Is(signalError, errorUnsignallablePid) {
			return false
		}
		if errors.Is(signalError, syscall.ESRCH) || isZombie(pid) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
	}
}

// A pid read from a file at or below 1 is refused before any kill, so a report that came back as 0 or a negative
// number can never signal the test's process group or every process of the account, and gone reads it as no process
// that ended. The probe sends signal 0, which delivers nothing, so even with the refusal taken out it reaches no one.
func TestAPidAtOrBelowOneIsNeverSignalled(test *testing.T) {
	test.Parallel()
	for _, pid := range []int{1, 0, -1, -2} {
		if signalError := signalReadPid(pid, 0); !errors.Is(signalError, errorUnsignallablePid) {
			test.Errorf("signalling %d returned %v, want it refused before any kill", pid, signalError)
		}
		if gone(pid) {
			test.Errorf("%d reads as a process that ended", pid)
		}
	}
	if signalError := signalReadPid(os.Getpid(), 0); signalError != nil {
		test.Errorf("asking whether the test's own process lives returned %v, want it alive", signalError)
	}
}

// A process that exited and isn't reaped yet is a zombie, and gone; one still running is neither, so the bounded run's
// test can't take a running sleep for an ended one.
func TestAZombieIsGoneAndARunningProcessIsNot(test *testing.T) {
	test.Parallel()
	sleeper := exec.Command("sleep", "60")
	if startError := sleeper.Start(); startError != nil {
		test.Fatal(startError)
	}
	pid := sleeper.Process.Pid
	reaped := false
	test.Cleanup(func() {
		if !reaped {
			// Ignored: the sleep may have ended already, which the wait below reaps either way.
			_ = sleeper.Process.Kill()
			// Ignored: the sleep was killed, so its wait's error is that kill.
			_ = sleeper.Wait()
		}
	})
	if isZombie(pid) {
		test.Fatalf("a running sleep, %d, reads as a zombie", pid)
	}
	if killError := sleeper.Process.Signal(syscall.SIGKILL); killError != nil {
		test.Fatal(killError)
	}
	// Not waited for, so it stays a zombie of this test's own until the cleanup reaps it.
	for deadline := time.Now().Add(5 * time.Second); !isZombie(pid); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			test.Fatalf("the killed sleep %d never read as a zombie", pid)
		}
	}
	if !gone(pid) {
		test.Errorf("the killed, unreaped sleep %d isn't gone", pid)
	}
	// Ignored: the sleep was killed, so its wait's error is that kill.
	_ = sleeper.Wait()
	reaped = true
}
