//go:build darwin || linux

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A waiter's turn comes when fewer stand ahead of it than tokens are free, and otherwise once a token has lain free
// for linePatience and as long again for each waiter further back, counted anew whenever the line moves or no token is
// free.
func TestAWaitersTurnIsCountedAgainstTheFreeTokens(test *testing.T) {
	test.Parallel()
	start := time.Unix(1700000000, 0)
	type look struct {
		after       time.Duration
		ahead, free int
		mine        bool
	}
	for _, row := range []struct {
		name  string
		looks []look
	}{
		{"the front, with a token free", []look{{0, 0, 1, true}}},
		{"the front, whatever it counts", []look{{0, 0, 0, true}}},
		{"the second, with one free", []look{{0, 1, 1, false}, {linePatience - 1, 1, 1, false}}},
		{"the second, with two free", []look{{0, 1, 2, true}}},
		{"the fourth, with every token of four free", []look{{0, 3, 4, true}}},
		{"the fifth, with four free", []look{{0, 4, 4, false}}},
		{"the second, once the front left one lying", []look{{0, 1, 1, false}, {linePatience, 1, 1, true}}},
		{"the third, not as soon as the second", []look{{0, 2, 1, false}, {2*linePatience - 1, 2, 1, false},
			{2 * linePatience, 2, 1, true}}},
		{"the third, after the line moved", []look{{0, 2, 1, false}, {linePatience, 1, 1, false},
			{2*linePatience - 1, 1, 1, false}, {2 * linePatience, 1, 1, true}}},
		{"the second, after the token was taken", []look{{0, 1, 1, false}, {linePatience, 1, 0, false},
			{linePatience + 1, 1, 1, false}, {2 * linePatience, 1, 1, false}}},
	} {
		turn := lineTurn{}
		for _, each := range row.looks {
			mine, passing := turn.mine(each.ahead, each.free, start.Add(each.after))
			if mine != each.mine || mine && passing != (each.ahead >= each.free && each.ahead > 0) {
				test.Errorf("%s: after %s, with %d ahead and %d free, its turn reads %t, passing %t", row.name,
					each.after, each.ahead, each.free, mine, passing)
			}
		}
	}
}

// lineCase is a pool of four tokens, every one held by the test, with runs waiting for one in the order they came. Each
// writes its number to order as it starts and ends at once, so one token freed passes from run to run and order says
// who had it when.
type lineCase struct {
	order string
	slots string
	free  func()
	runs  []*waitingRun
}

func newLineCase(test *testing.T, waiting int) *lineCase {
	test.Helper()
	wrapper := cohereDevBinary(test)
	home := privatePool(test)
	line := &lineCase{order: filepath.Join(test.TempDir(), "order"),
		slots: filepath.Join(userCacheDirectoryIn(home), "cohere", "test-slots")}
	for range 4 {
		held, takeSlotError := takeSlot(line.slots, 4, "the test, holding a token")
		if takeSlotError != nil || held == nil {
			test.Fatalf("taking a token for the test: %v", takeSlotError)
		}
		if line.free == nil {
			line.free = held.release
			continue
		}
		test.Cleanup(held.release)
	}
	environment := append(outsideThePool(os.Environ()), homeVariable+"="+home, tokensVariable+"=4",
		lineLookVariable+"=10ms", freeFloorVariable+"=0")
	for number := 1; number <= waiting; number++ {
		run, startError := startWaitingRun(test, environment, wrapper, "exec", "--", "sh", "-c",
			"echo "+strconv.Itoa(number)+" >> '"+line.order+"'")
		if startError != nil {
			test.Fatal(startError)
		}
		if !run.waitsInLine(test) || !strings.Contains(run.said(test), fmt.Sprintf("%s in line of %d waiting",
			ordinal(number), number)) {
			test.Fatalf("run %d did not wait %s in line:\n%s", number, ordinal(number), run.said(test))
		}
		line.runs = append(line.runs, run)
	}
	return line
}

// lineBound is how long a run of a lineCase may take to have its turn, once a token is free. The longest any waits is
// a few linePatience, so a run still waiting then is stuck, and the test says what every run was waiting on.
const lineBound = time.Minute

// ran waits for the runs numbered to end and returns the order every run so far started in.
func (line *lineCase) ran(test *testing.T, numbers ...int) []string {
	test.Helper()
	for _, number := range numbers {
		if endError := line.runs[number-1].endWithin(lineBound); endError != nil {
			said := ""
			for index, run := range line.runs {
				said += fmt.Sprintf("\nrun %d, pid %d:\n%s", index+1, run.process.Pid, run.said(test))
			}
			test.Fatalf("run %d ended %v. The pool holds %d free tokens, and its line is %q.%s", number, endError,
				freeTokens(line.slots, 4), waiters(line.slots), said)
		}
	}
	return strings.Fields(string(readMaybeMissing(test, line.order)))
}

// A token two runs look at together is free to both, and one a run holds is held to each. Were a look an exclusive
// lock, the second to look would take the first for a holder.
func TestALookAtATokenIsNeverTakenForAHolder(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	held, takeSlotError := takeSlot(directory, 1, "a run that holds it")
	if takeSlotError != nil || held == nil {
		test.Fatalf("taking the token: %v", takeSlotError)
	}
	if holder := heldBy(directory, 1); !strings.Contains(holder, "a run that holds it") {
		test.Errorf("a token held reads as held by %q", holder)
	}
	held.release()
	looking, openError := os.OpenFile(lockPath(directory, 1), os.O_RDWR, 0)
	if openError != nil {
		test.Fatal(openError)
	}
	// Ignored: opened only to look at its lock, and never written.
	defer looking.Close()
	if free, lookError := tryShareLockFile(looking); lookError != nil || !free {
		test.Fatalf("a look at a free token finds it free %t (%v)", free, lookError)
	}
	if free := freeTokens(directory, 1); free != 1 {
		test.Errorf("while another run looks at the one free token, %d read as free", free)
	}
}

// With one token of four freed and six runs waiting, the front of the line has it every time it comes free. Let at it
// four at a time, as they once were, the six start in this order one time in 384.
func TestAFreedTokenGoesToTheFrontOfTheLine(test *testing.T) {
	test.Parallel()
	line := newLineCase(test, 6)
	line.free()
	if order := line.ran(test, 1, 2, 3, 4, 5, 6); !slices.Equal(order, []string{"1", "2", "3", "4", "5", "6"}) {
		test.Errorf("the runs started in the order %q, want the order they came in", order)
	}
	for index, run := range line.runs {
		if strings.Contains(run.said(test), "went ahead of the front of the line") {
			test.Errorf("run %d says it passed the front:\n%s", index+1, run.said(test))
		}
	}
}

// freeze stops run with a signal and returns once the system says it has stopped. The signal is only sent when
// Signal returns, and on a busy machine the run goes on for a moment after: long enough to take a token freed right
// then and stop holding it, which keeps everyone behind it waiting for good.
//
// It asks as the run's parent and never takes its end from the wait that is for it (startWaitingRun): a run in line
// ends only once it has a token, and the test holds every one.
func freeze(test *testing.T, run *waitingRun) {
	test.Helper()
	if stopError := run.process.Signal(syscall.SIGSTOP); stopError != nil {
		test.Fatal(stopError)
	}
	for deadline := time.Now().Add(lineBound); ; time.Sleep(time.Millisecond) {
		var status syscall.WaitStatus
		told, waitError := syscall.Wait4(run.process.Pid, &status, syscall.WUNTRACED|syscall.WNOHANG, nil)
		if waitError != nil && !errors.Is(waitError, syscall.EINTR) {
			test.Fatalf("asking whether pid %d has stopped: %v", run.process.Pid, waitError)
		}
		if waitError == nil && told == run.process.Pid {
			// Told of a stop or an end and of nothing else, so what is no end is the stop. Go's Stopped says no to a
			// stop by this very signal on macOS.
			if status.Exited() || status.Signaled() {
				test.Fatalf("pid %d was to stop, and ended with status %d:\n%s", run.process.Pid, status,
					run.said(test))
			}
			return
		}
		if time.Now().After(deadline) {
			test.Fatalf("pid %d hadn't stopped %s after it was told to:\n%s", run.process.Pid, lineBound,
				run.said(test))
		}
	}
}

// A run stopped at the front of the line doesn't hold it: once a token has lain free for linePatience the next run
// goes ahead and says whom it passed, one run at a time, and the stopped one has its turn when it goes on.
func TestARunStoppedAtTheFrontHoldsNoOneUp(test *testing.T) {
	test.Parallel()
	line := newLineCase(test, 3)
	freeze(test, line.runs[0])
	started := time.Now()
	line.free()
	if order := line.ran(test, 2, 3); !slices.Equal(order, []string{"2", "3"}) {
		test.Errorf("with the front stopped the runs started in the order %q, want the two behind it, in theirs", order)
	}
	if took := time.Since(started); took < 2*linePatience {
		test.Errorf("the two went ahead in %s, want each to wait %s for the front", took, linePatience)
	}
	for _, number := range []int{2, 3} {
		if said := line.runs[number-1].said(test); !strings.Contains(said, "went ahead of the front of the line") ||
			!strings.Contains(said, "pid "+strconv.Itoa(line.runs[0].process.Pid)+" since ") {
			test.Errorf("run %d doesn't say it went ahead of the stopped run:\n%s", number, said)
		}
	}
	if continueError := line.runs[0].process.Signal(syscall.SIGCONT); continueError != nil {
		test.Fatal(continueError)
	}
	if order := line.ran(test, 1); !slices.Equal(order, []string{"2", "3", "1"}) {
		test.Errorf("the stopped run, going on, left the order %q", order)
	}
}
