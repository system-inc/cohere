package rule

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
)

// RecordingFileSystem is a file system that notes every path it is asked about and refuses to write.
//
// It is how a reader's inputs are observed rather than listed, the discipline the run cache's input
// recorder holds the compiler to, applied to one reader: whatever the design system asked about is in
// its read set, so a cache keyed on that set cannot miss a file it forgot (#pyhm2t2). Writes panic,
// because a reader that writes is not a reader, and a cached verdict cannot replay a side effect.
type RecordingFileSystem struct {
	underlying vfs.FS
	mutex      sync.Mutex
	reads      recordedReads
}

var _ vfs.FS = (*RecordingFileSystem)(nil)

// NewRecordingFileSystem wraps underlying.
func NewRecordingFileSystem(underlying vfs.FS) *RecordingFileSystem {
	return &RecordingFileSystem{underlying: underlying, reads: recordedReads{}}
}

// Reads is every path asked about, sorted, each once.
func (recording *RecordingFileSystem) Reads() []FileRead {
	recording.mutex.Lock()
	defer recording.mutex.Unlock()
	reads := make([]FileRead, 0, len(recording.reads))
	for _, read := range recording.reads {
		reads = append(reads, read)
	}
	sort.Slice(reads, func(first, second int) bool { return reads[first].Path < reads[second].Path })
	return reads
}

// note adds read's answers to those already given about its path.
func (recording *RecordingFileSystem) note(read FileRead) {
	recording.mutex.Lock()
	defer recording.mutex.Unlock()
	recording.reads.add(read)
}

func (recording *RecordingFileSystem) refuse(method string, path string) {
	// Invariant: a recording file system wraps only readers (module resolution and rule reads), which never
	// write, so a write here is a reader bug, refused before it can change what the recording describes.
	panic(fmt.Sprintf("a recording file system refuses %s(%s): its reader must not write", method, path))
}

func (recording *RecordingFileSystem) CaseSensitivity() tspath.CaseSensitivity {
	return recording.underlying.CaseSensitivity()
}

func (recording *RecordingFileSystem) FileExists(path tspath.RootedFilePath) bool {
	exists := recording.underlying.FileExists(path)
	kinds := NothingThere | DirectoryThere
	if exists {
		kinds = FileThere
	}
	recording.note(FileRead{Path: path.AsString(), Kinds: kinds})
	return exists
}

func (recording *RecordingFileSystem) ReadFile(path tspath.RootedFilePath) (string, bool) {
	contents, isRead := recording.underlying.ReadFile(path)
	read := FileRead{Path: path.AsString(), Kinds: anythingThere, IsRead: true}
	if isRead {
		read.Kinds, read.Text = FileThere, HashReadText(contents)
	}
	recording.note(read)
	return contents, isRead
}

func (recording *RecordingFileSystem) WriteFile(path tspath.RootedFilePath, data string) error {
	recording.refuse("WriteFile", path.AsString())
	return nil
}

func (recording *RecordingFileSystem) AppendFile(path tspath.RootedFilePath, data string) error {
	recording.refuse("AppendFile", path.AsString())
	return nil
}

func (recording *RecordingFileSystem) Remove(path tspath.RootedPath) error {
	recording.refuse("Remove", path.AsString())
	return nil
}

func (recording *RecordingFileSystem) Chtimes(
	path tspath.RootedPath,
	accessTime time.Time,
	modificationTime time.Time,
) error {
	recording.refuse("Chtimes", path.AsString())
	return nil
}

func (recording *RecordingFileSystem) DirectoryExists(path tspath.RootedDirectoryPath) bool {
	exists := recording.underlying.DirectoryExists(path)
	kinds := NothingThere | FileThere
	if exists {
		kinds = DirectoryThere
	}
	recording.note(FileRead{Path: path.AsString(), Kinds: kinds})
	return exists
}

// GetAccessibleEntries, Stat and Realpath give answers a FileRead doesn't hold: a directory's listing, a file's size
// and time, and where a link leads. The design system asks none of them. A path one is asked about is noted with no
// kind, so a cache keys nothing on it rather than on less than its reader was told.

func (recording *RecordingFileSystem) GetAccessibleEntries(path tspath.RootedDirectoryPath) vfs.Entries {
	recording.note(FileRead{Path: path.AsString()})
	return recording.underlying.GetAccessibleEntries(path)
}

func (recording *RecordingFileSystem) Stat(path tspath.RootedPath) vfs.FileInfo {
	recording.note(FileRead{Path: path.AsString()})
	return recording.underlying.Stat(path)
}

func (recording *RecordingFileSystem) Realpath(path tspath.RootedPath) tspath.RootedPath {
	recording.note(FileRead{Path: path.AsString()})
	return recording.underlying.Realpath(path)
}
