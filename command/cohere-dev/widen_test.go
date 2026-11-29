//go:build unix

package main

import (
	"strings"
	"testing"
)

// steppedVariable is the value environment, a step's with the gate's `GOFLAGS`, gives a variable, or empty.
func steppedVariable(environment []string, name string) string {
	for _, variable := range gateEnvironment(environment) {
		if value, found := strings.CutPrefix(variable, name+"="); found {
			return value
		}
	}
	return ""
}

// A run that took its token on a full pool runs its first command on its own share, and once the pool goes idle its
// next command runs wider, borrowing all but one free token (#fvbwfvh). With the share fixed when the run took its
// token, the tests ran at the narrow share with three tokens idle.
// Not parallel: a step writes the package-wide streams, which the test reads.
func TestARunWidensWhenThePoolGoesIdleBetweenItsCommands(test *testing.T) {
	slots := test.TempDir()
	own, takeSlotError := takeSlot(slots, 4, "the run being stepped")
	if takeSlotError != nil || own == nil {
		test.Fatalf("taking the run's token: %v", takeSlotError)
	}
	defer own.release()
	held := []*heldSlot{}
	for range 3 {
		token, takeSlotError := takeSlot(slots, 4, "the test's run, filling the pool")
		if takeSlotError != nil || token == nil {
			test.Fatalf("filling the pool: %v", takeSlotError)
		}
		held = append(held, token)
	}
	run := &tokenRun{directory: slots, shape: poolShape{tokens: 4, packages: 2, threads: 2}, held: own,
		what: "the run being stepped"}
	defer run.giveBack()
	vet := run.step("go vet")
	if flags, threads := steppedVariable(vet, "GOFLAGS"), steppedVariable(vet, "GOMAXPROCS"); flags !=
		"-p=2 -buildvcs=false -trimpath" || threads != "2" {
		test.Errorf("go vet on a full pool ran at %q on %s threads, want the pool's own share", flags, threads)
	}
	for _, token := range held {
		token.release()
	}
	var tests []string
	said := capturedErrors(func() { tests = run.step("the test run") })
	if flags, threads := steppedVariable(tests, "GOFLAGS"), steppedVariable(tests, "GOMAXPROCS"); flags !=
		"-p=4 -buildvcs=false -trimpath" || threads != "3" {
		test.Errorf("the tests, once the pool went idle, ran at %q on %s threads, want three tokens' share, 4 "+
			"packages on 3 threads", flags, threads)
	}
	if !strings.Contains(said, "the pool went idle, so the test run borrows") {
		test.Errorf("the run did not say its tests widened:\n%s", said)
	}
}

// A run that borrowed on an idle pool gives the tokens back at its next command once someone waits, so the waiter
// starts then rather than after the whole run, and the run's next command runs on its own share (#fvbwfvh).
// Not parallel: a step writes the package-wide streams, which the test reads.
func TestARunGivesBorrowedTokensBackToAWaiterBetweenItsCommands(test *testing.T) {
	slots := test.TempDir()
	own, takeSlotError := takeSlot(slots, 4, "the run being stepped")
	if takeSlotError != nil || own == nil {
		test.Fatalf("taking the run's token: %v", takeSlotError)
	}
	defer own.release()
	run := &tokenRun{directory: slots, shape: poolShape{tokens: 4, packages: 2, threads: 2}, held: own,
		what: "the run being stepped"}
	defer run.giveBack()
	var vet []string
	capturedErrors(func() { vet = run.step("go vet") })
	if flags, threads := steppedVariable(vet, "GOFLAGS"), steppedVariable(vet, "GOMAXPROCS"); flags !=
		"-p=4 -buildvcs=false -trimpath" || threads != "3" {
		test.Errorf("go vet on an idle pool ran at %q on %s threads, want three tokens' share", flags, threads)
	}
	// The one token borrowing left free goes to the test, so the run after it has to wait in line.
	last, takeSlotError := takeSlot(slots, 4, "the test's run, taking the token left free")
	if takeSlotError != nil || last == nil {
		test.Fatalf("taking the free token: %v", takeSlotError)
	}
	defer last.release()
	ticket, joinQueueError := joinQueue(slots)
	if joinQueueError != nil {
		test.Fatal(joinQueueError)
	}
	defer ticket.leave()
	var tests []string
	said := capturedErrors(func() { tests = run.step("the test run") })
	if flags, threads := steppedVariable(tests, "GOFLAGS"), steppedVariable(tests, "GOMAXPROCS"); flags !=
		"-p=2 -buildvcs=false -trimpath" || threads != "2" {
		test.Errorf("the tests, with someone waiting, ran at %q on %s threads, want the run's own share", flags,
			threads)
	}
	if !strings.Contains(said, "the pool is busy now, so the test run gives back 2 borrowed tokens") {
		test.Errorf("the run did not say it gave its borrowed tokens back:\n%s", said)
	}
}
