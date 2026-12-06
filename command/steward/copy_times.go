package main

import (
	"strings"
	"time"
)

// copyTimes is each part of one copy with its seconds, in order, for the account's one line of them (`lay parts`).
type copyTimes struct {
	parts []string
}

// timed runs part, the part of the copy named name, and keeps its seconds whether it failed or not.
func (times *copyTimes) timed(name string, part func() error) error {
	started := time.Now()
	partError := part()
	times.took(name, time.Since(started))
	return partError
}

// took keeps spent as the seconds of the part named name, measured by its caller: a part run beside another on
// another goroutine, which can't keep its seconds in times while the other keeps its own.
func (times *copyTimes) took(name string, spent time.Duration) {
	times.parts = append(times.parts, name+" "+integrateJobSeconds(spent))
}

// String is the parts as the account line says them.
func (times *copyTimes) String() string {
	return strings.Join(times.parts, ", ")
}
