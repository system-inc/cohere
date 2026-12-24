//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// returnEarly runs cohere as a child and exits with its exit code as soon as cohere writes it to
// the verdict descriptor, leaving the child to finish alone. See execute.
func returnEarly(binaryPath string, arguments []string) (int, error) {
	verdictReader, verdictWriter, pipeError := os.Pipe()
	if pipeError != nil {
		return 0, fmt.Errorf("opening the verdict pipe: %w", pipeError)
	}
	command := exec.Command(binaryPath, arguments...)
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	command.ExtraFiles = []*os.File{verdictWriter}
	command.Env = append(os.Environ(), verdictVariable+"=3")

	// No signal is taken here, so one that ends a program ends this one, and a script around it sees that and stops
	// too (#f9qvst3). cohere gets its own from the terminal. One sent to this process alone, or a kill, which nothing
	// could pass on, cohere learns of by the verdict pipe's other end closing: it watches that until it has answered,
	// and stops (#r246brh).
	//
	// cohere writes to the terminal itself, so what this process said first is delivered first.
	streams.Show(streams.Output)
	streams.Show(streams.Errors)
	if startError := command.Start(); startError != nil {
		return 0, fmt.Errorf("running %s: %w", binaryPath, startError)
	}
	// Ignored: this process's copy of the write end, never written. A close fails only on a descriptor already
	// closed, and then nothing here holds the pipe open either, which is all the read below needs.
	_ = verdictWriter.Close()

	verdict := make([]byte, 1)
	// Ignored: any failure to read a byte, its end included, is no verdict, and cohere's own exit status
	// below is the answer.
	if read, _ := verdictReader.Read(verdict); read == 1 {
		os.Exit(streams.Finish(int(verdict[0])))
	}
	// No verdict: cohere ended, or closed the descriptor, without answering. An exit that is not zero is
	// cohere's answer, read from its state below; any other failure leaves no state to read.
	if waitError := command.Wait(); waitError != nil {
		var exitError *exec.ExitError
		if !errors.As(waitError, &exitError) {
			return 0, fmt.Errorf("waiting for %s: %w", binaryPath, waitError)
		}
	}
	if status, isWait := command.ProcessState.Sys().(syscall.WaitStatus); isWait && status.Signaled() {
		dieOf(status.Signal())
	}
	os.Exit(streams.Finish(command.ProcessState.ExitCode()))
	return 0, nil
}

// dieOf ends this process with the signal that killed cohere, so the caller's shell reports it as it would have
// reported cohere's death under exec.
//
// The send returns before the signal is taken, and an exit right after it would win and hide it, so this waits, a
// second, which is far longer than the signal needs. One this process ignores never comes, and then it exits with the
// code a shell gives a program that died of the signal.
func dieOf(died syscall.Signal) {
	if self, findProcessError := os.FindProcess(os.Getpid()); findProcessError == nil {
		// Ignored: a signal this process can't send itself falls to the exit below.
		_ = self.Signal(died)
		time.Sleep(time.Second)
	}
	os.Exit(streams.Finish(128 + int(died)))
}
