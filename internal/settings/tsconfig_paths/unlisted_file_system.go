package tsconfig_paths

import (
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
)

// unlistedFileSystem is the disk with every directory listing empty. tsc's reader lists directories only to match
// `include` against the program's files, which a mapping never reads, while `extends` resolves through file and
// directory checks alone.
type unlistedFileSystem struct {
	vfs.FS
}

func (unlistedFileSystem) GetAccessibleEntries(tspath.RootedDirectoryPath) vfs.Entries {
	return vfs.Entries{}
}
