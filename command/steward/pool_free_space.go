package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

// The pool runs one job at a time while the disk is nearly full (#7gxem33).
//
// The Go cache's trim can't be the last guard of a disk: it spares what any build used in the last two hours
// (cacheTrimSpare), and on the night of 2026-12-21 those two hours held 132 GB against a 64 GB cap. So a run that would
// start while the volume of the pool's directory, which the Go cache shares (poolGuards), has less free than the floor
// waits until no other run holds a token. The jobs then write one after another, and the trim, which waits for no
// token under the floor, takes out what they leave behind. A run already going keeps going, and the first in line is
// still first, a commit gate ahead of the rest.

// freeFloorVariable sets the free space the pool runs one job at a time under, in gigabytes, a fraction allowed, and 0
// for no floor.
const freeFloorVariable = "COHERE_DEV_FREE_FLOOR_GB"

// defaultFreeFloorGigabytes is the floor, the free space AhraOS starts no new lane under (os.disk.free_floor_gib), so
// the machine's writers slow down together.
const defaultFreeFloorGigabytes = 50

// errorDiskNearlyFull is why a waiter that leaves the line on a nearly full disk took no token (waitInLine).
var errorDiskNearlyFull = errors.New("the disk is nearly full")

// freeFloorBytes is the floor freeFloorVariable sets, or the default's.
func freeFloorBytes() (int64, error) {
	value := os.Getenv(freeFloorVariable)
	if value == "" {
		return defaultFreeFloorGigabytes << 30, nil
	}
	parsed, parseError := strconv.ParseFloat(value, 64)
	if parseError != nil || !(parsed >= 0) {
		return 0, fmt.Errorf("%s is %q, want a number of gigabytes, 0 for no floor", freeFloorVariable, value)
	}
	return int64(min(parsed, float64(1<<33)) * (1 << 30)), nil
}

// freeSpaceHold says why the pool runs one job at a time now, that the volume holding directory has less free than
// floor, or nothing while it has room or there is no floor.
func freeSpaceHold(directory string, floor int64) (string, error) {
	if floor == 0 {
		return "", nil
	}
	free, freeSpaceError := freeSpace(directory)
	if freeSpaceError != nil {
		return "", fmt.Errorf("reading the free space of %s: %w", directory, freeSpaceError)
	}
	if free >= floor {
		return "", nil
	}
	return fmt.Sprintf("the disk has %s free, under the %s floor (%s), so the pool runs one job at a time",
		gigabytes(free), gigabytes(floor), freeFloorVariable), nil
}

// anyHeld reports whether any token is held.
func anyHeld(directory string, tokens int) bool {
	for token := 1; token <= tokens; token++ {
		if heldBy(directory, token) != "" {
			return true
		}
	}
	return false
}

// freeSpaceStatus is the free space's line in steward status: why the pool runs one job at a time, or the room it has.
func freeSpaceStatus(directory string) string {
	floor, floorError := freeFloorBytes()
	if floorError != nil {
		return "free space: " + floorError.Error()
	}
	hold, holdError := freeSpaceHold(directory, floor)
	if holdError != nil {
		return "free space: " + holdError.Error()
	}
	if hold != "" {
		return "free space: " + hold
	}
	if floor == 0 {
		return "free space: no floor (" + freeFloorVariable + " is 0)"
	}
	return "free space: over the " + gigabytes(floor) + " floor, under which the pool runs one job at a time"
}
