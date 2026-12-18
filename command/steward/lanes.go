package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// Lanes (#q4a1a3z): a run testing many packages holds its tokens in lanes, one go test at a time per token, each over a
// small batch of the packages taken from one queue, so a token it borrowed goes back between two batches whenever
// anyone waits in line, never by stopping a go process.
//
// Go's -p and `GOMAXPROCS` are fixed when a process starts, so a run's share can only change between its go commands
// (tokenRun.step), and a run that is one go test over five hundred packages has no such moment: at an api landing on
// 2026-12-17 a commit verify waited 392 s for a token while submit's tests for lint_rules held their own and two
// borrowed, and its own tests then took 313 s. In lanes, a borrowed token's lane takes its next batch only while no one
// waits, so a waiter's longest wait for it is one batch of one lane, and the waiter first in line, a commit gate ahead
// of everyone, takes the token as the lane gives it back.
//
// The token the run took in line is its own lane, which runs until the queue is empty. Before each of its batches it
// borrows what the pool lets it (borrowTokens: all but one free token, none while anyone waits or a quiet window
// holds), each borrowed token a lane of its own, so a run that started on a busy pool widens once the pool goes idle.
// Every lane runs at one token's share, so the threads in use are the tokens' threads, as the pool holds them.
//
// Each batch's output is held until the batch ends and then written whole, so two lanes' lines never interleave, and
// the run's exit code is the highest any batch's go test exited with: go test exits 1 for a failed test or a package
// that doesn't build, as it would have over every package at once.

// laneBatchPackages is how many packages one lane's go test runs. A go test whose packages all replay cost about 1.6 s
// for 8 packages and 4 s for 32 at a load of 55 (Dec 17), most of it the command's own start, so a batch of 16 costs a
// few seconds when nothing reruns and bounds a waiter's wait to one batch of one lane, at one token's share, when
// something does.
const laneBatchPackages = 16

// laneTest runs one batch's go test in environment, a token's share, writing what go test prints to output and errors,
// and returns its exit code.
type laneTest func(environment []string, packages []string, output io.Writer, errors io.Writer) int

// runHandback is a borrowed token a run's lane gave back because someone waited: when, which token, and how many waited
// then. The run record holds each (run_record.go), so a commit gate's wait is read beside the handback that ended it.
type runHandback struct {
	At      time.Time `json:"at"`
	Token   int       `json:"token"`
	Waiting int       `json:"waiting"`
}

// testInLanes runs test over packages, in lanes when token is a run's own (tokenRun) and in one go test at token's
// share when it is a parent's or the whole box's, which no one else waits on. It returns the highest exit code any go
// test returned. Lines are written to the process's own output and errors.
func testInLanes(token *steppedToken, packages []string, test laneTest) int {
	// What the run said first is delivered first, since its go tests write to the terminal themselves.
	streams.Show(streams.Output)
	streams.Show(streams.Errors)
	if token.run == nil {
		return test(token.share(""), packages, os.Stdout, os.Stderr)
	}
	return (&lanes{
		run:    token.run,
		base:   os.Environ(),
		test:   test,
		queue:  batches(packages, laneBatchPackages),
		output: os.Stdout,
		errors: os.Stderr,
	}).drive()
}

// batches is packages cut, in their order, into runs of at most size.
func batches(packages []string, size int) [][]string {
	cut := [][]string{}
	for start := 0; start < len(packages); start += size {
		cut = append(cut, packages[start:min(start+size, len(packages))])
	}
	return cut
}

// lanes is one run's lanes over its queue of batches.
type lanes struct {
	run  *tokenRun
	base []string
	test laneTest
	// output and errors are where every batch's output is written whole, and the lanes' own lines.
	output, errors io.Writer

	// mutex guards the queue, the code, the run's record fields and every write.
	mutex sync.Mutex
	queue [][]string
	next  int
	code  int
	// borrowedLanes are the lanes running on borrowed tokens, which drive waits for before it returns.
	borrowedLanes sync.WaitGroup
	live          int
}

// drive runs the run's own lane, borrowing lanes before each of its batches, waits for every borrowed lane to give its
// token back, and returns the run's exit code.
func (lanes *lanes) drive() int {
	own := budgetEnvironment(lanes.base, lanes.run.shape)
	for {
		lanes.borrow()
		batch, found := lanes.take()
		if !found {
			break
		}
		lanes.runBatch(own, batch)
	}
	lanes.borrowedLanes.Wait()
	return lanes.code
}

// borrow takes what the pool lets the run borrow, a lane for each token, and says so.
func (lanes *lanes) borrow() {
	lanes.mutex.Lock()
	remaining := len(lanes.queue) - lanes.next
	lanes.mutex.Unlock()
	if remaining < 2 {
		// One batch left is the own lane's: a borrowed lane would have nothing to take.
		return
	}
	borrowed := borrowTokens(lanes.run.directory, lanes.run.shape, lanes.run.held.number, lanes.run.what,
		tokensLeftFree(lanes.run.commitGate, lanes.run.policy))
	if len(borrowed) == 0 {
		return
	}
	lanes.mutex.Lock()
	lanes.live += len(borrowed)
	lanes.run.mostTokens = max(lanes.run.mostTokens, 1+lanes.live)
	// Ignored: a line to the terminal that fails to write has nowhere else to go, and the lanes go on either way.
	_, _ = fmt.Fprintf(
		lanes.errors,
		"steward: the pool is idle, so %s borrows %s, a lane each of %d packages at a time on "+
			"%d threads\n",
		lanes.run.what,
		tokenNumbers(borrowed),
		lanes.run.shape.packages,
		lanes.run.shape.threads,
	)
	lanes.mutex.Unlock()
	for _, token := range borrowed {
		lanes.borrowedLanes.Go(func() { lanes.borrowedLane(token) })
	}
}

// borrowedLane runs batches on a borrowed token until the queue is empty or someone waits in line, then gives the
// token back. It looks at the line before every batch, so a waiter takes the token one batch after it joined.
func (lanes *lanes) borrowedLane(token *heldSlot) {
	environment := budgetEnvironment(lanes.base, lanes.run.shape)
	for {
		if lanes.handedBackFor(token) {
			return
		}
		batch, found := lanes.take()
		if !found {
			lanes.giveUp(token)
			return
		}
		lanes.runBatch(environment, batch)
	}
}

// handedBackFor gives token back, and says so, when more runs wait in line than there are free tokens, or a quiet
// window opened, and reports whether it did. A token another lane just gave back is the waiter's to take, so two lanes
// seeing one waiter give back one token between them: the look and the release are one step under the lanes' lock, so
// the second lane looks after the first released. A handback to someone waiting goes in the run's record.
func (lanes *lanes) handedBackFor(token *heldSlot) bool {
	lanes.mutex.Lock()
	defer lanes.mutex.Unlock()
	waiting := len(waiters(lanes.run.directory))
	quiet, _ := quietHolds(lanes.run.directory, time.Now())
	if waiting <= freeTokens(lanes.run.directory, lanes.run.shape.tokens) && !quiet {
		return false
	}
	token.release()
	lanes.live--
	if waiting > 0 {
		lanes.run.handedBack = append(lanes.run.handedBack, runHandback{At: time.Now(), Token: token.number,
			Waiting: waiting})
		// Ignored: a line to the terminal that fails to write has nowhere else to go, and the lanes go on either way.
		_, _ = fmt.Fprintf(lanes.errors, "steward: %d %s in line, so %s gives back borrowed token %d after its batch\n",
			waiting, plural(waiting, "run waits", "runs wait"), lanes.run.what, token.number)
		return true
	}
	// Ignored: a line to the terminal that fails to write has nowhere else to go, and the lanes go on either way.
	_, _ = fmt.Fprintf(
		lanes.errors,
		"steward: a quiet window opened, so %s gives back borrowed token %d after its batch\n",
		lanes.run.what,
		token.number,
	)
	return true
}

// giveUp gives a borrowed token back once the queue holds nothing more for its lane.
func (lanes *lanes) giveUp(token *heldSlot) {
	token.release()
	lanes.mutex.Lock()
	lanes.live--
	lanes.mutex.Unlock()
}

// freeTokens is how many of the pool's tokens are free.
func freeTokens(directory string, tokens int) int {
	free := 0
	for token := 1; token <= tokens; token++ {
		if heldBy(directory, token) == "" {
			free++
		}
	}
	return free
}

// take is the queue's next batch, or false when it is empty.
func (lanes *lanes) take() ([]string, bool) {
	lanes.mutex.Lock()
	defer lanes.mutex.Unlock()
	if lanes.next >= len(lanes.queue) {
		return nil, false
	}
	batch := lanes.queue[lanes.next]
	lanes.next++
	return batch, true
}

// runBatch runs one batch's go test in environment, its output held until it ends, then writes it whole and keeps the
// highest exit code.
func (lanes *lanes) runBatch(environment []string, batch []string) {
	var output bytes.Buffer
	var errorsOutput bytes.Buffer
	code := lanes.test(environment, batch, &output, &errorsOutput)
	lanes.mutex.Lock()
	defer lanes.mutex.Unlock()
	// Ignored: a write to the terminal that fails has nowhere else to go, and the batch's code is kept either way.
	_, _ = lanes.output.Write(output.Bytes())
	// Ignored: as the write above.
	_, _ = lanes.errors.Write(errorsOutput.Bytes())
	lanes.code = max(lanes.code, code)
}

// runCaptured runs name with arguments in directory, the working directory when it is empty, in environment, writing
// its output and errors where given, and returns its exit code, 1 with a line on errors when it couldn't start. It
// writes nothing to the package-wide streams, since lanes run it from goroutines of their own.
func runCaptured(directory string, environment []string, name string, arguments []string, output io.Writer,
	errorsOutput io.Writer) int {
	command := exec.Command(name, arguments...)
	command.Dir, command.Env = directory, environment
	command.Stdout, command.Stderr = output, errorsOutput
	runError := command.Run()
	if runError == nil {
		return 0
	}
	var exited *exec.ExitError
	if errors.As(runError, &exited) {
		return exited.ExitCode()
	}
	// Ignored: the line goes into the batch's held output, a buffer, or to the terminal, whose failure has nowhere to
	// go.
	_, _ = fmt.Fprintf(errorsOutput, "steward: running %s: %v\n", name, runError)
	return 1
}

// plural is singular when count is one and many otherwise.
func plural(count int, singular string, many string) string {
	if count == 1 {
		return singular
	}
	return many
}
