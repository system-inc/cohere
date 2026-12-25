package program

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs"
)

// byteOrderMarkFileSystem reads each file's own bytes, notes the mark they open with, and hands on the text the
// compiler's reader would (decodeLikeDisk). The compiler's reader drops the mark and doesn't say so, so asking it would
// take a second read of every file. It is innermost, where the bytes are: the disk, or files held in memory. Any other
// file system is asked for its text as ever, and none of its files has a mark. Everything but ReadFile passes through.
type byteOrderMarkFileSystem struct {
	vfs.FS
	marks *byteOrderMarks
}

func (fileSystem *byteOrderMarkFileSystem) ReadFile(path tspath.RootedFilePath) (string, bool) {
	var contents string
	var ok bool
	if reader, readsBytes := fileSystem.FS.(*MemoryFileSystem); readsBytes {
		contents, ok = reader.readBytes(path)
	} else if fileSystem.FS == osvfs.FS() && isPlainDiskPath(path.AsString()) {
		contents, ok = readDiskBytes(path.AsString())
	} else {
		return fileSystem.FS.ReadFile(path)
	}
	if !ok {
		return "", false
	}
	fileSystem.marks.note(path.AsString(), byteOrderMarkOf(contents))
	return decodeLikeDisk(contents), true
}

// isPlainDiskPath is whether path is one the compiler's reader opens by its name alone. It refuses a network path and,
// on Windows, a device's name, and it is left to refuse them itself.
func isPlainDiskPath(path string) bool {
	below, isRooted := strings.CutPrefix(path[len(filepath.VolumeName(path)):], "/")
	return isRooted && fs.ValidPath(below) && filepath.IsLocal(below)
}

// diskReads bounds how many files are read at once to what the compiler's reader allows itself (osvfs's readSema), so a
// blocked disk doesn't cost a thread for every loader.
var diskReads = make(chan struct{}, 128)

// readDiskBytes is the bytes of the file at path, false when it can't be read.
func readDiskBytes(path string) (string, bool) {
	diskReads <- struct{}{}
	defer func() { <-diskReads }()
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return "", false
	}
	if len(contents) == 0 {
		return "", true
	}
	// Unsafe: contents is this function's alone and nothing writes it again, so the string over it never changes. A
	// copy would double what every file read costs in memory.
	return unsafe.String(&contents[0], len(contents)), true
}
