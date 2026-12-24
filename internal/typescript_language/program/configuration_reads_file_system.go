package program

import (
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
)

// configurationReadsFileSystem notes the text of every file a build reads (configurationReads). It is outermost, so
// what it notes is what the compiler was handed, an overlay's text and a content pack's among them.
type configurationReadsFileSystem struct {
	vfs.FS
	reads *configurationReads
}

func (fileSystem *configurationReadsFileSystem) ReadFile(path tspath.RootedFilePath) (string, bool) {
	contents, ok := fileSystem.FS.ReadFile(path)
	if ok {
		fileSystem.reads.note(path.AsString(), contents)
	}
	return contents, ok
}
