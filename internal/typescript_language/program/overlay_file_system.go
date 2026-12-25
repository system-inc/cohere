package program

import (
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// overlayFileSystem answers for a few files from memory and passes everything else to the disk.
//
// It exists for an editor's save: the buffer being saved is newer than the file on disk, and the
// fixes and formatting that land must be computed from the buffer, against a type graph that holds
// the buffer, or they would be offsets into text that is about to be replaced. Only reading and
// existence are answered here. Nothing in a build writes, and a directory listing still comes from the
// disk, which is right for a file that exists there and only misses a buffer that was never saved.
//
// A file's text is decoded as the disk's is, so a buffer that opens with a byte order mark is read as the file it
// will be saved as.
type overlayFileSystem struct {
	vfs.FS
	files map[string]string
	// marks is the byte order mark of every file in files, none included, since it stands in for the disk's.
	marks map[string]rule.ByteOrderMark
}

// newOverlayFileSystem keys the overlay by the normalized path the compiler asks with.
func newOverlayFileSystem(inner vfs.FS, overlay map[string]string) *overlayFileSystem {
	files := make(map[string]string, len(overlay))
	marks := make(map[string]rule.ByteOrderMark, len(overlay))
	for path, contents := range overlay {
		files[tspath.NormalizePath(path)] = decodeLikeDisk(contents)
		marks[tspath.NormalizePath(path)] = byteOrderMarkOf(contents)
	}
	return &overlayFileSystem{FS: inner, files: files, marks: marks}
}

func (overlay *overlayFileSystem) FileExists(path tspath.RootedFilePath) bool {
	if _, present := overlay.files[tspath.NormalizePath(path.AsString())]; present {
		return true
	}
	return overlay.FS.FileExists(path)
}

func (overlay *overlayFileSystem) ReadFile(path tspath.RootedFilePath) (string, bool) {
	if contents, present := overlay.files[tspath.NormalizePath(path.AsString())]; present {
		return contents, true
	}
	return overlay.FS.ReadFile(path)
}
