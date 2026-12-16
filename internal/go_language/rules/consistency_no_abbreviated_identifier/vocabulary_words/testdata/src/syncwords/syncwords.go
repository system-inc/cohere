// Package syncwords declares `sync`, which means synchronize, synchronous or synchronization, beside words that open
// with the same letters and beside Go's standard sync package, which this package imports rather than names.
package syncwords

import "sync"

// `sync` as a prefix and a segment names all three meanings and offers no rename.
type settings struct {
	healthDataSyncEnabled bool // want `Identifier "healthDataSyncEnabled" abbreviates "Sync"\. Use "healthDataSynchronizeEnabled", "healthDataSynchronousEnabled" or "healthDataSynchronizationEnabled", whichever it means\.`
	syncState             int  // want `Identifier "syncState" should not be abbreviated\. Use "synchronizeState", "synchronousState" or "synchronizationState", whichever it means\.`
}

// The standard sync package's names are the library's, and full words that open with `sync`'s letters, or hold them
// as asynchronous does, are no abbreviation.
type ledger struct {
	lock            sync.Mutex
	group           sync.WaitGroup
	synchronized    bool
	isAsynchronous  bool
	synchronization string
}

func synchronize(target *ledger, values settings) bool {
	target.lock.Lock()
	defer target.lock.Unlock()
	target.group.Wait()
	target.synchronized = values.healthDataSyncEnabled && values.syncState > 0
	return target.synchronized && !target.isAsynchronous && target.synchronization != ""
}
