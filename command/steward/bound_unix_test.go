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

// besideVariable makes this test binary a bounded command run beside another (besideCommand): it names the file on its
// output, writes its pid, its process group and the two directories its TestMain made to the file named, waits for
// that name with `.go` after it, and ends with besideCodeVariable's code.
const besideVariable = "COHERE_DEV_BOUNDED_BESIDE"

// besideCodeVariable is the code a command besideVariable makes exits with once it is let go.
const besideCodeVariable = "COHERE_DEV_BOUNDED_BESIDE_CODE"

// besideCommand runs this test binary as the command besideVariable asks for, when it names a file, and says whether
// it did, so the test that started it returns at once. It waits at most a minute to be let go, then exits 2. An exit
// runs none of TestMain's removals, and a command stopped at its deadline reaches none, so it says the pool home and
// the toolchain directory its TestMain made, and the test that started it removes them (besideReport).
func besideCommand(test *testing.T) bool {
	report := os.Getenv(besideVariable)
	if report == "" {
		return false
	}
	group, groupError := syscall.Getpgid(0)
	if groupError != nil {
		test.Fatal(groupError)
	}
	if _, printError := fmt.Println("bounded beside " + report); printError != nil {
		test.Fatal(printError)
	}
	// Written whole under another name and renamed, so the test never reads half of it.
	said := fmt.Appendf(nil, "%d %d\n%s\n%s\n", os.Getpid(), group, os.Getenv(homeVariable),
		os.Getenv(swiftPathVariable))
	if writeError := os.WriteFile(report+".writing", said, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if renameError := os.Rename(report+".writing", report); renameError != nil {
		test.Fatal(renameError)
	}
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(10 * time.Millisecond) {
		if _, statError := os.Stat(report + ".go"); statError == nil {
			break
		}
		if time.Now().After(deadline) {
			os.Exit(2)
		}
	}
	if code, parseError := strconv.Atoi(os.Getenv(besideCodeVariable)); parseError == nil && code != 0 {
		os.Exit(code)
	}
	return true
}

// besideEnd is how a run runBeside started ended: its run's error and what its command wrote on its output.
type besideEnd struct {
	runError error
	output   string
}

// runBeside runs this test binary as the command besideVariable asks for, writing its report to report, through a
// bound's run with a margin of 8 and deadline, from a goroutine of its own, and returns the channel its end arrives
// on. It makes the command as runAttached makes a bounded one, in a group of its own with no input, but writes its
// output to a buffer of its own, and hands the run a discarded stream for what it says of the group: runAttached
// shows the package-wide streams first, which two runs at once flush together, and we run one attached
// command at a time.
func runBeside(test *testing.T, deadline time.Duration, report string, code int) <-chan besideEnd {
	test.Helper()
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	limit := &bound{margin: 8, marginGiven: true, deadline: deadline, until: time.Now().Add(deadline)}
	command := exec.Command(executable, "-test.run=^"+test.Name()+"$")
	command.Dir = filepath.Dir(report)
	command.Env = append(os.Environ(), besideVariable+"="+report, besideCodeVariable+"="+strconv.Itoa(code))
	output := &strings.Builder{}
	command.Stdout, command.Stderr = output, output
	command.SysProcAttr = ownGroup()
	ended := make(chan besideEnd, 1)
	go func() {
		runError := limit.run(filepath.Base(report), command, nil, discarded())
		ended <- besideEnd{runError: runError, output: output.String()}
	}()
	return ended
}

// exitedWithCode says whether a run's error is its command's exit with code.
func exitedWithCode(runError error, code int) bool {
	var exited *exec.ExitError
	return errors.As(runError, &exited) && exited.ExitCode() == code
}

// besideReport waits up to a minute for the pid and group a command besideVariable made writes to report, failing
// the test without them, and removes the directories the command's TestMain made once the test ends.
func besideReport(test *testing.T, report string) (int, int) {
	test.Helper()
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(10 * time.Millisecond) {
		said, readError := os.ReadFile(report)
		if readError == nil {
			lines := strings.Split(strings.TrimSuffix(string(said), "\n"), "\n")
			fields := strings.Fields(lines[0])
			if len(lines) != 3 || len(fields) != 2 || lines[1] == "" || lines[2] == "" {
				test.Fatalf("%s says %q, want a pid and a group, then two directories", report, said)
			}
			// A command that ended by returning removed them itself, so one already gone is removed.
			test.Cleanup(func() {
				if removeError := os.RemoveAll(lines[1]); removeError != nil {
					test.Error(removeError)
				}
				if removeError := os.Remove(lines[2]); removeError != nil && !errors.Is(removeError, os.ErrNotExist) {
					test.Error(removeError)
				}
			})
			pid, pidError := strconv.Atoi(fields[0])
			group, groupError := strconv.Atoi(fields[1])
			if pidError != nil || groupError != nil {
				test.Fatalf("%s says %q, want a pid and a group", report, said)
			}
			return pid, group
		}
		if time.Now().After(deadline) {
			test.Fatalf("waited a minute for the bounded command to write %s", report)
		}
	}
}

// letGo lets the command besideVariable made with report end.
func letGo(test *testing.T, report string) {
	test.Helper()
	if writeError := os.WriteFile(report+".go", nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}

// Two bounded runs at once each lead a group of their own and end with their own command's code and output: each run's
// wait and watchdog belong to its own command, so neither takes the other's exit for its own. Both commands have
// started before either is let go, so both runs wait and watch at once.
func TestTwoBoundedRunsAtOnceKeepTheirOwnCommandsCodeAndOutput(test *testing.T) {
	test.Parallel()
	if besideCommand(test) {
		return
	}
	directory := test.TempDir()
	codes := []int{3, 5}
	reports := []string{filepath.Join(directory, "first"), filepath.Join(directory, "second")}
	ended := []<-chan besideEnd{}
	for index, code := range codes {
		ended = append(ended, runBeside(test, time.Minute, reports[index], code))
	}
	// Let go even when a report never came, so no run outlives the test.
	test.Cleanup(func() {
		for _, report := range reports {
			// Ignored: a file the test wrote already, or one a failed test can't write, changes nothing now.
			_ = os.WriteFile(report+".go", nil, 0o644)
		}
	})
	groups := []int{}
	for _, report := range reports {
		pid, group := besideReport(test, report)
		if pid != group {
			test.Errorf("the command writing %s is pid %d in group %d, want one leading its own group", report, pid,
				group)
		}
		groups = append(groups, group)
	}
	if groups[0] == groups[1] {
		test.Errorf("both bounded commands ran in group %d, want one each", groups[0])
	}
	for index, report := range reports {
		letGo(test, report)
		end := <-ended[index]
		if !exitedWithCode(end.runError, codes[index]) {
			test.Errorf("the bounded run of %s ended %v, want its own command's exit %d", report, end.runError,
				codes[index])
		}
		if !strings.Contains(end.output, "bounded beside "+report+"\n") ||
			strings.Contains(end.output, "bounded beside "+reports[1-index]+"\n") {
			test.Errorf("the bounded run of %s wrote %q, want its own command's output alone", report, end.output)
		}
	}
}

// A bounded run's deadline stops its own group alone: a run that passes its deadline beside another ends with its
// deadline passed and its command gone, while the run beside it, started first and waiting the whole time, keeps its
// command running and ends with its own code and output once let go.
func TestABoundedRunsDeadlineStopsOnlyItsOwnGroupBesideAnotherRun(test *testing.T) {
	test.Parallel()
	if besideCommand(test) {
		return
	}
	directory := test.TempDir()
	waiting, stopped := filepath.Join(directory, "waiting"), filepath.Join(directory, "stopped")
	test.Cleanup(func() {
		for _, report := range []string{waiting, stopped} {
			// Ignored: a file the test wrote already, or one a failed test can't write, changes nothing now.
			_ = os.WriteFile(report+".go", nil, 0o644)
		}
	})
	waited := runBeside(test, time.Minute, waiting, 7)
	waitingPid, _ := besideReport(test, waiting)
	// Never let go, so only its deadline ends it, and the run always lasts it: long enough for its command to start and
	// write its report first on a busy machine.
	ended := runBeside(test, 5*time.Second, stopped, 0)
	stoppedPid, _ := besideReport(test, stopped)
	var passed *deadlinePassed
	if end := <-ended; !errors.As(end.runError, &passed) {
		test.Errorf("the run past its deadline ended %v, want its deadline passed", end.runError)
	}
	if !gone(stoppedPid) {
		test.Errorf("the command of the run past its deadline, %d, outlived it", stoppedPid)
	}
	// The pid is the one the command reported, read from its file, so it goes through signalReadPid.
	if signalError := signalReadPid(waitingPid, 0); signalError != nil {
		test.Errorf("the command of the run beside it, %d, didn't outlive the other's deadline: %v", waitingPid,
			signalError)
	}
	letGo(test, waiting)
	if end := <-waited; !exitedWithCode(end.runError, 7) || !strings.Contains(end.output, "bounded beside "+waiting) ||
		strings.Contains(end.output, stopped) {
		test.Errorf("the run beside the deadline ended %v writing %q, want its own command's exit 7 and output alone",
			end.runError, end.output)
	}
}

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
	writeExecutableFixture(test, standIn, script)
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

// gone reports whether a process has ended, waiting up to half a minute for it to: a zombie has ended, since it runs
// nothing and waits only for its new parent to reap it, which a loaded box held past 5 seconds (#z5b7v6n, Sun2 at load
// 19). The processes asked about end by themselves after a minute, so a longer wait would take one that was never
// stopped for one that was.
// A pid at or below 1 is never gone, since no one process of the test's is there to have ended.
func gone(pid int) bool {
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(20 * time.Millisecond) {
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
	for deadline := time.Now().Add(time.Minute); !isZombie(pid); time.Sleep(10 * time.Millisecond) {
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

// The backstop's headroom over the account's count never falls below backstopFactor times backstopLeastMargin, so a
// run with a small margin isn't refused its forks by other members' processes before its watchdog acts (#gv5baxa),
// and a run with a larger margin keeps backstopFactor times its own.
func TestTheBackstopLeavesAtLeastItsLeastHeadroomOverTheAccount(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		count, margin, want int
	}{
		{900, 32, 900 + backstopFactor*backstopLeastMargin},
		{900, backstopLeastMargin, 900 + backstopFactor*backstopLeastMargin},
		{900, 512, 900 + backstopFactor*512},
	} {
		if got := backstopFor(row.count, row.margin); got != row.want {
			test.Errorf("the backstop for %d processes and a margin of %d is %d, want %d", row.count, row.margin, got,
				row.want)
		}
	}
	// The spawner's ceiling stays under the least headroom, so a run whose watchdog fails starts every sleep it asks
	// for and is read as unbounded, rather than refused by the backstop first.
	if spawnerCeiling >= backstopFactor*backstopLeastMargin {
		test.Errorf("the spawner's ceiling of %d reaches the backstop's least headroom of %d", spawnerCeiling,
			backstopFactor*backstopLeastMargin)
	}
}
