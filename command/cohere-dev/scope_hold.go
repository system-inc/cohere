package main

import (
	"fmt"
	"io"
	"os"
	"time"
)

// scopeHold is what cohere-dev keeps of a scoped command's run (bound_scope.go): the keeper's pipe, which holds the
// scope open until closed, and the report of the scope's cgroup, which scopeScript writes.
type scopeHold struct {
	// keeper is the pipe's write end, which cohere-dev holds; the keeper reads its other end.
	keeper *os.File
	// report is where cohere-dev reads the scope's cgroup, as /proc/self/cgroup reads inside it.
	report *os.File
	// given are the ends the command takes as its descriptors 3 and 4, closed here once it has started.
	given []*os.File
	// reported carries the report, read whole when scopeScript closes its end.
	reported chan string
}

// holdScope makes a scoped command's pipes. The command takes hold.given as its extra files.
func holdScope() (*scopeHold, error) {
	keeperRead, keeperWrite, keeperError := os.Pipe()
	if keeperError != nil {
		return nil, keeperError
	}
	reportRead, reportWrite, reportError := os.Pipe()
	if reportError != nil {
		closeAll(keeperRead, keeperWrite)
		return nil, reportError
	}
	return &scopeHold{
		keeper:   keeperWrite,
		report:   reportRead,
		given:    []*os.File{keeperRead, reportWrite},
		reported: make(chan string, 1),
	}, nil
}

// started closes the command's ends in this process, once the command holds its own, and reads the report.
func (hold *scopeHold) started() {
	closeAll(hold.given...)
	go func() {
		// Ignored: a report cut short reads as no cgroup, which release says.
		report, _ := io.ReadAll(hold.report)
		hold.reported <- string(report)
	}()
}

// abandoned closes every end, for a command that never started.
func (hold *scopeHold) abandoned() {
	closeAll(append(hold.given, hold.keeper, hold.report)...)
}

// release says what the kernel refused the run's scope at the margin, then closes the keeper's pipe, so the
// keeper ends and the scope with it. It is called once the run's group is stopped.
func (hold *scopeHold) release(margin int, say io.Writer) {
	defer closeAll(hold.keeper, hold.report)
	report := ""
	select {
	case report = <-hold.reported:
	case <-time.After(boundedGrace):
	}
	if line := kernelRefusals(cgroupRoot, report, margin); line != "" {
		// Ignored: the line goes to this run's own errors, and a run that can't say it has nowhere else to say it.
		_, _ = fmt.Fprintln(say, line)
	}
}

// closeAll closes files whose close can't fail in a way that matters: pipe ends, after their reader or writer is
// done.
func closeAll(files ...*os.File) {
	for _, file := range files {
		// Ignored: a pipe end closes or was already closed, and either way nothing more goes through it.
		_ = file.Close()
	}
}
