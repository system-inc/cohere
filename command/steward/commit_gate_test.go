//go:build unix

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// A commit gate's ticket goes ahead of every other run's in line, and the gates among themselves keep the order they
// arrived in, so no run that is not a gate ever stands ahead of one (#ga69426). A ticket an older steward wrote, named
// with no mark and holding nothing, reads as any other run's. Each run a gate went ahead of names it, and steward
// status says which waiters are gates.
func TestCommitGatesGoAheadOfEveryOtherRunInTheOrderTheyArrived(test *testing.T) {
	test.Parallel()
	slots := test.TempDir()
	type waiter struct {
		name       string
		commitGate bool
	}
	arrivals := []waiter{
		{"the first run", false},
		{"an older steward's run", false},
		{"the first gate", true},
		{"the second gate", true},
		{"the last run", false},
	}
	tickets := map[string]*queueTicket{}
	for _, arrival := range arrivals {
		if arrival.name == "an older steward's run" {
			tickets[arrival.name] = olderStewardTicket(test, slots)
			continue
		}
		ticket, joinQueueError := joinQueue(slots, arrival.name, arrival.commitGate)
		if joinQueueError != nil {
			test.Fatal(joinQueueError)
		}
		test.Cleanup(ticket.leave)
		tickets[arrival.name] = ticket
	}
	served := []string{"the first gate", "the second gate", "the first run", "an older steward's run", "the last run"}
	for want, name := range served {
		place, placeError := tickets[name].place()
		if placeError != nil {
			test.Fatal(placeError)
		}
		if place.ahead != want || place.waiting != len(served) {
			test.Errorf("%s stands %s in line of %d, want %s of %d", name, ordinal(place.ahead+1), place.waiting,
				ordinal(want+1), len(served))
		}
		passedBy := slices.Sorted(func(yield func(string) bool) {
			for _, line := range place.passedBy {
				if !yield(line) {
					return
				}
			}
		})
		wantPassed := 0
		if name == "the first run" || name == "an older steward's run" {
			wantPassed = 2
		}
		if len(passedBy) != wantPassed ||
			(wantPassed == 2 && (!strings.HasSuffix(passedBy[0], ", a commit gate: the first gate") ||
				!strings.HasSuffix(passedBy[1], ", a commit gate: the second gate"))) {
			test.Errorf("%s says it was passed by %q, want %d gates named", name, passedBy, wantPassed)
		}
	}
	line := waiters(slots)
	if len(line) != len(served) || !strings.HasSuffix(line[0], ", a commit gate: the first gate") ||
		strings.Contains(line[2], "commit gate") || strings.Contains(line[2], "the first run") {
		test.Errorf("steward status lists the line as %q, want the gates first, named as gates", line)
	}
}

// olderStewardTicket puts a ticket in slots' line as a steward that predates the commit gates writes one: named by its
// arrival and a pid alone, holding nothing, and locked while it waits. It stays in line until the test ends.
func olderStewardTicket(test *testing.T, slots string) *queueTicket {
	test.Helper()
	queue := queueDirectory(slots)
	if createDirectoryError := os.MkdirAll(queue, 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	path := filepath.Join(queue, fmt.Sprintf("%020d-%d", time.Now().UnixNano(), os.Getpid()+1))
	file, openError := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o644)
	if openError != nil {
		test.Fatal(openError)
	}
	if taken, tryLockFileError := tryLockFile(file); !taken {
		test.Fatalf("locking the older steward's ticket: %v", tryLockFileError)
	}
	ticket := &queueTicket{file: file, path: path}
	test.Cleanup(ticket.leave)
	return ticket
}

// A commit gate that arrives after another run is already waiting takes the next token freed, and the run it went
// ahead of says so, naming it, so a person reading why that run waited sees (#ga69426). On a one-token pool the test
// holds the token, a run and then a gate wait for it, and the test lets it go: the gate runs first.
func TestACommitGateTakesTheNextTokenFreedAndTheRunItPassedSaysSo(test *testing.T) {
	test.Parallel()
	wrapper := cohereDevBinary(test)
	home := privatePool(test)
	slots := filepath.Join(userCacheDirectoryIn(home), "cohere", "test-slots")
	environment := append(outsideThePool(os.Environ()), homeVariable+"="+home, tokensVariable+"=1",
		lineLookVariable+"=10ms", commitGateBorrowsAllVariable+"=")
	held, takeSlotError := takeSlot(slots, 1, "the test, holding the token")
	if takeSlotError != nil || held == nil {
		test.Fatalf("taking the token: %v", takeSlotError)
	}
	// Once, so a test that fails early still frees it, and one that frees it never removes the next holder's line.
	releaseHeld := sync.OnceFunc(held.release)
	test.Cleanup(releaseHeld)
	scratch := test.TempDir()
	log, release := filepath.Join(scratch, "log"), filepath.Join(scratch, "release")
	// Each says it started, then holds its token until the test lets it go.
	script := func(name string) []string {
		return []string{"sh", "-c", "echo '" + name + "' >> '" + log + "'; while [ ! -e '" + release +
			"' ]; do sleep 0.05; done"}
	}
	other, startError := startWaitingRun(test, environment, wrapper, append([]string{"exec", "--"},
		script("the other run")...)...)
	if startError != nil {
		test.Fatal(startError)
	}
	if !other.waitsInLine(test) {
		test.Fatalf("the other run never waited in line:\n%s", other.said(test))
	}
	gate, startError := startWaitingRun(test, environment, wrapper, append([]string{"exec", commitGateFlag, "--"},
		script("the commit gate")...)...)
	if startError != nil {
		test.Fatal(startError)
	}
	if !gate.waitsInLine(test) || !strings.Contains(gate.said(test), "1st in line of 2 waiting") {
		test.Fatalf("the gate did not wait first in line:\n%s", gate.said(test))
	}
	passed := func() bool {
		return strings.Contains(other.said(test), "a commit gate arrived after this run and goes ahead of it in line")
	}
	for deadline := time.Now().Add(waiterBound); !passed() && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	if said := other.said(test); !passed() || !strings.Contains(said, ", a commit gate: sh -c echo 'the commit gate'") {
		test.Errorf("the run the gate went ahead of did not say so, naming it:\n%s", said)
	}
	releaseHeld()
	for deadline := time.Now().Add(waiterBound); len(readMaybeMissing(test, log)) == 0; {
		if time.Now().After(deadline) {
			test.Fatal("neither run started once the token was freed")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if writeError := os.WriteFile(release, nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	for name, run := range map[string]*waitingRun{"the gate": gate, "the other run": other} {
		if endError := run.end(); endError != nil {
			test.Errorf("%s failed: %v\n%s", name, endError, run.said(test))
		}
	}
	if started := strings.Fields(strings.ReplaceAll(string(readMaybeMissing(test, log)), " ", "_")); !slices.Equal(
		started,
		[]string{"the_commit_gate", "the_other_run"},
	) {
		test.Errorf("the runs started in the order %q, want the gate first", started)
	}
}

// A steward a commit gate starts is not a gate: the mark is a flag, never handed down (#ga69426). A steward started
// beneath the gate's token runs inside its share and joins no line; this one is started outside that share, the token
// variable taken out of the gate's environment, and must wait in line as any run does, behind a run that arrived
// before it. On a two-token pool the test holds both tokens, frees one for the gate, and lets the gate start its
// child once another run waits in line.
func TestAStewardACommitGateStartsIsNotAGate(test *testing.T) {
	test.Parallel()
	wrapper := cohereDevBinary(test)
	home := privatePool(test)
	slots := filepath.Join(userCacheDirectoryIn(home), "cohere", "test-slots")
	environment := append(outsideThePool(os.Environ()), homeVariable+"="+home, tokensVariable+"=2",
		lineLookVariable+"=10ms", commitGateBorrowsAllVariable+"=")
	releases := []func(){}
	for range 2 {
		token, takeSlotError := takeSlot(slots, 2, "the test, holding a token")
		if takeSlotError != nil || token == nil {
			test.Fatalf("taking a token: %v", takeSlotError)
		}
		// Once, so a test that fails early still frees it, and one that frees it never removes the next holder's line.
		release := sync.OnceFunc(token.release)
		test.Cleanup(release)
		releases = append(releases, release)
	}
	scratch := test.TempDir()
	child, release := filepath.Join(scratch, "child"), filepath.Join(scratch, "release")
	gate, startError := startWaitingRun(test, environment, wrapper, "exec", commitGateFlag, "--", "sh", "-c",
		"while [ ! -e '"+child+"' ]; do sleep 0.05; done; env -u "+heldTokenVariable+" '"+wrapper+"' exec -- true")
	if startError != nil {
		test.Fatal(startError)
	}
	if !gate.waitsInLine(test) {
		test.Fatalf("the gate never waited in line:\n%s", gate.said(test))
	}
	releases[0]()
	took := func() bool { return strings.Contains(gate.said(test), "steward: took token ") }
	for deadline := time.Now().Add(waiterBound); !took() && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	if !took() {
		test.Fatalf("the gate never took the token freed for it:\n%s", gate.said(test))
	}
	other, startError := startWaitingRun(test, environment, wrapper, "exec", "--", "sh", "-c",
		"while [ ! -e '"+release+"' ]; do sleep 0.05; done")
	if startError != nil {
		test.Fatal(startError)
	}
	if !other.waitsInLine(test) {
		test.Fatalf("the other run never waited in line:\n%s", other.said(test))
	}
	if writeError := os.WriteFile(child, nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	// The child says its place in the gate's output, which it writes to.
	placed := func() bool { return strings.Contains(gate.said(test), " in line of 2 waiting") }
	for deadline := time.Now().Add(waiterBound); !placed() && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	if said := gate.said(test); !strings.Contains(said, "2nd in line of 2 waiting") {
		test.Errorf("the gate's child did not wait behind the run that arrived before it:\n%s", said)
	}
	for _, entry := range listMaybeMissing(test, queueDirectory(slots)) {
		if strings.HasPrefix(entry.Name(), commitGateTicketMark) {
			test.Errorf("a gate's ticket is in line, %s, while only the gate's child and another run wait",
				entry.Name())
		}
	}
	releases[1]()
	if writeError := os.WriteFile(release, nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	for name, run := range map[string]*waitingRun{"the gate": gate, "the other run": other} {
		if endError := run.end(); endError != nil {
			test.Errorf("%s failed: %v\n%s", name, endError, run.said(test))
		}
	}
}

// With commitGateBorrowsAllVariable on, a commit gate that finds the pool idle borrows every free token; off, or set
// to anything else, it borrows every one but one, as every run does, and a run that is not a gate borrows every one
// but one either way (#ga69426).
// Not parallel: it sets the variable, and a step writes the package-wide streams.
func TestOnlyACommitGateAllowedToBorrowsEveryFreeToken(test *testing.T) {
	for _, row := range []struct {
		setting    string
		commitGate bool
		want       int
	}{
		{commitGateBorrowsAllOn, true, 3},
		{commitGateBorrowsAllOn, false, 2},
		{"", true, 2},
		{"", false, 2},
		{"yes", true, 2},
	} {
		test.Setenv(commitGateBorrowsAllVariable, row.setting)
		slots := test.TempDir()
		own, takeSlotError := takeSlot(slots, 4, "the run being stepped")
		if takeSlotError != nil || own == nil {
			test.Fatalf("taking the run's token: %v", takeSlotError)
		}
		run := &tokenRun{directory: slots, shape: poolShape{tokens: 4, packages: 2, threads: 2}, held: own,
			what: "the run being stepped", commitGate: row.commitGate}
		capturedErrors(func() { run.step("") })
		if len(run.borrowed) != row.want {
			test.Errorf("with %s=%q, a run whose commit gate is %t borrowed %d of an idle pool's 3 free tokens, "+
				"want %d", commitGateBorrowsAllVariable, row.setting, row.commitGate, len(run.borrowed), row.want)
		}
		run.giveBack()
		own.release()
	}
}
