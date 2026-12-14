//go:build unix

package main

import (
	"slices"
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

// steppedPackages is the -p a go command started in environment, a step's with the gate's `GOFLAGS`, gets on its own
// line (goShareArguments), or empty.
func steppedPackages(environment []string) string {
	return strings.Join(goShareArguments(gateEnvironment(environment), []string{"vet"})[1:], " ")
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
	if flags, packages, threads := steppedVariable(vet, "GOFLAGS"), steppedPackages(vet),
		steppedVariable(vet, "GOMAXPROCS"); flags != "-buildvcs=false -trimpath" || packages != "-p=2" ||
		threads != "2" {
		test.Errorf("go vet on a full pool ran at %q, %s, on %s threads, want the pool's own share", flags, packages,
			threads)
	}
	for _, token := range held {
		token.release()
	}
	var tests []string
	said := capturedErrors(func() { tests = run.step("the test run") })
	if flags, packages, threads := steppedVariable(tests, "GOFLAGS"), steppedPackages(tests),
		steppedVariable(tests, "GOMAXPROCS"); flags != "-buildvcs=false -trimpath" || packages != "-p=4" ||
		threads != "3" {
		test.Errorf("the tests, once the pool went idle, ran at %q, %s, on %s threads, want three tokens' share, 4 "+
			"packages on 3 threads", flags, packages, threads)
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
	if flags, packages, threads := steppedVariable(vet, "GOFLAGS"), steppedPackages(vet),
		steppedVariable(vet, "GOMAXPROCS"); flags != "-buildvcs=false -trimpath" || packages != "-p=4" ||
		threads != "3" {
		test.Errorf("go vet on an idle pool ran at %q, %s, on %s threads, want three tokens' share", flags, packages,
			threads)
	}
	// The one token borrowing left free goes to the test, so the run after it has to wait in line.
	last, takeSlotError := takeSlot(slots, 4, "the test's run, taking the token left free")
	if takeSlotError != nil || last == nil {
		test.Fatalf("taking the free token: %v", takeSlotError)
	}
	defer last.release()
	ticket, joinQueueError := joinQueue(slots, "a run in line", false)
	if joinQueueError != nil {
		test.Fatal(joinQueueError)
	}
	defer ticket.leave()
	var tests []string
	said := capturedErrors(func() { tests = run.step("the test run") })
	if flags, packages, threads := steppedVariable(tests, "GOFLAGS"), steppedPackages(tests),
		steppedVariable(tests, "GOMAXPROCS"); flags != "-buildvcs=false -trimpath" || packages != "-p=2" ||
		threads != "2" {
		test.Errorf("the tests, with someone waiting, ran at %q, %s, on %s threads, want the run's own share", flags,
			packages, threads)
	}
	if !strings.Contains(said, "the pool is busy now, so the test run gives back 2 borrowed tokens") {
		test.Errorf("the run did not say it gave its borrowed tokens back:\n%s", said)
	}
}

// Two runs holding different slots hand their commands one environment: the slot reaches no child, which reads only
// that a token is held (heldTokenValue), so a test that reads it, or anything the share sets, replays from Go's cache
// whichever slot its run held (#h99gvfj). The two runs step with someone in line, so neither borrows and both are at
// the pool's own share.
// Not parallel: a step may write the package-wide streams.
func TestTwoRunsOnDifferentSlotsHandTheirCommandsOneEnvironment(test *testing.T) {
	slots := test.TempDir()
	shape := poolShape{tokens: 4, packages: 2, threads: 2}
	runs := []*tokenRun{}
	for range 2 {
		held, takeSlotError := takeSlot(slots, shape.tokens, "a run on its own slot")
		if takeSlotError != nil || held == nil {
			test.Fatalf("taking a slot: %v", takeSlotError)
		}
		test.Cleanup(held.release)
		runs = append(runs, &tokenRun{directory: slots, shape: shape, held: held, what: "a run on its own slot"})
	}
	if runs[0].held.number == runs[1].held.number {
		test.Fatalf("both runs hold slot %d", runs[0].held.number)
	}
	ticket, joinQueueError := joinQueue(slots, "a run in line", false)
	if joinQueueError != nil {
		test.Fatal(joinQueueError)
	}
	test.Cleanup(ticket.leave)
	first, second := runs[0].step(""), runs[1].step("")
	// Only what differs is said, since the rest is this process's own environment.
	if onlyFirst, onlySecond := slices.DeleteFunc(slices.Clone(first), func(variable string) bool {
		return slices.Contains(second, variable)
	}), slices.DeleteFunc(slices.Clone(second), func(variable string) bool {
		return slices.Contains(first, variable)
	}); len(onlyFirst)+len(onlySecond) > 0 || !slices.Equal(first, second) {
		test.Errorf("slot %d's run hands its commands %q where slot %d's hands %q", runs[0].held.number, onlyFirst,
			runs[1].held.number, onlySecond)
	}
	if held := environmentValue(first, heldTokenVariable); held != heldTokenValue {
		test.Errorf("a token's run hands its commands %s=%q, want %q", heldTokenVariable, held, heldTokenValue)
	}
}
