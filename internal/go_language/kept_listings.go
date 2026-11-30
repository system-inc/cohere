package go_language

import (
	"crypto/sha256"

	"github.com/system-inc/cohere/internal/go_language/cache"
)

// keptListings reads the listings the project's store keeps, as a build's session reads them (check.CacheSession's
// Kept), for the early batch to start no go list whose answer a load would read kept (load.GoEnvironment.ListEarly,
// #6tj6hxk), and keeps none: each load keeps what it lists through its own session.
type keptListings struct {
	store *cache.Store
}

// Kept is the listing kept under key.
func (listings keptListings) Kept(key [sha256.Size]byte) ([]byte, bool) {
	return listings.store.Get(cache.Key(key))
}
