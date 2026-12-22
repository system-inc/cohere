package program

import (
	"io"
	"os"
	"sync"
)

// readIdentities is the stat each file's bytes were read under, for a program built without a content pack,
// which keeps its own (#q6dey77). It lets a reader holding the program's copy of a file ask whether that copy
// is still the file's without reading it again. In memory only: a `--no-cache` run reads and writes no cache.
type readIdentities struct {
	mutex  sync.Mutex
	byPath map[string]fileIdentity
}

// identity is the stat path was read under, when one was recorded.
func (identities *readIdentities) identity(path string) (fileIdentity, bool) {
	if identities == nil {
		return fileIdentity{}, false
	}
	identities.mutex.Lock()
	defer identities.mutex.Unlock()
	identity, known := identities.byPath[path]
	return identity, known
}

/*
 * StartsWithByteOrderMark reports whether the file's first bytes are one of the marks typescript-go's decodeBytes
 * acts on (internal/vfs/internal/internal.go, copied as decodeLikeDisk): FF FE or FE FF, whose UTF-16 it decodes,
 * or EF BB BF, which it drops. Any other file it returns byte for byte. A file that can't be opened or read
 * counts as marked, so a caller holding a copy of it reads the disk.
 */
func StartsWithByteOrderMark(path string) bool {
	file, openError := os.Open(path)
	if openError != nil {
		return true
	}
	// Ignored: the file is opened read-only, so closing it loses nothing.
	defer file.Close()
	var head [3]byte
	count, readError := io.ReadFull(file, head[:])
	if readError != nil && readError != io.EOF && readError != io.ErrUnexpectedEOF {
		return true
	}
	switch {
	case count >= 2 && (head[0] == 0xFF && head[1] == 0xFE || head[0] == 0xFE && head[1] == 0xFF):
		return true
	case count == 3 && head[0] == 0xEF && head[1] == 0xBB && head[2] == 0xBF:
		return true
	}
	return false
}
