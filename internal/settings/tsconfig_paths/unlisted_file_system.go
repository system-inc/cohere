package tsconfig_paths

import (
	"path/filepath"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
)

// unlistedFileSystem is the disk with every directory listing empty. tsc's reader lists directories only to match
// `include` against the program's files, which a mapping never reads, while `extends` resolves through file and
// directory checks alone.
//
// It keeps the text of each file one parse reads, by its cleaned path, which it asked for and could not read, and which
// answered it otherwise the second time (Mapping.Digests, Mapping.Absent). One parse reads on one goroutine, so nothing
// guards them.
type unlistedFileSystem struct {
	vfs.FS
	texts  map[string]string
	absent map[string]bool
	moved  map[string]bool
}

func (*unlistedFileSystem) GetAccessibleEntries(tspath.RootedDirectoryPath) vfs.Entries {
	return vfs.Entries{}
}

func (fileSystem *unlistedFileSystem) ReadFile(path tspath.RootedFilePath) (string, bool) {
	text, isRead := fileSystem.FS.ReadFile(path)
	cleaned := filepath.Clean(filepath.FromSlash(path.AsString()))
	before, isReadBefore := fileSystem.texts[cleaned]
	if isRead {
		fileSystem.moved[cleaned] = fileSystem.moved[cleaned] || fileSystem.absent[cleaned] ||
			isReadBefore && before != text
		fileSystem.texts[cleaned] = text
	} else {
		fileSystem.moved[cleaned] = fileSystem.moved[cleaned] || isReadBefore
		fileSystem.absent[cleaned] = true
	}
	return text, isRead
}
