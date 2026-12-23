package driver

import (
	"fmt"
	"io/fs"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/system-inc/cohere/modules/memory_limit"
)

// cohere runs and dies, so the collector mostly buys nothing: memory it frees is handed back to an
// operating system that would reclaim all of it at exit a few seconds later. Measured on a cold ahra run
// (#nvv3bjy, 2026-10-02, interleaved at the same load): the default collector spends about 27% of the
// run's CPU, between the collections themselves (6% by gctrace) and the mark assists and write barriers
// it puts on the allocating goroutines. With collection off the run allocates about 11 GB and keeps it.
//
// So collection is off, under a ceiling at half the memory available when the run starts. Available
// rather than physical, because several cohere runs share one machine (one per worktree, one per agent),
// and ten cold ahra runs would hold 110 GB. Half rather than all, so a run leaves room for whatever starts
// beside it. On a quiet 128 GB machine the ceiling is never reached and nothing is collected; on a 16 GB
// runner it is about 7 GB and the collector wakes late; on a 7 GB runner it collects about as often as the
// default does, and the run never swaps.
//
// `GOGC` or `GOMEMLIMIT` in the environment wins: the runtime has already read it, and the policy steps
// aside. It is not a Cohere.ts key, because it is a property of the machine, not the project.
//
// A process that answers many records, `--stdin-files`, is the exception: it lives for all of them, so its batch turns
// the collector on when it starts (collectForManyRecords), at the same ceiling.
//
// A test binary keeps the default. It is not a run that dies seconds later: it builds graph after graph for
// minutes, and with collection off it would hold every one of them up to the ceiling.
var activeMemoryPolicy = func() memoryPolicy {
	if testing.Testing() {
		return memoryPolicy{testBinary: true}
	}
	return decideMemoryPolicy(os.LookupEnv, availableMemory)
}()

// memoryPolicyApplied is whether ApplyMemoryPolicy set the process's collector, which the report states instead of the
// policy, so a process that was never handed it (a host that embeds a run, and keeps its own collector) is never said
// to have a collector off.
var memoryPolicyApplied atomic.Bool

// ApplyMemoryPolicy sets the process's collector percent and memory limit to the policy decided from the machine. It
// is the binary's to call, once, first in main, and a host whose whole life is a cohere run calls it the same way
// (cohere.ApplyMemoryPolicy): the percent and the limit belong to the process, so a program that embeds a run keeps its
// own and this is never done to it at import or by a run. A test binary's policy sets neither, so no test needs it
// called.
func ApplyMemoryPolicy() {
	activeMemoryPolicy.apply()
	if activeMemoryPolicy.ceiling != 0 {
		memoryPolicyApplied.Store(true)
	}
}

// memoryCollecting is whether a `--stdin-files` batch turned the collector on (collectForManyRecords).
var memoryCollecting atomic.Bool

// memoryLiftedRoom is the room this process was handed to Go's own collector with when it outgrew its ceiling
// (memoryPolicy.choose), as its last collection left it, and 0 while it is under its ceiling.
var memoryLiftedRoom atomic.Uint64

// memoryHighestRoom is the most room memoryLiftedRoom ever held, which putting the process back under its ceiling
// leaves as it is, and 0 for a process that never outgrew its ceiling.
var memoryHighestRoom atomic.Uint64

// collectForManyRecords turns the collector on, at batchCollectorPercent, for a process that answers many records, and
// only where cohere's own memory policy turned it off (ApplyMemoryPolicy): collection off buys nothing only while a
// process dies seconds after it starts, and a batch lives for every record. Measured on #g6fdvd4's 27 files: 5.1 GB
// with the collector off against 2.3 GB at 200, in the same time. A host that embeds runs keeps its own collector,
// since the policy was never applied to it; so does a process whose environment sets `GOGC` or `GOMEMLIMIT`, which the
// policy steps aside for and never applies.
func collectForManyRecords() {
	if !memoryPolicyApplied.Load() {
		return
	}
	debug.SetGCPercent(batchCollectorPercent)
	memoryCollecting.Store(true)
}

// memoryLine is the report's account of this process's collector: the policy's own line when its settings were applied
// or it sets none, and otherwise that the host keeps its own, since the run made no setting it could claim.
func memoryLine() string {
	if activeMemoryPolicy.ceiling != 0 && !memoryPolicyApplied.Load() {
		return "memory: the collector is the host's own, since cohere's memory policy was not applied to this process"
	}
	policy := activeMemoryPolicy
	policy.collecting = memoryCollecting.Load()
	policy.lifted = memoryLiftedRoom.Load()
	return policy.line()
}

// processMemory is what this process's run says of its memory, or nil where cohere's policy set nothing: the
// environment sets the collector, available memory could not be read, or a host keeps its own collector.
func processMemory() *memoryUse {
	if activeMemoryPolicy.ceiling == 0 || !memoryPolicyApplied.Load() {
		return nil
	}
	return activeMemoryPolicy.use(memoryHighestRoom.Load())
}

// memoryCeilingFraction is the share of available memory one run may take before collecting.
const memoryCeilingFraction = 0.5

// memoryShareVariable is how many processes one cohere run starts at once to share its half of available memory, set
// by a run that checks several projects on each Go and TypeScript project child it starts (projectMemoryShares), and
// inherited by the child's own cohere-go (#jrr6a5x). Each process that reads it takes its half divided by it, so the
// heavy project children one run holds at once stay within that run's half together, and a run never piles into
// itself. Runs other minds start are not counted:
// each reads what is available as it starts, and holds what it needs, not its ceiling (#jrr6a5x's rows, five cold
// runs at once at 10 GiB each under a 34 GiB ceiling). Only cohere's own parent writes it, so a value that is not a
// whole number of at least 1 is read as no share.
const memoryShareVariable = "COHERE_MEMORY_SHARE"

// memoryShare is how many processes share this run's half, from memoryShareVariable, 1 when none is named.
func memoryShare(lookupEnvironment func(string) (string, bool)) uint64 {
	value, present := lookupEnvironment(memoryShareVariable)
	if !present {
		return 1
	}
	share, parseError := strconv.ParseUint(value, 10, 64)
	if parseError != nil || share < 1 {
		return 1
	}
	return share
}

func decideMemoryPolicy(lookupEnvironment func(string) (string, bool), available func() (uint64, error)) memoryPolicy {
	var set []string
	for _, name := range []string{"GOGC", "GOMEMLIMIT"} {
		if value, ok := lookupEnvironment(name); ok {
			set = append(set, name+"="+value)
		}
	}
	if len(set) > 0 {
		return memoryPolicy{environment: strings.Join(set, " ")}
	}
	bytes, availableError := available()
	if availableError != nil {
		return memoryPolicy{unreadable: availableError}
	}
	if bytes == 0 {
		return memoryPolicy{unreadable: fmt.Errorf("it read as zero")}
	}
	share := memoryShare(lookupEnvironment)
	return memoryPolicy{
		available:     bytes,
		share:         share,
		ceiling:       uint64(float64(bytes) * memoryCeilingFraction / float64(share)),
		readAvailable: available,
	}
}

// darwinAvailableMemory is free pages, plus file-backed pages (the cache the kernel drops before anything
// else), plus purgeable ones, which is what Activity Monitor counts as not in use. vm_stat's free plus
// inactive would need host_statistics64, out of reach of a binary built without cgo, and it would count
// inactive anonymous pages too, which come back only by compressing or swapping them.
func darwinAvailableMemory(pageSize, free, fileBacked, purgeable uint64) uint64 {
	return pageSize * (free + fileBacked + purgeable)
}

// linuxAvailableMemoryFrom reads /proc/meminfo, and the limit this process runs under with the usage of
// the cgroup that states it, from system, a Linux root. The limit is the smallest on the path from the
// process's own cgroup up, not the root's: without a cgroup namespace, as in a Loom unit, the root
// states none and the unit's limit sits above the process's leaf (memory_limit).
func linuxAvailableMemoryFrom(system fs.FS) (uint64, error) {
	meminfo, readError := fs.ReadFile(system, "proc/meminfo")
	if readError != nil {
		return 0, readError
	}
	limit, limitError := memory_limit.ReadFs(system)
	if limitError != nil {
		return 0, fmt.Errorf("reading the cgroup's memory limit: %w", limitError)
	}
	var cgroup linuxCgroupMemory
	if limit.Source != memory_limit.NoLimit {
		// Ignored: a usage file that can't be read leaves the whole limit as room, as
		// linuxAvailableMemory reads empty contents.
		usage, _ := fs.ReadFile(system, limit.UsageFile())
		maximum := []byte(strconv.FormatUint(limit.Bytes, 10))
		switch limit.Source {
		case memory_limit.CgroupV2:
			cgroup.v2Maximum, cgroup.v2Current = maximum, usage
		case memory_limit.CgroupV1:
			cgroup.v1Limit, cgroup.v1Usage = maximum, usage
		}
	}
	return linuxAvailableMemory(meminfo, cgroup)
}

// linuxCgroupMemory is what a cgroup says about this process's memory, each as a file's text: the
// limit and the usage of the cgroup that states it, both missing where none does and the other
// version's pair missing always.
type linuxCgroupMemory struct {
	v2Maximum, v2Current []byte // memory.max, memory.current
	v1Limit, v1Usage     []byte // memory/memory.limit_in_bytes, memory/memory.usage_in_bytes
}

// linuxAvailableMemory is MemAvailable from /proc/meminfo, lowered to the room left under the cgroup's
// limit when one applies, since Go reads no cgroup limit for memory and a container is killed at its
// limit long before the host runs short.
func linuxAvailableMemory(meminfo []byte, cgroup linuxCgroupMemory) (uint64, error) {
	var available uint64
	found := false
	for line := range strings.SplitSeq(string(meminfo), "\n") {
		rest, ok := strings.CutPrefix(line, "MemAvailable:")
		if !ok {
			continue
		}
		kilobytes, parseError := strconv.ParseUint(
			strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(rest), "kB")),
			10,
			64,
		)
		if parseError != nil {
			return 0, fmt.Errorf("reading MemAvailable from /proc/meminfo: %w", parseError)
		}
		available, found = kilobytes*1024, true
		break
	}
	if !found {
		return 0, fmt.Errorf("/proc/meminfo has no MemAvailable line")
	}
	for _, pair := range [][2][]byte{{cgroup.v2Maximum, cgroup.v2Current}, {cgroup.v1Limit, cgroup.v1Usage}} {
		// memory.max reads "max" when there is no limit, which fails the parse and so applies none.
		limit, parseError := strconv.ParseUint(strings.TrimSpace(string(pair[0])), 10, 64)
		if parseError != nil {
			continue
		}
		room := limit
		if used, parseError := strconv.ParseUint(strings.TrimSpace(string(pair[1])), 10, 64); parseError == nil {
			room = 0
			if used < limit {
				room = limit - used
			}
		}
		available = min(available, room)
	}
	return available, nil
}

func gigabytes(bytes uint64) string {
	value := float64(bytes) / 1e9
	if value < 10 {
		return fmt.Sprintf("%.1f GB", value)
	}
	return fmt.Sprintf("%.0f GB", value)
}
