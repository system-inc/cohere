//go:build darwin || linux

package main

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// floorOverAnyDisk is a floor, in gigabytes, no disk has free, so a run reads its disk as nearly full.
const floorOverAnyDisk = "1000000000"

// On a disk with less free than the floor a run waits while another holds a token, the pool's other token free, and
// says why, then starts once that one ends. The same run with no floor takes the free token at once.
func TestANearlyFullDiskRunsOneJobAtATime(test *testing.T) {
	test.Parallel()
	pool := newQuietTrimCase(test)
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	// The pool has just looked at its cache, so no run that ends starts a trim that outlives the test.
	if !claimCacheLook(pool.slots, time.Now()) {
		test.Fatal("the pool couldn't stamp its look at the Go cache")
	}
	// What the run starts is this test binary, asked to exit 0 at once.
	environment := append(slices.Clip(pool.environment), lineLookVariable+"=10ms", exitCodeVariable+"=0")
	held, takeSlotError := takeSlot(pool.slots, 2, "a run already going")
	if takeSlotError != nil || held == nil {
		test.Fatalf("taking a token for the test: %v", takeSlotError)
	}
	defer func() {
		if held != nil {
			held.release()
		}
	}()

	roomy, startError := startWaitingRun(test, append(slices.Clip(environment), freeFloorVariable+"=0"), pool.wrapper,
		"exec", "--", executable)
	if startError != nil {
		test.Fatal(startError)
	}
	if waitError := roomy.end(); waitError != nil || strings.Contains(roomy.said(test), "one job at a time") {
		test.Errorf("with no floor the run beside another ended %v and said\n%s", waitError, roomy.said(test))
	}

	full, startError := startWaitingRun(test,
		append(slices.Clip(environment), freeFloorVariable+"="+floorOverAnyDisk), pool.wrapper,
		"exec", "--", executable)
	if startError != nil {
		test.Fatal(startError)
	}
	if !full.waitsInLine(test) {
		test.Fatalf("on a nearly full disk the run never waited for the one going:\n%s", full.said(test))
	}
	if holder := heldBy(pool.slots, 2); holder != "" {
		test.Errorf("the run waiting on a nearly full disk holds the free token: %s", holder)
	}
	held.release()
	held = nil
	if waitError := full.end(); waitError != nil {
		test.Errorf("the run ended %v once the one going had:\n%s", waitError, full.said(test))
	}
	if said := full.said(test); !strings.Contains(said, "under the") ||
		!strings.Contains(said, "so the pool runs one job at a time") {
		test.Errorf("the run doesn't say the disk is why it waited:\n%s", said)
	}
}

// On a nearly full disk the trim waits for no token, every one being held, since it is what makes the room.
func TestATrimOnANearlyFullDiskWaitsForNoToken(test *testing.T) {
	test.Parallel()
	pool := newQuietTrimCase(test)
	pool.environment = append(pool.environment, freeFloorVariable+"="+floorOverAnyDisk)
	for range 2 {
		held, takeSlotError := takeSlot(pool.slots, 2, "a run already going")
		if takeSlotError != nil || held == nil {
			test.Fatalf("taking a token for the test: %v", takeSlotError)
		}
		defer held.release()
	}
	before := pool.size(test)
	pool.run(test, trimCacheVerb)
	if log := pool.log(test); !strings.Contains(log, "trimmed from") || !strings.Contains(log, "it took no token") ||
		pool.size(test) >= before {
		test.Errorf("with every token held the trim left %d of %d bytes and logged:\n%s", pool.size(test), before, log)
	}
	if status := pool.run(test, "status"); !strings.Contains(status, "so the pool runs one job at a time") {
		test.Errorf("steward status doesn't say the disk is nearly full:\n%s", status)
	}
}

// The floor is 50 GB unless the variable names another, a fraction or 0 among them, and anything else is refused.
// Not parallel: it sets the process's own environment.
func TestTheFreeFloorIsReadOrRefused(test *testing.T) {
	for _, row := range []struct {
		value string
		want  int64
	}{{"", 50 << 30}, {"0", 0}, {"0.5", 1 << 29}, {"80", 80 << 30}} {
		test.Setenv(freeFloorVariable, row.value)
		if floor, floorError := freeFloorBytes(); floorError != nil || floor != row.want {
			test.Errorf("%s=%q reads as %d, %v, want %d", freeFloorVariable, row.value, floor, floorError, row.want)
		}
	}
	for _, value := range []string{"-1", "NaN", "50GB"} {
		test.Setenv(freeFloorVariable, value)
		if floor, floorError := freeFloorBytes(); floorError == nil {
			test.Errorf("%s=%q reads as %d, want it refused", freeFloorVariable, value, floor)
		}
	}
}
