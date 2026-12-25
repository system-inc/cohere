package load

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"sync"
)

// decodedListing is what a store keeps under one key, read and decoded once, by whichever asks first.
type decodedListing struct {
	once sync.Once
	kept keptListing
}

// of is the listing listings keeps under key, empty for nothing or for what doesn't decode.
func (decoded *decodedListing) of(key [sha256.Size]byte, listings ListingReader) keptListing {
	decoded.once.Do(func() {
		contents, stored := listings.KeptListing(key)
		if !stored {
			return
		}
		var kept keptListing
		if gob.NewDecoder(bytes.NewReader(contents)).Decode(&kept) == nil {
			decoded.kept = kept
		}
	})
	return decoded.kept
}
