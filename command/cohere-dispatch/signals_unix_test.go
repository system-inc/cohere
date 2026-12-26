//go:build darwin || linux

package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/executable_file"
)

// longestWait is how long a test waits for something that comes in well under a second unless it is broken.
const longestWait = time.Minute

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
	if writeError := executable_file.Write(path, []byte("#!/bin/sh\n"+says+"\n"), 0o755); writeError != nil {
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

// waitForStart waits until a file is at started, which a stand-in writes once it runs. It fails as soon as the program
// that should have started it, called what, has ended without that, with how it ended and what it said.
func waitForStart(test *testing.T, started string, ended <-chan error, what string, said func() string) {
	test.Helper()
	isThere := func() bool {
		_, statError := os.Stat(started)
		return statError == nil
	}
	deadline := time.After(longestWait)
	look := time.NewTicker(5 * time.Millisecond)
	defer look.Stop()
	for !isThere() {
		select {
		case waitError := <-ended:
			test.Fatalf("%s ended by itself (%v), its cohere started: %t. It said:\n%s", what, waitError, isThere(),
				said())
		case <-deadline:
			test.Fatalf("%s still runs after %v and hasn't started its cohere. It said:\n%s", what, longestWait, said())
		case <-look.C:
		}
	}
}

// endOf waits for command, which has started, and hands over how it ended.
func endOf(command *exec.Cmd) <-chan error {
	ended := make(chan error, 1)
	go func() { ended <- command.Wait() }()
	return ended
}

// endWithin is how a program ended, and fails when it hasn't in longestWait, saying it is what that was waited for.
func endWithin(test *testing.T, ended <-chan error, what string) error {
	test.Helper()
	select {
	case waitError := <-ended:
		return waitError
	case <-time.After(longestWait):
		test.Fatalf("%s hasn't ended in %v", what, longestWait)
		return nil
	}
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
			command := dispatched(cohere, dispatcher)
			if startError := command.Start(); startError != nil {
				test.Fatal(startError)
			}
			requireDiedOf(test, endWithin(test, endOf(command), "the dispatcher, its cohere dead"), ends)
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
			// A file, so it can be read while the dispatcher may still be writing to it.
			output, createError := os.Create(filepath.Join(test.TempDir(), "output"))
			if createError != nil {
				test.Fatal(createError)
			}
			defer output.Close() // Ignored: read by its name, and nothing written here is kept.
			command.Stdout, command.Stderr = output, output
			if startError := command.Start(); startError != nil {
				test.Fatal(startError)
			}
			ended := endOf(command)
			waitForStart(test, started, ended, "the dispatcher", func() string {
				text, readError := os.ReadFile(output.Name())
				if readError != nil {
					return readError.Error()
				}
				return string(text)
			})
			if signalError := command.Process.Signal(ends); signalError != nil {
				test.Fatal(signalError)
			}
			requireDiedOf(test, endWithin(test, ended, "the dispatcher, sent a signal"), ends)
		})
	}
}

// cohere stops when the dispatcher is stopped alone, though no signal reaches it. The run is held where it writes more
// than a pipe holds, right after it has listed the project, and its first byte says it is there. Nothing but the test
// ends that wait, so the test's own wait for the cohere it started (earlyReturnCommand) fails if one is left.
func TestCohereStopsWhenTheDispatcherIsStoppedAlone(test *testing.T) {
	test.Parallel()
	takeSignalsAgain(test)
	dispatcher, cohere := buildDispatcherAndCohere(test)
	root := writeEarlyReturnProject(test, map[string]string{"Clean.ts": "export const clean = 1;\n"})
	path := filepath.Join(test.TempDir(), "hold")
	if makeError := syscall.Mkfifo(path, 0o600); makeError != nil {
		test.Fatal(makeError)
	}
	// Opened to read and write, so neither this open nor cohere's waits for the other.
	hold, openError := os.OpenFile(path, os.O_RDWR, 0)
	if openError != nil {
		test.Fatal(openError)
	}
	// Registered before the held run's own cleanup, so it lets go only once that has seen cohere end.
	test.Cleanup(func() { _ = hold.Close() }) // Ignored: a pipe of the test's own.
	held := earlyReturnCommand(test, dispatcher, cohere, root, "--no-fix")
	held.Env = append(held.Env, "COHERE_TEST_CREATE_AFTER_DISCOVERY="+path,
		"COHERE_TEST_CREATE_AFTER_DISCOVERY_TEXT="+strings.Repeat("held\n", 20000))
	if startError := held.Start(); startError != nil {
		test.Fatal(startError)
	}
	ended := endOf(held)
	arrived := make(chan error, 1)
	go func() {
		_, readError := io.ReadFull(hold, make([]byte, 1))
		arrived <- readError
	}()
	select {
	case readError := <-arrived:
		if readError != nil {
			test.Fatal(readError)
		}
	case waitError := <-ended:
		test.Fatalf("the run ended before it reached its hold (%v), so nothing was there to stop", waitError)
	case <-time.After(longestWait):
		test.Fatalf("the run hasn't reached its hold in %v", longestWait)
	}
	if signalError := held.Process.Signal(syscall.SIGTERM); signalError != nil {
		test.Fatal(signalError)
	}
	requireDiedOf(test, endWithin(test, ended, "the dispatcher, sent a signal"), syscall.SIGTERM)
}

// Ctrl-C at a terminal stops a script that is running the dispatcher: the line after it never runs. The key is typed at
// a terminal of the test's own, and the terminal does the rest, as it does for a person. The shell is bash, which goes
// on after a program that took the interrupt and exited by itself, where a simpler shell stops either way.
//
// It skips where the machine refuses a terminal, or a program started in one, as a sandbox may.
func TestCtrlCStopsTheScriptAroundTheDispatcher(test *testing.T) {
	test.Parallel()
	takeSignalsAgain(test)
	terminal, line, openError := openTerminal()
	if openError != nil {
		test.Skipf("this machine opens no terminal for a test: %v", openError)
	}
	defer terminal.Close() // Ignored: the test's own end, read to the script's end below.
	started := filepath.Join(test.TempDir(), "started")
	script := dispatched(standInThatWaits(test, started), "bash", "-c", `"$0"; echo "the script went on"`,
		buildBinary(test, "."))
	script.Stdin, script.Stdout, script.Stderr = line, line, line
	script.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	startError := script.Start()
	_ = line.Close() // Ignored: the script has its own copy, and this one would keep the terminal open past it.
	if errors.Is(startError, fs.ErrPermission) {
		test.Skipf("this machine starts no program in a terminal of a test's own: %v", startError)
	}
	if startError != nil {
		test.Fatal(startError)
	}
	ended := endOf(script)
	said := make(chan string, 1)
	go func() {
		// Ignored: a terminal whose last program has gone reads as an error on Linux and as its end on macOS.
		output, _ := io.ReadAll(terminal)
		said <- string(output)
	}()
	waitForStart(test, started, ended, "the script", func() string {
		select {
		case output := <-said:
			return output
		case <-time.After(time.Second):
			return "nothing that can be read yet, since something still holds its terminal"
		}
	})
	if _, writeError := terminal.Write([]byte{3}); writeError != nil {
		test.Fatal(writeError)
	}
	waitError := endWithin(test, ended, "the script, ctrl-C typed at it")
	select {
	case output := <-said:
		if strings.Contains(output, "the script went on") {
			test.Errorf("the script went on after ctrl-C (%v):\n%s", waitError, output)
		}
	case <-time.After(longestWait):
		test.Fatalf("something still holds the terminal %v after the script ended", longestWait)
	}
	requireDiedOf(test, waitError, syscall.SIGINT)
}
