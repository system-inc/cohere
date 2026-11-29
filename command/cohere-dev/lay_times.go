package main

import (
	"strings"
	"time"
)

// layTimes is each part of one lay with its seconds, in order, for the account's one line of them (`lay parts`).
type layTimes struct {
	parts []string
}

// timed runs part, the part of the lay named name, and keeps its seconds whether it failed or not.
func (times *layTimes) timed(name string, part func() error) error {
	started := time.Now()
	partError := part()
	times.parts = append(times.parts, name+" "+integrateJobSeconds(time.Since(started)))
	return partError
}

// String is the parts as the account line says them.
func (times *layTimes) String() string {
	return strings.Join(times.parts, ", ")
}
