//go:build unix

package main

import (
	"bytes"
	"fmt"
	"io"
	"slices"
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
	// environments holds the environment each batch ran in, the share of the token whose slot ran it.
	environments map[string][]string
}

func newLaneFixture(test *testing.T, packages int) (*laneFixture, *lanes) {
	test.Helper()
	fixture := &laneFixture{
		directory:    test.TempDir(),
		shape:        poolShape{tokens: 4, packages: 2, threads: 2},
		started:      make(chan string, packages),
		releases:     map[string]chan struct{}{},
		environments: map[string][]string{},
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
		look:   10 * time.Millisecond,
		queue:  batches(names, 1),
		output: io.Discard,
		errors: &bytes.Buffer{},
	}
}

// test is the stand-in go test: it says its batch started, and runs until the test closes the batch's release.
func (fixture *laneFixture) test(environment []string, batch []string, _ io.Writer, _ io.Writer) int {
	fixture.mutex.Lock()
	fixture.environments[batch[0]] = environment
	fixture.mutex.Unlock()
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

// hasRan reports whether batch name has ended.
func (fixture *laneFixture) hasRan(name string) bool {
	fixture.mutex.Lock()
	defer fixture.mutex.Unlock()
	return slices.Contains(fixture.ran, name)
}

// tokenOf is the token whose slot runs batch name, found by the environment it ran in, since a token's slots share the
// one environment built as they start.
func (fixture *laneFixture) tokenOf(test *testing.T, inLanes *lanes, name string) *laneToken {
	test.Helper()
	fixture.mutex.Lock()
	environment := fixture.environments[name]
	fixture.mutex.Unlock()
	inLanes.mutex.Lock()
	defer inLanes.mutex.Unlock()
	for _, token := range inLanes.tokens {
		if len(environment) > 0 && len(token.environment) > 0 && &environment[0] == &token.environment[0] {
			return token
		}
	}
	test.Fatalf("batch %s ran in no token's environment", name)
	return nil
}

// givesBackOnce fails the test unless the run in lanes, once ended, holds no borrowed token and has none going back:
// each borrowed token went back once, as its last slot ended.
func givesBackOnce(test *testing.T, inLanes *lanes) {
	test.Helper()
	inLanes.mutex.Lock()
	defer inLanes.mutex.Unlock()
	if inLanes.borrowed != 0 || inLanes.pending != 0 {
		test.Errorf("the run in lanes ended holding %d borrowed tokens with %d going back, want 0 and 0",
			inLanes.borrowed, inLanes.pending)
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
	givesBackOnce(test, inLanes)
}

// A run in lanes holding its own token and two it borrowed, every token held, gives a waiting commit gate the borrowed
// token whose slots end their batches first, not the one whose other slot is in a long batch, even when that one's
// slot looks at the line first (#q4a1a3z). Submit's packages include command/steward, which takes 17 to 29 minutes
// under load, and a gate given that token would wait it out. A slot that sees the line takes no new batch, the token
// whose slots have all stopped goes back, and the long batch's token then goes on.
func TestAWaitingGateGetsTheBorrowedTokenThatFreesFirst(test *testing.T) {
	test.Parallel()
	fixture, inLanes := newLaneFixture(test, 16)
	code := make(chan int, 1)
	go func() { code <- inLanes.drive() }()

	// The own token's two slots and two borrowed tokens' four, each batch found to its token.
	byToken := map[*laneToken][]string{}
	for range 6 {
		name := fixture.next(test)
		token := fixture.tokenOf(test, inLanes, name)
		byToken[token] = append(byToken[token], name)
	}
	borrowedTokens := []*laneToken{}
	for token := range byToken {
		if !token.own {
			borrowedTokens = append(borrowedTokens, token)
		}
	}
	if len(byToken) != 3 || len(borrowedTokens) != 2 {
		test.Fatalf("the six batches ran on %d tokens, %d borrowed, want 3, 2 borrowed", len(byToken),
			len(borrowedTokens))
	}
	long, short := borrowedTokens[0], borrowedTokens[1]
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

	// One of the long token's slots ends its batch and looks at the line before the short token's slots do, while its
	// other slot stays in the long batch, byToken[long][0].
	stopped := byToken[long][1]
	close(fixture.releases[stopped])
	for deadline := time.Now().Add(time.Minute); !fixture.hasRan(stopped); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			test.Fatalf("batch %s never ended", stopped)
		}
	}
	// Its slot looks at the line within moments of its batch ending; the pause lets it look first, the order in which a
	// slot that sent back its own token on sight would send back the one still in the long batch.
	time.Sleep(100 * time.Millisecond)
	for _, name := range byToken[short] {
		close(fixture.releases[name])
	}
	select {
	case gate := <-took:
		if gate == nil {
			test.Fatal("the gate failed in line")
		}
		defer gate.release()
		if gate.number != short.held.number {
			test.Errorf("the gate took token %d, want %d, the borrowed token whose slots ended their batches",
				gate.number, short.held.number)
		}
	case <-time.After(30 * time.Second):
		test.Fatalf("the gate waited 30 s after token %d's slots ended their batches: token %d, a slot still in a "+
			"long batch, was the one going back", short.held.number, long.held.number)
	}

	// The long batch and the own token's end, and the rest run, each batch once.
	close(fixture.releases[byToken[long][0]])
	for token, names := range byToken {
		if token.own {
			for _, name := range names {
				close(fixture.releases[name])
			}
		}
	}
	for started := 6; started < 16; started++ {
		close(fixture.releases[fixture.next(test)])
	}
	if got := <-code; got != 0 {
		test.Errorf("the run in lanes ended %d, want 0", got)
	}
	fixture.mutex.Lock()
	ran := len(fixture.ran)
	fixture.mutex.Unlock()
	if ran != 16 {
		test.Errorf("the lanes ran %d batches, want each of the 16 once", ran)
	}
	givesBackOnce(test, inLanes)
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
		look:   10 * time.Millisecond,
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
	givesBackOnce(test, inLanes)
}

// A batch whose go test a signal killed exits -1, its packages never run, and the run in lanes ends 1, red, so submit's
// tests and verify --fast never read packages that didn't run as passing (#q4a1a3z).
func TestABatchASignalKilledEndsTheRunInLanesRed(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	shape := poolShape{tokens: 4, packages: 2, threads: 2}
	own, takeError := takeSlot(directory, shape.tokens, "the run in lanes")
	if takeError != nil || own == nil {
		test.Fatalf("taking the run's own token: %v", takeError)
	}
	defer own.release()
	codes := map[string]int{"first": 0, "second": -1, "third": 0}
	inLanes := &lanes{
		run: &tokenRun{directory: directory, shape: shape, held: own, what: "the run in lanes",
			policy: borrowPolicyToday, mostTokens: 1},
		base:   []string{"PATH=/usr/bin:/bin"},
		test:   func(_ []string, batch []string, _ io.Writer, _ io.Writer) int { return codes[batch[0]] },
		look:   10 * time.Millisecond,
		queue:  batches([]string{"first", "second", "third"}, 1),
		output: io.Discard,
		errors: io.Discard,
	}
	if code := inLanes.drive(); code != 1 {
		test.Errorf("the run in lanes ended %d, want 1, red, with a batch a signal killed", code)
	}
	givesBackOnce(test, inLanes)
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

// A run that borrows nothing as it starts, the pool's other tokens all held, runs its packages as one go test at its
// own token's share, as it did before lanes: only borrowed tokens pay a batch's start (system_cohere's ruling on
// #q4a1a3z, after lanes made a one-token run 53% slower with every package replaying).
//
// Not parallel: testInLanes delivers the package-wide streams first, which another test may be writing.
func TestARunThatBorrowsNothingRunsOneGoTest(test *testing.T) {
	directory := test.TempDir()
	shape := poolShape{tokens: 4, packages: 2, threads: 2}
	own, takeError := takeSlot(directory, shape.tokens, "the run in lanes")
	if takeError != nil || own == nil {
		test.Fatalf("taking the run's own token: %v", takeError)
	}
	defer own.release()
	for range shape.tokens - 1 {
		other, otherError := takeSlot(directory, shape.tokens, "another run")
		if otherError != nil || other == nil {
			test.Fatalf("taking another run's token: %v", otherError)
		}
		defer other.release()
	}
	token := &steppedToken{run: &tokenRun{directory: directory, shape: shape, held: own, what: "the run in lanes",
		policy: borrowPolicyToday, mostTokens: 1}}
	// More packages than the own token's two slots take at once, so lanes would run more than one go test.
	packages := []string{}
	for index := range 3 * laneBatchPackages * laneOwnBatches {
		packages = append(packages, fmt.Sprintf("package%03d", index+1))
	}
	var mutex sync.Mutex
	calls := [][]string{}
	environments := [][]string{}
	code := testInLanes(token, packages, func(environment []string, called []string, _ io.Writer, _ io.Writer) int {
		mutex.Lock()
		defer mutex.Unlock()
		calls, environments = append(calls, called), append(environments, environment)
		return 0
	})
	if code != 0 || len(calls) != 1 || !slices.Equal(calls[0], packages) {
		test.Fatalf("a run that borrowed nothing ended %d with %d go tests, want 0 and one over every package", code,
			len(calls))
	}
	if !slices.Equal(environments[0], token.ownShare()) {
		test.Errorf("a run that borrowed nothing ran in %q, want its own token's share %q", environments[0],
			token.ownShare())
	}
}

// A slot of the run's own token takes laneOwnBatches batches at a time, since its token never goes back, while a
// borrowed token's slot takes one, so a waiter's wait stays one small batch (#q4a1a3z).
func TestTheOwnTokensSlotsTakeTheirBatchesFourAtATime(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	shape := poolShape{tokens: 4, packages: 2, threads: 2}
	own, takeError := takeSlot(directory, shape.tokens, "the run in lanes")
	if takeError != nil || own == nil {
		test.Fatalf("taking the run's own token: %v", takeError)
	}
	defer own.release()
	for range shape.tokens - 1 {
		other, otherError := takeSlot(directory, shape.tokens, "another run")
		if otherError != nil || other == nil {
			test.Fatalf("taking another run's token: %v", otherError)
		}
		defer other.release()
	}
	names := []string{}
	for index := range 2 * laneOwnBatches {
		names = append(names, fmt.Sprintf("package%02d", index+1))
	}
	var mutex sync.Mutex
	sizes := []int{}
	inLanes := &lanes{
		run: &tokenRun{directory: directory, shape: shape, held: own, what: "the run in lanes",
			policy: borrowPolicyToday, mostTokens: 1},
		base: []string{"PATH=/usr/bin:/bin"},
		test: func(_ []string, batch []string, _ io.Writer, _ io.Writer) int {
			mutex.Lock()
			defer mutex.Unlock()
			sizes = append(sizes, len(batch))
			return 0
		},
		look:       10 * time.Millisecond,
		queue:      batches(names, 1),
		ownBatches: laneOwnBatches,
		output:     io.Discard,
		errors:     io.Discard,
	}
	if code := inLanes.drive(); code != 0 {
		test.Fatalf("the run in lanes ended %d", code)
	}
	if !slices.Equal(sizes, []int{laneOwnBatches, laneOwnBatches}) {
		test.Errorf("the own token's slots ran batches of %v, want two of %d", sizes, laneOwnBatches)
	}
}
