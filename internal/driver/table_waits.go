package driver

import (
	"sync"
	"time"
)

// takeTableLock takes a cache directory's lock for reading (holdTableReadLock) or for writing (holdTableLock), waiting
// up to bound, and returns its release and whether it is held.
type takeTableLock func(directory string, bound time.Duration) (release func(), isHeld bool)

// tableWaits is how long a run has waited for other runs to let go of its cache directories' locks. A run takes one
// several times, to read the table, to save the format record and to write what it found, and a runtime's directory has
// one of its own, so they all share one bound (tableWriterWait) and no number of stuck runs costs more than it. Safe
// from any goroutine, since phases that run side by side read the table. The zero value has waited for nothing.
type tableWaits struct {
	lock  sync.Mutex
	spent time.Duration
	// gaveUp is whether the run went on without some lock another run held.
	gaveUp bool
}

// take asks hold for directory's lock, handing it longest or what is left of the run's bound when that is less, and
// returns its release and whether it is held. With nothing left it still asks once, so a lock nobody holds is had at
// once.
func (waits *tableWaits) take(
	directory string,
	longest time.Duration,
	hold takeTableLock,
) (func(), bool) {
	waits.lock.Lock()
	left := min(max(tableWriterWait-waits.spent, 0), longest)
	waits.lock.Unlock()
	start := time.Now()
	release, isHeld := hold(directory, left)
	waited := time.Since(start)

	waits.lock.Lock()
	defer waits.lock.Unlock()
	waits.spent += waited
	return release, isHeld
}

// giveUp says the run went on without a lock another run held.
func (waits *tableWaits) giveUp() {
	waits.lock.Lock()
	defer waits.lock.Unlock()
	waits.gaveUp = true
}

// hasGivenUp is whether the run went on without some lock another run held.
func (waits *tableWaits) hasGivenUp() bool {
	waits.lock.Lock()
	defer waits.lock.Unlock()
	return waits.gaveUp
}
