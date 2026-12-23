package executable_file

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

// The race is between the writers' opens and anyone's forks, so the test is many of both at once: each writer forks
// too, to run what it wrote, and the forkers fork without pause. Enough of each to meet the race on Linux nearly every
// run with the lock taken out, few enough that the test takes a few seconds.
const (
	writerCount   = 8
	runsPerWriter = 32
	forkerCount   = 4
)

// script is what every writer writes and runs: a script that only succeeds, so any failure is the run's own.
const script = "#!/bin/sh\nexit 0\n"

// Programs written by Write and by WriteTemporary, each started as soon as it is written, all run while other
// goroutines start processes without pause. With the lock taken out of either, a start on Linux fails with `text file
// busy`. macOS refuses nothing, so there this passes either way.
func TestAProgramWrittenWhileOthersForkRunsAtOnce(test *testing.T) {
	test.Parallel()
	if _, statError := os.Stat("/bin/sh"); statError != nil {
		test.Skipf("the programs this writes and runs are /bin/sh scripts, and there is no /bin/sh here: %v", statError)
	}
	truePath, lookPathError := exec.LookPath("true")
	if lookPathError != nil {
		test.Skipf("the forks beside the writes run true, and there is none on PATH: %v", lookPathError)
	}
	for _, way := range []struct {
		name  string
		write func(directory string, name string) (string, error)
	}{
		{name: "Write", write: func(directory string, name string) (string, error) {
			path := filepath.Join(directory, name)
			return path, Write(path, []byte(script), 0o755)
		}},
		{name: "WriteTemporary", write: func(directory string, name string) (string, error) {
			return WriteTemporary(directory, name+".partial-*", []byte(script))
		}},
	} {
		test.Run(way.name, func(test *testing.T) {
			test.Parallel()
			runBesideForks(test, truePath, way.write)
		})
	}
}

// runBesideForks has every writer write programs with write and run each at once, while the forkers run truePath, and
// fails test for each that couldn't be written or run.
func runBesideForks(test *testing.T, truePath string, write func(directory string, name string) (string, error)) {
	test.Helper()
	directory := test.TempDir()
	stop := make(chan struct{})
	var forkers sync.WaitGroup
	for range forkerCount {
		forkers.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				// Ignored: the fork is what this goroutine is for, and whether true ran says nothing of the writes.
				_ = exec.Command(truePath).Run()
			}
		})
	}
	failures := make(chan error, writerCount*runsPerWriter)
	var writers sync.WaitGroup
	for writer := range writerCount {
		writers.Go(func() {
			for run := range runsPerWriter {
				path, writeError := write(directory, fmt.Sprintf("program-%d-%d", writer, run))
				if writeError != nil {
					failures <- fmt.Errorf("writing program %d of writer %d: %w", run, writer, writeError)
					continue
				}
				if runError := exec.Command(path).Run(); runError != nil {
					failures <- fmt.Errorf("running %s as soon as it was written: %w", path, runError)
				}
			}
		})
	}
	writers.Wait()
	close(stop)
	forkers.Wait()
	close(failures)
	for failure := range failures {
		test.Error(failure)
	}
}
