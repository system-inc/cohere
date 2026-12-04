package main

import (
	"runtime"
	"sync"
	"sync/atomic"
)

// acrossCores calls each for every index below count across runtime.NumCPU() workers, each index once, and returns once
// every call has: the one worker pool steward's own code runs, the kept index's proof (proveKeptEntries) and the
// digest of a whole tree reader's go root (goRootDigest) among its callers, so the -race list's claims of it
// hold for each. Each worker is handed a buffer of 64 KiB of its own, which each reads its files through.
func acrossCores(count int, each func(index int, buffer []byte)) {
	var next atomic.Int64
	var proving sync.WaitGroup
	for range runtime.NumCPU() {
		proving.Go(func() {
			buffer := make([]byte, 64*1024)
			for {
				index := int(next.Add(1) - 1)
				if index >= count {
					return
				}
				each(index, buffer)
			}
		})
	}
	proving.Wait()
}
