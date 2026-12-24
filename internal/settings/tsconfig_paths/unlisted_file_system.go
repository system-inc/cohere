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
// It keeps the text of each file one parse reads, by its cleaned path, and which were read twice with another text each
// time (Mapping.Digests). One parse reads on one goroutine, so nothing guards them.
type unlistedFileSystem struct {
	vfs.FS
	texts map[string]string
	moved map[string]bool
}

func (*unlistedFileSystem) GetAccessibleEntries(tspath.RootedDirectoryPath) vfs.Entries {
	return vfs.Entries{}
}

func (fileSystem *unlistedFileSystem) ReadFile(path tspath.RootedFilePath) (string, bool) {
	text, isRead := fileSystem.FS.ReadFile(path)
	if isRead {
		cleaned := filepath.Clean(filepath.FromSlash(path.AsString()))
		if before, isReadBefore := fileSystem.texts[cleaned]; isReadBefore && before != text {
			fileSystem.moved[cleaned] = true
		}
		fileSystem.texts[cleaned] = text
	}
	return text, isRead
}
