package load

import (
	"crypto/sha256"
	"path/filepath"
	"sync"
)

// DigestRead is a read of a file's whole bytes for its sha256, which the reads of the Go installation make once for
// the process (FileDigest).
const DigestRead ToolchainReadKind = "Digest"

// toolchainDigests are the sha256 of each file of the Go installation a key of the test process hashed, by path, and
// the installation's root with its links resolved, which a path's own resolved links must be below.
type toolchainDigests struct {
	byPath sync.Map

	resolveRoot  sync.Once
	resolvedRoot string
}

// toolchainDigest is one path's digest, hashed by the first ask, which every other ask waits for (hashed): served once
// it is set, and read by each ask itself when the path is not the installation's once its links are resolved or when
// the first ask's read failed.
type toolchainDigest struct {
	hashed chan struct{}
	digest [sha256.Size]byte
	served bool
}

// FileDigest is the sha256 of file's bytes as digest reads them: once for the process when file is the Go
// installation's, and at every ask otherwise, as nil reads read every file. A file is the installation's when it is
// clean and below the root as written, and still below it with both their links resolved, so no `..` element and no
// link out of the installation ever reaches a file that can change while the tests run. Only a digest that succeeded
// is kept, as every read here: the next ask of a file whose read failed reads it again.
func (toolchain *ToolchainReads) FileDigest(
	file string,
	digest func() ([sha256.Size]byte, error),
) ([sha256.Size]byte, error) {
	if toolchain == nil || filepath.Clean(file) != file || !inside(toolchain.root, file) {
		return digest()
	}
	asked := &toolchainDigest{hashed: make(chan struct{})}
	stored, waiting := toolchain.digests.byPath.LoadOrStore(file, asked)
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
	resolved, resolveError := filepath.EvalSymlinks(file)
	if resolveError != nil {
		// Not kept, as a read that failed: the file may be made yet.
		toolchain.digests.byPath.CompareAndDelete(file, kept)
		return digest()
	}
	if !inside(toolchain.resolvedRoot(), resolved) {
		// Kept as not the installation's, which its links say for the process, so every ask reads it itself.
		return digest()
	}
	toolchain.counted(DigestRead, file)
	read, readError := digest()
	if readError != nil {
		toolchain.digests.byPath.CompareAndDelete(file, kept)
		return read, readError
	}
	kept.digest, kept.served = read, true
	return read, nil
}

// resolvedRoot is the installation's root with its links resolved, read once, and empty when they cannot be, which no
// path is below.
func (toolchain *ToolchainReads) resolvedRoot() string {
	toolchain.digests.resolveRoot.Do(func() {
		// Ignored: a root whose links cannot be resolved leaves resolvedRoot empty, so every file is read at each ask.
		toolchain.digests.resolvedRoot, _ = filepath.EvalSymlinks(toolchain.root)
	})
	return toolchain.digests.resolvedRoot
}
