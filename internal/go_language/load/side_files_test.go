package load

import (
	"os"
	"strings"
	"sync"
)

// sideFiles is one side's read of its Go files in the header differential (readTreeSide), each below root read whole
// from the disk once, when an in-process lister first opens it, and held for every lister of the side after (held):
// Held, the seam a run's loads hold the files they read through in production too. Each build's go/build lister
// opened every Go file of every directory it read, and those opens were most of the differential's CPU (#w6qcnfz). A
// Go file is held as the disk holds it, so on the copy's side every lister reads it truncated, as it would open it; a
// file outside root, or of another kind, is opened on disk by its reader, and so is every file go list and project's
// builds read, which take no Held.
type sideFiles struct {
	root  string
	mutex sync.Mutex
	files map[string]*sideFile
}

// sideFile is one Go file of a side, read once: its bytes, and whether it read.
type sideFile struct {
	once     sync.Once
	contents []byte
	isRead   bool
}

// held is the side's Held: file's bytes as the disk holds them, read the first time any lister of the side opens it,
// and false for a file outside the side's root, a file that is no Go file, or one that does not read, which its
// reader then opens on disk itself, meeting the same error.
func (side *sideFiles) held(file string) ([]byte, bool) {
	if !strings.HasSuffix(file, ".go") || !belowRoot(side.root, file) {
		return nil, false
	}
	side.mutex.Lock()
	read := side.files[file]
	if read == nil {
		read = &sideFile{}
		side.files[file] = read
	}
	side.mutex.Unlock()
	read.once.Do(func() {
		contents, readError := os.ReadFile(file)
		read.contents, read.isRead = contents, readError == nil
	})
	return read.contents, read.isRead
}
