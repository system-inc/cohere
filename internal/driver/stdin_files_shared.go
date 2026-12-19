package driver

import (
	"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// stdinFilesShared is what one `--stdin-files` batch's records build their programs over together: the disk read once
// (program.BatchFiles) and the project files parsed once (program.BatchParses). Every record builds the same project,
// so the second record reads and parses nothing the first did. The disk is taken as unchanged for the batch, and the
// record's own text is never in it: a record's buffer is an overlay above this layer.
type stdinFilesShared struct {
	files  *program.BatchFiles
	parses *program.BatchParses
}

// newStdinFilesShared is the layer and the cache of one batch, over the real disk.
func newStdinFilesShared() *stdinFilesShared {
	return &stdinFilesShared{files: program.NewBatchFiles(osvfs.FS()), parses: program.NewBatchParses()}
}

// buildOptions are the two fields of program.Options a record's build is handed, nil for a save that is no batch's.
func (shared *stdinFilesShared) buildOptions() (*program.BatchFiles, *program.BatchParses) {
	if shared == nil {
		return nil, nil
	}
	return shared.files, shared.parses
}
