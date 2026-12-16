// Package syncwords holds `sync`, which names three words, beside Go's sync package.
package syncwords

import "sync"

type settings struct {
	healthDataSyncEnabled bool // want `"healthDataSynchronizeEnabled", "healthDataSynchronousEnabled" or "healthDataSynchronizationEnabled", whichever`
	syncState             int  // want `Use "synchronizeState", "synchronousState" or "synchronizationState", whichever`
	lock                  sync.Mutex
	synchronized, isAsync bool
}
