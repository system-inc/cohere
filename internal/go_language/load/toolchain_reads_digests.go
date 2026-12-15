package load

import (
	"crypto/sha256"
)

// DigestRead is a read of a file's whole bytes for its sha256, which the reads of the Go installation make once for
// the process (FileDigest).
const DigestRead ToolchainReadKind = "Digest"

// toolchainDigest is one path's digest, hashed by the first ask, which every other ask waits for (hashed): served once
// it is set, and read by each ask itself when the first ask's read failed.
type toolchainDigest struct {
	hashed chan struct{}
	digest [sha256.Size]byte
	served bool
}

// FileDigest is the sha256 of file's bytes as digest reads them: once for the process when file is the Go
// installation's (covers), and at every ask otherwise, as nil reads read every file. Only a digest that succeeded is
// kept, as every read here: the next ask of a file whose read failed reads it again.
func (toolchain *ToolchainReads) FileDigest(
	file string,
	digest func() ([sha256.Size]byte, error),
) ([sha256.Size]byte, error) {
	if toolchain == nil || !toolchain.covers(file) {
		return digest()
	}
	asked := &toolchainDigest{hashed: make(chan struct{})}
	stored, waiting := toolchain.digests.LoadOrStore(file, asked)
	// Only FileDigest stores here, and only *toolchainDigest, so a value of another type is never met.
	kept, isDigest := stored.(*toolchainDigest)
	if !isDigest {
		return digest()
	}
	if waiting {
		<-kept.hashed
		if kept.served {
			return kept.digest, nil
		}
		return digest()
	}
	defer close(kept.hashed)
	toolchain.counted(DigestRead, file)
	read, readError := digest()
	if readError != nil {
		toolchain.digests.CompareAndDelete(file, kept)
		return read, readError
	}
	kept.digest, kept.served = read, true
	return read, nil
}
