package driver

import (
	"fmt"
	"math"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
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
	// readAvailable reads what is available again, for a run that outgrew its ceiling (room).
	readAvailable func() (uint64, error)
	// unreadable is why available memory could not be read, which leaves the runtime's defaults.
	unreadable error
	// testBinary is a `go test` process, which keeps the runtime's defaults.
	testBinary bool
	// collecting is a process whose `--stdin-files` batch turned the collector on (collectForManyRecords), for the
	// report's line alone: the policy applied first is collection off, as for any run.
	collecting bool
	// lifted is the room a process that outgrew its ceiling was handed to Go's own collector with (choose), 0 for one
	// under its ceiling. It is for the report's line alone, as collecting is.
	lifted uint64
}

// batchCollectorPercent is the collector's percent for a process that answers many records: a heap that may double
// before it is collected, which measured as fast as the collector off.
const batchCollectorPercent = 200

// liftedCollectorPercent is the collector's percent once a run has outgrown its ceiling, which is Go's own default.
const liftedCollectorPercent = 100

// memoryStopFraction is the share of its room (room) a run may hold under Go's own collector. It is where a run stops
// being better served by it, so it has to leave room for what such a run holds past its stop. On a generated project
// that keeps 1.5 GiB, told it had 2.0, a stop at nine tenths peaked at 99% of that, where the ceiling alone peaked at
// 89%. At four fifths, with the ceiling put back past it, every run told 1.8 GiB or more stayed within what it was
// told, as the ceiling alone did. A project that keeps 13 GiB, told it had 16, peaked 0.3 to 0.6 GiB higher than under
// the ceiling alone, and seven tenths was no lower (#hescjc6).
const memoryStopFraction = 0.8

func (policy memoryPolicy) apply() {
	if policy.ceiling == 0 {
		return
	}
	// The limit first: with collection off and no limit, nothing would bound the heap for the instant
	// between the two calls.
	debug.SetMemoryLimit(int64(min(policy.ceiling, math.MaxInt64)))
	debug.SetGCPercent(-1)
	policy.watchCollections()
}

// collectionMarker is an object nothing holds, so the next collection finds it dead and runs the cleanup attached to
// it. It is larger than the objects the runtime packs together, whose cleanups may never run.
type collectionMarker struct {
	_ [64]byte
}

// watchCollections has each of the process's collections choose what the run goes on under (choose), from what it found
// the run keeping. It costs one small object a collection, and a run that never collects one in all. A collection a run
// forces to measure its heap chooses like any other, which is right: the question is what the run keeps, whatever
// started the collection.
func (policy memoryPolicy) watchCollections() {
	runtime.AddCleanup(new(collectionMarker), func(policy memoryPolicy) {
		policy.choose(liveHeapBytes(), func() uint64 {
			available, availableError := policy.readAvailable()
			return policy.room(available, heldBytes(), availableError)
		})
		policy.watchCollections()
	}, policy)
}

// choose puts a run that keeps live bytes under Go's own collector and a stop where that serves it better (outgrown),
// and under its ceiling with the collector off otherwise. It reads the room only for a run past half its ceiling, and
// again after each collection of one, so a run whose neighbor grew goes back under its ceiling.
//
// A ceiling is only cheap while it is well above what a run keeps: near it each collection frees almost nothing and the
// next begins at once. The same generated project took 257 s of CPU under its ceiling with 2.1 GiB, and 48 s this way.
func (policy memoryPolicy) choose(live uint64, readRoom func() uint64) {
	var room uint64
	if live > policy.ceiling/2 {
		room = readRoom()
	}
	if !policy.outgrown(live, stopWithin(room)) {
		room = 0
	}
	if memoryLiftedRoom.Swap(room) == room {
		return
	}
	// One collection chooses at a time, since each watches for the next only once it has chosen.
	if room > memoryHighestRoom.Load() {
		memoryHighestRoom.Store(room)
	}
	limit, percent := policy.ceiling, -1
	if room != 0 {
		limit, percent = stopWithin(room), liftedCollectorPercent
	}
	debug.SetMemoryLimit(int64(min(limit, math.MaxInt64)))
	// A `--stdin-files` batch has set a percent of its own as it started, long before any collection.
	if !memoryCollecting.Load() {
		debug.SetGCPercent(percent)
	}
}

// outgrown is whether a run that keeps live bytes is better served by Go's own collector than by its ceiling. It is
// from half the ceiling up: at its default percent Go collects once the heap has doubled, so from there it always
// collects later than the ceiling would, and before there always sooner. And it is up to the stop alone. A run that
// keeps more than that has no room for either, and the ceiling holds its peak lower, which is what decides whether it
// ends or is killed. A stop at or under the ceiling gives a run nothing, and means the room it was counting on is a
// neighbor's now.
func (policy memoryPolicy) outgrown(live, stop uint64) bool {
	return stop > policy.ceiling && live > policy.ceiling/2 && live <= stop
}

// room is the most memory this process could hold now: what is available and what it holds already, and never more than
// its share of what was available as it started (startingRoom). Two runs started side by side each counted the other's
// memory as free, so what a run was told then is not enough to lift it by. Available memory that can't be read
// (availableError) is no room, which leaves the run under its ceiling.
func (policy memoryPolicy) room(available, held uint64, availableError error) uint64 {
	if availableError != nil {
		return 0
	}
	return min(policy.startingRoom(), available+held)
}

// startingRoom is this process's share of what was available as it started.
func (policy memoryPolicy) startingRoom() uint64 {
	return policy.available / max(policy.share, 1)
}

// stopWithin is the most memory a run holds once its ceiling is lifted, past which it collects as hard as it must:
// memoryStopFraction of its room. What it leaves is for what Go's limit does not count, the binary's own pages among
// it, so a run under a container's limit collects before the kernel ends it.
func stopWithin(room uint64) uint64 {
	return uint64(float64(room) * memoryStopFraction)
}

// heldBytes is the memory the runtime holds for this process, as its limit counts it: all it has mapped but what it has
// given back.
func heldBytes() uint64 {
	samples := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
	metrics.Read(samples)
	for _, sample := range samples {
		if sample.Value.Kind() != metrics.KindUint64 {
			return 0
		}
	}
	return samples[0].Value.Uint64() - samples[1].Value.Uint64()
}

// liveHeapBytes is what the process's last collection found alive, 0 before the first.
func liveHeapBytes() uint64 {
	samples := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
	metrics.Read(samples)
	if samples[0].Value.Kind() != metrics.KindUint64 {
		return 0
	}
	return samples[0].Value.Uint64()
}

// memoryUse is what memory a run had, so a reader that compares two runs' cost knows whether either ran short: near its
// limit a run spends CPU collecting that the same run with room does not.
type memoryUse struct {
	// LimitBytes is the limit the run started under, and AvailableBytes what was free as it started.
	LimitBytes     uint64 `json:"limitBytes"`
	AvailableBytes uint64 `json:"availableBytes"`
	// RaisedToBytes is the highest limit the run was raised to, one it was put back from included. Absent when it never
	// was.
	RaisedToBytes uint64 `json:"raisedToBytes,omitempty"`
}

// use is what a run says of its memory, highest being the most room it was ever lifted with, and nil where cohere's
// policy set nothing: the environment sets the collector, available memory could not be read, or the policy was never
// applied, as in a host that keeps its own collector.
func (policy memoryPolicy) use(applied bool, highest uint64) *memoryUse {
	if policy.ceiling == 0 || !applied {
		return nil
	}
	return &memoryUse{
		LimitBytes:     policy.ceiling,
		AvailableBytes: policy.available,
		RaisedToBytes:  stopWithin(highest),
	}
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
	case policy.lifted != 0:
		percent := liftedCollectorPercent
		if policy.collecting {
			percent = batchCollectorPercent
		}
		of := gigabytes(policy.available) + " available"
		switch {
		case policy.lifted < policy.startingRoom():
			of = fmt.Sprintf("the %s it could hold by then", gigabytes(policy.lifted))
		case policy.share > 1:
			of += fmt.Sprintf(", shared by %d projects at once", policy.share)
		}
		return fmt.Sprintf(
			"memory: collector at %d%%, ceiling %s (four fifths of %s), since the run kept more than half of its "+
				"first ceiling, %s",
			percent,
			gigabytes(stopWithin(policy.lifted)),
			of,
			gigabytes(policy.ceiling),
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
