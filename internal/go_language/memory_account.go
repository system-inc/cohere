package go_language

import (
	"math"
	"runtime/metrics"
	"strings"

	"github.com/system-inc/cohere/internal/go_language/contract"
)

// unreadableMemoryBound is the memory limit cohere-go sets when available memory could not be read, as a bound alone:
// the driver's policy then leaves Go's defaults, no limit and the collector at its default percent, and nothing
// else would stop a load that holds more than expected short of the machine. It is 8 GiB, Kirk's on #4thngsd
// (2026-11-07, "I have 128 GB unified"). It was 5 GiB, and near it the runtime spends CPU returning memory to the
// system and taking it back. Measured as a cap under the policy on a cold run of cohere's root, cohere-go alone, three
// interleaved rounds each, in the slot of 2026-11-07 14:00 (main 4e142795, load 11 to 20):
//
//	policy and a 5 GiB cap:  36.5 to 40.8s user, 5.93 to 6.37s wall, 5.6 GB peak
//	policy and an 8 GiB cap: 34.2 to 35.5s user, 5.37 to 5.57s wall, 8.5 GB peak
const unreadableMemoryBound int64 = 8 << 30

// collectorVariables are the environment variables that set Go's collector, the ones the driver's memory
// policy reads (internal/driver/memory.go).
var collectorVariables = []string{"GOGC", "GOMEMLIMIT"}

// decideMemory says what memory limit cohere-go runs under and where it came from, for the types record, and sets a
// limit only when the driver's policy set none for want of a reading.
//
// cohere-go is the cohere binary run as a child, so it inherits the driver's policy (#nvv3bjy): collection off, under a
// ceiling at half the memory available when the run started. That ceiling is the limit from the first allocation, and
// cohere-go never sets it again: collection is limit-driven, nothing collected until the heap nears it, and the extra
// builds run side by side as far as the width's budget holds them under it (buildsWidth). Half of what is available,
// rather than a share of the machine, is what lets runs start one after another: each takes at most half of what was
// free when it started, so the next one sizes itself to what is left. It is no promise between runs started together,
// which each count the same memory, nor of one the driver's policy lifts past its half, which first asks what is free
// by then.
//
// Measured against a fixed 8 GiB cap that only ever lowered the ceiling, under which the builds ran one at a time
// unless the cap was the limit, and the host's own load collected at 8 GiB on a machine with room past it (#jrr6a5x,
// a land-shaped darwin/arm64 build of cohere's root, 6 rounds a side, rotated):
//
//	Monkee, 10 cores, 16 GB, 11.5 GB available: 5.585 to 5.055 s wall (p 0.004), 3 builds at once under the same
//	                                            5.4 GiB limit the cap's run took one at a time, the same 5.5 GiB peak,
//	                                            no swap, 2.5 s more user
//	an EPYC at 16 and at 64 threads:            0.28 s faster at each, collecting nothing while it works
//	a MacBook under its owner's load:           level within wide ranges, 7 builds at once under a 34.1 GiB limit
//
// The live set cohere's root holds, with check/checker's copy of x/tools' action graph letting go of a result once its
// last reader has run, peaks at about 4.5 GB, which the limit on a 16 GB machine still holds. A repository whose live
// heap passes half the limit is handed to Go's own collector under a higher one by the driver's policy, as any cohere
// run is (#hescjc6), since holding it to this limit made the runtime collect hard, up to about half the CPU. The
// builds' width was decided under the limit named here and stays, and the lint record says what the limit was raised to
// (raisedMemoryLimit).
//
// When available memory could not be read the policy leaves Go's defaults: no limit, and the collector at its default
// percent. unreadableMemoryBound is set then as a bound alone, and the collector keeps running as it would.
//
// `GOGC` or `GOMEMLIMIT` in the environment wins, read exactly as the driver's policy reads it, by presence:
// whoever set either has decided about the collector, and cohere-go steps aside.
//
// lookupEnvironment is os.LookupEnv and setMemoryLimit is debug.SetMemoryLimit outside a test. availableBytes is
// the memory the driver's policy read as available in this process, 0 when it could not, and share how many
// project children of one cohere run divide its half, which the policy has already divided the limit by, 1 for a run
// of one project (command/cohere's memoryShareVariable).
func decideMemory(
	lookupEnvironment func(string) (string, bool),
	setMemoryLimit func(int64) int64,
	availableBytes uint64,
	share uint64,
) contract.Memory {
	// A negative limit reads the current one without changing it.
	current := setMemoryLimit(-1)
	var set []string
	for _, name := range collectorVariables {
		if value, present := lookupEnvironment(name); present {
			set = append(set, name+"="+value)
		}
	}
	if len(set) > 0 {
		limit := current
		if limit == math.MaxInt64 {
			limit = 0
		}
		return contract.Memory{
			LimitBytes:  limit,
			Source:      contract.MemorySourceEnvironment,
			Environment: strings.Join(set, " "),
		}
	}
	// No limit with nothing in the environment is the policy's answer to memory it could not read.
	if current == math.MaxInt64 {
		setMemoryLimit(unreadableMemoryBound)
		return contract.Memory{
			LimitBytes: unreadableMemoryBound,
			Source:     contract.MemorySourceUnreadable,
		}
	}
	return contract.Memory{
		LimitBytes:     current,
		Source:         contract.MemorySourceAvailable,
		AvailableBytes: availableBytes,
		SharedBy:       sharedBy(share),
	}
}

// sharedBy is share as the record writes it: absent, 0, for a process alone.
func sharedBy(share uint64) uint64 {
	if share <= 1 {
		return 0
	}
	return share
}

// raisedMemoryLimit is the limit the driver's policy raised this process to, once it kept more than half of the one in
// memory, and 0 for a process still under that one, or whose limit was never the policy's.
func raisedMemoryLimit(memory *contract.Memory, current uint64) uint64 {
	if memory == nil || memory.Source != contract.MemorySourceAvailable ||
		current <= uint64(max(memory.LimitBytes, 0)) {
		return 0
	}
	return current
}

// currentMemoryLimit is the limit the runtime holds the process under as this is asked, 0 when it reports none.
func currentMemoryLimit() uint64 {
	samples := []metrics.Sample{{Name: "/gc/gomemlimit:bytes"}}
	metrics.Read(samples)
	if samples[0].Value.Kind() != metrics.KindUint64 {
		return 0
	}
	return samples[0].Value.Uint64()
}
