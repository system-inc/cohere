package driver

import (
	"fmt"
	"math"
	"runtime/debug"
)

// memoryPolicy is what this process decided about its collector, kept so the summary can say so.
type memoryPolicy struct {
	// environment names the variables that set the collector, when any did, and then nothing else applies.
	environment string
	// available is the memory free for this run when it started, ceiling the limit set from it, and share how many
	// processes of one run divide its half (memoryShareVariable), 1 for a process alone.
	available uint64
	ceiling   uint64
	share     uint64
	// unreadable is why available memory could not be read, which leaves the runtime's defaults.
	unreadable error
	// testBinary is a `go test` process, which keeps the runtime's defaults.
	testBinary bool
	// collecting is a process that answers many records and so lives for all of them (`--stdin-files`): it keeps its
	// ceiling and collects, since a collector that is off buys nothing only while the process dies seconds after the
	// first allocation. Measured on #g6fdvd4's 27 files: 5.1 GB with the collector off against 2.3 GB at 200, in the
	// same time, and 18.6 GB against 4 GB without the shared parses.
	collecting bool
}

// batchCollectorPercent is the collector's percent for a process that answers many records: a heap that may double
// before it is collected, which measured as fast as the collector off.
const batchCollectorPercent = 200

// collectorPercent is the percent the policy sets when it is applied: -1, collection off up to the ceiling, for a
// run that dies soon, and batchCollectorPercent for a process that answers many records.
func (policy memoryPolicy) collectorPercent() int {
	if policy.collecting {
		return batchCollectorPercent
	}
	return -1
}

// namesStdinFiles is whether a command line asks for `--stdin-files`, which is read before the flags are, as the
// collector is set before anything runs. The flag package spells a switch with one dash or two, and with or without a
// value.
func namesStdinFiles(arguments []string) bool {
	for _, argument := range arguments {
		switch argument {
		case "--stdin-files", "-stdin-files", "--stdin-files=true", "-stdin-files=true":
			return true
		}
	}
	return false
}

func (policy memoryPolicy) apply() {
	if policy.ceiling == 0 {
		return
	}
	// The limit first: with collection off and no limit, nothing would bound the heap for the instant
	// between the two calls.
	debug.SetMemoryLimit(int64(min(policy.ceiling, math.MaxInt64)))
	debug.SetGCPercent(policy.collectorPercent())
}

// line is the summary's account of the collector, so a run's memory use is never a surprise.
func (policy memoryPolicy) line() string {
	switch {
	case policy.testBinary:
		return "memory: the collector runs at Go's default, since this is a test binary"
	case policy.environment != "":
		return "memory: the environment sets the collector (" + policy.environment + ")"
	case policy.unreadable != nil:
		return fmt.Sprintf(
			"memory: the collector runs at Go's default, since available memory could not be read (%v)",
			policy.unreadable,
		)
	case policy.collecting:
		return fmt.Sprintf(
			"memory: collector at %d%%, ceiling %s (half of %s available), since this process answers many records",
			batchCollectorPercent,
			gigabytes(policy.ceiling),
			gigabytes(policy.available),
		)
	}
	if policy.share > 1 {
		return fmt.Sprintf(
			"memory: collector off, ceiling %s (half of %s available, shared by %d projects at once)",
			gigabytes(policy.ceiling),
			gigabytes(policy.available),
			policy.share,
		)
	}
	return fmt.Sprintf(
		"memory: collector off, ceiling %s (half of %s available)",
		gigabytes(policy.ceiling),
		gigabytes(policy.available),
	)
}
