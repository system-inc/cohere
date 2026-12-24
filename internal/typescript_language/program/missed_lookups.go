package program

import "sync/atomic"

// missedLookups counts the files looked up in the findings cache and not replayed, by why (FindingsReuse.Misses): no
// entry for the file, an entry at other bytes or under another rule list, or one taken by a run that did not measure
// readiness.
type missedLookups struct {
	missing    atomic.Int64
	changed    atomic.Int64
	unmeasured atomic.Int64
}
