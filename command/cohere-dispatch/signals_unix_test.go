//go:build darwin || linux

package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// signalsThatEndARun is each signal a run is stopped with: ctrl-C, a program's request to end, and the terminal
// closing.
var signalsThatEndARun = map[string]syscall.Signal{
	"INT":  syscall.SIGINT,
	"TERM": syscall.SIGTERM,
	"HUP":  syscall.SIGHUP,
}

// takeSignalsAgain has the processes this test starts take the signals above as any program does. A shell that runs the
// tests in the background has them ignore ctrl-C, and a process hands what it ignores to its children. It hands them
// the default for a signal it listens for.
func takeSignalsAgain(test *testing.T) {
	test.Helper()
	heard := make(chan os.Signal, 1)
	for _, ends := range signalsThatEndARun {
		if signal.Ignored(ends) {
			signal.Notify(heard, ends)
		}
	}
	test.Cleanup(func() { signal.Stop(heard) })
}

// standIn writes a program that stands in for cohere, a shell script saying says, and returns its path.
func standIn(test *testing.T, says string) string {
	test.Helper()
	path := filepath.Join(test.TempDir(), "cohere")
	if writeError := os.WriteFile(path, []byte("#!/bin/sh\n"+says+"\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	return path
}

// standInThatWaits is a stand-in that writes a file at started once it runs and ends when its standard input does.
func standInThatWaits(test *testing.T, started string) string {
	test.Helper()
	return standIn(test, ": > '"+started+"'\nexec cat")
}

// dispatched is program with an environment that has the dispatcher run cohere and return early.
func dispatched(cohere string, program string, arguments ...string) *exec.Cmd {
	command := exec.Command(program, arguments...)
	command.Env = append(os.Environ(), "COHERE_BINARY="+cohere, "CI=", "COHERE_WAIT=")
	return command
}

// waitFor waits until a file is at path, which a stand-in writes once it runs.
func waitFor(test *testing.T, path string) {
	test.Helper()
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if _, statError := os.Stat(path); statError == nil {
			return
		}
	}
	test.Fatalf("nothing wrote %s in 30 s, so the program never ran", path)
}

// requireDiedOf fails unless the process that ended with waitError died of want.
func requireDiedOf(test *testing.T, waitError error, want syscall.Signal) {
	test.Helper()
	var exitError *exec.ExitError
	if !errors.As(waitError, &exitError) {
		test.Fatalf("ended with %v, want it dead of %v", waitError, want)
	}
	if status, isWait := exitError.Sys().(syscall.WaitStatus); !isWait || !status.Signaled() ||
		status.Signal() != want {
		test.Errorf("ended with %v, want it dead of %v", exitError, want)
	}
}

// The dispatcher dies of the signal it is sent, and of the one that ended cohere alone, so whoever started it is told
// what it would be told of cohere itself (#f9qvst3).
func TestTheDispatcherDiesOfTheSignalThatStopsTheRun(test *testing.T) {
	test.Parallel()
	takeSignalsAgain(test)
	dispatcher := buildBinary(test, ".")
	for name, ends := range signalsThatEndARun {
		test.Run("cohere dies of "+name, func(test *testing.T) {
			test.Parallel()
			// The stand-in ends itself: $$ is a shell's own pid.
			cohere := standIn(test, "kill -s "+name+" $$\nsleep 5")
			requireDiedOf(test, dispatched(cohere, dispatcher).Run(), ends)
		})
		test.Run("the dispatcher is sent "+name, func(test *testing.T) {
			test.Parallel()
			started := filepath.Join(test.TempDir(), "started")
			command := dispatched(standInThatWaits(test, started), dispatcher)
			input, pipeError := command.StdinPipe()
			if pipeError != nil {
				test.Fatal(pipeError)
			}
			test.Cleanup(func() { _ = input.Close() }) // Ignored: never written, and closed to end the stand-in.
			if startError := command.Start(); startError != nil {
				test.Fatal(startError)
			}
			waitFor(test, started)
			if signalError := command.Process.Signal(ends); signalError != nil {
				test.Fatal(signalError)
			}
			requireDiedOf(test, command.Wait(), ends)
		})
	}
}

// cohere stops when the dispatcher is stopped alone, though no signal reaches it. The table's lock holds the run open
// throughout, and the test's own wait for the cohere it started (earlyReturnCommand) fails if that one is still there.
func TestCohereStopsWhenTheDispatcherIsStoppedAlone(test *testing.T) {
	test.Parallel()
	dispatcher, cohere := buildDispatcherAndCohere(test)
	root := writeEarlyReturnProject(
		test,
		map[string]string{"Clean.ts": "export const clean = 1;\n", ".gitignore": ".cache/\n"},
	)
	first := earlyReturnCommand(test, dispatcher, cohere, root, "--no-fix")
	if output, runError := first.CombinedOutput(); runError != nil {
		test.Fatalf("the first run failed: %v\n%s", runError, output)
	}
	lock, openError := os.OpenFile(filepath.Join(root, ".cache", "cohere", "table.lock"), os.O_RDWR, 0)
	if openError != nil {
		test.Fatal(openError)
	}
	// Registered before the held run's own cleanup, so it lets go only once that has seen cohere end.
	test.Cleanup(func() { _ = lock.Close() }) // Ignored: a lock file only locked, never written.
	if lockError := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); lockError != nil {
		test.Fatal(lockError)
	}
	held := earlyReturnCommand(test, dispatcher, cohere, root, "--no-fix")
	if startError := held.Start(); startError != nil {
		test.Fatal(startError)
	}
	ended := make(chan error, 1)
	go func() { ended <- held.Wait() }()
	select {
	case waitError := <-ended:
		test.Fatalf("the run ended with the table's lock held (%v), so nothing was there to stop", waitError)
	case <-time.After(1500 * time.Millisecond):
	}
	if signalError := held.Process.Signal(syscall.SIGTERM); signalError != nil {
		test.Fatal(signalError)
	}
	requireDiedOf(test, <-ended, syscall.SIGTERM)
}

// Ctrl-C at a terminal stops a script that is running the dispatcher: the line after it never runs. The key is typed at
// a terminal of the test's own, and the terminal does the rest, as it does for a person. The shell is bash, which goes
// on after a program that took the interrupt and exited by itself, where a simpler shell stops either way.
func TestCtrlCStopsTheScriptAroundTheDispatcher(test *testing.T) {
	test.Parallel()
	takeSignalsAgain(test)
	terminal, line, openError := openTerminal()
	if openError != nil {
		test.Skipf("no terminal can be opened here, as in a sandbox that refuses one: %v", openError)
	}
	defer terminal.Close() // Ignored: the test's own end, read to the script's end below.
	started := filepath.Join(test.TempDir(), "started")
	script := dispatched(standInThatWaits(test, started), "bash", "-c", `"$0"; echo "the script went on"`,
		buildBinary(test, "."))
	script.Stdin, script.Stdout, script.Stderr = line, line, line
	script.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	startError := script.Start()
	_ = line.Close() // Ignored: the script has its own copy, and this one would keep the terminal open past it.
	if startError != nil {
		test.Fatal(startError)
	}
	said := make(chan string, 1)
	go func() {
		// Ignored: a terminal whose last program has gone reads as an error on Linux and as its end on macOS.
		output, _ := io.ReadAll(terminal)
		said <- string(output)
	}()
	waitFor(test, started)
	if _, writeError := terminal.Write([]byte{3}); writeError != nil {
		test.Fatal(writeError)
	}
	waitError := script.Wait()
	if output := <-said; strings.Contains(output, "the script went on") {
		test.Errorf("the script went on after ctrl-C (%v):\n%s", waitError, output)
	}
	requireDiedOf(test, waitError, syscall.SIGINT)
}
