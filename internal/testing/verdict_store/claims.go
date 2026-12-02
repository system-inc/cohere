package verdict_store

import "sync"

// claims are the readers and contexts that have judged in one process, keyed by storeKey. A store file is read at a
// test's start and renamed over at its end, so two tests of one reader and context running in parallel would each
// write back only what they saw. The process holds one (processClaims); this package's tests make one for each run
// they stand in for a process with.
type claims struct {
	mutex sync.Mutex
	taken map[string]bool
}

// processClaims are the claims of every Judge in this process.
var processClaims = &claims{}

// claim takes reader and context for the caller, and says whether they were free.
func (claimed *claims) claim(reader string, context []string) bool {
	claimed.mutex.Lock()
	defer claimed.mutex.Unlock()
	key := string(storeKey(reader, context))
	if claimed.taken[key] {
		return false
	}
	// The map is made on the first claim so a zero claims is ready to use.
	if claimed.taken == nil {
		claimed.taken = map[string]bool{}
	}
	claimed.taken[key] = true
	return true
}
