//go:build darwin || linux

package main

import (
	"bufio"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// refusedGroups are the groups no signal may reach: 1, whose signal is `kill(-1)` and reaches every process this
// account owns, 0, the signaller's own group, -1, a single process named as a group, and cohere-dev's own group.
func refusedGroups() []int {
	return []int{0, 1, -1, syscall.Getpgrp()}
}

// A group signal refuses the account and cohere-dev's own group before it sends anything: a group of 1 or less, or
// the group cohere-dev runs in, is refused by groupRefusal and by signalGroup with words naming it. Signal 0 sends
// nothing even where a refusal failed, so this test can't stop a process however its guard is broken. A group no
// process has, 2 billion, is not refused, and is never signalled here.
func TestAGroupSignalRefusesTheAccountAndItsOwnGroup(test *testing.T) {
	test.Parallel()
	for _, group := range refusedGroups() {
		refusal := groupRefusal(group)
		if refusal == nil || !strings.Contains(refusal.Error(), strconv.Itoa(group)) {
			test.Errorf("groupRefusal(%d) is %v, want a refusal naming the group", group, refusal)
		}
		if signalError := signalGroup(group, 0); signalError == nil {
			test.Errorf("signalGroup(%d, 0) was not refused", group)
		}
	}
	if refusal := groupRefusal(2_000_000_000); refusal != nil {
		test.Errorf("a group no process has is refused: %v", refusal)
	}
}

// Asking whether a refused group is alive asks nothing, reads it as empty, so no caller goes on to signal it, and
// says why on the stream it is handed.
func TestAskingWhetherARefusedGroupIsAliveSaysWhyAndReadsItEmpty(test *testing.T) {
	test.Parallel()
	for _, group := range refusedGroups() {
		written := &strings.Builder{}
		errorStream := bufio.NewWriter(written)
		alive := groupAlive(group, errorStream)
		if flushError := errorStream.Flush(); flushError != nil {
			test.Fatal(flushError)
		}
		said := written.String()
		if alive {
			test.Errorf("groupAlive(%d) is true, want a refused group read as empty", group)
		}
		if !strings.HasPrefix(said, "cohere-dev: not asking whether a group is alive: process group "+
			strconv.Itoa(group)+" ") {
			test.Errorf("groupAlive(%d) said %q, want its refusal named", group, said)
		}
	}
}
