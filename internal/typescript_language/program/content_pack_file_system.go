package program

import (
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
)

// contentPackFileSystem answers ReadFile from the pack when the file's stat still matches, and otherwise reads the
// disk and hands the bytes to the pack. Everything else passes through.
type contentPackFileSystem struct {
	vfs.FS
	pack *ContentPack
	// marks is where the file system beneath notes the byte order mark of each file it reads, and this one that of each
	// file the pack serves.
	marks *byteOrderMarks
}

func (fileSystem *contentPackFileSystem) ReadFile(path tspath.RootedFilePath) (string, bool) {
	if contents, mark, served := fileSystem.pack.serve(path.AsString()); served {
		fileSystem.marks.note(path.AsString(), mark)
		return contents, true
	}
	// Stat first, so the key can only be older than the bytes read after it.
	identity, statted := statIdentity(path.AsString())
	contents, ok := fileSystem.FS.ReadFile(path)
	kept, isKeepable := packedContents(contents, fileSystem.marks.of(path.AsString()), identity.size)
	fileSystem.pack.noteRead(path.AsString(), identity, statted && ok && isKeepable, kept)
	return contents, ok
}
