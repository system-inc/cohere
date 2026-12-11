package tsconfig_paths

import (
	"bytes"
	"os"
	"sync"
)

// memo is every tsconfig this process has read, by absolute path, each kept with the bytes of the files it was read
// from. Every reader of a project's settings asks, several times a run, so a mapping is parsed once and then only its
// files are read back to confirm they still say the same.
var memo = struct {
	mutex  sync.Mutex
	byPath map[string]memoEntry
}{byPath: map[string]memoEntry{}}

// memoEntry is one tsconfig's mapping, kept with the bytes of each file it was read from.
type memoEntry struct {
	mapping  *Mapping
	contents map[string][]byte
}

// stillReads reports whether every file the mapping was read from still holds the bytes it held then.
func (remembered memoEntry) stillReads() bool {
	for path, contents := range remembered.contents {
		current, readError := os.ReadFile(path)
		if readError != nil || !bytes.Equal(current, contents) {
			return false
		}
	}
	return true
}
