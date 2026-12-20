package go_language

import (
	"crypto/sha256"

	"github.com/system-inc/cohere/internal/go_language/cache"
)

// keptListings reads the listings the project's store keeps, as a build's session reads them (check.CacheSession's
// KeptListing), for the early batch to start no go list whose answer a load would read kept
// (load.GoEnvironment.ListEarly, #6tj6hxk), and keeps none: each load keeps what it lists through its own session. Its
// store is the store of listings alone (cache.OpenListings), which every executable identity shares, so the batch reads
// them before cohere-go's identity is read.
type keptListings struct {
	store *cache.Store
}

// KeptListing is the listing kept under key.
func (listings keptListings) KeptListing(key [sha256.Size]byte) ([]byte, bool) {
	return listings.store.GetListing(cache.Key(key))
}
