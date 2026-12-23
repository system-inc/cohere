package program

import (
	"bytes"
	"crypto/sha256"
)

// KeptPart is one file's part and the fingerprint of the types it was read under.
type KeptPart struct {
	Key [sha256.Size]byte

	// Pack is which of the section's packs holds the part, counted from 1, and Start and End where in it. Pack is zero
	// for a part no pack holds yet, and for an empty one, which needs none.
	Pack  int
	Start int
	End   int

	bytes []byte
}

// under is a part of contents under key. One with the bytes it had keeps its place, so nothing of it is written again.
func (part KeptPart) under(key [sha256.Size]byte, contents []byte) KeptPart {
	if !bytes.Equal(part.bytes, contents) {
		return KeptPart{Key: key, bytes: contents}
	}
	kept := part
	kept.Key = key
	return kept
}
