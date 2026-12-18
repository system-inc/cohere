//go:build unix

package main

import (
	"bytes"
	"fmt"
	"io"
	"sync"
	"testing"
	"time"
)

// laneFixture is a run in lanes over a pool of its own, each batch one package, whose go test is a stand-in that says
// which batch started and runs until the test releases it.
type laneFixture struct {
	directory string
	shape     poolShape
	run       *tokenRun
	started   chan string
	// releases holds each batch's release, closed by the test to end that batch.
	releases map[string]chan struct{}
	mutex    sync.Mutex
	ran      []string
}

func newLaneFixture(test *testing.T, packages int) (*laneFixture, *lanes) {
	test.Helper()
	fixture := &laneFixture{
		directory: test.TempDir(),
		shape:     poolShape{tokens: 4, packages: 2, threads: 2},
		started:   make(chan string, packages),
		releases:  map[string]chan struct{}{},
	}
	own, takeError := takeSlot(fixture.directory, fixture.shape.tokens, "the run in lanes")
	if takeError != nil || own == nil {
		test.Fatalf("taking the run's own token: %v", takeError)
	}
	test.Cleanup(own.release)
	fixture.run = &tokenRun{directory: fixture.directory, shape: fixture.shape, held: own, what: "the run in lanes",
		policy: borrowPolicyToday, mostTokens: 1}
	names := []string{}
	for index := range packages {
		name := fmt.Sprintf("package%02d", index+1)
		names = append(names, name)
		fixture.releases[name] = make(chan struct{})
	}
	return fixture, &lanes{
		run:    fixture.run,
		base:   []string{"PATH=/usr/bin:/bin"},
		test:   fixture.test,
		queue:  batches(names, 1),
		output: io.Discard,
		errors: &bytes.Buffer{},
	}
}

// test is the stand-in go test: it says its batch started, and runs until the test closes the batch's release.
func (fixture *laneFixture) test(_ []string, batch []string, _ io.Writer, _ io.Writer) int {
	fixture.started <- batch[0]
	<-fixture.releases[batch[0]]
	fixture.mutex.Lock()
	fixture.ran = append(fixture.ran, batch[0])
	fixture.mutex.Unlock()
	return 0
}

// next is the name of the next batch to start, failing the test when none starts within a minute.
func (fixture *laneFixture) next(test *testing.T) string {
	test.Helper()
	select {
	case name := <-fixture.started:
		return name
	case <-time.After(time.Minute):
		test.Fatal("no batch started within a minute")
		return ""
	}
}

// waitInTheLine joins the pool's line as a commit gate and takes a token in its turn, as waitInLine does, sending the
// token it took. It writes nothing to the package-wide streams, which waitInLine does.
func waitInTheLine(test *testing.T, directory string, tokens int, took chan<- *heldSlot) {
	ticket, joinError := joinQueue(directory, "a commit gate", true)
	if joinError != nil {
		test.Error(joinError)
		close(took)
		return
	}
	for {
		place, placeError := ticket.place()
		if placeError != nil {
			test.Error(placeError)
			ticket.leave()
			close(took)
			return
		}
		if place.ahead < tokens {
			held, takeError := takeSlot(directory, tokens, "a commit gate")
			if takeError != nil {
				test.Error(takeError)
				ticket.leave()
				close(took)
				return
			}
			if held != nil {
				// Out of line as soon as a token is taken, as waitInLine leaves, so no lane reads a waiter who holds
				// one.
				ticket.leave()
				took <- held
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A run in lanes holding its own token and two it borrowed, two slots to a token, with the pool's last token held by
// another run, gives one borrowed token back as soon as both its slots end the batches they were running, once a commit
// gate waits in line, and the gate takes it then, while the run's other four slots go on (#q4a1a3z). Before lanes the
// run was one go test holding three tokens to its end, and a gate waited it out: 392 s at an api landing on 2026-12-17.
// The handback is in the run's record, with the one who waited. Then the run ends with every batch run once.
func TestABorrowedTokenGoesToAWaitingGateAtItsSlotsNextBatch(test *testing.T) {
	test.Parallel()
	fixture, inLanes := newLaneFixture(test, 16)
	code := make(chan int, 1)
	go func() { code <- inLanes.drive() }()

	// The own token's two slots and two borrowed tokens' four, a token left free for whoever comes next.
	running := []string{}
	for range 6 {
		running = append(running, fixture.next(test))
	}
	if free := freeTokens(fixture.directory, fixture.shape.tokens); free != 1 {
		test.Fatalf("the run in lanes left %d tokens free, want 1 with its own and two borrowed held", free)
	}
	// Another commit verify takes the free token, so every token is held, as at the api landing.
	other, takeError := takeSlot(fixture.directory, fixture.shape.tokens, "another commit gate")
	if takeError != nil || other == nil {
		test.Fatalf("taking the last free token: %v", takeError)
	}
	defer other.release()
	took := make(chan *heldSlot, 1)
	go waitInTheLine(test, fixture.directory, fixture.shape.tokens, took)
	for deadline := time.Now().Add(
		time.Minute,
	); len(waiters(fixture.directory)) == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			test.Fatal("the gate never joined the line")
		}
	}

	// The six batches running end; each borrowed token's slots look at the line before their next batch.
	for _, name := range running {
		close(fixture.releases[name])
	}
	select {
	case gate := <-took:
		if gate == nil {
			test.Fatal("the gate failed in line")
		}
		defer gate.release()
	case <-time.After(30 * time.Second):
		test.Fatal("the gate waited 30 s after every running batch ended: no borrowed token went back")
	}
	// The four slots still running took their next batch: one borrowed token went back, not both.
	still := []string{}
	for range 4 {
		still = append(still, fixture.next(test))
	}
	inLanes.mutex.Lock()
	handedBack := append([]runHandback(nil), fixture.run.handedBack...)
	inLanes.mutex.Unlock()
	if len(handedBack) != 1 || handedBack[0].Waiting != 1 {
		test.Errorf("the run recorded handbacks %+v, want one, with one waiting", handedBack)
	}

	// The rest run on the four slots left, each batch once.
	for _, name := range still {
		close(fixture.releases[name])
	}
	for finished := 10; finished < 16; finished++ {
		close(fixture.releases[fixture.next(test)])
	}
	if got := <-code; got != 0 {
		test.Errorf("the run in lanes ended %d, want 0", got)
	}
	fixture.mutex.Lock()
	defer fixture.mutex.Unlock()
	if len(fixture.ran) != 16 {
		test.Errorf("the lanes ran %d batches, %v, want each of the 16 once", len(fixture.ran), fixture.ran)
	}
}

// A run in lanes keeps the highest exit code any batch's go test ended with, and runs every batch however one ends, as
// one go test over every package would, its own token's slots and those of the two it borrows on an idle pool of four
// side by side.
func TestARunInLanesEndsWithItsWorstBatchsCode(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	shape := poolShape{tokens: 4, packages: 2, threads: 2}
	own, takeError := takeSlot(directory, shape.tokens, "the run in lanes")
	if takeError != nil || own == nil {
		test.Fatalf("taking the run's own token: %v", takeError)
	}
	defer own.release()
	var ran sync.Map
	codes := map[string]int{"first": 0, "second": 1, "third": 0, "fourth": 0, "fifth": 0, "sixth": 0}
	var output bytes.Buffer
	inLanes := &lanes{
		run: &tokenRun{directory: directory, shape: shape, held: own, what: "the run in lanes",
			policy: borrowPolicyToday, mostTokens: 1},
		base: []string{"PATH=/usr/bin:/bin"},
		test: func(_ []string, batch []string, batchOutput io.Writer, _ io.Writer) int {
			ran.Store(batch[0], true)
			// Ignored: the batch's output is a buffer, whose write never fails.
			_, _ = fmt.Fprintf(batchOutput, "ran %s\n", batch[0])
			return codes[batch[0]]
		},
		queue:  batches([]string{"first", "second", "third", "fourth", "fifth", "sixth"}, 1),
		output: &output,
		errors: io.Discard,
	}
	if code := inLanes.drive(); code != 1 {
		test.Errorf("the run in lanes ended %d, want 1, its failed batch's", code)
	}
	for name := range codes {
		if _, isRan := ran.Load(name); !isRan {
			test.Errorf("batch %s never ran after another failed", name)
		}
	}
	if mostTokens := inLanes.run.mostTokens; mostTokens != 3 {
		test.Errorf("the run in lanes held at most %d tokens, want 3, its own and two borrowed", mostTokens)
	}
	if !bytes.Contains(output.Bytes(), []byte("ran third\n")) {
		test.Errorf("the batches' output was not written whole:\n%s", output.String())
	}
}

// Packages cut into batches keep their order, the last batch holding what is left.
func TestBatchesKeepThePackagesOrder(test *testing.T) {
	test.Parallel()
	got := batches([]string{"a", "b", "c", "d", "e"}, 2)
	want := [][]string{{"a", "b"}, {"c", "d"}, {"e"}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		test.Errorf("batches are %v, want %v", got, want)
	}
}
