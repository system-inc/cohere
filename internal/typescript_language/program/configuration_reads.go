package program

import (
	"crypto/sha256"
	"sync"
)

// configurationReads is what a build read of the configs its options came from: the tsconfig, each file it extends, and
// the same of every project it references. A cache keyed on the options hashes these bytes and never the disk's, since
// somebody can save a config between the build's read of it and the key's. The old config's answers would then be kept
// under the new one's key, and every run after would replay them (#fnxg0d6).
type configurationReads struct {
	mutex sync.Mutex

	// texts is each file the build has read so far, by the path it asked for, and nil once the build is over: which of
	// them are configs is known only then. A source file's text is the program's own, so holding it costs nothing.
	texts map[string]string

	// moved are the files read twice with a different text each time, which no one digest describes.
	moved map[string]bool

	// digests is each config's, once the build is over.
	digests map[string][sha256.Size]byte
}

// newConfigurationReads holds nothing yet, for a build about to begin.
func newConfigurationReads() *configurationReads {
	return &configurationReads{texts: map[string]string{}, moved: map[string]bool{}}
}

// note keeps the text a build read of path.
func (reads *configurationReads) note(path string, text string) {
	reads.mutex.Lock()
	defer reads.mutex.Unlock()
	if reads.texts == nil {
		return
	}
	if before, isRead := reads.texts[path]; isRead && before != text {
		reads.moved[path] = true
	}
	reads.texts[path] = text
}

// finish digests the text read of each of paths and lets go of every other.
func (reads *configurationReads) finish(paths []string) {
	reads.mutex.Lock()
	defer reads.mutex.Unlock()
	reads.digests = make(map[string][sha256.Size]byte, len(paths))
	for _, path := range paths {
		if text, isRead := reads.texts[path]; isRead {
			reads.digests[path] = sha256.Sum256([]byte(text))
		}
	}
	reads.texts = nil
}
