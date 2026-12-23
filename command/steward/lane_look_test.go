//go:build unix

package main

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// A run in line that holds a token isn't waiting (#zs108f6): not once it has taken its token and still stands in line,
// and not once it has left a line read before it did. Another run in line waits all the while, and a token held with no
// run named is changing hands.
func TestARunInLineThatHoldsATokenIsNotWaiting(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	looks := func(when string, line []string, want laneLook) {
		test.Helper()
		if look := lookFromLane(line, directory, 2); look != want {
			test.Errorf("%s, the look reads %+v, want %+v", when, look, want)
		}
	}
	// This process is the run, so its ticket and its token are named as every run's are.
	ticket, joinError := joinQueue(directory, "a commit gate", true)
	if joinError != nil {
		test.Fatal(joinError)
	}
	looks("with the run in line", waiters(directory), laneLook{waiting: 1, free: 2})
	before := waiters(directory)
	held, takeError := takeSlot(directory, 2, "a commit gate")
	if takeError != nil || held == nil {
		test.Fatalf("taking the run's token: %v", takeError)
	}
	defer held.release()
	looks("with its token taken and the run still in line", waiters(directory), laneLook{free: 1})
	other := joinLineAs(test, directory, os.Getpid()+1)
	defer other.leave()
	looks("with another run behind it", waiters(directory), laneLook{waiting: 1, free: 1})
	ticket.leave()
	looks("with the run gone from a line read before it took its token", before, laneLook{free: 1})
	if removeError := os.Remove(held.holder); removeError != nil {
		test.Fatal(removeError)
	}
	looks("with its token not named yet", waiters(directory), laneLook{waiting: 1, free: 1, changing: 1})
}

// laneMidTurn is a run in lanes over a pool of four, every token held: its own, one borrowed with the one slot that
// looks at the line, another run's, and one a gate still in line has just taken and not named.
type laneMidTurn struct {
	inLanes *lanes
	taken   *heldSlot
	// ended says what the slot's look came to, whether its token goes back.
	ended chan bool
}

func newLaneMidTurn(test *testing.T, patience time.Duration) *laneMidTurn {
	test.Helper()
	_, inLanes := newLaneFixture(test, 4)
	directory := inLanes.run.directory
	held := func(what string) *heldSlot {
		test.Helper()
		token, takeError := takeSlot(directory, 4, what)
		if takeError != nil || token == nil {
			test.Fatalf("taking a token for %s: %v", what, takeError)
		}
		test.Cleanup(token.release)
		return token
	}
	borrowed := held("borrowed by the run in lanes")
	held("another run")
	test.Cleanup(joinLineAs(test, directory, os.Getpid()+1).leave)
	taken := held("a commit gate")
	if removeError := os.Remove(taken.holder); removeError != nil {
		test.Fatal(removeError)
	}
	inLanes.patience, inLanes.borrowed, inLanes.wake = patience, 1, make(chan struct{})
	inLanes.tokens = map[int]*laneToken{borrowed.number: {held: borrowed, slots: 1}}
	turn := &laneMidTurn{inLanes: inLanes, taken: taken, ended: make(chan bool, 1)}
	go func() { turn.ended <- inLanes.goingBack(borrowed.number) }()
	return turn
}

// stillLooking fails the test when the slot answers within half a second, the gate's token taken and not named.
func (turn *laneMidTurn) stillLooking(test *testing.T) {
	test.Helper()
	select {
	case goesBack := <-turn.ended:
		test.Fatalf("with the gate's token not named, the slot answered, its token going back %t, want it to look "+
			"again: %s", goesBack, lanesSaid(turn.inLanes))
	case <-time.After(500 * time.Millisecond):
	}
}

// answers fails the test unless the slot answers within bound, its token going back as goesBack says.
func (turn *laneMidTurn) answers(test *testing.T, when string, goesBack bool, bound time.Duration) {
	test.Helper()
	select {
	case got := <-turn.ended:
		if got != goesBack {
			test.Errorf("%s, the slot's token goes back %t, want %t", when, got, goesBack)
		}
	case <-time.After(bound):
		test.Errorf("%s, the slot hadn't answered after %s: %s", when, bound, lanesSaid(turn.inLanes))
	}
}

// A slot that looks while the only run in line takes its token looks again until the token names that run, and then
// goes on, the run still in line: no second token goes back to no one (#zs108f6).
func TestAWaiterTakingItsTokenSendsNoSecondOneBack(test *testing.T) {
	test.Parallel()
	turn := newLaneMidTurn(test, time.Hour)
	turn.stillLooking(test)
	// Moved into place whole, so no look reads a line half written.
	line := turn.taken.holder + ".whole"
	if writeError := os.WriteFile(line, fmt.Appendf(nil, "pid %d in a test: a commit gate\n", os.Getpid()+1),
		0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if renameError := os.Rename(line, turn.taken.holder); renameError != nil {
		test.Fatal(renameError)
	}
	turn.answers(test, "with the gate's token named", false, laneBound)
}

// A second run that joins the line while the first takes its token is given one at once, never made to wait for the
// first to be done. The slot's patience outlasts the test, so its answer can only be the second run's.
func TestARunWaitingBehindOneTakingItsTokenIsGivenOne(test *testing.T) {
	test.Parallel()
	turn := newLaneMidTurn(test, time.Hour)
	turn.stillLooking(test)
	defer joinLineAs(test, turn.inLanes.run.directory, os.Getpid()+2).leave()
	turn.answers(test, "with a second run in line", true, laneBound)
}

// A run stopped between taking its token and naming it holds a slot up for the lanes' patience, and no longer.
func TestARunStoppedTakingItsTokenHoldsASlotOnlySoLong(test *testing.T) {
	test.Parallel()
	const patience = 500 * time.Millisecond
	started := time.Now()
	turn := newLaneMidTurn(test, patience)
	turn.answers(test, "with the gate stopped in line, its token not named", true, laneBound)
	if took := time.Since(started); took < patience {
		test.Errorf("the slot gave its token back after %s, want it to look again for %s first", took, patience)
	}
}

// Lanes given no patience, as every run's are, have the line's, never none: a slot with none would give a second token
// back at its first look.
func TestLanesGivenNoPatienceHaveTheLines(test *testing.T) {
	test.Parallel()
	for _, row := range []struct{ given, want time.Duration }{{0, linePatience}, {time.Hour, time.Hour}} {
		if longest := (&lanes{patience: row.given}).longestUnsure(); longest != row.want {
			test.Errorf("lanes given a patience of %s look again for %s, want %s", row.given, longest, row.want)
		}
	}
}
