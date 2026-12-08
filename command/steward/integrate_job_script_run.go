package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// runIntegrateJobScript runs script with bash, or the stand-in integrateJobShellVariable names, handed arguments, in
// directory, in environment, and returns everything it printed and how it ended. environment is the integrate job's
// own, or the tests' (withTestsSwiftToolchain): as a box's gap would, the script sets its own Go and leaves the
// account's unread.
//
// The script runs in a process group of its own, and what it leaves running in that group when it ends is stopped
// before this returns (stopLeftInGroup), saying on errorStream what it couldn't stop: the tests' stage stops waiting
// at its first red and exits, leaving the jobs it stopped still running (#1j7qd09, lever 3), and nothing of them may
// outlive the step, since the tree they read is given back its modes right after.
func runIntegrateJobScript(directory string, script string, arguments []string, environment []string,
	errorStream *bufio.Writer) ([]byte, error) {
	return runIntegrateJobScriptHanding(directory, script, arguments, environment, nil, errorStream)
}

// runIntegrateJobScriptHanding is runIntegrateJobScript handing the script handed after its standard streams, the
// first at descriptor 3: the tests' script is handed the runner's go-test verb's end so (goTestHanded), and every
// other script nothing.
func runIntegrateJobScriptHanding(directory string, script string, arguments []string, environment []string,
	handed []*os.File, errorStream *bufio.Writer) ([]byte, error) {
	shell := "bash"
	if standIn := os.Getenv(integrateJobShellVariable); standIn != "" {
		shell = standIn
	}
	command := exec.Command(shell, append([]string{"-s", "--"}, arguments...)...)
	command.Dir, command.Stdin, command.Env = directory, strings.NewReader(script), environment
	command.ExtraFiles = handed
	command.SysProcAttr = ownGroup()
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	if startError := command.Start(); startError != nil {
		return nil, startError
	}
	// A group of its own takes its leader's pid as its id, read from the process Start returned, never from anything
	// a refused start could leave at 0.
	group := command.Process.Pid
	waitError := command.Wait()
	stopLeftInGroup(group, errorStream)
	return output.Bytes(), waitError
}

// integrateJobLeftGrace is how long what a script left in its group has to end once asked, before it is killed.
const integrateJobLeftGrace = 10 * time.Second

// stopLeftInGroup stops what a script left running in its process group, group, once the script itself has ended:
// asked to end, then killed after integrateJobLeftGrace, then waited for until the group is empty or as long again. A
// signal the helpers refuse, for a group they won't signal, is said on errorStream, as is a group still running, and
// the group is left as it is.
func stopLeftInGroup(group int, errorStream *bufio.Writer) {
	if !groupAlive(group, errorStream) {
		return
	}
	stopped := func(signal syscall.Signal) bool {
		if signalError := signalGroup(group, signal); signalError != nil {
			fmt.Fprintf(errorStream, "steward: what the script left in its group wasn't stopped: %v\n",
				signalError)
			return true
		}
		for deadline := time.Now().Add(integrateJobLeftGrace); time.Now().Before(deadline); {
			if !groupAlive(group, errorStream) {
				return true
			}
			time.Sleep(100 * time.Millisecond)
		}
		return !groupAlive(group, errorStream)
	}
	if !stopped(syscall.SIGTERM) && !stopped(syscall.SIGKILL) {
		fmt.Fprintf(errorStream, "steward: what the script left in its group was still running %s after it was "+
			"killed\n", integrateJobLeftGrace)
	}
}
