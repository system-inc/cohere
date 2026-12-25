package load

import "crypto/sha256"

// decodesEarly is the kept listing under key for ReadFoldersEarly to decode, left for the load that takes it
// (takeDecoded): at cohere's root it's 5 MB, and decoding it twice cost a run about 2% more instructions (#q6fbag4).
func (fingerprints *Fingerprints) decodesEarly(key [sha256.Size]byte) *decodedListing {
	decoded := &decodedListing{}
	fingerprints.mutex.Lock()
	defer fingerprints.mutex.Unlock()
	fingerprints.decodedListings[key] = decoded
	return decoded
}

// takeDecoded is the kept listing under key as it was decoded early, or is being, or one nobody has decoded yet. It's
// handed out once, so a load that asks again after another kept a newer listing under key reads that one.
func (fingerprints *Fingerprints) takeDecoded(key [sha256.Size]byte) *decodedListing {
	if fingerprints == nil {
		return &decodedListing{}
	}
	fingerprints.mutex.Lock()
	defer fingerprints.mutex.Unlock()
	decoded := fingerprints.decodedListings[key]
	if decoded == nil {
		return &decodedListing{}
	}
	delete(fingerprints.decodedListings, key)
	return decoded
}
