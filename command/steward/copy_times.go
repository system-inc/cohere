package main

import (
	"strings"
	"time"
)

// copyTimes is each part of one copy with its seconds, in order, for the account's one line of them (`copy parts`).
type copyTimes struct {
	parts []string
}

// timed runs part, the part of the copy named name, and keeps its seconds whether it failed or not.
func (times *copyTimes) timed(name string, part func() error) error {
	started := time.Now()
	partError := part()
	times.parts = append(times.parts, name+" "+integrateJobSeconds(time.Since(started)))
	return partError
}

// String is the parts as the account line says them.
func (times *copyTimes) String() string {
	return strings.Join(times.parts, ", ")
}
