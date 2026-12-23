package main

import (
	"os/exec"
	"slices"
	"testing"
	"time"
)

// The process table says a child that runs isn't gone, and that it is once it has exited, before it is reaped, or when
// another process has its id.
func TestTheProcessTableTellsAGoneProcessFromARunningOne(test *testing.T) {
	test.Parallel()
	child := exec.Command("cat")
	input, pipeError := child.StdinPipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	if startError := child.Start(); startError != nil {
		test.Fatal(startError)
	}
	test.Cleanup(func() {
		// Ignored: the wait only reaps the child, which ends once its input is closed below or by this process's end.
		_ = child.Wait()
	})
	processes, listError := accountProcesses()
	index := slices.IndexFunc(processes, func(process accountProcess) bool { return process.id == child.Process.Pid })
	if listError == nil && index >= 0 {
		running := processes[index]
		if tableSaysEnded(running) {
			test.Error("a running process reads as gone")
		}
		earlier := accountProcess{id: running.id, started: running.started.Add(-time.Hour)}
		if !tableSaysEnded(earlier) {
			test.Error("a process whose id another has now reads as running")
		}
	}
	if closeError := input.Close(); closeError != nil {
		test.Fatal(closeError)
	}
	if listError != nil || index < 0 {
		test.Fatalf("the child isn't among the %d processes read (%v)", len(processes), listError)
	}
	// A readiness wait: cat ends in microseconds once its input closes, and the bound is only for one that never does.
	for deadline := time.Now().Add(time.Minute); !tableSaysEnded(processes[index]); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			test.Fatal("an exited process still reads as running")
		}
	}
}
