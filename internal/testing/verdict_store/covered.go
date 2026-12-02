package verdict_store

import (
	"crypto/sha256"
	"encoding/hex"
)

// Covered is one file a whole-tree reader covers: its slash path as the reader names it, and the SHA-256 of its whole
// bytes in lowercase hex. A verdict replays only for the same path at the same digest.
type Covered struct {
	Path   string
	Digest string
}

// CoveredFrom is the Covered of the file at path holding contents.
func CoveredFrom(path string, contents []byte) Covered {
	sum := sha256.Sum256(contents)
	return Covered{Path: path, Digest: hex.EncodeToString(sum[:])}
}

// isDigest says text is a SHA-256 in lowercase hex, as CoveredFrom writes one and the store file keeps it.
func isDigest(text string) bool {
	if len(text) != sha256.Size*2 {
		return false
	}
	for _, character := range text {
		if (character < '0' || character > '9') && (character < 'a' || character > 'f') {
			return false
		}
	}
	return true
}
