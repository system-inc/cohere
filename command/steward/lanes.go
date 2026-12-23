package main

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// Lanes (#q4a1a3z): a run testing many packages holds each of its tokens as slots, the token's packages of them, each
// slot one go test at a time over a small batch of the packages taken from one queue, so a token it borrowed goes back
// between two batches whenever anyone waits in line, never by stopping a go process.
//
// Go's -p and `GOMAXPROCS` are fixed when a process starts, so a run's share can only change between its go commands
// (tokenRun.step), and a run that is one go test over five hundred packages has no such moment: at an api landing on
// 2026-12-17 a commit verify waited 392 s for a token while submit's tests for lint_rules held their own and two
// borrowed, and its own tests then took 313 s. In lanes, a borrowed token's slots take no new batch while someone waits
// in line, and the first borrowed token whose slots have all stopped goes back, so a waiter waits for the run's
// soonest ending batches, never a long one on a token whose other slots stand idle, and the waiter first in line, a
// commit gate ahead of everyone, takes the token as its last slot gives it back.
//
// A slot runs its batch's packages one after another (-p=1) on the token's threads, so it never sits idle inside a
// batch waiting on a long package beside it: a token's slots together are its -p, and each runs at its own pace. Lanes
// of a token's whole share, one go test of 16 packages at -p=2, held one slot idle until the batch's slowest package
// ended, and with command/steward among them that was most of twenty minutes of half the share (Dec 17).
//
// Only borrowed tokens pay for batches (system_cohere's ruling on #q4a1a3z). A run's own token never goes back, so
// batching its work buys nothing, and a run that borrows nothing as it starts is one go test at its own token's share,
// as it was before lanes: in lanes, a run holding its own token alone was 53% slower with every package replaying
// (55 s against 84 s at a load of 80, Dec 18), each batch's go test paying its own start. A run that borrows as it
// starts runs in lanes: its own token's slots take laneOwnBatches batches at a time, since they never give back, and
// before each they borrow what the pool lets the run (borrowTokens: all but one free token, none while anyone waits
// or a quiet window holds), each borrowed token its slots, so the run widens once the pool goes idle. The threads in
// use are the tokens' threads, as the pool holds them.
//
// Each batch's output is held until the batch ends and then written whole, so two slots' lines never interleave, and
// the run's exit code is the highest any batch's go test exited with, and at least 1 when any batch's was not 0: go
// test exits 1 for a failed test or a package that doesn't build, as it would have over every package at once, and -1
// when a signal killed it.

// laneBatchPackages is how many packages one slot's go test runs. A go test whose packages all replay cost about 1.6 s
// for 8 packages and 4 s for 32 at a load of 55 (Dec 17), most of it the command's own start, so a batch of 8 costs
// under a second a package when nothing reruns and bounds a waiter's wait to one batch of each of a token's slots when
// something does.
const laneBatchPackages = 8

// laneOwnBatches is how many batches a slot of the run's own token takes at once, 32 packages: its token never goes
// back, so its slots pay a go test's start once for four of the batches a borrowed slot runs one at a time, and a
// waiter's wait is still one small batch of each borrowed slot.
const laneOwnBatches = 4

// laneTest runs one batch's go test in environment, a slot's share, one package at a time on the token's threads,
// writing what go test prints to output and errors, and returns its exit code.
type laneTest func(environment []string, packages []string, output io.Writer, errors io.Writer) int

// runHandback is a borrowed token a run's lane gave back because someone waited: when, which token, and how many waited
// then. The run record holds each (run_record.go), so a commit gate's wait is read beside the handback that ended it.
type runHandback struct {
	At      time.Time `json:"at"`
	Token   int       `json:"token"`
	Waiting int       `json:"waiting"`
}

// testInLanes runs test over packages, in lanes when token is a run's own (tokenRun) and it borrows a token as it
// starts, and in one go test otherwise: at its own token's share when it borrowed nothing, and at token's share when it
// is a parent's or the whole box's, which no one else waits on. It returns the highest exit code any go test returned,
// at least 1 in lanes when any was not 0. Lines are written to the process's own output and errors.
func testInLanes(token *steppedToken, packages []string, test laneTest) int {
	// What the run said first is delivered first, since its go tests write to the terminal themselves.
	streams.Show(streams.Output)
	streams.Show(streams.Errors)
	if token.run == nil {
		return test(token.share(""), packages, os.Stdout, os.Stderr)
	}
	look, waitSettingError := waitSetting(lineLookVariable, os.Getenv(lineLookVariable), lineLookDefault)
	if waitSettingError != nil {
		// The run's token was taken in line (waitInLine), which read this setting and refuses one that doesn't read,
		// so a setting that fails here changed since; the lanes look at the default pace.
		look = lineLookDefault
	}
	inLanes := &lanes{
		run:        token.run,
		base:       os.Environ(),
		test:       test,
		look:       look,
		queue:      batches(packages, laneBatchPackages),
		ownBatches: laneOwnBatches,
		output:     os.Stdout,
		errors:     os.Stderr,
	}
	if !inLanes.borrow() {
		return test(token.ownShare(), packages, os.Stdout, os.Stderr)
	}
	return inLanes.drive()
}

// batches is packages cut, in their order, into runs of at most size.
func batches(packages []string, size int) [][]string {
	cut := [][]string{}
	for start := 0; start < len(packages); start += size {
		cut = append(cut, packages[start:min(start+size, len(packages))])
	}
	return cut
}

// laneToken is one token a run in lanes holds, its own or borrowed, and its slots.
type laneToken struct {
	held *heldSlot
	own  bool
	// environment is the share its slots' go tests run in, built once as its slots start.
	environment []string
	// slots is how many of its slots still run, and stopped how many of them wait between batches because someone
	// waits in line.
	slots, stopped int
	// handingBack is whether the token goes back to someone waiting once its slots end their batches.
	handingBack bool
	// waiting is how many waited when it was set to go back.
	waiting int
}

// lanes is one run's tokens and their slots over its queue of batches.
type lanes struct {
	run  *tokenRun
	base []string
	test laneTest
	// look is how long a slot waiting between batches waits before it looks at the line again, lineLook's setting.
	look time.Duration
	// patience is how long a slot looks again while a token changing hands keeps it from telling whether anyone is left
	// waiting (goingBack), linePatience when it is 0. A test sets it, so no stall of its machine's runs it out.
	patience time.Duration
	// ownBatches is how many of the queue's batches a slot of the run's own token takes at once, one when it is 0.
	ownBatches int
	// output and errors are where every batch's output is written whole, and the lanes' own lines.
	output, errors io.Writer

	// mutex guards the queue, the code, the tokens' counts, the run's record fields and every write.
	mutex sync.Mutex
	queue [][]string
	next  int
	code  int
	// borrowed is how many borrowed tokens the run holds, and pending how many of them are going back, their slots
	// still ending their batches: a token going back is the waiter's, counted as free.
	borrowed, pending int
	// tokens are the tokens the run holds in lanes, its own and borrowed, by number.
	tokens map[int]*laneToken
	// wake is closed, and made anew, when a borrowed token is set to go back or a borrowed slot ends, so slots waiting
	// between batches look again at once.
	wake chan struct{}
	// borrowing makes one borrow at a time, since every slot of the own token borrows.
	borrowing sync.Mutex
	slots     sync.WaitGroup
}

// drive starts the own token's slots, waits for every slot, its own and its borrowed tokens', to end, and returns the
// run's exit code.
func (lanes *lanes) drive() int {
	lanes.start(lanes.run.held, true)
	lanes.slots.Wait()
	return lanes.code
}

// start runs the slots of a token held, the pool's packages of them, own when it is the run's own token.
func (lanes *lanes) start(held *heldSlot, own bool) {
	slots := max(lanes.run.shape.packages, 1)
	environment := budgetEnvironment(lanes.base, poolShape{tokens: lanes.run.shape.tokens, packages: 1,
		threads: lanes.run.shape.threads})
	lanes.mutex.Lock()
	if lanes.tokens == nil {
		lanes.tokens, lanes.wake = map[int]*laneToken{}, make(chan struct{})
	}
	lanes.tokens[held.number] = &laneToken{held: held, own: own, environment: environment, slots: slots}
	lanes.mutex.Unlock()
	for range slots {
		lanes.slots.Go(func() { lanes.slot(held.number, own, environment) })
	}
}

// slot runs batches for token number until the queue is empty or, for a borrowed token, the token goes back. The own
// token's slots borrow before each batch; a borrowed token's look at the line before each (goingBack).
func (lanes *lanes) slot(number int, own bool, environment []string) {
	taken := 1
	if own {
		taken = max(lanes.ownBatches, 1)
	}
	for {
		if own {
			lanes.borrow()
		} else if lanes.goingBack(number) {
			lanes.slotEnded(number)
			return
		}
		batch, found := lanes.take(taken)
		if !found {
			lanes.slotEnded(number)
			return
		}
		lanes.runBatch(environment, batch)
	}
}

// borrow takes what the pool lets the run borrow and starts each token's slots, says so, and reports whether it
// borrowed any.
func (lanes *lanes) borrow() bool {
	lanes.borrowing.Lock()
	defer lanes.borrowing.Unlock()
	lanes.mutex.Lock()
	remaining := len(lanes.queue) - lanes.next
	lanes.mutex.Unlock()
	if remaining < 2 {
		// One batch left is a slot's of the own token: a borrowed token would have nothing to take.
		return false
	}
	borrowed := borrowTokens(lanes.run.directory, lanes.run.shape, lanes.run.held.number, lanes.run.what,
		tokensLeftFree(lanes.run.commitGate, lanes.run.policy))
	if len(borrowed) == 0 {
		return false
	}
	lanes.mutex.Lock()
	lanes.borrowed += len(borrowed)
	lanes.run.mostTokens = max(lanes.run.mostTokens, 1+lanes.borrowed)
	// Ignored: a line to the terminal that fails to write has nowhere else to go, and the lanes go on either way.
	_, _ = fmt.Fprintf(lanes.errors, "steward: the pool is idle, so %s borrows %s, %d slots each of one package at "+
		"a time on %d threads\n", lanes.run.what, tokenNumbers(borrowed), max(lanes.run.shape.packages, 1),
		lanes.run.shape.threads)
	lanes.mutex.Unlock()
	for _, held := range borrowed {
		lanes.start(held, false)
	}
	return true
}

// goingBack reports whether a slot of borrowed token number ends here because the token goes back, or takes its next
// batch. While more runs wait in line than there are free tokens and tokens going back (lookFromLane), or a quiet
// window holds, the slot takes no new batch, and the first of the run's borrowed tokens whose slots have all stopped
// goes back: the one that frees soonest, so a token whose other slot is in a long batch goes on once another went back.
// The look and the mark are one step under the lanes' lock, so two tokens seeing one waiter send one back between them.
// A stopped slot looks again when it is woken (lanes.wake), and every look otherwise, since the line and the pool
// change outside the run. While a token changing hands could be the one a waiter is getting, none goes back, and the
// slot looks again in laneLookAgain, for longestUnsure at most: a run stopped at that moment would hold it for good.
func (lanes *lanes) goingBack(number int) bool {
	lanes.mutex.Lock()
	defer lanes.mutex.Unlock()
	token := lanes.tokens[number]
	stopped := false
	// unsure is since when a token changing hands has kept this slot from telling, zero while none does.
	unsure := time.Time{}
	for !token.handingBack {
		quiet, _ := quietHolds(lanes.run.directory, time.Now())
		look := lookFromLane(waiters(lanes.run.directory), lanes.run.directory, lanes.run.shape.tokens)
		served := look.free + lanes.pending
		if look.waiting <= served && !quiet {
			if stopped {
				token.stopped--
			}
			return false
		}
		if !stopped {
			stopped = true
			token.stopped++
		}
		if quiet || look.waiting > served+look.changing {
			unsure = time.Time{}
		} else if unsure.IsZero() {
			unsure = time.Now()
		}
		looksAgain := !unsure.IsZero() && time.Since(unsure) < lanes.longestUnsure()
		if token.stopped == token.slots && !looksAgain {
			token.handingBack, token.waiting = true, look.waiting
			lanes.pending++
			lanes.wakeStopped()
			return true
		}
		wait := lanes.look
		if looksAgain {
			wait = min(wait, laneLookAgain)
		}
		wake := lanes.wake
		lanes.mutex.Unlock()
		select {
		case <-wake:
		case <-time.After(wait):
		}
		lanes.mutex.Lock()
	}
	return true
}

// longestUnsure is how long a slot of these lanes looks again before a token changing hands reads as any other held
// one: the lanes' patience, or linePatience when none is set.
func (lanes *lanes) longestUnsure() time.Duration {
	return cmp.Or(lanes.patience, linePatience)
}

// wakeStopped wakes every slot waiting between batches to look again, called under the lanes' lock.
func (lanes *lanes) wakeStopped() {
	close(lanes.wake)
	lanes.wake = make(chan struct{})
}

// slotEnded ends one of token number's slots, and with its last a borrowed token goes back: to whoever waits, in the
// run's record and said, or to the pool once the queue is empty.
func (lanes *lanes) slotEnded(number int) {
	lanes.mutex.Lock()
	defer lanes.mutex.Unlock()
	token := lanes.tokens[number]
	token.slots--
	if token.own {
		return
	}
	// A slot gone may leave its token's others all stopped, which sends it back.
	lanes.wakeStopped()
	if token.slots > 0 {
		return
	}
	token.held.release()
	lanes.borrowed--
	if !token.handingBack {
		return
	}
	lanes.pending--
	if token.waiting == 0 {
		// Ignored: a line to the terminal that fails to write has nowhere else to go, and the lanes go on either way.
		_, _ = fmt.Fprintf(lanes.errors, "steward: a quiet window opened, so %s gives back borrowed token %d after "+
			"its batches\n", lanes.run.what, token.held.number)
		return
	}
	lanes.run.handedBack = append(lanes.run.handedBack, runHandback{At: time.Now(), Token: token.held.number,
		Waiting: token.waiting})
	// Ignored: a line to the terminal that fails to write has nowhere else to go, and the lanes go on either way.
	_, _ = fmt.Fprintf(lanes.errors, "steward: %d %s in line, so %s gives back borrowed token %d after its batches\n",
		token.waiting, plural(token.waiting, "run waits", "runs wait"), lanes.run.what, token.held.number)
}

// freeTokens is how many of the pool's tokens are free, whoever else is looking at them (heldBy).
func freeTokens(directory string, tokens int) int {
	free := 0
	for token := 1; token <= tokens; token++ {
		if heldBy(directory, token) == "" {
			free++
		}
	}
	return free
}

// take is the queue's next count batches joined, fewer when fewer are left, or false when it is empty.
func (lanes *lanes) take(count int) ([]string, bool) {
	lanes.mutex.Lock()
	defer lanes.mutex.Unlock()
	if lanes.next >= len(lanes.queue) {
		return nil, false
	}
	batch := []string{}
	for range count {
		if lanes.next >= len(lanes.queue) {
			break
		}
		batch = append(batch, lanes.queue[lanes.next]...)
		lanes.next++
	}
	return batch, true
}

// runBatch runs one batch's go test in environment, its output held until it ends, then writes it whole and keeps the
// highest exit code, at least 1 for any that is not 0.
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
	if code != 0 {
		// At least 1, since a go test a signal killed exits -1 (exec.ExitError) with its packages never run.
		lanes.code = max(lanes.code, code, 1)
	}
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
